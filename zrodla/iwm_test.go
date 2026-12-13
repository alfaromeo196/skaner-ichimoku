package main

import (
	"math"
	"testing"
	"time"
)

func TestKlasyfikuj(t *testing.T) {
	przypadki := map[int]int{26: 3, 51: 3, 25: 2, 37: 2, 31: 1, 62: 1, 48: 0, 110: 0}
	for c, sila := range przypadki {
		if k := klasyfikuj(c); k.Sila != sila {
			t.Errorf("klasyfikuj(%d) = %+v, oczekiwano siły %d", c, k, sila)
		}
	}
	if k := klasyfikuj(31); k.Liczba != 33 {
		t.Errorf("31 powinno być w tolerancji 33, jest %+v", k)
	}
}

// przykład z instrukcji: |AB| = 8, |BC| = 17, |AC| = 24 → T2 na 31. świecy od A, w tolerancji 33 (30–37)
func TestLiniaT2PrzykladZInstrukcji(t *testing.T) {
	d := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	var s []Swieca
	for i := 0; i < 60; i++ {
		s = append(s, Swieca{dodajDniRobocze(d, i), 1, 1.1, 0.9, 1})
	}
	w := &Wykres{S: s}
	P := func(i int, typ byte) Pivot { return Pivot{i, s[i].Data, 1, typ, true} }
	A, B, C := P(0, 'L'), P(7, 'H'), P(23, 'L')
	if dlug(A, B) != 8 || dlug(B, C) != 17 || dlug(A, C) != 24 {
		t.Fatalf("złe długości: %d %d %d", dlug(A, B), dlug(B, C), dlug(A, C))
	}
	for _, l := range liniiT(Pomiar{true, A, B, C, false, "wzrost"}, w) {
		if l.Nazwa == "T2" {
			if l.OdA != 31 || l.Klasa.Liczba != 33 || l.Klasa.Sila != 1 {
				t.Errorf("T2: od A %d, klasa %+v; oczekiwano 31 w tolerancji 33", l.OdA, l.Klasa)
			}
			return
		}
	}
	t.Fatal("brak linii T2")
}

func TestCzABD(t *testing.T) {
	A := Pivot{Idx: 0, Cena: 90}
	B := Pivot{Idx: 10, Cena: 95}
	// D = 98: N → C = 98 − 5 = 93; NT → C = (98+90)/2 = 94; V → C = 95 − 3 = 92
	var got []float64
	for _, c := range cZABD(A, B, 98, "test", "wzrost") {
		got = append(got, c.Cena)
	}
	if len(got) != 3 {
		t.Fatalf("oczekiwano 3 poziomów C, jest %v", got)
	}
	for _, v := range []float64{93, 94, 92} {
		ok := false
		for _, g := range got {
			if math.Abs(g-v) < 1e-9 {
				ok = true
			}
		}
		if !ok {
			t.Errorf("brak poziomu C = %v w %v", v, got)
		}
	}
}

func TestNogiKyushu(t *testing.T) {
	var s []Swieca
	d := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 40; i++ { // 40 sesji wzrostów, potem 2 silne spadki
		v := 1 + float64(i)*0.01
		s = append(s, Swieca{d, v, v + 0.005, v - 0.005, v + 0.004})
	}
	k := nogiKyushu(s, 9)
	if !k.Jest || k.Kolor != "biały" || k.Seria < 20 {
		t.Fatalf("oczekiwano długiej białej serii, jest %+v", k)
	}
	s = append(s, Swieca{d, 1.3, 1.3, 1.0, 1.0}, Swieca{d, 1.0, 1.0, 0.9, 0.9})
	k = nogiKyushu(s, 9)
	if k.Kolor != "czarny" || !k.Zmiana {
		t.Errorf("oczekiwano zmiany na czarny po długiej serii, jest %+v", k)
	}
}

func TestHistoriaFalN(t *testing.T) {
	d := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	var s []Swieca
	for i := 0; i < 40; i++ {
		s = append(s, Swieca{dodajDniRobocze(d, i), 1, 1.01, 0.99, 1})
	}
	w := &Wykres{S: s, ATR: make([]float64, 40)}
	for i := range w.ATR {
		w.ATR[i] = 0.5
	}
	P := func(i int, c float64, typ byte) Pivot { return Pivot{i, s[i].Data, c, typ, true} }
	// fala N wzrostowa A90 B95 C93, D = 98 (cel N)
	piv := []Pivot{P(0, 90, 'L'), P(8, 95, 'H'), P(14, 93, 'L'), P(25, 98, 'H')}
	h := historiaFal(piv, w, 1)
	if len(h.Fale) != 1 || h.Fale[0].Typ != "N" || h.Fale[0].TrafCel != "N" {
		t.Fatalf("oczekiwano fali N z trafionym celem N, jest %+v", h.Fale)
	}
	if len(h.Impulsy) != 2 {
		t.Errorf("oczekiwano 2 impulsów (AB i CD), jest %d", len(h.Impulsy))
	}
}
