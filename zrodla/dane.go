package main

// Źródła danych dopasowane do świec dziennych FX u brokerów i na TradingView:
// dzień handlowy kończy się o 17:00 czasu nowojorskiego, tydzień ma 5 świec (pon–pt),
// a handel z niedzielnego wieczoru należy do świecy poniedziałkowej.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

var strefaNY = func() *time.Location {
	l, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.UTC
	}
	return l
}()

// dzień handlowy FX dla chwili t: przesunięcie o 7 h sprawia, że 17:00 NY staje się północą
func dzienHandlowy(t time.Time) time.Time {
	k := t.In(strefaNY).Add(7 * time.Hour)
	return time.Date(k.Year(), k.Month(), k.Day(), 0, 0, 0, 0, time.UTC)
}

// koniec dnia handlowego d (17:00 NY tego dnia)
func koniecDnia(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 17, 0, 0, 0, strefaNY)
}

type swiecaH struct {
	t          time.Time
	o, h, l, c float64
}

// składa świece godzinowe w dzienne zamykane o 17:00 NY
func zlozDzienne(godz []swiecaH) []Swieca {
	var out []Swieca
	for _, g := range godz {
		d := dzienHandlowy(g.t)
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue // pojedyncze notowania weekendowe
		}
		if n := len(out); n > 0 && out[n-1].Data.Equal(d) {
			s := &out[n-1]
			if g.h > s.H {
				s.H = g.h
			}
			if g.l < s.L {
				s.L = g.l
			}
			s.C = g.c
			continue
		}
		out = append(out, Swieca{d, g.o, g.h, g.l, g.c})
	}
	return out
}

// Yahoo Finance, świece 1h (do 730 dni wstecz) złożone w dzienne 17:00 NY
func pobierzYahooNY(symbol string) ([]Swieca, error) {
	if godz, ok := zPamieci(symbol); ok {
		if jestH4() {
			return porzadkuj(zlozH4(godz)), nil
		}
		return porzadkuj(zlozDzienne(godz)), nil
	}
	var ostatniBlad error
	for _, host := range []string{"query1", "query2"} {
		u := fmt.Sprintf("https://%s.finance.yahoo.com/v8/finance/chart/%s?range=730d&interval=1h&includePrePost=false",
			host, url.PathEscape(symbolYahoo(symbol)))
		body, err := pobierzURL(u, nil)
		if err != nil {
			ostatniBlad = err
			continue
		}
		godz, err := parsujYahooGodz(body)
		if err != nil {
			return nil, err
		}
		doPamieci(symbol, godz)
		if jestH4() {
			return porzadkuj(zlozH4(godz)), nil
		}
		return porzadkuj(zlozDzienne(godz)), nil
	}
	return nil, ostatniBlad
}

