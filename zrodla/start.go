package main

// „Ichimoku Start” – wersja dla początkującego. Tylko podstawy metody:
// fale A-B-C, zasięgi cenowe (V, N, E, NT), zasięgi nawykowe i przeczące, dni zmiany.
// Bez sygnałów, wielkości pozycji, dziennika i powiadomień.
// Budowa: go build -ldflags "-X main.wariant=start"

import (
	_ "embed"
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"
)

var wariant = "" // "start" = Ichimoku Start

//go:embed start.html
var startHTML string

//go:embed CZYTAJ_START.txt
var tekstPomocyStart string

func jestStart() bool { return wariant == "start" }

func nazwaAplikacji() string {
	if jestStart() {
		return "Ichimoku Start"
	}
	return "Skaner Ichimoku"
}

func folderAplikacji() string {
	if jestStart() {
		return "IchimokuStart"
	}
	return "SkanerIchimoku"
}

func plikAplikacji() string { return folderAplikacji() + ".exe" }

// ----------------------------------------------------------------------------- dane pary

type celStart struct {
	Nazwa, Wzor string
	Cena        float64
	Osiagniety  bool
	Pierwszy    bool
}

type dzienStart struct {
	Plus   int
	Data   time.Time
	Powody []string
}

type paraStart struct {
	w          *Wynik
	jest       bool
	A, B, C    Pivot
	cWstepne   bool
	kier       string
	gleb       float64
	cele       []celStart
	zn, zp     []Zasieg
	dni        []dzienStart
	pip        float64
	zamkniecie float64
}

var opisT = map[string]string{
	"T1":  "odcinek B→D trwa tyle świec co A→B",
	"T2":  "odcinek C→D trwa tyle świec co A→B",
	"T2'": "odcinek B→D trwa tyle świec co A→C",
	"T3":  "odcinek C→D trwa tyle świec co A→C",
	"T4":  "odcinek C→D trwa tyle świec co B→C",
}

func przygotujPare(w *Wynik) paraStart {
	p := paraStart{w: w, pip: rozmiarPipsa(w.Symbol), zamkniecie: w.Zamkniecie}
	pm := w.IWM.Pomiar
	if pm.Jest {
		p.jest, p.A, p.B, p.C, p.cWstepne, p.kier = true, pm.A, pm.B, pm.C, pm.CWstepny, pm.Kier
	} else if w.Cena.Uklad == "A-B-C" {
		p.jest, p.A, p.B, p.C, p.kier = true, w.Cena.A, w.Cena.B, w.Cena.C, w.Cena.Kier
	}
	if p.jest {
		if p.B.Cena != p.A.Cena {
			p.gleb = math.Abs(p.B.Cena-p.C.Cena) / math.Abs(p.B.Cena-p.A.Cena)
		}
		cele := celeCenowe(p.A.Cena, p.B.Cena, p.C.Cena, p.kier)
		z := znakKier(p.kier)
		ekstr := p.C.Cena
		if w.wyk != nil {
			for i := p.C.Idx + 1; i < len(w.wyk.S); i++ {
				if z > 0 {
					ekstr = math.Max(ekstr, w.wyk.S[i].H)
				} else {
					ekstr = math.Min(ekstr, w.wyk.S[i].L)
				}
			}
		}
		// kolejność celów wg rozdz. 5.7: głęboka korekta → najpierw V; płytka → NT, N, E (V pomijamy)
		kolej := []string{"V", "N", "E"}
		if p.gleb < 0.5 {
			kolej = []string{"NT", "N", "E"}
		}
		wzory := map[string]string{"V": "B + (B − C)", "N": "C + (B − A)", "E": "B + (B − A)", "NT": "C + (C − A)"}
		pierwszy := false
		for _, nz := range []string{"NT", "V", "N", "E"} {
			c := cele[nz]
			if !c.Jest {
				continue
			}
			cs := celStart{Nazwa: nz, Wzor: wzory[nz], Cena: c.Cena, Osiagniety: (ekstr-c.Cena)*z >= 0}
			p.cele = append(p.cele, cs)
		}
		sort.Slice(p.cele, func(i, j int) bool { return (p.cele[i].Cena-p.cele[j].Cena)*z < 0 })
		for _, nz := range kolej {
			for i := range p.cele {
				if p.cele[i].Nazwa == nz && !p.cele[i].Osiagniety && !pierwszy {
					p.cele[i].Pierwszy, pierwszy = true, true
				}
			}
		}
	}
	p.zn, p.zp = w.IWM.ZN, w.IWM.ZP
	// dni zmiany w ciągu najbliższych 20 świec
	m := map[int]*dzienStart{}
	dodaj := func(plus int, powod string) {
		if plus < 0 || plus > 20 {
			return
		}
		if m[plus] == nil {
			m[plus] = &dzienStart{Plus: plus, Data: dodajSwiece(w.Data, plus)}
		}
		for _, x := range m[plus].Powody {
			if x == powod {
				return
			}
		}
		m[plus].Powody = append(m[plus].Powody, powod)
	}
	for i, plus := range w.Czas.PlusDni {
		powod := "liczba Hosody od szczytu lub dołka"
		if i < len(w.Czas.Nadchodzace) {
			t := w.Czas.Nadchodzace[i]
			if k := strings.Index(t, "): "); k >= 0 {
				t = t[k+3:]
			}
			t = strings.ReplaceAll(t, "Kihon", "liczba Hosody")
			powod = t
		}
		dodaj(plus, powod)
	}
	for _, t := range w.IWM.LinieT {
		if t.Wazna {
			o := opisT[t.Nazwa]
			if o == "" {
				o = t.Wzor
			}
			dodaj(t.Plus, t.Nazwa+": "+o)
		}
	}
	for _, d := range m {
		p.dni = append(p.dni, *d)
	}
	sort.Slice(p.dni, func(i, j int) bool { return p.dni[i].Plus < p.dni[j].Plus })
	return p
}

