package main

// Wersja 4.2: jedna karta „Co dziś zrobić”. Przy każdej parze trzy odpowiedzi według Kei
// (kierunek – fale, kiedy – czas, dokąd – cena) i jedna akcja; po kliknięciu rozwija się
// lista kontrolna z wykresem.

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
)

type Odpowiedz struct{ Glowna, Opis string }

func dataZmiany(w *Wynik, plus int) string {
	d := dodajSwiece(w.Data, plus)
	if jestH4() {
		return dniTyg[d.Weekday()] + " " + d.Format("02.01 15:04")
	}
	return dniTyg[d.Weekday()] + " " + d.Format("02.01")
}

func pytanieKierunek(w *Wynik) Odpowiedz {
	ich := w.Ich.Punkty
	var o Odpowiedz
	z := 0.0
	switch w.Fale.Kierunek {
	case "wzrost":
		o.Glowna, z = "↑ wzrost", 1
	case "spadek":
		o.Glowna, z = "↓ spadek", -1
	default:
		o.Glowna = "→ bez kierunku"
	}
	var cz []string
	if w.Fale.Struktura != "" && !strings.EqualFold(w.Fale.Struktura, w.Fale.Kierunek) {
		cz = append(cz, w.Fale.Struktura)
	}
	cz = append(cz, fmt.Sprintf("linie Ichimoku %+d/5", ich))
	if z != 0 && float64(ich)*z < 0 {
		cz = append(cz, "linie przeciw falom – ostrożnie")
	}
	if w.Fale.Sandan {
		cz = append(cz, "3 fale N (Sandan) – trend dojrzały, możliwy zwrot")
	}
	o.Opis = strings.Join(cz, " · ")
	return o
}

func pytanieKiedy(w *Wynik) Odpowiedz {
	best := -1
	var co []string
	dodaj := func(p int, t string) {
		if p < 0 {
			return
		}
		switch {
		case best < 0 || p < best:
			best, co = p, []string{t}
		case p == best:
			co = append(co, t)
		}
	}
	for i, p := range w.Czas.PlusDni {
		t := "Henka-Bi"
		if i < len(w.Czas.Nadchodzace) && w.Czas.Nadchodzace[i] != "" {
			opis := w.Czas.Nadchodzace[i]
			if k := strings.Index(opis, "): "); k >= 0 { // bez daty – jest już w nagłówku
				opis = opis[k+3:]
			}
			t = "Henka-Bi – " + opis
		}
		dodaj(p, t)
	}
	for _, t := range w.IWM.LinieT {
		if t.Wazna && t.Plus >= 0 {
			dodaj(t.Plus, t.Nazwa+" ("+t.Wzor+")")
		}
	}
	if best < 0 {
		return Odpowiedz{"brak bliskiej daty", "w zasięgu analizy nie ma dnia zmiany – czas nie podpowiada momentu"}
	}
	if len(co) > 2 {
		co = append(co[:2], fmt.Sprintf("i %d innych", len(co)-2))
	}
	if best == 0 {
		return Odpowiedz{"dziś – dzień zmiany", "ostatnia świeca wypadła w dniu zmiany: " + strings.Join(co, "; ") + ". Obserwuj, czy ruch się odwraca, czy przyspiesza."}
	}
	kiedy := fmt.Sprintf("za %s", swiec(best))
	if best == 1 {
		kiedy = "następna świeca"
	}
	return Odpowiedz{dataZmiany(w, best), kiedy + " · " + strings.Join(co, "; ")}
}

func pytanieDokad(w *Wynik) Odpowiedz {
	pip := rozmiarPipsa(w.Symbol)
	d := w.Decyzja
	if d.Poziomy && len(d.TP) > 0 {
		o := Odpowiedz{fmt.Sprintf("%s %s", d.TP[0].Nazwa, f5(d.TP[0].Cena)),
			fmt.Sprintf("%.0f pips od zamknięcia · zysk/ryzyko %.1f", math.Abs(d.TP[0].Cena-w.Zamkniecie)/pip, d.TP[0].RR)}
		if len(d.TP) > 1 {
			o.Opis += fmt.Sprintf(" · dalej %s %s", d.TP[1].Nazwa, f5(d.TP[1].Cena))
		}
		return o
	}
	if c := w.Cena.NastepnyCel; c != nil && c.Jest {
		return Odpowiedz{fmt.Sprintf("%s %s", c.Nazwa, f5(c.Cena)), fmt.Sprintf("najbliższy cel fali – %.0f pips od zamknięcia", math.Abs(c.Cena-w.Zamkniecie)/pip)}
	}
	return Odpowiedz{"brak celu", "nie ma układu A-B-C, od którego liczy się cele V/N/E/NT"}
}

