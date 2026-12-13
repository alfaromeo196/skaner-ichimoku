package main

// 5.3 – zakładka „Wyniki” i niedzielne podsumowanie tygodnia.
// Źródła: Twoje transakcje (moje_pozycje.json), sygnały skanera śledzone w dziennikach D1 i H4
// oraz historia sytuacji (pomysł / sygnał), żeby porównać, czy pełne warunki pomysłu dają lepszy wynik.

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type HistSyt struct {
	Symbol  string    `json:"symbol"`
	Kier    string    `json:"kierunek"`
	Rodzaj  string    `json:"rodzaj"`
	Od      time.Time `json:"od_swiecy"`
	Wykryto time.Time `json:"wykryto"`
}

func plikHistorii(baza string) string { return filepath.Join(baza, "historia_sytuacji.json") }

func wczytajHistorie(baza string) []HistSyt {
	var h []HistSyt
	if b, err := os.ReadFile(plikHistorii(baza)); err == nil {
		json.Unmarshal(b, &h)
	}
	return h
}

func dopiszHistorie(baza string, nowe []Sytuacja) {
	if len(nowe) == 0 {
		return
	}
	h := wczytajHistorie(baza)
	for _, s := range nowe {
		h = append(h, HistSyt{s.Symbol, s.Kier, s.Rodzaj, s.Od, s.Wykryto})
	}
	if len(h) > 2000 {
		h = h[len(h)-2000:]
	}
	if b, err := json.MarshalIndent(h, "", " "); err == nil {
		os.WriteFile(plikHistorii(baza), b, 0o644)
	}
}

func wczytajDziennikPlik(baza, iv string) []Pozycja {
	var d Dziennik
	if b, err := os.ReadFile(filepath.Join(baza, "dziennik_sygnalow_"+iv+".json")); err == nil {
		json.Unmarshal(b, &d)
	}
	return d.Pozycje
}

// rodzaj sygnału z dziennika: pomysł / sygnał wg historii sytuacji (ta sama para, kierunek i świeca)
func rodzajPozycji(p Pozycja, h []HistSyt) string {
	r := ""
	for _, x := range h {
		if x.Symbol == p.Symbol && x.Kier == p.Kier && x.Od.Format("2006-01-02") == p.DataSygnalu.Format("2006-01-02") {
			if x.Rodzaj == "pomysł" {
				return "pomysł"
			}
			r = "sygnał"
		}
	}
	if r == "" {
		r = "inne"
	}
	return r
}

func statTransakcji(l []Transakcja) Statystyka {
	var s Statystyka
	szczyt, kap := 0.0, 0.0
	sort.SliceStable(l, func(i, j int) bool { return l[i].DataZamk.Before(l[j].DataZamk) })
	for _, t := range l {
		if t.Otwarta {
			continue
		}
		s.Ile++
		s.SumaR += t.R
		if t.R > 0 {
			s.Zyskowne++
		}
		kap += t.R
		szczyt = math.Max(szczyt, kap)
		s.MaksDD = math.Max(s.MaksDD, szczyt-kap)
	}
	return s
}

func wierszStat(b *strings.Builder, nazwa string, s Statystyka) {
	if s.Ile == 0 {
		fmt.Fprintf(b, "<tr><td>%s</td><td>0</td><td>–</td><td>–</td><td>–</td><td>–</td></tr>", html.EscapeString(nazwa))
		return
	}
	kl := "zysk"
	if s.SumaR < 0 {
		kl = "strata"
	}
	fmt.Fprintf(b, "<tr><td>%s</td><td>%d</td><td>%.0f%%</td><td>%+.2f</td><td class='%s'><b>%+.1f</b></td><td>%.1f</td></tr>",
		html.EscapeString(nazwa), s.Ile, s.Skut(), s.SrR(), kl, s.SumaR, s.MaksDD)
}

const naglStat = "<table class='wyn'><tr><th></th><th>Zamknięte</th><th>Zyskowne</th><th>Średnio R</th><th>Suma R</th><th>Najgorsza seria (R)</th></tr>"

