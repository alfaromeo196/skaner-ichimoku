package main

import (
	"strings"
	"testing"
	"time"
)

func TestRejestrSytuacji(t *testing.T) {
	r := &RejestrSytuacji{}
	dzien := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	t1, _ := tygodnieOd(dzien(14)) // pon 14.12 – pt 18.12
	eur := Sytuacja{Symbol: "EURUSD=X", Kier: "wzrost", Akcja: "KUP", Cena: 1.1, SL: 1.09, Od: dzien(14), Ost: dzien(14), Stan: "aktywna"}
	// poniedziałek: nowa
	nowe := r.aktualizuj([]Sytuacja{eur}, nil, t1, dzien(14), dzien(14))
	if len(nowe) != 1 || r.OstatniaNowa.IsZero() {
		t.Fatalf("pon: oczekiwano 1 nowej, jest %d", len(nowe))
	}
	// wtorek: ta sama – nie nowa
	e2 := eur
	e2.Od, e2.Ost, e2.Cena = dzien(15), dzien(15), 1.101
	if n := r.aktualizuj([]Sytuacja{e2}, nil, t1, dzien(15), dzien(15)); len(n) != 0 || r.Lista[0].Cena != 1.101 || !r.Lista[0].Od.Equal(dzien(14)) {
		t.Errorf("wt: nie powinna być nowa (%d), poziomy odświeżone, data pojawienia bez zmian: %+v", len(n), r.Lista[0])
	}
	// środa: pojawia się USDJPY, EURUSD znika
	jpy := Sytuacja{Symbol: "USDJPY=X", Kier: "spadek", Akcja: "SPRZEDAJ", Od: dzien(16), Ost: dzien(16), Stan: "aktywna"}
	n := r.aktualizuj([]Sytuacja{jpy}, map[string]string{"EURUSD=X": "brakuje: wykres 4h nie potwierdza"}, t1, dzien(16), dzien(16))
	if len(n) != 1 || n[0].Symbol != "USDJPY=X" {
		t.Errorf("śr: oczekiwano nowej USDJPY: %+v", n)
	}
	if r.Lista[0].Stan != "nieaktualna" || !strings.Contains(r.Lista[0].Powod, "4h") {
		t.Errorf("śr: EURUSD powinna być nieaktualna z powodem: %+v", r.Lista[0])
	}
	html := sytuacjeHTML(r, t1, dzien(16))
	if !strings.Contains(html, "NOWA") || !strings.Contains(html, "nieaktualna od") {
		t.Error("HTML bez oznaczeń NOWA / nieaktualna")
	}
	// następny tydzień: nieaktualne usunięte, aktywne przeniesione
	t2, _ := tygodnieOd(dzien(21))
	j2 := jpy
	j2.Ost = dzien(21)
	r.aktualizuj([]Sytuacja{j2}, nil, t2, dzien(21), dzien(21))
	if len(r.Lista) != 1 || r.Lista[0].Symbol != "USDJPY=X" || r.Tydzien != "2026-12-21" {
		t.Errorf("nowy tydzień: %+v", r.Lista)
	}
}
