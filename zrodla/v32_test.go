package main

import (
	"math"
	"testing"
	"time"
)

func TestZlecenieLimit(t *testing.T) {
	d0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	dec := Decyzja{Kier: "wzrost", Cena: 1.10, SL: 1.09, TP: []PoziomTP{{Nazwa: "V", Cena: 1.12}}}
	// realizacja w 2. świecy, potem TP
	p := nowaLimit("EURUSD=X", dec, d0, 5, 1.085)
	p.aktualizuj(swiece([][4]float64{{1.105, 1.11, 1.101, 1.105}, {1.104, 1.106, 1.099, 1.103}, {1.103, 1.121, 1.10, 1.12}}), 60)
	if p.Otwarta || p.Anulowana || math.Abs(p.R-2) > 1e-9 {
		t.Errorf("LIMIT zrealizowany i TP: otwarta=%v anul=%v R=%.2f (oczekiwano +2)", p.Otwarta, p.Anulowana, p.R)
	}
	// luka w dół: otwarcie 1.098 poniżej wejścia – realizacja po 1.098
	p = nowaLimit("EURUSD=X", dec, d0, 5, 0)
	p.aktualizuj(swiece([][4]float64{{1.098, 1.099, 1.0975, 1.0985}}), 60)
	if p.Oczekuje || math.Abs(p.Wejscie-1.098) > 1e-9 {
		t.Errorf("luka: wejście %.4f, oczekiwano 1.0980", p.Wejscie)
	}
	// wygaśnięcie po 3 świecach bez dotknięcia
	p = nowaLimit("EURUSD=X", dec, d0, 3, 0)
	p.aktualizuj(swiece([][4]float64{{1.11, 1.12, 1.105, 1.11}, {1.11, 1.12, 1.105, 1.11}, {1.11, 1.12, 1.105, 1.11}}), 60)
	if !p.Anulowana || p.R != 0 {
		t.Errorf("termin: anulowana=%v R=%.2f", p.Anulowana, p.R)
	}
}

func TestLukiNaOtwarciu(t *testing.T) {
	d0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	dec := Decyzja{Kier: "wzrost", Cena: 1.10, SL: 1.09, TP: []PoziomTP{{Nazwa: "V", Cena: 1.12}, {Nazwa: "N", Cena: 1.13}}}
	// otwarcie za stopem – bez wejścia
	p := nowaPozycja("EURUSD=X", dec, d0)
	p.aktualizuj(swiece([][4]float64{{1.085, 1.09, 1.08, 1.085}}), 60)
	if !p.Anulowana {
		t.Error("otwarcie za stopem powinno anulować wejście")
	}
	// wejście po otwarciu 1.102, potem luka przez stop do 1.085 → strata większa niż 1R
	p = nowaPozycja("EURUSD=X", dec, d0)
	p.aktualizuj(swiece([][4]float64{{1.102, 1.105, 1.10, 1.103}, {1.085, 1.087, 1.08, 1.083}}), 60)
	oczek := (1.085 - 1.102) / (1.102 - 1.09)
	if p.Otwarta || math.Abs(p.R-oczek) > 1e-9 || p.R >= -1 {
		t.Errorf("luka przez stop: R=%.3f, oczekiwano %.3f", p.R, oczek)
	}
}

func TestKosztSpreadu(t *testing.T) {
	cfg := domyslnaKonfig()
	// EURUSD spread 1.0 pips, ryzyko 50 pips → 0.02R
	if k := kosztR("EURUSD=X", 1.1000, 1.0950, cfg); math.Abs(k-0.02) > 1e-9 {
		t.Errorf("koszt EURUSD: %.4f", k)
	}
	d0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	p := nowaPozycja("EURUSD=X", Decyzja{Kier: "wzrost", Cena: 1.10, SL: 1.09, TP: []PoziomTP{{Nazwa: "V", Cena: 1.12}}}, d0)
	p.KosztR = 0.05
	p.aktualizuj(swiece([][4]float64{{1.10, 1.121, 1.10, 1.12}}), 60)
	if math.Abs(p.R-1.95) > 1e-9 {
		t.Errorf("R po koszcie: %.3f, oczekiwano 1.95", p.R)
	}
}

func TestPolaczHistorie(t *testing.T) {
	stare := dniD1(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC), nil)
	nowe := dniD1(time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC), time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), nil)
	p := polaczHistorie(stare, nowe)
	for i := 1; i < len(p); i++ {
		if !p[i].Data.After(p[i-1].Data) {
			t.Fatalf("daty nie rosną przy %s", p[i].Data.Format("2006-01-02"))
		}
	}
	if !p[len(p)-len(nowe)].Data.Equal(nowe[0].Data) {
		t.Error("nowe dane powinny zastąpić stare od pierwszej nowej świecy")
	}
}

func TestDziennikZastepujeZlecenie(t *testing.T) {
	cfg := domyslnaKonfig()
	d0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	dz := &Dziennik{Stan: map[string]string{}}
	lim := Decyzja{Akcja: "CZEKAJ NA STREFĘ", Zlecenie: "BUY LIMIT", Poziomy: true, Kier: "wzrost", Cena: 1.10, SL: 1.09, TP: []PoziomTP{{Nazwa: "V", Cena: 1.12}}}
	dodajDoDziennika(dz, []Wynik{{Symbol: "EURUSD=X", Data: d0, Decyzja: lim}}, cfg)
	if len(dz.Pozycje) != 1 || !dz.Pozycje[0].Oczekuje {
		t.Fatalf("brak zlecenia LIMIT: %+v", dz.Pozycje)
	}
	ryn := Decyzja{Akcja: "KUP", Zlecenie: "BUY – rynkowe", Poziomy: true, Kier: "wzrost", Cena: 1.105, SL: 1.095, TP: []PoziomTP{{Nazwa: "V", Cena: 1.125}}}
	dodajDoDziennika(dz, []Wynik{{Symbol: "EURUSD=X", Data: d0.AddDate(0, 0, 1), Decyzja: ryn}}, cfg)
	if len(dz.Pozycje) != 2 || !dz.Pozycje[0].Anulowana || dz.Pozycje[1].Typ != "rynkowe" || dz.Pozycje[1].KosztR <= 0 {
		t.Errorf("sygnał rynkowy powinien zastąpić zlecenie: %+v", dz.Pozycje)
	}
}
