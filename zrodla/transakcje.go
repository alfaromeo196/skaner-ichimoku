package main

// 5.3 – handel z Telegrama:
//  1) „Wejdź teraz”: jedna wiadomość z gotowym zleceniem, gdy sytuacja D1 dostaje potwierdzenie z H4,
//  2) komendy /wszedlem, /wyszedlem, /stop, /pozycje – zapis Twoich transakcji,
//  3) prowadzenie pozycji: TP1 (połowa + stop na wejście), stop, TP2, dzień zmiany, zamknięcie za chmurą, limit czasu.
// Wszystko działa w wersji internetowej (GitHub). Stan w pliku moje_pozycje.json.

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Transakcja struct {
	ID           string          `json:"id"`
	Symbol       string          `json:"symbol"`
	Kier         string          `json:"kierunek"`
	Rodzaj       string          `json:"rodzaj"` // pomysł / sygnał / własna
	Wejscie      float64         `json:"wejscie"`
	SLStart      float64         `json:"sl_start"`
	SL           float64         `json:"sl"`
	TP           []float64       `json:"tp"`
	TPNazwy      []string        `json:"tp_nazwy"`
	Loty         float64         `json:"loty"`
	DataWejscia  time.Time       `json:"data_wejscia"`
	Otwarta      bool            `json:"otwarta"`
	TP1          bool            `json:"tp1"`
	RTP1         float64         `json:"r_tp1,omitempty"`
	Wynik        string          `json:"wynik,omitempty"`
	CenaZamk     float64         `json:"cena_zamkniecia,omitempty"`
	DataZamk     time.Time       `json:"data_zamkniecia,omitempty"`
	R            float64         `json:"r"`
	Sprawdzono   time.Time       `json:"sprawdzono"`
	Przypomniano map[string]bool `json:"przypomniano,omitempty"`
}

type MojeTransakcje struct {
	Offset int64        `json:"telegram_offset"`
	Lista  []Transakcja `json:"transakcje"`
	plik   string
}

func wczytajTransakcje(baza string) *MojeTransakcje {
	m := &MojeTransakcje{plik: filepath.Join(baza, "moje_pozycje.json")}
	if b, err := os.ReadFile(m.plik); err == nil {
		json.Unmarshal(b, m)
	}
	return m
}

func (m *MojeTransakcje) zapisz() error {
	b, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.plik, b, 0o644)
}

func (m *MojeTransakcje) otwarta(sym string) *Transakcja {
	for i := range m.Lista {
		if m.Lista[i].Otwarta && m.Lista[i].Symbol == sym {
			return &m.Lista[i]
		}
	}
	return nil
}

func paraS(sym string) string { return strings.TrimSuffix(sym, "=X") }

// wynik w R przy cenie c (dodatni = zysk)
func (t *Transakcja) rPrzy(c float64) float64 {
	ryz := math.Abs(t.Wejscie - t.SLStart)
	if ryz == 0 {
		return 0
	}
	return (c - t.Wejscie) * znakKier(t.Kier) / ryz
}

// zamknięcie: po TP1 połowa jest już zrealizowana
func (t *Transakcja) zamknij(c float64, kiedy time.Time, wynik string) {
	r := t.rPrzy(c)
	if t.TP1 {
		r = 0.5*t.RTP1 + 0.5*r
	}
	t.Otwarta, t.CenaZamk, t.DataZamk, t.Wynik, t.R = false, c, kiedy, wynik, math.Round(r*100)/100
}

// ----------------------------------------------------------------------------- 1. „Wejdź teraz”

func tekstZlecenia(w *Wynik, cfg Konfig) string {
	d := w.Decyzja
	z := "rynkowe – przy najbliższej cenie"
	if strings.Contains(d.Zlecenie, "LIMIT") || strings.Contains(d.Zlecenie, "STOP") {
		z = html_(d.Zlecenie) + " " + f5(d.Cena)
	}
	t := fmt.Sprintf("Zlecenie: <b>%s</b> %s\nStop: <b>%s</b>", map[string]string{"wzrost": "BUY", "spadek": "SELL"}[d.Kier], z, f5(d.SL))
	if d.SLPips > 0 {
		t += fmt.Sprintf(" (%.0f pips)", d.SLPips)
	}
	for i, tp := range d.TP {
		if i == 2 {
			break
		}
		t += fmt.Sprintf(" · TP%d <b>%s</b> (%s)", i+1, f5(tp.Cena), html_(tp.Nazwa))
	}
	if d.Loty > 0 {
		t += fmt.Sprintf("\nWielkość: <b>%.2f lota</b>", d.Loty)
		if d.RyzykoRzecz > 0 {
			t += fmt.Sprintf(" · ryzyko %.0f %s", d.RyzykoRzecz, cfg.WalutaKonta)
		}
	} else if d.LotyOpis != "" {
		t += "\nWielkość: " + html_(d.LotyOpis)
	}
	return t
}

