// Skaner Ichimoku – rynek FX i akcji (interwał dzienny). Samodzielny program, bez Pythona.
//
// Po zamknięciu dnia program pobiera świece D1 z Yahoo Finance, liczy linie Ichimoku
// i stosuje trzy teorie z „Ichimoku Basic Theories” (Kei, 2020): fal, czasu i ceny.
// Wynik: raport HTML z wykresami, plik CSV, opcjonalnie e-mail.
//
// Użycie:
//
//	SkanerIchimoku.exe                 – jednorazowy skan, potem otwiera raport
//	SkanerIchimoku.exe -zainstaluj     – dodaje codzienny skan do Harmonogramu zadań Windows
//	SkanerIchimoku.exe -odinstaluj     – usuwa zadanie z harmonogramu
//	SkanerIchimoku.exe -harmonogram    – praca ciągła, skan o godzinie z config.json
//	SkanerIchimoku.exe -csv dane       – skan na własnych plikach CSV
//	SkanerIchimoku.exe -testy          – sprawdzenie wzorów na przykładach z książki
//
// Program NIE składa zleceń.
package main

import (
	"bufio"
	b64 "encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"math"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // strefy czasowe wbudowane w program (Windows ich nie ma)
)

const wersja = "5.6"

// liczby podstawowe Hosody (PWN) wg instrukcji Ichimoku waves meter
var kihonSuchi = []int{9, 17, 26, 33, 42, 65, 76, 129, 172, 226}
var nan = math.NaN()

// =============================================================================
// KONFIGURACJA
// =============================================================================

type CfgIchimoku struct {
	Tenkan  int `json:"tenkan"`
	Kijun   int `json:"kijun"`
	SenkouB int `json:"senkou_b"`
}

type CfgEmail struct {
	Wlaczony     bool     `json:"wlaczony"`
	Serwer       string   `json:"serwer"`
	Port         int      `json:"port"`
	Login        string   `json:"login"`
	ZmiennaHasla string   `json:"zmienna_hasla"`
	Nadawca      string   `json:"nadawca"`
	Odbiorcy     []string `json:"odbiorcy"`
}

type Konfig struct {
	GodzinaSkanu       string              `json:"godzina_skanu"`
	StrefaCzasowa      string              `json:"strefa_czasowa"`
	DniSkanu           []int               `json:"dni_skanu"`
	OkresDanych        string              `json:"okres_danych"`
	KatalogRaportow    string              `json:"katalog_raportow"`
	Ichimoku           CfgIchimoku         `json:"ichimoku"`
	ZigzagATROkres     int                 `json:"zigzag_atr_okres"`
	ZigzagATRMnoz      float64             `json:"zigzag_atr_mnoznik"`
	Tolerancja         int                 `json:"tolerancja_swiec"`
	HoryzontHenka      int                 `json:"horyzont_henka_bi"`
	KihonMax           int                 `json:"kihon_max"`
	PunktyCyklu        int                 `json:"punkty_cyklu"`
	ProgOkazji         int                 `json:"prog_okazji"`
	MinRR              float64             `json:"min_rr"`
	Wykresy            bool                `json:"wykresy"`
	OtworzRaport       bool                `json:"otworz_raport"`
	Grupy              []string            `json:"kolejnosc_grup"`
	Instrumenty        map[string][]string `json:"instrumenty"`
	TVWykres           bool                `json:"tradingview_wykres"`
	TVGielda           string              `json:"tradingview_gielda"`
	WykresSesje        int                 `json:"wykres_sesje"`
	Interwal           string              `json:"interwal"`
	Kapital            float64             `json:"kapital"`
	WalutaKonta        string              `json:"waluta_konta"`
	RyzykoProc         float64             `json:"ryzyko_proc"`
	JednostekLot       float64             `json:"jednostek_w_locie"`
	MinLot             float64             `json:"min_lot"`
	KrokLot            float64             `json:"krok_lota"`
	PotwierdzenieH4    bool                `json:"potwierdzenie_h4"`
	WymagajH4          bool                `json:"wymagaj_zgodnosci_h4"`
	Sledzenie          bool                `json:"sledzenie_sygnalow"`
	MaksSwiecPozycji   int                 `json:"maks_swiec_pozycji"`
	SpreadPips         map[string]float64  `json:"spread_pips"`
	HistoriaD1Lat      int                 `json:"historia_d1_lat"`
	Telegram           CfgTelegram         `json:"telegram"`
	AutoPanelD1        bool                `json:"auto_skan_d1_w_panelu"`
	AutoPanelH4        bool                `json:"auto_skan_h4_w_panelu"`
	TrybRaportu        string              `json:"tryb_raportu"`
	SkanPrzyStarcie    bool                `json:"skan_przy_starcie"`
	TrybPoczatkujacy   bool                `json:"tryb_poczatkujacy"`
	OkienkoNowa        bool                `json:"okienko_nowa_sytuacja"`
	KalendarzMakro     bool                `json:"kalendarz_makro"`
	ParyPoczatkujacy   []string            `json:"pary_poczatkujacego"`
	DniBezNotowan      []string            `json:"dni_bez_notowan"`
	ZrodloDanych       string              `json:"zrodlo_danych"`
	TylkoZamkniete     bool                `json:"tylko_zamkniete_swiece"`
	OandaKonto         string              `json:"oanda_konto"`
	OandaZmiennaTokenu string              `json:"oanda_zmienna_tokenu"`
	OandaCena          string              `json:"oanda_cena"`
	Pomiar             string              `json:"pomiar"`
	KyushuOkres        int                 `json:"kyushu_okres"`
	Email              CfgEmail            `json:"email"`
}

func domyslnaKonfig() Konfig {
	k := domyslnaKonfigPelna()
	if jestStart() {
		k.PotwierdzenieH4, k.WymagajH4, k.Sledzenie, k.Wykresy = false, false, false, false
	}
	return k
}

func domyslnaKonfigPelna() Konfig {
	return Konfig{
		GodzinaSkanu: "23:05", StrefaCzasowa: "Europe/Warsaw", DniSkanu: []int{1, 2, 3, 4, 5},
		OkresDanych: "3y", KatalogRaportow: "raporty",
		Ichimoku:       CfgIchimoku{9, 26, 52},
		ZigzagATROkres: 14, ZigzagATRMnoz: 2.0, Tolerancja: 1, HoryzontHenka: 5,
		KihonMax: 76, PunktyCyklu: 3, ProgOkazji: 8, MinRR: 1.5, Wykresy: true, OtworzRaport: true,
		Grupy: []string{"Pary z USD", "Pary z JPY", "Krzyżowe EUR i GBP", "Metale"},
		Instrumenty: map[string][]string{
			"Pary z USD":         {"EURUSD=X", "USDCHF=X", "GBPUSD=X", "USDCAD=X", "AUDUSD=X", "NZDUSD=X", "USDJPY=X"},
			"Pary z JPY":         {"EURJPY=X", "GBPJPY=X", "CHFJPY=X", "CADJPY=X", "AUDJPY=X", "NZDJPY=X"},
			"Krzyżowe EUR i GBP": {"EURGBP=X", "EURCHF=X", "EURCAD=X", "EURAUD=X", "EURNZD=X", "GBPCAD=X", "GBPCHF=X", "GBPAUD=X", "GBPNZD=X"},
			"Metale":             {"XAUUSD=X", "XAGUSD=X"},
		},
		TVGielda: "OANDA", TVWykres: true, WykresSesje: 120, Interwal: domyslnyInterwal,
		Kapital: 10000, WalutaKonta: "PLN", RyzykoProc: 1, JednostekLot: 100000, MinLot: 0.01, KrokLot: 0.01,
		PotwierdzenieH4: true, WymagajH4: true, Sledzenie: true, HistoriaD1Lat: 10, SpreadPips: kopiaSpreadow(),
		Telegram: CfgTelegram{ZmiennaTokenu: "ICHIMOKU_TELEGRAM_TOKEN"}, TrybRaportu: "prosty", SkanPrzyStarcie: true, TrybPoczatkujacy: true, OkienkoNowa: true, KalendarzMakro: true, ParyPoczatkujacy: append([]string{}, domyslnePary...), DniBezNotowan: []string{"12-25", "01-01"},
		ZrodloDanych: "yahoo_1h", TylkoZamkniete: true, Pomiar: "E", KyushuOkres: 9,
		OandaKonto: "practice", OandaZmiennaTokenu: "OANDA_TOKEN", OandaCena: "M",
		Email: CfgEmail{Serwer: "smtp.gmail.com", Port: 587, Login: "twoj.adres@gmail.com",
			ZmiennaHasla: "ICHIMOKU_SMTP_HASLO", Nadawca: "twoj.adres@gmail.com",
			Odbiorcy: []string{"twoj.adres@gmail.com"}},
	}
}

func wczytajKonfig(sciezka string) (Konfig, error) {
	cfg := domyslnaKonfig()
	b, err := os.ReadFile(sciezka)
	if errors.Is(err, os.ErrNotExist) {
		out, _ := json.MarshalIndent(cfg, "", "  ")
		if werr := os.WriteFile(sciezka, out, 0o644); werr == nil {
			log.Printf("Utworzono domyślny plik konfiguracji: %s", sciezka)
		}
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	// instrumenty z pliku zastępują domyślne, nie łączą się z nimi
	cfg.Instrumenty = nil
	cfg.Grupy = nil
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("błąd w %s: %w", sciezka, err)
	}
	if len(cfg.Instrumenty) == 0 {
		cfg.Instrumenty = domyslnaKonfig().Instrumenty
	}
	// 5.5: stary zestaw 13 par (tylko grupy USD i JPY) – dopisujemy pary krzyżowe EUR/GBP i metale
	if _, ok := cfg.Instrumenty["Krzyżowe EUR i GBP"]; !ok && len(cfg.Instrumenty) == 2 && len(cfg.Instrumenty["Pary z USD"]) == 7 && len(cfg.Instrumenty["Pary z JPY"]) == 6 {
		d := domyslnaKonfig()
		for _, g := range []string{"Krzyżowe EUR i GBP", "Metale"} {
			cfg.Instrumenty[g] = d.Instrumenty[g]
			cfg.Grupy = append(cfg.Grupy, g)
		}
		if nb, err := json.MarshalIndent(cfg, "", "  "); err == nil {
			if os.WriteFile(sciezka, nb, 0o644) == nil {
				log.Printf("Dodano pary krzyżowe EUR/GBP oraz złoto i srebro do %s", sciezka)
			}
		}
	}
	if strings.EqualFold(cfg.ZrodloDanych, "yahoo") {
		cfg.ZrodloDanych = "yahoo_d1"
	}
	return cfg, nil
}

