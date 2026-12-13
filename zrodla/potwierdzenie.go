package main

// Potwierdzenie wejścia z wykresu H4 w trybie D1: D1 wyznacza kierunek i strefę,
// H4 wskazuje moment wejścia (zakończona mała korekta i wybicie punktu B na H4)
// i daje ciaśniejszy stop przy tych samych celach D1.

import (
	"fmt"
	"html"
	"math"
	"strings"
	"time"
)

type PotwH4 struct {
	Jest    bool
	Stan    string // "potwierdza", "jest przeciwny", "nie daje sygnału"
	Opis    string
	Kier    string
	Wejscie bool // H4 daje wejście teraz
	Cena    float64
	SL      float64
	TP      []PoziomTP
	Ich     int
	Fale    string
	Uklad   string
	Swieca  time.Time
	SVG     string
}

// analiza tej samej pary na świecach 4h (wewnątrz skanu D1)
func analizaH4(sym, grupa string, cfg Konfig, csvDir string, teraz time.Time) (*Wynik, error) {
	poprz := interwal
	ustawInterwal("H4")
	defer ustawInterwal(poprz)
	var dane []Swieca
	var err error
	if csvDir != "" {
		dane, err = wczytajCSV(csvDir, sym+"_H4")
	} else {
		dane, _, err = pobierzDane(sym, cfg, "", teraz)
	}
	if err != nil {
		return nil, err
	}
	ic := cfg.Ichimoku
	if len(dane) < ic.SenkouB+ic.Kijun+10 {
		return nil, fmt.Errorf("za mało świec H4 (%d)", len(dane))
	}
	w := policzIchimoku(dane, ic, cfg.ZigzagATROkres)
	piv, trend := zigzag(w, cfg.ZigzagATRMnoz, strings.EqualFold(cfg.Pomiar, "Z"))
	wy := ocen(sym, grupa, w, piv, trend, cfg)
	if cfg.Wykresy {
		wy.SVG = rysujSVG(&wy, w, piv, 150)
	}
	return &wy, nil
}

