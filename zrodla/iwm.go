package main

// Analiza według zasad z instrukcji „Ichimoku waves meter”: liczby Hosody z tabelą tolerancji,
// zasięgi czasowe T1–T4, liczniki bieżące, pomiar historyczny ABCD (fale N, Y, P, S),
// zasięgi zwyczajowe (nawykowe ZN i przeczące ZP), Jūgi, trzy warunki zakończenia fali N,
// głębokość korekty „C z ABD”, nogi Kyushu oraz filtr interwału tygodniowego.
//
// Liczenie świec zgodne z japońską analizą: świeca początkowa jest pierwsza (nie zerowa),
// a świeca wspólna dwóch odcinków liczy się w obu.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// ----------------------------------------------------------------------------- liczby Hosody

var liczbyPWN = []int{9, 17, 26, 33, 42, 65, 76, 129, 172, 226}
var liczbyWN = []int{51, 59, 67, 74, 83, 91, 97, 101, 126, 151, 200, 201, 257, 676}
var liczbyWsr = []int{13, 37, 47, 87}

type grupaTol struct {
	min, max int
	liczby   []int
}

// tolerancje cykli wg tabeli z instrukcji (Wmin–Wmax)
var tabelaTol = []grupaTol{
	{7, 11, []int{9}}, {13, 21, []int{13, 17}}, {24, 28, []int{26}}, {30, 37, []int{33, 37}},
	{39, 46, []int{42}}, {47, 47, []int{47}}, {49, 53, []int{51}}, {56, 72, []int{59, 65, 67}},
	{74, 74, []int{74}}, {75, 77, []int{76}}, {82, 84, []int{83}}, {87, 87, []int{87}},
	{90, 92, []int{91}}, {96, 98, []int{97}}, {100, 102, []int{101}}, {120, 138, []int{126, 129}},
	{148, 154, []int{151}}, {163, 179, []int{172}}, {200, 257, []int{200, 201, 226, 257}}, {665, 707, []int{676}},
}

func zawiera(l []int, x int) bool {
	for _, v := range l {
		if v == x {
			return true
		}
	}
	return false
}

// Klasa liczby świec: siła 3 = równa liczbie podstawowej lub dodatkowej, 2 = ±1 od niej albo równa średniej,
// 1 = w tolerancji z tabeli, 0 = poza tolerancją.
type KlasaCzasu struct {
	Sila   int
	Liczba int
	Opis   string
}

func klasyfikuj(c int) KlasaCzasu {
	if zawiera(liczbyPWN, c) {
		return KlasaCzasu{3, c, fmt.Sprintf("= %d (podstawowa)", c)}
	}
	if zawiera(liczbyWN, c) {
		return KlasaCzasu{3, c, fmt.Sprintf("= %d (dodatkowa)", c)}
	}
	for _, l := range [][]int{liczbyPWN, liczbyWN} {
		for _, x := range l {
			if absInt(c-x) == 1 {
				return KlasaCzasu{2, x, fmt.Sprintf("≈ %d (±1)", x)}
			}
		}
	}
	if zawiera(liczbyWsr, c) {
		return KlasaCzasu{2, c, fmt.Sprintf("= %d (średnia)", c)}
	}
	for _, g := range tabelaTol {
		if c >= g.min && c <= g.max {
			naj := g.liczby[0]
			for _, x := range g.liczby {
				if absInt(c-x) < absInt(c-naj) {
					naj = x
				}
			}
			return KlasaCzasu{1, naj, fmt.Sprintf("w tolerancji %d (%d–%d)", naj, g.min, g.max)}
		}
	}
	return KlasaCzasu{0, 0, "poza liczbami Hosody"}
}

func dlug(x, y Pivot) int { return y.Idx - x.Idx + 1 }

// metale jako „pary” XAUUSD / XAGUSD: w Yahoo to kontrakty GC=F i SI=F
var metaleYahoo = map[string]string{"XAUUSD=X": "GC=F", "XAGUSD=X": "SI=F"}

func symbolYahoo(sym string) string {
	if y, ok := metaleYahoo[strings.ToUpper(sym)]; ok {
		return y
	}
	return sym
}

func jestMetal(sym string) bool {
	s := strings.ToUpper(sym)
	return strings.HasPrefix(s, "XAU") || strings.HasPrefix(s, "XAG")
}

