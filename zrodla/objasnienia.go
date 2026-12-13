package main

// Objaśnienia „Co to znaczy” i przykładowy plan transakcji (wejście, stop loss, take profit).

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"sort"
	"strings"
)

// =============================================================================
// PLAN TRANSAKCJI
// =============================================================================

type PoziomTP struct {
	Nazwa string
	Cena  float64
	RR    float64
	Opis  string
}

type Plan struct {
	Typ           string // "wejscie", "po korekcie", "czekaj", "realizacja", "brak"
	Kier          string
	Tytul         string
	Wejscie       float64
	WejscieOpis   string
	SL            float64
	SLOpis        string
	SL2           float64
	SL2Opis       string
	JestSL2       bool
	TP            []PoziomTP
	Uniewaznienie float64
	UniewOpis     string
	JestUniew     bool
	Kroki         []string
	Ostrzezenia   []string
	Jest          bool // czy plan ma poziomy cenowe
}

func znakKier(k string) float64 {
	if k == "spadek" {
		return -1
	}
	return 1
}

func nazwaKier(k string) string {
	if k == "spadek" {
		return "sprzedaż (pozycja krótka)"
	}
	return "kupno (pozycja długa)"
}

// cele przed ceną wejścia, od najbliższego, z RR liczonym od wejścia i stopu
func celePrzed(cele map[string]Cel, wejscie, sl float64, kier string, iwm *AnalizaIWM) []PoziomTP {
	z := znakKier(kier)
	ryz := math.Abs(wejscie - sl)
	gleb := glebokoscZCelow(cele)
	var out []PoziomTP
	for _, nz := range []string{"NT", "V", "N", "E", "2V", "2E", "3V", "3E"} {
		c, ok := cele[nz]
		if !ok || !c.Jest || (c.Cena-wejscie)*z <= 0 || pominCel(nz, gleb) {
			continue
		}
		rr := 0.0
		if ryz > 0 {
			rr = math.Abs(c.Cena-wejscie) / ryz
		}
		out = append(out, PoziomTP{Nazwa: nz, Cena: c.Cena, RR: rr})
	}
	sort.Slice(out, func(i, j int) bool { return math.Abs(out[i].Cena-wejscie) < math.Abs(out[j].Cena-wejscie) })
	// cele leżące prawie w tym samym miejscu (np. V i N) łączymy w jeden poziom
	var scal []PoziomTP
	for _, t := range out {
		if n := len(scal); n > 0 && math.Abs(t.Cena-scal[n-1].Cena) <= 0.1*ryz {
			scal[n-1].Nazwa += "/" + t.Nazwa
			continue
		}
		scal = append(scal, t)
	}
	if len(scal) > 3 {
		scal = scal[:3]
	}
	if iwm != nil {
		ulub, ile := iwm.Historia.ulubionyCel()
		for k := range scal {
			var op []string
			for _, nz := range strings.Split(scal[k].Nazwa, "/") {
				if zb := iwm.Zbieznosc[nz]; len(zb) > 0 {
					op = append(op, "zbieżność z "+strings.Join(zb, ", "))
				}
				if n := iwm.Historia.TrafieniaCelu[nz]; n > 0 && iwm.Historia.FalN > 0 {
					t := fmt.Sprintf("historycznie trafiony %d/%d", n, iwm.Historia.FalN)
					if nz == ulub && ile >= 2 {
						t += " – najczęstszy cel tej pary"
					}
					op = append(op, t)
				}
			}
			scal[k].Opis = strings.Join(op, "; ")
		}
	}
	return scal
}

