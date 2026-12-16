package main

// Rejestr sytuacji do handlu w tygodniu (D1). Każdy skan porównuje bieżące sytuacje z zapisanymi:
// nowa → oznaczenie NOWA i powiadomienie; znikła → „nieaktualna” z powodem; trwająca → „aktywna od…”.

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Sytuacja struct {
	Symbol    string    `json:"symbol"`
	Kier      string    `json:"kierunek"`
	Akcja     string    `json:"akcja"`
	Zlecenie  string    `json:"zlecenie"`
	Cena      float64   `json:"cena"`
	SL        float64   `json:"sl"`
	TP1       float64   `json:"tp1"`
	Od        time.Time `json:"od_swiecy"`  // świeca, po której się pojawiła
	Ost       time.Time `json:"ost_swieca"` // ostatnia świeca, na której była aktualna
	Wykryto   time.Time `json:"wykryto"`
	Stan      string    `json:"stan"` // aktywna / nieaktualna
	Powod     string    `json:"powod,omitempty"`
	Blokada   string    `json:"blokada,omitempty"`
	Rodzaj    string    `json:"rodzaj,omitempty"` // pomysł (tryb początkujący) / sygnał
	Uwaga     string    `json:"uwaga,omitempty"`  // przy sygnale: których warunków pomysłu brakuje
	Makro     string    `json:"makro,omitempty"`  // ważne publikacje dla walut pary w ciągu 48 h
	TP        []float64 `json:"tp,omitempty"`
	TPNazwy   []string  `json:"tp_nazwy,omitempty"`
	Loty      float64   `json:"loty,omitempty"`
	WejscieH4 time.Time `json:"wejscie_h4,omitempty"` // kiedy wysłano „wejdź teraz”
	Skad      string    `json:"skad,omitempty"`       // swieca (pierwszy skan po nowej świecy D1), dzien (zmiana w ciągu dnia), awans (sygnał → pomysł)
	Zrodlo    string    `json:"zrodlo,omitempty"`     // który przebieg wykrył: „chmura, skan H4”…
	Nowa      bool      `json:"-"`
}

type RejestrSytuacji struct {
	Tydzien      string     `json:"tydzien"`
	Lista        []Sytuacja `json:"sytuacje"`
	OstatniaNowa time.Time  `json:"ostatnia_nowa"`
	OstSwieca    time.Time  `json:"ost_swieca_skanu,omitempty"` // najnowsza świeca D1 widziana w poprzednich skanach
	plik         string
}

var (
	trybTla        bool       // skan uruchomiony w tle (Harmonogram Windows) – okienko o nowej sytuacji
	ostatnioNowe   []Sytuacja // nowe sytuacje z ostatniego skanu
	ostatniRejestr *RejestrSytuacji
	ostatnieWyniki []Wynik
)

func wczytajRejestr(baza string) *RejestrSytuacji {
	r := &RejestrSytuacji{plik: filepath.Join(baza, "sytuacje_D1.json")}
	if b, err := os.ReadFile(r.plik); err == nil {
		json.Unmarshal(b, r)
	}
	return r
}

func (r *RejestrSytuacji) zapisz() error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.plik, b, 0o644)
}

