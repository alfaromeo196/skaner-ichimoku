package main

// Pozycje raportu dla analizy wg instrukcji Ichimoku waves meter – z objaśnieniami „Co to znaczy?”.

import (
	"fmt"
	"html"
	"strings"
)

func znakOK(b bool) string {
	if b {
		return "✓"
	}
	return "✗"
}

func pips(v float64) string { return fmt.Sprintf("%.0f pips", v) }

func terminT(plus int, data string) string {
	switch {
	case plus > 0:
		return fmt.Sprintf("%s (+%d)", data, plus)
	case plus == 0:
		return data + " (dziś)"
	default:
		return fmt.Sprintf("%s (%d świec temu)", data, -plus)
	}
}

func blokIWM(b *strings.Builder, w Wynik) {
	e := html.EscapeString
	a := w.IWM
	p := a.Pomiar

	// --- pomiar bieżący ABC
	if p.Jest {
		cOpis := "C"
		if p.CWstepny {
			cOpis = "C (wstępny – korekta trwa)"
		}
		pozycja(b, "Pomiar bieżący ABC", fmt.Sprintf("A %s, B %s, %s %s · |AB| = %d świec (%s), |BC| = %d świec (%s), |AC| = %d świec",
			p.A.Etykieta(), p.B.Etykieta(), cOpis, p.C.Etykieta(),
			dlug(p.A, p.B), pips(absF(p.B.Cena-p.A.Cena)/a.Pip), dlug(p.B, p.C), pips(absF(p.C.Cena-p.B.Cena)/a.Pip), dlug(p.A, p.C)),
			"Punkty, od których liczy się czas i cenę bieżącej fali. A – początek impulsu, B – jego koniec, C – koniec korekty. "+
				"Długości liczone są jak w japońskiej analizie: świeca początkowa jest pierwsza, a świeca wspólna dwóch odcinków liczy się w obu. "+
				"Gdy C jest „wstępny”, korekta jeszcze trwa i wszystkie zasięgi czasu i ceny przesuną się, jeśli cena pójdzie dalej.")
	}

	// --- zasięgi czasowe T1–T4
	if len(a.LinieT) > 0 {
		var cz []string
		for _, t := range a.LinieT {
			if !t.Wazna {
				continue
			}
			cz = append(cz, fmt.Sprintf("%s: %s – %d świec od A %s", t.Nazwa, terminT(t.Plus, t.Data.Format(fmtDaty)), t.OdA, t.Klasa.Opis))
		}
		zn := "Daty, w których według proporcji czasu może zakończyć się ruch C→D (punkt D). Wzory z instrukcji: " +
			"T1 – czas B→D równy A→B; T2 („kakugi”) – czas C→D równy A→B (wariant T2': B→D równy A→C); T3 – czas C→D równy A→C; " +
			"T4 – czas C→D równy B→C (wartość ekwiwalentna). Przy każdej dacie podano, ile świec minie od punktu A i czy ta liczba trafia w liczbę Hosody. " +
			"Linia T trafiająca w liczbę podstawową lub dodatkową jest wzmocniona – spełnia od razu dwa warunki czasowe zakończenia fali N."
		if p.CWstepny {
			zn += " Uwaga: C jest wstępny, więc daty przesuną się, jeśli korekta potrwa dłużej."
		}
		pozycja(b, "Zasięgi czasowe T1–T4", strings.Join(cz, "; "), e(zn))
	}

	// --- liczniki bieżące
	if len(a.Liczniki) > 0 {
		var cz, jutro []string
		for _, l := range a.Liczniki {
			t := fmt.Sprintf("od %s: %d", l.Od, l.Ile)
			if l.Klasa.Sila > 0 {
				t += " " + l.Klasa.Opis
			}
			cz = append(cz, t)
			if l.KlasaJutro.Sila >= 2 {
				jutro = append(jutro, fmt.Sprintf("od %s %d %s", l.Od, l.Ile+1, l.KlasaJutro.Opis))
			}
		}
		tr := "dziś: " + strings.Join(cz, ", ")
		if len(jutro) > 0 {
			tr += " · jutro: " + strings.Join(jutro, ", ")
		}
		pozycja(b, "Liczniki świec", tr,
			"Ile świec minęło od punktów A, B i C do dzisiejszej świecy (licząc punkt jako pierwszą świecę). "+
				"Gdy licznik trafia w liczbę Hosody – podstawową (9, 17, 26, 33, 42, 65, 76…), dodatkową (51, 59, 67, 74, 83…) albo średnią (13, 37, 47, 87) – "+
				"ten dzień jest możliwym dniem zmiany. Tolerancja zależy od liczby (np. dla 26: 24–28, dla 65: 56–72), zgodnie z tabelą z instrukcji.")
	}

	// --- warunki zakończenia fali N
	if wn := a.Warunki; wn.Jest {
		cz := []string{
			fmt.Sprintf("%s czas T: %s", znakOK(wn.WarA), map[bool]string{true: "D trafia w " + wn.CzasT, false: "D nie trafia w T1, T2 ani T3"}[wn.WarA]),
			fmt.Sprintf("%s czas A–D = %d świec %s", znakOK(wn.WarB), wn.DIdx-p.A.Idx+1, wn.CzasAD.Opis),
			fmt.Sprintf("%s cena: %s", znakOK(wn.WarC), map[bool]string{true: "D doszło do " + strings.Join(wn.CenaCel, ", "), false: "D nie doszło do żadnego zasięgu"}[wn.WarC]),
		}
		tr := fmt.Sprintf("kandydat D: %s (%s) · spełnione %d z 3 – %s", wn.DData.Format(fmtDaty), f5(wn.DCena), wn.Spelnione, strings.Join(cz, "; "))
		zn := "Według instrukcji fala N jest zakończona, gdy jednocześnie: (1) czas jej trwania spełnia proporcję T1, T2 lub T3, " +
			"(2) czas od A do D jest równy lub bliski liczbie Hosody, (3) cena doszła do zasięgu V, N, E (albo ich wielokrotności) lub do zasięgu zwyczajowego. " +
			"Kandydat D to najdalsze ekstremum od punktu C. Skaner przyjmuje tolerancję ±1 świecy dla linii T, a cel ceny uznaje za osiągnięty do 0,25 ATR przed nim albo do 0,5 ATR za nim. "
		switch {
		case wn.Pewna:
			zn += "Wszystkie trzy warunki są spełnione – ruch najpewniej się kończy. To moment na realizację zysku, a nie na nowe wejście."
		case wn.Spelnione == 3:
			zn += "Formalnie spełnione są trzy warunki, ale cena doszła tylko do zasięgu zwyczajowego, a czas A–D mieści się jedynie w szerokiej tolerancji. " +
				"Skaner traktuje to jako ostrzeżenie, nie jako potwierdzony koniec ruchu."
		case wn.Spelnione == 2:
			zn += "Dwa warunki spełnione – ruch dojrzewa. Pilnuj brakującego warunku: gdy się spełni, rośnie ryzyko zwrotu."
		default:
			zn += "Najwyżej jeden warunek – fala ma jeszcze miejsce na kontynuację."
		}
		pozycja(b, "Zakończenie fali N (3 warunki)", tr, e(zn))
	}

	// --- zasięgi zwyczajowe
	if len(a.ZN)+len(a.ZP) > 0 {
		var cz []string
		for _, z := range append(append([]Zasieg{}, a.ZN...), a.ZP...) {
			cz = append(cz, fmt.Sprintf("%s %s (%s w %d świec, ok. %s)", z.Nazwa, f5(z.Cena), pips(z.Pips), z.Bary, z.Data.Format(fmtDaty)))
		}
		tr := strings.Join(cz, "; ")
		var zb []string
		for _, nz := range []string{"NT", "V", "N", "E", "2V", "2E"} {
			if l := a.Zbieznosc[nz]; len(l) > 0 {
				zb = append(zb, nz+" ≈ "+strings.Join(l, ", "))
			}
		}
		if len(zb) > 0 {
			tr += " · zbieżność z celami: " + strings.Join(zb, "; ")
		}
		pozycja(b, "Zasięgi zwyczajowe (nawykowe ZN, przeczące ZP)", tr,
			e("Rynek ma „przyzwyczajenia” – wielkość dawnych impulsów powtarza się w przyszłości, choć nie bezpośrednio po nich. "+
				"Zasięg nawykowy (ZN) to wielkość dawnego impulsu w tym samym kierunku, zasięg przeczący (ZP) – w kierunku przeciwnym. "+
				"Skaner bierze impulsy z zakończonych fal N i Y (z pominięciem tych, które sąsiadują z bieżącą falą i ruchów nietypowo dużych) "+
				"i odkłada je od punktu C. W nawiasie jest wielkość i czas trwania impulsu oraz data, kiedy cena dotarłaby do zasięgu, gdyby powtórzyła też jego tempo. "+
				"Zasięg zwyczajowy pokrywający się z celem V, N lub E wzmacnia ten cel („zbieżność”). Bywa też, że cena kończy ruch na zasięgu zwyczajowym, nie dochodząc do żadnego z klasycznych celów."))
	}

	// --- historia fal
	if h := a.Historia; len(h.Fale) > 0 {
		var typy []string
		for _, t := range []string{"N", "Y", "P", "S"} {
			if h.Typy[t] > 0 {
				typy = append(typy, fmt.Sprintf("%s: %d", t, h.Typy[t]))
			}
		}
		tr := "rozpoznane fale – " + strings.Join(typy, ", ")
		if h.FalN > 0 {
			var cele []string
			for _, nz := range []string{"NT", "V", "N", "E", "2V", "2E", "3V", "3E"} {
				if n := h.TrafieniaCelu[nz]; n > 0 {
					cele = append(cele, fmt.Sprintf("%s %d×", nz, n))
				}
			}
			bez := h.FalN
			for _, n := range h.TrafieniaCelu {
				bez -= n
			}
			tr += fmt.Sprintf(" · ostatnie %d fal N: trafione cele – %s", h.FalN, strings.Join(append(cele, fmt.Sprintf("żaden %d×", bez)), ", "))
			var tt []string
			for _, nz := range []string{"T1", "T2", "T3", "T4"} {
				if n := h.TrafieniaT[nz]; n > 0 {
					tt = append(tt, fmt.Sprintf("%s %d×", nz, n))
				}
			}
			if len(tt) > 0 {
				tr += "; koniec fali w czasie " + strings.Join(tt, ", ")
			}
			tr += fmt.Sprintf("; średni czas A–D: %.0f świec", h.SrAD)
		}
		pozycja(b, "Historia fal (pomiar ABCD)", tr,
			e("Automatyczny pomiar zakończonych fal z przeszłości tej pary, jak w module pomiaru historycznego. "+
				"Fala N – ruch, korekta i ruch dalej niż poprzedni; Y – korekta wychodzi poza punkt A, a ruch poza B (wahania się rozszerzają); "+
				"P – fale się zwężają; S – cena po wybiciu wraca do poziomu punktu A i go testuje. "+
				"Statystyka celów pokazuje, który zasięg (V, N, E, NT…) ta para najczęściej realizowała – to podpowiedź, który take profit jest najbardziej prawdopodobny. "+
				"Książka (rozdz. 6.2) zaleca właśnie sprawdzanie, który cel rynek respektuje."))
	}

	// --- Jūgi
	if len(a.Jugi) > 0 && a.JugiFala != nil {
		var cz []string
		for _, j := range a.Jugi {
			cz = append(cz, fmt.Sprintf("%s: %s", j.Nazwa, terminT(j.Plus, j.Data.Format(fmtDaty))))
		}
		f := a.JugiFala
		pozycja(b, "Cykl Jūgi", fmt.Sprintf("ostatnia zakończona fala N: A %s → D %s, |AD| = %d świec · %s",
			f.A.Data.Format(fmtDaty), f.D.Data.Format(fmtDaty), f.AD, strings.Join(cz, "; ")),
			e("Jūgi („na warstwę”) to cykle zachodzące na siebie. Czas całej zakończonej fali (od A do D) odkłada się od jej punktu B i od punktu C. "+
				"W tych dniach często wypada dzień zmiany: szczyt, dołek albo świeca doji. Tolerancja – do 2 świec."))
	}

	// --- C z ABD
	if len(a.CzABD) > 0 {
		var cz []string
		for _, c := range a.CzABD {
			cz = append(cz, fmt.Sprintf("%s → C ≈ %s", c.Opis, f5(c.Cena)))
		}
		pozycja(b, "Głębokość korekty (C z ABD)", strings.Join(cz, "; "),
			e("Odwrócone wzory na cele: jeżeli kolejny ruch ma dojść do poziomu D (tu: zasięgi zwyczajowe odłożone od punktu A), "+
				"to korekta powinna skończyć się w punkcie C wyliczonym ze wzoru N (C = D − (B − A)), NT (C = (D + A) / 2) albo V (C = B − (D − B)). "+
				"Poziom C, który pokrywa się z Kijun lub chmurą, jest szczególnie mocną strefą końca korekty."))
	}

	// --- nogi Kyushu
	if k := a.Kyushu; k.Jest {
		tr := fmt.Sprintf("słupek %s – %d. z rzędu (poprzednia seria: %d)", k.Kolor, k.Seria, k.PoprzSeria)
		if k.Zmiana {
			tr += " · ZMIANA KOLORU po długiej serii"
		}
		pozycja(b, "Nogi Kyushu", tr,
			e("Metoda Hosody: słupek porównuje dzisiejsze zamknięcie z otwarciem sprzed 9 świec i pomija cienie świec. "+
				"Biały = przewaga kupujących, czarny = sprzedających. Instrukcja traktuje kolor jak „termometr”: wejście w kierunku przeciwnym do koloru trzeba przemyśleć dwukrotnie. "+
				"Najważniejszy jest pierwszy słupek w przeciwnym kolorze po długiej serii – sygnalizuje zmianę sił. Kolor warto oceniać razem z cyklami czasu."))
	}

	// --- interwał tygodniowy
	if t := a.Tydzien; t.Jest {
		kier := "bez wyraźnego kierunku"
		if t.Kier != "" {
			kier = t.Kier
		}
		pozycja(b, "Wyższy interwał ("+nazwaWyzszego()+")", fmt.Sprintf("%s · Ichimoku %+d · struktura %s", kier, t.Ich.Punkty, t.Struktura),
			e("Książka zaleca sprawdzać wyższy interwał, bo trend na analizowanym wykresie może być tylko korektą większego trendu. "+
				"Zgodność z interwałem "+nazwaWyzszego()+" dodaje punkt, kierunek przeciwny odejmuje punkt. Jego świece składane są ze świec analizowanego interwału."))
	}
}

func absF(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
