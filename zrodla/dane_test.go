package main

import (
	"testing"
	"time"
)

func TestZlozDzienne17NY(t *testing.T) {
	// tydzień ze zmianą czasu w USA: niedziela 1.11.2026 (EDT → EST)
	start := time.Date(2026, 11, 1, 17, 0, 0, 0, strefaNY)  // niedziela 17:00 NY – otwarcie tygodnia
	koniec := time.Date(2026, 11, 6, 17, 0, 0, 0, strefaNY) // piątek 17:00 NY – zamknięcie
	var godz []swiecaH
	i := 0
	for tt := start; tt.Before(koniec); tt = tt.Add(time.Hour) {
		v := 1.0 + float64(i)*0.001
		godz = append(godz, swiecaH{tt.UTC(), v, v + 0.0005, v - 0.0005, v + 0.0002})
		i++
	}
	// pojedyncze notowanie w sobotę – ma zostać pominięte
	godz = append(godz, swiecaH{time.Date(2026, 11, 7, 10, 0, 0, 0, strefaNY).UTC(), 9, 9, 9, 9})
	d := zlozDzienne(godz)
	if len(d) != 5 {
		t.Fatalf("oczekiwano 5 świec (pon–pt), jest %d: %+v", len(d), d)
	}
	for k, dzien := range []int{2, 3, 4, 5, 6} {
		if d[k].Data.Day() != dzien || d[k].Data.Month() != time.November {
			t.Errorf("świeca %d ma datę %s", k, d[k].Data.Format("2006-01-02"))
		}
	}
	// poniedziałek zaczyna się od niedzielnego otwarcia (pierwsza świeca godzinowa)
	if d[0].O != godz[0].o {
		t.Errorf("otwarcie poniedziałku %.4f, oczekiwano %.4f", d[0].O, godz[0].o)
	}
	// każdy dzień = 24 świece godzinowe; zamknięcie piątku = ostatnia świeca przed 17:00
	if d[4].C != godz[len(godz)-2].c {
		t.Errorf("zamknięcie piątku %.4f, oczekiwano %.4f", d[4].C, godz[len(godz)-2].c)
	}
	if got := koniecDnia(d[4].Data).In(time.UTC).Hour(); got != 22 {
		t.Errorf("koniec piątku 6.11 (EST) powinien wypaść o 22:00 UTC, jest %d", got)
	}
}

func TestParsujOanda(t *testing.T) {
	js := `{"instrument":"EUR_USD","granularity":"D","candles":[
	{"complete":true,"volume":1,"time":"2026-12-02T22:00:00.000000000Z","mid":{"o":"1.16000","h":"1.16500","l":"1.15800","c":"1.16300"}},
	{"complete":false,"volume":1,"time":"2026-12-03T22:00:00.000000000Z","mid":{"o":"1.16300","h":"1.16900","l":"1.16100","c":"1.16700"}}]}`
	s, err := parsujOanda([]byte(js), "M")
	if err != nil || len(s) != 2 {
		t.Fatalf("błąd: %v %+v", err, s)
	}
	if s[0].Data.Format("2006-01-02") != "2026-12-03" || s[1].Data.Format("2006-01-02") != "2026-12-04" {
		t.Errorf("złe daty dni handlowych: %s, %s", s[0].Data.Format("2006-01-02"), s[1].Data.Format("2006-01-02"))
	}
	if s[1].H != 1.169 {
		t.Errorf("zły szczyt: %v", s[1].H)
	}
}
