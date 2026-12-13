package main

import (
	"testing"
	"time"
)

func TestZlozH4(t *testing.T) {
	ustawInterwal("H4")
	defer ustawInterwal("D1")
	// od niedzieli 17:00 NY (otwarcie) przez 30 godzin
	start := time.Date(2026, 12, 6, 17, 0, 0, 0, strefaNY)
	var godz []swiecaH
	for i := 0; i < 30; i++ {
		v := 1.0 + float64(i)*0.001
		godz = append(godz, swiecaH{start.Add(time.Duration(i) * time.Hour).UTC(), v, v + 0.0005, v - 0.0005, v + 0.0002})
	}
	s := zlozH4(godz)
	// 30 godzin = 7 pełnych świec 4h + 1 niepełna (2 h)
	if len(s) != 8 {
		t.Fatalf("oczekiwano 8 świec 4h, jest %d", len(s))
	}
	for i, x := range s {
		if h := x.Data.In(strefaNY).Hour(); (h-1+24)%4 != 0 {
			t.Errorf("świeca %d zaczyna się o %d:00 NY – poza siatką 17/21/01/05/09/13", i, h)
		}
	}
	if s[0].Data.In(strefaPL).Hour() != 23 || s[0].O != godz[0].o || s[0].C != godz[3].c {
		t.Errorf("pierwsza świeca: %s O=%.4f C=%.4f", s[0].Data.In(strefaPL), s[0].O, s[0].C)
	}
}

func TestDodajSwieceH4Weekend(t *testing.T) {
	ustawInterwal("H4")
	defer ustawInterwal("D1")
	// ostatnia świeca piątku: 13:00 NY; kolejna to niedziela 17:00 NY
	pt := time.Date(2026, 12, 11, 13, 0, 0, 0, strefaNY)
	n := dodajSwiece(pt, 1).In(strefaNY)
	if n.Weekday() != time.Sunday || n.Hour() != 17 {
		t.Errorf("po piątku 13:00 NY oczekiwano niedzieli 17:00 NY, jest %s", n)
	}
}

func TestNastepnySkanH4(t *testing.T) {
	ustawInterwal("H4")
	defer ustawInterwal("D1")
	teraz := time.Date(2026, 12, 7, 10, 30, 0, 0, strefaNY) // poniedziałek 10:30 NY
	n := nastepnySkanH4(teraz).In(strefaNY)
	if n.Hour() != 13 || n.Minute() != 5 {
		t.Errorf("oczekiwano 13:05 NY, jest %s", n)
	}
	sob := time.Date(2026, 12, 12, 10, 0, 0, 0, strefaNY) // sobota
	n = nastepnySkanH4(sob).In(strefaNY)
	if n.Weekday() != time.Sunday || n.Hour() != 21 || n.Minute() != 5 {
		t.Errorf("w weekend oczekiwano niedzieli 21:05 NY (zamknięcie pierwszej świecy), jest %s", n)
	}
}