func komunikatWejscia(s *Sytuacja, w *Wynik, cfg Konfig, nowa bool) string {
	naglowek := "✅ <b>WEJDŹ TERAZ</b>"
	if nowa {
		naglowek = "✅ <b>" + html_(tytulSytuacji(*s)) + " – WEJDŹ TERAZ</b>"
	}
	t := fmt.Sprintf("%s · %s <b>%s</b>\nD1 %s, H4 potwierdza: %s\n%s\n%s",
		naglowek, html_(paraS(s.Symbol)), html_(akcjaKier(s.Kier)), html_(s.Rodzaj), html_(w.H4.Opis), html_(linijkaCzasuP(*s, false)), tekstZlecenia(w, cfg))
	if s.Uwaga != "" {
		t += "\n<i>" + html_(s.Uwaga) + "</i>"
	}
	if mk := ostrzezenieMakro(s.Symbol, time.Now(), 48); mk != "" {
		t += "\n⚠ Publikacja: " + html_(mk)
	}
	t += fmt.Sprintf("\nPo wejściu odpisz: <code>/wszedlem %s</code>", paraS(s.Symbol))
	return t
}

func komunikatNowej(s *Sytuacja, w *Wynik, cfg Konfig) string {
	ikona := "🆕"
	if s.Skad == "dzien" {
		ikona = "↻"
	}
	t := fmt.Sprintf("%s <b>%s</b> · %s <b>%s</b>\n%s\n%s", ikona, html_(tytulSytuacji(*s)), html_(paraS(s.Symbol)), html_(akcjaKier(s.Kier)), html_(linijkaCzasu(*s)), tekstZlecenia(w, cfg))
	if s.Blokada != "" {
		t += "\n⛔ Teraz nie wchodź: " + html_(s.Blokada)
	} else {
		t += "\nH4 jeszcze nie potwierdza – dam znać, gdy będzie wejście."
	}
	if s.Uwaga != "" {
		t += "\n<i>" + html_(s.Uwaga) + "</i>"
	}
	if s.Makro != "" && !strings.Contains(s.Blokada, s.Makro) {
		t += "\n⚠ Publikacja: " + html_(s.Makro)
	}
	return t
}