func potwierdzenieH4(d1 *Wynik, h *Wynik, cfg Konfig) PotwH4 {
	r := PotwH4{Jest: true, Ich: h.Ich.Punkty, Fale: h.Fale.Struktura, Uklad: h.Cena.Uklad, Swieca: h.Data, SVG: h.SVG}
	kier := d1.Plan.Kier
	if kier == "" {
		kier = d1.Cena.Kier
	}
	if kier == "" {
		kier = d1.Fale.Kierunek
	}
	r.Kier = kier
	if kier == "" {
		r.Stan = "nie daje sygnału"
		r.Opis = "D1 nie ma kierunku – brak czego potwierdzać"
		return r
	}
	z := znakKier(kier)
	zgodneABC := h.Cena.Uklad == "A-B-C" && h.Cena.Kier == kier && h.Cena.WybicieB
	zgodneTrend := h.Fale.Kierunek == kier && h.Trend == kier && float64(h.Ich.Punkty)*z >= 3
	przeciwne := float64(h.Ich.Punkty)*z <= -3 || (h.Cena.Uklad == "A-B-C" && h.Cena.Kier != kier && float64(h.Ich.Punkty)*z <= -1)
	blokada := h.Fale.Sandan || (h.IWM.Warunki.Jest && h.IWM.Warunki.Pewna)
	switch {
	case (zgodneABC || zgodneTrend) && !blokada:
		r.Stan = "potwierdza"
		if zgodneABC {
			r.Opis = "na H4 zakończyła się korekta i cena wybiła punkt B w kierunku D1"
		} else {
			r.Opis = "na H4 trend i linie Ichimoku są zgodne z D1"
		}
	case przeciwne:
		r.Stan = "jest przeciwny"
		r.Opis = fmt.Sprintf("na H4 przeważa ruch przeciwny (Ichimoku %+d)", h.Ich.Punkty)
	default:
		r.Stan = "nie daje sygnału"
		r.Opis = "na H4 brak wyraźnego ruchu w kierunku D1"
		if blokada {
			r.Opis = "na H4 fala jest już zakończona (Sandan lub 3 warunki) – czekaj na nową"
		}
	}
	if r.Stan != "potwierdza" {
		return r
	}
	// wejście z H4 tylko w sytuacjach, w których D1 każe czekać – i tylko po zakończonej korekcie
	// z wybiciem punktu B na H4 (fala N na H4). Sama zgodność trendu i linii nie jest momentem wejścia.
	if !zgodneABC {
		r.Opis += "; na wejście z H4 czekaj na koniec korekty i wybicie punktu B na H4"
		return r
	}
	p := d1.Plan
	if !(p.Typ == "czekaj" || p.Typ == "po korekcie" || (p.Typ == "warunkowy" && float64(d1.Ich.Punkty)*z >= 3)) {
		return r
	}
	zamH4 := h.Zamkniecie
	if p.JestUniew && (zamH4-p.Uniewaznienie)*z <= 0 {
		return r
	}
	if p.Typ == "po korekcie" { // cena musi być w strefie końca korekty D1 (do 1 ATR od niej)
		atrD1 := math.Abs(p.Wejscie - p.SL) // przybliżenie skali D1: stop planu leży ≥ 1 ATR od wejścia
		if (zamH4-p.Wejscie)*z > atrD1 {
			r.Opis += "; cena jeszcze nie doszła do strefy wejścia D1"
			return r
		}
	}
	sl := h.Plan.SL
	if !(h.Plan.Jest && h.Plan.Kier == kier && (zamH4-sl)*z > 0) {
		return r // brak poprawnego stopu na H4
	}
	cele := d1.Cena.Cele
	if d1.Cena.Uklad != "A-B-C" && d1.IWM.Pomiar.Jest {
		pm := d1.IWM.Pomiar
		cele = celeCenowe(pm.A.Cena, pm.B.Cena, pm.C.Cena, kier)
	}
	if cele == nil {
		return r
	}
	tp := celePrzed(cele, zamH4, sl, kier, &d1.IWM)
	if len(tp) == 0 {
		return r
	}
	if tp[0].RR < cfg.MinRR {
		r.Opis += fmt.Sprintf("; zysk/ryzyko do celu D1 tylko %.2f", tp[0].RR)
		return r
	}
	r.Wejscie, r.Cena, r.SL, r.TP = true, zamH4, sl, tp
	r.Opis += fmt.Sprintf("; wejście z H4: stop za punktem C na H4, cele z D1 (zysk/ryzyko %.1f)", tp[0].RR)
	return r
}

func potwHTML(b *strings.Builder, w Wynik) {
	h := w.H4
	if !h.Jest {
		return
	}
	e := html.EscapeString
	tr := fmt.Sprintf("%s – %s · świeca H4 od %s · Ichimoku H4 %+d · fale H4: %s",
		strings.ToUpper(h.Stan[:1])+h.Stan[1:], h.Opis, h.Swieca.In(strefaPL).Format("2006-01-02 15:04"), h.Ich, h.Fale)
	if h.Wejscie {
		tr += fmt.Sprintf(" · WEJŚCIE: %s, SL %s", f5(h.Cena), f5(h.SL))
		for i, t := range h.TP {
			tr += fmt.Sprintf(", TP%d %s (%s, %.1f×R)", i+1, f5(t.Cena), t.Nazwa, t.RR)
		}
	}
	zn := "D1 wyznacza kierunek i strefę wejścia, a wykres 4h – moment. H4 „potwierdza”, gdy zakończyła się na nim mała korekta i cena wybiła punkt B " +
		"w kierunku D1 albo gdy trend i linie Ichimoku na H4 są zgodne z D1 (bez zakończonego Sandan i bez spełnionych 3 warunków końca fali). " +
		"Gdy D1 każe czekać (trend spóźniony albo korekta), a H4 potwierdza, skaner proponuje wejście z H4: stop za punktem C na H4, cele z D1. " +
		"Stop jest wtedy bliżej, więc przy tych samych celach stosunek zysku do ryzyka jest lepszy. Sygnał D1 bez potwierdzenia H4 trafia do „Czekaj na H4”."
	pozycja(b, "Potwierdzenie H4", tr, e(zn))
	if h.SVG != "" {
		fmt.Fprintf(b, "<details class='ins'><summary>Wykres H4</summary>%s</details>", h.SVG)
	}
}
