package main

// Karta „Co dziś zrobić”: jedna decyzja na parę (akcja, zlecenie, cena, SL, TP, ważność, unieważnienie)
// oraz wielkość pozycji w lotach z przeliczeniem wartości pipsa na walutę rachunku.

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"
)

type Decyzja struct {
	Akcja       string // KUP, SPRZEDAJ, CZEKAJ NA STREFĘ, CZEKAJ NA H4, ZAMKNIJ CZĘŚĆ, NIC
	Kier        string
	Zlecenie    string
	Cena        float64
	SL          float64
	TP          []PoziomTP
	WazneDo     string
	Uniew       string
	Zrodlo      string // skąd poziomy: "D1", "H4", "H4 w strefie D1"
	Uwaga       string
	Poziomy     bool
	Loty        float64
	LotyOpis    string
	RyzykoKwota float64
	SLPips      float64
	Wazna       bool // decyzja wymagająca działania (do góry karty)
	Scen        string
	WartPipsa   float64 // wartość 1 pipsa dla 1 lota w walucie rachunku
	RyzykoRzecz float64 // faktyczna strata na stopie przy wyliczonych lotach
}

func (d Decyzja) klasa() string {
	switch d.Akcja {
	case "KUP":
		return "kup"
	case "SPRZEDAJ":
		return "sprz"
	case "ZAMKNIJ CZĘŚĆ":
		return "obs"
	case "CZEKAJ NA STREFĘ", "CZEKAJ NA H4":
		return "cz"
	}
	return ""
}

// najbliższy termin z teorii czasu (linia T lub dzień zmiany), po którym zlecenie traci ważność
func terminWaznosci(w *Wynik) string {
	n := terminSwiec(w)
	d := dodajSwiece(w.Data, n).Format(fmtDaty)
	for _, t := range w.IWM.LinieT {
		if t.Wazna && t.Plus == n {
			return d + " (" + t.Nazwa + ")"
		}
	}
	for _, p := range w.Czas.PlusDni {
		if p == n {
			return d + " (Henka-Bi)"
		}
	}
	return fmt.Sprintf("%s (%s)", d, swiec(n))
}

func zleceniePotw(kier string, rynkowe bool) string {
	if rynkowe {
		if kier == "spadek" {
			return "SELL – rynkowe"
		}
		return "BUY – rynkowe"
	}
	if kier == "spadek" {
		return "SELL LIMIT"
	}
	return "BUY LIMIT"
}

func akcjaKier(kier string) string {
	if kier == "spadek" {
		return "SPRZEDAJ"
	}
	return "KUP"
}

// decyzja dla jednej pary – na podstawie sygnału, planu i (w trybie D1) potwierdzenia H4
func decyzja(w *Wynik, cfg Konfig) Decyzja {
	p := w.Plan
	d := Decyzja{Akcja: "NIC", Zlecenie: "—", Kier: p.Kier, Zrodlo: etykietaInterwalu()}
	if p.JestUniew {
		d.Uniew = fmt.Sprintf("zamknięcie za punktem A (%s)", f5(p.Uniewaznienie))
	}
	h4 := w.H4
	sygWejscia := strings.HasPrefix(w.Sygnal, "KUPNO") || strings.HasPrefix(w.Sygnal, "SPRZEDAŻ")
	switch {
	case w.Sygnal == "REALIZACJA ZYSKU" || strings.HasSuffix(w.Sygnal, "/ UWAGA"):
		d.Akcja = "ZAMKNIJ CZĘŚĆ"
		d.Zlecenie = "dla otwartej pozycji"
		d.Uwaga = "cel osiągnięty w czasie zmiany – jeśli masz pozycję w kierunku fali, zamknij część i przesuń stop; nowej pozycji nie otwieraj"
		d.Wazna = true
	case sygWejscia && p.Jest:
		d.Akcja = akcjaKier(p.Kier)
		d.Zlecenie = zleceniePotw(p.Kier, true)
		d.Cena, d.SL, d.TP, d.Poziomy = p.Wejscie, p.SL, p.TP, true
		d.WazneDo = "przy najbliższym otwarciu"
		d.Wazna = true
		if h4.Jest && cfg.WymagajH4 && h4.Stan != "potwierdza" {
			d.Akcja = "CZEKAJ NA H4"
			d.Zlecenie = "—"
			d.WazneDo = terminWaznosci(w)
			d.Uwaga = "D1 daje sygnał, ale H4 " + h4.Stan + " – wejdź, gdy H4 potwierdzi kierunek"
		} else if h4.Jest {
			d.Uwaga = "H4 potwierdza kierunek"
		}
	case h4.Jest && h4.Wejscie:
		d.Akcja = akcjaKier(h4.Kier)
		d.Kier = h4.Kier
		d.Zlecenie = zleceniePotw(h4.Kier, true)
		d.Cena, d.SL, d.TP, d.Poziomy = h4.Cena, h4.SL, h4.TP, true
		d.Zrodlo = "H4 w strefie D1"
		d.WazneDo = "przy najbliższym otwarciu"
		d.Uwaga = h4.Opis
		d.Wazna = true
	case p.Jest && w.Sygnal != "brak" && (p.Typ == "czekaj" || p.Typ == "po korekcie"):
		d.Akcja = "CZEKAJ NA STREFĘ"
		d.Cena, d.SL, d.TP, d.Poziomy = p.Wejscie, p.SL, p.TP, true
		d.WazneDo = terminWaznosci(w)
		if p.Typ == "czekaj" {
			d.Zlecenie = zleceniePotw(p.Kier, false)
			d.Uwaga = "trend trwa – zlecenie oczekujące przy cofnięciu"
		} else {
			d.Zlecenie = "alert w strefie"
			d.Uwaga = "korekta trwa – wejście po świecy odwrotu w strefie"
			if h4.Jest {
				d.Uwaga += " albo gdy H4 potwierdzi kierunek"
			}
		}
		d.Wazna = true
	}
	if d.Poziomy && len(d.TP) > 0 && d.TP[0].RR < 1 && d.Akcja != "ZAMKNIJ CZĘŚĆ" {
		d.Uwaga = strings.TrimPrefix(d.Uwaga+"; najbliższy cel < 1 × ryzyko", "; ")
	}
	return d
}