// wiadomości o nowych sytuacjach i o wejściach potwierdzonych przez H4 (jedna wiadomość na parę)
func wiadomosciWejsc(rej *RejestrSytuacji, nowe []Sytuacja, wyniki []Wynik, cfg Konfig, teraz time.Time) []string {
	wg := map[string]*Wynik{}
	for i := range wyniki {
		wg[wyniki[i].Symbol] = &wyniki[i]
	}
	czyNowa := map[string]bool{}
	for _, s := range nowe {
		czyNowa[s.Symbol+s.Kier] = true
	}
	var out []string
	for i := range rej.Lista {
		s := &rej.Lista[i]
		if s.Stan != "aktywna" {
			continue
		}
		w := wg[s.Symbol]
		if w == nil {
			continue
		}
		d := w.Decyzja
		potw := w.H4.Stan == "potwierdza" && (d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ") && d.Kier == s.Kier && d.Poziomy
		nowa := czyNowa[s.Symbol+s.Kier]
		switch {
		case potw && s.WejscieH4.IsZero() && s.Blokada == "":
			out = append(out, komunikatWejscia(s, w, cfg, nowa))
			s.WejscieH4 = teraz
		case nowa:
			out = append(out, komunikatNowej(s, w, cfg))
		}
	}
	return out
}

// ----------------------------------------------------------------------------- 2. komendy z Telegrama

type komendaTG struct {
	Tekst string
	Kiedy time.Time
}

// odczyt nowych wiadomości do bota (tylko z Twojego czatu)
var pobierzKomendyTG = func(cfg Konfig, offset int64) ([]komendaTG, int64, error) {
	token, err := tokenTelegram(cfg)
	if err != nil {
		return nil, offset, err
	}
	u := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?timeout=0&offset=%d&allowed_updates=%s", token, offset, url.QueryEscape(`["message"]`))
	resp, err := klient.Get(u)
	if err != nil {
		return nil, offset, err
	}
	defer resp.Body.Close()
	var r struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
		Result      []struct {
			UpdateID int64 `json:"update_id"`
			Message  struct {
				Date int64  `json:"date"`
				Text string `json:"text"`
				Chat struct {
					ID int64 `json:"id"`
				} `json:"chat"`
			} `json:"message"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, offset, err
	}
	if !r.Ok {
		return nil, offset, fmt.Errorf("Telegram: %s", r.Description)
	}
	var out []komendaTG
	for _, x := range r.Result {
		if x.UpdateID >= offset {
			offset = x.UpdateID + 1
		}
		if strconv.FormatInt(x.Message.Chat.ID, 10) != strings.TrimSpace(cfg.Telegram.ChatID) {
			continue // wiadomości z obcych czatów ignorujemy
		}
		if t := strings.TrimSpace(x.Message.Text); strings.HasPrefix(t, "/") {
			out = append(out, komendaTG{t, time.Unix(x.Message.Date, 0)})
		}
	}
	return out, offset, nil
}

var bezOgonkow = strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")

// symbol pary z tekstu: „eurusd”, „EUR/USD”, „EURUSD=X”
func symbolZTekstu(s string, cfg Konfig) (string, bool) {
	s = strings.ToUpper(strings.NewReplacer("/", "", "=X", "", "-", "").Replace(s)) + "=X"
	for _, g := range cfg.Instrumenty {
		for _, x := range g {
			if x == s {
				return s, true
			}
		}
	}
	return "", false
}

var liczba = regexp.MustCompile(`^\d+([.,]\d+)?$`)

func parsujLiczbe(s string) (float64, bool) {
	if !liczba.MatchString(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	return v, err == nil
}

const pomocTG = `<b>Komendy skanera</b>
<code>/wszedlem EURUSD</code> – otworzyłem pozycję wg ostatniej sytuacji (cena i lot z sygnału)
<code>/wszedlem EURUSD 1.0852 0.05</code> – z własną ceną wejścia i lotem
<code>/wszedlem EURUSD sprzedaj 1.0852 1.0920</code> – pozycja spoza skanera: kierunek, cena, stop
<code>/stop EURUSD 1.0870</code> – przesunąłem stop
<code>/wyszedlem EURUSD 1.0790</code> – zamknąłem pozycję (bez ceny – po ostatniej cenie)
<code>/pozycje</code> – otwarte pozycje i wynik
Odpowiedź przychodzi przy najbliższym sprawdzeniu (co godzinę w dni robocze).`

// wykonanie komend; zwraca odpowiedzi
func wykonajKomendy(kom []komendaTG, m *MojeTransakcje, rej *RejestrSytuacji, ceny map[string]float64, cfg Konfig) []string {
	var out []string
	for _, k := range kom {
		pola := strings.Fields(k.Tekst)
		cmd := bezOgonkow.Replace(strings.ToLower(strings.SplitN(pola[0], "@", 2)[0]))
		arg := pola[1:]
		switch cmd {
		case "/start", "/pomoc", "/help":
			out = append(out, pomocTG)
		case "/pozycje", "/pozycja":
			out = append(out, listaPozycji(m, ceny))
		case "/wszedlem", "/wszedl", "/wejscie", "/otworzylem":
			out = append(out, komendaWejscia(arg, k.Kiedy, m, rej, ceny, cfg))
		case "/wyszedlem", "/wyszedl", "/zamknalem", "/wyjscie":
			if len(arg) == 0 {
				out = append(out, "Podaj parę, np. <code>/wyszedlem EURUSD 1.0790</code>")
				continue
			}
			sym, ok := symbolZTekstu(arg[0], cfg)
			t := m.otwarta(sym)
			if !ok || t == nil {
				out = append(out, "Nie mam otwartej pozycji na "+html_(arg[0])+". Sprawdź <code>/pozycje</code>.")
				continue
			}
			c, ok := cenaTeraz(sym, ceny)
			if len(arg) > 1 {
				c, ok = parsujLiczbe(arg[1])
			}
			if !ok {
				out = append(out, "Nie znam bieżącej ceny – podaj cenę zamknięcia, np. <code>/wyszedlem "+paraS(sym)+" 1.0790</code>")
				continue
			}
			t.zamknij(c, k.Kiedy, "zamknięta ręcznie")
			out = append(out, fmt.Sprintf("Zamknąłem w zapisie: %s %s po %s · wynik <b>%+.2f R</b>.", paraS(sym), akcjaKier(t.Kier), f5(c), t.R))
		case "/stop", "/sl":
			if len(arg) < 2 {
				out = append(out, "Podaj parę i nowy stop, np. <code>/stop EURUSD 1.0870</code>")
				continue
			}
			sym, ok := symbolZTekstu(arg[0], cfg)
			t := m.otwarta(sym)
			v, okv := parsujLiczbe(arg[1])
			if !ok || t == nil || !okv {
				out = append(out, "Nie rozumiem – np. <code>/stop EURUSD 1.0870</code> (para musi mieć otwartą pozycję).")
				continue
			}
			t.SL = v
			out = append(out, fmt.Sprintf("Stop na %s ustawiony na %s.", paraS(sym), f5(v)))
		default:
			out = append(out, "Nie znam komendy "+html_(pola[0])+".\n"+pomocTG)
		}
	}
	return out
}

func komendaWejscia(arg []string, kiedy time.Time, m *MojeTransakcje, rej *RejestrSytuacji, ceny map[string]float64, cfg Konfig) string {
	if len(arg) == 0 {
		return "Podaj parę, np. <code>/wszedlem EURUSD</code>"
	}
	sym, ok := symbolZTekstu(arg[0], cfg)
	if !ok {
		return "Nie znam pary " + html_(arg[0]) + "."
	}
	if m.otwarta(sym) != nil {
		return "Pozycja na " + paraS(sym) + " jest już zapisana. Zamknij ją: <code>/wyszedlem " + paraS(sym) + "</code>"
	}
	t := Transakcja{ID: fmt.Sprintf("%s-%d", paraS(sym), kiedy.Unix()), Symbol: sym, DataWejscia: kiedy, Otwarta: true, Sprawdzono: kiedy}
	reszta := arg[1:]
	// pozycja spoza skanera: kierunek, cena, stop
	if len(reszta) >= 3 {
		if k := bezOgonkow.Replace(strings.ToLower(reszta[0])); k == "kup" || k == "buy" || k == "sprzedaj" || k == "sell" {
			c, ok1 := parsujLiczbe(reszta[1])
			sl, ok2 := parsujLiczbe(reszta[2])
			if !ok1 || !ok2 {
				return "Nie rozumiem – np. <code>/wszedlem EURUSD sprzedaj 1.0852 1.0920</code>"
			}
			t.Kier, t.Rodzaj, t.Wejscie, t.SL, t.SLStart = "wzrost", "własna", c, sl, sl
			if k == "sprzedaj" || k == "sell" {
				t.Kier = "spadek"
			}
			if len(reszta) >= 4 {
				t.Loty, _ = parsujLiczbe(reszta[3])
			}
			if (t.Wejscie-t.SL)*znakKier(t.Kier) <= 0 {
				return "Stop musi leżeć po drugiej stronie ceny wejścia."
			}
			m.Lista = append(m.Lista, t)
			return fmt.Sprintf("Zapisałem: %s %s %s, stop %s. Pilnuję stopu, dni zmiany i chmury (bez celów TP – dopisz je w sygnale skanera).", paraS(sym), akcjaKier(t.Kier), f5(c), f5(sl))
		}
	}
	// pozycja z ostatniej sytuacji skanera
	var s *Sytuacja
	for i := len(rej.Lista) - 1; i >= 0; i-- {
		if rej.Lista[i].Symbol == sym && (s == nil || rej.Lista[i].Stan == "aktywna") {
			s = &rej.Lista[i]
			if s.Stan == "aktywna" {
				break
			}
		}
	}
	if s == nil {
		return "W tym tygodniu nie było sytuacji na " + paraS(sym) + ". Zapisz własną: <code>/wszedlem " + paraS(sym) + " sprzedaj 1.0852 1.0920</code> (kierunek, cena, stop)"
	}
	t.Kier, t.Rodzaj, t.SL, t.SLStart, t.Loty = s.Kier, s.Rodzaj, s.SL, s.SL, s.Loty
	t.TP, t.TPNazwy = append([]float64{}, s.TP...), append([]string{}, s.TPNazwy...)
	if len(t.TP) == 0 && s.TP1 != 0 {
		t.TP, t.TPNazwy = []float64{s.TP1}, []string{"TP1"}
	}
	c, okc := cenaTeraz(sym, ceny)
	if !okc {
		c = s.Cena
	}
	if len(reszta) >= 1 {
		if v, ok := parsujLiczbe(reszta[0]); ok {
			c = v
		}
	}
	if len(reszta) >= 2 {
		if v, ok := parsujLiczbe(reszta[1]); ok {
			t.Loty = v
		}
	}
	t.Wejscie = c
	if (t.Wejscie-t.SL)*znakKier(t.Kier) <= 0 {
		return fmt.Sprintf("Cena %s jest już za stopem %s – tej sytuacji nie da się zapisać. Podaj własny stop: <code>/wszedlem %s %s %s STOP</code>",
			f5(c), f5(t.SL), paraS(sym), map[string]string{"wzrost": "kup", "spadek": "sprzedaj"}[t.Kier], f5(c))
	}
	m.Lista = append(m.Lista, t)
	o := fmt.Sprintf("Zapisałem: <b>%s %s</b> po %s, stop %s", paraS(sym), akcjaKier(t.Kier), f5(c), f5(t.SL))
	for i, tp := range t.TP {
		if i == 2 {
			break
		}
		o += fmt.Sprintf(", TP%d %s", i+1, f5(tp))
	}
	if t.Loty > 0 {
		o += fmt.Sprintf(", %.2f lota", t.Loty)
	}
	return o + ".\nPilnuję: TP1 (połowa + stop na wejście), stopu, dni zmiany, zamknięcia za chmurą i limitu czasu."
}

func listaPozycji(m *MojeTransakcje, ceny map[string]float64) string {
	var b strings.Builder
	n := 0
	for i := range m.Lista {
		t := &m.Lista[i]
		if !t.Otwarta {
			continue
		}
		n++
		fmt.Fprintf(&b, "\n<b>%s %s</b> od %s · wejście %s · stop %s", paraS(t.Symbol), akcjaKier(t.Kier), t.DataWejscia.In(strefaPL).Format("02.01"), f5(t.Wejscie), f5(t.SL))
		if len(t.TP) > 0 {
			fmt.Fprintf(&b, " · TP1 %s", f5(t.TP[0]))
			if t.TP1 {
				b.WriteString(" ✔")
			}
		}
		if c, ok := ceny[t.Symbol]; ok {
			fmt.Fprintf(&b, " · teraz %s (%+.2f R)", f5(c), t.rPrzy(c))
		}
	}
	if n == 0 {
		return "Brak otwartych pozycji w zapisie. Po wejściu napisz <code>/wszedlem EURUSD</code>."
	}
	return fmt.Sprintf("<b>Otwarte pozycje (%d)</b>%s", n, b.String())
}

// ----------------------------------------------------------------------------- 3. prowadzenie pozycji

// świece godzinowe pary (Yahoo); w testach podmieniane
var swieceGodzinowe = func(sym string) ([]Swieca, error) {
	godz, ok := zPamieci(sym)
	if !ok {
		body, err := pobierzURL(fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s?range=5d&interval=1h&includePrePost=false", url.PathEscape(symbolYahoo(sym))), nil)
		if err != nil {
			return nil, err
		}
		if godz, err = parsujYahooGodz(body); err != nil {
			return nil, err
		}
	}
	out := make([]Swieca, 0, len(godz))
	for _, g := range godz {
		out = append(out, Swieca{g.t, g.o, g.h, g.l, g.c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Data.Before(out[j].Data) })
	return out, nil
}

// dzień zmiany zapisany przy skanie D1 (do przypomnień w ciągu tygodnia)
type DzienZmiany struct {
	Data  time.Time `json:"data"`
	Tekst string    `json:"tekst"`
}

func plikDniZmiany(baza string) string { return filepath.Join(baza, "dni_zmiany.json") }

func zapiszDniZmiany(baza string, wyniki []Wynik) {
	if len(wyniki) == 0 {
		return
	}
	t1, t2 := tygodnieOd(dodajSwiece(wyniki[0].Data, 1))
	m := map[string][]DzienZmiany{}
	for i := range wyniki {
		w := &wyniki[i]
		for _, t := range []tydzien{t1, t2} {
			for _, z := range dniZmianyW(w, t) {
				if z.mocne {
					m[w.Symbol] = append(m[w.Symbol], DzienZmiany{z.data, z.tekst})
				}
			}
		}
	}
	if b, err := json.MarshalIndent(m, "", " "); err == nil {
		os.WriteFile(plikDniZmiany(baza), b, 0o644)
	}
}

func wczytajDniZmiany(baza string) map[string][]DzienZmiany {
	m := map[string][]DzienZmiany{}
	if b, err := os.ReadFile(plikDniZmiany(baza)); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func (t *Transakcja) raz(klucz string) bool {
	if t.Przypomniano == nil {
		t.Przypomniano = map[string]bool{}
	}
	if t.Przypomniano[klucz] {
		return false
	}
	t.Przypomniano[klucz] = true
	return true
}

// sprawdzenie otwartych pozycji na świecach godzinowych; wyniki D1 (gdy są) – chmura i limit czasu
func prowadzPozycje(m *MojeTransakcje, wyniki []Wynik, dniZm map[string][]DzienZmiany, teraz time.Time) (zdarzenia []string, ceny map[string]float64) {
	ceny = map[string]float64{}
	wg := map[string]*Wynik{}
	for i := range wyniki {
		wg[wyniki[i].Symbol] = &wyniki[i]
		ceny[wyniki[i].Symbol] = wyniki[i].Zamkniecie
	}
	for i := range m.Lista {
		t := &m.Lista[i]
		if !t.Otwarta {
			continue
		}
		p := paraS(t.Symbol)
		z := znakKier(t.Kier)
		sw, err := swieceGodzinowe(t.Symbol)
		if err != nil {
			log.Printf("%s: świece 1h: %v", p, err)
		}
		for _, s := range sw {
			koniec := s.Data.Add(time.Hour)
			if s.Data.Before(t.Sprawdzono) || koniec.After(teraz) {
				continue // świeca sprzed wejścia / już sprawdzona albo jeszcze trwa
			}
			ceny[t.Symbol] = s.C
			t.Sprawdzono = koniec
			ekstrNiekorz, ekstrKorz := s.L, s.H
			if z < 0 {
				ekstrNiekorz, ekstrKorz = s.H, s.L
			}
			if (ekstrNiekorz-t.SL)*z <= 0 { // stop (przy niejasnej świecy zakładamy najpierw stop)
				wynik := "stop"
				if t.TP1 {
					wynik = "stop na wejściu po TP1"
				}
				t.zamknij(t.SL, koniec, wynik)
				zdarzenia = append(zdarzenia, fmt.Sprintf("🛑 <b>%s</b>: cena doszła do stopu %s – pozycja zamknięta (%s), wynik <b>%+.2f R</b>.", p, f5(t.SL), wynik, t.R))
				break
			}
			if !t.TP1 && len(t.TP) > 0 && (ekstrKorz-t.TP[0])*z >= 0 {
				t.TP1, t.RTP1 = true, t.rPrzy(t.TP[0])
				t.SL = t.Wejscie
				zdarzenia = append(zdarzenia, fmt.Sprintf("🎯 <b>%s</b>: TP1 %s osiągnięty (%+.1f R). Zamknij <b>połowę</b> pozycji i przesuń stop na wejście %s.", p, f5(t.TP[0]), t.RTP1, f5(t.Wejscie)))
			}
			if t.TP1 && len(t.TP) > 1 && (ekstrKorz-t.TP[1])*z >= 0 {
				t.zamknij(t.TP[1], koniec, "TP2")
				zdarzenia = append(zdarzenia, fmt.Sprintf("🏁 <b>%s</b>: TP2 %s osiągnięty – zamknij resztę. Wynik <b>%+.2f R</b>.", p, f5(t.TP[1]), t.R))
				break
			}
		}
		if !t.Otwarta {
			continue
		}
		dzis := teraz.In(strefaPL)
		jutro := dzis.AddDate(0, 0, 1)
		for _, dz := range dniZm[t.Symbol] {
			for _, d := range []struct {
				t    time.Time
				slow string
			}{{dzis, "Dziś"}, {jutro, "Jutro"}} {
				if dz.Data.Format("2006-01-02") == d.t.Format("2006-01-02") && t.raz("zmiana:"+dz.Data.Format("2006-01-02")) {
					zdarzenia = append(zdarzenia, fmt.Sprintf("🔄 <b>%s</b>: %s dzień zmiany (%s). Trend może się odwrócić albo przyspieszyć – sprawdź pozycję; przy zysku rozważ realizację części.", p, d.slow, html_(dz.Tekst)))
				}
			}
		}
		if w := wg[t.Symbol]; w != nil && w.wyk != nil {
			n := len(w.wyk.S) - 1
			gora, dol := math.Max(w.wyk.SpanA[n], w.wyk.SpanB[n]), math.Min(w.wyk.SpanA[n], w.wyk.SpanB[n])
			zam := w.wyk.S[n].C
			if ((z > 0 && zam < dol) || (z < 0 && zam > gora)) && t.raz("chmura:"+w.Data.Format("2006-01-02")) {
				zdarzenia = append(zdarzenia, fmt.Sprintf("☁️ <b>%s</b>: świeca D1 zamknęła się po złej stronie chmury (%s). Według metody trend się załamał – <b>wyjdź</b>.", p, f5(zam)))
			}
			sesji := 0
			for j := n; j >= 0 && w.wyk.S[j].Data.After(t.DataWejscia); j-- {
				sesji++
			}
			if sesji >= 26 && !t.TP1 && t.raz("limit26") {
				zdarzenia = append(zdarzenia, fmt.Sprintf("⏳ <b>%s</b>: 26 sesji od wejścia bez TP1. Ruch zużył swój czas (Kihon Suchi 26) – rozważ wyjście.", p))
			}
		}
	}
	return
}

// ----------------------------------------------------------------------------- całość dla wersji w chmurze

// komendy + prowadzenie pozycji + wejścia; zwraca wiadomości do wysłania
func obslugaTelegramu(cfg Konfig, baza string, wyniki []Wynik, rej *RejestrSytuacji, nowe []Sytuacja, teraz time.Time) []string {
	m := wczytajTransakcje(baza)
	var out []string
	if rej != nil && len(wyniki) > 0 {
		out = append(out, wiadomosciWejsc(rej, nowe, wyniki, cfg, teraz)...)
		if err := rej.zapisz(); err != nil {
			log.Printf("Rejestr sytuacji: %v", err)
		}
	}
	if rej == nil {
		rej = wczytajRejestr(baza)
	}
	zdarz, ceny := prowadzPozycje(m, wyniki, wczytajDniZmiany(baza), teraz)
	if cfg.Telegram.Wlaczony {
		kom, off, err := pobierzKomendyTG(cfg, m.Offset)
		if err != nil {
			log.Printf("Telegram (komendy): %v", err)
		} else {
			m.Offset = off
			if len(kom) > 0 {
				log.Printf("Telegram: %d komend", len(kom))
			}
			out = append(out, wykonajKomendy(kom, m, rej, ceny, cfg)...)
		}
	}
	out = append(out, zdarz...)
	if err := m.zapisz(); err != nil {
		log.Printf("Nie zapisano moje_pozycje.json: %v", err)
	}
	return out
}

// najświeższa cena: ostatnia zamknięta świeca 1h, a gdy jej brak – cena z ostatniego skanu
func cenaTeraz(sym string, ceny map[string]float64) (float64, bool) {
	if sw, err := swieceGodzinowe(sym); err == nil && len(sw) > 0 {
		return sw[len(sw)-1].C, true
	}
	c, ok := ceny[sym]
	return c, ok
}
