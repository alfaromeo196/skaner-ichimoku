package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func dniD1(od, do time.Time, pomin map[string]bool) []Swieca {
	var s []Swieca
	for d := od; !d.After(do); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday || pomin[d.Format("2006-01-02")] {
			continue
		}
		s = append(s, Swieca{d, 1, 1.1, 0.9, 1})
	}
	return s
}

func TestWykryjSwieta(t *testing.T) {
	od, do := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	bez := wykryjSwieta(dniD1(od, do, map[string]bool{"2025-12-25": true, "2026-01-01": true}), []string{"12-25", "01-01"})
	if !bez["12-25"] || !bez["01-01"] {
		t.Errorf("brak świec 25.12 i 1.01 – powinny być dniami bez notowań: %v", bez)
	}
	z := wykryjSwieta(dniD1(od, do, nil), []string{"12-25", "01-01"})
	if z["12-25"] || z["01-01"] {
		t.Errorf("są świece 25.12 i 1.01 – nie powinny być pomijane: %v", z)
	}
}

func TestDniRoboczeZeSwietami(t *testing.T) {
	ustawInterwal("D1")
	ustawSwieta(map[string]bool{"12-25": true, "01-01": true})
	defer ustawSwieta(map[string]bool{"12-25": true, "01-01": true})
	pt := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) // piątek
	// pn 21, wt 22, śr 23, cz 24, [pt 25 święto], pn 28
	if d := dodajDniRobocze(pt, 5); d.Day() != 28 {
		t.Errorf("5 dni od 18.12 z pominięciem 25.12: %s, oczekiwano 28.12", d.Format("2006-01-02"))
	}
	ustawSwieta(map[string]bool{})
	if d := dodajDniRobocze(pt, 5); d.Day() != 25 {
		t.Errorf("bez świąt: %s, oczekiwano 25.12", d.Format("2006-01-02"))
	}
}

func TestPamiecDanych(t *testing.T) {
	ustawInterwal("D1")
	var g []swiecaH
	start := time.Date(2026, 11, 2, 0, 0, 0, 0, strefaNY) // poniedziałek
	for h := 0; h < 24*10; h++ {
		ts := start.Add(time.Duration(h) * time.Hour)
		if rynekZamkniety(ts) {
			continue
		}
		g = append(g, swiecaH{t: ts, o: 1, h: 1.01, l: 0.99, c: 1})
	}
	doPamieci("TEST=X", g)
	d1, err := pobierzYahooNY("TEST=X") // bez sieci – z pamięci
	if err != nil || len(d1) < 5 {
		t.Fatalf("D1 z pamięci: %d świec, %v", len(d1), err)
	}
	ustawInterwal("H4")
	h4, err := pobierzYahooNY("TEST=X")
	ustawInterwal("D1")
	if err != nil || len(h4) <= len(d1) {
		t.Errorf("H4 z pamięci: %d świec (D1 %d), %v", len(h4), len(d1), err)
	}
}

func TestSygnalPrzeciwny(t *testing.T) {
	d0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	p := nowaPozycja("EURUSD=X", Decyzja{Kier: "wzrost", Cena: 1.10, SL: 1.09, TP: []PoziomTP{{Nazwa: "V", Cena: 1.12}, {Nazwa: "N", Cena: 1.13}}}, d0)
	p.zamknijPoCenie(1.105, d0.AddDate(0, 0, 3), "sygnał przeciwny")
	if p.Otwarta || math.Abs(p.R-0.5) > 1e-9 {
		t.Errorf("zamknięcie przed TP1 po 1.105: R=%.2f, oczekiwano +0.5", p.R)
	}
	if !przeciwny("wzrost", "spadek") || przeciwny("wzrost", "") {
		t.Error("przeciwny()")
	}
}

func TestTokenWPliku(t *testing.T) {
	stary := katalogBazowy
	katalogBazowy = t.TempDir()
	defer func() { katalogBazowy = stary }()
	cfg := domyslnaKonfig()
	cfg.Telegram.ZmiennaTokenu = "ICHIMOKU_TEST_BRAK_ZMIENNEJ"
	if zapiszTokenTelegram("to-nie-token") == nil {
		t.Error("błędny token został przyjęty")
	}
	tok := "1234567890:AAAAbbbbCCCCddddEEEEffffGGGGhhhhIII"
	if err := zapiszTokenTelegram(` "` + tok + `" `); err != nil {
		t.Fatal(err)
	}
	if got, err := tokenTelegram(cfg); err != nil || got != tok || zrodloTokenu(cfg) != "plik" {
		t.Errorf("odczyt tokenu z pliku: %q %v %s", got, err, zrodloTokenu(cfg))
	}
	if fi, _ := os.Stat(filepath.Join(katalogBazowy, "telegram_token.txt")); fi == nil {
		t.Error("brak pliku tokenu")
	}
	usunTokenTelegram()
	if zrodloTokenu(cfg) != "" {
		t.Error("token nie został usunięty")
	}
}