// kolejność grup: najpierw z listy kolejnosc_grup, potem pozostałe alfabetycznie
func kolejnoscGrup(cfg Konfig) []string {
	var out []string
	jest := map[string]bool{}
	for _, g := range cfg.Grupy {
		if _, ok := cfg.Instrumenty[g]; ok && !jest[g] {
			out = append(out, g)
			jest[g] = true
		}
	}
	var reszta []string
	for g := range cfg.Instrumenty {
		if !jest[g] {
			reszta = append(reszta, g)
		}
	}
	sort.Strings(reszta)
	return append(out, reszta...)
}

// =============================================================================
// DANE
// =============================================================================

type Swieca struct {
	Data       time.Time
	O, H, L, C float64
}

var klient = &http.Client{Timeout: 30 * time.Second}

func pobierzYahoo(symbol, okres string) ([]Swieca, error) {
	var ostatniBlad error
	for _, host := range []string{"query1", "query2"} {
		u := fmt.Sprintf("https://%s.finance.yahoo.com/v8/finance/chart/%s?range=%s&interval=1d&includePrePost=false&events=div%%2Csplit",
			host, url.PathEscape(symbolYahoo(symbol)), url.QueryEscape(okres))
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
		req.Header.Set("Accept", "application/json")
		resp, err := klient.Do(req)
		if err != nil {
			ostatniBlad = err
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			ostatniBlad = fmt.Errorf("Yahoo HTTP %d", resp.StatusCode)
			continue
		}
		return parsujYahoo(body)
	}
	return nil, ostatniBlad
}

func parsujYahoo(body []byte) ([]Swieca, error) {
	var r struct {
		Chart struct {
			Result []struct {
				Meta struct {
					GmtOffset int64 `json:"gmtoffset"`
				} `json:"meta"`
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
		return nil, errors.New("brak danych z Yahoo Finance")
	}
	res := r.Chart.Result[0]
	q := res.Indicators.Quote[0]
	var out []Swieca
	for i, ts := range res.Timestamp {
		if i >= len(q.Close) || q.Open[i] == nil || q.High[i] == nil || q.Low[i] == nil || q.Close[i] == nil {
			continue
		}
		t := time.Unix(ts+res.Meta.GmtOffset, 0).UTC()
		d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, Swieca{d, *q.Open[i], *q.High[i], *q.Low[i], *q.Close[i]})
	}
	return porzadkuj(out), nil
}

func bezpiecznaNazwa(s string) string {
	return regexp.MustCompile(`[^A-Za-z0-9_.-]`).ReplaceAllString(s, "_")
}

func wczytajCSV(katalog, symbol string) ([]Swieca, error) {
	f, err := os.Open(filepath.Join(katalog, bezpiecznaNazwa(symbol)+".csv"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(bufio.NewReader(f))
	r.FieldsPerRecord = -1
	wiersze, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(wiersze) < 2 {
		return nil, errors.New("pusty plik CSV")
	}
	kol := map[string]int{}
	for i, n := range wiersze[0] {
		kol[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(n, "\ufeff")))] = i
	}
	pola := []string{"open", "high", "low", "close"}
	for _, p := range pola {
		if _, ok := kol[p]; !ok {
			return nil, fmt.Errorf("brak kolumny %s", p)
		}
	}
	var out []Swieca
	for _, w := range wiersze[1:] {
		t, err := parsujDate(w[0])
		if err != nil {
			continue
		}
		var v [4]float64
		ok := true
		for j, p := range pola {
			x, err := strconv.ParseFloat(strings.TrimSpace(w[kol[p]]), 64)
			if err != nil {
				ok = false
				break
			}
			v[j] = x
		}
		if ok {
			out = append(out, Swieca{t, v[0], v[1], v[2], v[3]})
		}
	}
	return porzadkuj(out), nil
}

func parsujDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if jestH4() { // daty z godziną, w czasie polskim
		for _, f := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02T15:04"} {
			if t, err := time.ParseInLocation(f, s, strefaPL); err == nil {
				return t.In(strefaPL), nil
			}
		}
	}
	if len(s) >= 10 {
		s = s[:10]
	}
	return time.Parse("2006-01-02", s)
}

func porzadkuj(s []Swieca) []Swieca {
	sort.SliceStable(s, func(i, j int) bool { return s[i].Data.Before(s[j].Data) })
	var out []Swieca
	for _, x := range s {
		if x.H-x.L <= 0 { // świece bez ruchu (święta)
			continue
		}
		if n := len(out); n > 0 && out[n-1].Data.Equal(x.Data) {
			out[n-1] = x
			continue
		}
		out = append(out, x)
	}
	return out
}

// =============================================================================
// ICHIMOKU
// =============================================================================

type Wykres struct {
	S                             []Swieca
	Tenkan, Kijun, SpanA, SpanB   []float64
	SpanAPrzysz, SpanBPrzysz, ATR []float64
	Kijun26                       int // okres Kijun (przesunięcie chmury)
}

func srodekZakresu(s []Swieca, okno int) []float64 {
	out := make([]float64, len(s))
	for i := range s {
		if i < okno-1 {
			out[i] = nan
			continue
		}
		hi, lo := s[i].H, s[i].L
		for j := i - okno + 1; j <= i; j++ {
			hi = math.Max(hi, s[j].H)
			lo = math.Min(lo, s[j].L)
		}
		out[i] = (hi + lo) / 2
	}
	return out
}

func ileKijun(w *Wykres) int { return w.Kijun26 }

func przesun(x []float64, k int) []float64 {
	out := make([]float64, len(x))
	for i := range x {
		if i-k >= 0 {
			out[i] = x[i-k]
		} else {
			out[i] = nan
		}
	}
	return out
}

func policzIchimoku(s []Swieca, c CfgIchimoku, atrOkres int) *Wykres {
	w := &Wykres{S: s, Kijun26: c.Kijun}
	w.Tenkan = srodekZakresu(s, c.Tenkan)
	w.Kijun = srodekZakresu(s, c.Kijun)
	spanB := srodekZakresu(s, c.SenkouB)
	spanA := make([]float64, len(s))
	for i := range s {
		spanA[i] = (w.Tenkan[i] + w.Kijun[i]) / 2
	}
	// przesunięcie jak na TradingView: kijun − 1
	w.SpanA = przesun(spanA, c.Kijun-1)
	w.SpanB = przesun(spanB, c.Kijun-1)
	w.SpanAPrzysz, w.SpanBPrzysz = spanA, spanB
	w.ATR = make([]float64, len(s))
	tr := make([]float64, len(s))
	for i := range s {
		tr[i] = s[i].H - s[i].L
		if i > 0 {
			tr[i] = math.Max(tr[i], math.Max(math.Abs(s[i].H-s[i-1].C), math.Abs(s[i].L-s[i-1].C)))
		}
		od := i - atrOkres + 1
		if od < 0 {
			od = 0
		}
		sum := 0.0
		for j := od; j <= i; j++ {
			sum += tr[j]
		}
		w.ATR[i] = sum / float64(i-od+1)
	}
	return w
}

type OcenaIch struct {
	Punkty   int
	Opis     string
	Elementy []string
}

func ocenaIchimoku(w *Wykres, k int) OcenaIch {
	n := len(w.S) - 1
	o := w.S[n]
	gora := math.Max(w.SpanA[n], w.SpanB[n])
	dol := math.Min(w.SpanA[n], w.SpanB[n])
	pkt := 0
	var opis []string
	switch {
	case o.C > gora:
		pkt++
		opis = append(opis, "cena nad chmurą")
	case o.C < dol:
		pkt--
		opis = append(opis, "cena pod chmurą")
	default:
		opis = append(opis, "cena w chmurze (konsolidacja)")
	}
	if w.Tenkan[n] > w.Kijun[n] {
		pkt++
		opis = append(opis, "Tenkan > Kijun")
	} else if w.Tenkan[n] < w.Kijun[n] {
		pkt--
		opis = append(opis, "Tenkan < Kijun")
	}
	if o.C > w.Kijun[n] {
		pkt++
		opis = append(opis, "cena nad Kijun")
	} else {
		pkt--
		opis = append(opis, "cena pod Kijun")
	}
	if len(w.S) > k {
		ref := w.S[len(w.S)-k]
		switch {
		case o.C > ref.H:
			pkt++
			opis = append(opis, "Chikou nad świecami")
		case o.C < ref.L:
			pkt--
			opis = append(opis, "Chikou pod świecami")
		default:
			opis = append(opis, "Chikou w świecach")
		}
	}
	if w.SpanAPrzysz[n] > w.SpanBPrzysz[n] {
		pkt++
		opis = append(opis, "przyszła chmura wzrostowa")
	} else if w.SpanAPrzysz[n] < w.SpanBPrzysz[n] {
		pkt--
		opis = append(opis, "przyszła chmura spadkowa")
	}
	kier := "płaska"
	if n > 3 {
		if w.Kijun[n] > w.Kijun[n-3] {
			kier = "rośnie"
		} else if w.Kijun[n] < w.Kijun[n-3] {
			kier = "spada"
		}
	}
	opis = append(opis, "Kijun "+kier)
	return OcenaIch{pkt, strings.Join(opis, ", "), opis}
}

// =============================================================================
// FALE – ZIGZAG NA KNOTACH
// =============================================================================

type Pivot struct {
	Idx  int
	Data time.Time
	Cena float64
	Typ  byte // 'H' szczyt, 'L' dołek
	Potw bool
}

func (p Pivot) Etykieta() string {
	n := "dołek"
	if p.Typ == 'H' {
		n = "szczyt"
	}
	return fmt.Sprintf("%s %s (%s)", n, p.Data.Format(fmtDaty), f5(p.Cena))
}

// Szczyt potwierdzony po cofnięciu o mnoznik × ATR. Przy równych szczytach liczy się pierwszy (rozdz. 4.1).
func zigzag(w *Wykres, mnoz float64, zamkniecia bool) ([]Pivot, string) {
	src := w.S
	s := src
	if zamkniecia { // pomiar „Z”: szczyty i dołki wyznaczane z cen zamknięcia
		s = make([]Swieca, len(src))
		for i, x := range src {
			s[i] = Swieca{x.Data, x.O, x.C, x.C, x.C}
		}
	}
	var piv []Pivot
	trend := ""
	maxI, minI := 0, 0
	for i := 1; i < len(s); i++ {
		prog := w.ATR[i] * mnoz
		switch trend {
		case "":
			if s[i].H > s[maxI].H {
				maxI = i
			}
			if s[i].L < s[minI].L {
				minI = i
			}
			if s[i].H-s[minI].L >= prog && minI < i {
				piv = append(piv, Pivot{minI, s[minI].Data, s[minI].L, 'L', true})
				trend, maxI = "wzrost", i
			} else if s[maxI].H-s[i].L >= prog && maxI < i {
				piv = append(piv, Pivot{maxI, s[maxI].Data, s[maxI].H, 'H', true})
				trend, minI = "spadek", i
			}
		case "wzrost":
			if s[i].H > s[maxI].H {
				maxI = i
			} else if s[maxI].H-s[i].L >= prog {
				piv = append(piv, Pivot{maxI, s[maxI].Data, s[maxI].H, 'H', true})
				trend, minI = "spadek", i
			}
		case "spadek":
			if s[i].L < s[minI].L {
				minI = i
			} else if s[i].H-s[minI].L >= prog {
				piv = append(piv, Pivot{minI, s[minI].Data, s[minI].L, 'L', true})
				trend, maxI = "wzrost", i
			}
		}
	}
	if trend == "wzrost" {
		piv = append(piv, Pivot{maxI, s[maxI].Data, s[maxI].H, 'H', false})
	} else if trend == "spadek" {
		piv = append(piv, Pivot{minI, s[minI].Data, s[minI].L, 'L', false})
	}
	return piv, trend
}