// liczba jednostek w 1 locie: złoto 100 uncji, srebro 5000 uncji, waluty – z konfiguracji (zwykle 100 000)
func jednostekLota(sym string, cfg Konfig) float64 {
	switch s := strings.ToUpper(sym); {
	case strings.HasPrefix(s, "XAU"):
		return 100
	case strings.HasPrefix(s, "XAG"):
		return 5000
	}
	if cfg.JednostekLot > 0 {
		return cfg.JednostekLot
	}
	return 100000
}

func rozmiarPipsa(sym string) float64 {
	s := strings.TrimSuffix(strings.ToUpper(sym), "=X")
	switch {
	case strings.HasPrefix(s, "XAU"):
		return 0.1
	case strings.HasPrefix(s, "XAG"):
		return 0.01
	}
	if len(s) == 6 {
		if strings.Contains(s, "JPY") {
			return 0.01
		}
		return 0.0001
	}
	return 1
}

func dataIdx(w *Wykres, idx int) time.Time {
	n := len(w.S) - 1
	if idx <= n {
		if idx < 0 {
			idx = 0
		}
		return w.S[idx].Data
	}
	return dodajSwiece(w.S[n].Data, idx-n)
}

// ----------------------------------------------------------------------------- pomiar bieżący ABC

type Pomiar struct {
	Jest     bool
	A, B, C  Pivot
	CWstepny bool // C to bieżące, jeszcze niepotwierdzone ekstremum korekty
	Kier     string
}

func biezacyPomiar(piv []Pivot, fale Fale, cena Cena) Pomiar {
	if cena.Uklad == "A-B-C" {
		return Pomiar{true, cena.A, cena.B, cena.C, false, cena.Kier}
	}
	if cena.Uklad == "korekta w toku" && fale.Kierunek != "" && len(piv) > 0 && !piv[len(piv)-1].Potw {
		p := potwierdzone(piv)
		if len(p) >= 2 {
			A, B, C := p[len(p)-2], p[len(p)-1], piv[len(piv)-1]
			if (fale.Kierunek == "wzrost" && B.Typ == 'H') || (fale.Kierunek == "spadek" && B.Typ == 'L') {
				return Pomiar{true, A, B, C, true, fale.Kierunek}
			}
		}
	}
	return Pomiar{}
}

// ----------------------------------------------------------------------------- zasięgi czasowe T1–T4

type LiniaT struct {
	Nazwa, Wzor string
	Idx         int
	OdA, OdC    int
	Klasa       KlasaCzasu
	Data        time.Time
	Plus        int // sesje od dziś (ujemne = w przeszłości)
	Wazna       bool
}

func liniiT(p Pomiar, w *Wykres) []LiniaT {
	if !p.Jest {
		return nil
	}
	dzis := len(w.S) - 1
	AB, BC, AC := dlug(p.A, p.B), dlug(p.B, p.C), dlug(p.A, p.C)
	def := []struct {
		n, wz string
		idx   int
	}{
		{"T1", fmt.Sprintf("|BD| = |AB| = %d", AB), p.B.Idx + AB - 1},
		{"T2", fmt.Sprintf("|CD| = |AB| = %d (kakugi)", AB), p.C.Idx + AB - 1},
		{"T2'", fmt.Sprintf("|BD| = |AC| = %d (kakugi, wariant)", AC), p.B.Idx + AC - 1},
		{"T3", fmt.Sprintf("|CD| = |AC| = %d", AC), p.C.Idx + AC - 1},
		{"T4", fmt.Sprintf("|CD| = |BC| = %d (wartość ekwiwalentna)", BC), p.C.Idx + BC - 1},
	}
	var out []LiniaT
	for _, d := range def {
		l := LiniaT{Nazwa: d.n, Wzor: d.wz, Idx: d.idx, OdA: d.idx - p.A.Idx + 1, OdC: d.idx - p.C.Idx + 1,
			Plus: d.idx - dzis, Wazna: d.idx > p.C.Idx}
		l.Klasa = klasyfikuj(l.OdA)
		l.Data = dataIdx(w, d.idx)
		out = append(out, l)
	}
	return out
}

// ----------------------------------------------------------------------------- liczniki bieżące

type Licznik struct {
	Od         string
	Ile        int
	Klasa      KlasaCzasu
	KlasaJutro KlasaCzasu
}

