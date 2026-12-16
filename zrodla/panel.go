package main

// Panel w przeglądarce: program uruchamia lokalny serwer (tylko 127.0.0.1) i otwiera stronę,
// z której można skanować D1/H4, przeglądać raporty, uruchamiać test wsteczny i zmieniać ustawienia.

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed panel.html
var panelHTML string

// ----------------------------------------------------------------------------- bufor dziennika

type logBufor struct {
	mu     sync.Mutex
	linie  []string
	licz   int // numer ostatniej linii (rośnie bez końca)
	reszta string
}

var dziennikPanelu = &logBufor{}

func (l *logBufor) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.reszta + string(p)
	cz := strings.Split(t, "\n")
	l.reszta = cz[len(cz)-1]
	for _, s := range cz[:len(cz)-1] {
		l.linie = append(l.linie, strings.TrimRight(s, "\r"))
		l.licz++
	}
	if len(l.linie) > 400 {
		l.linie = l.linie[len(l.linie)-400:]
	}
	return len(p), nil
}

func (l *logBufor) ostatnie(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n > len(l.linie) {
		n = len(l.linie)
	}
	return append([]string{}, l.linie[len(l.linie)-n:]...)
}

func (l *logBufor) numer() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.licz
}

func (l *logBufor) od(numer int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	ile := l.licz - numer
	if ile > len(l.linie) {
		ile = len(l.linie)
	}
	if ile <= 0 {
		return nil
	}
	return append([]string{}, l.linie[len(l.linie)-ile:]...)
}

// ----------------------------------------------------------------------------- zadania

type Zadanie struct {
	Trwa      bool      `json:"trwa"`
	Rodzaj    string    `json:"rodzaj"`
	Interwal  string    `json:"interwal"`
	Start     time.Time `json:"start"`
	Koniec    time.Time `json:"koniec"`
	Plik      string    `json:"plik"`
	URL       string    `json:"url"`
	Blad      string    `json:"blad"`
	Gotowe    int       `json:"gotowe"`
	Wszystkie int       `json:"wszystkie"`
	nrLogu    int
}

type Panel struct {
	mu      sync.Mutex
	zad     Zadanie
	cfgPlik string
	baza    string
	csvDir  string
	token   string
	port    int
	nastD1  time.Time
	nastH4  time.Time

	aplikacja     bool
	ostKontakt    time.Time
	zamknieteOkno time.Time
}

func (p *Panel) cfg() (Konfig, error) { return wczytajKonfig(p.cfgPlik) }

func (p *Panel) katalogRaportow(cfg Konfig) string {
	kat := cfg.KatalogRaportow
	if !filepath.IsAbs(kat) {
		kat = filepath.Join(p.baza, kat)
	}
	return kat
}

func (p *Panel) urlPliku(cfg Konfig, plik string) string {
	rel, err := filepath.Rel(p.katalogRaportow(cfg), plik)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return "/raporty/" + filepath.ToSlash(rel)
}

// uruchamia zadanie w tle; false, gdy coś już trwa
func (p *Panel) uruchomZadanie(rodzaj, iw string) bool {
	p.mu.Lock()
	if p.zad.Trwa {
		p.mu.Unlock()
		return false
	}
	cfg, err := p.cfg()
	ile := 0
	for _, g := range cfg.Instrumenty {
		ile += len(g)
	}
	p.zad = Zadanie{Trwa: true, Rodzaj: rodzaj, Interwal: iw, Start: time.Now(), Wszystkie: ile, nrLogu: dziennikPanelu.numer()}
	p.mu.Unlock()
	go func() {
		var plik string
		if err == nil {
			cfg.Interwal = iw
			ustawInterwal(iw)
			if jestH4() && cfg.WykresSesje == 120 {
				cfg.WykresSesje = 150
			}
			if rodzaj == "test" {
				log.Printf("Test wsteczny %s – może potrwać kilka minut…", iw)
				plik, err = testWsteczny(cfg, p.baza, p.csvDir)
			} else {
				log.Printf("Skan %s z panelu…", iw)
				plik, err = skanuj(cfg, p.baza, p.csvDir)
			}
		}
		p.mu.Lock()
		p.zad.Trwa, p.zad.Koniec, p.zad.Plik = false, time.Now(), plik
		if err != nil {
			p.zad.Blad = err.Error()
			log.Printf("BŁĄD: %v", err)
		} else {
			p.zad.URL = p.urlPliku(cfg, plik)
		}
		p.mu.Unlock()
	}()
	return true
}