func potwierdzone(piv []Pivot) []Pivot {
	var out []Pivot
	for _, p := range piv {
		if p.Potw {
			out = append(out, p)
		}
	}
	return out
}

// Liczba kolejnych fal N (Sandan = 3). Fala w toku, która nie przebiła poprzedniego ekstremum, nie przerywa liczenia.
func policzFaleN(piv []Pivot, kier string) int {
	typ := byte('L')
	if kier == "wzrost" {
		typ = 'H'
	}
	var poz []int
	for i, p := range piv {
		if p.Typ == typ {
			poz = append(poz, i)
		}
	}
	licznik := 0
	for j := len(poz) - 1; j >= 0; j-- {
		p := poz[j]
		if p < 3 {
			break
		}
		teraz, poprz, kor, korPoprz := piv[p], piv[p-2], piv[p-1], piv[p-3]
		var ok bool
		if kier == "wzrost" {
			ok = teraz.Cena > poprz.Cena && kor.Cena > korPoprz.Cena
		} else {
			ok = teraz.Cena < poprz.Cena && kor.Cena < korPoprz.Cena
		}
		if !ok {
			if j == len(poz)-1 && !teraz.Potw {
				continue
			}
			break
		}
		licznik++
	}
	return licznik
}

type Fale struct {
	Struktura string
	Kierunek  string
	FaleN     int
	Sandan    bool
	Opis      string
}

func analizaFal(piv []Pivot, trend string) Fale {
	p := potwierdzone(piv)
	var sz, do []Pivot
	for _, x := range p {
		if x.Typ == 'H' {
			sz = append(sz, x)
		} else {
			do = append(do, x)
		}
	}
	if len(sz) < 2 || len(do) < 2 {
		return Fale{Struktura: "brak danych", Opis: "za mało fal do oceny"}
	}
	ws := sz[len(sz)-1].Cena > sz[len(sz)-2].Cena
	wd := do[len(do)-1].Cena > do[len(do)-2].Cena
	f := Fale{}
	switch {
	case ws && wd:
		f.Struktura, f.Kierunek = "wzrostowa (wyższe szczyty i dołki)", "wzrost"
	case !ws && !wd:
		f.Struktura, f.Kierunek = "spadkowa (niższe szczyty i dołki)", "spadek"
	case ws && !wd:
		f.Struktura = "fala Y – rozszerzająca się"
	default:
		f.Struktura = "fala P – zwężająca się"
	}
	if f.Kierunek != "" {
		f.FaleN = policzFaleN(piv, f.Kierunek)
	} else {
		f.FaleN = max(policzFaleN(piv, "wzrost"), policzFaleN(piv, "spadek"))
	}
	f.Sandan = f.FaleN >= 3
	opis := fmt.Sprintf("struktura %s; fale N z rzędu: %d", f.Struktura, f.FaleN)
	if f.FaleN >= 3 {
		opis += " – Sandan zakończony (ryzyko końca trendu)"
	} else if f.FaleN == 2 {
		opis += " – trwa trzecia fala (ostatnia w Sandan)"
	}
	bf := "—"
	if trend == "wzrost" {
		bf = "w górę"
	} else if trend == "spadek" {
		bf = "w dół"
	}
	f.Opis = opis + "; bieżąca fala: " + bf
	return f
}

// =============================================================================
// TEORIA CZASU
// =============================================================================

type Czas struct {
	HenkaDzis   []string
	SilaDzis    int
	Nadchodzace []string
	PlusDni     []int
	Taito       []string
	CyklPunktu  []string
	TaitoProj   []string
}

func dodajDniRobocze(t time.Time, n int) time.Time {
	for n > 0 {
		t = t.AddDate(0, 0, 1)
		if t.Weekday() != time.Saturday && t.Weekday() != time.Sunday && !dzienBezNotowan(t) {
			n--
		}
	}
	return t
}

type zdarzenie struct {
	idx   int
	powod string
}

// Świeca startowa jest pierwszą (A→B = 26 świec, wliczając A), więc dla liczby k: indeks = start + k − 1.
func analizaCzasu(piv []Pivot, w *Wykres, cfg Konfig) Czas {
	n := len(w.S)
	dzis := n - 1
	tol, hor := cfg.Tolerancja, cfg.HoryzontHenka
	potw := potwierdzone(piv)
	od := len(potw) - cfg.PunktyCyklu
	if od < 0 {
		od = 0
	}
	zrodla := append([]Pivot{}, potw[od:]...)
	if len(piv) > 0 && !piv[len(piv)-1].Potw {
		zrodla = append(zrodla, piv[len(piv)-1])
	}
	var zd []zdarzenie
	for _, p := range zrodla {
		for _, k := range kihonSuchi {
			if k > cfg.KihonMax {
				break
			}
			cel := p.Idx + k - 1
			if cel > dzis+hor {
				break
			}
			if cel >= dzis-tol {
				zd = append(zd, zdarzenie{cel, fmt.Sprintf("Kihon %d od %s", k, p.Etykieta())})
			}
		}
	}
	c := Czas{}
	for _, typ := range []byte{'H', 'L'} {
		var l []Pivot
		for _, p := range potw {
			if p.Typ == typ {
				l = append(l, p)
			}
		}
		if len(l) >= 2 {
			odst := l[len(l)-1].Idx - l[len(l)-2].Idx
			cel := l[len(l)-1].Idx + odst
			nazwa := "dołkami"
			if typ == 'H' {
				nazwa = "szczytami"
			}
			rytm := ""
			if len(l) >= 3 && absInt((l[len(l)-2].Idx-l[len(l)-3].Idx)-odst) <= tol {
				rytm = " – rytm potwierdzony"
			}
			c.Taito = append(c.Taito, fmt.Sprintf("odstęp między %s: %d świec%s", nazwa, odst, rytm))
			kolejny := "kolejny dołek"
			if typ == 'H' {
				kolejny = "kolejny szczyt"
			}
			if cel > dzis {
				c.TaitoProj = append(c.TaitoProj, fmt.Sprintf("%s wg rytmu ok. %s (za %d świec)", kolejny,
					dodajSwiece(w.S[dzis].Data, cel-dzis).Format(fmtDaty), cel-dzis))
			} else if cel == dzis {
				c.TaitoProj = append(c.TaitoProj, kolejny+" wg rytmu wypada dziś")
			} else {
				c.TaitoProj = append(c.TaitoProj, fmt.Sprintf("%s wg rytmu wypadał %d świec temu – rytm został zaburzony", kolejny, dzis-cel))
			}
			if cel >= dzis-tol && cel <= dzis+hor {
				zd = append(zd, zdarzenie{cel, fmt.Sprintf("Taito %d (%s)%s", odst, nazwa, rytm)})
			}
		}
	}
	if len(potw) >= 2 {
		odst := potw[len(potw)-1].Idx - potw[len(potw)-2].Idx
		cel := potw[len(potw)-1].Idx + odst
		if cel >= dzis-tol && cel <= dzis+hor {
			zd = append(zd, zdarzenie{cel, fmt.Sprintf("Taito %d (szczyt–dołek)", odst)})
		}
	}
	sort.SliceStable(zd, func(i, j int) bool { return zd[i].idx < zd[j].idx })
	widz := map[string]bool{}
	dokl := map[string]bool{}
	for _, z := range zd {
		if absInt(z.idx-dzis) <= tol && !widz[z.powod] {
			c.HenkaDzis = append(c.HenkaDzis, z.powod)
			widz[z.powod] = true
		}
		if z.idx == dzis {
			dokl[z.powod] = true
		}
		if z.idx > dzis {
			d := dodajSwiece(w.S[dzis].Data, z.idx-dzis)
			c.Nadchodzace = append(c.Nadchodzace, fmt.Sprintf("%s (+%d): %s", d.Format(fmtDaty), z.idx-dzis, z.powod))
			c.PlusDni = append(c.PlusDni, z.idx-dzis)
		}
	}
	c.SilaDzis = len(dokl)
	if len(potw) >= 2 {
		ost := potw[len(potw)-1]
		start := len(potw) - 5
		if start < 0 {
			start = 0
		}
		for _, p := range potw[start : len(potw)-1] {
			licz := ost.Idx - p.Idx + 1
			if k := klasyfikuj(licz); k.Sila >= 2 {
				c.CyklPunktu = append(c.CyklPunktu, fmt.Sprintf("%d świec od %s %s", licz, p.Etykieta(), k.Opis))
			}
		}
	}
	return c
}

// =============================================================================
// TEORIA CENY
// =============================================================================

type Cel struct {
	Nazwa string
	Cena  float64
	Jest  bool
}

// Układ A–B–C (rozdz. 5): V = B+(B−C), N = C+(B−A), E = B+(B−A), NT = C+(C−A).
func celeCenowe(a, b, c float64, kier string) map[string]Cel {
	m := map[string]Cel{
		"V":  {"V", b + (b - c), true},
		"N":  {"N", c + (b - a), true},
		"E":  {"E", b + (b - a), true},
		"NT": {"NT", c + (c - a), true},
	}
	nt := m["NT"]
	if (kier == "wzrost" && nt.Cena <= b) || (kier == "spadek" && nt.Cena >= b) {
		nt.Jest = false // NT ma sens tylko poza punktem B (rozdz. 6.1)
		m["NT"] = nt
	}
	for mn := 2; mn <= 7; mn++ {
		m[fmt.Sprintf("%dE", mn)] = Cel{fmt.Sprintf("%dE", mn), b + float64(mn)*(b-a), true}
		m[fmt.Sprintf("%dV", mn)] = Cel{fmt.Sprintf("%dV", mn), b + float64(mn)*(b-c), true}
	}
	return m
}

type Cena struct {
	Uklad          string
	Opis           string
	Kier           string
	A, B, C        Pivot
	Cele           map[string]Cel
	Glebokosc      float64
	Osiagniete     []string
	DzisOsiagniete []string
	NastepnyCel    *Cel
	Nakane         []float64
	Srednie        []Cel
	Stop           float64
	RR             float64
	JestRR         bool
	WybicieB       bool
}

