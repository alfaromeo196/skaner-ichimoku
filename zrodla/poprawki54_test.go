package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// 5.4: sygnał D1 czekający na H4 trafia do rejestru tygodnia
func TestCzekajNaH4WRejestrze(t *testing.T) {
	d := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	w := Wynik{Symbol: "GBPUSD=X", Data: d, Decyzja: Decyzja{Akcja: "CZEKAJ NA H4", Kier: "spadek", Zlecenie: "—",
		Cena: 1.29206, SL: 1.30982, Poziomy: true, TP: []PoziomTP{{Nazwa: "2V/NT", Cena: 1.2633, RR: 1.6}}}}
	n := Wynik{Symbol: "EURUSD=X", Data: d, Decyzja: Decyzja{Akcja: "NIC"}}
	biez, powody := biezaceSytuacje([]Wynik{w, n}, nil, Konfig{}, nil)
	if len(biez) != 1 || biez[0].Symbol != "GBPUSD=X" || biez[0].Rodzaj != "sygnał" {
		t.Fatalf("GBPUSD powinien być w rejestrze jako sygnał: %+v", biez)
	}
	if powody["EURUSD=X"] == "" {
		t.Error("EURUSD powinien mieć powód braku sytuacji")
	}
	if o := opisSytuacji(biez[0]); !strings.Contains(o, "potwierdzenie H4") {
		t.Errorf("opis powinien mówić o czekaniu na H4: %s", o)
	}
}

// 5.4: zlecenie oczekujące w dzienniku dostaje cele wg reguły głębokości korekty
func TestOdswiezCeleDziennika(t *testing.T) {
	// AUDUSD 11.12: A 0.70696, B 0.65617, C 0.66832 – korekta 24% (płytka) → V odpada
	a, b, c := 0.70696, 0.65617, 0.66832
	w := Wynik{Symbol: "AUDUSD=X", Cena: Cena{Uklad: "A-B-C", Kier: "spadek", Cele: celeCenowe(a, b, c, "spadek")}}
	p := Pozycja{Symbol: "AUDUSD=X", Kier: "spadek", Wejscie: 0.65752, SL: 0.67101, Oczekuje: true, Otwarta: true,
		TP: []float64{0.64402, 0.63187}, TPNazwy: []string{"V", "2V"}}
	odswiezCele(&p, &w)
	for _, n := range p.TPNazwy {
		for _, x := range strings.Split(n, "/") {
			if x == "V" {
				t.Fatalf("po płytkiej korekcie cel V nie powinien zostać: %v", p.TPNazwy)
			}
		}
	}
	if len(p.TP) == 0 || p.TP[0] >= p.Wejscie {
		t.Errorf("cele sprzedaży powinny leżeć poniżej wejścia: %v", p.TP)
	}
}

// 5.4: plan nieaktualny anuluje zlecenie oczekujące
func TestAnulowanieNieaktualnegoZlecenia(t *testing.T) {
	d0 := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	dz := &Dziennik{Pozycje: []Pozycja{{ID: "X", Symbol: "GBPUSD=X", Kier: "spadek", Wejscie: 1.2995, SL: 1.3098, Oczekuje: true, Otwarta: true, DataSygnalu: d0, Typ: "limit"}}}
	w := Wynik{Symbol: "GBPUSD=X", Data: d0.AddDate(0, 0, 3), Decyzja: Decyzja{Akcja: "NIC"}}
	zd := dodajDoDziennika(dz, []Wynik{w}, Konfig{})
	if dz.Pozycje[0].Otwarta || !dz.Pozycje[0].Anulowana || len(zd) != 1 {
		t.Errorf("zlecenie powinno być anulowane: %+v %v", dz.Pozycje[0], zd)
	}
}

// 5.4: „ZAMKNIJ CZĘŚĆ” bez otwartej pozycji zamienia się na „NIC”
func TestZamknijCzescBezPozycji(t *testing.T) {
	kat := t.TempDir()
	w := []Wynik{{Symbol: "USDCHF=X", Decyzja: Decyzja{Akcja: "ZAMKNIJ CZĘŚĆ", Kier: "wzrost", Zlecenie: "dla otwartej pozycji"}}}
	bezPozycjiDoZamkniecia(w, kat)
	if w[0].Decyzja.Akcja != "NIC" || !strings.Contains(w[0].Decyzja.Uwaga, "nowej pozycji nie otwieraj") {
		t.Errorf("bez pozycji oczekiwano NIC: %+v", w[0].Decyzja)
	}
	// z własną transakcją w tym kierunku – zostaje
	os.WriteFile(kat+"/moje_pozycje.json", []byte(`{"transakcje":[{"id":"1","symbol":"USDCHF=X","kierunek":"wzrost","otwarta":true}]}`), 0o644)
	w2 := []Wynik{{Symbol: "USDCHF=X", Decyzja: Decyzja{Akcja: "ZAMKNIJ CZĘŚĆ", Kier: "wzrost"}}}
	bezPozycjiDoZamkniecia(w2, kat)
	if w2[0].Decyzja.Akcja != "ZAMKNIJ CZĘŚĆ" {
		t.Errorf("przy otwartej pozycji decyzja powinna zostać: %+v", w2[0].Decyzja)
	}
}

// 5.4: sama zgodność trendu na H4 potwierdza kierunek, ale nie daje wejścia (potrzebna fala N na H4)
func TestH4BezABCNieDajeWejscia(t *testing.T) {
	d1 := &Wynik{Plan: Plan{Jest: true, Kier: "spadek", Typ: "czekaj", Wejscie: 106.971, SL: 107.981}}
	h := &Wynik{Fale: Fale{Kierunek: "spadek"}, Trend: "spadek", Ich: OcenaIch{Punkty: -5}, Cena: Cena{Uklad: "korekta w toku"}, Zamkniecie: 105.269}
	r := potwierdzenieH4(d1, h, Konfig{MinRR: 1.5})
	if r.Stan != "potwierdza" || r.Wejscie {
		t.Errorf("oczekiwano: potwierdza, bez wejścia; jest %q, wejście %v (%s)", r.Stan, r.Wejscie, r.Opis)
	}
}
