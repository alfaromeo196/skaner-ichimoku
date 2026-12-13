package main

// Dziennik sygnałów: skaner zapamiętuje swoje sygnały KUP/SPRZEDAJ i przy kolejnych skanach
// sprawdza ich los na nowych świecach. Zasady prowadzenia (takie same w teście wstecznym):
// połowa pozycji zamykana na TP1 i stop przesuwany na wejście, reszta na TP2 albo na wejściu;
// stop przed TP1 = −1R; po upływie limitu świec pozycja zamykana po cenie zamknięcia.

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

type Pozycja struct {
	ID           string    `json:"id"`
	Symbol       string    `json:"symbol"`
	Interwal     string    `json:"interwal"`
	Kier         string    `json:"kierunek"`
	Zrodlo       string    `json:"zrodlo"`
	DataSygnalu  time.Time `json:"data_sygnalu"`
	Wejscie      float64   `json:"wejscie"`
	SLStart      float64   `json:"sl_start"`
	SL           float64   `json:"sl"`
	TP           []float64 `json:"tp"`
	TPNazwy      []string  `json:"tp_nazwy"`
	Loty         float64   `json:"loty"`
	TP1          bool      `json:"tp1_osiagniety"`
	Otwarta      bool      `json:"otwarta"`
	Wynik        string    `json:"wynik"`
	R            float64   `json:"r"`
	DataZamk     time.Time `json:"data_zamkniecia"`
	OstSwieca    time.Time `json:"ostatnia_sprawdzona"`
	Swiec        int       `json:"swiec"`
	Typ          string    `json:"typ"` // rynkowe / limit
	Oczekuje     bool      `json:"oczekuje"`
	WaznoscSwiec int       `json:"waznosc_swiec"`
	CzekaSwiec   int       `json:"czeka_swiec"`
	Uniew        float64   `json:"uniewaznienie"`
	NaOtwarciu   bool      `json:"wejscie_na_otwarciu"`
	Anulowana    bool      `json:"anulowana"`
	DataWejscia  time.Time `json:"data_wejscia"`
	KosztR       float64   `json:"koszt_r"`
	Rady         []string  `json:"-"`
	NowySL       float64   `json:"-"`
}

type Dziennik struct {
	Pozycje []Pozycja         `json:"pozycje"`
	Stan    map[string]string `json:"ostatnie_akcje"` // symbol → akcja z poprzedniego skanu (do powiadomień)
	plik    string
}

func wczytajDziennik(baza string) *Dziennik {
	d := &Dziennik{Stan: map[string]string{}, plik: filepath.Join(baza, "dziennik_sygnalow_"+etykietaInterwalu()+".json")}
	if b, err := os.ReadFile(d.plik); err == nil {
		json.Unmarshal(b, d)
		if d.Stan == nil {
			d.Stan = map[string]string{}
		}
	}
	return d
}

func (d *Dziennik) zapisz() error {
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(d.plik, b, 0o644)
}

func rWartosc(p Pozycja, cena float64) float64 {
	ryz := math.Abs(p.Wejscie - p.SLStart)
	if ryz == 0 {
		return 0
	}
	return (cena - p.Wejscie) * znakKier(p.Kier) / ryz
}

