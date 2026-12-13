package main

// Plan tygodnia (D1): co robić w bieżącym tygodniu i co przygotować na następny.
// „Bieżący tydzień” to tydzień najbliższej świecy – po piątkowym skanie jest to już następny poniedziałek.

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"
)

type tydzien struct{ od, do time.Time }

func (t tydzien) zawiera(d time.Time) bool {
	d0 := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	return !d0.Before(t.od) && !d0.After(t.do)
}

func (t tydzien) opis() string {
	return fmt.Sprintf("%s – %s", t.od.Format("02.01"), t.do.Format("02.01.2006"))
}

func tygodnieOd(nastepna time.Time) (tydzien, tydzien) {
	d := time.Date(nastepna.Year(), nastepna.Month(), nastepna.Day(), 0, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Monday {
		d = d.AddDate(0, 0, -1)
	}
	t1 := tydzien{d, d.AddDate(0, 0, 4)}
	t2 := tydzien{d.AddDate(0, 0, 7), d.AddDate(0, 0, 11)}
	return t1, t2
}

type zdarzenieDnia struct {
	data  time.Time
	tekst string
	mocne bool
}

// dni zmiany pary w danym tygodniu
func dniZmianyW(w *Wynik, t tydzien) []zdarzenieDnia {
	m := map[string]*zdarzenieDnia{}
	var kol []string
	dodaj := func(d time.Time, txt string) {
		if !t.zawiera(d) {
			return
		}
		k := d.Format("2006-01-02")
		if m[k] == nil {
			m[k] = &zdarzenieDnia{data: d, tekst: txt}
			kol = append(kol, k)
			return
		}
		if !strings.Contains(m[k].tekst, txt) {
			m[k].tekst += ", " + txt
			m[k].mocne = true
		}
	}
	for _, p := range w.Czas.PlusDni {
		if p > 0 {
			dodaj(dodajSwiece(w.Data, p), "Henka-Bi")
		}
	}
	for _, l := range w.IWM.LinieT {
		if l.Wazna && l.Plus > 0 {
			dodaj(l.Data, l.Nazwa)
		}
	}
	var out []zdarzenieDnia
	for _, k := range kol {
		out = append(out, *m[k])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].data.Before(out[j].data) })
	return out
}

func listaDni(z []zdarzenieDnia) string {
	var s []string
	for _, x := range z {
		t := dniTyg[x.data.Weekday()] + " " + x.data.Format("02.01") + " (" + x.tekst + ")"
		if x.mocne {
			t = "<b>" + html.EscapeString(t) + "</b>"
		} else {
			t = html.EscapeString(t)
		}
		s = append(s, t)
	}
	return strings.Join(s, ", ")
}

func para(w *Wynik) string { return strings.TrimSuffix(w.Symbol, "=X") }

// data ważności zlecenia z liczby świec
func waznoscData(w *Wynik) time.Time { return dodajSwiece(w.Data, terminSwiec(w)) }