func zaplanuj(w *Wykres, piv []Pivot, ich OcenaIch, fale Fale, cena Cena, czas Czas, syg string, iwm AnalizaIWM) Plan {
	n := len(w.S) - 1
	zamk := w.S[n].C
	atr := w.ATR[n]
	buf := 0.5 * atr
	kijun, tenkan := w.Kijun[n], w.Tenkan[n]
	gora := math.Max(w.SpanA[n], w.SpanB[n])
	dol := math.Min(w.SpanA[n], w.SpanB[n])
	p := Plan{}
	// stop nie bliżej niż 1 × ATR od wejścia – inaczej zwykły dzienny ruch go wybije
	minStop := func(z float64) {
		if math.Abs(p.Wejscie-p.SL) < atr {
			p.SL = p.Wejscie - z*atr
			p.SLOpis += "; odsunięty do 1 × ATR od wejścia, żeby zwykły ruch dzienny go nie wybił"
		}
	}

	kiedy := ""
	if len(czas.HenkaDzis) > 0 {
		kiedy = "dziś wypada Henka-Bi"
	}
	if len(czas.Nadchodzace) > 0 {
		d := strings.SplitN(czas.Nadchodzace[0], " (+", 2)[0]
		if kiedy != "" {
			kiedy += ", kolejny dzień zmiany: " + d
		} else {
			kiedy = "najbliższy dzień zmiany (Henka-Bi): " + d
		}
	}

	switch {
	// --- aktywny układ A–B–C: korekta zakończona, ruch w kierunku trendu trwa
	case cena.Uklad == "A-B-C":
		z := znakKier(cena.Kier)
		p.Jest, p.Kier = true, cena.Kier
		p.SL = cena.C.Cena - z*buf
		p.SLOpis = fmt.Sprintf("za punktem C (%s) z buforem 0,5 × ATR – powrót za C unieważnia falę N", f5(cena.C.Cena))
		p.Wejscie = zamk
		p.WejscieOpis = "po bieżącej cenie (zamknięcie ostatniej świecy)"
		switch syg {
		case "REALIZACJA ZYSKU":
			p.Typ = "realizacja"
			p.Tytul = "Plan dla otwartej pozycji – realizacja zysku"
			p.Kroki = append(p.Kroki,
				"Cena dotknęła dziś celu w dniu Henka-Bi. Jeżeli masz pozycję, zamknij jej część (np. połowę) na tym poziomie.",
				fmt.Sprintf("Resztę zabezpiecz: przesuń stop na Tenkan (%s) albo Kijun (%s).", f5(tenkan), f5(kijun)),
				"Nowej pozycji w tym kierunku nie otwieraj – zysk do kolejnego celu jest niepewny, a ryzyko zwrotu rośnie.")
			p.SL = tenkan - z*0.25*atr
			p.SLOpis = "stop ochronny za Tenkan z buforem 0,25 × ATR"
			p.WejscieOpis = "punkt odniesienia dla otwartej pozycji"
		case "TREND":
			p.Typ = "czekaj"
			p.Tytul = "Plan – czekaj na cofnięcie, nie goń ceny"
			p.Wejscie = kijun
			p.WejscieOpis = fmt.Sprintf("zlecenie oczekujące przy Kijun (%s) – tam zwykle kończą się płytkie korekty", f5(kijun))
			if (kijun-cena.C.Cena)*z <= 0 || (zamk-kijun)*z <= 0 {
				p.Wejscie = tenkan
				p.WejscieOpis = fmt.Sprintf("zlecenie oczekujące przy Tenkan (%s)", f5(tenkan))
			}
			p.Kroki = append(p.Kroki,
				"Cena jest za daleko od punktu C – wejście teraz dawałoby mały zysk w stosunku do ryzyka.",
				"Poczekaj na cofnięcie do poziomu wejścia albo na nowy układ A–B–C.")
		default:
			if strings.HasPrefix(syg, "KUPNO") || strings.HasPrefix(syg, "SPRZEDAŻ") {
				p.Typ = "wejscie"
				p.Tytul = "Plan wejścia – " + nazwaKier(cena.Kier)
			} else {
				p.Typ = "warunkowy"
				p.Tytul = "Plan warunkowy – " + nazwaKier(cena.Kier) + " (brak potwierdzonego sygnału)"
				p.Kroki = append(p.Kroki, "Skaner nie daje tu sygnału wejścia (za mało punktów, słaby stosunek zysku do ryzyka albo zakończony Sandan). "+
					"Poziomy pokazują, jak wyglądałaby transakcja, gdyby pojawiło się potwierdzenie.")
				if syg == "OBSERWUJ" {
					p.Kroki = append(p.Kroki, "Dziś wypada dzień zmiany – obserwuj reakcję ceny w najbliższych 1–2 sesjach.")
				}
			}
			if !cena.WybicieB {
				p.Kroki = append(p.Kroki, fmt.Sprintf("Wariant ostrożny: wejdź dopiero po zamknięciu świecy za punktem B (%s) – wtedy fala N jest potwierdzona.", f5(cena.B.Cena)))
			}
		}
		if p.Typ != "realizacja" {
			minStop(z)
		}
		if (kijun-cena.C.Cena)*z > 0 && (p.Wejscie-kijun)*z > 0.5*atr && p.Typ != "realizacja" {
			p.JestSL2 = true
			p.SL2 = kijun - z*0.25*atr
			p.SL2Opis = "ciaśniejszy stop za Kijun – mniejsze ryzyko, ale łatwiej go wybić"
		}
		p.TP = celePrzed(cena.Cele, p.Wejscie, p.SL, cena.Kier, &iwm)
		p.Uniewaznienie, p.JestUniew = cena.A.Cena, true
		p.UniewOpis = "punkt A – jego przebicie oznacza koniec tego trendu"
		if p.Typ != "realizacja" {
			p.Kroki = append(p.Kroki, "Po osiągnięciu TP1 przesuń stop na poziom wejścia (pozycja bez ryzyka).")
		}

	// --- trend z korektą w toku: punkt C jeszcze nie powstał
	case cena.Uklad == "korekta w toku" && fale.Kierunek != "":
		potw := potwierdzone(piv)
		if len(potw) < 2 {
			break
		}
		B, A := potw[len(potw)-1], potw[len(potw)-2]
		z := znakKier(fale.Kierunek)
		if (fale.Kierunek == "wzrost" && B.Typ != 'H') || (fale.Kierunek == "spadek" && B.Typ != 'L') {
			p.Typ = "brak"
			p.Tytul = "Brak planu – trwa ruch przeciwny do struktury"
			p.Kroki = append(p.Kroki, "Bieżąca fala łamie układ trendu. Poczekaj, aż powstanie nowy szczyt i dołek.")
			break
		}
		if float64(ich.Punkty)*z < 0 {
			p.Typ = "brak"
			p.Tytul = "Brak planu – fale i linie Ichimoku są sprzeczne"
			kf, ki := "wzrostowa", "spadkowe"
			if z < 0 {
				kf, ki = "spadkowa", "wzrostowe"
			}
			p.Kroki = append(p.Kroki,
				fmt.Sprintf("Struktura fal jest %s, ale linie Ichimoku są %s (wynik %+d). Korekta może właśnie przechodzić w zmianę trendu.", kf, ki, ich.Punkty),
				fmt.Sprintf("Kluczowy poziom to punkt A (%s). Jego przebicie potwierdzi zmianę trendu; obrona A i powrót ceny nad Kijun – kontynuację.", f5(A.Cena)),
				"Do czasu rozstrzygnięcia lepiej nie otwierać pozycji.")
			break
		}
		p.Jest, p.Typ, p.Kier = true, "po korekcie", fale.Kierunek
		p.Tytul = "Plan na koniec korekty – " + nazwaKier(fale.Kierunek)
		polowa := B.Cena - z*0.5*math.Abs(B.Cena-A.Cena)
		chmura := gora
		nChmura := "górna krawędź chmury"
		if z < 0 {
			chmura, nChmura = dol, "dolna krawędź chmury"
		}
		type kand struct {
			nazwa string
			cena  float64
		}
		var k []kand
		kandydaci := []kand{{"Kijun", kijun}, {nChmura, chmura}, {"50% fali A–B", polowa}}
		for i, c := range iwm.CzABD {
			if i >= 2 {
				break
			}
			kandydaci = append(kandydaci, kand{c.Opis, c.Cena})
		}
		for _, x := range kandydaci {
			if math.IsNaN(x.cena) {
				continue
			}
			// poziom musi leżeć między bieżącą ceną a punktem A
			if (zamk-x.cena)*z > 0 && (x.cena-A.Cena)*z > 0 {
				k = append(k, x)
			}
		}
		sort.Slice(k, func(i, j int) bool { return math.Abs(k[i].cena-zamk) < math.Abs(k[j].cena-zamk) })
		var cStar, dalszy float64
		var opisStrefy string
		if len(k) == 0 {
			cStar, dalszy = zamk, zamk
			opisStrefy = "okolice bieżącej ceny – korekta jest już głęboka"
		} else {
			cStar, dalszy = k[0].cena, k[len(k)-1].cena
			var nz []string
			for _, x := range k {
				nz = append(nz, fmt.Sprintf("%s %s", x.nazwa, f5(x.cena)))
			}
			opisStrefy = strings.Join(nz, ", ")
		}
		p.Wejscie = cStar
		p.WejscieOpis = fmt.Sprintf("strefa możliwego końca korekty (punkt C): %s", opisStrefy)
		p.SL = dalszy - z*buf
		p.SLOpis = "za najdalszym wsparciem strefy z buforem 0,5 × ATR"
		if (p.SL-A.Cena)*z < 0 { // stop nie dalej niż za punktem A
			p.SL = A.Cena - z*buf
			p.SLOpis = "za punktem A z buforem 0,5 × ATR"
		}
		minStop(z)
		// stop tuż przed punktem A przenosimy za A – A jest poziomem unieważnienia trendu
		if d := (p.SL - A.Cena) * z; d >= 0 && d < buf {
			p.SL = A.Cena - z*buf
			p.SLOpis = "za punktem A z buforem 0,5 × ATR – stop tuż przed A byłby wybijany przy teście tego poziomu"
		}
		p.TP = celePrzed(celeCenowe(A.Cena, B.Cena, cStar, fale.Kierunek), cStar, p.SL, fale.Kierunek, &iwm)
		p.Uniewaznienie, p.JestUniew = A.Cena, true
		p.UniewOpis = "punkt A – zejście za niego łamie strukturę trendu"
		odwrot := "wzrostowa"
		if z < 0 {
			odwrot = "spadkowa"
		}
		p.Kroki = append(p.Kroki,
			"Nie wchodź w trakcie korekty. Poczekaj, aż cena dojdzie do strefy wejścia.",
			fmt.Sprintf("Sygnał wejścia: w strefie pojawia się świeca %s (odwrót), najlepiej w dniu Henka-Bi.", odwrot),
			"Poziomy TP liczone są przy założeniu, że punkt C powstanie na poziomie wejścia. Gdy C powstanie gdzie indziej, skaner przeliczy cele po zakończeniu korekty.")
		if kiedy != "" {
			p.Kroki = append(p.Kroki, "Termin: "+kiedy+".")
		}

	// --- brak kierunku
	default:
		p.Typ = "brak"
		p.Tytul = "Brak planu – rynek bez wyraźnego kierunku"
		potw := potwierdzone(piv)
		var sz, dl *Pivot
		for i := len(potw) - 1; i >= 0 && (sz == nil || dl == nil); i-- {
			if potw[i].Typ == 'H' && sz == nil {
				sz = &potw[i]
			}
			if potw[i].Typ == 'L' && dl == nil {
				dl = &potw[i]
			}
		}
		if sz != nil && dl != nil {
			p.Kroki = append(p.Kroki,
				fmt.Sprintf("Zamknięcie powyżej ostatniego szczytu (%s) otworzy scenariusz wzrostowy.", f5(sz.Cena)),
				fmt.Sprintf("Zamknięcie poniżej ostatniego dołka (%s) otworzy scenariusz spadkowy.", f5(dl.Cena)),
				"Do czasu wybicia nie ma przewagi – lepiej czekać.")
		}
	}

	if wn := iwm.Warunki; wn.Jest && wn.Pewna && p.Typ != "realizacja" {
		p.Ostrzezenia = append(p.Ostrzezenia, "Bieżąca fala N spełnia trzy warunki zakończenia – nowe wejście w tym kierunku jest bardzo ryzykowne.")
	}
	if fale.Sandan && p.Jest && p.Typ != "realizacja" {
		p.Ostrzezenia = append(p.Ostrzezenia,
			"Sandan zakończony: plan zakłada kontynuację trendu, a to po trzech falach N jest mniej pewne niż zwykle. Rozważ mniejszą pozycję albo rezygnację.")
		if p.JestUniew {
			p.Ostrzezenia = append(p.Ostrzezenia,
				fmt.Sprintf("Jeżeli cena przebije punkt A (%s), traktuj to jako możliwe odwrócenie trendu, nie okazję do dokupienia.", f5(p.Uniewaznienie)))
		}
	}
	if p.Jest && len(p.TP) > 0 && p.TP[0].RR < 1 && p.Typ != "realizacja" {
		p.Ostrzezenia = append(p.Ostrzezenia,
			fmt.Sprintf("Najbliższy cel daje tylko %.2f × ryzyko – z tego poziomu wejście się nie opłaca.", p.TP[0].RR))
	}
	if p.Jest && len(p.TP) == 0 && p.Typ != "realizacja" {
		p.Ostrzezenia = append(p.Ostrzezenia, "Wszystkie cele zostały już osiągnięte – brak poziomu take profit przed ceną.")
	}
	return p
}