func wynikiHTML(baza string, teraz time.Time) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString("<h1>Wyniki</h1><p class='mn'>R = wynik w jednostkach ryzyka (1 R = strata na stopie). Wynik +2 R przy ryzyku 50 PLN to +100 PLN. " +
		"Przy TP1 liczona jest połowa pozycji, reszta – na stopie przeniesionym na wejście albo na TP2.</p>")

	// Twoje transakcje
	m := wczytajTransakcje(baza)
	b.WriteString("<h2>Twoje transakcje</h2>")
	if len(m.Lista) == 0 {
		b.WriteString("<p>Brak zapisanych transakcji. Po wejściu napisz do bota <code>/wszedlem EURUSD</code> – skaner zapisze pozycję i będzie ją prowadził.</p>")
	} else {
		poR := map[string][]Transakcja{}
		for _, t := range m.Lista {
			poR[t.Rodzaj] = append(poR[t.Rodzaj], t)
		}
		b.WriteString(naglStat)
		wierszStat(&b, "Wszystkie", statTransakcji(append([]Transakcja{}, m.Lista...)))
		for _, r := range []string{"pomysł", "sygnał", "własna"} {
			if len(poR[r]) > 0 {
				wierszStat(&b, "– "+r, statTransakcji(poR[r]))
			}
		}
		b.WriteString("</table><table class='wyn'><tr><th>Para</th><th>Kierunek</th><th>Rodzaj</th><th>Wejście</th><th>Stop</th><th>TP1</th><th>Zamknięcie</th><th>Wynik</th></tr>")
		l := append([]Transakcja{}, m.Lista...)
		sort.SliceStable(l, func(i, j int) bool { return l[i].DataWejscia.After(l[j].DataWejscia) })
		for _, t := range l {
			zam, wyn := "otwarta", ""
			if !t.Otwarta {
				zam = t.DataZamk.In(strefaPL).Format("02.01") + " " + f5(t.CenaZamk) + " (" + t.Wynik + ")"
				wyn = fmt.Sprintf("%+.2f R", t.R)
			} else if t.TP1 {
				zam = "otwarta, TP1 ✔"
			}
			tp := ""
			if len(t.TP) > 0 {
				tp = f5(t.TP[0])
			}
			fmt.Fprintf(&b, "<tr><td><b>%s</b></td><td>%s</td><td>%s</td><td>%s %s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
				e(paraS(t.Symbol)), e(akcjaKier(t.Kier)), e(t.Rodzaj), t.DataWejscia.In(strefaPL).Format("02.01"), f5(t.Wejscie), f5(t.SLStart), tp, e(zam), wyn)
		}
		b.WriteString("</table>")
	}

	// sygnały skanera (śledzone automatycznie)
	h := wczytajHistorie(baza)
	b.WriteString("<h2>Sygnały skanera – śledzone automatycznie</h2><p class='mn'>Każdy sygnał KUP/SPRZEDAJ skaner sam „otwiera” na papierze i liczy, jak by się skończył " +
		"(stop, TP1 z przeniesieniem stopu, limit czasu). To pokazuje skuteczność metody niezależnie od tego, czy wchodziłeś.</p>")
	b.WriteString(naglStat)
	for _, iv := range []string{"D1", "H4"} {
		poz := wczytajDziennikPlik(baza, iv)
		og, _ := statystyka(append([]Pozycja{}, poz...))
		wierszStat(&b, iv+" – wszystkie", og)
		if iv == "D1" {
			grupy := map[string][]Pozycja{}
			for _, p := range poz {
				grupy[rodzajPozycji(p, h)] = append(grupy[rodzajPozycji(p, h)], p)
			}
			for _, r := range []string{"pomysł", "sygnał"} {
				s, _ := statystyka(grupy[r])
				wierszStat(&b, "D1 – "+r, s)
			}
		}
	}
	b.WriteString("</table><p class='mn'>Wniosek wyciągaj dopiero po co najmniej 20–30 zamkniętych sygnałach – przy kilku wynik jest przypadkowy. " +
		"Jeśli „pomysł” wyraźnie bije „sygnał”, trzymaj się samych pomysłów.</p>")

	// tygodnie
	type tyg struct {
		od      time.Time
		ileS    int
		pomysly int
		r       float64
		ileT    int
	}
	var tygodnie []tyg
	for k := 0; k < 8; k++ {
		od, _ := tygodnieOd(teraz.AddDate(0, 0, -7*k))
		t := tyg{od: od.od}
		do := od.od.AddDate(0, 0, 7)
		for _, x := range h {
			if !x.Wykryto.Before(od.od) && x.Wykryto.Before(do) {
				t.ileS++
				if x.Rodzaj == "pomysł" {
					t.pomysly++
				}
			}
		}
		for _, tr := range m.Lista {
			if !tr.Otwarta && !tr.DataZamk.Before(od.od) && tr.DataZamk.Before(do) {
				t.ileT++
				t.r += tr.R
			}
		}
		tygodnie = append(tygodnie, t)
	}
	b.WriteString("<h2>Ostatnie tygodnie</h2><table class='wyn'><tr><th>Tydzień</th><th>Sytuacje D1</th><th>w tym pomysły</th><th>Twoje zamknięte</th><th>Twój wynik</th></tr>")
	for _, t := range tygodnie {
		fmt.Fprintf(&b, "<tr><td>%s – %s</td><td>%d</td><td>%d</td><td>%d</td><td>%+.2f R</td></tr>", t.od.Format("02.01"), t.od.AddDate(0, 0, 4).Format("02.01"), t.ileS, t.pomysly, t.ileT, t.r)
	}
	b.WriteString("</table>")
	return b.String()
}