func linijkaZlecenia(w Wynik, cfg Konfig) string {
	d := w.Decyzja
	if !d.Poziomy {
		if d.Akcja == "ZAMKNIJ CZĘŚĆ" {
			return "dotyczy tylko otwartej pozycji w kierunku fali – nowej nie otwieraj"
		}
		return ""
	}
	t := fmt.Sprintf("%s %s · SL %s (%.0f pips)", d.Zlecenie, f5(d.Cena), f5(d.SL), d.SLPips)
	if len(d.TP) > 0 {
		t += " · TP1 " + f5(d.TP[0].Cena)
	}
	if d.LotyOpis != "" {
		if d.Loty >= cfg.MinLot {
			t += fmt.Sprintf(" · %.2f lota", d.Loty)
		} else {
			t += " · pozycja poniżej minimalnego lota"
		}
	}
	switch {
	case strings.Contains(d.Zlecenie, "rynkow"):
		t += " · wejście przy najbliższym otwarciu"
	case d.WazneDo != "":
		t += " · ważne do " + d.WazneDo
	}
	return t
}

func kartaPary(w Wynik, cfg Konfig, otwarta bool) string {
	var b strings.Builder
	e := html.EscapeString
	d := w.Decyzja
	k, kd, dk := pytanieKierunek(&w), pytanieKiedy(&w), pytanieDokad(&w)
	op := ""
	if otwarta {
		op = " open"
	}
	scen := ""
	if s, ok := scenDlaDecyzji(&w); ok {
		scen = fmt.Sprintf(" · lista %d/%d", s.Spelnione, s.Wszystkie)
	}
	fmt.Fprintf(&b, "<details class='k42 %s'%s><summary><div class='k42-g'><b class='k42-para'>%s</b><span class='ak %s'>%s</span>"+
		"<small>%s · %d pkt%s · zamknięcie %s</small><span class='k42-r'>szczegóły ▾</span></div><div class='k42-3'>",
		d.klasa(), op, e(strings.TrimSuffix(w.Symbol, "=X")), d.klasa(), e(d.Akcja), e(w.Sygnal), w.Punkty, e(scen), f5(w.Zamkniecie))
	for _, x := range []struct {
		et string
		o  Odpowiedz
	}{{"Kierunek – fale", k}, {"Kiedy – czas", kd}, {"Dokąd – cena", dk}} {
		fmt.Fprintf(&b, "<div><span class='k42-l'>%s</span><b>%s</b><small>%s</small></div>", x.et, e(x.o.Glowna), e(x.o.Opis))
	}
	b.WriteString("</div>")
	if z := linijkaZlecenia(w, cfg); z != "" {
		fmt.Fprintf(&b, "<div class='k42-z'>%s</div>", e(z))
	}
	b.WriteString("</summary><div class='k42-c'>")
	if d.Uniew != "" || d.Uwaga != "" {
		fmt.Fprintf(&b, "<p class='mn'>%s%s</p>", e(strings.TrimSpace("Unieważnij, gdy: "+d.Uniew+".")), e(map[bool]string{true: " Uwagi: " + d.Uwaga, false: ""}[d.Uwaga != ""]))
	}
	if best, ok := scenDlaDecyzji(&w); ok {
		b.WriteString(szczegolyListy(w, best))
	} else {
		if w.SVG != "" {
			b.WriteString("<div class='lk-wyk'>" + w.SVG + "</div>")
		}
	}
	b.WriteString("</div></details>")
	return b.String()
}