// przetwarza świece po ostatniej sprawdzonej; zwraca zdarzenia do powiadomień
func (p *Pozycja) aktualizuj(s []Swieca, maksSwiec int) []string {
	var zd []string
	z := znakKier(p.Kier)
	para := strings.TrimSuffix(p.Symbol, "=X")
	for _, c := range s {
		if !p.Otwarta {
			break
		}
		if !c.Data.After(p.OstSwieca) || !c.Data.After(p.DataSygnalu) {
			continue
		}
		p.OstSwieca = c.Data
		niski, wysoki, otw := c.L*z, c.H*z, c.O*z
		if z < 0 {
			niski, wysoki = -c.H, -c.L
		}
		// zlecenie oczekujące (LIMIT): realizacja przy dotknięciu ceny wejścia
		if p.Oczekuje {
			if niski <= p.Wejscie*z {
				cena := p.Wejscie
				if otw < p.Wejscie*z {
					cena = c.O // luka – zlecenie realizuje się po cenie otwarcia
				}
				p.Wejscie, p.Oczekuje, p.DataWejscia, p.Swiec = cena, false, c.Data, 1
				zd = append(zd, fmt.Sprintf("%s %s LIMIT: zlecenie zrealizowane po %s", para, akcjaKier(p.Kier), f5(cena)))
				if niski <= p.SL*z { // w tej samej świecy także stop – ostrożnie przyjmujemy stratę
					wyj := p.SL
					if otw <= p.SL*z {
						wyj = c.O
					}
					zd = append(zd, p.zamknijZ("stop loss", wyj, c.Data, rWartosc(*p, wyj)))
				}
				continue
			}
			p.CzekaSwiec++
			switch {
			case p.Uniew != 0 && (c.C-p.Uniew)*z < 0:
				zd = append(zd, p.anuluj("korekta przekroczyła poziom unieważnienia", c.Data))
			case p.WaznoscSwiec > 0 && p.CzekaSwiec >= p.WaznoscSwiec:
				zd = append(zd, p.anuluj("minął termin ważności", c.Data))
			}
			continue
		}
		// wejście rynkowe: po otwarciu pierwszej świecy po sygnale
		if p.NaOtwarciu {
			p.NaOtwarciu, p.DataWejscia = false, c.Data
			if otw <= p.SL*z {
				zd = append(zd, p.anuluj("otwarcie za poziomem stopu (luka) – bez wejścia", c.Data))
				continue
			}
			p.Wejscie = c.O
		}
		p.Swiec++
		if niski <= p.SL*z { // stop (przy jednoczesnym dotknięciu SL i TP przyjmujemy najpierw SL)
			wyj := p.SL
			if otw <= p.SL*z {
				wyj = c.O // luka przez stop – wyjście po otwarciu, strata może być większa niż 1R
			}
			wynik := "stop loss"
			if p.TP1 {
				wynik = "TP1 + stop na wejściu"
			}
			zd = append(zd, p.zamknijZ(wynik, wyj, c.Data, rWartosc(*p, wyj)))
			continue
		}
		if !p.TP1 && len(p.TP) > 0 && wysoki >= p.TP[0]*z {
			if len(p.TP) == 1 {
				zd = append(zd, p.zamknijZ("TP1", p.TP[0], c.Data, rWartosc(*p, p.TP[0])))
				continue
			}
			p.TP1 = true
			p.SL = p.Wejscie
			zd = append(zd, fmt.Sprintf("%s %s: TP1 osiągnięty – zamknij połowę, stop na wejście (%s)", para, akcjaKier(p.Kier), f5(p.Wejscie)))
		}
		if p.TP1 && len(p.TP) > 1 && wysoki >= p.TP[1]*z {
			zd = append(zd, p.zamknijZ("TP2", p.TP[1], c.Data, 0))
			continue
		}
		if maksSwiec > 0 && p.Swiec >= maksSwiec {
			zd = append(zd, p.zamknijZ("limit czasu", c.C, c.Data, rWartosc(*p, c.C)))
		}
	}
	return zd
}

// zamyka pozycję; R po odjęciu kosztu spreadu
func (p *Pozycja) zamknijZ(wynik string, cena float64, data time.Time, rBrutto float64) string {
	p.Otwarta, p.Oczekuje = false, false
	p.Wynik, p.DataZamk = wynik, data
	if p.TP1 && len(p.TP) > 1 {
		rBrutto = 0.5*rWartosc(*p, p.TP[0]) + 0.5*rWartosc(*p, cena)
	}
	p.R = rBrutto - p.KosztR
	return fmt.Sprintf("%s %s: %s (%+.2fR)", strings.TrimSuffix(p.Symbol, "=X"), akcjaKier(p.Kier), wynik, p.R)
}

func (p *Pozycja) anuluj(powod string, data time.Time) string {
	p.Otwarta, p.Oczekuje, p.Anulowana = false, false, true
	p.Wynik, p.DataZamk, p.R = "anulowane – "+powod, data, 0
	return fmt.Sprintf("%s %s: anulowane – %s", strings.TrimSuffix(p.Symbol, "=X"), akcjaKier(p.Kier), powod)
}

func (d *Dziennik) otwarta(sym string) *Pozycja {
	for i := range d.Pozycje {
		if d.Pozycje[i].Symbol == sym && d.Pozycje[i].Otwarta {
			return &d.Pozycje[i]
		}
	}
	return nil
}