func parsujYahooGodz(body []byte) ([]swiecaH, error) {
	var r struct {
		Chart struct {
			Result []struct {
				Timestamp  []int64 `json:"timestamp"`
				Indicators struct {
					Quote []struct {
						Open  []*float64 `json:"open"`
						High  []*float64 `json:"high"`
						Low   []*float64 `json:"low"`
						Close []*float64 `json:"close"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
			Error *struct {
				Description string `json:"description"`
			} `json:"error"`
		} `json:"chart"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("nieczytelna odpowiedź Yahoo: %w", err)
	}
	if r.Chart.Error != nil {
		return nil, fmt.Errorf("Yahoo: %s", r.Chart.Error.Description)
	}
	if len(r.Chart.Result) == 0 || len(r.Chart.Result[0].Indicators.Quote) == 0 {
		return nil, errors.New("brak danych godzinowych z Yahoo Finance")
	}
	res := r.Chart.Result[0]
	q := res.Indicators.Quote[0]
	var out []swiecaH
	for i, ts := range res.Timestamp {
		if i >= len(q.Close) || q.Open[i] == nil || q.High[i] == nil || q.Low[i] == nil || q.Close[i] == nil {
			continue
		}
		out = append(out, swiecaH{time.Unix(ts, 0).UTC(), *q.Open[i], *q.High[i], *q.Low[i], *q.Close[i]})
	}
	return out, nil
}

// OANDA v20 – te same świece, które pokazuje wykres OANDA na TradingView
func pobierzOanda(symbol string, cfg Konfig) ([]Swieca, error) {
	token := os.Getenv(cfg.OandaZmiennaTokenu)
	if token == "" {
		return nil, fmt.Errorf("brak klucza API OANDA w zmiennej środowiskowej %s", cfg.OandaZmiennaTokenu)
	}
	s := strings.TrimSuffix(strings.ToUpper(symbol), "=X")
	if len(s) != 6 {
		return nil, fmt.Errorf("symbol %s nie jest parą walutową", symbol)
	}
	instr := s[:3] + "_" + s[3:]
	host := "api-fxpractice.oanda.com"
	if strings.EqualFold(cfg.OandaKonto, "live") {
		host = "api-fxtrade.oanda.com"
	}
	cena := strings.ToUpper(cfg.OandaCena)
	if cena != "B" && cena != "A" {
		cena = "M"
	}
	gran, ile := "D", 700
	if jestH4() {
		gran, ile = "H4", 3000
	}
	u := fmt.Sprintf("https://%s/v3/instruments/%s/candles?granularity=%s&count=%d&price=%s&dailyAlignment=17&alignmentTimezone=America%%2FNew_York",
		host, instr, gran, ile, cena)
	body, err := pobierzURL(u, map[string]string{"Authorization": "Bearer " + token, "Accept-Datetime-Format": "RFC3339"})
	if err != nil {
		return nil, err
	}
	return parsujOanda(body, cena)
}

func parsujOanda(body []byte, cena string) ([]Swieca, error) {
	type ohlc struct{ O, H, L, C string }
	var r struct {
		Candles []struct {
			Time string `json:"time"`
			Mid  *ohlc  `json:"mid"`
			Bid  *ohlc  `json:"bid"`
			Ask  *ohlc  `json:"ask"`
		} `json:"candles"`
		ErrorMessage string `json:"errorMessage"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("nieczytelna odpowiedź OANDA: %w", err)
	}
	if r.ErrorMessage != "" {
		return nil, fmt.Errorf("OANDA: %s", r.ErrorMessage)
	}
	var out []Swieca
	for _, c := range r.Candles {
		p := c.Mid
		if cena == "B" {
			p = c.Bid
		} else if cena == "A" {
			p = c.Ask
		}
		if p == nil {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, c.Time)
		if err != nil {
			continue
		}
		var v [4]float64
		ok := true
		for i, x := range []string{p.O, p.H, p.L, p.C} {
			if v[i], err = strconv.ParseFloat(x, 64); err != nil {
				ok = false
			}
		}
		if !ok {
			continue
		}
		if jestH4() { // świeca 4h: etykietą jest jej początek w czasie polskim
			out = append(out, Swieca{t.In(strefaPL), v[0], v[1], v[2], v[3]})
			continue
		}
		// czas świecy OANDA to jej początek (17:00 NY dnia poprzedniego) – etykietą jest dzień handlowy
		out = append(out, Swieca{dzienHandlowy(t.Add(time.Hour)), v[0], v[1], v[2], v[3]})
	}
	if len(out) == 0 {
		return nil, errors.New("OANDA nie zwróciła świec")
	}
	return porzadkuj(out), nil
}

func pobierzURL(u string, nagl map[string]string) ([]byte, error) {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Accept", "application/json")
	for k, v := range nagl {
		req.Header.Set(k, v)
	}
	resp, err := klient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		if resp.StatusCode == 401 {
			return nil, errors.New("HTTP 401 – nieprawidłowy klucz API albo konto (practice/live)")
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return body, nil
}

// pobiera dane wg config.json i odrzuca świecę, której dzień handlowy jeszcze trwa
func pobierzDane(sym string, cfg Konfig, csvDir string, teraz time.Time) ([]Swieca, string, error) {
	var dane []Swieca
	var err error
	var opis string
	switch {
	case csvDir != "":
		dane, err = wczytajCSV(csvDir, sym)
		opis = "pliki CSV"
	case strings.EqualFold(cfg.ZrodloDanych, "oanda"):
		dane, err = pobierzOanda(sym, cfg)
		opis = "OANDA v20 (świece D1, zamknięcie 17:00 NY, cena " + strings.ToUpper(cfg.OandaCena) + ")"
	case strings.EqualFold(cfg.ZrodloDanych, "yahoo_d1") && !jestH4():
		dane, err = pobierzYahoo(sym, cfg.OkresDanych)
		opis = "Yahoo Finance D1 (granice dnia Yahoo – mogą różnić się od TradingView)"
	default:
		dane, err = pobierzYahooNY(sym)
		opis = "Yahoo Finance 1h → świece D1 zamykane 17:00 NY"
		if jestH4() {
			opis = "Yahoo Finance 1h → świece H4 wyrównane do 17:00 NY"
		}
	}
	if strings.EqualFold(cfg.ZrodloDanych, "oanda") && jestH4() {
		opis = "OANDA v20 (świece H4 wyrównane do 17:00 NY, cena " + strings.ToUpper(cfg.OandaCena) + ")"
	}
	if err != nil || len(dane) == 0 || csvDir != "" {
		return dane, opis, err
	}
	if !jestH4() && cfg.HistoriaD1Lat > 0 && !strings.EqualFold(cfg.ZrodloDanych, "yahoo_d1") {
		if d, ok := doklejHistorie(sym, dane, cfg.HistoriaD1Lat); ok && len(d) > len(dane) {
			opis += fmt.Sprintf(" + starsza historia ze świec dziennych Yahoo (razem %d świec od %s)", len(d), d[0].Data.Format("2006-01"))
			dane = d
		}
	}
	if cfg.TylkoZamkniete && !strings.EqualFold(cfg.ZrodloDanych, "yahoo_d1") {
		ost := dane[len(dane)-1]
		if teraz.Before(koniecSwiecy(ost.Data)) {
			dane = dane[:len(dane)-1]
			opis += fmt.Sprintf("; pominięto niezamkniętą świecę z %s", ost.Data.Format(fmtDaty))
		}
	}
	return dane, opis, nil
}