// =============================================================================
// OBJAŚNIENIA
// =============================================================================

var znaczenieIch = map[string]string{
	"cena nad chmurą":               "dłuższy trend jest wzrostowy, chmura działa jak wsparcie",
	"cena pod chmurą":               "dłuższy trend jest spadkowy, chmura działa jak opór",
	"cena w chmurze (konsolidacja)": "brak przewagi – chmura to strefa równowagi, rynek często chodzi w niej bokiem",
	"Tenkan > Kijun":                "krótkoterminowe tempo jest silniejsze od średnioterminowego – przewaga kupujących",
	"Tenkan < Kijun":                "krótkoterminowe tempo jest słabsze od średnioterminowego – przewaga sprzedających",
	"cena nad Kijun":                "cena jest powyżej równowagi z 26 świec; Kijun to pierwsze ważne wsparcie",
	"cena pod Kijun":                "cena jest poniżej równowagi z 26 świec; Kijun to pierwszy ważny opór",
	"Chikou nad świecami":           "dzisiejsze zamknięcie jest wyżej niż ceny sprzed 26 świec – trend wzrostowy potwierdzony",
	"Chikou pod świecami":           "dzisiejsze zamknięcie jest niżej niż ceny sprzed 26 świec – trend spadkowy potwierdzony",
	"Chikou w świecach":             "cena jest podobna jak 26 świec temu – brak potwierdzenia kierunku",
	"przyszła chmura wzrostowa":     "Senkou A nad Senkou B – równowaga na najbliższe tygodnie przesuwa się w górę",
	"przyszła chmura spadkowa":      "Senkou A pod Senkou B – równowaga na najbliższe tygodnie przesuwa się w dół",
	"Kijun rośnie":                  "średnioterminowa równowaga rośnie – trend ma paliwo",
	"Kijun spada":                   "średnioterminowa równowaga spada – presja podaży",
	"Kijun płaska":                  "równowaga stoi w miejscu – płaski Kijun przyciąga cenę i często zapowiada korektę lub konsolidację",
}