// bieżące sytuacje: w trybie początkującym – pomysły; w pełnym – KUP/SPRZEDAJ i zlecenia LIMIT.
// Zwraca też powód, dla którego para w zakresie nie jest dziś sytuacją.
func biezaceSytuacje(wyniki []Wynik, pozycje []Pozycja, cfg Konfig, sily map[string]float64) ([]Sytuacja, map[string]string) {
	var out []Sytuacja
	powody := map[string]string{}
	nowa := func(w *Wynik, blokada string) Sytuacja {
		d := w.Decyzja
		s := Sytuacja{Symbol: w.Symbol, Kier: d.Kier, Akcja: d.Akcja, Zlecenie: d.Zlecenie, Cena: d.Cena, SL: d.SL, Od: w.Data, Ost: w.Data, Stan: "aktywna", Blokada: blokada}
		if len(d.TP) > 0 {
			s.TP1 = d.TP[0].Cena
		}
		for _, t := range d.TP {
			s.TP, s.TPNazwy = append(s.TP, t.Cena), append(s.TPNazwy, t.Nazwa)
		}
		s.Loty = d.Loty
		teraz := time.Now()
		s.Makro = ostrzezenieMakro(w.Symbol, teraz, 48)
		if blokada == "" && cfg.TrybPoczatkujacy {
			if m := ostrzezenieMakro(w.Symbol, teraz, 24); m != "" {
				s.Blokada = "ważna publikacja w ciągu 24 h – " + m
			}
		}
		return s
	}
	if cfg.TrybPoczatkujacy {
		gotowe, blisko, _ := pomyslyTygodnia(wyniki, pozycje, cfg, sily)
		jestPomysl := map[string]bool{}
		for _, p := range gotowe {
			s := nowa(p.w, p.blokada)
			s.Rodzaj = "pomysł"
			out = append(out, s)
			jestPomysl[p.w.Symbol] = true
		}
		for _, p := range blisko {
			powody[p.w.Symbol] = "brakuje: " + strings.Join(p.brakuje, ", ")
		}
		for s := range paryPoczatkujacego(cfg) {
			if _, ok := powody[s]; !ok {
				powody[s] = "nie spełnia warunków pomysłu"
			}
		}
		// pozostałe sygnały D1 ze wszystkich par – osobno, jako „sygnał”
		for i := range wyniki {
			w := &wyniki[i]
			if jestPomysl[w.Symbol] {
				continue
			}
			d := w.Decyzja
			if ((d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ") && d.Poziomy) || zLimitem(d) || czekaNaH4(d) {
				s := nowa(w, "")
				s.Rodzaj = "sygnał"
				if br := ocenPomysl(w, sily).brakuje; len(br) > 0 {
					s.Uwaga = "nie spełnia warunków pomysłu: " + strings.Join(br, ", ")
				}
				out = append(out, s)
			} else if _, ok := powody[w.Symbol]; !ok {
				powody[w.Symbol] = "decyzja zmieniła się na " + d.Akcja
			}
		}
		return out, powody
	}
	for i := range wyniki {
		w := &wyniki[i]
		d := w.Decyzja
		if ((d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ") && d.Poziomy) || zLimitem(d) || czekaNaH4(d) {
			s := nowa(w, "")
			s.Rodzaj = "sygnał"
			out = append(out, s)
		} else {
			powody[w.Symbol] = "decyzja zmieniła się na " + d.Akcja
		}
	}
	return out, powody
}

// porównanie z rejestrem; zwraca nowe sytuacje
func (r *RejestrSytuacji) aktualizuj(biez []Sytuacja, powody map[string]string, tydz tydzien, ost time.Time, teraz time.Time) []Sytuacja {
	klucz := tydz.od.Format("2006-01-02")
	if r.Tydzien != klucz { // nowy tydzień: przenosimy tylko aktywne sytuacje
		var zost []Sytuacja
		for _, s := range r.Lista {
			if s.Stan == "aktywna" {
				zost = append(zost, s)
			}
		}
		r.Lista, r.Tydzien = zost, klucz
	}
	var nowe []Sytuacja
	jest := map[int]bool{}
	// ta sama świeca D1 co w poprzednim skanie → to nie nowa świeca, tylko zmiana w ciągu dnia (H4, cena, publikacje)
	wDniu := !r.OstSwieca.IsZero() && !ost.After(r.OstSwieca)
	if ost.After(r.OstSwieca) {
		r.OstSwieca = ost
	}
	for _, b := range biez {
		znal := -1
		for i, s := range r.Lista {
			if s.Stan == "aktywna" && s.Symbol == b.Symbol && s.Kier == b.Kier {
				znal = i
				break
			}
		}
		if znal >= 0 {
			s := &r.Lista[znal]
			s.Akcja, s.Zlecenie, s.Cena, s.SL, s.TP1, s.Ost, s.Blokada = b.Akcja, b.Zlecenie, b.Cena, b.SL, b.TP1, b.Ost, b.Blokada
			s.TP, s.TPNazwy, s.Loty, s.Makro = b.TP, b.TPNazwy, b.Loty, b.Makro
			if s.Rodzaj == "sygnał" && b.Rodzaj == "pomysł" { // sygnał spełnił wszystkie warunki – powiadamiamy jeszcze raz
				b.Wykryto, b.Nowa, b.Skad, b.Zrodlo = teraz, true, "awans", opisSkanu
				b.Od = s.Od
				nowe = append(nowe, b)
				s.Wykryto = teraz
			}
			s.Rodzaj, s.Uwaga = b.Rodzaj, b.Uwaga
			jest[znal] = true
			continue
		}
		b.Wykryto, b.Nowa, b.Skad, b.Zrodlo = teraz, true, "swieca", opisSkanu
		if wDniu {
			b.Skad = "dzien"
		}
		r.Lista = append(r.Lista, b)
		jest[len(r.Lista)-1] = true
		nowe = append(nowe, b)
	}
	for i := range r.Lista {
		s := &r.Lista[i]
		if s.Stan == "aktywna" && !jest[i] && ost.After(s.Ost) {
			s.Stan, s.Powod = "nieaktualna", powody[s.Symbol]
			if s.Powod == "" {
				s.Powod = "warunki przestały być spełnione"
			}
		}
	}
	if len(nowe) > 0 {
		r.OstatniaNowa = teraz
	}
	return nowe
}

// nagłówek powiadomienia, np. „Nowy pomysł D1”
func tytulSytuacji(s Sytuacja) string {
	r := "sygnał"
	if s.Rodzaj == "pomysł" {
		r = "pomysł"
	}
	switch s.Skad {
	case "dzien":
		return strings.ToUpper(r[:1]) + r[1:] + " D1 – zmiana w ciągu dnia"
	case "awans":
		return "Pomysł D1 – sygnał spełnił wszystkie warunki"
	}
	return "Nowy " + r + " D1"
}

var dniPL = []string{"nd", "pn", "wt", "śr", "cz", "pt", "sb"}

func dataPL(t time.Time) string { return dniPL[t.Weekday()] + " " + t.Format("02.01") }

// linijkaCzasu – na której świecy D1 oparty jest sygnał, kiedy i który przebieg go wykrył, i dlaczego o tej porze.
func linijkaCzasu(s Sytuacja) string { return linijkaCzasuP(s, true) }

func linijkaCzasuP(s Sytuacja, pelna bool) string {
	t := ""
	if !s.Od.IsZero() {
		t = "📅 Świeca D1 z " + dataPL(s.Od.UTC()) + " (zamknięta 23:00)"
	}
	if !s.Wykryto.IsZero() {
		w := s.Wykryto.In(strefaPL)
		t += " · wykryto " + dataPL(w) + " " + w.Format("15:04")
		if s.Zrodlo != "" {
			t += " (" + s.Zrodlo + ")"
		}
	}
	if !pelna {
		return t
	}
	switch s.Skad {
	case "dzien":
		t += "\n↻ To nie nowa świeca D1 – ta sama świeca była już liczona wcześniej. Decyzja zmieniła się w ciągu dnia: skan sprawdza też wykres 4h, bieżącą cenę wobec strefy wejścia i blokadę przed publikacjami."
	case "awans":
		t += "\n⬆ Wcześniejszy sygnał spełnia teraz wszystkie warunki pomysłu (m.in. potwierdzenie 4h)."
	case "swieca":
		t += "\nPierwszy skan po zamknięciu tej świecy D1."
	}
	return t
}

func opisSytuacji(s Sytuacja) string {
	t := fmt.Sprintf("%s %s", strings.TrimSuffix(s.Symbol, "=X"), akcjaKier(s.Kier))
	if strings.Contains(s.Zlecenie, "LIMIT") {
		t += fmt.Sprintf(" – %s %s", s.Zlecenie, f5(s.Cena))
	} else if s.Akcja == "CZEKAJ NA H4" {
		t += fmt.Sprintf(" – czeka na potwierdzenie H4 (zamknięcie D1 %s)", f5(s.Cena))
	} else {
		t += " – przy otwarciu"
	}
	t += fmt.Sprintf(", SL %s", f5(s.SL))
	if s.TP1 != 0 {
		t += fmt.Sprintf(", TP1 %s", f5(s.TP1))
	}
	return t
}

func sytuacjeHTML(r *RejestrSytuacji, tydz tydzien, ost time.Time) string {
	var b strings.Builder
	e := html.EscapeString
	l := append([]Sytuacja{}, r.Lista...)
	sort.SliceStable(l, func(i, j int) bool {
		if (l[i].Stan == "aktywna") != (l[j].Stan == "aktywna") {
			return l[i].Stan == "aktywna"
		}
		return l[i].Wykryto.After(l[j].Wykryto)
	})
	for i := range l { // „nowa” = pojawiła się po ostatniej świecy (także przy ponownym skanie tego samego dnia)
		l[i].Nowa = l[i].Stan == "aktywna" && !l[i].Od.Before(ost)
	}
	var nowe []string
	for _, s := range l {
		if s.Nowa {
			n := opisSytuacji(s)
			if s.Rodzaj != "" {
				n = s.Rodzaj + ": " + n
			}
			nowe = append(nowe, n)
		}
	}
	b.WriteString("<div class='syt'>")
	if len(nowe) > 0 {
		b.WriteString("<div class='syt-nowa'><b>🆕 Nowa sytuacja do handlu (D1):</b><ul>")
		for _, n := range nowe {
			b.WriteString("<li>" + e(n) + "</li>")
		}
		b.WriteString("</ul>Szczegóły i lista warunków – niżej, przy parze.</div>")
	}
	fmt.Fprintf(&b, "<h2 id='sytuacje'>Sytuacje do handlu w tym tygodniu <small>(%s)</small></h2>", tydz.opis())
	if len(l) == 0 {
		b.WriteString("<p class='mn'>Od początku tygodnia nie pojawiła się żadna sytuacja do handlu. Skaner sprawdza to po każdej świecy dziennej i da znać, gdy coś się pojawi.</p></div>")
		return b.String()
	}
	b.WriteString("<table class='syt-t'><tr><th>Para</th><th>Rodzaj</th><th>Co</th><th>Pojawiła się</th><th>Stan</th></tr>")
	for _, s := range l {
		kl, stan := "", ""
		switch {
		case s.Nowa:
			kl, stan = " class='nowa'", "<b>NOWA</b> – po świecy z "+s.Od.Format("02.01")
		case s.Stan == "aktywna":
			kl, stan = " class='akt'", "aktualna"
		default:
			kl, stan = " class='nieakt'", "nieaktualna od "+dodajSwiece(s.Ost, 1).Format("02.01")+" – "+e(s.Powod)
		}
		if s.Blokada != "" && s.Stan == "aktywna" {
			stan += "<br><small>teraz nie wchodź: " + e(s.Blokada) + "</small>"
		}
		if s.Uwaga != "" && s.Stan == "aktywna" {
			stan += "<br><small>" + e(s.Uwaga) + "</small>"
		}
		if s.Makro != "" && s.Stan == "aktywna" && !strings.Contains(s.Blokada, s.Makro) {
			stan += "<br><small class='makro-o'>⚠ publikacja: " + e(s.Makro) + "</small>"
		}
		rz := "<span class='rz-s'>sygnał</span>"
		if s.Rodzaj == "pomysł" {
			rz = "<span class='rz-p'>pomysł</span>"
		}
		fmt.Fprintf(&b, "<tr%s><td><b>%s</b></td><td>%s</td><td>%s</td><td>%s %s</td><td>%s</td></tr>", kl, e(strings.TrimSuffix(s.Symbol, "=X")), rz,
			e(strings.TrimPrefix(opisSytuacji(s), strings.TrimSuffix(s.Symbol, "=X")+" ")), dniTyg[s.Od.Weekday()], s.Od.Format("02.01"), stan)
	}
	b.WriteString("</table><details class='co'><summary>Co to znaczy?</summary><div>Skaner zapamiętuje każdą sytuację do handlu z tego tygodnia (plik sytuacje_D1.json). " +
		"<b>NOWA</b> – pojawiła się po ostatniej świecy dziennej. <b>Aktualna</b> – nadal spełnia warunki (poziomy są odświeżane codziennie). " +
		"<b>Pomysł</b> – spełnia wszystkie warunki dla początkującego (trend, korekta, 4h, siła walut, ryzyko). " +
		"<b>Sygnał</b> – skaner daje KUP/SPRZEDAJ na D1, ale nie wszystkie warunki pomysłu są spełnione (brakujące są wypisane) – większe ryzyko, raczej dla bardziej doświadczonych. " +
		"<b>Nieaktualna</b> – warunki przestały być spełnione; podany jest powód. Jeśli już otworzyłeś taką pozycję, prowadź ją według stopu i celów – " +
		"„nieaktualna” znaczy tylko, że nie należy już wchodzić.<br>Żeby nie przegapić sytuacji w środku tygodnia, skan musi odbywać się codziennie: " +
		"zadanie D1 w Harmonogramie Windows (Ustawienia → Dodaj zadanie D1) albo wersja internetowa na GitHub.</div></details></div>")
	return b.String()
}

const stylSyt = `
.syt-nowa{background:#e6f4ec;border:2px solid #1f8a5b;border-radius:12px;padding:10px 16px;margin:14px 0;font-size:15px}
.syt-nowa ul{margin:6px 0}
.syt h2 small{font-weight:400;color:#5d6675;font-size:14px}
table.syt-t tr.nowa td{background:#e6f4ec}
table.syt-t tr.nieakt td{color:#8a93a0}
.rz-p,.rz-s{display:inline-block;border-radius:6px;padding:1px 7px;font-size:12px;font-weight:600}
.rz-p{background:#1f8a5b;color:#fff}.rz-s{background:#e3e7ee;color:#2b3340}
`

// sygnał D1 z poziomami, który czeka tylko na potwierdzenie z H4 – trafia do rejestru,
// żeby skan H4 mógł wysłać „WEJDŹ TERAZ”, a plan tygodnia go pokazywał
func czekaNaH4(d Decyzja) bool {
	return d.Akcja == "CZEKAJ NA H4" && d.Poziomy
}
