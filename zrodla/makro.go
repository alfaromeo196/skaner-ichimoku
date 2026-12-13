package main

// Kalendarz makro (5.3): ważne publikacje (NFP, decyzje banków centralnych, inflacja…) z darmowego
// kalendarza Forex Factory. Służy do ostrzeżeń przy sygnałach i do wstrzymania wejścia w trybie
// początkującym, gdy ważna publikacja dla waluty pary wypada w ciągu 24 godzin.

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Wydarzenie struct {
	Tytul      string    `json:"tytul"`
	Waluta     string    `json:"waluta"`
	Waga       string    `json:"waga"` // High / Holiday
	Czas       time.Time `json:"czas"`
	Prognoza   string    `json:"prognoza,omitempty"`
	Poprzednio string    `json:"poprzednio,omitempty"`
}

type pamiecKalendarza struct {
	Pobrano time.Time    `json:"pobrano"`
	Lista   []Wydarzenie `json:"lista"`
}

var (
	kalendarzMakro   []Wydarzenie
	kalendarzZ       string // opis źródła do raportu
	adresyKalendarza = []string{
		"https://nfs.faireconomy.media/ff_calendar_thisweek.json",
		"https://nfs.faireconomy.media/ff_calendar_nextweek.json",
	}
)

// parsowanie pliku Forex Factory; zostają tylko ważne publikacje i święta
func parsujKalendarzFF(body []byte) ([]Wydarzenie, error) {
	var r []struct {
		Title    string `json:"title"`
		Country  string `json:"country"`
		Date     string `json:"date"`
		Impact   string `json:"impact"`
		Forecast string `json:"forecast"`
		Previous string `json:"previous"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	var out []Wydarzenie
	for _, x := range r {
		if x.Impact != "High" && x.Impact != "Holiday" {
			continue
		}
		t, err := time.Parse(time.RFC3339, x.Date)
		if err != nil {
			continue
		}
		out = append(out, Wydarzenie{Tytul: x.Title, Waluta: strings.ToUpper(x.Country), Waga: x.Impact, Czas: t.UTC(), Prognoza: x.Forecast, Poprzednio: x.Previous})
	}
	return out, nil
}

// wczytuje kalendarz: z pamięci (świeży – do 6 h) albo z sieci; przy błędzie sieci – ostatnia zapisana wersja
func wczytajKalendarz(baza string, teraz time.Time) []Wydarzenie {
	plik := filepath.Join(baza, "kalendarz_makro.json")
	var p pamiecKalendarza
	if b, err := os.ReadFile(plik); err == nil {
		json.Unmarshal(b, &p)
	}
	if len(p.Lista) > 0 && teraz.Sub(p.Pobrano) < 6*time.Hour && teraz.Sub(p.Pobrano) > -time.Hour {
		kalendarzMakro, kalendarzZ = p.Lista, "Forex Factory, pobrano "+p.Pobrano.In(strefaPL).Format("02.01 15:04")
		return kalendarzMakro
	}
	var nowe []Wydarzenie
	ok := false
	for i, u := range adresyKalendarza {
		body, err := pobierzURL(u, nil)
		if err != nil {
			if i == 0 {
				log.Printf("Kalendarz makro: %v", err)
			}
			continue
		}
		l, err := parsujKalendarzFF(body)
		if err != nil {
			if i == 0 {
				log.Printf("Kalendarz makro: %v", err)
			}
			continue
		}
		nowe = append(nowe, l...)
		if i == 0 {
			ok = true
		}
	}
	if ok {
		// starsze wpisy z pamięci (np. z początku tygodnia) zostają do porównań – bez duplikatów
		widz := map[string]bool{}
		var lacz []Wydarzenie
		for _, w := range append(nowe, p.Lista...) {
			k := w.Waluta + w.Tytul + w.Czas.Format(time.RFC3339)
			if widz[k] || teraz.Sub(w.Czas) > 8*24*time.Hour {
				continue
			}
			widz[k] = true
			lacz = append(lacz, w)
		}
		sort.Slice(lacz, func(i, j int) bool { return lacz[i].Czas.Before(lacz[j].Czas) })
		p = pamiecKalendarza{Pobrano: teraz, Lista: lacz}
		if b, err := json.MarshalIndent(p, "", " "); err == nil {
			os.WriteFile(plik, b, 0o644)
		}
		kalendarzZ = "Forex Factory, pobrano " + teraz.In(strefaPL).Format("02.01 15:04")
	} else if len(p.Lista) > 0 {
		kalendarzZ = "Forex Factory – brak połączenia, wersja z " + p.Pobrano.In(strefaPL).Format("02.01 15:04")
	} else {
		kalendarzZ = ""
	}
	kalendarzMakro = p.Lista
	log.Printf("Kalendarz makro: %d ważnych publikacji (%s)", len(kalendarzMakro), kalendarzZ)
	return kalendarzMakro
}

// krótkie polskie nazwy najważniejszych publikacji
var nazwyMakro = map[string]string{
	"Non-Farm Employment Change": "NFP – zatrudnienie poza rolnictwem",
	"Federal Funds Rate":         "decyzja Fed o stopach",
	"FOMC Statement":             "komunikat Fed",
	"FOMC Press Conference":      "konferencja Fed",
	"FOMC Meeting Minutes":       "protokół Fed",
	"Main Refinancing Rate":      "decyzja EBC o stopach",
	"ECB Press Conference":       "konferencja EBC",
	"Official Bank Rate":         "decyzja BoE o stopach",
	"BOJ Policy Rate":            "decyzja BoJ o stopach",
	"Overnight Rate":             "decyzja BoC o stopach",
	"Cash Rate":                  "decyzja RBA o stopach",
	"Official Cash Rate":         "decyzja RBNZ o stopach",
	"SNB Policy Rate":            "decyzja SNB o stopach",
	"CPI m/m":                    "inflacja CPI m/m",
	"CPI y/y":                    "inflacja CPI r/r",
	"Core CPI m/m":               "inflacja bazowa CPI m/m",
	"Unemployment Rate":          "stopa bezrobocia",
	"GDP q/q":                    "PKB k/k",
	"Advance GDP q/q":            "PKB k/k (wstępny)",
	"Retail Sales m/m":           "sprzedaż detaliczna",
	"Core Retail Sales m/m":      "sprzedaż detaliczna bazowa",
	"Employment Change":          "zmiana zatrudnienia",
	"ISM Manufacturing PMI":      "ISM przemysł",
	"ISM Services PMI":           "ISM usługi",
	"Bank Holiday":               "święto bankowe",
}

func nazwaMakro(w Wydarzenie) string {
	if n, ok := nazwyMakro[w.Tytul]; ok {
		return n
	}
	return w.Tytul
}

var dniKrotkie = []string{"nd", "pn", "wt", "śr", "cz", "pt", "sb"}

func kiedyMakro(t time.Time) string {
	l := t.In(strefaPL)
	return dniKrotkie[l.Weekday()] + " " + l.Format("02.01 15:04")
}

// ważne publikacje dla walut pary w oknie [od, od+godz]
func wydarzeniaPary(sym string, od time.Time, godz int) []Wydarzenie {
	b, q, ok := walutyPary(sym)
	if !ok {
		return nil
	}
	do := od.Add(time.Duration(godz) * time.Hour)
	var out []Wydarzenie
	for _, w := range kalendarzMakro {
		if (w.Waluta == b || w.Waluta == q) && !w.Czas.Before(od.Add(-30*time.Minute)) && w.Czas.Before(do) {
			out = append(out, w)
		}
	}
	return out
}

// tekst ostrzeżenia, np. „pt 12.12 14:30 NFP – zatrudnienie poza rolnictwem (USD)”; pusty, gdy brak publikacji
func ostrzezenieMakro(sym string, od time.Time, godz int) string {
	var t []string
	for _, w := range wydarzeniaPary(sym, od, godz) {
		t = append(t, fmt.Sprintf("%s %s (%s)", kiedyMakro(w.Czas), nazwaMakro(w), w.Waluta))
		if len(t) == 3 {
			break
		}
	}
	return strings.Join(t, "; ")
}

// lista ważnych publikacji tygodnia do planu
func makroHTML(od, do time.Time) string {
	if kalendarzZ == "" && len(kalendarzMakro) == 0 {
		return ""
	}
	e := html.EscapeString
	var b strings.Builder
	b.WriteString("<h2 id='makro'>Ważne publikacje w tym tygodniu</h2>")
	n := 0
	for _, w := range kalendarzMakro {
		if w.Czas.Before(od) || !w.Czas.Before(do) {
			continue
		}
		if n == 0 {
			b.WriteString("<table class='makro'><tr><th>Kiedy</th><th>Waluta</th><th>Publikacja</th><th>Prognoza</th><th>Poprzednio</th></tr>")
		}
		n++
		kl := ""
		if w.Waga == "Holiday" {
			kl = " class='sw'"
		}
		fmt.Fprintf(&b, "<tr%s><td>%s</td><td><b>%s</b></td><td>%s</td><td>%s</td><td>%s</td></tr>", kl, e(kiedyMakro(w.Czas)), e(w.Waluta), e(nazwaMakro(w)), e(w.Prognoza), e(w.Poprzednio))
	}
	if n == 0 {
		b.WriteString("<p class='mn'>Brak ważnych publikacji dla 8 walut skanera w tym tygodniu.</p>")
	} else {
		b.WriteString("</table>")
	}
	fmt.Fprintf(&b, "<p class='mn'>Godziny w czasie polskim. Źródło: %s. Na 24 godziny przed publikacją dla waluty pary tryb początkującego wstrzymuje wejście, "+
		"a w pozostałych trybach przy sygnale pojawia się ostrzeżenie. Publikacje potrafią przesunąć cenę o kilkadziesiąt pipsów w kilka minut.</p>", e(kalendarzZ))
	return b.String()
}

const stylMakro = `
table.makro td,table.makro th{padding:4px 8px}
table.makro tr.sw td{color:#8a93a0}
.makro-o{color:#a15c00}
`