func (p paraStart) pips(a, b float64) float64 { return math.Abs(a-b) / p.pip }

func dzienTxt(d time.Time) string {
	return dniTyg[d.Weekday()] + " " + d.Format("02.01.2006")
}

// ----------------------------------------------------------------------------- wykres

func rysujStart(p paraStart) string {
	w := p.w.wyk
	if w == nil || len(w.S) < 30 {
		return "<p>Za mało danych do wykresu.</p>"
	}
	const W, H, lm, rm, tm, bm = 1000.0, 580.0, 10.0, 132.0, 56.0, 34.0
	n := len(w.S) - 1
	ile := 110
	if p.jest && n-p.A.Idx+12 > ile {
		ile = n - p.A.Idx + 12
	}
	if ile > 220 {
		ile = 220
	}
	od := n - ile + 1
	if od < 0 {
		od = 0
	}
	przyszlosc := 22
	for _, d := range p.dni {
		if d.Plus+3 > przyszlosc {
			przyszlosc = d.Plus + 3
		}
	}
	slotow := float64(n-od+1+przyszlosc) + 0.5
	dx := (W - lm - rm) / slotow
	xi := func(i int) float64 { return lm + (float64(i-od)+0.5)*dx }
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := od; i <= n; i++ {
		lo, hi = math.Min(lo, w.S[i].L), math.Max(hi, w.S[i].H)
	}
	zakres := hi - lo
	poszerz := func(v float64) {
		if v > lo-1.2*zakres && v < hi+1.2*zakres {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	for _, c := range p.cele {
		poszerz(c.Cena)
	}
	for i, z := range p.zn {
		if i < 3 {
			poszerz(z.Cena)
		}
	}
	for i, z := range p.zp {
		if i < 3 {
			poszerz(z.Cena)
		}
	}
	pad := (hi - lo) * 0.05
	lo, hi = lo-pad, hi+pad
	yi := func(v float64) float64 { return tm + (hi-v)/(hi-lo)*(H-tm-bm) }
	widoczna := func(v float64) bool { return v >= lo && v <= hi }

	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="wst" viewBox="0 0 %.0f %.0f" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="Wykres %s">`, W, H, html.EscapeString(p.w.Symbol))
	b.WriteString(`<rect x="0" y="0" width="1000" height="580" fill="#fff"/>`)
	// siatka cen
	krok := ladnyKrok((hi - lo) / 6)
	for v := math.Ceil(lo/krok) * krok; v < hi; v += krok {
		y := yi(v)
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#eef0f3"/><text x="%.1f" y="%.1f" class="os">%s</text>`, lm, W-rm, y, y, W-rm+4, y+4, f5(v))
	}
	// przyszłość
	xd := xi(n) + dx/2
	fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#f6f8fb"/>`, xd, tm, W-rm-xd, H-tm-bm)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="opis">przyszłość →</text>`, xd+6, H-bm-8)
	// daty
	ostM := -1
	for i := od; i <= n; i++ {
		d := w.S[i].Data
		if int(d.Month()) != ostM {
			ostM = int(d.Month())
			if i > od+3 {
				fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="os" text-anchor="middle">%s</text>`, xi(i), H-bm+18, d.Format("01.2006"))
			}
		}
	}
	// chmura Ichimoku (domyślnie ukryta)
	b.WriteString(`<g class="w-chmura">`)
	for i := od + 1; i <= n; i++ {
		a1, b1, a0, b0 := w.SpanA[i], w.SpanB[i], w.SpanA[i-1], w.SpanB[i-1]
		if a1 == 0 || b1 == 0 || a0 == 0 || b0 == 0 {
			continue
		}
		kol := "#1f8a5b"
		if a1 < b1 {
			kol = "#c9392f"
		}
		fmt.Fprintf(&b, `<polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f %.1f,%.1f" fill="%s" opacity=".13"/>`, xi(i-1), yi(a0), xi(i), yi(a1), xi(i), yi(b1), xi(i-1), yi(b0), kol)
	}
	b.WriteString(`</g>`)
	// świece
	sz := math.Max(1.5, dx*0.62)
	for i := od; i <= n; i++ {
		s := w.S[i]
		kol := "#1f8a5b"
		if s.C < s.O {
			kol = "#c9392f"
		}
		y1, y2 := yi(math.Max(s.O, s.C)), yi(math.Min(s.O, s.C))
		if y2-y1 < 1 {
			y2 = y1 + 1
		}
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1"/><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`,
			xi(i), xi(i), yi(s.H), yi(s.L), kol, xi(i)-sz/2, y1, sz, y2-y1, kol)
	}
	// dni zmiany
	b.WriteString(`<g class="w-dni">`)
	koniecRzedu := []float64{-1e9, -1e9} // dwa rzędy etykiet dat, żeby się nie nakładały
	for _, d := range p.dni {
		x := xi(n + d.Plus)
		szer := 1.6
		if len(d.Powody) >= 2 {
			szer = 2.6 // kilka metod wskazuje ten sam dzień
		}
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#7b3fd1" stroke-dasharray="4 4" stroke-width="%.1f"/>`, x, x, tm, H-bm, szer)
		for r := range koniecRzedu {
			if x-22 > koniecRzedu[r]+2 {
				koniecRzedu[r] = x + 22
				y := tm - 22 - float64(r)*21
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="44" height="18" rx="4" fill="#7b3fd1"/><text x="%.1f" y="%.1f" class="et" fill="#fff" text-anchor="middle">%s</text>`,
					x-22, y, x, y+13, d.Data.Format("02.01"))
				break
			}
		}
	}
	b.WriteString(`</g>`)
	// fale A-B-C
	etykiety := []struct {
		y   float64
		txt string
		kol string
	}{}
	if p.jest {
		z := znakKier(p.kier)
		ia, ib, ic := p.A.Idx, p.B.Idx, p.C.Idx
		if ia >= od {
			fmt.Fprintf(&b, `<g class="w-fale"><line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#2f6fd6" stroke-width="4" opacity=".75"/>`, xi(ia), yi(p.A.Cena), xi(ib), yi(p.B.Cena))
		} else {
			b.WriteString(`<g class="w-fale">`)
		}
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#e08a00" stroke-width="4" opacity=".75"/>`, xi(ib), yi(p.B.Cena), xi(ic), yi(p.C.Cena))
		// projekcja: od C do pierwszego celu
		for _, c := range p.cele {
			if c.Pierwszy && widoczna(c.Cena) {
				fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#2f6fd6" stroke-width="2.5" stroke-dasharray="7 5" marker-end="url(#gr)"/>`, xi(ic), yi(p.C.Cena), xd+30, yi(c.Cena))
			}
		}
		for _, pt := range []struct {
			p   Pivot
			txt string
		}{{p.A, "A"}, {p.B, "B"}, {p.C, "C"}} {
			if pt.p.Idx < od {
				continue
			}
			nad := pt.p.Typ == 'H'
			if pt.txt == "C" && p.cWstepne {
				nad = z < 0
			}
			y := yi(pt.p.Cena) + 22
			if nad {
				y = yi(pt.p.Cena) - 22
			}
			kol := "#14181f"
			if pt.txt == "C" && p.cWstepne {
				kol = "#8a93a0"
			}
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="12" fill="%s"/><text x="%.1f" y="%.1f" class="pkt" text-anchor="middle">%s</text>`, xi(pt.p.Idx), y, kol, xi(pt.p.Idx), y+5, pt.txt)
		}
		b.WriteString(`</g>`)
		// zasięgi cenowe
		b.WriteString(`<g class="w-cele">`)
		for _, c := range p.cele {
			if !widoczna(c.Cena) {
				continue
			}
			y := yi(c.Cena)
			op, szer := "1", "2"
			if c.Osiagniety {
				op = ".45"
			}
			if c.Pierwszy {
				szer = "3"
			}
			fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#0f8a83" stroke-width="%s" opacity="%s"/>`, xi(ic), W-rm, y, y, szer, op)
			t := c.Nazwa + " " + f5(c.Cena)
			if c.Osiagniety {
				t += " ✔"
			}
			etykiety = append(etykiety, struct {
				y   float64
				txt string
				kol string
			}{y, t, "#0f8a83"})
		}
		b.WriteString(`</g>`)
	}
	// zasięgi nawykowe (ZN) i przeczące (ZP) – w przyszłości
	b.WriteString(`<g class="w-zasiegi">`)
	rysujZ := func(l []Zasieg, kol string) {
		for i, z := range l {
			if i >= 3 || !widoczna(z.Cena) {
				continue
			}
			y := yi(z.Cena)
			fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="2" stroke-dasharray="2 3"/>`, xd, W-rm, y, y, kol)
			etykiety = append(etykiety, struct {
				y   float64
				txt string
				kol string
			}{y, z.Nazwa + " " + f5(z.Cena), kol})
		}
	}
	rysujZ(p.zn, "#8a5a2b")
	rysujZ(p.zp, "#b0369b")
	b.WriteString(`</g>`)
	// cena zamknięcia
	yz := yi(p.zamkniecie)
	fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#14181f" stroke-dasharray="2 2"/>`, lm, W-rm, yz, yz)
	etykiety = append(etykiety, struct {
		y   float64
		txt string
		kol string
	}{yz, "teraz " + f5(p.zamkniecie), "#14181f"})
	// etykiety po prawej, rozsunięte
	sort.Slice(etykiety, func(i, j int) bool { return etykiety[i].y < etykiety[j].y })
	ost := -100.0
	for _, e := range etykiety {
		y := math.Max(e.y, ost+17)
		ost = y
		klasa := "w-cele"
		switch e.kol {
		case "#8a5a2b", "#b0369b":
			klasa = "w-zasiegi"
		case "#14181f":
			klasa = ""
		}
		fmt.Fprintf(&b, `<g class="%s"><rect x="%.1f" y="%.1f" width="128" height="16" rx="3" fill="%s"/><text x="%.1f" y="%.1f" class="et" fill="#fff">%s</text></g>`,
			klasa, W-rm+2, y-8, e.kol, W-rm+7, y+4, html.EscapeString(e.txt))
	}
	b.WriteString(`<defs><marker id="gr" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#2f6fd6"/></marker></defs>`)
	b.WriteString(`</svg>`)
	return b.String()
}

// ----------------------------------------------------------------------------- karta pary

func kartaStart(p paraStart) string {
	var b strings.Builder
	e := html.EscapeString
	sym := strings.TrimSuffix(p.w.Symbol, "=X")
	// 1. fale
	b.WriteString("<section class='blok'><h3><span class='nr'>1</span> Fale A-B-C</h3>")
	if !p.jest {
		b.WriteString("<p class='duze'>Brak czytelnego układu A-B-C.</p><p>Rynek nie wybrał kierunku albo ruch dopiero się zaczął. " +
			"Poczekaj, aż ceny utworzą wyraźny szczyt i dołek – wtedy pojawią się punkty A, B, C i zasięgi.</p>")
	} else {
		kier, ruch, korekta := "wzrostowa ↑", "wzrost", "spadek"
		if p.kier == "spadek" {
			kier, ruch, korekta = "spadkowa ↓", "spadek", "wzrost"
		}
		fmt.Fprintf(&b, "<p class='duze'>Fala %s</p><table class='abc'><tr><td><b>A</b></td><td>%s</td><td>%s</td><td>początek ruchu</td></tr>"+
			"<tr><td><b>B</b></td><td>%s</td><td>%s</td><td>koniec pierwszego ruchu (%s o %.0f pips)</td></tr>"+
			"<tr><td><b>C</b></td><td>%s</td><td>%s</td><td>koniec korekty (%s o %.0f pips)%s</td></tr></table>",
			kier, f5(p.A.Cena), e(dzienTxt(p.A.Data)), f5(p.B.Cena), e(dzienTxt(p.B.Data)), ruch, p.pips(p.A.Cena, p.B.Cena),
			f5(p.C.Cena), e(dzienTxt(p.C.Data)), korekta, p.pips(p.B.Cena, p.C.Cena),
			map[bool]string{true: " – <b>jeszcze niepewny</b>, korekta może trwać", false: ""}[p.cWstepne])
		gl := "płytka"
		if p.gleb >= 0.5 {
			gl = "głęboka"
		}
		fmt.Fprintf(&b, "<p>Korekta B→C cofnęła <b>%.0f%%</b> ruchu A→B – to korekta <b>%s</b>.</p>", p.gleb*100, gl)
		if p.w.Fale.Sandan {
			b.WriteString("<p class='uwaga'>To już trzecia fala N z rzędu (Sandan). Według Kei trend jest dojrzały – częściej przychodzi zwrot niż dalszy ruch.</p>")
		}
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>Według Ichimoku rynek porusza się falami. Podstawowa to <b>fala N</b>: " +
		"ruch (A→B), korekta (B→C) i znów ruch (C→D) w tę samą stronę. A, B i C to szczyty i dołki (liczone po knotach świec). " +
		"Z nich liczy się, dokąd może dojść cena (punkt 2) i kiedy może nastąpić zmiana (punkt 4). " +
		"Gdy C jest „niepewny”, korekta jeszcze trwa i C może się przesunąć.</div></details></section>")
	// 2. zasięgi cenowe
	b.WriteString("<section class='blok'><h3><span class='nr'>2</span> Dokąd może dojść cena</h3>")
	if len(p.cele) == 0 {
		b.WriteString("<p>Zasięgi pojawią się, gdy będą punkty A, B i C.</p>")
	} else {
		b.WriteString("<table class='cele'><tr><th>Zasięg</th><th>Cena</th><th>Od ceny teraz</th><th>Stan</th></tr>")
		for _, c := range p.cele {
			stan := "przed nami"
			kl := ""
			switch {
			case c.Osiagniety:
				stan, kl = "osiągnięty ✔", " class='osiag'"
			case c.Pierwszy:
				stan, kl = "<b>pierwszy cel</b>", " class='pierw'"
			}
			fmt.Fprintf(&b, "<tr%s><td><b>%s</b> <small>%s</small></td><td>%s</td><td>%.0f pips</td><td>%s</td></tr>", kl, c.Nazwa, e(c.Wzor), f5(c.Cena), p.pips(c.Cena, p.zamkniecie), stan)
		}
		b.WriteString("</table>")
		if p.gleb >= 0.5 {
			b.WriteString("<p>Korekta była głęboka, więc według Kei pierwszy realny cel to <b>V</b>, potem N i E.</p>")
		} else {
			b.WriteString("<p>Korekta była płytka, więc według Kei cel V się pomija – liczą się <b>NT, N i E</b> (od najbliższego).</p>")
		}
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>Cztery wzory Hosody: <b>V</b> = B + (B − C), <b>N</b> = C + (B − A), " +
		"<b>E</b> = B + (B − A), <b>NT</b> = C + (C − A). Zwykle V jest najbliżej, E najdalej. NT liczy się tylko wtedy, gdy wypada za punktem B. " +
		"Przy głębokiej korekcie (ponad połowa ruchu A→B) pierwszym celem jest V, przy płytkiej – NT, N lub E (książka Kei, rozdz. 5.7). " +
		"Przy celu cena często się zatrzymuje albo zawraca – to miejsce na realizację zysku, nie na nowe wejście.</div></details></section>")
	// 3. zasięgi nawykowe i przeczące
	b.WriteString("<section class='blok'><h3><span class='nr'>3</span> Zasięgi nawykowe i przeczące</h3>")
	if len(p.zn)+len(p.zp) == 0 {
		b.WriteString("<p>Za mało zakończonych fal w historii tej pary, żeby je policzyć.</p>")
	} else {
		lista := func(l []Zasieg, nazwa, kl string) {
			if len(l) == 0 {
				return
			}
			fmt.Fprintf(&b, "<p><b>%s</b></p><ul class='zas %s'>", nazwa, kl)
			for i, z := range l {
				if i >= 3 {
					break
				}
				fmt.Fprintf(&b, "<li><b>%s %s</b> <small>%.0f pips od C · %s</small></li>", e(z.Nazwa), f5(z.Cena), z.Pips, e(z.Zrodlo))
			}
			b.WriteString("</ul>")
		}
		lista(p.zn, "Nawykowe (ZN) – ruchy, które ta para już robiła w tę stronę", "zn")
		lista(p.zp, "Przeczące (ZP) – ruchy, które robiła w przeciwną stronę", "zp")
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>Każda para ma swoje „zwyczaje” – podobne długości ruchów. " +
		"<b>Zasięg nawykowy</b> to długość dawnego ruchu w tym samym kierunku, odmierzona od punktu C. <b>Zasięg przeczący</b> to długość dawnego ruchu " +
		"w przeciwnym kierunku, przeniesiona na obecny ruch. W książce Kei to „Revised Price Target” i „Haihan Chi” (rozdz. 8). " +
		"Gdy zasięg nawykowy lub przeczący wypada blisko celu V/N/E/NT, to miejsce jest szczególnie ważne.</div></details></section>")
	// 4. dni zmiany
	b.WriteString("<section class='blok'><h3><span class='nr'>4</span> Dzień zmiany</h3>")
	if len(p.dni) == 0 {
		b.WriteString("<p>W najbliższych 20 świecach nie ma wyraźnego dnia zmiany.</p>")
	} else {
		d0 := p.dni[0]
		kiedy := fmt.Sprintf("za %s", swiec(d0.Plus))
		switch d0.Plus {
		case 0:
			kiedy = "ostatnia świeca"
		case 1:
			kiedy = "następna świeca"
		}
		mocny := ""
		if len(d0.Powody) >= 2 {
			mocny = " · <b>wskazuje go kilka metod naraz – ważniejszy</b>"
		}
		fmt.Fprintf(&b, "<p class='duze'>%s <small>(%s)%s</small></p><ul class='dni'>", e(dzienTxt(d0.Data)), kiedy, mocny)
		for i, d := range p.dni {
			if i >= 5 {
				break
			}
			fmt.Fprintf(&b, "<li><b>%s</b> – %s</li>", e(dzienTxt(d.Data)), e(strings.Join(d.Powody, "; ")))
		}
		b.WriteString("</ul>")
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div><b>Dzień zmiany (Henka-Bi)</b> to dzień, w którym ruch często się odwraca albo przyspiesza. " +
		"Hosoda liczył świece między szczytami i dołkami: liczby 9, 17, 26 (i inne) oraz powtarzające się odstępy (Taito Suchi). " +
		"Linie T to czas fali C→D równy czasowi wcześniejszych odcinków. Hosoda mówił, że czas jest najważniejszy: " +
		"gdy cena dochodzi do zasięgu w dniu zmiany, warto się zastanowić nad zamknięciem pozycji. Dzień zmiany nie mówi, w którą stronę – tylko kiedy uważać.</div></details></section>")
	_ = sym
	return b.String()
}

// ----------------------------------------------------------------------------- raport

func raportStartHTML(wyniki []Wynik, bledy []string, cfg Konfig, teraz time.Time) string {
	var b strings.Builder
	e := html.EscapeString
	var pary []paraStart
	for i := range wyniki {
		pary = append(pary, przygotujPare(&wyniki[i]))
	}
	dataSw := ""
	if len(wyniki) > 0 {
		dataSw = dzienTxt(wyniki[0].Data)
	}
	b.WriteString(`<!DOCTYPE html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Ichimoku Start</title><style>` + stylStart + `</style></head><body>`)
	fmt.Fprintf(&b, "<header class='nag'><h1>Ichimoku Start</h1><p>Ostatnia świeca dzienna: <b>%s</b> · dane pobrane %s</p></header>", e(dataSw), teraz.Format("02.01.2006 15:04"))
	b.WriteString("<p class='wstep'>Wybierz parę walut. Na wykresie zobaczysz <b>fale A-B-C</b>, <b>zasięgi</b>, do których może dojść cena, " +
		"<b>zasięgi nawykowe i przeczące</b> oraz <b>dni zmiany</b>. Obok – to samo opisane słowami. To nauka metody, nie porada inwestycyjna.</p>")
	b.WriteString("<nav class='pary' role='tablist'>")
	for i, p := range pary {
		sym := strings.TrimSuffix(p.w.Symbol, "=X")
		strz, kl := "→", "bez"
		if p.jest && p.kier == "wzrost" {
			strz, kl = "↑", "wz"
		} else if p.jest && p.kier == "spadek" {
			strz, kl = "↓", "sp"
		}
		dz := ""
		if len(p.dni) > 0 {
			d0 := p.dni[0]
			t := fmt.Sprintf("zmiana za %d", d0.Plus)
			switch d0.Plus {
			case 0:
				t = "zmiana dziś"
			case 1:
				t = "zmiana jutro"
			}
			kl := ""
			if d0.Plus <= 2 && len(d0.Powody) >= 2 {
				kl, t = " class='zm'", t+" ●" // kilka metod wskazuje ten sam dzień
			}
			dz = fmt.Sprintf("<i%s>%s</i>", kl, t)
		}
		fmt.Fprintf(&b, "<button role='tab' data-p='p%d' class='%s'><b>%s</b> <span class='strz'>%s</span>%s</button>", i, kl, e(sym), strz, dz)
	}
	b.WriteString("</nav><p class='pary-leg'>↑ fala wzrostowa · ↓ fala spadkowa · → bez kierunku · „zmiana za N” – za ile świec najbliższy dzień zmiany · ● – ten dzień wskazuje kilka metod naraz</p>")
	for i, p := range pary {
		sym := strings.TrimSuffix(p.w.Symbol, "=X")
		fmt.Fprintf(&b, "<section class='para' id='p%d' hidden><h2>%s <small>zamknięcie %s</small></h2>", i, e(sym), f5(p.zamkniecie))
		b.WriteString("<div class='uklad'><div class='wyk'>")
		b.WriteString("<div class='warstwy'><span>Pokaż:</span><label><input type='checkbox' data-w='fale' checked> fale A-B-C</label>" +
			"<label><input type='checkbox' data-w='cele' checked> zasięgi V/N/E/NT</label><label><input type='checkbox' data-w='zasiegi' checked> nawykowe/przeczące</label>" +
			"<label><input type='checkbox' data-w='dni' checked> dni zmiany</label><label><input type='checkbox' data-w='chmura'> chmura Ichimoku</label></div>")
		b.WriteString(rysujStart(p))
		b.WriteString("<p class='leg'><i style='background:#2f6fd6'></i>ruch A→B <i style='background:#e08a00'></i>korekta B→C <i style='background:#0f8a83'></i>zasięgi V/N/E/NT " +
			"<i style='background:#8a5a2b'></i>nawykowe ZN <i style='background:#b0369b'></i>przeczące ZP <i style='background:#7b3fd1'></i>dzień zmiany (grubsza linia = wskazuje go kilka metod)</p>")
		fmt.Fprintf(&b, "<p class='tv'><a href='https://pl.tradingview.com/chart/?symbol=%s&interval=D' target='_blank' rel='noopener'>Otwórz %s w TradingView ↗</a></p>",
			urlKod(symbolTV(p.w.Symbol, cfg.TVGielda)), e(sym))
		b.WriteString("</div><div class='opisy'>")
		b.WriteString(kartaStart(p))
		b.WriteString("</div></div></section>")
	}
	if len(bledy) > 0 {
		b.WriteString("<p class='bledy'>Nie udało się pobrać: " + e(strings.Join(bledy, "; ")) + "</p>")
	}
	b.WriteString(`<footer><p>Ichimoku Start ` + wersja + ` – narzędzie do nauki metody Ichimoku (fale, czas, cena) wg „Ichimoku Basic Theories” i instrukcji Ichimoku Waves Meter. ` +
		`Nie jest rekomendacją inwestycyjną. Na rynku walutowym można stracić więcej, niż się zakłada – najpierw ćwicz na rachunku demo.</p></footer>`)
	b.WriteString(`<script>{
const tabs=[...document.querySelectorAll('.pary button')];
function pokaz(id){tabs.forEach(t=>t.setAttribute('aria-selected',t.dataset.p===id));document.querySelectorAll('.para').forEach(s=>s.hidden=s.id!==id);try{localStorage.setItem('start.para',id)}catch(e){}}
tabs.forEach(t=>t.onclick=()=>pokaz(t.dataset.p));
let st='p0';try{st=localStorage.getItem('start.para')||'p0'}catch(e){}
if(!document.getElementById(st))st='p0';pokaz(st);
document.querySelectorAll('.warstwy input').forEach(c=>{
  const ust=()=>{document.querySelectorAll('.w-'+c.dataset.w).forEach(g=>g.style.display=c.checked?'':'none');document.querySelectorAll('.warstwy input[data-w="'+c.dataset.w+'"]').forEach(x=>x.checked=c.checked)};
  c.onchange=ust;
});
document.querySelectorAll('.w-chmura').forEach(g=>g.style.display='none');
}</script></body></html>`)
	return b.String()
}

const stylStart = `
:root{--ink:#14181f;--mut:#5d6675;--lin:#e1e4e9}
*{box-sizing:border-box;min-width:0}
body{margin:0;background:#f3f5f8;color:var(--ink);font:16px/1.55 "Segoe UI",system-ui,sans-serif;padding:0 clamp(12px,3vw,36px) 30px}
.nag{display:flex;align-items:baseline;gap:16px;flex-wrap:wrap;padding:18px 0 4px}
.nag h1{margin:0;font-size:28px}.nag p{margin:0;color:var(--mut)}
.wstep{max-width:980px;color:#333}
.pary{display:flex;flex-wrap:wrap;gap:8px;margin:14px 0 18px}
.pary button{border:1px solid var(--lin);background:#fff;border-radius:12px;padding:8px 12px;font:inherit;cursor:pointer;display:grid;grid-template-columns:auto auto;gap:0 6px;text-align:left;min-height:48px}
.pary button i{grid-column:1/-1;font-style:normal;font-size:12px;color:var(--mut)}
.pary button i.zm{color:#7b3fd1;font-weight:700}
.pary button[aria-selected=true]{background:var(--ink);color:#fff;border-color:var(--ink)}
.pary button[aria-selected=true] i{color:#cfd5dd}
.strz{font-weight:700}.wz .strz{color:#1f8a5b}.sp .strz{color:#c9392f}.bez .strz{color:#8a93a0}
.pary button[aria-selected=true] .strz{color:#fff}
.para h2{margin:4px 0 10px;font-size:26px}.para h2 small{font-size:15px;color:var(--mut);font-weight:400}
.uklad{display:grid;grid-template-columns:minmax(0,1.7fr) minmax(0,1fr);gap:18px;align-items:start}
@media(max-width:1000px){.uklad{grid-template-columns:1fr}}
.wyk{background:#fff;border-radius:14px;padding:12px;border:1px solid var(--lin)}
.wst{width:100%;height:auto;display:block}
.wst .os{font-size:11px;fill:#6b7480}.wst .opis{font-size:12px;fill:#8a93a0}.wst .et{font-size:11.5px;font-weight:600}
.wst .pkt{font-size:14px;font-weight:700;fill:#fff}
.warstwy{display:flex;flex-wrap:wrap;gap:6px 14px;font-size:14px;color:var(--mut);margin-bottom:6px}
.warstwy label{display:flex;gap:5px;align-items:center;cursor:pointer;color:var(--ink)}
.warstwy input{width:18px;height:18px}
.leg{font-size:13px;color:var(--mut);display:flex;flex-wrap:wrap;gap:4px 12px;align-items:center}
.leg i{display:inline-block;width:18px;height:4px;border-radius:2px;margin-right:-6px;vertical-align:middle}
.tv{font-size:14px}
.pary-leg{font-size:13px;color:var(--mut);margin:-8px 0 14px}
.opisy{display:grid;gap:12px}
.blok{background:#fff;border:1px solid var(--lin);border-radius:14px;padding:12px 16px}
.blok h3{margin:0 0 6px;font-size:18px;display:flex;gap:8px;align-items:center}
.nr{display:inline-grid;place-items:center;width:26px;height:26px;border-radius:50%;background:var(--ink);color:#fff;font-size:14px}
.duze{font-size:20px;font-weight:700;margin:4px 0}
.duze small{font-size:14px;font-weight:400;color:var(--mut)}
table{border-collapse:collapse;width:100%;font-size:14.5px}
td,th{padding:5px 6px;border-bottom:1px solid #eef0f3;text-align:left;vertical-align:top}
th{font-size:12.5px;color:var(--mut);font-weight:600}
td small{color:var(--mut)}
tr.osiag td{color:#8a93a0}tr.pierw td{background:#e7f6f4}
.uwaga{background:#fff4e0;border-left:4px solid #e08a00;padding:8px 12px;border-radius:6px}
ul{margin:4px 0 8px;padding-left:20px}ul.zas li small{color:var(--mut)}
ul.zn li b{color:#8a5a2b}ul.zp li b{color:#b0369b}
details.co{margin-top:6px;font-size:14px}
details.co summary{cursor:pointer;color:#2f6fd6}
details.co div{background:#f5f7fa;border-radius:8px;padding:8px 12px;margin-top:6px;color:#333}
footer{margin-top:24px;font-size:13px;color:var(--mut);max-width:980px}
.bledy{color:#c9392f}
`
