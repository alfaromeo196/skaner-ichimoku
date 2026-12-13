package main

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func TestKalendarzMakro(t *testing.T) {
	body := []byte(`[
 {"title":"Non-Farm Employment Change","country":"USD","date":"2026-12-18T08:30:00-05:00","impact":"High","forecast":"150K","previous":"120K"},
 {"title":"Retail Sales m/m","country":"GBP","date":"2026-12-17T02:00:00-05:00","impact":"Medium","forecast":"","previous":""},
 {"title":"Main Refinancing Rate","country":"EUR","date":"2026-12-17T08:15:00-05:00","impact":"High","forecast":"","previous":""}]`)
	l, err := parsujKalendarzFF(body)
	if err != nil || len(l) != 2 {
		t.Fatalf("parsowanie: %v, %d", err, len(l))
	}
	kalendarzMakro = l
	od := time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
	if s := ostrzezenieMakro("EURUSD=X", od, 24); !strings.Contains(s, "EBC") || strings.Contains(s, "NFP") {
		t.Fatalf("EURUSD 24h: %q", s)
	}
	if s := ostrzezenieMakro("EURUSD=X", od, 48); !strings.Contains(s, "NFP") {
		t.Fatalf("EURUSD 48h: %q", s)
	}
	if s := ostrzezenieMakro("GBPJPY=X", od, 48); s != "" {
		t.Fatalf("GBPJPY bez ważnych publikacji: %q", s)
	}
	if !strings.Contains(makroHTML(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)), "NFP") {
		t.Fatal("brak NFP w planie")
	}
	kalendarzMakro = nil
}

func TestGlebokoscCelow(t *testing.T) {
	// wzrost: A 100, B 110, C 108 (płytka 20%) i C 103 (głęboka 70%)
	for _, x := range []struct {
		c    float64
		gl   float64
		bezV bool
	}{{108, 0.2, true}, {103, 0.7, false}} {
		cele := celeCenowe(100, 110, x.c, "wzrost")
		g := glebokoscZCelow(cele)
		if math.Abs(g-x.gl) > 1e-9 {
			t.Fatalf("głębokość %v, oczekiwano %v", g, x.gl)
		}
		tp := celePrzed(cele, x.c+1, x.c-2, "wzrost", nil)
		maV := false
		for _, p := range tp {
			for _, nz := range strings.Split(p.Nazwa, "/") {
				if nz == "V" {
					maV = true
				}
			}
		}
		if maV == x.bezV {
			t.Fatalf("C=%v: cele %+v", x.c, tp)
		}
	}
	// spadek: ta sama zasada
	if g := glebokoscZCelow(celeCenowe(110, 100, 106, "spadek")); math.Abs(g-0.6) > 1e-9 {
		t.Fatalf("spadek: %v", g)
	}
}

func TestBoxRange(t *testing.T) {
	n := 120
	w := &Wykres{S: make([]Swieca, n), ATR: make([]float64, n), Kijun: make([]float64, n)}
	for i := 0; i < n; i++ {
		c := 1.0 + 0.002*float64(i) // trend
		if i >= 90 {
			c = 1.18 + 0.002*math.Sin(float64(i)) // boks
		}
		w.S[i] = Swieca{time.Now(), c, c + 0.001, c - 0.001, c}
		w.ATR[i] = 0.004
		w.Kijun[i] = 1.18
		if i < 90 {
			w.Kijun[i] = c - 0.01
		}
	}
	b := wykryjBox(w)
	if !b.Jest || b.Swiec < 15 {
		t.Fatalf("boks nie wykryty: %+v", b)
	}
	if b.polozenie(1.18, "wzrost") != 0 || b.polozenie(1.2, "wzrost") != 1 || b.polozenie(1.15, "wzrost") != -1 {
		t.Fatal("położenie względem boksu")
	}
}