func analizaCeny(piv []Pivot, trend string, w *Wykres) Cena {
	p := potwierdzone(piv)
	if len(p) < 3 {
		return Cena{}
	}
	a, b, c := p[len(p)-3], p[len(p)-2], p[len(p)-1]
	n := len(w.S) - 1
	zamk := w.S[n].C
	var kier string
	switch {
	case c.Typ == 'L' && trend == "wzrost" && c.Cena > a.Cena:
		kier = "wzrost"
	case c.Typ == 'H' && trend == "spadek" && c.Cena < a.Cena:
		kier = "spadek"
	default:
		return Cena{Uklad: "korekta w toku", Opis: "ostatni punkt: " + c.Etykieta() + "; czekaj na zakończenie korekty"}
	}
	r := Cena{Uklad: "A-B-C", Kier: kier, A: a, B: b, C: c, Stop: c.Cena}
	r.Cele = celeCenowe(a.Cena, b.Cena, c.Cena, kier)
	if b.Cena != a.Cena {
		r.Glebokosc = math.Abs(b.Cena-c.Cena) / math.Abs(b.Cena-a.Cena)
	}
	ekstr := zamk
	for i := c.Idx + 1; i <= n; i++ {
		if kier == "wzrost" {
			ekstr = math.Max(ekstr, w.S[i].H)
		} else {
			ekstr = math.Min(ekstr, w.S[i].L)
		}
	}
	o := w.S[n]
	for _, nz := range []string{"NT", "V", "N", "E", "2V", "2E", "3V", "3E", "4V", "4E"} {
		cel := r.Cele[nz]
		if !cel.Jest {
			continue
		}
		if (kier == "wzrost" && ekstr >= cel.Cena) || (kier == "spadek" && ekstr <= cel.Cena) {
			r.Osiagniete = append(r.Osiagniete, nz)
		}
		if o.L <= cel.Cena && cel.Cena <= o.H {
			r.DzisOsiagniete = append(r.DzisOsiagniete, nz)
		}
	}
	var przed []Cel
	var wart []float64
	for _, nz := range []string{"NT", "V", "N", "E"} {
		cel := r.Cele[nz]
		if !cel.Jest || pominCel(nz, r.Glebokosc) {
			continue
		}
		wart = append(wart, cel.Cena)
		if (kier == "wzrost" && cel.Cena > zamk) || (kier == "spadek" && cel.Cena < zamk) {
			przed = append(przed, cel)
		}
	}
	sort.Slice(przed, func(i, j int) bool { return math.Abs(przed[i].Cena-zamk) < math.Abs(przed[j].Cena-zamk) })
	// zasięgi średnie wg instrukcji: (N+E)/2, (V+E)/2, (V+N)/2, (E+NT)/2, (N+NT)/2, (V+NT)/2
	for _, para := range [][2]string{{"N", "E"}, {"V", "E"}, {"V", "N"}, {"E", "NT"}, {"N", "NT"}, {"V", "NT"}} {
		c1, c2 := r.Cele[para[0]], r.Cele[para[1]]
		if c1.Jest && c2.Jest {
			r.Srednie = append(r.Srednie, Cel{"(" + para[0] + "+" + para[1] + ")/2", (c1.Cena + c2.Cena) / 2, true})
		}
	}
	for _, sr := range r.Srednie {
		r.Nakane = append(r.Nakane, sr.Cena)
	}
	_ = wart
	if len(przed) > 0 {
		r.NastepnyCel = &przed[0]
		if ryz := math.Abs(zamk - r.Stop); ryz > 0 {
			r.RR = math.Abs(przed[0].Cena-zamk) / ryz
			r.JestRR = true
		}
	}
	if kier == "wzrost" {
		r.WybicieB = zamk > b.Cena
	} else {
		r.WybicieB = zamk < b.Cena
	}
	return r
}

// =============================================================================
// OCENA
// =============================================================================

type Wynik struct {
	Symbol, Grupa string
	Data          time.Time
	Zamkniecie    float64
	Sygnal        string
	Punkty        int
	Ich           OcenaIch
	Fale          Fale
	Czas          Czas
	Cena          Cena
	Uwagi         []string
	SVG           string
	Trend         string
	Plan          Plan
	TV            string
	Zrodlo        string
	IWM           AnalizaIWM
	Decyzja       Decyzja
	H4            PotwH4
	Scen          []Scenariusz
	wyk           *Wykres
}

func ocen(sym, grupa string, w *Wykres, piv []Pivot, trend string, cfg Konfig) Wynik {
	ich := ocenaIchimoku(w, cfg.Ichimoku.Kijun)
	fale := analizaFal(piv, trend)
	czas := analizaCzasu(piv, w, cfg)
	cena := analizaCeny(piv, trend, w)
	iwm := analizaIWM(sym, w, piv, fale, cena, cfg)
	var uwagi []string
	kier := cena.Kier
	if kier == "" {
		kier = fale.Kierunek
	}
	znak := 0
	if kier == "wzrost" {
		znak = 1
	} else if kier == "spadek" {
		znak = -1
	}
	pkt := 0
	if znak != 0 {
		pkt += max(0, ich.Punkty*znak)
		if fale.Kierunek == kier {
			pkt += 2
		}
		if cena.Uklad == "A-B-C" {
			pkt++
			if cena.WybicieB {
				pkt++
				uwagi = append(uwagi, "zamknięcie poza punktem B – fala N potwierdzona")
			}
		}
		if fale.Sandan {
			pkt -= 3
			uwagi = append(uwagi, "Sandan zakończony – późna faza trendu, nowe wejście ryzykowne")
		}
		if cena.Uklad == "A-B-C" && len(czas.CyklPunktu) > 0 {
			pkt++
		}
		if cena.JestRR && cena.RR >= cfg.MinRR {
			pkt++
		} else if cena.JestRR {
			uwagi = append(uwagi, fmt.Sprintf("niski stosunek zysk/ryzyko do najbliższego celu (%.2f)", cena.RR))
		}
		// nogi Kyushu – „termometr” kierunku
		if k := iwm.Kyushu; k.Jest {
			if (k.Kolor == "biały") == (znak > 0) {
				pkt++
			} else {
				pkt--
				uwagi = append(uwagi, "nogi Kyushu przeciwne do kierunku – wejście przemyśl dwukrotnie")
			}
		}
		// interwał tygodniowy
		if t := iwm.Tydzien; t.Jest {
			switch {
			case t.Kier == kier:
				pkt++
			case t.Kier != "":
				pkt--
				uwagi = append(uwagi, "wyższy interwał ("+nazwaWyzszego()+") wskazuje kierunek przeciwny – ruch może być tylko korektą większego trendu")
			}
		}
		if iwm.Warunki.Jest && iwm.Warunki.Pewna {
			pkt -= 2
		}
		// Box Range – konsolidacja
		if bx := iwm.Box; bx.Jest {
			zm := w.S[len(w.S)-1].C
			switch bx.polozenie(zm, kier) {
			case 1:
				pkt++
				uwagi = append(uwagi, fmt.Sprintf("wybicie z konsolidacji (Box Range %s–%s, %d świec) w kierunku trendu", f5(bx.Dol), f5(bx.Gora), bx.Swiec))
			case 0:
				pkt -= 2
				uwagi = append(uwagi, fmt.Sprintf("cena w konsolidacji (Box Range %s–%s od %d świec) – sygnały w boksie są zawodne, czekaj na wybicie", f5(bx.Dol), f5(bx.Gora), bx.Swiec))
			}
		}
		// czas ważniejszy niż cena (Kei): dzień zmiany przy świeżym punkcie C
		if cena.Uklad == "A-B-C" && len(w.S)-1-cena.C.Idx <= 3 && czas.SilaDzis >= 2 {
			pkt++
			uwagi = append(uwagi, fmt.Sprintf("dziś dzień zmiany (zgodne %d metody czasu), a korekta skończyła się przed chwilą (punkt C) – czas potwierdza wejście", czas.SilaDzis))
		}
		if cena.Uklad == "A-B-C" && len(czas.CyklPunktu) >= 2 {
			pkt++
		}
	}
	syg := "brak"
	falaZakonczona := iwm.Warunki.Jest && iwm.Warunki.Pewna
	if znak != 0 && pkt >= cfg.ProgOkazji && !fale.Sandan && !falaZakonczona {
		if cena.JestRR && cena.RR >= cfg.MinRR {
			if znak > 0 {
				syg = "KUPNO"
			} else {
				syg = "SPRZEDAŻ"
			}
		} else {
			syg = "TREND"
			uwagi = append(uwagi, "trend zgodny z metodą, ale wejście spóźnione – czekaj na korektę i nowy punkt C")
		}
	}
	switch {
	case falaZakonczona && iwm.Warunki.Swiezy:
		if syg == "brak" || syg == "TREND" {
			syg = "REALIZACJA ZYSKU"
		} else {
			syg += " / UWAGA"
		}
		uwagi = append(uwagi, "fala N spełnia trzy warunki zakończenia (czas T, czas A–D, zasięg ceny) – wysokie ryzyko zwrotu")
	case len(cena.DzisOsiagniete) > 0 && czas.SilaDzis > 0:
		if syg == "brak" || syg == "TREND" {
			syg = "REALIZACJA ZYSKU"
		} else {
			syg += " / UWAGA"
		}
		uwagi = append(uwagi, fmt.Sprintf("dziś osiągnięty cel %s w dniu Henka-Bi – możliwy zwrot", strings.Join(cena.DzisOsiagniete, ", ")))
	case syg == "brak" && cena.Uklad == "A-B-C" && len(czas.HenkaDzis) > 0 && pkt >= cfg.ProgOkazji-2:
		syg = "OBSERWUJ"
		uwagi = append(uwagi, "dziś Henka-Bi przy aktywnym układzie – obserwuj reakcję ceny")
	case syg == "brak" && fale.Kierunek != "" && cena.Uklad == "korekta w toku" && len(czas.Nadchodzace) > 0:
		zn := 1
		if fale.Kierunek == "spadek" {
			zn = -1
		}
		if ich.Punkty*zn >= 3 {
			syg = "OBSERWUJ"
			uwagi = append(uwagi, "korekta w trendzie i zbliża się Henka-Bi – szukaj końca korekty (punkt C)")
		}
	}
	if strings.HasPrefix(fale.Struktura, "fala P") || strings.HasPrefix(fale.Struktura, "fala Y") {
		uwagi = append(uwagi, "konsolidacja (fala P/Y) – wybicie zwykle zgodne z wcześniejszym trendem")
	}
	n := len(w.S) - 1
	plan := zaplanuj(w, piv, ich, fale, cena, czas, syg, iwm)
	return Wynik{sym, grupa, w.S[n].Data, w.S[n].C, syg, pkt, ich, fale, czas, cena, uwagi, "", trend, plan, "", "", iwm, Decyzja{}, PotwH4{}, nil, w}
}

// =============================================================================
// WYKRES SVG
// =============================================================================

// =============================================================================
// RAPORT
// =============================================================================

func f5(v float64) string {
	a := math.Abs(v)
	switch {
	case a < 10:
		return strconv.FormatFloat(v, 'f', 5, 64)
	case a < 1000:
		return strconv.FormatFloat(v, 'f', 3, 64)
	default:
		return strconv.FormatFloat(v, 'f', 1, 64)
	}
}