const stylWynikow = `
table.wyn{margin:8px 0 16px}table.wyn td,table.wyn th{padding:5px 9px}
td.zysk{color:#1f8a5b}td.strata{color:#c9392f}
`

// tekst niedzielnego podsumowania na Telegram
func podsumowanieTygodnia(baza string, teraz time.Time, adres string) string {
	od := teraz.AddDate(0, 0, -7)
	var b strings.Builder
	fmt.Fprintf(&b, "📊 <b>Podsumowanie tygodnia</b> (%s – %s)", od.In(strefaPL).Format("02.01"), teraz.In(strefaPL).Format("02.01"))
	ileS, pom := 0, 0
	var pary []string
	for _, x := range wczytajHistorie(baza) {
		if x.Wykryto.After(od) {
			ileS++
			if x.Rodzaj == "pomysł" {
				pom++
			}
			pary = append(pary, paraS(x.Symbol)+" "+akcjaKier(x.Kier))
		}
	}
	fmt.Fprintf(&b, "\nSytuacje D1: <b>%d</b> (pomysły: %d)", ileS, pom)
	if len(pary) > 0 && len(pary) <= 8 {
		b.WriteString(" – " + html_(strings.Join(pary, ", ")))
	}
	m := wczytajTransakcje(baza)
	ileT, sumR, otw := 0, 0.0, 0
	for _, t := range m.Lista {
		if t.Otwarta {
			otw++
		} else if t.DataZamk.After(od) {
			ileT++
			sumR += t.R
		}
	}
	fmt.Fprintf(&b, "\nTwoje transakcje: zamknięte %d, wynik <b>%+.2f R</b>, otwarte %d", ileT, sumR, otw)
	var tydz []Pozycja
	for _, p := range wczytajDziennikPlik(baza, "D1") {
		if !p.Otwarta && !p.Anulowana && p.DataZamk.After(od) {
			tydz = append(tydz, p)
		}
	}
	if s, _ := statystyka(tydz); s.Ile > 0 {
		fmt.Fprintf(&b, "\nSygnały skanera D1 (na papierze): zamknięte %d, zyskowne %.0f%%, suma %+.1f R", s.Ile, s.Skut(), s.SumaR)
	}
	var mk []string
	for _, w := range kalendarzMakro {
		if w.Waga == "High" && w.Czas.After(teraz) && w.Czas.Before(teraz.AddDate(0, 0, 7)) {
			mk = append(mk, fmt.Sprintf("%s %s (%s)", kiedyMakro(w.Czas), nazwaMakro(w), w.Waluta))
		}
	}
	if len(mk) > 0 {
		if len(mk) > 8 {
			mk = append(mk[:8], fmt.Sprintf("…i %d więcej", len(mk)-8))
		}
		b.WriteString("\n\n<b>Ważne publikacje w nowym tygodniu:</b>\n" + html_(strings.Join(mk, "\n")))
	}
	if adres != "" {
		b.WriteString("\n\nPlan tygodnia: " + adres + "plan.html · Wyniki: " + adres + "wyniki.html")
	}
	return b.String()
}