// ----------------------------------------------------------------------------- lista raportów

type PozycjaRaportu struct {
	URL      string    `json:"url"`
	Rodzaj   string    `json:"rodzaj"` // skan / test
	Interwal string    `json:"interwal"`
	Czas     time.Time `json:"czas"`
	Nazwa    string    `json:"nazwa"`
}

func (p *Panel) raporty(cfg Konfig) []PozycjaRaportu {
	kat := p.katalogRaportow(cfg)
	var out []PozycjaRaportu
	filepath.WalkDir(kat, func(sc string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".html") {
			return nil
		}
		inf, err := d.Info()
		if err != nil {
			return nil
		}
		r := PozycjaRaportu{URL: p.urlPliku(cfg, sc), Czas: inf.ModTime()}
		katalog := filepath.Base(filepath.Dir(sc))
		switch {
		case strings.HasPrefix(d.Name(), "test_wsteczny_"):
			r.Rodzaj = "test"
			r.Interwal = "D1"
			if strings.Contains(d.Name(), "_H4_") {
				r.Interwal = "H4"
			}
			r.Nazwa = "Test wsteczny " + r.Interwal
		case d.Name() == "raport.html":
			r.Rodzaj = "skan"
			r.Interwal = "D1"
			if strings.HasPrefix(katalog, "H4_") {
				r.Interwal = "H4"
			}
			r.Nazwa = "Skan " + r.Interwal
		default:
			return nil
		}
		out = append(out, r)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Czas.After(out[j].Czas) })
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

// ----------------------------------------------------------------------------- automatyczne skany

func nastepnyD1(cfg Konfig, teraz time.Time) time.Time {
	loc := strefa(cfg)
	var gg, mm int
	fmt.Sscanf(cfg.GodzinaSkanu, "%d:%d", &gg, &mm)
	dni := map[int]bool{}
	for _, d := range cfg.DniSkanu {
		dni[d%7] = true
	}
	t := teraz.In(loc)
	n := time.Date(t.Year(), t.Month(), t.Day(), gg, mm, 0, 0, loc)
	if !n.After(t) {
		n = n.AddDate(0, 0, 1)
	}
	for i := 0; i < 8 && !dni[int(n.Weekday())]; i++ {
		n = n.AddDate(0, 0, 1)
	}
	return n
}

func (p *Panel) petlaAuto() {
	for {
		cfg, err := p.cfg()
		teraz := time.Now()
		if err == nil {
			p.mu.Lock()
			if p.nastD1.IsZero() || !cfg.AutoPanelD1 {
				p.nastD1 = nastepnyD1(cfg, teraz)
			}
			if p.nastH4.IsZero() || !cfg.AutoPanelH4 {
				p.nastH4 = nastepnySkanH4(teraz)
			}
			d1 := cfg.AutoPanelD1 && !teraz.Before(p.nastD1)
			h4 := cfg.AutoPanelH4 && !teraz.Before(p.nastH4)
			trwa := p.zad.Trwa
			p.mu.Unlock()
			if !trwa {
				switch {
				case d1 && p.uruchomZadanie("skan", "D1"):
					p.mu.Lock()
					p.nastD1 = nastepnyD1(cfg, teraz.Add(time.Minute))
					p.mu.Unlock()
				case h4 && p.uruchomZadanie("skan", "H4"):
					p.mu.Lock()
					p.nastH4 = nastepnySkanH4(teraz.Add(time.Minute))
					p.mu.Unlock()
				}
			}
		}
		time.Sleep(20 * time.Second)
	}
}

// ----------------------------------------------------------------------------- HTTP