func liczniki(p Pomiar, w *Wykres) []Licznik {
	if !p.Jest {
		return nil
	}
	dzis := len(w.S) - 1
	var out []Licznik
	for _, x := range []struct {
		n string
		p Pivot
	}{{"A", p.A}, {"B", p.B}, {"C", p.C}} {
		ile := dzis - x.p.Idx + 1
		out = append(out, Licznik{x.n, ile, klasyfikuj(ile), klasyfikuj(ile + 1)})
	}
	return out
}

// ----------------------------------------------------------------------------- pomiar historyczny ABCD

type FalaH struct {
	Typ        string // N, Y, P, S
	Kier       string // kierunek ruchu A→B
	A, B, C, D Pivot
	AD         int
	KlasaAD    KlasaCzasu
	TrafCel    string // cel najbliższy punktowi D (w tolerancji), np. "N"
	TrafT      string // linia T, w którą trafił D (±2 świece)
}

type Odcinek struct {
	Start, Kon Pivot
	Kier       string
	Pips       float64
	Bary       int
}

type Historia struct {
	Fale          []FalaH
	Impulsy       []Odcinek
	TrafieniaCelu map[string]int
	FalN          int
	TrafieniaT    map[string]int
	SrAD          float64
	Typy          map[string]int
}

func historiaFal(piv []Pivot, w *Wykres, pip float64) Historia {
	h := Historia{TrafieniaCelu: map[string]int{}, TrafieniaT: map[string]int{}, Typy: map[string]int{}}
	p := potwierdzone(piv)
	widz := map[int]bool{}
	dodajImpuls := func(a, b Pivot) {
		if widz[a.Idx] {
			return
		}
		widz[a.Idx] = true
		k := "wzrost"
		if b.Cena < a.Cena {
			k = "spadek"
		}
		h.Impulsy = append(h.Impulsy, Odcinek{a, b, k, math.Abs(b.Cena-a.Cena) / pip, dlug(a, b)})
	}
	var sumAD, ileN int
	for i := 0; i+3 < len(p); i++ {
		A, B, C, D := p[i], p[i+1], p[i+2], p[i+3]
		atr := w.ATR[D.Idx]
		z := 1.0
		kier := "wzrost"
		if A.Typ == 'H' {
			z, kier = -1, "spadek"
		}
		cPoza := (C.Cena-A.Cena)*z < 0 // C za punktem A (przeciągnięty)
		dPoza := (D.Cena-B.Cena)*z > 0 // D za punktem B
		typ := ""
		switch {
		case cPoza && !dPoza && math.Abs(D.Cena-A.Cena) <= 0.5*atr:
			typ = "S"
		case !cPoza && dPoza:
			typ = "N"
		case cPoza && dPoza:
			typ = "Y"
		case !cPoza && !dPoza:
			typ = "P"
		}
		f := FalaH{Typ: typ, Kier: kier, A: A, B: B, C: C, D: D, AD: dlug(A, D)}
		f.KlasaAD = klasyfikuj(f.AD)
		h.Typy[typ]++
		if typ == "N" || typ == "Y" {
			dodajImpuls(A, B)
			dodajImpuls(C, D)
		}
		if typ == "N" {
			cele := celeCenowe(A.Cena, B.Cena, C.Cena, kier)
			tol := math.Max(0.3*atr, 0.05*math.Abs(B.Cena-A.Cena))
			naj, najD := "", math.Inf(1)
			for _, nz := range []string{"NT", "V", "N", "E", "2V", "2E", "3V", "3E"} {
				cl := cele[nz]
				if !cl.Jest {
					continue
				}
				if d := math.Abs(D.Cena - cl.Cena); d < najD {
					naj, najD = nz, d
				}
			}
			if najD <= tol {
				f.TrafCel = naj
			}
			for _, t := range liniiT(Pomiar{true, A, B, C, false, kier}, w) {
				if t.Wazna && absInt(t.Idx-D.Idx) <= 2 {
					f.TrafT = t.Nazwa
					break
				}
			}
		}
		h.Fale = append(h.Fale, f)
	}
	// statystyka z ostatnich (najwyżej 10) fal N
	for i := len(h.Fale) - 1; i >= 0 && ileN < 10; i-- {
		f := h.Fale[i]
		if f.Typ != "N" {
			continue
		}
		ileN++
		sumAD += f.AD
		if f.TrafCel != "" {
			h.TrafieniaCelu[f.TrafCel]++
		}
		if f.TrafT != "" {
			h.TrafieniaT[strings.TrimSuffix(f.TrafT, "'")]++
		}
	}
	h.FalN = ileN
	if ileN > 0 {
		h.SrAD = float64(sumAD) / float64(ileN)
	}
	return h
}

