package main

// Tryb początkujący (4.4): najwyżej 2 „pomysły na ten tydzień” z 4 par, tylko gdy spełnione są
// wszystkie ważne warunki; kwoty w złotówkach; ostrożne limity ryzyka; proste słowa.

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	poczMaksRyzykoProc = 0.5 // ryzyko na transakcję w trybie początkującym (najwyżej)
	poczMaksPozycji    = 2   // najwięcej otwartych pozycji naraz
	poczMaksPomyslow   = 2
)

var domyslnePary = []string{"EURUSD=X", "GBPUSD=X", "USDJPY=X", "AUDUSD=X"}

func paryPoczatkujacego(cfg Konfig) map[string]bool {
	l := cfg.ParyPoczatkujacy
	if len(l) == 0 {
		l = domyslnePary
	}
	m := map[string]bool{}
	for _, s := range l {
		s = strings.ToUpper(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		if !strings.HasSuffix(s, "=X") {
			s += "=X"
		}
		m[s] = true
	}
	return m
}

// ryzyko w trybie początkującym: ustawione, ale nie więcej niż 0,5%
func ryzykoPocz(cfg Konfig) float64 { return math.Min(cfg.RyzykoProc, poczMaksRyzykoProc) }

type pomysl struct {
	w         *Wynik
	scen      Scenariusz
	blokada   string // powód, dla którego nie wolno go teraz zagrać (limity)
	brakuje   []string
	gotowy    bool
	kolejnosc float64
}

func zl(v float64, cfg Konfig) string {
	return fmt.Sprintf("%.0f %s", math.Round(v), cfg.WalutaKonta)
}

// ocena pary: czy to pełny pomysł i czego brakuje
func ocenPomysl(w *Wynik, sily map[string]float64) pomysl {
	p := pomysl{w: w}
	d := w.Decyzja
	rynek := (d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ") && d.Poziomy
	limit := zLimitem(d)
	if s, ok := scenDlaDecyzji(w); ok {
		p.scen = s
	}
	if !rynek && !limit {
		p.brakuje = append(p.brakuje, "brak sygnału wejścia")
	}
	if w.H4.Jest && w.H4.Stan != "potwierdza" {
		p.brakuje = append(p.brakuje, "wykres 4h nie potwierdza")
	}
	if r, ok := roznicaSil(w.Symbol, d.Kier, sily); ok && r < -1 { // wyraźnie przeciw, nie „prawie zero”
		p.brakuje = append(p.brakuje, "siła walut przeciw")
	}
	if w.Fale.Sandan {
		p.brakuje = append(p.brakuje, "trend dojrzały (3 fale N)")
	}
	if w.IWM.Warunki.Pewna {
		p.brakuje = append(p.brakuje, "fala N wygląda na zakończoną")
	}
	if w.IWM.Box.polozenie(w.Zamkniecie, d.Kier) == 0 && w.IWM.Box.Jest {
		p.brakuje = append(p.brakuje, "cena w konsolidacji (Box Range)")
	}
	if (rynek || limit) && (len(d.TP) == 0 || d.TP[0].RR < 1.5) {
		p.brakuje = append(p.brakuje, "za mały zysk w stosunku do ryzyka")
	}
	if p.scen.Wszystkie > 0 && p.scen.Udzial() < 0.75 {
		p.brakuje = append(p.brakuje, fmt.Sprintf("lista kontrolna %d/%d", p.scen.Spelnione, p.scen.Wszystkie))
	}
	if (rynek || limit) && d.Loty <= 0 {
		p.brakuje = append(p.brakuje, "stop za daleko przy tym kapitale (wymagana pozycja mniejsza niż minimalny lot)")
	}
	p.gotowy = len(p.brakuje) == 0
	p.kolejnosc = p.scen.Udzial()*10 + float64(w.Punkty)/13
	return p
}

func pomyslyTygodnia(wyniki []Wynik, pozycje []Pozycja, cfg Konfig, sily map[string]float64) (gotowe, blisko []pomysl, otwarte int) {
	pary := paryPoczatkujacego(cfg)
	// zajęte waluty i liczba otwartych pozycji
	zajete := map[string]string{}
	dzis := map[string]time.Time{}
	for i := range wyniki {
		dzis[wyniki[i].Symbol] = wyniki[i].Data
	}
	for _, p := range pozycje {
		if !p.Otwarta || p.Oczekuje {
			continue
		}
		if d, ok := dzis[p.Symbol]; ok && !p.DataSygnalu.Before(d) {
			continue // pozycja zapisana z dzisiejszego sygnału – to ten sam pomysł, nie osobna transakcja
		}
		otwarte++
		b, q, ok := walutyPary(p.Symbol)
		if ok {
			if p.Kier == "spadek" {
				b, q = q, b
			}
			zajete[b+"+"] = strings.TrimSuffix(p.Symbol, "=X")
			zajete[q+"-"] = strings.TrimSuffix(p.Symbol, "=X")
		}
	}
	var kand []pomysl
	for i := range wyniki {
		w := &wyniki[i]
		if !pary[w.Symbol] {
			continue
		}
		kand = append(kand, ocenPomysl(w, sily))
	}
	sort.SliceStable(kand, func(i, j int) bool { return kand[i].kolejnosc > kand[j].kolejnosc })
	for _, p := range kand {
		if !p.gotowy {
			if p.w.Decyzja.Akcja != "NIC" || p.scen.Udzial() >= 0.5 {
				blisko = append(blisko, p)
			}
			continue
		}
		b, q, _ := walutyPary(p.w.Symbol)
		if p.w.Decyzja.Kier == "spadek" {
			b, q = q, b
		}
		switch {
		case otwarte+len(gotowe) >= poczMaksPozycji:
			p.blokada = fmt.Sprintf("masz już %d otwarte pozycje – najpierw zamknij którąś", otwarte+len(gotowe))
		case zajete[b+"+"] != "" || zajete[q+"-"] != "":
			inna := zajete[b+"+"]
			if inna == "" {
				inna = zajete[q+"-"]
			}
			p.blokada = "ta sama waluta w tę samą stronę co otwarta pozycja " + inna
		}
		if len(gotowe) < poczMaksPomyslow {
			gotowe = append(gotowe, p)
			if p.blokada == "" {
				zajete[b+"+"], zajete[q+"-"] = strings.TrimSuffix(p.w.Symbol, "=X"), strings.TrimSuffix(p.w.Symbol, "=X")
			}
		}
	}
	return
}

func dlaczego(w *Wynik) string {
	var cz []string
	switch w.Fale.Kierunek {
	case "wzrost":
		cz = append(cz, "trend wzrostowy (każdy szczyt i dołek wyżej od poprzedniego)")
	case "spadek":
		cz = append(cz, "trend spadkowy (każdy szczyt i dołek niżej od poprzedniego)")
	}
	switch {
	case w.Cena.Uklad == "A-B-C" && w.Cena.WybicieB:
		cz = append(cz, "korekta się skończyła, a cena przebiła poprzedni szczyt/dołek B")
	case w.Cena.Uklad == "A-B-C":
		cz = append(cz, "korekta się skończyła (punkt C)")
	case w.Plan.Typ == "po korekcie" || w.Plan.Typ == "czekaj":
		cz = append(cz, "trwa korekta – wejście przy jej końcu, w strefie")
	}
	if w.H4.Jest && w.H4.Stan == "potwierdza" {
		cz = append(cz, "wykres 4h to potwierdza")
	}
	return strings.Join(cz, ", ")
}

func kartaPomyslu(p pomysl, cfg Konfig, nast time.Time) string {
	var b strings.Builder
	e := html.EscapeString
	w := p.w
	d := w.Decyzja
	kup := d.Kier != "spadek"
	akcja := map[bool]string{true: "KUP", false: "SPRZEDAJ"}[kup]
	kl := map[bool]string{true: "kup", false: "sprz"}[kup]
	rynek := d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ"
	fmt.Fprintf(&b, "<div class='pm %s'><h3>%s <span class='ak %s'>%s</span></h3>", kl, e(para(w)), kl, akcja)
	if p.blokada != "" {
		fmt.Fprintf(&b, "<p class='pm-blok'><b>Teraz nie wchodź:</b> %s. Pomysł zostaje do obserwacji.</p>", e(p.blokada))
	}
	fmt.Fprintf(&b, "<p><b>Dlaczego:</b> %s.</p>", e(dlaczego(w)))
	// kwoty
	strata := d.RyzykoRzecz
	zysk := 0.0
	if len(d.TP) > 0 {
		zysk = strata * d.TP[0].RR
	}
	fmt.Fprintf(&b, "<div class='pm-kw'><div><span>Jeśli zadziała stop</span><b class='minus'>−%s</b></div><div><span>Przy pierwszym celu</span><b class='plus'>+%s</b></div>"+
		"<div><span>Wielkość pozycji</span><b>%.2f lota</b></div></div>", zl(strata, cfg), zl(zysk, cfg), d.Loty)
	// kroki
	b.WriteString("<p><b>Jak to zrobić u brokera:</b></p><ol class='pm-kroki'>")
	if rynek {
		fmt.Fprintf(&b, "<li>Przy otwarciu (%s %s) otwórz pozycję <b>%s %s, %.2f lota</b>.</li>", dniTyg[nast.Weekday()], nast.Format("02.01"), akcja, e(para(w)), d.Loty)
	} else {
		fmt.Fprintf(&b, "<li>Ustaw zlecenie oczekujące <b>%s %s %s, %.2f lota</b>. Ważne do %s – jeśli do tego dnia się nie zrealizuje, usuń je.</li>",
			e(d.Zlecenie), e(para(w)), f5(d.Cena), d.Loty, e(d.WazneDo))
	}
	fmt.Fprintf(&b, "<li>Od razu ustaw <b>Stop Loss %s</b>. Nigdy go nie przesuwaj dalej od ceny.</li>", f5(d.SL))
	if len(d.TP) > 0 {
		if d.Loty >= 2*cfg.MinLot {
			fmt.Fprintf(&b, "<li>Na <b>%s</b> zamknij połowę pozycji i przesuń stop na cenę wejścia – reszta jest wtedy bez ryzyka.</li>", f5(d.TP[0].Cena))
			if len(d.TP) > 1 {
				fmt.Fprintf(&b, "<li>Resztę zamknij na <b>%s</b> albo gdy zadziała stop na wejściu.</li>", f5(d.TP[1].Cena))
			}
		} else {
			fmt.Fprintf(&b, "<li>Ustaw <b>Take Profit %s</b> (przy %.2f lota nie da się zamknąć połowy).</li>", f5(d.TP[0].Cena), d.Loty)
		}
	}
	b.WriteString("</ol>")
	// co może pójść źle
	zle := fmt.Sprintf("Jeśli cena dojdzie do stopu %s – tracisz ok. %s i pomysł się kończy. To normalne: nawet dobre pomysły czasem nie wychodzą.", f5(d.SL), zl(strata, cfg))
	if w.wyk != nil {
		n := len(w.wyk.S) - 1
		g, dl := math.Max(w.wyk.SpanA[n], w.wyk.SpanB[n]), math.Min(w.wyk.SpanA[n], w.wyk.SpanB[n])
		kr := map[bool]float64{true: dl, false: g}[kup]
		strona := map[bool]string{true: "poniżej", false: "powyżej"}[kup]
		if (kup && w.Zamkniecie > kr) || (!kup && w.Zamkniecie < kr) {
			zle += fmt.Sprintf(" Jeśli wcześniej świeca dzienna zamknie się %s chmury (%s) – trend się odwraca, zamknij pozycję bez czekania na stop.", strona, f5(kr))
		}
	}
	fmt.Fprintf(&b, "<p><b>Co może pójść źle:</b> %s</p>", e(zle))
	// kiedy sprawdzić
	if z := pytanieKiedy(w); z.Glowna != "brak bliskiej daty" {
		fmt.Fprintf(&b, "<p><b>Kiedy sprawdzić:</b> %s – dzień zmiany, w którym ruch może się odwrócić albo przyspieszyć.</p>", e(z.Glowna))
	}
	b.WriteString("<details class='scen'><summary>Wykres i pełna lista warunków</summary>")
	if p.scen.Wszystkie > 0 {
		b.WriteString(szczegolyListy(*w, p.scen))
	} else if w.SVG != "" {
		b.WriteString(w.SVG)
	}
	b.WriteString("</details></div>")
	return b.String()
}

func ostrzezeniaTygodnia(nast time.Time) []string {
	var o []string
	t1, _ := tygodnieOd(nast)
	for d := t1.od; !d.After(t1.do); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Friday && d.Day() <= 7 {
			o = append(o, fmt.Sprintf("W piątek %s są zwykle publikowane dane z rynku pracy USA (NFP) – duże i szybkie ruchy, szczególnie na parach z USD. Sprawdź kalendarz ekonomiczny.", d.Format("02.01")))
		}
		if (d.Month() == time.December && d.Day() >= 20) || (d.Month() == time.January && d.Day() <= 2) {
			o = append(o, "Okres świąteczny – mało handlu, ceny potrafią skakać, a w niektóre dni nie ma notowań. Lepiej nie otwierać nowych pozycji.")
			break
		}
	}
	o = append(o, "Pozycja otwarta przez weekend może w poniedziałek otworzyć się z luką – czasem za stopem, ze stratą większą niż zakładana.")
	o = append(o, "Przed każdym wejściem zajrzyj do kalendarza ekonomicznego (decyzje banków centralnych, inflacja, NFP).")
	return o
}

func poczatkujacyHTML(wyniki []Wynik, pozycje []Pozycja, cfg Konfig, sily map[string]float64) string {
	if len(wyniki) == 0 {
		return ""
	}
	var b strings.Builder
	e := html.EscapeString
	ost := wyniki[0].Data
	for _, w := range wyniki {
		if w.Data.After(ost) {
			ost = w.Data
		}
	}
	nast := dodajSwiece(ost, 1)
	gotowe, blisko, otwarte := pomyslyTygodnia(wyniki, pozycje, cfg, sily)
	var nazwy []string
	for s := range paryPoczatkujacego(cfg) {
		nazwy = append(nazwy, strings.TrimSuffix(s, "=X"))
	}
	sort.Strings(nazwy)
	b.WriteString("<div class='pocz-widok'><h2 id='pomysl'>Pomysł na ten tydzień</h2>")
	fmt.Fprintf(&b, "<p class='mn'>Tryb początkujący: tylko pary %s, najwyżej %d pomysły, i tylko gdy spełnione są wszystkie ważne warunki. "+
		"Ryzyko %.1f%% kapitału na transakcję (%s), najwyżej %d otwarte pozycje.</p>",
		e(strings.Join(nazwy, ", ")), poczMaksPomyslow, ryzykoPocz(cfg), zl(cfg.Kapital*ryzykoPocz(cfg)/100, cfg), poczMaksPozycji)
	if len(gotowe) == 0 {
		b.WriteString("<div class='pm pusty'><h3>W tym tygodniu brak pomysłu</h3><p>Żadna z Twoich par nie spełnia wszystkich warunków. " +
			"To normalne i dobre – czekanie też jest decyzją. Większość strat początkujących bierze się z wchodzenia „na siłę”.</p>")
		if len(blisko) > 0 {
			p := blisko[0]
			fmt.Fprintf(&b, "<p><b>Najbliżej:</b> %s – brakuje: %s.</p>", e(para(p.w)), e(strings.Join(p.brakuje, ", ")))
		}
		b.WriteString("</div>")
	}
	for _, p := range gotowe {
		b.WriteString(kartaPomyslu(p, cfg, nast))
	}
	// otwarte pozycje prostymi słowami
	if otwarte > 0 {
		b.WriteString("<h3>Sygnały skanera w toku</h3><p class='mn'>Z dziennika skanera – to sygnały metody, nie Twoje transakcje. Jeśli któryś zagrałeś, tak go prowadź.</p><ul class='pl'>")
		for _, p := range pozycje {
			if !p.Otwarta || p.Oczekuje {
				continue
			}
			co := "trzymaj – stop i cel bez zmian"
			if len(p.Rady) > 0 {
				co = p.Rady[0]
			}
			fmt.Fprintf(&b, "<li><b>%s</b> %s od %s – stop %s. <small>%s</small></li>", e(strings.TrimSuffix(p.Symbol, "=X")), e(akcjaKier(p.Kier)), f5(p.Wejscie), f5(p.SL), e(co))
		}
		b.WriteString("</ul>")
	}
	// pary do obserwacji
	b.WriteString("<h3>Twoje pary</h3><div class='pm-pary'>")
	pary := paryPoczatkujacego(cfg)
	for i := range wyniki {
		w := &wyniki[i]
		if !pary[w.Symbol] {
			continue
		}
		k, kd, dk := pytanieKierunek(w), pytanieKiedy(w), pytanieDokad(w)
		fmt.Fprintf(&b, "<div><b>%s</b> <span>%s</span><small>dzień zmiany: %s · cel: %s</small></div>", e(para(w)), e(k.Glowna), e(kd.Glowna), e(dk.Glowna))
	}
	b.WriteString("</div>")
	b.WriteString("<div class='ostrz'><b>Pamiętaj w tym tygodniu:</b><ul>")
	for _, o := range ostrzezeniaTygodnia(nast) {
		b.WriteString("<li>" + e(o) + "</li>")
	}
	b.WriteString("</ul>Najpierw ćwicz na rachunku demo. To narzędzie do nauki metody, nie porada inwestycyjna.</div>")
	b.WriteString("<details class='co'><summary>Jak wybierany jest pomysł?</summary><div>Para musi mieć sygnał wejścia (od razu albo zleceniem oczekującym) " +
		"i spełniać wszystkie te warunki: wykres 4h potwierdza kierunek, siła walut nie jest przeciw, trend nie jest dojrzały (brak 3 fal N), fala nie wygląda na zakończoną, " +
		"pierwszy cel jest co najmniej 1,5 raza dalej niż stop, lista kontrolna scenariusza spełniona w co najmniej 3/4. " +
		"Dodatkowo: najwyżej 2 otwarte pozycje naraz i bez dwóch pozycji w tę samą stronę na tej samej walucie. " +
		"Pełną analizę wszystkich 13 par zobaczysz po kliknięciu „Prosty” albo „Pełny” w przełączniku widoku.</div></details></div>")
	return b.String()
}

const stylPocz = `
.pocz-widok h2{margin-top:18px}
.pm{border:1px solid #dfe3e8;border-left:6px solid #2f6fd6;border-radius:12px;background:#fff;padding:6px 18px 12px;margin:12px 0}
.pm.kup{border-left-color:#1f8a5b}.pm.sprz{border-left-color:#c9392f}.pm.pusty{border-left-color:#c9ced6}
.pm h3{font-size:22px;margin:10px 0 6px}
.pm-blok{background:#fff4e0;border-radius:8px;padding:8px 12px}
.pm-kw{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;margin:10px 0}
.pm-kw div{background:#f5f7fa;border-radius:10px;padding:8px 12px;display:grid}
.pm-kw span{font-size:12.5px;color:#5d6675}.pm-kw b{font-size:22px}
.pm-kw .minus{color:#c9392f}.pm-kw .plus{color:#1f8a5b}
.pm-kroki li{margin:4px 0}
.pm-pary{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:10px}
.pm-pary div{background:#fff;border:1px solid #e1e4e9;border-radius:10px;padding:8px 12px;display:grid}
.pm-pary span{font-size:18px}.pm-pary small{color:#5d6675}
body.pocz .zaaw-widok,body.pocz .pelne{display:none}
@media(max-width:700px){.pm-kw{grid-template-columns:1fr}}
`