type Ustawienia struct {
	Kapital         float64 `json:"kapital"`
	WalutaKonta     string  `json:"waluta_konta"`
	RyzykoProc      float64 `json:"ryzyko_proc"`
	MinLot          float64 `json:"min_lot"`
	KrokLot         float64 `json:"krok_lota"`
	ProgOkazji      int     `json:"prog_okazji"`
	MinRR           float64 `json:"min_rr"`
	PotwierdzenieH4 bool    `json:"potwierdzenie_h4"`
	WymagajH4       bool    `json:"wymagaj_zgodnosci_h4"`
	ZrodloDanych    string  `json:"zrodlo_danych"`
	TVGielda        string  `json:"tradingview_gielda"`
	GodzinaSkanu    string  `json:"godzina_skanu"`
	AutoPanelD1     bool    `json:"auto_skan_d1_w_panelu"`
	AutoPanelH4     bool    `json:"auto_skan_h4_w_panelu"`
	Sledzenie       bool    `json:"sledzenie_sygnalow"`
	TgWlaczony      bool    `json:"telegram_wlaczony"`
	TgChatID        string  `json:"telegram_chat_id"`
	TgRaport        bool    `json:"telegram_wyslij_raport"`
	TgZKomputera    bool    `json:"telegram_z_komputera"`
	TgToken         bool    `json:"telegram_token_ustawiony"` // tylko do odczytu
	TrybRaportu     string  `json:"tryb_raportu"`
	SkanPrzyStarcie bool    `json:"skan_przy_starcie"`
	TrybPocz        bool    `json:"tryb_poczatkujacy"`
	OkienkoNowa     bool    `json:"okienko_nowa_sytuacja"`
	ParyPocz        string  `json:"pary_poczatkujacego"`
	TgZrodlo        string  `json:"telegram_token_zrodlo"` // tylko do odczytu
	TgNowyToken     string  `json:"telegram_nowy_token"`   // tylko do zapisu
	TgUsunToken     bool    `json:"telegram_usun_token"`
}

func ustawieniaZ(cfg Konfig) Ustawienia {
	_, terr := tokenTelegram(cfg)
	return Ustawienia{cfg.Kapital, cfg.WalutaKonta, cfg.RyzykoProc, cfg.MinLot, cfg.KrokLot, cfg.ProgOkazji, cfg.MinRR,
		cfg.PotwierdzenieH4, cfg.WymagajH4, cfg.ZrodloDanych, cfg.TVGielda, cfg.GodzinaSkanu, cfg.AutoPanelD1, cfg.AutoPanelH4,
		cfg.Sledzenie, cfg.Telegram.Wlaczony, cfg.Telegram.ChatID, cfg.Telegram.WyslijRaport, cfg.Telegram.ZKomputera, terr == nil, cfg.TrybRaportu, cfg.SkanPrzyStarcie, cfg.TrybPoczatkujacy, cfg.OkienkoNowa,
		strings.Join(func() []string {
			var l []string
			for _, s := range cfg.ParyPoczatkujacy {
				l = append(l, strings.TrimSuffix(s, "=X"))
			}
			return l
		}(), ", "), zrodloTokenu(cfg), "", false}
}

func (u Ustawienia) sprawdz() error {
	switch {
	case u.Kapital <= 0:
		return fmt.Errorf("kapitał musi być większy od zera")
	case u.RyzykoProc <= 0 || u.RyzykoProc > 10:
		return fmt.Errorf("ryzyko na transakcję: od 0,1 do 10%%")
	case u.MinLot <= 0 || u.KrokLot <= 0:
		return fmt.Errorf("minimalny lot i krok muszą być większe od zera")
	case u.ProgOkazji < 1 || u.ProgOkazji > 13:
		return fmt.Errorf("próg okazji: od 1 do 13 pkt")
	case u.MinRR < 0.5 || u.MinRR > 5:
		return fmt.Errorf("minimalny zysk/ryzyko: od 0,5 do 5")
	case len(strings.TrimSpace(u.WalutaKonta)) != 3:
		return fmt.Errorf("waluta konta to trzyliterowy kod, np. PLN")
	}
	var gg, mm int
	if n, _ := fmt.Sscanf(u.GodzinaSkanu, "%d:%d", &gg, &mm); n != 2 || gg > 23 || mm > 59 || gg < 0 || mm < 0 {
		return fmt.Errorf("godzina skanu w formacie GG:MM, np. 23:05")
	}
	if u.ZrodloDanych == "yahoo" {
		u.ZrodloDanych = "yahoo_d1"
	}
	if u.ZrodloDanych != "yahoo_1h" && u.ZrodloDanych != "yahoo_d1" && u.ZrodloDanych != "oanda" {
		return fmt.Errorf("nieznane źródło danych")
	}
	return nil
}