func nowaPozycja(sym string, dec Decyzja, data time.Time) Pozycja {
	p := Pozycja{ID: fmt.Sprintf("%s-%s", strings.TrimSuffix(sym, "=X"), data.Format("20060102-1504")), Symbol: sym, Interwal: etykietaInterwalu(),
		Kier: dec.Kier, Zrodlo: dec.Zrodlo, DataSygnalu: data, Wejscie: dec.Cena, SLStart: dec.SL, SL: dec.SL, Loty: dec.Loty,
		Otwarta: true, OstSwieca: data, Typ: "rynkowe", NaOtwarciu: true}
	for i, t := range dec.TP {
		if i >= 2 {
			break
		}
		p.TP = append(p.TP, t.Cena)
		p.TPNazwy = append(p.TPNazwy, t.Nazwa)
	}
	return p
}

type Statystyka struct {
	Ile, Zyskowne int
	SumaR, MaksDD float64
}

func (s Statystyka) Skut() float64 {
	if s.Ile == 0 {
		return 0
	}
	return 100 * float64(s.Zyskowne) / float64(s.Ile)
}

func (s Statystyka) SrR() float64 {
	if s.Ile == 0 {
		return 0
	}
	return s.SumaR / float64(s.Ile)
}

func statystyka(poz []Pozycja) (Statystyka, map[string]Statystyka) {
	var ogol Statystyka
	per := map[string]Statystyka{}
	sort.SliceStable(poz, func(i, j int) bool { return poz[i].DataZamk.Before(poz[j].DataZamk) })
	szczyt, kap := 0.0, 0.0
	for _, p := range poz {
		if p.Otwarta || p.Anulowana {
			continue
		}
		ogol.Ile++
		ogol.SumaR += p.R
		if p.R > 0 {
			ogol.Zyskowne++
		}
		kap += p.R
		szczyt = math.Max(szczyt, kap)
		ogol.MaksDD = math.Max(ogol.MaksDD, szczyt-kap)
		s := per[p.Symbol]
		s.Ile++
		s.SumaR += p.R
		if p.R > 0 {
			s.Zyskowne++
		}
		per[p.Symbol] = s
	}
	return ogol, per
}