func opisCen(c Cena) string {
	if c.Uklad != "A-B-C" {
		if c.Opis != "" {
			return c.Opis
		}
		return "brak układu A–B–C"
	}
	var cz []string
	for _, nz := range []string{"NT", "V", "N", "E"} {
		if c.Cele[nz].Jest {
			cz = append(cz, nz+" "+f5(c.Cele[nz].Cena))
		}
	}
	gl := "płytka → NT/N/E"
	if c.Glebokosc >= 0.5 {
		gl = "głęboka → V"
	}
	s := fmt.Sprintf("%s: A %s, B %s, C %s; korekta %.0f%% (%s); cele: %s",
		c.Kier, f5(c.A.Cena), f5(c.B.Cena), f5(c.C.Cena), c.Glebokosc*100, gl, strings.Join(cz, ", "))
	if len(c.Srednie) > 0 {
		var nk []string
		for _, sr := range c.Srednie {
			nk = append(nk, sr.Nazwa+" "+f5(sr.Cena))
		}
		s += "; zasięgi średnie: " + strings.Join(nk, ", ")
	}
	if len(c.Osiagniete) > 0 {
		s += "; osiągnięte: " + strings.Join(c.Osiagniete, ", ")
	}
	if c.NastepnyCel != nil {
		s += fmt.Sprintf("; najbliższy cel: %s %s", c.NastepnyCel.Nazwa, f5(c.NastepnyCel.Cena))
	}
	s += "; stop za C: " + f5(c.Stop)
	if c.JestRR {
		s += fmt.Sprintf("; zysk/ryzyko %.2f", c.RR)
	}
	return s
}

var kolejnoscSyg = map[string]int{"KUPNO": 0, "SPRZEDAŻ": 0, "KUPNO / UWAGA": 1, "SPRZEDAŻ / UWAGA": 1,
	"REALIZACJA ZYSKU": 2, "OBSERWUJ": 3, "TREND": 4, "brak": 9}

const stylHTML = `body{font-family:Segoe UI,Arial,sans-serif;max-width:1100px;margin:24px auto;padding:0 16px;color:#222}
h1{font-size:22px}h2{font-size:18px;border-bottom:1px solid #ddd;padding-bottom:4px;margin-top:30px}
h3{font-size:15px;margin:22px 0 4px}li{margin:2px 0;font-size:14px}p{font-size:14px}
table{border-collapse:collapse;font-size:13px;width:100%}th,td{border:1px solid #ddd;padding:4px 6px;text-align:left}
th{background:#f3f3f3}tr.kup{background:#e8f5e9}tr.sprz{background:#ffebee}tr.obs{background:#fff8e1}
.syg{display:inline-block;padding:1px 8px;border-radius:10px;font-size:13px;color:#fff;background:#757575}
.syg.kup{background:#2e7d32}.syg.sprz{background:#c62828}.syg.obs{background:#ef6c00}`

func klasaSyg(s string) string {
	switch {
	case strings.HasPrefix(s, "KUPNO"):
		return "kup"
	case strings.HasPrefix(s, "SPRZEDAŻ"):
		return "sprz"
	case s == "REALIZACJA ZYSKU" || s == "OBSERWUJ":
		return "obs"
	}
	return ""
}

func raportHTML(wyniki []Wynik, bledy []string, cfg Konfig, teraz time.Time, dodatki string) string {
	e := html.EscapeString
	var b strings.Builder
	fmt.Fprintf(&b, "<!DOCTYPE html><html lang='pl'><head><meta charset='utf-8'><title>Skaner Ichimoku %s</title><style>%s%s</style></head><body>",
		teraz.Format("2006-01-02"), stylHTML, stylObjasnien+stylKarty+stylV3+stylK42+stylPlan+stylPocz+stylSyt+stylMakro)
	fmt.Fprintf(&b, "<h1>Skaner Ichimoku %s – raport z %s</h1>", etykietaInterwalu(), teraz.Format("2006-01-02 15:04"))
	if jestH4() {
		b.WriteString("<p class='mn'>Interwał: H4 (świece 4h). Wersję dzienną wybierzesz przełącznikiem „D1 · dzienny” u góry okna.</p>")
	} else {
		pot := "wyłączone"
		if cfg.PotwierdzenieH4 {
			pot = "włączone"
		}
		fmt.Fprintf(&b, "<p class='mn'>Interwał: D1 (świece dzienne), potwierdzenie wejścia z H4: %s. Wersję 4h wybierzesz przełącznikiem „H4 · 4 godziny” u góry okna.</p>", pot)
	}
	fmt.Fprintf(&b, "<p>Przeanalizowano %d instrumentów. Próg okazji: %d pkt. Skaner wskazuje sytuacje zgodne z metodą – to nie jest rekomendacja inwestycyjna.</p>",
		len(wyniki), cfg.ProgOkazji)
	b.WriteString(legendaHTML)
	b.WriteString(przelacznikObjasnien)
	b.WriteString(trybHTML(cfg))
	b.WriteString(dodatki)
	b.WriteString("<div class='pelne'><h2 class='podzial'>Pełna analiza</h2>")
	b.WriteString("<script>window.TV_INTERWAL='" + tvInterwal() + "';</script>")
	b.WriteString(skryptTV)

	sekcje := []struct {
		tytul string
		war   func(Wynik) bool
	}{
		{"Okazje", func(w Wynik) bool {
			return strings.HasPrefix(w.Sygnal, "KUPNO") || strings.HasPrefix(w.Sygnal, "SPRZEDAŻ")
		}},
		{"Realizacja zysku / możliwy zwrot", func(w Wynik) bool { return w.Sygnal == "REALIZACJA ZYSKU" }},
		{"Do obserwacji", func(w Wynik) bool { return w.Sygnal == "OBSERWUJ" }},
	}
	for _, sk := range sekcje {
		var l []Wynik
		for _, w := range wyniki {
			if sk.war(w) {
				l = append(l, w)
			}
		}
		sort.SliceStable(l, func(i, j int) bool { return l[i].Punkty > l[j].Punkty })
		fmt.Fprintf(&b, "<h2>%s (%d)</h2>", sk.tytul, len(l))
		if len(l) == 0 {
			b.WriteString("<p>Brak.</p>")
		}
		for _, w := range l {
			fmt.Fprintf(&b, "<h3>%s <small>(%s)</small> <span class='syg %s'>%s</span> %d pkt</h3>",
				e(w.Symbol), e(w.Grupa), klasaSyg(w.Sygnal), e(w.Sygnal), w.Punkty)
			b.WriteString(blokSzczegolow(w))
		}
	}
	var trend []Wynik
	for _, w := range wyniki {
		if w.Sygnal == "TREND" {
			trend = append(trend, w)
		}
	}
	sort.SliceStable(trend, func(i, j int) bool { return trend[i].Punkty > trend[j].Punkty })
	fmt.Fprintf(&b, "<h2>Trend trwa – czekaj na korektę (%d)</h2>", len(trend))
	if len(trend) == 0 {
		b.WriteString("<p>Brak.</p>")
	} else {
		b.WriteString("<table><tr><th>Symbol</th><th>Kierunek</th><th>Zamknięcie</th><th>Punkt C (stop)</th><th>Najbliższy cel</th><th>Pkt</th></tr>")
		for _, w := range trend {
			cel := "—"
			if w.Cena.NastepnyCel != nil {
				cel = w.Cena.NastepnyCel.Nazwa + " " + f5(w.Cena.NastepnyCel.Cena)
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d</td></tr>",
				e(w.Symbol), w.Cena.Kier, f5(w.Zamkniecie), f5(w.Cena.Stop), cel, w.Punkty)
		}
		b.WriteString("</table>")
	}
	b.WriteString("<h2>Wszystkie instrumenty</h2><table><tr><th>Symbol</th><th>Grupa</th><th>Zamknięcie</th><th>Sygnał</th><th>Pkt</th><th>Fale</th><th>Henka-Bi dziś</th></tr>")
	posort := append([]Wynik{}, wyniki...)
	sort.SliceStable(posort, func(i, j int) bool {
		ki, kj := kolejnoscSyg[posort[i].Sygnal], kolejnoscSyg[posort[j].Sygnal]
		if ki != kj {
			return ki < kj
		}
		return posort[i].Punkty > posort[j].Punkty
	})
	for _, w := range posort {
		hb := "—"
		if len(w.Czas.HenkaDzis) > 0 {
			hb = "tak"
		}
		fmt.Fprintf(&b, "<tr class='%s'><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d</td><td>%s, N=%d</td><td>%s</td></tr>",
			klasaSyg(w.Sygnal), e(w.Symbol), e(w.Grupa), f5(w.Zamkniecie), e(w.Sygnal), w.Punkty, e(w.Fale.Struktura), w.Fale.FaleN, hb)
	}
	b.WriteString("</table>")
	b.WriteString("<h2>Szczegóły pozostałych instrumentów</h2><p>Kliknij nazwę, żeby rozwinąć opis i przykładowy plan.</p>")
	for _, w := range posort {
		if w.Sygnal != "TREND" && w.Sygnal != "brak" {
			continue
		}
		fmt.Fprintf(&b, "<details class='ins'><summary><b>%s</b> (%s) – %s, %d pkt</summary>", e(w.Symbol), e(w.Grupa), e(w.Sygnal), w.Punkty)
		b.WriteString(blokSzczegolow(w))
		b.WriteString("</details>")
	}
	if len(bledy) > 0 {
		b.WriteString("<h2>Błędy pobierania</h2><ul>")
		for _, x := range bledy {
			fmt.Fprintf(&b, "<li>%s</li>", e(x))
		}
		b.WriteString("</ul>")
	}
	b.WriteString("</div>")
	fmt.Fprintf(&b, "<p style='color:#888;font-size:12px'>Skaner Ichimoku %s · dane: Yahoo Finance (nieoficjalne, możliwe opóźnienia i braki)</p></body></html>", wersja)
	return b.String()
}