func kartaV42HTML(wyniki []Wynik, cfg Konfig) string {
	var b strings.Builder
	e := html.EscapeString
	l := append([]Wynik{}, wyniki...)
	kol := map[string]int{"KUP": 0, "SPRZEDAJ": 0, "ZAMKNIJ CZĘŚĆ": 1, "CZEKAJ NA H4": 2, "CZEKAJ NA STREFĘ": 3, "NIC": 9}
	sort.SliceStable(l, func(i, j int) bool {
		a, c := kol[l[i].Decyzja.Akcja], kol[l[j].Decyzja.Akcja]
		if a != c {
			return a < c
		}
		return l[i].Punkty > l[j].Punkty
	})
	fmt.Fprintf(&b, "<h2 id='karta'>Co dziś zrobić</h2><p class='mn'>Przy każdej parze trzy pytania Kei: <b>kierunek</b> (fale), <b>kiedy</b> (najbliższy dzień zmiany), "+
		"<b>dokąd</b> (najbliższy cel ceny) – i jedna akcja. Kliknij parę, żeby zobaczyć listę kontrolną i wykres. "+
		"Kapitał %.0f %s, ryzyko %.1f%% = %.0f %s na transakcję.</p>",
		cfg.Kapital, e(cfg.WalutaKonta), cfg.RyzykoProc, cfg.Kapital*cfg.RyzykoProc/100, e(cfg.WalutaKonta))
	var nic []Wynik
	ile := 0
	for _, w := range l {
		if w.Decyzja.Akcja == "NIC" {
			nic = append(nic, w)
			continue
		}
		ile++
		b.WriteString(kartaPary(w, cfg, w.Decyzja.Akcja == "KUP" || w.Decyzja.Akcja == "SPRZEDAJ"))
	}
	if ile == 0 {
		b.WriteString("<p><b>Dziś brak par z działaniem.</b> Nic nie trzeba robić – sprawdź tylko otwarte pozycje w dzienniku.</p>")
	}
	if len(nic) > 0 {
		var nazwy []string
		for _, w := range nic {
			nazwy = append(nazwy, strings.TrimSuffix(w.Symbol, "=X"))
		}
		fmt.Fprintf(&b, "<details class='k42-nic'><summary>Bez działania (%d): %s</summary>", len(nic), e(strings.Join(nazwy, ", ")))
		for _, w := range nic {
			b.WriteString(kartaPary(w, cfg, false))
		}
		b.WriteString("</details>")
	}
	b.WriteString(`<details class='co'><summary>Co to znaczy?</summary><div>` +
		`<b>KUP / SPRZEDAJ</b> – wejście przy najbliższym otwarciu, poziomy w linijce pod pytaniami. ` +
		`<b>CZEKAJ NA STREFĘ</b> – trend jest, ale trwa korekta: zlecenie oczekujące (LIMIT) albo alert w strefie wejścia. ` +
		`<b>CZEKAJ NA H4</b> – D1 daje sygnał, wykres 4h jeszcze go nie potwierdza. ` +
		`<b>ZAMKNIJ CZĘŚĆ</b> – tylko dla otwartej pozycji: cel osiągnięty w czasie zmiany. <b>NIC</b> – brak działania.<br>` +
		`Trzy pytania pochodzą z książki Kei (rozdz. 7): fale mówią, w którą stronę idzie rynek, czas – kiedy może nastąpić zwrot lub przyspieszenie ` +
		`(Henka-Bi, linie T), cena – dokąd może dojść (V, N, E, NT). „Lista x/y” to liczba spełnionych warunków scenariusza; szczegóły po kliknięciu pary.</div></details>`)
	return b.String()
}

const stylK42 = `
.k42{border:1px solid #dfe3e8;border-radius:12px;margin:10px 0;background:#fff;overflow:hidden}
.k42>summary{list-style:none;cursor:pointer;padding:12px 16px}
.k42>summary::-webkit-details-marker{display:none}
.k42.kup>summary{border-left:6px solid #1f8a5b}.k42.sprz>summary{border-left:6px solid #c9392f}
.k42>summary{border-left:6px solid #c9ced6}.k42.obs>summary{border-left-color:#e08a00}.k42.cz>summary{border-left-color:#2f6fd6}
.k42.kup>summary{border-left-color:#1f8a5b}.k42.sprz>summary{border-left-color:#c9392f}
.k42-g{display:flex;gap:10px;align-items:baseline;flex-wrap:wrap}
.k42-para{font-size:20px}
.k42-g small{color:#5d6675}
.k42-r{margin-left:auto;color:#2f6fd6;font-size:13px}
.k42[open] .k42-r{visibility:hidden}
.k42-3{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;margin-top:10px}
.k42-3>div{background:#f5f7fa;border-radius:9px;padding:8px 12px;display:grid;gap:2px}
.k42-3 b{font-size:17px}
.k42-3 small{color:#4a5260;font-size:12.5px}
.k42-l{font-size:11.5px;color:#5d6675;text-transform:none}
.k42-z{margin-top:8px;font-size:14px;color:#14181f;background:#eef4ff;border-radius:8px;padding:6px 12px}
.k42-c{padding:0 16px 14px;border-top:1px solid #eef0f3}
.k42-nic{margin:14px 0}
.k42-nic>summary{cursor:pointer;color:#5d6675;padding:6px 0}
@media(max-width:760px){.k42-3{grid-template-columns:1fr}}
`
