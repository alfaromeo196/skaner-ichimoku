package main

import (
	"math"
	"testing"
	"time"
)

func TestEkspozycja(t *testing.T) {
	d := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	poz := []Pozycja{
		nowaPozycja("EURJPY=X", Decyzja{Kier: "wzrost", Cena: 160, SL: 159}, d),
		nowaPozycja("GBPJPY=X", Decyzja{Kier: "wzrost", Cena: 190, SL: 189}, d),
		nowaPozycja("USDJPY=X", Decyzja{Kier: "spadek", Cena: 150, SL: 151}, d),
	}
	poz[1].TP1 = true
	m := map[string]Ekspo{}
	for _, e := range ekspozycja(poz) {
		m[e.Waluta] = e
	}
	j := m["JPY"]
	if j.Krotkie != 2 || j.Dlugie != 1 || j.RyzykoR != 2 {
		t.Errorf("JPY: %+v; oczekiwano 2 sprzedane, 1 kupiona, ryzyko 2R (GBPJPY po TP1 bez ryzyka)", j)
	}
	if u := m["USD"]; u.Krotkie != 1 || u.Dlugie != 0 {
		t.Errorf("USD: %+v", u)
	}
}

func TestRoznicaSil(t *testing.T) {
	s := map[string]float64{"EUR": 4, "JPY": -3}
	if r, ok := roznicaSil("EURJPY=X", "wzrost", s); !ok || math.Abs(r-7) > 1e-9 {
		t.Errorf("kupno EURJPY: %v %v", r, ok)
	}
	if r, _ := roznicaSil("EURJPY=X", "spadek", s); math.Abs(r+7) > 1e-9 {
		t.Errorf("sprzedaż EURJPY: %v", r)
	}
	if _, ok := roznicaSil("EURCHF=X", "wzrost", s); ok {
		t.Error("brak CHF – nie powinno być wyniku")
	}
}

func TestScenariuszUdzial(t *testing.T) {
	var s Scenariusz
	s.pkt("a", true)
	s.pkt("b", false)
	s.pkt("c", true)
	s.pkt("d", true)
	if s.Udzial() != 0.75 || ocenaScen(s) != "prawie gotowy" {
		t.Errorf("udział %.2f, ocena %s", s.Udzial(), ocenaScen(s))
	}
}