func dziennikHTML(d *Dziennik, teraz time.Time) string {
	var b strings.Builder
	e := html.EscapeString
	b.WriteString("<h2>Dziennik sygnałów</h2>")
	var otw, zamk []Pozycja
	for _, p := range d.Pozycje {
		if p.Otwarta {
			otw = append(otw, p)
		} else if teraz.Sub(p.DataZamk) < 45*24*time.Hour {
			zamk = append(zamk, p)
		}
	}
	if len(otw) == 0 {
		b.WriteString("<p>Brak otwartych sygnałów.</p>")
	} else {
		b.WriteString("<table><tr><th>Para</th><th>Kierunek</th><th>Od</th><th>Wejście</th><th>Stop teraz</th><th>Proponowany stop</th><th>TP</th><th>Świec</th><th>Co zrobić</th></tr>")
		for _, p := range otw {
			co := "trzymaj – stop i cele bez zmian"
			kierTxt := akcjaKier(p.Kier)
			if p.Oczekuje {
				kierTxt += fmt.Sprintf(" LIMIT<br><small>oczekuje %d/%d świec</small>", p.CzekaSwiec, p.WaznoscSwiec)
			} else if p.NaOtwarciu {
				kierTxt += "<br><small>wejście przy otwarciu</small>"
			}
			if p.TP1 {
				co = fmt.Sprintf("TP1 osiągnięty: połowa zamknięta, stop na wejściu (%s), reszta do TP2", f5(p.SL))
			}
			if len(p.Rady) > 0 {
				co = strings.Join(p.Rady, "\n")
			}
			nsl := "bez zmian"
			if p.NowySL != 0 && p.NowySL != p.SL {
				nsl = "<b>" + f5(p.NowySL) + "</b>"
			}
			var tp []string
			for i, t := range p.TP {
				tp = append(tp, fmt.Sprintf("%s %s", p.TPNazwy[i], f5(t)))
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d</td><td><small>%s</small></td></tr>",
				e(strings.TrimSuffix(p.Symbol, "=X")), kierTxt, p.DataSygnalu.Format(fmtDaty), f5(p.Wejscie), f5(p.SL), nsl, e(strings.Join(tp, ", ")), p.Swiec,
				strings.ReplaceAll(e(co), "\n", "<br>• "))
		}
		b.WriteString("</table>")
	}
	if len(zamk) > 0 {
		sort.SliceStable(zamk, func(i, j int) bool { return zamk[i].DataZamk.After(zamk[j].DataZamk) })
		b.WriteString("<h3>Zamknięte (ostatnie 45 dni)</h3><table><tr><th>Para</th><th>Kierunek</th><th>Od</th><th>Do</th><th>Wynik</th><th>R</th></tr>")
		for _, p := range zamk {
			kl := ""
			if p.Anulowana {
				kl = " class='anul'"
			} else if p.R > 0 {
				kl = " class='kup'"
			} else if p.R < 0 {
				kl = " class='sprz'"
			}
			fmt.Fprintf(&b, "<tr%s><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%+.2f</td></tr>", kl,
				e(strings.TrimSuffix(p.Symbol, "=X")), akcjaKier(p.Kier), p.DataSygnalu.Format(fmtDaty), p.DataZamk.Format(fmtDaty), e(p.Wynik), p.R)
		}
		b.WriteString("</table>")
	}
	og, _ := statystyka(append([]Pozycja{}, d.Pozycje...))
	if og.Ile > 0 {
		fmt.Fprintf(&b, "<p><b>Wszystkie zamknięte sygnały:</b> %d, zyskowne %.0f%%, średnio %+.2fR, razem %+.1fR, największe obsunięcie %.1fR (po odjęciu spreadu).</p>",
			og.Ile, og.Skut(), og.SrR(), og.SumaR, og.MaksDD)
		var ryn, lim []Pozycja
		anul := 0
		for _, p := range d.Pozycje {
			switch {
			case p.Anulowana:
				anul++
			case p.Typ == "limit":
				lim = append(lim, p)
			default:
				ryn = append(ryn, p)
			}
		}
		sr, _ := statystyka(ryn)
		sl, _ := statystyka(lim)
		fmt.Fprintf(&b, "<p class='mn'>Wejścia rynkowe: %d, średnio %+.2fR · zlecenia LIMIT zrealizowane: %d, średnio %+.2fR · anulowane zlecenia: %d.</p>", sr.Ile, sr.SrR(), sl.Ile, sl.SrR(), anul)
	}
	b.WriteString(`<details class='co'><summary>Co to znaczy?</summary><div>Skaner zapisuje każdy sygnał KUP/SPRZEDAJ z karty decyzji (plik dziennik_sygnalow_` + etykietaInterwalu() + `.json) ` +
		`i przy kolejnych skanach sprawdza go na nowych świecach – jakby był zrealizowany dokładnie według planu. ` +
		`Zasady: połowa pozycji zamykana na TP1 i stop przesuwany na wejście, reszta na TP2 albo na wejściu; stop przed TP1 to strata 1R. ` +
		`R to wynik jako wielokrotność ryzyka (1R = odległość wejścia od stopu), po odjęciu spreadu. Gdy SL i TP wypadną w tej samej świecy, skaner przyjmuje stratę (ostrożnie). ` +
		`Wejście rynkowe liczone jest po otwarciu następnej świecy; luka przez stop daje stratę większą niż 1R. ` +
		`Zlecenia BUY/SELL LIMIT z „CZEKAJ NA STREFĘ” też są zapisywane: realizują się, gdy cena dotknie poziomu, i są anulowane po terminie ważności albo gdy korekta zamknie się za poziomem unieważnienia. ` +
		`To statystyka metody, nie Twoich rzeczywistych transakcji – nie uwzględnia spreadu, poślizgów ani tego, czy faktycznie wszedłeś.</div></details>`)
	return b.String()
}

// ----------------------------------------------------------------------------- test wsteczny

func wykresDo(w *Wykres, i int) *Wykres {
	return &Wykres{S: w.S[:i+1], Tenkan: w.Tenkan[:i+1], Kijun: w.Kijun[:i+1], SpanA: w.SpanA[:i+1], SpanB: w.SpanB[:i+1],
		SpanAPrzysz: w.SpanAPrzysz[:i+1], SpanBPrzysz: w.SpanBPrzysz[:i+1], ATR: w.ATR[:i+1], Kijun26: w.Kijun26}
}
