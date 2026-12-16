package main

// Wersja 3.0: siła walut i ekspozycja, zasady prowadzenia pozycji, trzy scenariusze z listami
// kontrolnymi, kalendarz tygodnia, tryb prosty/pełny raportu.

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"
)

// ============================================================================= 6. siła walut

type SilaW struct {
	Waluta       string
	Sila, Zmiana float64
	Pary         int
}

func walutyPary(sym string) (string, string, bool) {
	s := strings.TrimSuffix(strings.ToUpper(sym), "=X")
	if len(s) != 6 {
		return "", "", false
	}
	return s[:3], s[3:], true
}

func ogr(x float64) float64 { return math.Max(-1, math.Min(1, x)) }

// ocena pary od −1 do +1: ruch z 5 i 20 świec w jednostkach ATR oraz układ Ichimoku
func wynikPary(w *Wykres, n, k int) float64 {
	if n < 60 || n >= len(w.S) || w.ATR[n] <= 0 {
		return 0
	}
	c := w.S[n].C
	m5 := (c - w.S[n-5].C) / w.ATR[n]
	m20 := (c - w.S[n-20].C) / w.ATR[n]
	ich := float64(ocenaIchimoku(wykresDo(w, n), k).Punkty)
	return 0.35*ogr(m5/2) + 0.35*ogr(m20/4) + 0.3*ogr(ich/5)
}

