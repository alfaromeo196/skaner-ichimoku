package main

// Wersja 3.2: zlecenia oczekujące w dzienniku, koszt spreadu, test wsteczny z podziałem historii
// i wariantem z potwierdzeniem H4, dłuższa historia D1.

import (
	"fmt"
	"html"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ----------------------------------------------------------------------------- koszty i zlecenia

var domyslneSpready = map[string]float64{
	"EURUSD": 1.0, "USDJPY": 1.2, "GBPUSD": 1.5, "USDCHF": 1.6, "USDCAD": 1.8, "AUDUSD": 1.3, "NZDUSD": 1.8,
	"EURJPY": 1.8, "GBPJPY": 2.8, "CHFJPY": 2.8, "CADJPY": 2.5, "AUDJPY": 1.9, "NZDJPY": 2.5,
}

func kopiaSpreadow() map[string]float64 {
	m := map[string]float64{}
	for k, v := range domyslneSpready {
		m[k] = v
	}
	return m
}

func spreadPips(sym string, cfg Konfig) float64 {
	k := strings.TrimSuffix(strings.ToUpper(sym), "=X")
	if v, ok := cfg.SpreadPips[k]; ok {
		return v
	}
	if v, ok := domyslneSpready[k]; ok {
		return v
	}
	return 2.0
}

// koszt spreadu jako część ryzyka (R)
func kosztR(sym string, wejscie, sl float64, cfg Konfig) float64 {
	ryz := math.Abs(wejscie - sl)
	if ryz == 0 {
		return 0
	}
	return spreadPips(sym, cfg) * rozmiarPipsa(sym) / ryz
}

// liczba świec do najbliższej daty zmiany (ważność zlecenia), domyślnie 5
func terminSwiec(w *Wynik) int {
	best := 0
	for _, t := range w.IWM.LinieT {
		if t.Wazna && t.Plus > 0 && (best == 0 || t.Plus < best) {
			best = t.Plus
		}
	}
	for _, d := range w.Czas.PlusDni {
		if d > 0 && (best == 0 || d < best) {
			best = d
		}
	}
	if best == 0 {
		return 5
	}
	if best < 3 {
		best = 3 // najbliższa data zmiany za blisko – zlecenie ważne co najmniej 3 świece
	}
	return best
}

// odmiana: 1 świeca, 2–4 świece, 5 świec
func swiec(n int) string {
	switch {
	case n == 1:
		return "1 świeca"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return fmt.Sprintf("%d świece", n)
	}
	return fmt.Sprintf("%d świec", n)
}

func nowaLimit(sym string, dec Decyzja, data time.Time, waznosc int, uniew float64) Pozycja {
	p := nowaPozycja(sym, dec, data)
	p.ID += "-L"
	p.Typ, p.Oczekuje, p.NaOtwarciu, p.WaznoscSwiec, p.Uniew = "limit", true, false, waznosc, uniew
	return p
}

func zLimitem(d Decyzja) bool {
	return d.Akcja == "CZEKAJ NA STREFĘ" && strings.Contains(d.Zlecenie, "LIMIT") && d.Poziomy
}

// aktualizacja dziennika o decyzje z bieżącego skanu (nowe pozycje i zlecenia)
func dodajDoDziennika(dz *Dziennik, wyniki []Wynik, cfg Konfig) []string {
	var zd []string
	for i := range wyniki {
		w := &wyniki[i]
		d := w.Decyzja
		rynek := (d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ") && d.Poziomy
		limit := zLimitem(d)
		istn := dz.otwarta(w.Symbol)
		if istn != nil && istn.Oczekuje && w.Data.After(istn.DataSygnalu) {
			switch {
			case rynek:
				zd = append(zd, istn.anuluj("zastąpione sygnałem rynkowym", w.Data))
				istn = nil
			case limit && (przeciwny(istn.Kier, d.Kier) || math.Abs(istn.Wejscie-d.Cena) > rozmiarPipsa(w.Symbol)/2):
				zd = append(zd, istn.anuluj("zastąpione nowym zleceniem", w.Data))
				istn = nil
			case d.Akcja == "NIC" || d.Akcja == "ZAMKNIJ CZĘŚĆ" || (d.Kier != "" && przeciwny(istn.Kier, d.Kier)):
				zd = append(zd, istn.anuluj("plan nieaktualny – decyzja: "+strings.ToLower(d.Akcja), w.Data))
				istn = nil
			}
		}
		if istn != nil && istn.Oczekuje {
			odswiezCele(istn, w)
		}
		if istn != nil {
			continue
		}
		var p Pozycja
		switch {
		case rynek:
			p = nowaPozycja(w.Symbol, d, w.Data)
		case limit:
			u := 0.0
			if w.Plan.JestUniew {
				u = w.Plan.Uniewaznienie
			}
			p = nowaLimit(w.Symbol, d, w.Data, terminSwiec(w), u)
		default:
			continue
		}
		p.KosztR = kosztR(w.Symbol, p.Wejscie, p.SLStart, cfg)
		dz.Pozycje = append(dz.Pozycje, p)
	}
	return zd
}

// ----------------------------------------------------------------------------- dłuższa historia D1

var pamD1 = map[string]pamWpisD1{}

type pamWpisD1 struct {
	kiedy time.Time
	dane  []Swieca
}

// dokleja starsze świece dzienne Yahoo przed danymi złożonymi z godzinowych
func doklejHistorie(sym string, dane []Swieca, lat int) ([]Swieca, bool) {
	if lat <= 0 || len(dane) == 0 {
		return dane, false
	}
	pamGodzMu.Lock()
	w, ok := pamD1[sym]
	pamGodzMu.Unlock()
	if !ok || time.Since(w.kiedy) > 10*time.Minute {
		stare, err := pobierzYahoo(sym, fmt.Sprintf("%dy", lat))
		if err != nil || len(stare) == 0 {
			return dane, false
		}
		w = pamWpisD1{time.Now(), stare}
		pamGodzMu.Lock()
		pamD1[sym] = w
		pamGodzMu.Unlock()
	}
	return polaczHistorie(w.dane, dane), true
}

func polaczHistorie(stare, nowe []Swieca) []Swieca {
	if len(nowe) == 0 {
		return stare
	}
	pierwsza := nowe[0].Data
	var out []Swieca
	for _, c := range stare {
		if c.Data.Before(pierwsza) && c.Data.Weekday() != time.Saturday && c.Data.Weekday() != time.Sunday {
			out = append(out, c)
		}
	}
	return append(out, nowe...)
}

// ----------------------------------------------------------------------------- test wsteczny

type kandydat struct {
	sym     string
	idx     int
	poz     Pozycja
	pkt     int
	rr      float64
	uczenie bool
}

type wynikTestu struct {
	prog          int
	minRR         float64
	ucz, spr, cal Statystyka
	per           map[string]Statystyka
}

// symulacja: jedna pozycja na parę naraz, sygnał przeciwny zamyka pozycję
func symuluj(wybrane []kandydat, dane map[string][]Swieca, maks int, przeciwnyZamyka bool) []Pozycja {
	var poz []Pozycja
	zajete := map[string]time.Time{}
	for ki, k := range wybrane {
		if t, ok := zajete[k.sym]; ok && k.poz.DataSygnalu.Before(t) {
			continue
		}
		s := dane[k.sym]
		koniec := len(s) - 1
		if przeciwnyZamyka {
			for _, k2 := range wybrane[ki+1:] {
				if k2.sym == k.sym && k2.idx > k.idx && przeciwny(k.poz.Kier, k2.poz.Kier) {
					koniec = k2.idx
					break
				}
			}
		}
		p := k.poz
		p.aktualizuj(s[k.idx+1:koniec+1], maks)
		if p.Otwarta && koniec < len(s)-1 {
			p.zamknijPoCenie(s[koniec].C, s[koniec].Data, "sygnał przeciwny")
		}
		if p.Otwarta {
			if p.Oczekuje {
				p.anuluj("koniec danych", s[len(s)-1].Data)
			} else {
				p.zamknijZ("koniec danych", s[len(s)-1].C, s[len(s)-1].Data, rWartosc(p, s[len(s)-1].C))
			}
		}
		zajete[k.sym] = p.DataZamk
		poz = append(poz, p)
	}
	return poz
}

func podzielStat(poz []Pozycja, ucz map[string]bool) (Statystyka, Statystyka, Statystyka, map[string]Statystyka) {
	var a, b []Pozycja
	for _, p := range poz {
		if ucz[p.ID] {
			a = append(a, p)
		} else {
			b = append(b, p)
		}
	}
	su, _ := statystyka(a)
	ss, _ := statystyka(b)
	sc, per := statystyka(append([]Pozycja{}, poz...))
	return su, ss, sc, per
}

func komorkaStat(s Statystyka) string {
	if s.Ile == 0 {
		return "<td>0</td><td>—</td><td>—</td>"
	}
	return fmt.Sprintf("<td>%d</td><td>%.0f%%</td><td>%+.2f</td>", s.Ile, s.Skut(), s.SrR())
}

// test wsteczny: reguły skanera na każdej świecy historii (bez zaglądania w przyszłość)
func testWsteczny(cfg Konfig, baza, csvDir string) (string, error) {
	teraz := time.Now().In(strefa(cfg))
	iw := etykietaInterwalu()
	cfgNisko := cfg
	cfgNisko.ProgOkazji, cfgNisko.MinRR = 6, 1.0
	cfgReal := cfg
	maks := cfg.MaksSwiecPozycji
	if maks <= 0 {
		maks = 60
		if jestH4() {
			maks = 90
		}
	}
	var kand, kandReal, kandLimit []kandydat
	dane := map[string][]Swieca{}
	grupy := map[string]string{}
	opisDanych := ""
	podzial := map[string]time.Time{}
	idAll := map[string]bool{}
	for _, grupa := range kolejnoscGrup(cfg) {
		for _, sym := range cfg.Instrumenty[grupa] {
			s, opis, err := pobierzDane(sym, cfg, csvDir, time.Now())
			if opis != "" {
				opisDanych = opis
			}
			if err != nil || len(s) < 200 {
				log.Printf("%-10s test pominięty: %v (%d świec)", sym, err, len(s))
				continue
			}
			ustawSwieta(wykryjSwieta(s, cfg.DniBezNotowan))
			dane[sym], grupy[sym] = s, grupa
			w := policzIchimoku(s, cfg.Ichimoku, cfg.ZigzagATROkres)
			start := cfg.Ichimoku.SenkouB + cfg.Ichimoku.Kijun + 100
			ciecie := start + int(0.7*float64(len(s)-1-start))
			podzial[sym] = s[ciecie].Data
			n1, n2 := 0, 0
			for i := start; i < len(s)-1; i++ {
				wi := wykresDo(w, i)
				piv, trend := zigzag(wi, cfg.ZigzagATRMnoz, strings.EqualFold(cfg.Pomiar, "Z"))
				ucz := i < ciecie
				// wariant z niskimi progami – do tabeli progów
				wy := ocen(sym, grupa, wi, piv, trend, cfgNisko)
				if (strings.HasPrefix(wy.Sygnal, "KUPNO") || strings.HasPrefix(wy.Sygnal, "SPRZEDAŻ")) && !strings.HasSuffix(wy.Sygnal, "UWAGA") && wy.Plan.Jest && len(wy.Plan.TP) > 0 {
					dec := Decyzja{Kier: wy.Plan.Kier, Cena: wy.Plan.Wejscie, SL: wy.Plan.SL, TP: wy.Plan.TP, Zrodlo: iw}
					rr := wy.Plan.TP[0].RR
					pkt := wy.Punkty
					if rr >= cfgNisko.MinRR {
						pkt-- // punkt za zysk/ryzyko doliczany wg wariantu
					}
					p := nowaPozycja(sym, dec, s[i].Data)
					p.KosztR = kosztR(sym, p.Wejscie, p.SLStart, cfg)
					kand = append(kand, kandydat{sym, i, p, pkt, rr, ucz})
					idAll[p.ID] = ucz
					n1++
				}
				// obecne ustawienia – decyzje karty (rynkowe i zlecenia LIMIT)
				wr := ocen(sym, grupa, wi, piv, trend, cfgReal)
				d := decyzja(&wr, cfgReal)
				switch {
				case (d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ") && d.Poziomy:
					p := nowaPozycja(sym, d, s[i].Data)
					p.ID += "-R"
					p.KosztR = kosztR(sym, p.Wejscie, p.SLStart, cfg)
					kandReal = append(kandReal, kandydat{sym, i, p, wr.Punkty, 0, ucz})
					idAll[p.ID] = ucz
				case zLimitem(d):
					u := 0.0
					if wr.Plan.JestUniew {
						u = wr.Plan.Uniewaznienie
					}
					p := nowaLimit(sym, d, s[i].Data, terminSwiec(&wr), u)
					p.KosztR = kosztR(sym, p.Wejscie, p.SLStart, cfg)
					kandLimit = append(kandLimit, kandydat{sym, i, p, wr.Punkty, 0, ucz})
					idAll[p.ID] = ucz
					n2++
				}
			}
			log.Printf("%-10s %d świec, %d kandydatów, %d zleceń LIMIT", sym, len(s), n1, n2)
		}
	}
	var wyniki []wynikTestu
	for _, prog := range []int{6, 7, 8, 9, 10} {
		for _, mrr := range []float64{1.0, 1.5, 2.0} {
			var wybrane []kandydat
			for _, k := range kand {
				pk := k.pkt
				if k.rr >= mrr {
					pk++
				}
				if pk >= prog && k.rr >= mrr {
					wybrane = append(wybrane, k)
				}
			}
			poz := symuluj(wybrane, dane, maks, true)
			su, ss, sc, per := podzielStat(poz, idAll)
			wyniki = append(wyniki, wynikTestu{prog, mrr, su, ss, sc, per})
		}
	}
	// obecne ustawienia: decyzje karty bez H4, z H4 (gdy są dane H4), zlecenia LIMIT
	pozReal := symuluj(kandReal, dane, maks, true)
	pozLimit := symuluj(kandLimit, dane, maks, false)
	h4Opis, h4Bez, h4Z := testZH4(cfg, csvDir, kandReal, dane, maks)

	var b strings.Builder
	e := html.EscapeString
	fmt.Fprintf(&b, "<!DOCTYPE html><html lang='pl'><head><meta charset='utf-8'><title>Test wsteczny %s</title><style>%s%s%s</style></head><body>", iw, stylHTML, stylObjasnien, stylV3)
	var pierwsza, ostatnia time.Time
	for _, s := range dane {
		if pierwsza.IsZero() || s[0].Data.Before(pierwsza) {
			pierwsza = s[0].Data
		}
		if s[len(s)-1].Data.After(ostatnia) {
			ostatnia = s[len(s)-1].Data
		}
	}
	var przykCiecie time.Time
	for _, t := range podzial {
		if przykCiecie.IsZero() || t.Before(przykCiecie) {
			przykCiecie = t
		}
	}
	fmt.Fprintf(&b, "<h1>Test wsteczny skanera %s – %s</h1><p>Dane: %s, od %s do %s. Reguły skanera stosowane na każdej świecy historii, bez zaglądania w przyszłość. "+
		"Wejście po otwarciu następnej świecy, połowa pozycji na TP1 i stop na wejście, reszta na TP2; sygnał przeciwny zamyka pozycję; limit %d świec. "+
		"<b>Wyniki po odjęciu spreadu</b> (wartości w pipsach w config.json, „spread_pips”).</p>",
		iw, teraz.Format("2006-01-02 15:04"), e(opisDanych), pierwsza.Format("2006-01-02"), ostatnia.Format("2006-01-02"), maks)
	fmt.Fprintf(&b, "<p>Historia każdej pary jest podzielona: <b>uczenie</b> – pierwsze 70%% (do ok. %s), na nim wybiera się ustawienia; "+
		"<b>sprawdzian</b> – ostatnie 30%%, którego nie używa się do wyboru. Ustawienia, które dobrze wypadają tylko na uczeniu, są dopasowane do przeszłości.</p>", przykCiecie.Format("2006-01-02"))

	b.WriteString("<h2>Warianty progów</h2><div class='scroll'><table><tr><th rowspan='2'>Próg pkt</th><th rowspan='2'>Min. zysk/ryzyko</th><th colspan='3'>Uczenie (70%)</th><th colspan='3'>Sprawdzian (30%)</th><th colspan='2'>Całość</th></tr>" +
		"<tr><th>Transakcje</th><th>Zyskowne</th><th>Średnio R</th><th>Transakcje</th><th>Zyskowne</th><th>Średnio R</th><th>Razem R</th><th>Maks. obsunięcie R</th></tr>")
	najl := -1
	for i, r := range wyniki {
		kl := ""
		if r.prog == cfg.ProgOkazji && r.minRR == cfg.MinRR {
			kl = " class='obs'"
		}
		if r.ucz.Ile >= 10 && (najl < 0 || r.ucz.SrR() > wyniki[najl].ucz.SrR()) {
			najl = i
		}
		fmt.Fprintf(&b, "<tr%s><td>%d</td><td>%.1f</td>%s%s<td>%+.1f</td><td>%.1f</td></tr>", kl, r.prog, r.minRR, komorkaStat(r.ucz), komorkaStat(r.spr), r.cal.SumaR, r.cal.MaksDD)
	}
	b.WriteString("</table></div><p class='mn'>Podświetlony wiersz = obecne ustawienia z config.json.</p>")
	if najl >= 0 {
		r := wyniki[najl]
		ocena := "wynik utrzymał się – ustawienie wygląda na odporne"
		switch {
		case r.spr.Ile < 5:
			ocena = "za mało transakcji w sprawdzianie, żeby to ocenić"
		case r.spr.SrR() <= 0:
			ocena = "na sprawdzianie wynik spadł do zera lub poniżej – to ustawienie jest prawdopodobnie dopasowane do przeszłości, nie zmieniaj na nie"
		case r.spr.SrR() < r.ucz.SrR()/2:
			ocena = "na sprawdzianie wynik wyraźnie słabszy – traktuj ostrożnie"
		}
		fmt.Fprintf(&b, "<div class='ostrz'><b>Najlepszy wariant na uczeniu</b> (min. 10 transakcji): próg %d pkt, zysk/ryzyko ≥ %.1f – uczenie %+.2fR na transakcję (%d), "+
			"sprawdzian %+.2fR (%d). Ocena: %s.</div>", r.prog, r.minRR, r.ucz.SrR(), r.ucz.Ile, r.spr.SrR(), r.spr.Ile, ocena)
	}

	b.WriteString("<h2>Obecne ustawienia – tak jak w karcie decyzji</h2><table><tr><th>Wariant</th><th>Transakcje</th><th>Zyskowne</th><th>Średnio R</th><th>Razem R</th><th>Maks. obsunięcie R</th></tr>")
	wiersz := func(nazwa string, s Statystyka) {
		fmt.Fprintf(&b, "<tr><td>%s</td>%s<td>%+.1f</td><td>%.1f</td></tr>", nazwa, komorkaStat(s), s.SumaR, s.MaksDD)
	}
	sr, _ := statystyka(append([]Pozycja{}, pozReal...))
	wiersz("KUP/SPRZEDAJ rynkowe (bez wymogu H4)", sr)
	sl, _ := statystyka(append([]Pozycja{}, pozLimit...))
	anul, zreal := 0, 0
	for _, p := range pozLimit {
		if p.Anulowana {
			anul++
		} else {
			zreal++
		}
	}
	wiersz(fmt.Sprintf("Zlecenia LIMIT z „CZEKAJ NA STREFĘ” (zrealizowane %d, anulowane %d)", zreal, anul), sl)
	if h4Opis != "" {
		wiersz("KUP/SPRZEDAJ – okres z danymi H4, bez wymogu H4", h4Bez)
		wiersz("KUP/SPRZEDAJ – ten sam okres, tylko z potwierdzeniem H4", h4Z)
	}
	b.WriteString("</table>")
	if h4Opis != "" {
		b.WriteString("<p class='mn'>" + e(h4Opis) + "</p>")
	}

	for _, r := range wyniki {
		if r.prog != cfg.ProgOkazji || r.minRR != cfg.MinRR {
			continue
		}
		b.WriteString("<h2>Pary – obecne progi (tabela wariantów)</h2><table><tr><th>Para</th><th>Transakcje</th><th>Zyskowne</th><th>Średnio R</th><th>Razem R</th></tr>")
		var syms []string
		for s := range r.per {
			syms = append(syms, s)
		}
		sort.Strings(syms)
		for _, s := range syms {
			st := r.per[s]
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%d</td><td>%.0f%%</td><td>%+.2f</td><td>%+.1f</td></tr>", e(strings.TrimSuffix(s, "=X")), st.Ile, st.Skut(), st.SrR(), st.SumaR)
		}
		b.WriteString("</table>")
	}
	b.WriteString("<details class='co'><summary>Co to znaczy?</summary><div>R to wynik jako wielokrotność ryzyka (1R = odległość wejścia od stopu). " +
		"Spread jest odejmowany od każdej transakcji – przy dalekim stopie D1 to zwykle kilka setnych R, przy H4 więcej. " +
		"Luka cenowa przez stop daje stratę większą niż 1R; gdy otwarcie wypada już za stopem, transakcja nie jest otwierana. " +
		"Zlecenie LIMIT realizuje się, gdy cena dotknie poziomu wejścia; jest anulowane po terminie ważności (najbliższa data zmiany) albo gdy korekta zamknie się za poziomem unieważnienia. " +
		"Średni wynik poniżej ok. +0,1R oznacza zwykle brak przewagi. Nie uwzględniono swapów ani poślizgów.</div></details></body></html>")
	kat := cfg.KatalogRaportow
	if !filepath.IsAbs(kat) {
		kat = filepath.Join(baza, kat)
	}
	os.MkdirAll(kat, 0o755)
	plik := filepath.Join(kat, fmt.Sprintf("test_wsteczny_%s_%s.html", iw, teraz.Format("2006-01-02_1504")))
	return plik, os.WriteFile(plik, []byte(b.String()), 0o644)
}

// porównanie decyzji KUP/SPRZEDAJ z wymogiem potwierdzenia H4 i bez (tylko okres z danymi H4)
func testZH4(cfg Konfig, csvDir string, kandReal []kandydat, dane map[string][]Swieca, maks int) (string, Statystyka, Statystyka) {
	if jestH4() || !cfg.PotwierdzenieH4 || len(kandReal) == 0 {
		return "", Statystyka{}, Statystyka{}
	}
	ustawInterwal("H4")
	defer ustawInterwal("D1")
	h4 := map[string][]Swieca{}
	wyk := map[string]*Wykres{}
	for sym := range dane {
		var s []Swieca
		var err error
		if csvDir != "" {
			s, err = wczytajCSV(csvDir, sym+"_H4")
		} else {
			s, _, err = pobierzDane(sym, cfg, "", time.Now())
		}
		if err == nil && len(s) > 200 {
			h4[sym] = s
			wyk[sym] = policzIchimoku(s, cfg.Ichimoku, cfg.ZigzagATROkres)
		}
	}
	var bez, z []kandydat
	var od time.Time
	for _, k := range kandReal {
		s4 := h4[k.sym]
		if s4 == nil {
			continue
		}
		koniecD1 := koniecDnia(k.poz.DataSygnalu)
		j := sort.Search(len(s4), func(i int) bool { return !s4[i].Data.Before(koniecD1) }) - 1
		if j < cfg.Ichimoku.SenkouB+cfg.Ichimoku.Kijun+60 {
			continue
		}
		if od.IsZero() || k.poz.DataSygnalu.Before(od) {
			od = k.poz.DataSygnalu
		}
		bez = append(bez, k)
		wi := wykresDo(wyk[k.sym], j)
		piv, trend := zigzag(wi, cfg.ZigzagATRMnoz, strings.EqualFold(cfg.Pomiar, "Z"))
		h := ocen(k.sym, "", wi, piv, trend, cfg)
		ustawInterwal("D1")
		d1 := Wynik{Symbol: k.sym, Cena: Cena{Kier: k.poz.Kier}, Plan: Plan{Jest: true, Kier: k.poz.Kier, Typ: "wejscie"}}
		pot := potwierdzenieH4(&d1, &h, cfg)
		ustawInterwal("H4")
		if pot.Stan == "potwierdza" {
			z = append(z, k)
		}
	}
	ustawInterwal("D1")
	if len(bez) == 0 {
		return "", Statystyka{}, Statystyka{}
	}
	sb, _ := statystyka(symuluj(bez, dane, maks, true))
	sz, _ := statystyka(symuluj(z, dane, maks, true))
	return fmt.Sprintf("Okres z danymi H4: od %s (dane godzinowe Yahoo sięgają ok. 2 lat). Potwierdzenie H4 sprawdzane jak w skanie: korekta na H4 zakończona i wybicie B w kierunku D1 albo zgodny trend i Ichimoku H4.",
		od.Format("2006-01-02")), sb, sz
}

// zlecenie oczekujące w dzienniku dostaje cele z bieżącego układu fal – z tą samą regułą głębokości
// korekty (Kei, rozdz. 5.7) co karta, żeby Wyniki mierzyły ten sam plan, który pokazuje skaner
func odswiezCele(p *Pozycja, w *Wynik) {
	c := w.Cena
	if c.Uklad != "A-B-C" || c.Kier != p.Kier || c.Cele == nil {
		return
	}
	tp := celePrzed(c.Cele, p.Wejscie, p.SL, p.Kier, &w.IWM)
	if len(tp) == 0 {
		return
	}
	p.TP, p.TPNazwy = nil, nil
	for i, t := range tp {
		if i >= 2 {
			break
		}
		p.TP = append(p.TP, t.Cena)
		p.TPNazwy = append(p.TPNazwy, t.Nazwa)
	}
}