func zapiszCSV(wyniki []Wynik, plik string) error {
	f, err := os.Create(plik)
	if err != nil {
		return err
	}
	defer f.Close()
	f.WriteString("\ufeff")
	z := csv.NewWriter(f)
	z.Comma = ';'
	z.Write([]string{"symbol", "grupa", "data", "zamkniecie", "sygnal", "punkty", "ichimoku_pkt", "struktura", "fale_n", "sandan",
		"uklad", "kierunek", "A", "B", "C", "NT", "V", "N", "E", "najblizszy_cel", "stop", "zysk_ryzyko",
		"henka_bi_dzis", "nadchodzace_henka_bi", "uwagi",
		"plan", "plan_kierunek", "plan_wejscie", "plan_sl", "plan_tp1", "plan_tp2", "plan_tp3",
		"decyzja", "zlecenie", "loty", "wazne_do", "potwierdzenie_h4", "scenariusz"})
	for _, w := range wyniki {
		c := w.Cena
		abc := c.Uklad == "A-B-C"
		pole := func(fn func() string) string {
			if abc {
				return fn()
			}
			return ""
		}
		cel := func(nz string) string {
			return pole(func() string {
				if c.Cele[nz].Jest {
					return f5(c.Cele[nz].Cena)
				}
				return ""
			})
		}
		nd := w.Czas.Nadchodzace
		if len(nd) > 5 {
			nd = nd[:5]
		}
		z.Write([]string{
			w.Symbol, w.Grupa, w.Data.Format(fmtDaty), f5(w.Zamkniecie), w.Sygnal, strconv.Itoa(w.Punkty),
			strconv.Itoa(w.Ich.Punkty), w.Fale.Struktura, strconv.Itoa(w.Fale.FaleN), strconv.FormatBool(w.Fale.Sandan),
			c.Uklad, c.Kier,
			pole(func() string { return f5(c.A.Cena) }), pole(func() string { return f5(c.B.Cena) }), pole(func() string { return f5(c.C.Cena) }),
			cel("NT"), cel("V"), cel("N"), cel("E"),
			pole(func() string {
				if c.NastepnyCel != nil {
					return c.NastepnyCel.Nazwa + " " + f5(c.NastepnyCel.Cena)
				}
				return ""
			}),
			pole(func() string { return f5(c.Stop) }),
			pole(func() string {
				if c.JestRR {
					return fmt.Sprintf("%.2f", c.RR)
				}
				return ""
			}),
			strings.Join(w.Czas.HenkaDzis, " | "), strings.Join(nd, " | "), strings.Join(w.Uwagi, " | "),
			w.Plan.Tytul, w.Plan.Kier, planPole(w.Plan, 0), planPole(w.Plan, 1), planPole(w.Plan, 2), planPole(w.Plan, 3), planPole(w.Plan, 4),
			w.Decyzja.Akcja, w.Decyzja.Zlecenie, fmt.Sprintf("%.2f", w.Decyzja.Loty), w.Decyzja.WazneDo, w.H4.Stan, strings.TrimPrefix(w.Decyzja.Scen, " · "),
		})
	}
	z.Flush()
	return z.Error()
}

func planPole(p Plan, i int) string {
	if !p.Jest {
		return ""
	}
	switch i {
	case 0:
		return f5(p.Wejscie)
	case 1:
		return f5(p.SL)
	}
	if k := i - 2; k < len(p.TP) {
		return p.TP[k].Nazwa + " " + f5(p.TP[k].Cena)
	}
	return ""
}

func wyslijEmail(cfg Konfig, temat, tresc string) error {
	e := cfg.Email
	haslo := os.Getenv(e.ZmiennaHasla)
	var auth smtp.Auth
	if e.Login != "" {
		auth = smtp.PlainAuth("", e.Login, haslo, e.Serwer)
	}
	naglowki := "From: " + e.Nadawca + "\r\nTo: " + strings.Join(e.Odbiorcy, ", ") +
		"\r\nSubject: =?UTF-8?B?" + b64.StdEncoding.EncodeToString([]byte(temat)) + "?=\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n"
	return smtp.SendMail(fmt.Sprintf("%s:%d", e.Serwer, e.Port), auth, e.Nadawca, e.Odbiorcy, []byte(naglowki+tresc))
}

// =============================================================================
// PRZEBIEG
// =============================================================================

func katalogProgramu() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func strefa(cfg Konfig) *time.Location {
	loc, err := time.LoadLocation(cfg.StrefaCzasowa)
	if err != nil {
		return time.Local
	}
	return loc
}

func skanuj(cfg Konfig, baza, csvDir string) (string, error) {
	teraz := time.Now().In(strefa(cfg))
	kat := cfg.KatalogRaportow
	if !filepath.IsAbs(kat) {
		kat = filepath.Join(baza, kat)
	}
	podkat := teraz.Format("2006-01-02")
	if jestH4() { // kilka skanów dziennie – osobny folder na każdy
		podkat = "H4_" + teraz.Format("2006-01-02_1504")
	}
	kat = filepath.Join(kat, podkat)
	if cfg.KalendarzMakro && csvDir == "" && !jestStart() {
		wczytajKalendarz(baza, time.Now())
	}
	if err := os.MkdirAll(kat, 0o755); err != nil {
		return "", err
	}
	var wyniki []Wynik
	var bledy []string
	ic := cfg.Ichimoku
	kursy := noweKursy(cfg, csvDir)
	daneSym := map[string][]Swieca{}
	pivSym := map[string][]Pivot{} // do ponownego rysowania wykresu z poziomami decyzji
	ileWyk := cfg.WykresSesje
	if ileWyk < 40 {
		ileWyk = 120
	}
	for _, grupa := range kolejnoscGrup(cfg) {
		for _, sym := range cfg.Instrumenty[grupa] {
			dane, zrodlo, err := pobierzDane(sym, cfg, csvDir, time.Now())
			if err == nil && len(dane) < ic.SenkouB+ic.Kijun+10 {
				err = fmt.Errorf("za mało świec (%d)", len(dane))
			}
			if err != nil {
				bledy = append(bledy, fmt.Sprintf("%s: %v", sym, err))
				log.Printf("%-10s BŁĄD: %v", sym, err)
				continue
			}
			ustawSwieta(wykryjSwieta(dane, cfg.DniBezNotowan))
			w := policzIchimoku(dane, ic, cfg.ZigzagATROkres)
			piv, trend := zigzag(w, cfg.ZigzagATRMnoz, strings.EqualFold(cfg.Pomiar, "Z"))
			wy := ocen(sym, grupa, w, piv, trend, cfg)
			if cfg.Wykresy {
				ile := cfg.WykresSesje
				if ile < 40 {
					ile = 120
				}
				wy.SVG = rysujSVG(&wy, w, piv, ile)
			}
			if cfg.TVWykres {
				wy.TV = symbolTV(sym, cfg.TVGielda)
			}
			wy.Zrodlo = zrodlo
			daneSym[sym] = dane
			pivSym[sym] = piv
			kursy.dodaj(sym, wy.Zamkniecie)
			if !jestH4() && cfg.PotwierdzenieH4 {
				if h, err := analizaH4(sym, grupa, cfg, csvDir, time.Now()); err == nil {
					wy.H4 = potwierdzenieH4(&wy, h, cfg)
				} else {
					log.Printf("%-10s H4: %v", sym, err)
				}
			}
			wyniki = append(wyniki, wy)
			log.Printf("%-10s %-18s %3d pkt  %s", sym, wy.Sygnal, wy.Punkty, wy.Fale.Struktura)
		}
	}
	if jestStart() { // Ichimoku Start: tylko podstawy – bez decyzji, dziennika i powiadomień
		plik := filepath.Join(kat, "raport.html")
		if err := os.WriteFile(plik, []byte(raportStartHTML(wyniki, bledy, cfg, teraz)), 0o644); err != nil {
			return "", err
		}
		log.Printf("Raport zapisany: %s", plik)
		return plik, nil
	}
	sily := silaWalut(wyniki, cfg)
	mSil := mapaSil(sily)
	cfgLot := cfg // w trybie początkującym ryzyko najwyżej 0,5% na transakcję
	if cfg.TrybPoczatkujacy {
		cfgLot.RyzykoProc = ryzykoPocz(cfg)
	}
	wgSym := map[string]*Wynik{}
	for i := range wyniki {
		w := &wyniki[i]
		wgSym[w.Symbol] = w
		w.Decyzja = decyzja(w, cfg) // najpierw decyzja – lista kontrolna korzysta z jej poziomów (wejście z H4)
		w.Scen = scenariusze(w, cfg, mSil)
		wielkoscPozycji(&w.Decyzja, w.Symbol, cfgLot, kursy)
		// wejście z H4: wykres pokazuje te same poziomy co karta i zlecenie (nie plan D1)
		if d := w.Decyzja; cfg.Wykresy && d.Poziomy && strings.Contains(d.Zrodlo, "H4") && w.wyk != nil {
			kopia := *w
			kopia.Plan.Jest, kopia.Plan.Wejscie, kopia.Plan.SL, kopia.Plan.TP = true, d.Cena, d.SL, d.TP
			w.SVG = rysujSVG(&kopia, w.wyk, pivSym[w.Symbol], ileWyk)
		}
		d := &w.Decyzja
		if best, ok := scenDlaDecyzji(w); ok && d.Akcja != "NIC" && d.Akcja != "ZAMKNIJ CZĘŚĆ" {
			d.Scen = fmt.Sprintf(" · %s %d/%d", best.Nazwa, best.Spelnione, best.Wszystkie)
		}
		if d.Akcja != "NIC" && d.Akcja != "ZAMKNIJ CZĘŚĆ" {
			kier := d.Kier
			if kier == "" {
				kier = kierWyniku(w)
			}
			if (d.Akcja == "KUP" || d.Akcja == "SPRZEDAJ") && !jestStart() {
				if mk := ostrzezenieMakro(w.Symbol, time.Now(), 24); mk != "" {
					d.Uwaga = strings.TrimPrefix(d.Uwaga+"; UWAGA: ważna publikacja w ciągu 24 h – "+mk, "; ")
				}
			}
			if r, ok := roznicaSil(w.Symbol, kier, mSil); ok {
				switch {
				case r >= 3:
					d.Uwaga = strings.TrimPrefix(d.Uwaga+"; zgodne z siłą walut", "; ")
				case r <= -3:
					d.Uwaga = strings.TrimPrefix(d.Uwaga+fmt.Sprintf("; UWAGA: przeciw sile walut (%+.1f)", r), "; ")
				}
			}
		}
	}
	bezPozycjiDoZamkniecia(wyniki, baza)
	ostatnieWyniki = wyniki
	// dziennik sygnałów i zdarzenia do powiadomień
	var zdarzenia []string
	maks := cfg.MaksSwiecPozycji
	if maks <= 0 {
		maks = 60
		if jestH4() {
			maks = 90
		}
	}
	var pozycje []Pozycja
	zrodloEksp := "otwarte sygnały z dziennika"
	dziennikCzesc := ""
	if cfg.Sledzenie {
		dz := wczytajDziennik(baza)
		for i := range dz.Pozycje {
			if dz.Pozycje[i].Otwarta {
				zdarzenia = append(zdarzenia, dz.Pozycje[i].aktualizuj(daneSym[dz.Pozycje[i].Symbol], maks)...)
			}
		}
		for i := range dz.Pozycje {
			p := &dz.Pozycje[i]
			w := wgSym[p.Symbol]
			if p.Otwarta && w != nil && (w.Decyzja.Akcja == "KUP" || w.Decyzja.Akcja == "SPRZEDAJ") && przeciwny(p.Kier, w.Decyzja.Kier) && w.Data.After(p.DataSygnalu) {
				zdarzenia = append(zdarzenia, p.zamknijPoCenie(w.Zamkniecie, w.Data, "sygnał przeciwny"))
			}
		}
		zdarzenia = append(zdarzenia, zdarzeniaDecyzji(wyniki, dz)...)
		zdarzenia = append(zdarzenia, dodajDoDziennika(dz, wyniki, cfg)...)
		if err := dz.zapisz(); err != nil {
			log.Printf("Nie zapisano dziennika: %v", err)
		}
		for i := range dz.Pozycje {
			if dz.Pozycje[i].Otwarta {
				prowadzenie(&dz.Pozycje[i], wgSym[dz.Pozycje[i].Symbol], maks)
			}
		}
		pozycje = dz.Pozycje
		dziennikCzesc = dziennikHTML(dz, teraz)
	} else {
		dz := wczytajDziennik(baza) // tylko stan decyzji – żeby powiadomienia były wyłącznie o zmianach
		zdarzenia = zdarzeniaDecyzji(wyniki, dz)
		if err := dz.zapisz(); err != nil {
			log.Printf("Nie zapisano stanu decyzji: %v", err)
		}
		zrodloEksp = "dzisiejsze decyzje KUP/SPRZEDAJ (dziennik wyłączony)"
		for _, w := range wyniki {
			if dc := w.Decyzja; (dc.Akcja == "KUP" || dc.Akcja == "SPRZEDAJ") && dc.Poziomy {
				pozycje = append(pozycje, nowaPozycja(w.Symbol, dc, w.Data))
			}
		}
	}
	// rejestr sytuacji do handlu w tygodniu (D1): co nowe, co trwa, co przestało być aktualne
	sytCzesc, makroCz := "", ""
	if !jestH4() && len(wyniki) > 0 {
		ostD := wyniki[0].Data
		for _, w := range wyniki {
			if w.Data.After(ostD) {
				ostD = w.Data
			}
		}
		t1, _ := tygodnieOd(dodajSwiece(ostD, 1))
		rej := wczytajRejestr(baza)
		biez, powody := biezaceSytuacje(wyniki, pozycje, cfgLot, mSil)
		nowe := rej.aktualizuj(biez, powody, t1, ostD, teraz)
		if err := rej.zapisz(); err != nil {
			log.Printf("Nie zapisano rejestru sytuacji: %v", err)
		}
		ostatnioNowe, ostatniRejestr = nowe, rej
		dopiszHistorie(baza, nowe)
		zapiszDniZmiany(baza, wyniki)
		for _, s := range nowe {
			log.Printf("%s: %s", tytulSytuacji(s), opisSytuacji(s))
			if cfg.TrybPoczatkujacy { // w pełnym trybie powiadamia już zmiana decyzji
				z := "🆕 " + tytulSytuacji(s) + ": " + html_(opisSytuacji(s))
				if s.Uwaga != "" {
					z += "\n<i>" + html_(s.Uwaga) + "</i>"
				}
				zdarzenia = append(zdarzenia, z)
			}
		}
		sytCzesc = sytuacjeHTML(rej, t1, ostD)
		makroCz = makroHTML(t1.od.Add(-6*time.Hour), t1.do.AddDate(0, 0, 1))
	}
	planCzesc := ""
	if !jestH4() {
		planCzesc = planTygodniaHTML(wyniki, pozycje, cfg, teraz)
		if cfg.TrybPoczatkujacy { // okienko planu: pomysł tygodnia i plan tylko dla par początkującego
			pary := paryPoczatkujacego(cfg)
			var wp []Wynik
			for _, w := range wyniki {
				if pary[w.Symbol] {
					wp = append(wp, w)
				}
			}
			planCzesc = poczatkujacyHTML(wyniki, pozycje, cfgLot, mSil) + planTygodniaHTML(wp, pozycje, cfgLot, teraz)
		}
		strona := "<!DOCTYPE html><html lang='pl'><head><meta charset='utf-8'><meta name='viewport' content='width=device-width, initial-scale=1'><title>Plan tygodnia</title><style>" +
			stylHTML + stylObjasnien + stylKarty + stylPlan + stylPocz + stylV3 + stylSyt + stylMakro + "body{padding:4px 18px}#plan{display:none}.plan{border:0;box-shadow:none;padding:0}</style></head><body>" + sytCzesc + planCzesc + makroCz + "</body></html>"
		if err := os.WriteFile(filepath.Join(kat, "plan_tygodnia.html"), []byte(strona), 0o644); err != nil {
			log.Printf("Nie zapisano planu tygodnia: %v", err)
		}
	}
	dodatki := kartaV42HTML(wyniki, cfgLot) + planTygodniaPelny(planCzesc, cfg) + silaHTML(sily, ekspozycja(pozycje), wyniki, cfg, zrodloEksp) +
		dziennikCzesc + kalendarzHTML(wyniki, pozycje, maks)
	if cfg.TrybPoczatkujacy && !jestH4() {
		dodatki = poczatkujacyHTML(wyniki, pozycje, cfgLot, mSil) + "<div class='zaaw-widok'>" + dodatki + "</div>"
	}
	dodatki = sytCzesc + makroCz + dodatki
	tresc := raportHTML(wyniki, bledy, cfg, teraz, dodatki)
	plikHTML := filepath.Join(kat, "raport.html")
	if err := os.WriteFile(plikHTML, []byte(tresc), 0o644); err != nil {
		return "", err
	}
	if err := zapiszCSV(wyniki, filepath.Join(kat, "wyniki.csv")); err != nil {
		log.Printf("Nie zapisano CSV: %v", err)
	}
	log.Printf("Raport zapisany: %s", plikHTML)
	if cfg.Telegram.Wlaczony && !telegramZTegoMiejsca(cfg) {
		log.Printf("Telegram: na komputerze wyłączony – powiadomienia wysyła chmura GitHub (Ustawienia → „także z tego komputera”).")
	}
	if telegramZTegoMiejsca(cfg) {
		if len(zdarzenia) > 0 {
			tekst := fmt.Sprintf("<b>Skaner Ichimoku %s · %s</b>\n%s", etykietaInterwalu(), teraz.Format("2006-01-02 15:04"), strings.Join(zdarzenia, "\n"))
			if err := wyslijTelegram(cfg, tekst); err != nil {
				log.Printf("Telegram: %v", err)
			} else {
				log.Printf("Telegram: wysłano %d zdarzeń.", len(zdarzenia))
			}
			if cfg.Telegram.WyslijRaport {
				if err := wyslijTelegramPlik(cfg, plikHTML, "Raport "+etykietaInterwalu()+" "+teraz.Format("2006-01-02 15:04")); err != nil {
					log.Printf("Telegram (plik): %v", err)
				}
			}
		} else {
			log.Printf("Telegram: brak zmian – bez powiadomienia.")
		}
	}
	if cfg.Email.Wlaczony {
		syg := 0
		for _, w := range wyniki {
			if w.Sygnal != "brak" && w.Sygnal != "TREND" {
				syg++
			}
		}
		if err := wyslijEmail(cfg, fmt.Sprintf("Skaner Ichimoku %s %s: %d sygnałów", etykietaInterwalu(), teraz.Format("2006-01-02 15:04"), syg), tresc); err != nil {
			log.Printf("Nie udało się wysłać e-maila: %v", err)
		} else {
			log.Printf("Raport wysłany e-mailem.")
		}
	}
	return plikHTML, nil
}