func (p *Panel) zapiszUstawienia(u Ustawienia) error {
	if err := u.sprawdz(); err != nil {
		return err
	}
	if strings.TrimSpace(u.TgNowyToken) != "" {
		if err := zapiszTokenTelegram(u.TgNowyToken); err != nil {
			return err
		}
		log.Printf("Zapisano token bota Telegram w %s", plikTokenu())
	} else if u.TgUsunToken {
		if err := usunTokenTelegram(); err != nil {
			return err
		}
		log.Printf("Usunięto zapisany token bota Telegram.")
	}
	cfg, err := p.cfg()
	if err != nil {
		return err
	}
	cfg.Kapital, cfg.WalutaKonta, cfg.RyzykoProc, cfg.MinLot, cfg.KrokLot = u.Kapital, strings.ToUpper(strings.TrimSpace(u.WalutaKonta)), u.RyzykoProc, u.MinLot, u.KrokLot
	cfg.ProgOkazji, cfg.MinRR, cfg.PotwierdzenieH4, cfg.WymagajH4 = u.ProgOkazji, u.MinRR, u.PotwierdzenieH4, u.WymagajH4
	cfg.ZrodloDanych, cfg.TVGielda, cfg.GodzinaSkanu = u.ZrodloDanych, strings.TrimSpace(u.TVGielda), u.GodzinaSkanu
	cfg.AutoPanelD1, cfg.AutoPanelH4, cfg.Sledzenie = u.AutoPanelD1, u.AutoPanelH4, u.Sledzenie
	cfg.Telegram.Wlaczony, cfg.Telegram.ChatID, cfg.Telegram.WyslijRaport = u.TgWlaczony, strings.TrimSpace(u.TgChatID), u.TgRaport
	cfg.Telegram.ZKomputera = u.TgZKomputera
	cfg.SkanPrzyStarcie = u.SkanPrzyStarcie
	cfg.TrybPoczatkujacy = u.TrybPocz
	cfg.OkienkoNowa = u.OkienkoNowa
	if strings.TrimSpace(u.ParyPocz) != "" {
		dozw := map[string]bool{}
		for _, g := range cfg.Instrumenty {
			for _, s := range g {
				dozw[s] = true
			}
		}
		var pary []string
		for _, s := range strings.FieldsFunc(strings.ToUpper(u.ParyPocz), func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
			s = strings.TrimSuffix(s, "=X") + "=X"
			if !dozw[s] {
				return fmt.Errorf("para %s nie jest na liście par skanera", strings.TrimSuffix(s, "=X"))
			}
			pary = append(pary, s)
		}
		if len(pary) == 0 || len(pary) > 6 {
			return fmt.Errorf("w trybie początkującym wybierz od 1 do 6 par")
		}
		cfg.ParyPoczatkujacy = pary
	}
	if u.TrybRaportu == "pelny" || u.TrybRaportu == "prosty" {
		cfg.TrybRaportu = u.TrybRaportu
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(p.cfgPlik, b, 0o644); err != nil {
		return err
	}
	p.mu.Lock()
	p.nastD1, p.nastH4 = time.Time{}, time.Time{}
	p.mu.Unlock()
	log.Printf("Zapisano ustawienia w %s", p.cfgPlik)
	return nil
}

func jsonOdp(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func blad(w http.ResponseWriter, kod int, tresc string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(kod)
	json.NewEncoder(w).Encode(map[string]string{"blad": tresc})
}

// ochrona: tylko adres lokalny (DNS rebinding) i token strony (żądania z innych witryn)
func (p *Panel) straz(h http.Handler) http.Handler {
	dozw := map[string]bool{fmt.Sprintf("127.0.0.1:%d", p.port): true, fmt.Sprintf("localhost:%d", p.port): true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !dozw[r.Host] {
			http.Error(w, "niedozwolony adres", http.StatusForbidden)
			return
		}
		tok := r.Header.Get("X-Token")
		if tok == "" {
			tok = r.URL.Query().Get("t") // sygnał zamknięcia okna (sendBeacon nie wysyła nagłówków)
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && tok != p.token {
			blad(w, http.StatusForbidden, "brak tokenu – odśwież stronę panelu")
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (p *Panel) trasy() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		strona := panelHTML
		if jestStart() {
			strona = startHTML
		}
		s := strings.NewReplacer("{{TOKEN}}", p.token, "{{WERSJA}}", wersja).Replace(strona)
		w.Write([]byte(s))
	})
	m.HandleFunc("/raporty/", func(w http.ResponseWriter, r *http.Request) {
		cfg, err := p.cfg()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.StripPrefix("/raporty/", http.FileServer(http.Dir(p.katalogRaportow(cfg)))).ServeHTTP(w, r)
	})
	m.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "skaner-ichimoku %s", wersja)
	})
	m.HandleFunc("/pomoc", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<!DOCTYPE html><html lang='pl'><head><meta charset='utf-8'><title>Instrukcja</title>"+
			"<style>body{margin:0;background:#eef0f3;font:15px/1.5 system-ui,'Segoe UI',sans-serif}pre{white-space:pre-wrap;max-width:880px;margin:24px auto;"+
			"background:#fff;padding:24px 28px;border-radius:12px;font:14px/1.55 Consolas,ui-monospace,monospace}</style></head><body><pre>%s</pre></body></html>",
			html.EscapeString(strings.TrimPrefix(map[bool]string{true: tekstPomocyStart, false: tekstPomocy}[jestStart()], "\ufeff")))
	})
	m.HandleFunc("/api/zamknieto", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.zamknieteOkno = time.Now()
		p.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	m.HandleFunc("/api/stan", func(w http.ResponseWriter, r *http.Request) {
		p.kontakt()
		cfg, err := p.cfg()
		if err != nil {
			blad(w, 500, err.Error())
			return
		}
		p.mu.Lock()
		z := p.zad
		nd1, nh4 := p.nastD1, p.nastH4
		p.mu.Unlock()
		var logi []string
		if z.Trwa || !z.Koniec.IsZero() {
			logi = dziennikPanelu.od(z.nrLogu)
			for _, l := range logi {
				if strings.Contains(l, "=X ") && !strings.Contains(l, " H4:") && !strings.Contains(l, "kandydatów") && !strings.Contains(l, "pominięty") {
					z.Gotowe++
				}
				if strings.Contains(l, "kandydatów") {
					z.Gotowe++
				}
			}
			if len(logi) > 60 {
				logi = logi[len(logi)-60:]
			}
		}
		odp := map[string]any{"zadanie": z, "log": logi, "raporty": p.raporty(cfg), "interwal": strings.ToUpper(cfg.Interwal),
			"auto_d1": cfg.AutoPanelD1, "auto_h4": cfg.AutoPanelH4, "poczatkujacy": cfg.TrybPoczatkujacy,
			"nowa_sytuacja": wczytajRejestr(p.baza).OstatniaNowa, "nast_d1": nd1, "nast_h4": nh4, "wersja": wersja}
		jsonOdp(w, odp)
	})
	m.HandleFunc("/api/uruchom", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			blad(w, 405, "tylko POST")
			return
		}
		var q struct{ Rodzaj, Interwal string }
		json.NewDecoder(r.Body).Decode(&q)
		iw := strings.ToUpper(q.Interwal)
		if iw != "D1" && iw != "H4" {
			blad(w, 400, "interwał D1 albo H4")
			return
		}
		if q.Rodzaj != "test" {
			q.Rodzaj = "skan"
		}
		if !p.uruchomZadanie(q.Rodzaj, iw) {
			blad(w, 409, "poprzednie zadanie jeszcze trwa")
			return
		}
		jsonOdp(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("/api/ustawienia", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var u Ustawienia
			if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
				blad(w, 400, "niepoprawne dane formularza")
				return
			}
			if err := p.zapiszUstawienia(u); err != nil {
				blad(w, 400, err.Error())
				return
			}
		}
		cfg, err := p.cfg()
		if err != nil {
			blad(w, 500, err.Error())
			return
		}
		jsonOdp(w, ustawieniaZ(cfg))
	})
	m.HandleFunc("/api/harmonogram", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			blad(w, 405, "tylko POST")
			return
		}
		var q struct {
			Interwal string
			Usun     bool
		}
		json.NewDecoder(r.Body).Decode(&q)
		p.mu.Lock()
		trwa := p.zad.Trwa
		p.mu.Unlock()
		if trwa {
			blad(w, 409, "poczekaj na koniec skanu")
			return
		}
		cfg, err := p.cfg()
		if err != nil {
			blad(w, 500, err.Error())
			return
		}
		ustawInterwal(strings.ToUpper(q.Interwal))
		err = zainstaluj(cfg, q.Usun)
		nazwa := "„Skaner Ichimoku”"
		if jestH4() {
			nazwa = "„Skaner Ichimoku H4”"
		}
		if err != nil {
			blad(w, 500, err.Error())
			return
		}
		tekst := "Dodano zadanie " + nazwa + " w Harmonogramie zadań Windows."
		if q.Usun {
			tekst = "Usunięto zadanie " + nazwa + "."
		}
		log.Print(tekst)
		jsonOdp(w, map[string]string{"tekst": tekst})
	})
	m.HandleFunc("/api/telegram-test", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			blad(w, 405, "tylko POST")
			return
		}
		cfg, err := p.cfg()
		if err == nil {
			err = telegramTest(cfg)
		}
		if err != nil {
			blad(w, 400, err.Error())
			return
		}
		jsonOdp(w, map[string]string{"tekst": "Gotowe – szczegóły w dzienniku na dole panelu."})
	})
	m.HandleFunc("/api/koniec", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			blad(w, 405, "tylko POST")
			return
		}
		jsonOdp(w, map[string]bool{"ok": true})
		go func() {
			time.Sleep(300 * time.Millisecond)
			log.Printf("Program zamknięty z panelu.")
			os.Remove(sciezkaPortu(p.baza))
			os.Exit(0)
		}()
	})
	return p.straz(m)
}