// ----------------------------------------------------------------------------- wielkość pozycji

type Kursy struct {
	cfg    Konfig
	csvDir string
	zamk   map[string]float64 // para (np. EURUSD) → ostatnie zamknięcie ze skanu
	cache  map[string]float64
	brak   map[string]bool
}

func noweKursy(cfg Konfig, csvDir string) *Kursy {
	return &Kursy{cfg: cfg, csvDir: csvDir, zamk: map[string]float64{}, cache: map[string]float64{}, brak: map[string]bool{}}
}

func (k *Kursy) dodaj(sym string, c float64) {
	k.zamk[strings.TrimSuffix(strings.ToUpper(sym), "=X")] = c
}

// kurs: ile jednostek waluty „do” za 1 jednostkę waluty „z”
func (k *Kursy) kurs(z, do string) (float64, bool) {
	z, do = strings.ToUpper(z), strings.ToUpper(do)
	if z == do {
		return 1, true
	}
	if v, ok := k.zamk[z+do]; ok {
		return v, true
	}
	if v, ok := k.zamk[do+z]; ok && v > 0 {
		return 1 / v, true
	}
	klucz := z + do
	if v, ok := k.cache[klucz]; ok {
		return v, true
	}
	if k.brak[klucz] {
		return 0, false
	}
	for _, s := range []struct {
		sym string
		odw bool
	}{{z + do + "=X", false}, {do + z + "=X", true}} {
		var dane []Swieca
		var err error
		if k.csvDir != "" {
			dane, err = wczytajCSV(k.csvDir, s.sym)
		} else {
			dane, err = pobierzYahoo(s.sym, "5d")
		}
		if err == nil && len(dane) > 0 && dane[len(dane)-1].C > 0 {
			v := dane[len(dane)-1].C
			if s.odw {
				v = 1 / v
			}
			k.cache[klucz] = v
			return v, true
		}
	}
	k.brak[klucz] = true
	return 0, false
}

// liczy loty tak, żeby strata na stopie = kapitał × ryzyko%
func wielkoscPozycji(d *Decyzja, sym string, cfg Konfig, k *Kursy) {
	if !d.Poziomy || d.Cena == 0 || d.SL == 0 || cfg.Kapital <= 0 || cfg.RyzykoProc <= 0 {
		return
	}
	pip := rozmiarPipsa(sym)
	d.SLPips = math.Abs(d.Cena-d.SL) / pip
	s := strings.TrimSuffix(strings.ToUpper(sym), "=X")
	if len(s) != 6 || d.SLPips <= 0 {
		return
	}
	kwot := s[3:]
	kursQ, ok := k.kurs(kwot, cfg.WalutaKonta)
	if !ok {
		d.LotyOpis = fmt.Sprintf("brak kursu %s/%s – policz ręcznie", kwot, cfg.WalutaKonta)
		return
	}
	jedn := cfg.JednostekLot
	if jedn <= 0 {
		jedn = 100000
	}
	wartPipsa := pip * jedn * kursQ // wartość 1 pipsa dla 1 lota w walucie rachunku
	d.RyzykoKwota = cfg.Kapital * cfg.RyzykoProc / 100
	loty := d.RyzykoKwota / (d.SLPips * wartPipsa)
	krok := cfg.KrokLot
	if krok <= 0 {
		krok = 0.01
	}
	loty = math.Floor(loty/krok+1e-9) * krok
	d.Loty = loty
	d.WartPipsa = wartPipsa
	d.RyzykoRzecz = loty * d.SLPips * wartPipsa
	if loty < cfg.MinLot {
		d.LotyOpis = fmt.Sprintf("poniżej min. lota (%.2f) – stop za daleko przy tym kapitale", cfg.MinLot)
		return
	}
	d.LotyOpis = fmt.Sprintf("%.2f lota · ryzyko %.0f %s · 1 pips = %.2f %s/lot", loty, d.RyzykoKwota, cfg.WalutaKonta, wartPipsa, cfg.WalutaKonta)
}