// najczęściej trafiany cel w historii (nazwa i liczba trafień)
func (h Historia) ulubionyCel() (string, int) {
	naj, ile := "", 0
	for _, nz := range []string{"NT", "V", "N", "E", "2V", "2E", "3V", "3E"} {
		if h.TrafieniaCelu[nz] > ile {
			naj, ile = nz, h.TrafieniaCelu[nz]
		}
	}
	return naj, ile
}

// ----------------------------------------------------------------------------- zasięgi zwyczajowe

type Zasieg struct {
	Nazwa  string
	Pips   float64
	Bary   int
	Cena   float64
	Idx    int
	Data   time.Time
	Zrodlo string
}

// ZN – dawny impuls powtórzony w tym samym kierunku, ZP – powtórzony w kierunku przeciwnym.
// Oba odmierzane od punktu odniesienia (C), z pominięciem impulsów sąsiadujących z bieżącą falą.
func zasiegiZwyczajowe(h Historia, od Pivot, przedIdx int, kier string, w *Wykres, pip float64) (zn, zp []Zasieg) {
	z := znakKier(kier)
	var kand []Odcinek
	for _, o := range h.Impulsy {
		if o.Kon.Idx < przedIdx {
			kand = append(kand, o)
		}
	}
	if len(kand) == 0 {
		return
	}
	rozm := make([]float64, len(kand))
	for i, o := range kand {
		rozm[i] = o.Pips
	}
	sort.Float64s(rozm)
	med := rozm[len(rozm)/2]
	for i := len(kand) - 1; i >= 0; i-- { // od najnowszych
		o := kand[i]
		if o.Pips > 2.5*med {
			continue // ruch nietypowy, zbyt gwałtowny
		}
		zs := Zasieg{Pips: o.Pips, Bary: o.Bary, Cena: od.Cena + z*o.Pips*pip, Idx: od.Idx + o.Bary - 1,
			Zrodlo: fmt.Sprintf("impuls %s → %s", o.Start.Data.Format(fmtDaty), o.Kon.Data.Format(fmtDaty))}
		zs.Data = dataIdx(w, zs.Idx)
		if o.Kier == kier && len(zn) < 3 {
			zs.Nazwa = fmt.Sprintf("ZN%d", len(zn)+1)
			zn = append(zn, zs)
		} else if o.Kier != kier && len(zp) < 5 {
			zs.Nazwa = fmt.Sprintf("ZP%d", len(zp)+1)
			zp = append(zp, zs)
		}
	}
	return
}

// ----------------------------------------------------------------------------- Jūgi

type JugiT struct {
	Nazwa string
	Idx   int
	Plus  int
	Data  time.Time
	AD    int
}

// Jūgi: czas |AD| ostatniej zakończonej fali N odmierzony od jej punktu B i od punktu C
func jugi(h Historia, w *Wykres) ([]JugiT, *FalaH) {
	dzis := len(w.S) - 1
	for i := len(h.Fale) - 1; i >= 0; i-- {
		f := h.Fale[i]
		if f.Typ != "N" {
			continue
		}
		var out []JugiT
		for _, x := range []struct {
			n string
			p Pivot
		}{{"Jūgi od B", f.B}, {"Jūgi od C", f.C}} {
			idx := x.p.Idx + f.AD - 1
			out = append(out, JugiT{x.n, idx, idx - dzis, dataIdx(w, idx), f.AD})
		}
		return out, &h.Fale[i]
	}
	return nil, nil
}

// ----------------------------------------------------------------------------- warunki zakończenia fali N

type WarunkiN struct {
	Jest             bool
	DIdx             int
	DCena            float64
	CzasT            string // A: która linia T
	CzasAD           KlasaCzasu
	CenaCel          []string
	WarA, WarB, WarC bool
	Spelnione        int
	Swiezy           bool // ekstremum D powstało w ostatnich 3 sesjach
	DData            time.Time
	CelKlasyczny     bool // cena doszła do V, N, E, NT lub ich wielokrotności (nie tylko do ZPN)
	Pewna            bool // zakończenie potwierdzone wg zaostrzonych kryteriów skanera
}