func planTygodniaHTML(wyniki []Wynik, pozycje []Pozycja, cfg Konfig, teraz time.Time) string {
	if len(wyniki) == 0 {
		return ""
	}
	e := html.EscapeString
	ost := wyniki[0].Data
	for _, w := range wyniki {
		if w.Data.After(ost) {
			ost = w.Data
		}
	}
	nast := dodajSwiece(ost, 1)
	t1, t2 := tygodnieOd(nast)
	wg := map[string]*Wynik{}
	for i := range wyniki {
		wg[wyniki[i].Symbol] = &wyniki[i]
	}
	wazne := map[string]bool{} // pary z działaniem, pozycją albo planem – zawsze w kalendarzu
	var b strings.Builder
	fmt.Fprintf(&b, "<div class='plan'><h2 id='plan'>Plan tygodnia – D1</h2><p class='mn'>Na podstawie skanu po świecy z %s. Najbliższa świeca: %s %s.</p>",
		ost.Format("02.01.2006"), dniTyg[nast.Weekday()], nast.Format("02.01"))

	// ---------------------------------------------------------------- ten tydzień
	fmt.Fprintf(&b, "<h3>Ten tydzień: %s</h3>", t1.opis())
	sekcja := func(tytul string, wiersze []string, pusto string) {
		fmt.Fprintf(&b, "<p class='pl-t'><b>%s</b></p>", tytul)
		if len(wiersze) == 0 {
			fmt.Fprintf(&b, "<p class='mn'>%s</p>", pusto)
			return
		}
		b.WriteString("<ul class='pl'>")
		for _, w := range wiersze {
			b.WriteString("<li>" + w + "</li>")
		}
		b.WriteString("</ul>")
	}
	// 1. wejścia teraz
	var teraz1 []string
	for i := range wyniki {
		w := &wyniki[i]
		d := w.Decyzja
		if (d.Akcja != "KUP" && d.Akcja != "SPRZEDAJ") || !d.Poziomy {
			continue
		}
		t := fmt.Sprintf("<b>%s</b> <span class='ak %s'>%s</span> przy otwarciu %s – SL %s", e(para(w)), d.klasa(), e(d.Akcja), dniTyg[nast.Weekday()], f5(d.SL))
		if len(d.TP) > 0 {
			t += ", TP1 " + f5(d.TP[0].Cena)
		}
		if d.Loty >= cfg.MinLot {
			t += fmt.Sprintf(", %.2f lota", d.Loty)
		}
		if s := strings.TrimPrefix(d.Scen, " · "); s != "" {
			t += " <small>(" + e(s) + ")</small>"
		}
		if z := dniZmianyW(w, t1); len(z) > 0 {
			t += "<br><small>Dni zmiany w tym tygodniu: " + listaDni(z) + " – tego dnia sprawdź pozycję.</small>"
		}
		teraz1 = append(teraz1, t)
		wazne[w.Symbol] = true
	}
	sekcja("1. Wejścia na początek tygodnia", teraz1, "Brak sygnałów KUP/SPRZEDAJ – nie otwieraj nowych pozycji na siłę.")

	// 2. zlecenia oczekujące i alerty
	var ocz []string
	for i := range wyniki {
		w := &wyniki[i]
		d := w.Decyzja
		if !strings.HasPrefix(d.Akcja, "CZEKAJ") {
			continue
		}
		var t string
		switch {
		case d.Akcja == "CZEKAJ NA H4":
			t = fmt.Sprintf("<b>%s</b> <span class='ak cz'>CZEKAJ NA H4</span> – sygnał D1 %s jest, brak zgody wykresu 4h. Sprawdzaj H4 codziennie; po potwierdzeniu wejście wg karty.",
				e(para(w)), e(akcjaKier(d.Kier)))
		case zLimitem(d):
			wd := waznoscData(w)
			kiedy := "ważne do " + dniTyg[wd.Weekday()] + " " + wd.Format("02.01")
			if t1.zawiera(wd) {
				kiedy += " (wygasa w tym tygodniu)"
			} else {
				kiedy += " (przechodzi na następny tydzień)"
			}
			t = fmt.Sprintf("<b>%s</b> <span class='ak cz'>%s</span> %s, SL %s – %s", e(para(w)), e(d.Zlecenie), f5(d.Cena), f5(d.SL), kiedy)
		case d.Poziomy:
			t = fmt.Sprintf("<b>%s</b> <span class='ak cz'>alert</span> strefa %s (%s) – wejście dopiero po świecy odwrotu w strefie", e(para(w)), f5(d.Cena), e(akcjaKier(d.Kier)))
		default:
			continue
		}
		if z := dniZmianyW(w, t1); len(z) > 0 {
			t += "<br><small>Dni zmiany: " + listaDni(z) + " – w te dni najczęściej kończy się korekta.</small>"
		}
		ocz = append(ocz, t)
		wazne[w.Symbol] = true
	}
	sekcja("2. Zlecenia oczekujące i alerty", ocz, "Brak.")

	// 3. otwarte pozycje
	var otw []string
	for _, p := range pozycje {
		if !p.Otwarta || p.Oczekuje { // zlecenia oczekujące są w punkcie 2
			continue
		}
		wazne[p.Symbol] = true
		w := wg[p.Symbol]
		stan := "otwarta"
		if p.Oczekuje {
			stan = "zlecenie LIMIT czeka"
		} else if p.TP1 {
			stan = "po TP1, stop na wejściu"
		}
		t := fmt.Sprintf("<b>%s</b> %s (%s) – wejście %s, stop %s", e(strings.TrimSuffix(p.Symbol, "=X")), e(akcjaKier(p.Kier)), stan, f5(p.Wejscie), f5(p.SL))
		if p.NowySL != 0 && p.NowySL != p.SL {
			t += ", <b>przesuń stop na " + f5(p.NowySL) + "</b>"
		}
		if len(p.Rady) > 0 {
			t += "<br><small>" + e(p.Rady[0]) + "</small>"
		}
		if w != nil {
			if z := dniZmianyW(w, t1); len(z) > 0 {
				t += "<br><small>Dni zmiany: " + listaDni(z) + "</small>"
			}
		}
		otw = append(otw, t)
	}
	if len(otw) > 0 {
		sekcja("3. Otwarte pozycje (z dziennika)", otw, "")
	}

	// 4. kalendarz tygodnia – najważniejsze dni
	kalendarz := func(t tydzien) {
		dni := map[string][]string{}
		for i := range wyniki {
			w := &wyniki[i]
			for _, z := range dniZmianyW(w, t) {
				if !wazne[w.Symbol] && !z.mocne {
					continue
				}
				k := z.data.Format("2006-01-02")
				n := para(w)
				if z.mocne {
					n = "<b>" + e(n) + "</b>"
				} else {
					n = e(n)
				}
				dni[k] = append(dni[k], n)
			}
		}
		b.WriteString("<table class='pl-kal'><tr>")
		for d := t.od; !d.After(t.do); d = d.AddDate(0, 0, 1) {
			fmt.Fprintf(&b, "<th>%s %s</th>", dniTyg[d.Weekday()], d.Format("02.01"))
		}
		b.WriteString("</tr><tr>")
		for d := t.od; !d.After(t.do); d = d.AddDate(0, 0, 1) {
			l := dni[d.Format("2006-01-02")]
			if len(l) == 0 {
				b.WriteString("<td class='mn'>—</td>")
			} else {
				b.WriteString("<td>" + strings.Join(l, "<br>") + "</td>")
			}
		}
		b.WriteString("</tr></table><p class='mn'>Pary z wejściem, zleceniem, pozycją lub planem oraz inne pary, gdy dzień zmiany wskazuje kilka metod naraz (pogrubione). W te dni ruch często się odwraca albo przyspiesza.</p>")
	}
	// pary z planów na następny tydzień też są ważne dla kalendarza – kalendarz bieżącego tygodnia rysujemy po ich ustaleniu
	kalendarz1 := func() {
		b.WriteString("<p class='pl-t'><b>Dni zmiany w tym tygodniu</b></p>")
		kalendarz(t1)
	}

	// ---------------------------------------------------------------- następny tydzień
	var plany []string
	for i := range wyniki {
		w := &wyniki[i]
		d := w.Decyzja
		z2 := dniZmianyW(w, t2)
		kier := kierWyniku(w)
		if kier == "" {
			continue
		}
		best, jest := scenDlaDecyzji(w)
		udzial := 0.0
		if jest {
			udzial = best.Udzial()
		}
		var t string
		switch {
		// korekta w trendzie – koniec korekty (punkt C) możliwy w dniu zmiany
		case (w.Cena.Uklad == "korekta w toku" || (w.Plan.Jest && (w.Plan.Typ == "po korekcie" || w.Plan.Typ == "czekaj"))) && w.Fale.Kierunek == kier && !w.Fale.Sandan:
			t = fmt.Sprintf("<b>%s</b> – trwa korekta w trendzie %s.", e(para(w)), e(map[string]string{"wzrost": "wzrostowym", "spadek": "spadkowym"}[kier]))
			if w.Plan.Jest && w.Plan.Wejscie != 0 {
				t += fmt.Sprintf(" Strefa wejścia ok. %s, unieważnienie za %s.", f5(w.Plan.Wejscie), f5(w.Plan.Uniewaznienie))
			}
			if len(z2) > 0 {
				t += " Możliwy koniec korekty (punkt C) w dniu zmiany: " + listaDni(z2) + "."
			}
			t += fmt.Sprintf(" Plan: %s po świecy odwrotu w strefie.", e(akcjaKier(kier)))
		// A-B-C gotowe, czeka na wybicie B
		case w.Cena.Uklad == "A-B-C" && w.Cena.Kier == kier && !w.Cena.WybicieB && d.Akcja != "KUP" && d.Akcja != "SPRZEDAJ":
			t = fmt.Sprintf("<b>%s</b> – układ A-B-C %s gotowy, brak wybicia B (%s).", e(para(w)), e(map[string]string{"wzrost": "wzrostowy", "spadek": "spadkowy"}[kier]), f5(w.Cena.B.Cena))
			if c := w.Cena.NastepnyCel; c != nil {
				t += fmt.Sprintf(" Jeśli świeca zamknie się za B – %s, cel %s %s.", e(akcjaKier(kier)), e(c.Nazwa), f5(c.Cena))
			}
			if len(z2) > 0 {
				t += " Dni zmiany: " + listaDni(z2) + "."
			}
		// lista kontrolna prawie gotowa
		case udzial >= 0.6 && d.Akcja == "NIC":
			t = fmt.Sprintf("<b>%s</b> – scenariusz „%s” w budowie (%d/%d). Obserwuj brakujące warunki w karcie.", e(para(w)), e(best.Nazwa), best.Spelnione, best.Wszystkie)
			if len(z2) > 0 {
				t += " Dni zmiany: " + listaDni(z2) + "."
			}
		// zbliżanie do celu w dniu zmiany – możliwa realizacja/zwrot
		case w.Cena.NastepnyCel != nil && len(z2) > 0 && w.wyk != nil && len(w.wyk.ATR) > 0 &&
			math.Abs(w.Cena.NastepnyCel.Cena-w.Zamkniecie) <= 3*w.wyk.ATR[len(w.wyk.ATR)-1]:
			c := w.Cena.NastepnyCel
			t = fmt.Sprintf("<b>%s</b> – cena blisko celu %s %s, a w przyszłym tygodniu wypada dzień zmiany (%s). Możliwy koniec ruchu – czas na realizację zysku, nie na nowe wejście.",
				e(para(w)), e(c.Nazwa), f5(c.Cena), listaDni(z2))
		default:
			continue
		}
		plany = append(plany, t)
		wazne[w.Symbol] = true
	}
	for i := range wyniki {
		w := &wyniki[i]
		if zLimitem(w.Decyzja) && t2.zawiera(waznoscData(w)) {
			plany = append(plany, fmt.Sprintf("<b>%s</b> – zlecenie %s %s nadal ważne (do %s).", e(para(w)), e(w.Decyzja.Zlecenie), f5(w.Decyzja.Cena), waznoscData(w).Format("02.01")))
		}
	}
	kalendarz1()
	fmt.Fprintf(&b, "<h3>Plany na następny tydzień: %s</h3>", t2.opis())
	if len(plany) == 0 {
		b.WriteString("<p class='mn'>Brak par, które zapowiadają się na następny tydzień. Plan odświeży się po kolejnym skanie.</p>")
	} else {
		b.WriteString("<ul class='pl'>")
		for _, p := range plany {
			b.WriteString("<li>" + p + "</li>")
		}
		b.WriteString("</ul>")
	}
	b.WriteString("<p class='pl-t'><b>Dni zmiany w następnym tygodniu</b></p>")
	kalendarz(t2)
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>Plan powstaje z ostatniego skanu D1 i zmienia się codziennie – " +
		"traktuj „następny tydzień” jako listę par do obserwacji, nie gotowe zlecenia. Zasada Kei: kierunek z fal, moment z dni zmiany (czas jest najważniejszy), cel z zasięgów cenowych. " +
		"Korekty często kończą się w dniu zmiany – dlatego przy parach w korekcie podane są te daty. Kalendarz nie obejmuje danych makroekonomicznych (NFP, decyzje banków centralnych). " +
		"To nie jest rekomendacja inwestycyjna.</div></details></div>")
	return b.String()
}

const stylPlan = `
.plan h3{margin:18px 0 6px;font-size:18px}
.pl-t{margin:12px 0 4px}
ul.pl{margin:4px 0 8px;padding-left:20px}
ul.pl li{margin:6px 0}
ul.pl small{color:#4a5260}
table.pl-kal{border-collapse:collapse;width:100%;font-size:13.5px;margin:4px 0}
table.pl-kal th,table.pl-kal td{border:1px solid #e1e4e9;padding:5px 6px;text-align:center;vertical-align:top}
table.pl-kal th{background:#f3f5f8}
`

// w raporcie w trybie początkującym plan (z pomysłem) jest już na górze – w pełnym widoku nie powtarzamy go
func planTygodniaPelny(plan string, cfg Konfig) string {
	if cfg.TrybPoczatkujacy {
		return ""
	}
	return plan
}