func werdyktIch(pkt int) string {
	switch {
	case pkt >= 4:
		return "Linie Ichimoku zgodnie wskazują trend wzrostowy."
	case pkt >= 2:
		return "Przewaga sygnałów wzrostowych, ale nie wszystkie linie to potwierdzają."
	case pkt <= -4:
		return "Linie Ichimoku zgodnie wskazują trend spadkowy."
	case pkt <= -2:
		return "Przewaga sygnałów spadkowych, ale nie wszystkie linie to potwierdzają."
	}
	return "Linie Ichimoku są niezgodne – rynek bez wyraźnego kierunku."
}

func objasnijIchimoku(o OcenaIch) string {
	var cz []string
	for _, el := range o.Elementy {
		if z, ok := znaczenieIch[el]; ok {
			cz = append(cz, fmt.Sprintf("<i>%s</i> – %s", html.EscapeString(el), z))
		}
	}
	return fmt.Sprintf("%s Wynik %+d w skali od −5 do +5. Poszczególne linie: %s.", werdyktIch(o.Punkty), o.Punkty, strings.Join(cz, "; "))
}

func objasnijFale(f Fale, trend string) string {
	var s []string
	switch {
	case strings.HasPrefix(f.Struktura, "wzrostowa"):
		s = append(s, "Każdy kolejny szczyt i dołek jest wyżej od poprzedniego – to podstawowa definicja trendu wzrostowego.")
	case strings.HasPrefix(f.Struktura, "spadkowa"):
		s = append(s, "Każdy kolejny szczyt i dołek jest niżej od poprzedniego – to podstawowa definicja trendu spadkowego.")
	case strings.HasPrefix(f.Struktura, "fala P"):
		s = append(s, "Szczyty są coraz niższe, a dołki coraz wyższe – rynek się zwęża (trójkąt). W trendzie to zwykle przerwa przed kontynuacją. Kierunek wskaże wybicie.")
	case strings.HasPrefix(f.Struktura, "fala Y"):
		s = append(s, "Szczyty są coraz wyższe, a dołki coraz niższe – zmienność rośnie, kierunek jest niejasny. Lepiej poczekać.")
	default:
		s = append(s, "Za mało wyraźnych fal, żeby ocenić strukturę.")
	}
	switch {
	case f.FaleN == 0:
		s = append(s, "Brak pełnej fali N z rzędu – trend dopiero się formuje albo poprzedni został przerwany.")
	case f.FaleN == 1:
		s = append(s, "Jedna fala N – wczesna faza trendu. To najlepszy moment na szukanie wejść zgodnych z trendem.")
	case f.FaleN == 2:
		s = append(s, "Dwie fale N – trwa trzecia, ostatnia fala typowego trendu. Wejścia są jeszcze możliwe, ale cel tej fali często kończy cały ruch.")
	case f.FaleN == 3:
		s = append(s, "Trzy fale N (Sandan) – według książki typowy trend jest kompletny. Rośnie ryzyko odwrócenia albo głębokiej korekty. Nowych pozycji zgodnych z trendem lepiej nie otwierać, a otwarte chronić stopem.")
	default:
		s = append(s, fmt.Sprintf("%d fale N – trend wyszedł poza Sandan. Zdarza się to w bardzo silnych trendach, ale każda kolejna fala jest coraz bardziej ryzykowna.", f.FaleN))
	}
	if f.Kierunek != "" && trend != "" {
		if f.Kierunek == trend {
			s = append(s, "Bieżąca fala idzie zgodnie z trendem – trwa ruch w jego kierunku.")
		} else {
			s = append(s, "Bieżąca fala idzie przeciw trendowi – trwa korekta (cofnięcie).")
		}
	}
	return strings.Join(s, " ")
}

func objasnijCene(c Cena) string {
	switch c.Uklad {
	case "korekta w toku":
		return "Ostatni potwierdzony punkt to koniec fali w kierunku trendu (punkt B). Teraz trwa ruch powrotny. " +
			"Cele V, N, E i NT można policzyć dopiero, gdy korekta się skończy i powstanie dołek (lub szczyt) C. " +
			"Do tego czasu nie wiadomo, jak głęboka będzie korekta ani dokąd sięgnie kolejny ruch. Strefę możliwego końca korekty pokazuje plan poniżej."
	case "A-B-C":
		gl := "Korekta była płytka (poniżej 50% fali A–B), więc w pierwszej kolejności liczą się cele NT, N i E."
		if c.Glebokosc >= 0.5 {
			gl = "Korekta była głęboka (co najmniej 50% fali A–B), więc w pierwszej kolejności liczy się cel V."
		}
		s := "A – początek ruchu, B – koniec pierwszej fali, C – koniec korekty. Rynek wyszedł z korekty, więc znane są cele cenowe: " +
			"NT jest zwykle najbliższy, E najdalszy. " + gl + " Nakane to ceny środkowe między celami – działają, gdy rynek nie dochodzi do pełnego celu. " +
			"Stop logiczny leży za punktem C: powrót ceny za C unieważnia falę N."
		if c.WybicieB {
			s += " Zamknięcie za punktem B potwierdziło falę N."
		} else {
			s += fmt.Sprintf(" Fala N potwierdzi się dopiero po zamknięciu za punktem B (%s).", f5(c.B.Cena))
		}
		if c.JestRR {
			s += fmt.Sprintf(" Zysk/ryzyko %.2f oznacza, że do najbliższego celu jest %.2f razy dalej niż do stopu (opłacalne zwykle od 1,5).", c.RR, c.RR)
		}
		return s
	}
	return "Brak układu fal, z którego można policzyć cele."
}

var reKihon = regexp.MustCompile(`^Kihon (\d+) od (szczyt|dołek) (\S+)`)
var reTaito = regexp.MustCompile(`^Taito (\d+) \((szczytami|dołkami|szczyt–dołek)\)`)