// ----------------------------------------------------------------------------- HTML

func kartaHTML(wyniki []Wynik, cfg Konfig) string {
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
	fmt.Fprintf(&b, "<h2>Co dziś zrobić</h2><p class='mn'>Kapitał %.0f %s, ryzyko %.1f%% na transakcję = %.0f %s. "+
		"Wielkość pozycji liczona tak, żeby strata na stopie mieściła się w tej kwocie. Zmienisz to w panelu (Ustawienia) albo w config.json.</p>",
		cfg.Kapital, cfg.WalutaKonta, cfg.RyzykoProc, cfg.Kapital*cfg.RyzykoProc/100, cfg.WalutaKonta)
	b.WriteString("<table class='karta'><tr><th>Para</th><th>Akcja</th><th>Zlecenie</th><th>Cena</th><th>SL</th><th>TP1</th><th>TP2</th>" +
		"<th>Wielkość</th><th>Ważne do</th><th>Unieważnij, gdy</th><th>Uwagi</th></tr>")
	ileNic := 0
	for _, w := range l {
		d := w.Decyzja
		if d.Akcja == "NIC" {
			ileNic++
			continue
		}
		tp := func(i int) string {
			if i < len(d.TP) {
				return fmt.Sprintf("%s<br><small>%s · %.1f×R</small>", f5(d.TP[i].Cena), e(d.TP[i].Nazwa), d.TP[i].RR)
			}
			return "—"
		}
		cena, sl := "—", "—"
		if d.Poziomy {
			cena, sl = f5(d.Cena), fmt.Sprintf("%s<br><small>%.0f pips</small>", f5(d.SL), d.SLPips)
		}
		wielk := "—"
		if d.LotyOpis != "" {
			if d.Loty >= cfg.MinLot {
				wielk = fmt.Sprintf("<b>%.2f lota</b><br><small>ryzyko %.0f %s</small>", d.Loty, d.RyzykoKwota, e(cfg.WalutaKonta))
			} else {
				wielk = "<small>" + e(d.LotyOpis) + "</small>"
			}
		}
		fmt.Fprintf(&b, "<tr class='%s'><td><b>%s</b><br><small>%s · %d pkt</small></td><td><span class='ak %s'>%s</span><br><small>%s</small></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td><small>%s</small></td><td><small>%s</small></td></tr>",
			d.klasa(), e(strings.TrimSuffix(w.Symbol, "=X")), e(w.Sygnal), w.Punkty, d.klasa(), e(d.Akcja), e(d.Zrodlo+d.Scen), e(d.Zlecenie), cena, sl, tp(0), tp(1),
			wielk, e(d.WazneDo), e(d.Uniew), e(d.Uwaga))
	}
	b.WriteString("</table>")
	if ileNic > 0 {
		var nic []string
		for _, w := range l {
			if w.Decyzja.Akcja == "NIC" {
				nic = append(nic, strings.TrimSuffix(w.Symbol, "=X"))
			}
		}
		fmt.Fprintf(&b, "<p class='mn'>Bez działania (%d): %s.</p>", ileNic, e(strings.Join(nic, ", ")))
	}
	b.WriteString(`<details class='co'><summary>Co to znaczy?</summary><div>` +
		`<b>KUP / SPRZEDAJ</b> – wejście przy najbliższym otwarciu; poziomy z planu (źródło D1 albo „H4 w strefie D1”, gdy wejście wyznaczył wykres 4h). ` +
		`<b>CZEKAJ NA STREFĘ</b> – trend jest, ale cena jest za daleko albo trwa korekta: zlecenie oczekujące (LIMIT) albo alert w strefie wejścia. ` +
		`<b>CZEKAJ NA H4</b> – D1 daje sygnał, ale wykres 4h jeszcze go nie potwierdza. ` +
		`<b>ZAMKNIJ CZĘŚĆ</b> – dla otwartej pozycji: cel osiągnięty w czasie zmiany. ` +
		`<b>Ważne do</b> – najbliższa linia T albo dzień Henka-Bi; po tym terminie zlecenie oczekujące usuń i poczekaj na nowy skan. ` +
		`<b>Unieważnij, gdy</b> – poziom, którego przebicie łamie układ fal. ` +
		`<b>×R</b> – zysk do celu jako wielokrotność ryzyka (odległości do SL). ` +
		`Wielkość pozycji: (kapitał × ryzyko%) ÷ (odległość SL w pipsach × wartość pipsa); wartość pipsa przeliczona na walutę rachunku z bieżących kursów.` +
		`</div></details>`)
	return b.String()
}

const stylKarty = `.karta td,.karta th{font-size:12.5px;vertical-align:top}.karta small{color:#607d8b}
.ak{display:inline-block;padding:1px 8px;border-radius:10px;font-weight:600;font-size:12px;background:#eceff1}
.ak.kup{background:#2e7d32;color:#fff}.ak.sprz{background:#c62828;color:#fff}.ak.obs{background:#ef6c00;color:#fff}.ak.cz{background:#1565c0;color:#fff}
tr.cz{background:#e3f2fd}`

var _ = time.Now