func warunkiFaliN(p Pomiar, linie []LiniaT, cele map[string]Cel, zpn []Zasieg, w *Wykres) WarunkiN {
	if !p.Jest || p.CWstepny {
		return WarunkiN{}
	}
	n := len(w.S) - 1
	z := znakKier(p.Kier)
	if p.C.Idx >= n {
		return WarunkiN{}
	}
	r := WarunkiN{Jest: true, DIdx: p.C.Idx + 1, DCena: w.S[p.C.Idx+1].H}
	if z < 0 {
		r.DCena = w.S[p.C.Idx+1].L
	}
	for i := p.C.Idx + 1; i <= n; i++ {
		v := w.S[i].H
		if z < 0 {
			v = w.S[i].L
		}
		if (v-r.DCena)*z > 0 {
			r.DCena, r.DIdx = v, i
		}
	}
	r.Swiezy = r.DIdx >= n-2
	r.DData = w.S[r.DIdx].Data
	for _, t := range linie {
		if t.Nazwa == "T4" || !t.Wazna {
			continue
		}
		if absInt(t.Idx-r.DIdx) <= 1 {
			r.CzasT = t.Nazwa
			r.WarA = true
			break
		}
	}
	r.CzasAD = klasyfikuj(r.DIdx - p.A.Idx + 1)
	r.WarB = r.CzasAD.Sila >= 1
	atr := w.ATR[r.DIdx]
	tol := 0.25 * atr
	for _, nz := range []string{"V", "N", "E", "NT", "2V", "2E", "3V", "3E", "4V", "4E", "5V", "5E", "6V", "6E", "7V", "7E"} {
		cl, ok := cele[nz]
		if !ok || !cl.Jest {
			continue
		}
		if math.Abs(r.DCena-cl.Cena) <= tol || ((r.DCena-cl.Cena)*z > 0 && (r.DCena-cl.Cena)*z <= 0.5*atr) {
			r.CenaCel = append(r.CenaCel, nz)
			r.CelKlasyczny = true
		}
	}
	for _, zs := range zpn {
		if math.Abs(r.DCena-zs.Cena) <= tol {
			r.CenaCel = append(r.CenaCel, zs.Nazwa)
		}
	}
	r.WarC = len(r.CenaCel) > 0
	r.Pewna = r.WarA && r.WarB && (r.CelKlasyczny || (r.WarC && r.CzasAD.Sila >= 2))
	for _, b := range []bool{r.WarA, r.WarB, r.WarC} {
		if b {
			r.Spelnione++
		}
	}
	return r
}

// ----------------------------------------------------------------------------- C z ABD

type PoziomC struct {
	Opis string
	Cena float64
}

// głębokość korekty, przy której cel trafi w poziom D: N → C = D − (B−A), NT → C = (D+A)/2, V → C = B − (D−B)
func cZABD(A, B Pivot, D float64, nazwaD string, kier string) []PoziomC {
	z := znakKier(kier)
	var out []PoziomC
	for _, c := range []PoziomC{
		{"N", D - (B.Cena - A.Cena)},
		{"NT", (D + A.Cena) / 2},
		{"V", B.Cena - (D - B.Cena)},
	} {
		// C musi leżeć między A i B
		if (c.Cena-A.Cena)*z > 0 && (B.Cena-c.Cena)*z > 0 {
			out = append(out, PoziomC{fmt.Sprintf("C dla celu %s = %s (%s)", c.Opis, nazwaD, f5(D)), c.Cena})
		}
	}
	return out
}

// ----------------------------------------------------------------------------- nogi Kyushu

type Kyushu struct {
	Jest       bool
	Kolor      string // "biały" (wzrostowy) / "czarny" (spadkowy)
	Seria      int
	PoprzSeria int
	Zmiana     bool // kolor zmienił się w ostatnich 2 sesjach po serii ≥ 9
}

