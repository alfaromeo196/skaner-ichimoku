package main

// Obsługa interwału analizy: D1 (świece dzienne) albo H4 (świece 4-godzinne).
// Świece H4 są wyrównane jak u brokerów i na TradingView do 17:00 czasu nowojorskiego:
// 17:00, 21:00, 01:00, 05:00, 09:00, 13:00 NY (w Polsce zwykle 23:00, 03:00, 07:00, 11:00, 15:00, 19:00).

import (
	"strings"
	"time"
)

// domyślny interwał programu; wersję H4 kompiluje się z: -ldflags "-X main.domyslnyInterwal=H4"
var domyslnyInterwal = "D1"

var interwal = "D1"
var fmtDaty = "2006-01-02"

var strefaPL = func() *time.Location {
	l, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		return time.Local
	}
	return l
}()

func ustawInterwal(i string) {
	interwal = "D1"
	fmtDaty = "2006-01-02"
	if strings.EqualFold(strings.TrimSpace(i), "H4") {
		interwal = "H4"
		fmtDaty = "2006-01-02 15:04"
	}
}

func jestH4() bool { return interwal == "H4" }

func etykietaInterwalu() string { return interwal }

func tvInterwal() string {
	if jestH4() {
		return "240"
	}
	return "D"
}

func nazwaWyzszego() string {
	if jestH4() {
		return "D1"
	}
	return "W1"
}

// czy rynek FX jest zamknięty w chwili t (piątek 17:00 NY – niedziela 17:00 NY)
func rynekZamkniety(t time.Time) bool {
	if dzienBezNotowan(dzienHandlowy(t)) {
		return true
	}
	ny := t.In(strefaNY)
	switch ny.Weekday() {
	case time.Saturday:
		return true
	case time.Friday:
		return ny.Hour() >= 17
	case time.Sunday:
		return ny.Hour() < 17
	}
	return false
}

// przesuwa czas o n świec w przód (D1: dni robocze, H4: kolejne świece 4h z pominięciem weekendu)
func dodajSwiece(t time.Time, n int) time.Time {
	if !jestH4() {
		return dodajDniRobocze(t, n)
	}
	for n > 0 {
		t = t.Add(4 * time.Hour)
		if !rynekZamkniety(t) {
			n--
		}
	}
	return t
}

// początek świecy H4 dla chwili t (granice: godziny NY ≡ 1 mod 4, czyli 1, 5, 9, 13, 17, 21)
func poczatekH4(t time.Time) time.Time {
	ny := t.In(strefaNY).Truncate(time.Hour)
	przes := (ny.Hour() - 1 + 24) % 4
	return ny.Add(-time.Duration(przes) * time.Hour)
}

// składa świece godzinowe w świece 4h
func zlozH4(godz []swiecaH) []Swieca {
	var out []Swieca
	for _, g := range godz {
		if rynekZamkniety(g.t) {
			continue
		}
		start := poczatekH4(g.t).In(strefaPL)
		if n := len(out); n > 0 && out[n-1].Data.Equal(start) {
			s := &out[n-1]
			if g.h > s.H {
				s.H = g.h
			}
			if g.l < s.L {
				s.L = g.l
			}
			s.C = g.c
			continue
		}
		out = append(out, Swieca{start, g.o, g.h, g.l, g.c})
	}
	return out
}

// koniec świecy rozpoczętej w chwili start
func koniecSwiecy(start time.Time) time.Time {
	if jestH4() {
		return start.Add(4 * time.Hour)
	}
	return koniecDnia(start)
}

func formatOsi(t time.Time) string {
	if jestH4() {
		return t.Format("02.01 15h")
	}
	return t.Format("02.01.06")
}

// najbliższy termin skanu H4: 5 minut po zamknięciu świecy
func nastepnySkanH4(teraz time.Time) time.Time {
	t := poczatekH4(teraz).Add(4*time.Hour + 5*time.Minute)
	for !t.After(teraz) || rynekZamkniety(t.Add(-6*time.Minute)) {
		t = t.Add(4 * time.Hour)
	}
	return t
}
