package main

// Wykres SVG wbudowany w raport: świece, Ichimoku, fale A–B–C, plan (wejście, SL, TP), dni Henka-Bi.

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
)

const (
	kWzrost = "#089981"
	kSpadek = "#f23645"
	kTenkan = "#2962ff"
	kKijun  = "#b71c1c"
	kChikou = "#9c27b0"
	kSpanA  = "#43a047"
	kSpanB  = "#e53935"
	kHenka  = "#7e57c2"
	kWe     = "#1565c0"
	kSL     = "#d50000"
	kTP     = "#00897b"
	kCel    = "#ef6c00"
	kT      = "#ff6f00"
	kZPN    = "#6d4c41"
)

type etykietaOsi struct {
	y        float64
	txt, kol string
}

func rysujSVG(wy *Wynik, w *Wykres, piv []Pivot, ile int) string {
	n := len(w.S)
	x0 := n - ile
	if x0 < 0 {
		x0 = 0
	}
	const przysz = 22 // sesje w przyszłość (chmura, Henka-Bi)
	ileX := n - x0 + przysz
	const W, H = 1200.0, 640.0
	const ml, mr, mt, mb = 12.0, 118.0, 58.0, 36.0
	pw := W - ml - mr
	slot := pw / float64(ileX)
	k := w.Kijun26

	// --- zakres cen
	lo, hi := math.Inf(1), math.Inf(-1)
	upd := func(v float64) {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	for i := x0; i < n; i++ {
		upd(w.S[i].H)
		upd(w.S[i].L)
		upd(w.SpanA[i])
		upd(w.SpanB[i])
	}
	for i := n - k + 1; i < n; i++ {
		if i >= 0 {
			upd(w.SpanAPrzysz[i])
			upd(w.SpanBPrzysz[i])
		}
	}
	pl := wy.Plan
	if pl.Jest {
		upd(pl.Wejscie)
		upd(pl.SL)
		for _, t := range pl.TP {
			upd(t.Cena)
		}
	}
	// pozostałe cele tylko gdy nie spłaszczają wykresu
	c := wy.Cena
	zakres := hi - lo
	if c.Uklad == "A-B-C" {
		for _, nz := range []string{"NT", "V", "N", "E"} {
			if cl := c.Cele[nz]; cl.Jest && cl.Cena > lo-0.35*zakres && cl.Cena < hi+0.35*zakres {
				upd(cl.Cena)
			}
		}
	}
	marg := (hi - lo) * 0.05
	lo, hi = lo-marg, hi+marg
	sx := func(i int) float64 { return ml + (float64(i-x0)+0.5)*slot }
	sy := func(v float64) float64 { return mt + (hi-v)/(hi-lo)*(H-mt-mb) }
	xKon := sx(n-1) + slot/2 // prawa krawędź ostatniej świecy

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" xmlns="http://www.w3.org/2000/svg" style="width:100%%;max-width:1200px;background:#fff;border:1px solid #cfd8dc;border-radius:6px;font-family:Segoe UI,Arial,sans-serif;margin:6px 0 14px 0">`, W, H)
	fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#fafbfc"/>`, xKon, mt, ml+pw-xKon, H-mt-mb)

	// --- siatka i oś cen
	krokCeny := ladnyKrok((hi - lo) / 8)
	var osY []float64
	for v := math.Ceil(lo/krokCeny) * krokCeny; v <= hi; v += krokCeny {
		y := sy(v)
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#eceff1"/>`, ml, ml+pw, y, y)
		osY = append(osY, v)
	}
	krokDat := ileX / 10
	if krokDat < 1 {
		krokDat = 1
	}
	for i := x0; i < n; i += krokDat {
		x := sx(i)
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#f1f3f4"/>`, x, x, mt, H-mb)
		kotw := "middle"
		if i == x0 {
			kotw = "start"
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="12" fill="#607d8b" text-anchor="%s">%s</text>`, x, H-mb+20, kotw, formatOsi(w.S[i].Data))
	}

	// --- chmura (bieżąca i przyszła) jako wielokąty
	type pkt struct{ x, a, b float64 }
	var chm []pkt
	for i := x0; i < n; i++ {
		if !math.IsNaN(w.SpanA[i]) && !math.IsNaN(w.SpanB[i]) {
			chm = append(chm, pkt{sx(i), w.SpanA[i], w.SpanB[i]})
		}
	}
	for j := 1; j <= przysz; j++ {
		src := n - 1 + j - (k - 1)
		if src >= 0 && src < n && !math.IsNaN(w.SpanAPrzysz[src]) {
			chm = append(chm, pkt{sx(n - 1 + j), w.SpanAPrzysz[src], w.SpanBPrzysz[src]})
		}
	}
	for i := 0; i+1 < len(chm); i++ {
		p1, p2 := chm[i], chm[i+1]
		kol := "#c8e6c9"
		if (p1.a+p2.a)/2 < (p1.b+p2.b)/2 {
			kol = "#ffcdd2"
		}
		fmt.Fprintf(&b, `<polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f %.1f,%.1f" fill="%s" opacity="0.75"/>`,
			p1.x, sy(p1.a), p2.x, sy(p2.a), p2.x, sy(p2.b), p1.x, sy(p1.b), kol)
	}
	var la, lb []string
	for _, p := range chm {
		la = append(la, fmt.Sprintf("%.1f,%.1f", p.x, sy(p.a)))
		lb = append(lb, fmt.Sprintf("%.1f,%.1f", p.x, sy(p.b)))
	}
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="1" opacity="0.8"/>`, strings.Join(la, " "), kSpanA)
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="1" opacity="0.8"/>`, strings.Join(lb, " "), kSpanB)

	// --- strefy planu (w przyszłości, za ostatnią świecą)
	if pl.Jest {
		xa, xb := xKon, ml+pw
		y1, y2 := sy(pl.Wejscie), sy(pl.SL)
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" opacity="0.13"/>`, xa, math.Min(y1, y2), xb-xa, math.Abs(y2-y1), kSL)
		if len(pl.TP) > 0 {
			y3 := sy(pl.TP[len(pl.TP)-1].Cena)
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" opacity="0.10"/>`, xa, math.Min(y1, y3), xb-xa, math.Abs(y3-y1), kTP)
		}
	}

	// --- świece
	bw := math.Max(2, slot*0.68)
	for i := x0; i < n; i++ {
		s := w.S[i]
		kol := kWzrost
		if s.C < s.O {
			kol = kSpadek
		}
		x := sx(i)
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1.3"/>`, x, x, sy(s.H), sy(s.L), kol)
		top, bot := sy(math.Max(s.O, s.C)), sy(math.Min(s.O, s.C))
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, x-bw/2, top, bw, math.Max(1.2, bot-top), kol)
	}

	// --- linie Ichimoku
	linia := func(xs []float64, ys []float64, kol string, gr float64, dash string) {
		var pts []string
		for i := range xs {
			if !math.IsNaN(ys[i]) {
				pts = append(pts, fmt.Sprintf("%.1f,%.1f", xs[i], sy(ys[i])))
			}
		}
		if len(pts) > 1 {
			fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="%.1f" stroke-dasharray="%s" stroke-linejoin="round"/>`, strings.Join(pts, " "), kol, gr, dash)
		}
	}
	var xs, ten, kij, chx, chy []float64
	for i := x0; i < n; i++ {
		xs = append(xs, sx(i))
		ten = append(ten, w.Tenkan[i])
		kij = append(kij, w.Kijun[i])
		if j := i - (k - 1); j >= x0 {
			chx = append(chx, sx(j))
			chy = append(chy, w.S[i].C)
		}
	}
	linia(chx, chy, kChikou, 1.3, "")
	linia(xs, ten, kTenkan, 1.8, "")
	linia(xs, kij, kKijun, 2.2, "")

	// --- fale (zigzag) i punkty A, B, C
	var zz []string
	for _, p := range piv {
		if p.Idx >= x0 {
			zz = append(zz, fmt.Sprintf("%.1f,%.1f", sx(p.Idx), sy(p.Cena)))
		}
	}
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="#455a64" stroke-width="1.4" stroke-dasharray="5,4"/>`, strings.Join(zz, " "))
	punkty := map[string]Pivot{}
	if c.Uklad == "A-B-C" {
		punkty = map[string]Pivot{"A": c.A, "B": c.B, "C": c.C}
	} else if c.Uklad == "korekta w toku" {
		if p := potwierdzone(piv); len(p) >= 2 {
			punkty = map[string]Pivot{"A": p[len(p)-2], "B": p[len(p)-1]}
		}
	}
	for _, lit := range []string{"A", "B", "C"} {
		p, ok := punkty[lit]
		if !ok || p.Idx < x0 {
			continue
		}
		dy := -18.0
		if p.Typ == 'L' {
			dy = 18
		}
		x, y := sx(p.Idx), sy(p.Cena)+dy
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="11" fill="#263238"/><text x="%.1f" y="%.1f" font-size="13" font-weight="700" fill="#fff" text-anchor="middle">%s</text>`, x, y, x, y+4.5, lit)
	}

	// --- poziomy cenowe z etykietami na osi
	var et []etykietaOsi
	poziom := func(v float64, kol, txt, dash string, gr float64, odX float64) {
		y := sy(v)
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="%.1f" stroke-dasharray="%s"/>`, odX, ml+pw, y, y, kol, gr, dash)
		et = append(et, etykietaOsi{y, txt, kol})
	}
	if c.Uklad == "A-B-C" {
		wTP := map[string]bool{}
		for _, t := range pl.TP {
			for _, nz := range strings.Split(t.Nazwa, "/") {
				wTP[nz] = true
			}
		}
		for _, nz := range []string{"NT", "V", "N", "E"} {
			cl := c.Cele[nz]
			if cl.Jest && !wTP[nz] && cl.Cena > lo && cl.Cena < hi {
				poziom(cl.Cena, kCel, nz+" "+f5(cl.Cena), "3,4", 1.2, ml)
			}
		}
	}
	if pl.Jest {
		for i, t := range pl.TP {
			poziom(t.Cena, kTP, fmt.Sprintf("TP%d %s", i+1, f5(t.Cena)), "7,4", 1.6, ml)
		}
		poziom(pl.SL, kSL, "SL "+f5(pl.SL), "7,4", 1.8, ml)
		poziom(pl.Wejscie, kWe, "Wej "+f5(pl.Wejscie), "", 1.6, ml)
	}
	zamk := w.S[n-1].C
	et = append(et, etykietaOsi{sy(zamk), f5(zamk), "#263238"})
	fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#263238" stroke-width="1" stroke-dasharray="2,3"/>`, sx(n-1), ml+pw, sy(zamk), sy(zamk))

	// --- dni Henka-Bi
	widz := map[int]bool{}
	var dniHB []int
	for _, d := range wy.Czas.PlusDni {
		if d <= przysz && !widz[d] {
			widz[d] = true
			dniHB = append(dniHB, d)
		}
	}
	sort.Ints(dniHB)
	ostX, pietro := -1000.0, 0
	for _, d := range dniHB {
		x := sx(n - 1 + d)
		if x-ostX < 38 {
			pietro++
		} else {
			pietro = 0
		}
		ostX = x
		yE := mt + 2 + float64(pietro)*19
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1.4" stroke-dasharray="4,3"/>`, x, x, mt, H-mb, kHenka)
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="38" height="17" rx="3" fill="%s"/><text x="%.1f" y="%.1f" font-size="11" fill="#fff" text-anchor="middle">HB+%d</text>`,
			x-19, yE, kHenka, x, yE+12, d)
	}
	if len(wy.Czas.HenkaDzis) > 0 {
		x := sx(n - 1)
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="54" height="17" rx="3" fill="%s"/><text x="%.1f" y="%.1f" font-size="11" fill="#fff" text-anchor="middle">HB dziś</text>`,
			x-27, H-mb-19, kHenka, x, H-mb-7)
	}

	// --- zasięgi czasowe T1–T4 (pomiar bieżący)
	ostT, pietroT := -1000.0, 0
	for _, t := range wy.IWM.LinieT {
		if !t.Wazna || t.Idx < x0 || t.Idx > n-1+przysz {
			continue
		}
		x := sx(t.Idx)
		if x-ostT < 30 {
			pietroT++
		} else {
			pietroT = 0
		}
		ostT = x
		gr := 1.0
		if t.Klasa.Sila >= 2 {
			gr = 2.0
		}
		yE := H - mb - 40 - float64(pietroT)*18
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="%.1f" stroke-dasharray="2,3"/>`, x, x, mt+20, H-mb, kT, gr)
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="28" height="16" rx="3" fill="%s"/><text x="%.1f" y="%.1f" font-size="11" fill="#fff" text-anchor="middle">%s</text>`,
			x-14, yE, kT, x, yE+12, html.EscapeString(t.Nazwa))
	}
	// --- zasięgi zwyczajowe od punktu C (w przyszłości)
	var etZ []etykietaOsi
	for _, z := range append(append([]Zasieg{}, wy.IWM.ZN...), wy.IWM.ZP...) {
		if z.Cena < lo || z.Cena > hi {
			continue
		}
		y := sy(z.Cena)
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1.2" opacity="0.8"/>`, xKon, ml+pw, y, y, kZPN)
		etZ = append(etZ, etykietaOsi{y, z.Nazwa + " " + f5(z.Cena), kZPN})
	}
	sort.Slice(etZ, func(i, j int) bool { return etZ[i].y < etZ[j].y })
	for i := range etZ {
		if i > 0 && etZ[i].y-etZ[i-1].y < 12 {
			etZ[i].y = etZ[i-1].y + 12
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" style="paint-order:stroke" stroke="#fff" stroke-width="3">%s</text>`,
			xKon+42, etZ[i].y+3.5, kZPN, html.EscapeString(etZ[i].txt))
	}

	// --- etykiety na osi, rozsunięte
	sort.Slice(et, func(i, j int) bool { return et[i].y < et[j].y })
	for i := range et {
		if i > 0 && et[i].y-et[i-1].y < 18 {
			et[i].y = et[i-1].y + 18
		}
	}
	for _, v := range osY {
		y := sy(v)
		zakryta := false
		for _, e := range et {
			if math.Abs(e.y-y) < 13 {
				zakryta = true
				break
			}
		}
		if !zakryta {
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="12" fill="#607d8b">%s</text>`, ml+pw+8, y+4, f5(v))
		}
	}
	for _, e := range et {
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="17" rx="3" fill="%s"/><text x="%.1f" y="%.1f" font-size="11.5" font-weight="600" fill="#fff">%s</text>`,
			ml+pw+3, e.y-9, mr-6, e.kol, ml+pw+7, e.y+4, html.EscapeString(e.txt))
	}

	// --- tytuł i legenda
	fmt.Fprintf(&b, `<text x="%.1f" y="22" font-size="17" font-weight="700" fill="#263238">%s<tspan font-size="14" font-weight="400" fill="#546e7a" dx="12">%s · %d pkt · %s · %s</tspan></text>`,
		ml+4, html.EscapeString(strings.TrimSuffix(wy.Symbol, "=X")), html.EscapeString(wy.Sygnal), wy.Punkty, etykietaInterwalu(), wy.Data.Format(fmtDaty))
	leg := []struct{ kol, txt string }{{kTenkan, "Tenkan 9"}, {kKijun, "Kijun 26"}, {kChikou, "Chikou"}, {kSpanA, "Senkou A"}, {kSpanB, "Senkou B"},
		{kWe, "wejście"}, {kSL, "stop loss"}, {kTP, "take profit"}, {kCel, "inne cele"}, {kZPN, "ZN/ZP"}, {kT, "T1–T4"}, {kHenka, "Henka-Bi"}}
	x := ml + 4
	for _, l := range leg {
		fmt.Fprintf(&b, `<rect x="%.1f" y="35" width="14" height="4" fill="%s"/><text x="%.1f" y="41" font-size="12" fill="#455a64">%s</text>`, x, l.kol, x+18, l.txt)
		x += 18 + float64(len([]rune(l.txt)))*6.6 + 16
	}
	b.WriteString("</svg>")
	return b.String()
}

// krok siatki: 1, 2 lub 5 × potęga dziesięciu
func ladnyKrok(surowy float64) float64 {
	if surowy <= 0 {
		return 1
	}
	pot := math.Pow(10, math.Floor(math.Log10(surowy)))
	for _, m := range []float64{1, 2, 5, 10} {
		if surowy <= m*pot {
			return m * pot
		}
	}
	return 10 * pot
}