// słupek „świecy dziewięciu okresów”: zamknięcie porównane z otwarciem sprzed 9 okresów (licząc bieżący)
func nogiKyushu(s []Swieca, okres int) Kyushu {
	n := len(s) - 1
	if okres < 2 || n < okres*3 {
		return Kyushu{}
	}
	kol := make([]int, len(s))
	for i := okres - 1; i <= n; i++ {
		ref := s[i-okres+1].O
		switch {
		case s[i].C > ref:
			kol[i] = 1
		case s[i].C < ref:
			kol[i] = -1
		default:
			kol[i] = kol[i-1]
		}
	}
	k := Kyushu{Jest: true}
	i := n
	for i >= okres && kol[i] == kol[n] {
		k.Seria++
		i--
	}
	for j := i; j >= okres && kol[j] == kol[i]; j-- {
		k.PoprzSeria++
	}
	k.Kolor = "biały"
	if kol[n] < 0 {
		k.Kolor = "czarny"
	}
	k.Zmiana = k.Seria <= 2 && k.PoprzSeria >= 9
	return k
}

// ----------------------------------------------------------------------------- interwał tygodniowy

type Tydzien struct {
	Jest      bool
	Ich       OcenaIch
	Struktura string
	Kier      string
}

func tygodniowe(s []Swieca) []Swieca {
	var out []Swieca
	klucz := func(t time.Time) (int, int) {
		if jestH4() { // dla H4 wyższym interwałem są świece dzienne (dzień handlowy do 17:00 NY)
			d := dzienHandlowy(t)
			return d.Year(), d.YearDay()
		}
		return t.ISOWeek()
	}
	for _, x := range s {
		r1, t1 := klucz(x.Data)
		if n := len(out); n > 0 {
			r0, t0 := klucz(out[n-1].Data)
			if r0 == r1 && t0 == t1 {
				o := &out[n-1]
				o.H = math.Max(o.H, x.H)
				o.L = math.Min(o.L, x.L)
				o.C = x.C
				continue
			}
		}
		out = append(out, x)
	}
	return out
}

func analizaTygodnia(s []Swieca, cfg Konfig) Tydzien {
	tyg := tygodniowe(s)
	ic := cfg.Ichimoku
	if len(tyg) < ic.SenkouB+ic.Kijun+5 {
		return Tydzien{}
	}
	w := policzIchimoku(tyg, ic, cfg.ZigzagATROkres)
	piv, tr := zigzag(w, cfg.ZigzagATRMnoz, false)
	f := analizaFal(piv, tr)
	t := Tydzien{Jest: true, Ich: ocenaIchimoku(w, ic.Kijun), Struktura: f.Struktura}
	switch {
	case t.Ich.Punkty >= 2:
		t.Kier = "wzrost"
	case t.Ich.Punkty <= -2:
		t.Kier = "spadek"
	}
	return t
}

// ----------------------------------------------------------------------------- całość

type AnalizaIWM struct {
	Pip       float64
	Pomiar    Pomiar
	LinieT    []LiniaT
	Liczniki  []Licznik
	Historia  Historia
	ZN, ZP    []Zasieg
	ZNA, ZPA  []Zasieg // te same zasięgi odmierzone od punktu A
	Box       BoxRange
	Jugi      []JugiT
	JugiFala  *FalaH
	Warunki   WarunkiN
	CzABD     []PoziomC
	Kyushu    Kyushu
	Tydzien   Tydzien
	Zbieznosc map[string][]string // cel → zasięgi zwyczajowe w pobliżu
	CeleY     *Cel                // zasięg fali Y, gdy wstępne C wyszło poza A
}

