package main

import (
	"math"
	"testing"
	"time"
)

func TestWielkoscPozycji(t *testing.T) {
	cfg := domyslnaKonfig() // 10 000 PLN, ryzyko 1% = 100 PLN
	k := noweKursy(cfg, "")
	k.dodaj("USDPLN=X", 4.0)
	k.dodaj("JPYPLN=X", 0.027)
	// EURUSD: SL 50 pips, 1 pips na 1 lot = 0.0001 × 100 000 × 4 = 40 PLN → 100 / (50 × 40) = 0.05 lota
	d := Decyzja{Poziomy: true, Cena: 1.1000, SL: 1.0950}
	wielkoscPozycji(&d, "EURUSD=X", cfg, k)
	if math.Abs(d.Loty-0.05) > 1e-9 || math.Abs(d.SLPips-50) > 1e-6 {
		t.Errorf("EURUSD: %.4f lota, %.1f pips; oczekiwano 0.05 i 50", d.Loty, d.SLPips)
	}
	// USDJPY: SL 80 pips, 1 pips = 0.01 × 100 000 × 0.027 = 27 PLN → 100 / (80 × 27) = 0.046 → 0.04
	d = Decyzja{Poziomy: true, Cena: 150.00, SL: 149.20}
	wielkoscPozycji(&d, "USDJPY=X", cfg, k)
	if math.Abs(d.Loty-0.04) > 1e-9 {
		t.Errorf("USDJPY: %.4f lota; oczekiwano 0.04", d.Loty)
	}
	// odwrotny kurs: CHF/PLN z pary PLNCHF
	k.dodaj("PLNCHF=X", 0.2)
	if v, ok := k.kurs("CHF", "PLN"); !ok || math.Abs(v-5) > 1e-9 {
		t.Errorf("kurs CHF→PLN z PLNCHF: %v %v", v, ok)
	}
}

func swiece(ceny [][4]float64) []Swieca {
	d := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	var s []Swieca
	for i, c := range ceny {
		s = append(s, Swieca{dodajDniRobocze(d, i+1), c[0], c[1], c[2], c[3]})
	}
	return s
}

func TestProwadzeniePozycji(t *testing.T) {
	d0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	nowa := func() Pozycja {
		return nowaPozycja("EURUSD=X", Decyzja{Kier: "wzrost", Cena: 1.10, SL: 1.09, TP: []PoziomTP{{Nazwa: "V", Cena: 1.12}, {Nazwa: "N", Cena: 1.13}}}, d0)
	}
	// TP1, potem powrót na wejście → 0.5 × 2R + 0.5 × 0 = +1R
	p := nowa()
	p.aktualizuj(swiece([][4]float64{{1.10, 1.121, 1.10, 1.12}, {1.12, 1.12, 1.099, 1.10}}), 60)
	if p.Otwarta || math.Abs(p.R-1) > 1e-9 {
		t.Errorf("TP1+BE: otwarta=%v R=%.2f; oczekiwano zamkniętej z +1R", p.Otwarta, p.R)
	}
	// stop przed TP1 → −1R
	p = nowa()
	p.aktualizuj(swiece([][4]float64{{1.10, 1.105, 1.089, 1.09}}), 60)
	if p.Otwarta || p.R != -1 {
		t.Errorf("SL: R=%.2f; oczekiwano −1", p.R)
	}
	// TP1 i TP2 → 0.5 × 2R + 0.5 × 3R = +2.5R
	p = nowa()
	p.aktualizuj(swiece([][4]float64{{1.10, 1.121, 1.10, 1.12}, {1.12, 1.131, 1.115, 1.13}}), 60)
	if p.Otwarta || math.Abs(p.R-2.5) > 1e-9 {
		t.Errorf("TP2: R=%.2f; oczekiwano +2.5", p.R)
	}
	// pozycja krótka: SL nad wejściem
	p = nowaPozycja("USDJPY=X", Decyzja{Kier: "spadek", Cena: 150, SL: 151, TP: []PoziomTP{{Nazwa: "V", Cena: 148}}}, d0)
	p.aktualizuj(swiece([][4]float64{{150, 150.5, 147.9, 148}}), 60)
	if p.Otwarta || math.Abs(p.R-2) > 1e-9 {
		t.Errorf("krótka TP1 (jedyny cel): R=%.2f; oczekiwano +2", p.R)
	}
}