func harmonogram(cfg Konfig, baza, csvDir string) {
	loc := strefa(cfg)
	var gg, mm int
	fmt.Sscanf(cfg.GodzinaSkanu, "%d:%d", &gg, &mm)
	dni := map[int]bool{}
	for _, d := range cfg.DniSkanu {
		dni[d%7] = true // 1 = poniedziałek ... 5 = piątek, 0 lub 7 = niedziela
	}
	log.Printf("Tryb harmonogramu: skan o %02d:%02d (%s)", gg, mm, cfg.StrefaCzasowa)
	if jestH4() {
		log.Printf("Tryb harmonogramu H4: skan 5 minut po zamknięciu każdej świecy 4h")
		for {
			nast := nastepnySkanH4(time.Now())
			log.Printf("Następny skan: %s", nast.In(loc).Format("2006-01-02 15:04"))
			time.Sleep(time.Until(nast))
			if _, err := skanuj(cfg, baza, csvDir); err != nil {
				log.Printf("Skan nieudany: %v", err)
			}
		}
	}
	for {
		teraz := time.Now().In(loc)
		nast := time.Date(teraz.Year(), teraz.Month(), teraz.Day(), gg, mm, 0, 0, loc)
		if !nast.After(teraz) {
			nast = nast.AddDate(0, 0, 1)
		}
		for !dni[int(nast.Weekday())] {
			nast = nast.AddDate(0, 0, 1)
		}
		log.Printf("Następny skan: %s", nast.Format("2006-01-02 15:04"))
		time.Sleep(time.Until(nast))
		if _, err := skanuj(cfg, baza, csvDir); err != nil {
			log.Printf("Skan nieudany: %v", err)
		}
	}
}

func zainstaluj(cfg Konfig, usun bool) error {
	if runtime.GOOS != "windows" {
		return errors.New("instalacja w harmonogramie działa tylko w Windows; w innym systemie użyj cron albo -harmonogram")
	}
	nazwaZad := "Skaner Ichimoku"
	if jestH4() {
		nazwaZad = "Skaner Ichimoku H4"
	}
	if usun {
		return uruchom("schtasks", "/delete", "/tn", nazwaZad, "/f")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	nazwy := map[int]string{0: "SUN", 1: "MON", 2: "TUE", 3: "WED", 4: "THU", 5: "FRI", 6: "SAT", 7: "SUN"}
	var dni []string
	for _, d := range cfg.DniSkanu {
		dni = append(dni, nazwy[d%8])
	}
	if jestH4() { // co 4 godziny od 03:05 do 23:05 czasu lokalnego, pon–pt
		return uruchom("schtasks", "/create", "/f", "/tn", nazwaZad,
			"/tr", fmt.Sprintf(`"%s" -h4 -bez-pauzy`, exe),
			"/sc", "weekly", "/d", "MON,TUE,WED,THU,FRI", "/st", "03:05", "/ri", "240", "/du", "20:01")
	}
	return uruchom("schtasks", "/create", "/f", "/tn", nazwaZad,
		"/tr", fmt.Sprintf(`"%s" -d1 -bez-pauzy`, exe),
		"/sc", "weekly", "/d", strings.Join(dni, ","), "/st", cfg.GodzinaSkanu)
}

func uruchom(nazwa string, arg ...string) error {
	cmd := ukryte(exec.Command(nazwa, arg...))
	cmd.Stdout, cmd.Stderr = wyjscieKonsoli(), wyjscieKonsoli()
	return cmd.Run()
}

func otworz(plik string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", plik).Start()
	case "darwin":
		exec.Command("open", plik).Start()
	default:
		exec.Command("xdg-open", plik).Start()
	}
}

// =============================================================================
// TESTY WZORÓW (przykłady z książki)
// =============================================================================