func analizaIWM(sym string, w *Wykres, piv []Pivot, fale Fale, cena Cena, cfg Konfig) AnalizaIWM {
	a := AnalizaIWM{Pip: rozmiarPipsa(sym), Zbieznosc: map[string][]string{}}
	a.Pomiar = biezacyPomiar(piv, fale, cena)
	a.LinieT = liniiT(a.Pomiar, w)
	a.Liczniki = liczniki(a.Pomiar, w)
	a.Historia = historiaFal(piv, w, a.Pip)
	a.Jugi, a.JugiFala = jugi(a.Historia, w)
	a.Kyushu = nogiKyushu(w.S, cfg.KyushuOkres)
	a.Box = wykryjBox(w)
	a.Tydzien = analizaTygodnia(w.S, cfg)
	if !a.Pomiar.Jest {
		return a
	}
	p := a.Pomiar
	a.ZN, a.ZP = zasiegiZwyczajowe(a.Historia, p.C, p.A.Idx, p.Kier, w, a.Pip)
	// zasięgi od A: długość dawnych impulsów odłożona od początku fali (A→D) – drugi, niezależny pomiar celu
	a.ZNA, a.ZPA = zasiegiZwyczajowe(a.Historia, p.A, p.A.Idx, p.Kier, w, a.Pip)
	for i := range a.ZNA {
		a.ZNA[i].Nazwa += " od A"
	}
	for i := range a.ZPA {
		a.ZPA[i].Nazwa += " od A"
	}
	atr := w.ATR[len(w.S)-1]
	if cena.Uklad == "A-B-C" {
		for _, nz := range []string{"NT", "V", "N", "E", "2V", "2E"} {
			cl := cena.Cele[nz]
			if !cl.Jest {
				continue
			}
			for _, zs := range append(append(append(append([]Zasieg{}, a.ZN...), a.ZP...), a.ZNA...), a.ZPA...) {
				if math.Abs(zs.Cena-cl.Cena) <= 0.3*atr {
					a.Zbieznosc[nz] = append(a.Zbieznosc[nz], zs.Nazwa)
				}
			}
		}
		a.Warunki = warunkiFaliN(p, a.LinieT, cena.Cele, append(append([]Zasieg{}, a.ZN...), a.ZP...), w)
	}
	if p.CWstepny {
		z := znakKier(p.Kier)
		if (p.C.Cena-p.A.Cena)*z < 0 { // fala Y: C przeciągnięte za A, zasięg Y: |BD| = |CA|
			c := Cel{"Y", p.B.Cena + (p.A.Cena - p.C.Cena), true}
			a.CeleY = &c
		}
		// C z ABD: jak głęboka może być korekta, żeby cel trafił w zasięg zwyczajowy odmierzony od A
		znA, zpA := zasiegiZwyczajowe(a.Historia, p.A, p.A.Idx, p.Kier, w, a.Pip)
		for _, zs := range append(znA, zpA...) {
			if (zs.Cena-p.B.Cena)*z <= 0 {
				continue // poziom D musi leżeć za punktem B
			}
			a.CzABD = append(a.CzABD, cZABD(p.A, p.B, zs.Cena, zs.Nazwa+" od A", p.Kier)...)
			if len(a.CzABD) >= 6 {
				break
			}
		}
	}
	return a
}

// ----------------------------------------------------------------------------- Box Range

// BoxRange – konsolidacja: ostatnie świece (bez bieżącej) w wąskim przedziale, cena wielokrotnie przecina Kijun.
// Sygnały wewnątrz boksu są zawodne; wybicie z boksu w kierunku trendu jest sygnałem.
type BoxRange struct {
	Jest      bool
	Gora, Dol float64
	Swiec     int
}

func wykryjBox(w *Wykres) BoxRange {
	n := len(w.S) - 1
	if n < 60 || w.ATR[n] <= 0 {
		return BoxRange{}
	}
	atr := w.ATR[n]
	var b BoxRange
	hi, lo := w.S[n-1].H, w.S[n-1].L
	for k := 1; k <= 52 && n-k >= 0; k++ {
		s := w.S[n-k]
		hi, lo = math.Max(hi, s.H), math.Min(lo, s.L)
		if hi-lo > 3.5*atr {
			break
		}
		if k >= 15 {
			b = BoxRange{true, hi, lo, k}
		}
	}
	if !b.Jest {
		return BoxRange{}
	}
	przec := 0
	for i := n - b.Swiec + 1; i < n; i++ {
		if (w.S[i].C-w.Kijun[i])*(w.S[i-1].C-w.Kijun[i-1]) < 0 {
			przec++
		}
	}
	if przec < 3 {
		return BoxRange{} // wąsko, ale bez „piłowania” Kijun – raczej spokojny trend niż boks
	}
	return b
}

// położenie ceny względem boksu: 1 – wybicie w kierunku kier, 0 – w boksie, -1 – wybicie przeciw
func (b BoxRange) polozenie(c float64, kier string) int {
	switch {
	case !b.Jest || kier == "":
		return 0
	case c > b.Gora:
		if kier == "wzrost" {
			return 1
		}
		return -1
	case c < b.Dol:
		if kier == "spadek" {
			return 1
		}
		return -1
	}
	return 0
}
