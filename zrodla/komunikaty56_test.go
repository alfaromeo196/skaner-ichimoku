package main

import (
	"strings"
	"testing"
	"time"
)

// 5.6: wiadomość mówi, na której świecy D1 oparty jest sygnał i czy to zmiana w ciągu dnia.
func TestSkadSytuacji(t *testing.T) {
	r := &RejestrSytuacji{}
	tydz := tydzien{od: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)}
	sw14 := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	pl := func(h, m int, d int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, strefaPL) }
	syt := func(sym, rodzaj string) Sytuacja {
		return Sytuacja{Symbol: sym, Kier: "wzrost", Akcja: "KUP", Od: sw14, Ost: sw14, Stan: "aktywna", Rodzaj: rodzaj}
	}
	opisSkanu = "chmura, skan H4"
	// 14.12 23:10 – pierwszy skan po zamknięciu świecy 14.12
	n := r.aktualizuj([]Sytuacja{syt("USDCHF=X", "sygnał")}, nil, tydz, sw14, pl(23, 10, 14))
	if len(n) != 1 || n[0].Skad != "swieca" || !strings.HasPrefix(tytulSytuacji(n[0]), "Nowy sygnał D1") {
		t.Fatalf("%+v", n)
	}
	// 15.12 7:42 – ta sama świeca, nowy sygnał USDCAD i awans USDCHF do pomysłu
	n = r.aktualizuj([]Sytuacja{syt("USDCHF=X", "pomysł"), syt("USDCAD=X", "sygnał")}, nil, tydz, sw14, pl(7, 42, 15))
	sk := map[string]Sytuacja{}
	for _, s := range n {
		sk[s.Symbol] = s
	}
	if sk["USDCAD=X"].Skad != "dzien" || sk["USDCHF=X"].Skad != "awans" {
		t.Fatalf("%+v", n)
	}
	l := linijkaCzasu(sk["USDCAD=X"])
	for _, musi := range []string{"Świeca D1 z pn 14.12", "wykryto wt 15.12 07:42", "chmura, skan H4", "To nie nowa świeca D1"} {
		if !strings.Contains(l, musi) {
			t.Fatalf("brak %q w: %s", musi, l)
		}
	}
	if tytulSytuacji(sk["USDCAD=X"]) != "Sygnał D1 – zmiana w ciągu dnia" {
		t.Fatal(tytulSytuacji(sk["USDCAD=X"]))
	}
	// nowa świeca 15.12 – znów „pierwszy skan po zamknięciu”
	sw15 := sw14.AddDate(0, 0, 1)
	s := syt("EURUSD=X", "sygnał")
	s.Od, s.Ost = sw15, sw15
	n = r.aktualizuj([]Sytuacja{s}, nil, tydz, sw15, pl(23, 6, 15))
	if len(n) != 1 || n[0].Skad != "swieca" {
		t.Fatalf("%+v", n)
	}
}

// Program na komputerze nie wysyła na Telegram, chyba że użytkownik zaznaczy „także z tego komputera”.
func TestTelegramZKomputera(t *testing.T) {
	wChmurze = false
	defer func() { wChmurze = false }()
	var k Konfig
	k.Telegram.Wlaczony = true
	if telegramZTegoMiejsca(k) {
		t.Fatal("komputer domyślnie nie wysyła")
	}
	k.Telegram.ZKomputera = true
	if !telegramZTegoMiejsca(k) {
		t.Fatal("po zaznaczeniu – wysyła")
	}
	k.Telegram.ZKomputera, wChmurze = false, true
	if !telegramZTegoMiejsca(k) {
		t.Fatal("chmura wysyła zawsze")
	}
}