func uruchomPanel(cfgPlik, baza, csvDir string, port int, otworzStrone, aplikacja bool) error {
	cfg0, err0 := wczytajKonfig(cfgPlik)
	if err0 != nil {
		return err0
	}
	b := make([]byte, 16)
	rand.Read(b)
	p := &Panel{cfgPlik: cfgPlik, baza: baza, csvDir: csvDir, token: hex.EncodeToString(b), aplikacja: aplikacja, ostKontakt: time.Now().Add(time.Minute)}
	var ln net.Listener
	var err error
	for i := 0; i < 20; i++ {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port+i))
		if err == nil {
			p.port = port + i
			break
		}
	}
	if err != nil {
		return fmt.Errorf("nie udało się otworzyć portu %d–%d: %w", port, port+19, err)
	}
	adres := fmt.Sprintf("http://127.0.0.1:%d/", p.port)
	log.Printf("Skaner %s działa pod adresem %s", wersja, adres)
	zapiszPort(baza, p.port, p.token)
	go p.petlaAuto()
	if aplikacja {
		go p.pilnujOkna()
	}
	// po otwarciu: nowy skan, jeśli od ostatniego zamknęła się świeca
	if cfg0.SkanPrzyStarcie {
		iw := strings.ToUpper(cfg0.Interwal)
		if iw != "H4" {
			iw = "D1"
		}
		if p.potrzebnySkan(cfg0, iw) {
			log.Printf("Od ostatniego skanu zamknęła się nowa świeca %s – skanuję.", iw)
			p.uruchomZadanie("skan", iw)
		}
	}
	if otworzStrone {
		otworzOknoAplikacji(adres, baza)
	}
	srv := &http.Server{Handler: p.trasy(), ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}