func objasnijPozycjeCzasu(powod string) string {
	if m := reKihon.FindStringSubmatch(powod); m != nil {
		od := "szczytu"
		if m[2] == "dołek" {
			od = "dołka"
		}
		return fmt.Sprintf("od %s z %s minęło %s świec (liczba Kihon Suchi, licząc świecę startową)", od, m[3], m[1])
	}
	if m := reTaito.FindStringSubmatch(powod); m != nil {
		switch m[2] {
		case "szczytami":
			return fmt.Sprintf("dwa ostatnie szczyty dzieliło %s świec – jeśli rytm się powtórzy, w tym terminie wypadnie kolejny szczyt", m[1])
		case "dołkami":
			return fmt.Sprintf("dwa ostatnie dołki dzieliło %s świec – jeśli rytm się powtórzy, w tym terminie wypadnie kolejny dołek", m[1])
		default:
			return fmt.Sprintf("ostatni ruch szczyt–dołek trwał %s świec – powtórzenie tej długości wskazuje ten termin", m[1])
		}
	}
	return ""
}

func listaZnaczen(pozycje []string) string {
	var out []string
	for _, p := range pozycje {
		if z := objasnijPozycjeCzasu(p); z != "" {
			out = append(out, fmt.Sprintf("<i>%s</i>: %s", html.EscapeString(p), z))
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "<ul class='zn'><li>" + strings.Join(out, "</li><li>") + "</li></ul>"
}

func objasnijHenkaDzis(c Czas, f Fale, trend string, cena Cena) string {
	s := "Dzisiejsza sesja to możliwy dzień zmiany (Henka-Bi). Od ważnych szczytów lub dołków minęła liczba świec równa liczbie Kihon Suchi " +
		"albo powtórzonemu odstępowi (Taito Suchi). W taki dzień trend często się odwraca albo przyspiesza. " +
		fmt.Sprintf("„Dokładnych trafień: %d” to liczba cykli, które wskazują dzisiejszą świecę bez tolerancji ±1 – im więcej, tym silniejszy sygnał.", c.SilaDzis)
	if f.Kierunek != "" && trend != "" && f.Kierunek != trend {
		s += " Teraz trwa korekta, więc Henka-Bi może oznaczać jej koniec. Obserwuj, czy pojawi się świeca odwrotu w kierunku trendu."
	} else if len(cena.DzisOsiagniete) > 0 {
		s += " Cena dotknęła dziś celu cenowego – zbieg celu i dnia zmiany to klasyczny sygnał realizacji zysku."
	} else {
		s += " Ruch idzie zgodnie z trendem – Henka-Bi może przynieść przyspieszenie albo zatrzymanie. Pilnuj stopu."
	}
	return s + listaZnaczen(c.HenkaDzis)
}

func objasnijUwage(u string) string {
	switch {
	case strings.HasPrefix(u, "zamknięcie poza punktem B"):
		return "Cena zamknęła się za ostatnim szczytem (lub dołkiem) – fala N jest kompletna, trend potwierdzony."
	case strings.HasPrefix(u, "Sandan zakończony"):
		return "Za rynkiem są już trzy fale N. Kolejne wejście w kierunku trendu łapie zwykle końcówkę ruchu – zysk mały, ryzyko odwrócenia duże."
	case strings.HasPrefix(u, "niski stosunek zysk/ryzyko"):
		return "Do najbliższego celu jest mniej niż 1,5 × odległość do stopu. Potencjalny zysk jest za mały wobec ryzyka."
	case strings.HasPrefix(u, "trend zgodny z metodą"):
		return "Kierunek jest dobry, ale cena odjechała od punktu C. Wejście teraz oznaczałoby daleki stop i bliski cel. Lepiej poczekać na cofnięcie."
	case strings.HasPrefix(u, "dziś osiągnięty cel"):
		return "Cel cenowy i dzień zmiany wypadły tego samego dnia. Według książki to moment, w którym warto zamknąć pozycję lub jej część."
	case strings.HasPrefix(u, "dziś Henka-Bi przy aktywnym układzie"):
		return "Układ A–B–C jest aktywny, a dziś wypada dzień zmiany. Jutrzejsza reakcja pokaże, czy ruch przyspieszy, czy się zatrzyma."
	case strings.HasPrefix(u, "korekta w trendzie"):
		return "Trend jest zgodny z liniami Ichimoku, ale cena się cofa. Nie goni się wtedy rynku. Czeka się na koniec korekty (punkt C), najlepiej w dniu Henka-Bi i przy wsparciu (Kijun, chmura). Wtedy wejście ma najlepszy stosunek zysku do ryzyka."
	case strings.HasPrefix(u, "konsolidacja (fala P/Y)"):
		return "Rynek chodzi bokiem. Według książki taka konsolidacja to część większej fali N, a wybicie zwykle idzie w kierunku wcześniejszego trendu."
	}
	return ""
}

// =============================================================================
// HTML
// =============================================================================

func pozycja(b *strings.Builder, et, tresc, znaczenie string) {
	fmt.Fprintf(b, "<li><b>%s:</b> %s", et, html.EscapeString(tresc))
	if znaczenie != "" {
		fmt.Fprintf(b, "<details class='co'><summary>Co to znaczy?</summary><div>%s</div></details>", znaczenie)
	}
	b.WriteString("</li>")
}

func blokSzczegolow(w Wynik) string {
	var b strings.Builder
	e := html.EscapeString
	b.WriteString("<ul class='szcz'>")
	znZamk := "Ostatnia zamknięta świeca dzienna użyta w analizie. Dzień handlowy FX kończy się o 17:00 czasu nowojorskiego (23:00 w Polsce) – " +
		"tak samo liczą go brokerzy i TradingView, więc świece, linie Ichimoku i liczenie cykli powinny się zgadzać. " +
		"Drobne różnice (kilka pipsów) wynikają z innego dostawcy notowań."
	etZamk := "Zamknięcie "
	if jestH4() {
		etZamk = "Świeca 4h od "
		znZamk = "Ostatnia zamknięta świeca 4-godzinna użyta w analizie (godzina to początek świecy, czas polski). " +
			"Świece 4h są wyrównane do 17:00 czasu nowojorskiego – zaczynają się zwykle o 23:00, 03:00, 07:00, 11:00, 15:00 i 19:00 w Polsce, " +
			"tak jak u brokerów i na TradingView. Wszystkie liczby świec (Kihon, T1–T4, liczniki) dotyczą świec 4h, a nie dni."
	}
	pozycja(&b, etZamk+w.Data.Format(fmtDaty), f5(w.Zamkniecie)+" · dane: "+w.Zrodlo, znZamk)
	pozycja(&b, "Ichimoku", w.Ich.Opis, objasnijIchimoku(w.Ich))
	pozycja(&b, "Fale", w.Fale.Opis, e(objasnijFale(w.Fale, w.Trend)))
	pozycja(&b, "Cena", opisCen(w.Cena), e(objasnijCene(w.Cena)))
	blokIWM(&b, w)
	potwHTML(&b, w)
	b.WriteString(scenariuszeInstrumentu(w))
	if len(w.Czas.HenkaDzis) > 0 {
		pozycja(&b, fmt.Sprintf("Henka-Bi dziś (dokładnych trafień: %d)", w.Czas.SilaDzis), strings.Join(w.Czas.HenkaDzis, "; "),
			objasnijHenkaDzis(w.Czas, w.Fale, w.Trend, w.Cena))
	}
	if len(w.Czas.CyklPunktu) > 0 {
		pozycja(&b, "Cykl ostatniego punktu", strings.Join(w.Czas.CyklPunktu, "; "),
			"Ostatni potwierdzony szczyt lub dołek powstał po liczbie świec Kihon Suchi od wcześniejszego punktu. "+
				"Taki punkt jest „w cyklu”: rynek respektuje rytm czasu, więc bardziej prawdopodobne, że to prawdziwy punkt zwrotny, a nie przypadkowe wahnięcie.")
	}
	if len(w.Czas.Nadchodzace) > 0 {
		nd := w.Czas.Nadchodzace
		if len(nd) > 6 {
			nd = nd[:6]
		}
		var poz []string
		for _, x := range nd {
			if i := strings.Index(x, ": "); i >= 0 {
				poz = append(poz, x[i+2:])
			}
		}
		pozycja(&b, "Nadchodzące Henka-Bi", strings.Join(nd, "; "),
			"Daty kolejnych możliwych dni zmiany. Liczba w nawiasie (+5) to liczba świec od ostatniej świecy. "+
				"Zaplanuj kontrolę wykresu na ten dzień: w korekcie szukaj jej końca, przy celu cenowym rozważ realizację zysku. "+
				"Daty liczone są w kolejnych świecach (D1: dni robocze, H4: świece 4h z pominięciem weekendu), bez świąt."+listaZnaczen(poz))
	}
	if len(w.Czas.Taito) > 0 {
		zn := "Rytm rynku: tyle świec dzieliło dwa ostatnie szczyty i dwa ostatnie dołki. Jeżeli rynek utrzyma rytm (Taito Suchi), kolejne punkty wypadną w podobnych odstępach."
		if len(w.Czas.TaitoProj) > 0 {
			zn += " " + e(strings.Join(w.Czas.TaitoProj, "; ")) + "."
		}
		zn += " „Rytm potwierdzony” oznacza, że ten sam odstęp wystąpił już dwa razy z rzędu."
		pozycja(&b, "Taito Suchi", strings.Join(w.Czas.Taito, "; "), zn)
	}
	if len(w.Uwagi) > 0 {
		var zn []string
		for _, u := range w.Uwagi {
			if z := objasnijUwage(u); z != "" {
				zn = append(zn, fmt.Sprintf("<i>%s</i> – %s", e(u), e(z)))
			}
		}
		znacz := ""
		if len(zn) > 0 {
			znacz = "<ul class='zn'><li>" + strings.Join(zn, "</li><li>") + "</li></ul>"
		}
		pozycja(&b, "Uwagi", strings.Join(w.Uwagi, "; "), znacz)
	}
	b.WriteString("</ul>")
	b.WriteString(planHTML(w.Plan, w.Zamkniecie))
	if d := w.Decyzja; d.LotyOpis != "" {
		fmt.Fprintf(&b, "<p class='mn'><b>Wielkość pozycji (%s, wejście %s, SL %s, %.0f pips):</b> %s</p>", e(d.Akcja), f5(d.Cena), f5(d.SL), d.SLPips, e(d.LotyOpis))
	}
	if w.SVG != "" {
		b.WriteString(w.SVG)
	}
	if w.TV != "" {
		id := "tv_" + bezpiecznaNazwa(w.TV)
		fmt.Fprintf(&b, `<div class="tvp"><button onclick="pokazTV('%s','%s',this)">Pokaż wykres TradingView (Ichimoku, interaktywny)</button> `+
			`<a href="https://pl.tradingview.com/chart/?symbol=%s&interval=`+tvInterwal()+`" target="_blank" rel="noopener">otwórz %s w TradingView ↗</a>`+
			`<div id="%s" class="tvbox" style="display:none"></div></div>`, id, e(w.TV), urlKod(w.TV), e(w.TV), id)
	}
	return b.String()
}

// symbol Yahoo (EURUSD=X) → symbol TradingView (OANDA:EURUSD)
func symbolTV(sym, gielda string) string {
	s := strings.TrimSuffix(strings.ToUpper(sym), "=X")
	if !regexp.MustCompile(`^[A-Z]{6}$`).MatchString(s) {
		return ""
	}
	if gielda == "" {
		gielda = "OANDA"
	}
	return gielda + ":" + s
}

func urlKod(s string) string { return strings.ReplaceAll(s, ":", "%3A") }

const skryptTV = `<script>
function pokazTV(id, sym, btn) {
  var box = document.getElementById(id);
  if (box.dataset.zaladowany) {
    var widoczny = box.style.display !== 'none';
    box.style.display = widoczny ? 'none' : 'block';
    btn.textContent = widoczny ? 'Pokaż wykres TradingView (Ichimoku, interaktywny)' : 'Ukryj wykres TradingView';
    return;
  }
  box.dataset.zaladowany = '1';
  box.style.display = 'block';
  btn.textContent = 'Ukryj wykres TradingView';
  var c = document.createElement('div');
  c.className = 'tradingview-widget-container';
  c.style.height = '100%';
  var w = document.createElement('div');
  w.className = 'tradingview-widget-container__widget';
  w.style.height = 'calc(100% - 24px)';
  c.appendChild(w);
  var cr = document.createElement('div');
  cr.className = 'tradingview-widget-copyright';
  cr.innerHTML = '<a href="https://pl.tradingview.com/" rel="noopener nofollow" target="_blank">Wykres: TradingView</a>';
  c.appendChild(cr);
  var s = document.createElement('script');
  s.type = 'text/javascript';
  s.async = true;
  s.src = 'https://s3.tradingview.com/external-embedding/embed-widget-advanced-chart.js';
  s.innerHTML = JSON.stringify({
    autosize: true, symbol: sym, interval: (window.TV_INTERWAL || 'D'), timezone: 'Europe/Warsaw', theme: 'light', style: '1',
    locale: 'pl', withdateranges: true, hide_side_toolbar: false, allow_symbol_change: true,
    save_image: true, studies: ['IchimokuCloud@tv-basicstudies'], support_host: 'https://www.tradingview.com'
  });
  c.appendChild(s);
  box.appendChild(c);
}
</script>`

func planHTML(p Plan, zamk float64) string {
	var b strings.Builder
	e := html.EscapeString
	fmt.Fprintf(&b, "<div class='plan'><div class='pt'>%s</div>", e(p.Tytul))
	if p.Jest {
		b.WriteString("<table class='pl'><tr><th>Poziom</th><th>Cena</th><th>Odległość</th><th>Zysk/ryzyko</th><th>Uzasadnienie</th></tr>")
		odl := func(v float64) string {
			return fmt.Sprintf("%+.2f%%", (v-p.Wejscie)/p.Wejscie*100)
		}
		nazwaWe := "Wejście"
		if p.Typ == "realizacja" {
			nazwaWe = "Bieżąca cena"
		}
		fmt.Fprintf(&b, "<tr class='we'><td>%s</td><td>%s</td><td>—</td><td>—</td><td>%s</td></tr>", nazwaWe, f5(p.Wejscie), e(p.WejscieOpis))
		fmt.Fprintf(&b, "<tr class='sl'><td>Stop loss</td><td>%s</td><td>%s</td><td>—</td><td>%s</td></tr>", f5(p.SL), odl(p.SL), e(p.SLOpis))
		if p.JestSL2 {
			fmt.Fprintf(&b, "<tr class='sl'><td>Stop loss (wariant ciasny)</td><td>%s</td><td>%s</td><td>—</td><td>%s</td></tr>", f5(p.SL2), odl(p.SL2), e(p.SL2Opis))
		}
		for i, t := range p.TP {
			uz := "cel " + t.Nazwa + " z teorii ceny"
			if t.Opis != "" {
				uz += " · " + t.Opis
			}
			fmt.Fprintf(&b, "<tr class='tp'><td>Take profit %d</td><td>%s</td><td>%s</td><td>%.2f</td><td>%s</td></tr>",
				i+1, f5(t.Cena), odl(t.Cena), t.RR, e(uz))
		}
		if p.JestUniew {
			fmt.Fprintf(&b, "<tr><td>Unieważnienie</td><td>%s</td><td>%s</td><td>—</td><td>%s</td></tr>", f5(p.Uniewaznienie), odl(p.Uniewaznienie), e(p.UniewOpis))
		}
		b.WriteString("</table>")
		if p.Wejscie != zamk {
			fmt.Fprintf(&b, "<p class='mn'>Bieżąca cena: %s. Wejście jest zleceniem oczekującym – może się nie zrealizować.</p>", f5(zamk))
		}
	}
	if len(p.Kroki) > 0 {
		b.WriteString("<ol class='kr'>")
		for _, k := range p.Kroki {
			fmt.Fprintf(&b, "<li>%s</li>", e(k))
		}
		b.WriteString("</ol>")
	}
	for _, o := range p.Ostrzezenia {
		fmt.Fprintf(&b, "<p class='ost'>⚠ %s</p>", e(o))
	}
	if p.Jest {
		b.WriteString("<p class='mn'>Poziomy wyliczone mechanicznie, przykładowo – to nie jest rekomendacja. " +
			"Wielkość pozycji dobierz tak, żeby strata na stopie mieściła się w Twoim limicie ryzyka (często przyjmuje się 1–2% kapitału).</p>")
	}
	b.WriteString("</div>")
	return b.String()
}

const przelacznikObjasnien = `<div class="prz">
<button onclick="objasnienia(true)">Rozwiń wszystkie wyjaśnienia</button><button onclick="objasnienia(false)">Zwiń wszystkie wyjaśnienia</button>
<button onclick="przelaczPlany()">Pokaż / ukryj plany</button>
<span>Pojedyncze wyjaśnienie rozwiniesz, klikając „Co to znaczy?”.</span></div>
<script>
function objasnienia(otworz) {
  document.querySelectorAll('details.co').forEach(function (d) { d.open = otworz; });
  try { localStorage.setItem('ichimoku_objasnienia', otworz ? '1' : '0'); } catch (e) {}
}
function przelaczPlany() {
  var p = document.querySelectorAll('.plan'), ukryj = p.length && p[0].style.display !== 'none';
  p.forEach(function (x) { x.style.display = ukryj ? 'none' : ''; });
}
document.addEventListener('DOMContentLoaded', function () {
  try { if (localStorage.getItem('ichimoku_objasnienia') === '1') objasnienia(true); } catch (e) {}
});
</script>`

const legendaHTML = `<details class='leg'><summary>Jak czytać raport – słowniczek</summary>
<ul>
<li><b>Tenkan-sen (9)</b> – środek zakresu z 9 sesji. Krótkoterminowa równowaga.</li>
<li><b>Kijun-sen (26)</b> – środek zakresu z 26 świec. Średnioterminowa równowaga, najważniejsze wsparcie lub opór.</li>
<li><b>Chmura (Kumo)</b> – obszar między Senkou A i B. Cena nad chmurą = trend wzrostowy, pod chmurą = spadkowy, w chmurze = konsolidacja.</li>
<li><b>Chikou</b> – dzisiejsze zamknięcie porównane z ceną sprzed 26 świec. Potwierdza trend.</li>
<li><b>Fala N</b> – ruch, korekta i kolejny ruch dalej niż poprzedni. Podstawowa jednostka trendu.</li>
<li><b>Sandan</b> – trzy fale N z rzędu. Typowy kompletny trend; potem rośnie ryzyko zwrotu.</li>
<li><b>Punkty A, B, C</b> – A: początek ruchu, B: koniec pierwszej fali, C: koniec korekty.</li>
<li><b>Cele V, N, E, NT</b> – zasięg ruchu po korekcie: V = B+(B−C), N = C+(B−A), E = B+(B−A), NT = C+(C−A). Zwykle NT najbliżej, E najdalej.</li>
<li><b>Kihon Suchi</b> – liczby czasu 9, 17, 26, 33, 42, 51, 65, 76. Po tylu świecach od szczytu lub dołka rynek często zmienia kierunek.</li>
<li><b>Taito Suchi</b> – powtarzający się odstęp między szczytami lub dołkami, o dowolnej długości.</li>
<li><b>Henka-Bi</b> – dzień zmiany: dzień, w którym trend może się odwrócić albo przyspieszyć.</li>
<li><b>ATR</b> – średni zakres świecy (z 14 świec). Bufor stopu = 0,5 × ATR, żeby zwykły szum nie wybił pozycji.</li>
<li><b>T1–T4</b> – zasięgi czasowe końca ruchu C→D: T1 = |BD|=|AB|, T2 (kakugi) = |CD|=|AB|, T3 = |CD|=|AC|, T4 = |CD|=|BC|.</li>
<li><b>Liczby Hosody</b> – podstawowe 9, 17, 26, 33, 42, 65, 76, 129, 172, 226; dodatkowe 51, 59, 67, 74, 83, 91, 97, 101, 126, 151, 200, 201, 257, 676; średnie 13, 37, 47, 87 – z tolerancją zależną od liczby.</li>
<li><b>ZN / ZP</b> – zasięgi zwyczajowe: wielkość dawnych impulsów powtórzona od punktu C w tym samym (nawykowy) lub przeciwnym (przeczący) kierunku.</li>
<li><b>Jūgi</b> – czas zakończonej fali A→D odłożony od jej punktów B i C.</li>
<li><b>Nogi Kyushu</b> – słupek: zamknięcie wobec otwarcia sprzed 9 świec; biały = przewaga kupujących, czarny = sprzedających.</li>
<li><b>Punktacja (maks. 13)</b> – Ichimoku 0–5, struktura fal +2, układ A–B–C +1, zamknięcie za B +1, punkt C w cyklu +1, zysk/ryzyko ≥ próg +1, nogi Kyushu zgodne +1 (przeciwne −1), tydzień zgodny +1 (przeciwny −1), Sandan −3, fala N zakończona (3 warunki) −2. Sygnał od 8 pkt.</li>
<li><b>Zysk/ryzyko</b> – odległość do celu podzielona przez odległość do stopu. Wartość 2,0 oznacza możliwy zysk dwa razy większy od ryzyka.</li>
</ul></details>`

const stylObjasnien = `.co{margin:3px 0 6px 0;font-size:13px;color:#37474f}
.co summary{cursor:pointer;color:#1565c0;font-size:12.5px;display:inline-block;padding:1px 8px;border:1px solid #bbdefb;border-radius:10px;background:#f5faff;list-style:none;user-select:none}
.co summary::-webkit-details-marker{display:none}.co summary::before{content:'▸ '}.co[open] summary::before{content:'▾ '}
.co>div{margin-top:4px;padding:6px 10px;background:#f6f8fb;border-left:3px solid #90a4ae}
.prz{position:sticky;top:0;z-index:5;background:#fff;padding:8px 0;border-bottom:1px solid #eceff1;margin-bottom:6px}
.prz button{padding:5px 12px;margin-right:6px;border:1px solid #90a4ae;background:#fff;border-radius:5px;cursor:pointer;font-size:13px}
.prz button:hover{background:#eceff1}.prz span{font-size:12px;color:#78909c}.zn{margin:4px 0 0 0;padding-left:18px}.zn li{font-size:13px}
ul.szcz>li{margin:6px 0}.plan{margin:10px 0 14px 0;padding:10px 12px;border:1px solid #cfd8dc;border-radius:6px;background:#fcfcfc}
.pt{font-weight:600;margin-bottom:6px}.pl{width:auto;min-width:60%}.pl td,.pl th{font-size:13px}
tr.we{background:#e3f2fd}tr.sl{background:#ffebee}tr.tp{background:#e8f5e9}.kr li{font-size:13px}
.ost{color:#b71c1c;font-size:13px;margin:4px 0}.mn{color:#78909c;font-size:12px;margin:4px 0}
.leg{margin:10px 0;padding:8px 12px;background:#f6f8fb;border-radius:6px}.leg summary{cursor:pointer;font-weight:600}
.leg li{font-size:13px}details.ins{margin:6px 0;border:1px solid #e0e0e0;border-radius:6px;padding:6px 10px}
details.ins summary{cursor:pointer;font-size:14px}
.tvp{margin:0 0 18px 0}.tvp button{padding:6px 12px;border:1px solid #1565c0;background:#e3f2fd;color:#0d47a1;border-radius:5px;cursor:pointer;font-size:13px}
.tvp a{font-size:13px;margin-left:10px;color:#1565c0}.tvbox{height:620px;margin-top:8px;border:1px solid #cfd8dc;border-radius:6px}`

// głębokość korekty B→C względem A→B odczytana z celów: E − N = B − C, B = V − (B − C), E − B = B − A
func glebokoscZCelow(cele map[string]Cel) float64 {
	v, n, e := cele["V"], cele["N"], cele["E"]
	if !v.Jest || !n.Jest || !e.Jest {
		return -1
	}
	bc := e.Cena - n.Cena
	b := v.Cena - bc
	if ab := e.Cena - b; ab != 0 {
		return bc / ab
	}
	return -1
}

// Kei, rozdz. 5.7: po płytkiej korekcie (< 50% fali A–B) celu V nie bierzemy pod uwagę – liczą się NT, N, E;
// po głębokiej (≥ 50%) pierwszym celem jest V, a NT odpada
func pominCel(nz string, gleb float64) bool {
	if gleb < 0 {
		return false
	}
	return (nz == "V" && gleb < 0.5) || (nz == "NT" && gleb >= 0.5)
}