func silaWalut(wyniki []Wynik, cfg Konfig) []SilaW {
	suma, pop, ile := map[string]float64{}, map[string]float64{}, map[string]int{}
	for _, wy := range wyniki {
		b, q, ok := walutyPary(wy.Symbol)
		if !ok || wy.wyk == nil || jestMetal(wy.Symbol) {
			continue // złoto i srebro nie wchodzą do siły walut
		}
		n := len(wy.wyk.S) - 1
		if n < 61 {
			continue
		}
		s, s0 := wynikPary(wy.wyk, n, cfg.Ichimoku.Kijun), wynikPary(wy.wyk, n-1, cfg.Ichimoku.Kijun)
		suma[b] += s
		suma[q] -= s
		pop[b] += s0
		pop[q] -= s0
		ile[b]++
		ile[q]++
	}
	var out []SilaW
	for wal, n := range ile {
		out = append(out, SilaW{wal, 10 * suma[wal] / float64(n), 10 * (suma[wal] - pop[wal]) / float64(n), n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Sila > out[j].Sila })
	return out
}

func mapaSil(s []SilaW) map[string]float64 {
	m := map[string]float64{}
	for _, x := range s {
		m[x.Waluta] = x.Sila
	}
	return m
}

// różnica sił w kierunku transakcji (dodatnia = zgodna z siłą walut)
func roznicaSil(sym, kier string, sily map[string]float64) (float64, bool) {
	b, q, ok := walutyPary(sym)
	if !ok {
		return 0, false
	}
	sb, ok1 := sily[b]
	sq, ok2 := sily[q]
	if !ok1 || !ok2 || kier == "" {
		return 0, false
	}
	return (sb - sq) * znakKier(kier), true
}

// ============================================================================= ekspozycja

type Ekspo struct {
	Waluta          string
	Dlugie, Krotkie int
	RyzykoR         float64
	Pary            []string
}

func ekspozycja(poz []Pozycja) []Ekspo {
	m := map[string]*Ekspo{}
	daj := func(w string) *Ekspo {
		if m[w] == nil {
			m[w] = &Ekspo{Waluta: w}
		}
		return m[w]
	}
	for _, p := range poz {
		if !p.Otwarta || p.Oczekuje {
			continue
		}
		b, q, ok := walutyPary(p.Symbol)
		if !ok {
			continue
		}
		ryz := 1.0
		if p.TP1 {
			ryz = 0 // stop na wejściu
		}
		strz := "↑"
		if p.Kier == "spadek" {
			strz = "↓"
		}
		para := strings.TrimSuffix(p.Symbol, "=X") + strz
		eb, eq := daj(b), daj(q)
		if p.Kier == "spadek" {
			eb.Krotkie++
			eq.Dlugie++
		} else {
			eb.Dlugie++
			eq.Krotkie++
		}
		eb.RyzykoR += ryz
		eq.RyzykoR += ryz
		eb.Pary = append(eb.Pary, para)
		eq.Pary = append(eq.Pary, para)
	}
	var out []Ekspo
	for _, e := range m {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool {
		ni, nj := absInt(out[i].Dlugie-out[i].Krotkie), absInt(out[j].Dlugie-out[j].Krotkie)
		if ni != nj {
			return ni > nj
		}
		return out[i].Waluta < out[j].Waluta
	})
	return out
}

func silaHTML(sily []SilaW, eksp []Ekspo, wyniki []Wynik, cfg Konfig, zrodloEksp string) string {
	var b strings.Builder
	e := html.EscapeString
	b.WriteString("<h2 id='sila'>Siła walut</h2>")
	if len(sily) == 0 {
		b.WriteString("<p>Za mało danych.</p>")
		return b.String()
	}
	b.WriteString("<div class='sw'>")
	for _, s := range sily {
		szer := math.Min(50, math.Abs(s.Sila)/10*50)
		kl, lewo := "sw-p", "50%"
		if s.Sila < 0 {
			kl, lewo = "sw-m", fmt.Sprintf("%.1f%%", 50-szer)
		}
		zm := "→"
		if s.Zmiana > 0.3 {
			zm = "↑"
		} else if s.Zmiana < -0.3 {
			zm = "↓"
		}
		fmt.Fprintf(&b, "<div class='sw-r'><b>%s</b><div class='sw-t'><i class='%s' style='left:%s;width:%.1f%%'></i></div><span>%+.1f <small title='zmiana od poprzedniej świecy: %+.1f'>%s</small></span></div>",
			e(s.Waluta), kl, lewo, szer, s.Sila, s.Zmiana, zm)
	}
	b.WriteString("</div>")
	// najlepsze zestawienie z dostępnych par
	inst := map[string]bool{}
	for _, w := range wyniki {
		inst[strings.TrimSuffix(strings.ToUpper(w.Symbol), "=X")] = true
	}
	var prop []string
	for i := 0; i < len(sily) && len(prop) < 3; i++ {
		for j := len(sily) - 1; j > i && len(prop) < 3; j-- {
			mocna, slaba := sily[i], sily[j]
			if mocna.Sila-slaba.Sila < 4 {
				continue
			}
			if inst[mocna.Waluta+slaba.Waluta] {
				prop = append(prop, fmt.Sprintf("<b>KUP %s%s</b> (%+.1f)", mocna.Waluta, slaba.Waluta, mocna.Sila-slaba.Sila))
			} else if inst[slaba.Waluta+mocna.Waluta] {
				prop = append(prop, fmt.Sprintf("<b>SPRZEDAJ %s%s</b> (%+.1f)", slaba.Waluta, mocna.Waluta, mocna.Sila-slaba.Sila))
			}
		}
	}
	if len(prop) > 0 {
		b.WriteString("<p>Największa różnica sił w dostępnych parach: " + strings.Join(prop, ", ") + ". Szukaj tam sygnałów zgodnych z tym kierunkiem; sama różnica sił nie jest sygnałem wejścia.</p>")
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>Siła waluty to średnia z par, w których występuje (skala od −10 do +10). " +
		"Dla każdej pary liczony jest ruch z ostatnich 5 i 20 świec (w jednostkach ATR, czyli typowego dziennego zasięgu) oraz układ Ichimoku. " +
		"Wzrost pary dodaje siły walucie bazowej i odejmuje kwotowanej. Strzałka pokazuje zmianę od poprzedniej świecy. " +
		"Najlepsze transakcje to zwykle kupno mocnej waluty za słabą. USD, JPY, EUR i GBP są liczone z wielu par, CHF, CAD, AUD i NZD z mniejszej liczby – ich wynik jest mniej pewny. Złoto i srebro nie wchodzą do siły walut. " +
		"W karcie decyzji sygnał zgodny z siłą walut ma dopisek „zgodne z siłą walut”, a przeciwny – ostrzeżenie.</div></details>")

	b.WriteString("<h2>Ekspozycja na waluty</h2>")
	if len(eksp) == 0 {
		b.WriteString("<p>Brak otwartych sygnałów – brak ekspozycji.</p>")
		return b.String()
	}
	fmt.Fprintf(&b, "<p class='mn'>Na podstawie: %s.</p>", e(zrodloEksp))
	b.WriteString("<table><tr><th>Waluta</th><th>Kupiona</th><th>Sprzedana</th><th>Netto</th><th>Ryzyko</th><th>Pary</th></tr>")
	var ostrz []string
	for _, x := range eksp {
		netto := x.Dlugie - x.Krotkie
		kl := ""
		if absInt(netto) >= 2 {
			kl = " class='uw'"
			strona := "kupna"
			if netto < 0 {
				strona = "sprzedaży"
			}
			ostrz = append(ostrz, fmt.Sprintf("%s: %d pozycje po stronie %s (%s). To w praktyce jedna większa transakcja – łączne ryzyko %.0fR, czyli ok. %.1f%% kapitału.",
				x.Waluta, absInt(netto), strona, strings.Join(x.Pary, ", "), x.RyzykoR, x.RyzykoR*cfg.RyzykoProc))
		}
		fmt.Fprintf(&b, "<tr%s><td><b>%s</b></td><td>%d</td><td>%d</td><td>%+d</td><td>%.0fR</td><td>%s</td></tr>", kl, e(x.Waluta), x.Dlugie, x.Krotkie, netto, x.RyzykoR, e(strings.Join(x.Pary, ", ")))
	}
	b.WriteString("</table>")
	if len(ostrz) > 0 {
		b.WriteString("<div class='ostrz'><b>Skumulowane ryzyko:</b><ul>")
		for _, o := range ostrz {
			b.WriteString("<li>" + e(o) + "</li>")
		}
		b.WriteString("</ul>Rozważ wejście tylko w najlepszą z tych par albo zmniejszenie ryzyka na każdą z nich.</div>")
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>Każda transakcja na parze walut to kupno jednej waluty i sprzedaż drugiej. " +
		"Kupno EURJPY i GBPJPY oznacza dwa razy sprzedany jen – jeśli jen się umocni, obie pozycje stracą jednocześnie. " +
		"Ryzyko 1R to strata na stopie jednej pozycji; po osiągnięciu TP1 stop jest na wejściu, więc ryzyko pozycji spada do zera. " +
		"Wiersze z co najmniej dwiema pozycjami w tę samą stronę są podświetlone.</div></details>")
	return b.String()
}

// ============================================================================= 7. prowadzenie pozycji

func prowadzenie(p *Pozycja, wy *Wynik, maks int) {
	p.Rady, p.NowySL = nil, p.SL
	if p.Oczekuje {
		p.Rady = append(p.Rady, fmt.Sprintf("zlecenie %s LIMIT %s czeka – ważne jeszcze %s", akcjaKier(p.Kier), f5(p.Wejscie), swiec(p.WaznoscSwiec-p.CzekaSwiec)))
		if p.Uniew != 0 {
			p.Rady = append(p.Rady, fmt.Sprintf("anuluj, jeśli świeca zamknie się za %s", f5(p.Uniew)))
		}
		if wy != nil && przeciwny(p.Kier, wy.Decyzja.Kier) && wy.Decyzja.Akcja != "NIC" {
			p.Rady = append(p.Rady, "skaner pokazuje teraz przeciwny kierunek – rozważ anulowanie zlecenia")
		}
		return
	}
	if wy == nil || wy.wyk == nil {
		return
	}
	w := wy.wyk
	n := len(w.S) - 1
	if n < 26 {
		return
	}
	z := znakKier(p.Kier)
	c, kij, atr := w.S[n].C, w.Kijun[n], w.ATR[n]
	gora, dol := math.Max(w.SpanA[n], w.SpanB[n]), math.Min(w.SpanA[n], w.SpanB[n])
	dodaj := func(f string, a ...any) { p.Rady = append(p.Rady, fmt.Sprintf(f, a...)) }
	if d := wy.Decyzja; przeciwny(p.Kier, d.Kier) {
		switch d.Akcja {
		case "KUP", "SPRZEDAJ":
			dodaj("SYGNAŁ PRZECIWNY (%s) – zamknij pozycję przy otwarciu", d.Akcja)
		case "CZEKAJ NA H4":
			dodaj("D1 daje sygnał przeciwny – gdy H4 go potwierdzi, zamknij pozycję; do tego czasu stop ciaśniej")
		}
	}

	zaChmura := (z > 0 && c < dol) || (z < 0 && c > gora)
	switch {
	case zaChmura:
		dodaj("zamknięcie po drugiej stronie chmury – trend się odwrócił, zamknij pozycję")
	case wy.IWM.Warunki.Pewna && wy.Cena.Kier == p.Kier:
		dodaj("fala N zakończona wg 3 warunków – zamknij resztę albo przesuń stop tuż za ostatnią świecę")
	case wy.Sygnal == "REALIZACJA ZYSKU":
		dodaj("skaner widzi realizację zysku – zamknij część, resztę zabezpiecz stopem")
	}
	if p.TP1 {
		trail := kij - z*0.5*atr
		if (trail-p.SL)*z > 0 && (c-trail)*z > 0 {
			p.NowySL = trail
			dodaj("przesuń stop na %s (Kijun %s − 0,5 ATR) – reszta pozycji podąża za trendem", f5(trail), f5(kij))
		} else {
			dodaj("stop na wejściu (%s) – reszta pozycji bez ryzyka, cel TP2", f5(p.SL))
		}
	} else if !zaChmura {
		dodaj("stop %s i cele bez zmian; po TP1 zamknij połowę i przesuń stop na wejście", f5(p.SL))
	}
	if !zaChmura && (c-kij)*z < 0 {
		dodaj("zamknięcie po złej stronie Kijun (%s) – pierwszy sygnał słabości; drugie takie zamknięcie = wyjdź", f5(kij))
	}
	if n >= 25 && (c-w.S[n-25].C)*z < 0 {
		dodaj("Chikou po złej stronie ceny sprzed 26 świec – trend słabnie")
	}
	for _, d := range wy.Czas.PlusDni {
		if d == 1 {
			dodaj("następna świeca to dzień zmiany (Henka-Bi) – możliwy zwrot, pilnuj stopu")
			break
		}
	}
	for _, t := range wy.IWM.LinieT {
		if t.Wazna && t.Plus == 1 {
			dodaj("następna świeca to termin %s – możliwy koniec ruchu", t.Nazwa)
			break
		}
	}
	if maks > 0 && p.Swiec >= maks-5 {
		dodaj("za %d świec mija limit czasu – jeśli cena stoi w miejscu, zamknij", maks-p.Swiec)
	}
}

// ============================================================================= 8. scenariusze

type PunktKontr struct {
	Tekst  string
	OK     bool
	Brak   string  // czego brakuje i na co czekać (gdy !OK)
	Krotko string  // krótka nazwa do podsumowania
	Alert  float64 // poziom ceny, na który warto ustawić alert (0 = brak)
}

type Scenariusz struct {
	Nazwa, Opis, Kier    string
	Lista                []PunktKontr
	Spelnione, Wszystkie int
}

func (s Scenariusz) Udzial() float64 {
	if s.Wszystkie == 0 {
		return 0
	}
	return float64(s.Spelnione) / float64(s.Wszystkie)
}

func (s *Scenariusz) pkt(tekst string, ok bool) { s.pktB(tekst, ok, "", "", 0) }

func (s *Scenariusz) pktB(tekst string, ok bool, brak, krotko string, alert float64) {
	s.Lista = append(s.Lista, PunktKontr{tekst, ok, brak, krotko, alert})
	s.Wszystkie++
	if ok {
		s.Spelnione++
	}
}

func kierWyniku(wy *Wynik) string {
	switch {
	case wy.Plan.Jest && wy.Plan.Kier != "":
		return wy.Plan.Kier
	case wy.Cena.Kier != "":
		return wy.Cena.Kier
	}
	return wy.Fale.Kierunek
}

func scenariusze(wy *Wynik, cfg Konfig, sily map[string]float64) []Scenariusz {
	kier := kierWyniku(wy)
	w := wy.wyk
	if kier == "" || w == nil || len(w.S) < 60 {
		return nil
	}
	n := len(w.S) - 1
	z := znakKier(kier)
	o := w.S[n]
	c, atr := o.C, w.ATR[n]
	pip := rozmiarPipsa(wy.Symbol)
	pipsy := func(a, b float64) float64 { return math.Abs(a-b) / pip }
	stronaChmury := func(i int) bool {
		g, d := math.Max(w.SpanA[i], w.SpanB[i]), math.Min(w.SpanA[i], w.SpanB[i])
		return (z > 0 && w.S[i].C > g) || (z < 0 && w.S[i].C < d)
	}
	gora, dol := math.Max(w.SpanA[n], w.SpanB[n]), math.Min(w.SpanA[n], w.SpanB[n])
	nadChmura := stronaChmury(n)
	tk := (w.Tenkan[n]-w.Kijun[n])*z > 0
	ref26 := w.S[n-25].C
	chikou := (c-ref26)*z > 0
	rr := 0.0
	if wy.Plan.Jest && len(wy.Plan.TP) > 0 {
		rr = wy.Plan.TP[0].RR
	}
	if d := wy.Decyzja; d.Poziomy && len(d.TP) > 0 && strings.Contains(d.Zrodlo, "H4") {
		rr = d.TP[0].RR // wejście z H4: ten sam plan co w karcie i w zleceniu
	}
	rrOK := rr >= cfg.MinRR
	falaOK := !wy.Fale.Sandan && !wy.IWM.Warunki.Pewna
	rs, jestSila := roznicaSil(wy.Symbol, kier, sily)

	nazwaKierunku, ponad, ponizej := "kupna", "powyżej", "poniżej"
	krawedzChmury := gora
	if z < 0 {
		nazwaKierunku, ponad, ponizej = "sprzedaży", "poniżej", "powyżej"
		krawedzChmury = dol
	}
	_ = ponizej

	// opisy braków wspólne dla scenariuszy
	brakChmura := fmt.Sprintf("Chmura jest między %s a %s, zamknięcie %s. Czekaj na zamknięcie świecy %s %s (brakuje %.0f pips).",
		f5(dol), f5(gora), f5(c), ponad, f5(krawedzChmury), pipsy(c, krawedzChmury))
	brakTK := fmt.Sprintf("Tenkan %s, Kijun %s – Tenkan musi przeciąć Kijun w kierunku %s. Do tego czasu krótki trend jest przeciwny.",
		f5(w.Tenkan[n]), f5(w.Kijun[n]), nazwaKierunku)
	brakChikou := fmt.Sprintf("Chikou (dzisiejsze zamknięcie %s) musi być %s ceny sprzed 26 świec: %s (brakuje %.0f pips).",
		f5(c), ponad, f5(ref26), pipsy(c, ref26))
	brakRR := "Brak planu z celami – nie da się policzyć zysku do ryzyka."
	alertRR := 0.0
	if wy.Plan.Jest && len(wy.Plan.TP) > 0 {
		tp, sl := wy.Plan.TP[0].Cena, wy.Plan.SL
		lepsze := (tp + cfg.MinRR*sl) / (1 + cfg.MinRR)
		alertRR = lepsze
		brakRR = fmt.Sprintf("Do TP1 (%s %s) jest za blisko w stosunku do stopu (%s). Zysk/ryzyko %.1f osiągniesz przy wejściu %s %s – poczekaj na cofnięcie albo pomiń.",
			wy.Plan.TP[0].Nazwa, f5(tp), f5(sl), cfg.MinRR, map[bool]string{true: "nie wyżej niż", false: "nie niżej niż"}[z > 0], f5(lepsze))
	}
	brakFala := "Fala wygląda na zakończoną (trzy fale N – Sandan – albo spełnione 3 warunki końca fali N). Tu częściej jest zwrot niż kontynuacja – lepiej nie otwierać nowej pozycji."
	if wy.IWM.Warunki.Pewna && !wy.Fale.Sandan {
		brakFala = "Spełnione są 3 warunki zakończenia fali N (czas, liczba Hosody, cel cenowy). Ruch może się kończyć – lepiej nie otwierać nowej pozycji."
	}
	dodatkowe := func(s *Scenariusz) {
		if jestSila {
			b, q, _ := walutyPary(wy.Symbol)
			s.pktB(fmt.Sprintf("Siła walut zgodna z kierunkiem (%+.1f)", rs), rs >= 0,
				fmt.Sprintf("Siła %s i %s przemawia przeciw tej transakcji (różnica %+.1f). Transakcja idzie pod prąd rynku walutowego – rozważ mniejsze ryzyko albo poczekaj, aż różnica się odwróci.", b, q, rs),
				"siła walut", 0)
		}
		if wy.H4.Jest {
			opis := wy.H4.Opis
			if opis == "" {
				opis = "H4 " + wy.H4.Stan
			}
			s.pktB("H4 potwierdza kierunek", wy.H4.Stan == "potwierdza",
				"Na wykresie 4h: "+opis+". Czekaj, aż na H4 skończy się korekta i cena wybije punkt B w kierunku "+nazwaKierunku+" (wykres H4 poniżej).",
				"potwierdzenie H4", 0)
		}
	}
	rrTekst := fmt.Sprintf("Zysk/ryzyko do TP1 co najmniej %.1f (jest %.1f)", cfg.MinRR, rr)

	a := Scenariusz{Nazwa: "Wybicie punktu B", Kier: kier,
		Opis: "Kontynuacja fali N: korekta zakończyła się w C, cena wybija szczyt/dołek B. Wejście po zamknięciu za B, stop za C, cele V/N/E."}
	ukladOK := wy.Cena.Uklad == "A-B-C" && wy.Cena.Kier == kier
	a.pktB("Układ A-B-C w kierunku "+nazwaKierunku, ukladOK,
		"Nie ma zakończonej korekty (punktu C) w kierunku "+nazwaKierunku+". Najpierw musi powstać dołek/szczyt C po korekcie – wtedy pojawi się poziom B do wybicia.",
		"układ A-B-C", 0)
	brakB, alertB := "Brak punktu B.", 0.0
	if ukladOK {
		alertB = wy.Cena.B.Cena
		brakB = fmt.Sprintf("Punkt B to %s, zamknięcie %s. Czekaj na zamknięcie świecy %s %s (brakuje %.0f pips). Wybicie tylko knotem się nie liczy.",
			f5(alertB), f5(c), ponad, f5(alertB), pipsy(c, alertB))
	}
	a.pktB("Zamknięcie za punktem B", wy.Cena.WybicieB, brakB, "zamknięcie za B", alertB)
	a.pktB("Cena po właściwej stronie chmury", nadChmura, brakChmura, "cena za chmurą", krawedzChmury)
	a.pktB("Tenkan po właściwej stronie Kijun", tk, brakTK, "Tenkan/Kijun", 0)
	a.pktB("Chikou wolny (za ceną sprzed 26 świec)", chikou, brakChikou, "Chikou", ref26)
	a.pktB(rrTekst, rrOK, brakRR, "zysk/ryzyko", alertRR)
	a.pktB("Fala nie jest zakończona (brak Sandan i 3 warunków)", falaOK, brakFala, "fala zakończona", 0)
	dodatkowe(&a)

	b := Scenariusz{Nazwa: "Kupno korekty (punkt C)", Kier: kier,
		Opis: "Wejście w trendzie na końcu korekty – przy Kijun, krawędzi chmury lub 50% fali. Stop za strefą, cele liczone od przyszłego punktu C."}
	if z < 0 {
		b.Nazwa = "Sprzedaż korekty (punkt C)"
	}
	jestPlanKorekty := wy.Plan.Jest && (wy.Plan.Typ == "po korekcie" || wy.Plan.Typ == "czekaj")
	korekta := wy.Cena.Uklad == "korekta w toku" || jestPlanKorekty
	wStrefie := jestPlanKorekty && math.Abs(c-wy.Plan.Wejscie) <= atr
	nieUniew := !wy.Plan.JestUniew || (c-wy.Plan.Uniewaznienie)*z > 0
	odwrot := (o.C-o.O)*z > 0 && (o.C-w.S[n-1].C)*z > 0
	b.pktB("Struktura fal w kierunku "+nazwaKierunku, wy.Fale.Kierunek == kier,
		"Szczyty i dołki nie układają się w trend "+map[bool]string{true: "wzrostowy (wyższe szczyty i dołki)", false: "spadkowy (niższe szczyty i dołki)"}[z > 0]+". Bez trendu nie ma czego „kupować w korekcie”.",
		"struktura fal", 0)
	b.pktB("Trwa korekta", korekta, "Cena idzie w kierunku trendu, korekty nie ma. Czekaj na cofnięcie do Kijun albo chmury.", "korekta", w.Kijun[n])
	brakStrefa, alertStrefa := "Brak strefy wejścia w planie.", 0.0
	if jestPlanKorekty {
		alertStrefa = wy.Plan.Wejscie
		brakStrefa = fmt.Sprintf("Strefa wejścia: %s (±1 ATR: %s–%s). Zamknięcie %s – brakuje %.0f pips. Ustaw alert na %s.",
			f5(wy.Plan.Wejscie), f5(wy.Plan.Wejscie-atr), f5(wy.Plan.Wejscie+atr), f5(c), pipsy(c, wy.Plan.Wejscie), f5(wy.Plan.Wejscie))
	}
	b.pktB("Cena w strefie wejścia (do 1 ATR od poziomu z planu)", wStrefie, brakStrefa, "cena w strefie", alertStrefa)
	b.pktB("Korekta nie przekroczyła poziomu unieważnienia", nieUniew,
		fmt.Sprintf("Cena zamknęła się za poziomem unieważnienia %s (punkt A). Scenariusz jest nieważny – trend mógł się odwrócić.", f5(wy.Plan.Uniewaznienie)),
		"unieważnienie", 0)
	b.pktB("Cena nie zamknęła się po drugiej stronie chmury", (z > 0 && c >= dol) || (z < 0 && c <= gora),
		fmt.Sprintf("Zamknięcie %s jest po drugiej stronie chmury (%s–%s) – korekta zamienia się w zmianę trendu.", f5(c), f5(dol), f5(gora)),
		"chmura", 0)
	b.pktB("Świeca odwrotu w kierunku transakcji", odwrot,
		fmt.Sprintf("Ostatnia świeca nie pokazuje odwrotu. Czekaj na świecę %s, która zamknie się %s otwarcia i %s poprzedniego zamknięcia (%s).",
			map[bool]string{true: "wzrostową", false: "spadkową"}[z > 0], ponad, ponad, f5(o.C)),
		"świeca odwrotu", 0)
	b.pktB(rrTekst, rrOK, brakRR, "zysk/ryzyko", alertRR)
	dodatkowe(&b)

	cc := Scenariusz{Nazwa: "Wybicie chmury", Kier: kier,
		Opis: "Klasyczny sygnał Ichimoku: cena wychodzi z chmury, linie i Chikou potwierdzają kierunek. Stop po drugiej stronie chmury lub za Kijun."}
	swieze := false
	if nadChmura {
		for i := n - 5; i < n; i++ {
			if !stronaChmury(i) {
				swieze = true
				break
			}
		}
	}
	brakSwieze := brakChmura
	if nadChmura {
		brakSwieze = "Cena jest za chmurą już od ponad 5 świec – to nie jest świeże wybicie, tylko trwający trend. Ten scenariusz już minął; sprawdź „korektę” albo „wybicie B”."
	}
	cc.pktB("Świeże wybicie: zamknięcie za chmurą, w ostatnich 5 świecach cena była w chmurze", swieze, brakSwieze, "świeże wybicie chmury", krawedzChmury)
	cc.pktB("Przyszła chmura w kolorze kierunku", (w.SpanAPrzysz[n]-w.SpanBPrzysz[n])*z > 0,
		fmt.Sprintf("Chmura 26 świec do przodu ma przeciwny kolor (Senkou A %s, Senkou B %s). Równowaga cen jeszcze nie przesunęła się w kierunku %s.", f5(w.SpanAPrzysz[n]), f5(w.SpanBPrzysz[n]), nazwaKierunku),
		"kolor chmury", 0)
	cc.pktB("Tenkan po właściwej stronie Kijun", tk, brakTK, "Tenkan/Kijun", 0)
	cc.pktB("Chikou wolny (za ceną sprzed 26 świec)", chikou, brakChikou, "Chikou", ref26)
	cc.pktB("Kijun płaska lub w kierunku transakcji", (w.Kijun[n]-w.Kijun[n-3])*z >= 0,
		fmt.Sprintf("Kijun spada/rośnie przeciwnie do transakcji (teraz %s, 3 świece temu %s). Czekaj, aż się wypłaszczy.", f5(w.Kijun[n]), f5(w.Kijun[n-3])),
		"nachylenie Kijun", 0)
	cc.pktB(rrTekst, rrOK, brakRR, "zysk/ryzyko", alertRR)
	cc.pktB("Fala nie jest zakończona (brak Sandan i 3 warunków)", falaOK, brakFala, "fala zakończona", 0)
	dodatkowe(&cc)

	return []Scenariusz{a, b, cc}
}

func najlepszyScen(l []Scenariusz) (Scenariusz, bool) {
	best := -1
	for i, s := range l {
		if best < 0 || s.Udzial() > l[best].Udzial()+1e-9 {
			best = i
		}
	}
	if best < 0 {
		return Scenariusz{}, false
	}
	return l[best], true
}

// scenariusz pasujący do decyzji z karty: przy „CZEKAJ NA STREFĘ” – korekta (punkt C)
func scenDlaDecyzji(w *Wynik) (Scenariusz, bool) {
	if strings.HasPrefix(w.Decyzja.Akcja, "CZEKAJ NA STREF") {
		for _, s := range w.Scen {
			if strings.Contains(s.Nazwa, "korekty") {
				return s, true
			}
		}
	}
	return najlepszyScen(w.Scen)
}

func alertScen(s Scenariusz) *PunktKontr {
	for i, p := range s.Lista {
		if !p.OK && p.Alert != 0 {
			return &s.Lista[i]
		}
	}
	return nil
}

func ocenaScen(s Scenariusz) string {
	switch u := s.Udzial(); {
	case u >= 0.99:
		return "wszystkie warunki spełnione"
	case u >= 0.75:
		return "prawie gotowy"
	case u >= 0.5:
		return "w budowie"
	}
	return "słabo pasuje"
}

func scenHTML(s Scenariusz, otwarty bool) string {
	var b strings.Builder
	e := html.EscapeString
	op := ""
	if otwarty {
		op = " open"
	}
	fmt.Fprintf(&b, "<details class='scen'%s><summary><b>%s</b> – %d/%d, %s</summary><p class='mn'>%s</p><ul class='lk'>", op, e(s.Nazwa), s.Spelnione, s.Wszystkie, ocenaScen(s), e(s.Opis))
	for _, p := range s.Lista {
		kl, zn := "nie", "✖"
		if p.OK {
			kl, zn = "tak", "✔"
		}
		dop := ""
		if !p.OK && p.Brak != "" {
			dop = "<br><small>" + e(p.Brak) + "</small>"
		}
		fmt.Fprintf(&b, "<li class='%s'><span>%s</span> %s%s</li>", kl, zn, e(p.Tekst), dop)
	}
	b.WriteString("</ul></details>")
	return b.String()
}

func scenariuszeInstrumentu(w Wynik) string {
	if len(w.Scen) == 0 {
		return ""
	}
	best, _ := najlepszyScen(w.Scen)
	var b strings.Builder
	b.WriteString("<div class='scen-blok'><p><b>Scenariusze i listy kontrolne</b> – najlepiej pasuje: " + html.EscapeString(best.Nazwa) + "</p>")
	for _, s := range w.Scen {
		b.WriteString(scenHTML(s, s.Nazwa == best.Nazwa))
	}
	b.WriteString("</div>")
	return b.String()
}

// podsumowanie „co zrobić” na podstawie braków
func coZrobicScen(w Wynik, best Scenariusz) string {
	var braki []string
	var alert *PunktKontr
	for i, p := range best.Lista {
		if !p.OK {
			k := p.Krotko
			if k == "" {
				k = p.Tekst
			}
			braki = append(braki, k)
			if alert == nil && p.Alert != 0 {
				alert = &best.Lista[i]
			}
		}
	}
	d := w.Decyzja
	var t string
	switch {
	case len(braki) == 0 && (d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ"):
		return "Wszystkie warunki spełnione – zlecenie zgodnie z kartą decyzji."
	case len(braki) == 0:
		return "Wszystkie warunki scenariusza spełnione – działaj zgodnie z kartą decyzji."
	case d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ":
		t = fmt.Sprintf("Sygnał jest, ale brakuje %d z %d warunków: %s. Rozważ mniejszą pozycję albo poczekaj na brakujące warunki.", len(braki), best.Wszystkie, strings.Join(braki, ", "))
	default:
		t = fmt.Sprintf("Brakuje %d z %d warunków: %s.", len(braki), best.Wszystkie, strings.Join(braki, ", "))
	}
	if alert != nil {
		t += fmt.Sprintf(" Ustaw alert cenowy na %s (%s).", f5(alert.Alert), alert.Krotko)
	}
	if strings.HasPrefix(d.Akcja, "CZEKAJ NA STREF") && d.Poziomy {
		t = fmt.Sprintf("Zlecenie z karty: %s %s (stop %s). ", d.Zlecenie, f5(d.Cena), f5(d.SL)) + t
	}
	if alt, ok := najlepszyScen(w.Scen); ok && alt.Nazwa != best.Nazwa && alt.Udzial() > best.Udzial() {
		t += fmt.Sprintf(" Alternatywa: %s (%d/%d)", alt.Nazwa, alt.Spelnione, alt.Wszystkie)
		if a := alertScen(alt); a != nil {
			t += fmt.Sprintf(" – alert na %s (%s)", f5(a.Alert), a.Krotko)
		}
		t += "."
	}
	return t
}

// szczegóły listy kontrolnej pary: co zrobić, braki, spełnione, wykresy
func szczegolyListy(w Wynik, best Scenariusz) string {
	var b strings.Builder
	e := html.EscapeString
	fmt.Fprintf(&b, "<p class='coteraz'><b>Co zrobić:</b> %s</p><p class='mn'>%s</p>", e(coZrobicScen(w, best)), e(best.Opis))
	var ok []PunktKontr
	braki := 0
	for _, p := range best.Lista {
		if p.OK {
			ok = append(ok, p)
			continue
		}
		if braki == 0 {
			b.WriteString("<p><b>Czego brakuje:</b></p><ul class='lk lk-b'>")
		}
		braki++
		fmt.Fprintf(&b, "<li class='nie'><span>✖</span> <b>%s</b>", e(p.Tekst))
		if p.Brak != "" {
			fmt.Fprintf(&b, "<br><small>%s</small>", e(p.Brak))
		}
		b.WriteString("</li>")
	}
	if braki > 0 {
		b.WriteString("</ul>")
	}
	if len(ok) > 0 {
		fmt.Fprintf(&b, "<details class='scen'><summary>Spełnione warunki (%d)</summary><ul class='lk'>", len(ok))
		for _, p := range ok {
			fmt.Fprintf(&b, "<li class='tak'><span>✔</span> %s</li>", e(p.Tekst))
		}
		b.WriteString("</ul></details>")
	}
	var inne []string
	for _, s := range w.Scen {
		if s.Nazwa != best.Nazwa {
			inne = append(inne, fmt.Sprintf("%s %d/%d", s.Nazwa, s.Spelnione, s.Wszystkie))
		}
	}
	if len(inne) > 0 {
		b.WriteString("<p class='mn'>Inne scenariusze: " + e(strings.Join(inne, " · ")) + " (pełne listy w szczegółach instrumentu, widok pełny).</p>")
	}
	if w.SVG != "" {
		b.WriteString("<div class='lk-wyk'>" + w.SVG + "</div>")
	}
	if w.H4.Jest && w.H4.SVG != "" {
		fmt.Fprintf(&b, "<details class='ins'><summary>Wykres H4 (%s)</summary>%s</details>", e(w.H4.Stan), w.H4.SVG)
	}
	if w.TV != "" {
		id := "tvl_" + bezpiecznaNazwa(w.TV)
		fmt.Fprintf(&b, `<div class="tvp"><button onclick="pokazTV('%s','%s',this)">Pokaż wykres TradingView (Ichimoku, interaktywny)</button> `+
			`<a href="https://pl.tradingview.com/chart/?symbol=%s&interval=`+tvInterwal()+`" target="_blank" rel="noopener">otwórz %s w TradingView ↗</a>`+
			`<div id="%s" class="tvbox" style="display:none"></div></div>`, id, e(w.TV), urlKod(w.TV), e(w.TV), id)
	}
	return b.String()
}

func listyKontrolneHTML(wyniki []Wynik) string {
	var b strings.Builder
	e := html.EscapeString
	b.WriteString("<h2 id='listy'>Listy kontrolne</h2><p class='mn'>Dla par z działaniem w karcie decyzji. Przy każdym niespełnionym warunku: czego brakuje i na co czekać. Każdy ✖ to powód do ostrożności.</p>")
	ile := 0
	for _, w := range wyniki {
		if w.Decyzja.Akcja == "NIC" || w.Decyzja.Akcja == "ZAMKNIJ CZĘŚĆ" || len(w.Scen) == 0 {
			continue
		}
		best, _ := scenDlaDecyzji(&w)
		ile++
		fmt.Fprintf(&b, "<div class='lk-p'><h3>%s <span class='ak %s'>%s</span> <small>%s · %s %d/%d – %s · zamknięcie %s</small></h3>",
			e(strings.TrimSuffix(w.Symbol, "=X")), w.Decyzja.klasa(), e(w.Decyzja.Akcja), e(w.Sygnal), e(best.Nazwa), best.Spelnione, best.Wszystkie, ocenaScen(best), f5(w.Zamkniecie))
		b.WriteString(szczegolyListy(w, best))
		b.WriteString("</div>")
	}
	if ile == 0 {
		b.WriteString("<p>Dziś brak par z działaniem.</p>")
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>Skaner sprawdza trzy typowe scenariusze z metody Ichimoku: " +
		"<b>wybicie punktu B</b> (kontynuacja fali N po korekcie), <b>kupno/sprzedaż korekty</b> (wejście w punkcie C, w strefie Kijun lub chmury) " +
		"oraz <b>wybicie chmury</b> (klasyczny sygnał linii Ichimoku). Dla każdej pary wybiera scenariusz, który najlepiej pasuje. " +
		"Przy każdym brakującym warunku podaje poziom ceny i odległość w pipsach, a w „Co zrobić” – poziom, na który warto ustawić alert. " +
		"Wykres pod listą to ten sam wykres skanera co w szczegółach instrumentu (fale, A-B-C, poziomy planu).</div></details>")
	return b.String()
}

// ============================================================================= 9. kalendarz tygodnia

var dniTyg = []string{"nd", "pn", "wt", "śr", "cz", "pt", "sb"}

type zdKal struct {
	tekst, opis string
	wazne       bool
}

func kalendarzHTML(wyniki []Wynik, poz []Pozycja, maks int) string {
	var start time.Time
	for _, w := range wyniki {
		if w.Data.After(start) {
			start = w.Data
		}
	}
	var b strings.Builder
	b.WriteString("<h2 id='kalendarz'>Kalendarz – najbliższe 10 dni</h2>")
	if start.IsZero() {
		b.WriteString("<p>Brak danych.</p>")
		return b.String()
	}
	pocz := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	var dni []time.Time
	klucz := func(t time.Time) string { return t.Format("2006-01-02") }
	idx := map[string]int{}
	for i := 1; len(dni) < 10; i++ {
		d := dodajDniRobocze(pocz, i)
		idx[klucz(d)] = len(dni)
		dni = append(dni, d)
	}
	type wiersz struct {
		para, akcja, klasa string
		kom                [10][]zdKal
		ile                int
	}
	var wiersze []*wiersz
	naDzien := make([]int, 10)
	znajdz := map[string]*wiersz{}
	dodaj := func(w Wynik, sym string, t time.Time, z zdKal) {
		i, ok := idx[klucz(t)]
		if !ok {
			return
		}
		wr := znajdz[sym]
		if wr == nil {
			wr = &wiersz{para: strings.TrimSuffix(sym, "=X")}
			if w.Symbol != "" {
				wr.akcja, wr.klasa = w.Decyzja.Akcja, w.Decyzja.klasa()
			}
			znajdz[sym] = wr
			wiersze = append(wiersze, wr)
		}
		if len(wr.kom[i]) == 0 {
			naDzien[i]++
		}
		for k := range wr.kom[i] {
			if wr.kom[i][k].tekst == z.tekst {
				if !strings.Contains(wr.kom[i][k].opis, z.opis) {
					wr.kom[i][k].opis += " | " + z.opis
				}
				wr.kom[i][k].wazne = wr.kom[i][k].wazne || z.wazne
				return
			}
		}
		wr.kom[i] = append(wr.kom[i], z)
		wr.ile++
	}
	wgSym := map[string]Wynik{}
	for _, w := range wyniki {
		wgSym[w.Symbol] = w
		for i, d := range w.Czas.PlusDni {
			opis := "Henka-Bi – możliwy dzień zmiany"
			if i < len(w.Czas.Nadchodzace) {
				opis = w.Czas.Nadchodzace[i]
			}
			dodaj(w, w.Symbol, dodajSwiece(w.Data, d), zdKal{"HB", opis, true})
		}
		for _, t := range w.IWM.LinieT {
			if t.Plus > 0 {
				dodaj(w, w.Symbol, t.Data, zdKal{t.Nazwa, t.Nazwa + " – " + t.Wzor, t.Wazna})
			}
		}
	}
	for _, p := range poz {
		if p.Otwarta && !p.Oczekuje && maks > 0 && maks > p.Swiec {
			dodaj(wgSym[p.Symbol], p.Symbol, dodajSwiece(p.OstSwieca, maks-p.Swiec), zdKal{"limit", "koniec limitu czasu otwartego sygnału", true})
		}
	}
	if len(wiersze) == 0 {
		b.WriteString("<p>Brak dat zmian w najbliższych 10 dniach.</p>")
		return b.String()
	}
	sort.SliceStable(wiersze, func(i, j int) bool {
		ai, aj := wiersze[i].akcja != "NIC" && wiersze[i].akcja != "", wiersze[j].akcja != "NIC" && wiersze[j].akcja != ""
		if ai != aj {
			return ai
		}
		return wiersze[i].para < wiersze[j].para
	})
	najw, najwI := 0, -1
	for i, n := range naDzien {
		if n > najw {
			najw, najwI = n, i
		}
	}
	if najwI >= 0 && najw >= 3 {
		fmt.Fprintf(&b, "<p>Najwięcej dat zmiany: <b>%s %s</b> (%d par). Tego dnia sprawdź wykresy szczególnie uważnie – możliwe zwroty i przyspieszenia.</p>",
			dniTyg[dni[najwI].Weekday()], dni[najwI].Format("02.01"), najw)
	}
	b.WriteString("<div class='scroll'><table class='kal'><tr><th>Para</th>")
	for _, d := range dni {
		kl := ""
		if d.Weekday() == time.Monday {
			kl = " class='pon'"
		}
		fmt.Fprintf(&b, "<th%s>%s<br><small>%s</small></th>", kl, dniTyg[d.Weekday()], d.Format("02.01"))
	}
	b.WriteString("</tr>")
	e := html.EscapeString
	for _, wr := range wiersze {
		ak := ""
		if wr.akcja != "" && wr.akcja != "NIC" {
			ak = fmt.Sprintf("<br><span class='ak %s'>%s</span>", wr.klasa, e(wr.akcja))
		}
		fmt.Fprintf(&b, "<tr><td><b>%s</b>%s</td>", e(wr.para), ak)
		for i := range dni {
			kl := ""
			if dni[i].Weekday() == time.Monday {
				kl = " class='pon'"
			}
			b.WriteString("<td" + kl + ">")
			for _, z := range wr.kom[i] {
				c := "kz"
				if z.wazne {
					c += " kw"
				}
				if z.tekst == "limit" {
					c += " kl"
				}
				fmt.Fprintf(&b, "<span class='%s' title='%s'>%s</span>", c, e(z.opis), e(z.tekst))
			}
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table></div>")
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div><b>HB</b> – Henka-Bi, dzień możliwej zmiany wyliczony z liczb Hosody i cykli punktów fali. " +
		"<b>T1–T4</b> – terminy z teorii czasu (np. T1: odcinek BD równy AB); pogrubione są ważniejsze. <b>limit</b> – koniec limitu czasu otwartego sygnału z dziennika. " +
		"Najedź na znacznik, żeby zobaczyć szczegóły. W dniu zmiany trend może się odwrócić albo przyspieszyć – to dobry moment na kontrolę pozycji i realizację części zysku. " +
		"Kalendarz nie obejmuje świąt ani danych makroekonomicznych (NFP, decyzje banków centralnych) – sprawdź je osobno w kalendarzu ekonomicznym.</div></details>")
	return b.String()
}

// ============================================================================= 10. tryb raportu

func trybHTML(cfg Konfig) string {
	d := "prosty"
	if strings.EqualFold(cfg.TrybRaportu, "pelny") || strings.EqualFold(cfg.TrybRaportu, "pełny") {
		d = "pelny"
	}
	pocz := ""
	klucz := "ichimoku_tryb"
	if cfg.TrybPoczatkujacy {
		if d == "pelny" { // wybrany „Pełny” jako widok startowy (np. strona w chmurze)
			klucz = "ichimoku_tryb_pf"
		} else {
			d, klucz = "pocz", "ichimoku_tryb_p"
		}
		pocz = `<button type='button' id='trB' onclick="ustawTryb('pocz')">Początkujący</button>`
	}
	return `<div class='tryb' role='group' aria-label='Widok raportu'><span>Widok:</span>` + pocz +
		`<button type='button' id='trP' onclick="ustawTryb('prosty')">Prosty</button>` +
		`<button type='button' id='trF' onclick="ustawTryb('pelny')">Pełny</button><span class='mn'>` +
		map[bool]string{true: "Początkujący: tylko pomysł na ten tydzień i Twoje pary. ", false: ""}[cfg.TrybPoczatkujacy] +
		`Prosty: karta wszystkich par, siła walut, dziennik i kalendarz. Pełny: dodatkowo wszystkie analizy instrumentów.</span></div>
<script>
function ustawTryb(t) {
  document.body.classList.toggle('pocz', t === 'pocz');
  document.body.classList.toggle('prosty', t !== 'pelny');
  ['trB','trP','trF'].forEach(function (id, i) { var b = document.getElementById(id); if (b) b.setAttribute('aria-pressed', t === ['pocz','prosty','pelny'][i]); });
  try { localStorage.setItem('` + klucz + `', t); } catch (e) {}
}
(function () { var t = '` + d + `'; try { t = localStorage.getItem('` + klucz + `') || t; } catch (e) {}
  if (document.body) ustawTryb(t); document.addEventListener('DOMContentLoaded', function () { ustawTryb(t); }); })();
</script>`
}

const stylV3 = `
.tryb{display:flex;gap:6px;align-items:center;flex-wrap:wrap;margin:10px 0}
.tryb button{border:1px solid #c9ced6;background:#fff;border-radius:8px;padding:6px 14px;cursor:pointer;font:inherit}
.tryb button[aria-pressed=true]{background:#14181f;color:#fff;border-color:#14181f}
body.prosty .pelne{display:none}
.sw{display:grid;gap:6px;max-width:640px;margin:8px 0 12px}
.sw-r{display:grid;grid-template-columns:48px 1fr 74px;gap:10px;align-items:center}
.sw-t{position:relative;height:16px;background:#f0f2f5;border-radius:4px}
.sw-t::after{content:"";position:absolute;left:50%;top:-3px;bottom:-3px;width:1px;background:#8a93a0}
.sw-t i{position:absolute;top:0;bottom:0;border-radius:4px}
.sw-p{background:#1f8a5b}.sw-m{background:#c9392f}
.sw-r span{text-align:right;font-variant-numeric:tabular-nums}
tr.uw td{background:#fff4e0}
tr.anul td{color:#8a93a0}
.ostrz{background:#fff4e0;border-left:4px solid #e08a00;padding:10px 14px;margin:10px 0;border-radius:6px}
.ostrz ul{margin:6px 0}
.scen{border:1px solid #e1e4e9;border-radius:8px;padding:6px 12px;margin:6px 0;background:#fff}
.scen summary{cursor:pointer}
.lk{list-style:none;padding:0;margin:6px 0}
.lk li{padding:2px 0}
.lk li.tak span{color:#1f8a5b;font-weight:700}
.lk li.nie span{color:#c9392f;font-weight:700}
.lk li.nie{color:#5d6675}
.lk-p h3{margin:14px 0 4px;font-size:16px}
.scen-blok{margin:10px 0}
.lk-p{border:1px solid #e1e4e9;border-radius:10px;padding:4px 16px 12px;margin:14px 0;background:#fcfcfd}
.coteraz{background:#eef4ff;border-left:4px solid #2f6fd6;padding:8px 12px;border-radius:6px}
.lk-b li{padding:5px 0}
.lk-b small,.lk li small{color:#4a5260;display:block;margin-left:22px}
.lk-wyk{margin:10px 0}.lk-wyk svg{max-width:100%;height:auto}
table.kal th,table.kal td{text-align:center;min-width:54px;vertical-align:top}
table.kal td:first-child,table.kal th:first-child{text-align:left}
table.kal .pon{border-left:2px solid #8a93a0}
.kz{display:inline-block;font-size:11px;border-radius:5px;padding:1px 5px;margin:1px;background:#e6eefb;color:#2f6fd6;cursor:help}
.kz.kw{font-weight:700}
.kz.kl{background:#fbe7e5;color:#c9392f}
.scroll{overflow-x:auto}
`