func TestTelegramPozycje(t *testing.T) {
	dir := t.TempDir()
	cfg := domyslnaKonfig()
	cfg.Telegram.ChatID = "42"
	pocz := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	rej := &RejestrSytuacji{plik: dir + "/sytuacje_D1.json", Lista: []Sytuacja{{Symbol: "EURUSD=X", Kier: "spadek", Rodzaj: "pomysł", Cena: 1.0850, SL: 1.0920,
		TP1: 1.0710, TP: []float64{1.0710, 1.0600}, TPNazwy: []string{"N", "E"}, Loty: 0.05, Stan: "aktywna"}}}
	// świece 1h: po wejściu spadek do TP1, potem powrót na wejście
	ceny := []float64{1.0850, 1.0800, 1.0740, 1.0705, 1.0760, 1.0820, 1.0852}
	orig := swieceGodzinowe
	defer func() { swieceGodzinowe = orig }()
	swieceGodzinowe = func(sym string) ([]Swieca, error) {
		var out []Swieca
		for i, c := range ceny {
			out = append(out, Swieca{pocz.Add(time.Duration(i) * time.Hour), c, c + 0.0003, c - 0.0003, c})
		}
		return out, nil
	}
	m := wczytajTransakcje(dir)
	odp := wykonajKomendy([]komendaTG{{"/wszedłem eurusd", pocz}}, m, rej, map[string]float64{}, cfg)
	tr := m.otwarta("EURUSD=X")
	if tr == nil || tr.Kier != "spadek" || tr.Loty != 0.05 || !strings.Contains(odp[0], "Zapisałem") {
		t.Fatalf("wejście: %v %+v", odp, tr)
	}
	tr.Wejscie = 1.0850 // cena z ostatniej świecy 1h w teście to 1.0852 – ustalamy wejście jak w sygnale
	zd, _ := prowadzPozycje(m, nil, nil, pocz.Add(10*time.Hour))
	tr = &m.Lista[0]
	if !tr.TP1 || tr.Otwarta || !strings.Contains(strings.Join(zd, "\n"), "TP1") || !strings.Contains(strings.Join(zd, "\n"), "stop na wejściu") {
		t.Fatalf("prowadzenie: %v %+v", zd, tr)
	}
	if want := 0.5 * (1.0850 - 1.0710) / 0.0070; math.Abs(tr.R-math.Round(want*100)/100) > 0.011 {
		t.Fatalf("R = %v, oczekiwano ok. %v", tr.R, want)
	}
	// własna pozycja, stop, lista, zamknięcie
	odp = wykonajKomendy([]komendaTG{
		{"/wszedlem GBPJPY kup 195.20 194.40", pocz},
		{"/stop GBPJPY 194.90", pocz},
		{"/pozycje", pocz},
		{"/wyszedlem GBPJPY 196.00", pocz.Add(time.Hour)},
		{"/cokolwiek", pocz},
	}, m, rej, map[string]float64{}, cfg)
	if len(odp) != 5 || !strings.Contains(odp[2], "GBPJPY") || !strings.Contains(odp[3], "+1.00 R") || !strings.Contains(odp[4], "Nie znam komendy") {
		t.Fatalf("komendy: %q", odp)
	}
	if err := m.zapisz(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir + "/moje_pozycje.json"); err != nil {
		t.Fatal(err)
	}
	if h := wynikiHTML(dir, pocz.AddDate(0, 0, 2)); !strings.Contains(h, "pomysł") || !strings.Contains(h, "GBPJPY") {
		t.Fatal("strona wyników")
	}
}

func TestWejdzTeraz(t *testing.T) {
	cfg := domyslnaKonfig()
	rej := &RejestrSytuacji{Lista: []Sytuacja{{Symbol: "USDJPY=X", Kier: "spadek", Rodzaj: "sygnał", Stan: "aktywna"}}}
	w := Wynik{Symbol: "USDJPY=X", Decyzja: Decyzja{Akcja: "SPRZEDAJ", Kier: "spadek", Poziomy: true, Cena: 155, SL: 157, Zlecenie: "rynkowe",
		TP: []PoziomTP{{Nazwa: "N", Cena: 150, RR: 2.5}}, Loty: 0.03}}
	teraz := time.Now()
	// H4 jeszcze nie potwierdza – nowa sytuacja: jedna wiadomość „czekaj na H4”
	msg := wiadomosciWejsc(rej, rej.Lista, []Wynik{w}, cfg, teraz)
	if len(msg) != 1 || !strings.Contains(msg[0], "H4 jeszcze nie potwierdza") {
		t.Fatalf("nowa: %q", msg)
	}
	w.H4 = PotwH4{Jest: true, Stan: "potwierdza", Opis: "na H4 trend zgodny"}
	msg = wiadomosciWejsc(rej, nil, []Wynik{w}, cfg, teraz)
	if len(msg) != 1 || !strings.Contains(msg[0], "WEJDŹ TERAZ") || !strings.Contains(msg[0], "0.03 lota") || !strings.Contains(msg[0], "/wszedlem USDJPY") {
		t.Fatalf("wejście: %q", msg)
	}
	if msg = wiadomosciWejsc(rej, nil, []Wynik{w}, cfg, teraz); len(msg) != 0 {
		t.Fatalf("powtórka: %q", msg)
	}
}