func testy() bool {
	ok := true
	spr := func(opis string, got Cel, chce, tol float64) {
		if !got.Jest || math.Abs(got.Cena-chce) > tol {
			fmt.Printf("  BŁĄD  %s: %.5f, oczekiwano %.5f\n", opis, got.Cena, chce)
			ok = false
		} else {
			fmt.Printf("  OK    %s = %s\n", opis, f5(got.Cena))
		}
	}
	fmt.Println("GBPUSD (rozdz. 7.4): A 1.22496, B 1.26669, C 1.24799")
	c := celeCenowe(1.22496, 1.26669, 1.24799, "wzrost")
	spr("V", c["V"], 1.28539, 1e-4)
	spr("N", c["N"], 1.28972, 1e-4)
	spr("E", c["E"], 1.30842, 1e-4)
	spr("NT", c["NT"], 1.27102, 1e-4)
	fmt.Println("NASDAQ 100 (rozdz. 6.1, po erracie): A 9762.0, B 8119.7, C 9001.7")
	c = celeCenowe(9762.0, 8119.7, 9001.7, "spadek")
	spr("V", c["V"], 7237.7, .05)
	spr("N", c["N"], 7359.4, .05)
	spr("E", c["E"], 6477.4, .05)
	if c["NT"].Jest {
		fmt.Println("  BŁĄD  NT powinien zostać odrzucony (nie wychodzi poza B)")
		ok = false
	} else {
		fmt.Println("  OK    NT odrzucony – nie wychodzi poza B")
	}
	fmt.Println("Przykład wzorcowy (rozdz. 5.7): A 90, B 95, C 93")
	c = celeCenowe(90, 95, 93, "wzrost")
	spr("NT", c["NT"], 96, 1e-9)
	spr("V", c["V"], 97, 1e-9)
	spr("N", c["N"], 98, 1e-9)
	spr("E", c["E"], 100, 1e-9)
	fmt.Println("Liczenie fal N (Sandan)")
	t := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	P := func(i int, v float64, ty byte, p bool) Pivot { return Pivot{i, t, v, ty, p} }
	piv := []Pivot{P(0, 10, 'L', true), P(5, 20, 'H', true), P(9, 15, 'L', true), P(14, 25, 'H', true), P(18, 18, 'L', true),
		P(23, 30, 'H', true), P(27, 22, 'L', true), P(31, 35, 'H', true), P(35, 28, 'L', true), P(38, 33, 'H', false)}
	if n := policzFaleN(piv, "wzrost"); n != 3 {
		fmt.Printf("  BŁĄD  fale N: %d, oczekiwano 3\n", n)
		ok = false
	} else {
		fmt.Println("  OK    3 fale N = Sandan")
	}
	if ok {
		fmt.Println("Wszystkie testy zaliczone.")
	}
	return ok
}

// =============================================================================

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func main() {
	przygotujKonsole()
	baza := katalogProgramu()
	katalogBazowy = baza
	cfgPlik := flag.String("config", filepath.Join(baza, "config.json"), "plik konfiguracji")
	csvDir := flag.String("csv", "", "katalog z plikami CSV (Date,Open,High,Low,Close) zamiast Yahoo Finance")
	harm := flag.Bool("harmonogram", false, "praca ciągła – skan codziennie o godzinie z config.json")
	inst := flag.Bool("zainstaluj", false, "dodaj codzienny skan do Harmonogramu zadań Windows")
	odinst := flag.Bool("odinstaluj", false, "usuń zadanie z Harmonogramu zadań Windows")
	bezPauzy := flag.Bool("bez-pauzy", false, "nie czekaj na Enter i nie otwieraj raportu (dla harmonogramu)")
	tst := flag.Bool("testy", false, "sprawdź wzory na przykładach z książki")
	fH4 := flag.Bool("h4", false, "analiza na świecach 4h (zamiast ustawienia z config.json)")
	fD1 := flag.Bool("d1", false, "analiza na świecach dziennych (zamiast ustawienia z config.json)")
	fTest := flag.Bool("test-wsteczny", false, "test wsteczny reguł skanera na danych historycznych")
	fTg := flag.Bool("telegram-test", false, "sprawdź powiadomienia Telegram i pokaż chat_id")
	fPanel := flag.Bool("panel", false, "panel w przeglądarce (domyślnie, gdy program uruchomiono bez przełączników)")
	fPort := flag.Int("port", 8765, "port panelu w przeglądarce")
	fBezStrony := flag.Bool("bez-przegladarki", false, "panel bez automatycznego otwierania okna")
	fChmura := flag.String("chmura", "", "skan D1 i strona internetowa w podanym katalogu (GitHub Actions + Pages)")
	fPoInst := flag.Bool("po-instalacji", false, "uruchomienie po instalacji (aktualizuje zadania Harmonogramu)")
	fTryb := flag.String("tryb-chmury", "", "z -chmura: D1, H4, TG (komendy Telegram i pozycje) albo TYDZIEN (podsumowanie)")
	fBezInst := flag.Bool("bez-instalacji", false, "nie proponuj instalacji – uruchom z bieżącego folderu")
	flag.Parse()

	logPlik, err := os.OpenFile(filepath.Join(baza, "skaner.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		log.SetOutput(io.MultiWriter(wyjscieKonsoli(), logPlik, dziennikPanelu))
		defer logPlik.Close()
	} else {
		log.SetOutput(io.MultiWriter(wyjscieKonsoli(), dziennikPanelu))
	}
	log.SetFlags(log.Ldate | log.Ltime)

	pauza := func() {
		if !*bezPauzy && !*harm {
			fmt.Print("\nNaciśnij Enter, aby zamknąć…")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
	}
	fmt.Printf("Skaner Ichimoku %s – fale, czas, cena (wg „Ichimoku Basic Theories”)\n\n", wersja)

	if *tst {
		testy()
		pauza()
		return
	}
	if *fChmura != "" {
		iv := "D1"
		if *fH4 {
			iv = "H4"
		}
		if *fTryb != "" {
			iv = *fTryb
		}
		if err := trybChmury(*cfgPlik, baza, *fChmura, *csvDir, iv); err != nil {
			log.Printf("BŁĄD: %v", err)
			os.Exit(1)
		}
		return
	}
	panel := *fPanel
	if !panel { // bez przełączników akcji (np. dwuklik) – panel w przeglądarce
		akcja := false
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "config", "csv", "port", "bez-przegladarki", "po-instalacji", "bez-instalacji":
			default:
				akcja = true
			}
		})
		panel = !akcja
	}
	if panel {
		if !*fBezInst && !*fPoInst && *csvDir == "" && instalujJesliTrzeba(baza) {
			return // program uruchomiony z folderu instalacji
		}
		if *fPoInst {
			if c, err := wczytajKonfig(*cfgPlik); err == nil {
				aktualizujZadania(c)
			}
		}
		if err := uruchomAplikacje(*cfgPlik, baza, *csvDir, *fPort, !*fBezStrony); err != nil {
			log.Printf("BŁĄD: %v", err)
			komunikatBledu(nazwaAplikacji(), "Nie udało się uruchomić programu:\n"+err.Error())
			os.Exit(1)
		}
		return
	}
	cfg, err := wczytajKonfig(*cfgPlik)
	if err != nil {
		log.Printf("BŁĄD: %v", err)
		pauza()
		os.Exit(1)
	}
	switch {
	case *fH4:
		cfg.Interwal = "H4"
	case *fD1:
		cfg.Interwal = "D1"
	}
	ustawInterwal(cfg.Interwal)
	if jestH4() && cfg.WykresSesje == 120 {
		cfg.WykresSesje = 150
	}
	switch {
	case *fTg:
		if err := telegramTest(cfg); err != nil {
			log.Printf("BŁĄD: %v", err)
		}
		pauza()
	case *fTest:
		log.Printf("Test wsteczny %s – może potrwać kilka minut…", etykietaInterwalu())
		plik, err := testWsteczny(cfg, baza, *csvDir)
		if err != nil {
			log.Printf("BŁĄD: %v", err)
		} else {
			log.Printf("Raport testu: %s", plik)
			if !*bezPauzy {
				otworz(plik)
			}
		}
		pauza()
	case *inst || *odinst:
		if err := zainstaluj(cfg, *odinst); err != nil {
			log.Printf("BŁĄD: %v", err)
		} else if *inst {
			if jestH4() {
				log.Printf("Zadanie „Skaner Ichimoku H4” dodane: pon–pt co 4 godziny (03:05, 07:05, 11:05, 15:05, 19:05, 23:05). Komputer musi być wtedy włączony.")
			} else {
				log.Printf("Zadanie „Skaner Ichimoku” dodane: dni %v, godz. %s. Komputer musi być wtedy włączony.", cfg.DniSkanu, cfg.GodzinaSkanu)
			}
		} else {
			log.Printf("Zadanie usunięte.")
		}
		pauza()
	case *harm:
		harmonogram(cfg, baza, *csvDir)
	default:
		trybTla = *bezPauzy
		plik, err := skanuj(cfg, baza, *csvDir)
		if err != nil {
			log.Printf("BŁĄD: %v", err)
			pauza()
			os.Exit(1)
		}
		if trybTla && cfg.OkienkoNowa && len(ostatnioNowe) > 0 && !jestStart() {
			var l []string
			for _, s := range ostatnioNowe {
				l = append(l, "• "+opisSytuacji(s))
			}
			komunikat("Skaner Ichimoku – nowa sytuacja do handlu (D1)", strings.Join(l, "\n")+
				"\n\nSzczegóły: kliknij ikonę „Skaner Ichimoku” na pulpicie.\nTo nie jest porada inwestycyjna.")
		}
		if !*bezPauzy && cfg.OtworzRaport {
			otworz(plik)
		}
		pauza()
	}
}

// „ZAMKNIJ CZĘŚĆ” ma sens tylko przy otwartej pozycji w kierunku fali (Twojej albo sygnału z dziennika).
// Bez pozycji para dostaje „NIC” z wyjaśnieniem, że nowej pozycji nie należy otwierać.
func bezPozycjiDoZamkniecia(wyniki []Wynik, baza string) {
	dz := wczytajDziennik(baza)
	moje := wczytajTransakcje(baza)
	for i := range wyniki {
		w := &wyniki[i]
		d := &w.Decyzja
		if d.Akcja != "ZAMKNIJ CZĘŚĆ" {
			continue
		}
		jest := false
		if p := dz.otwarta(w.Symbol); p != nil && !p.Oczekuje && !przeciwny(p.Kier, d.Kier) {
			jest = true
		}
		if t := moje.otwarta(w.Symbol); t != nil && (d.Kier == "" || t.Kier == d.Kier) {
			jest = true
		}
		if jest {
			continue
		}
		d.Akcja, d.Zlecenie, d.Wazna = "NIC", "—", false
		d.Uwaga = "cel osiągnięty w czasie zmiany – fala może się kończyć; nowej pozycji nie otwieraj (brak otwartej pozycji do zamknięcia)"
	}
}
