package main

// Tryb aplikacji: jedno kliknięcie ikony otwiera okno skanera. Program pilnuje, żeby działała
// jedna kopia, sam skanuje po otwarciu, gdy od ostatniego skanu zamknęła się nowa świeca,
// i kończy pracę po zamknięciu okna (chyba że włączono automatyczne skany w tle).

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed CZYTAJ.txt
var tekstPomocy string

type plikPortu struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func sciezkaPortu(baza string) string { return filepath.Join(baza, "panel.port") }

func zapiszPort(baza string, port int, token string) {
	b, _ := json.Marshal(plikPortu{port, token, os.Getpid()})
	os.WriteFile(sciezkaPortu(baza), b, 0o600)
}

// działająca kopia programu w danym folderze (sprawdzana przez /ping)
func dzialajacaKopia(baza string) (plikPortu, bool) {
	var pp plikPortu
	b, err := os.ReadFile(sciezkaPortu(baza))
	if err != nil || json.Unmarshal(b, &pp) != nil || pp.Port == 0 {
		return pp, false
	}
	k := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := k.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", pp.Port))
	if err != nil {
		return pp, false
	}
	defer resp.Body.Close()
	t, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	return pp, strings.HasPrefix(string(t), "skaner-ichimoku")
}

func zamknijKopie(pp plikPortu) {
	k := &http.Client{Timeout: 3 * time.Second}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/koniec", pp.Port), strings.NewReader("{}"))
	req.Header.Set("X-Token", pp.Token)
	if resp, err := k.Do(req); err == nil {
		resp.Body.Close()
	}
}

// ostatnie zamknięcie świecy analizowanego interwału przed chwilą „teraz”
func ostatnieZamkniecie(iw string, teraz time.Time) time.Time {
	if strings.EqualFold(iw, "H4") {
		t := teraz.In(strefaNY).Truncate(time.Hour)
		for i := 0; i < 24*5; i++ {
			k := t.Add(-time.Duration(i) * time.Hour)
			if k.Hour()%4 == 1 && !k.After(teraz) && !rynekZamkniety(k.Add(-time.Minute)) {
				return k
			}
		}
		return time.Time{}
	}
	dzis := dzienHandlowy(teraz)
	for i := 0; i < 10; i++ {
		d := dzis.AddDate(0, 0, -i)
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday || dzienBezNotowan(d) {
			continue
		}
		if k := koniecDnia(d); !k.After(teraz) {
			return k
		}
	}
	return time.Time{}
}

// czy potrzebny jest nowy skan: brak raportu po ostatnim zamknięciu świecy
func (p *Panel) potrzebnySkan(cfg Konfig, iw string) bool {
	zamk := ostatnieZamkniecie(iw, time.Now())
	for _, r := range p.raporty(cfg) {
		if r.Rodzaj == "skan" && r.Interwal == iw {
			return r.Czas.Before(zamk.Add(time.Minute))
		}
	}
	return true
}

// kontakt z oknem aplikacji: zapytania /api/stan i sygnał zamknięcia okna
func (p *Panel) kontakt() {
	p.mu.Lock()
	p.ostKontakt, p.zamknieteOkno = time.Now(), time.Time{}
	p.mu.Unlock()
}

// kończy program po zamknięciu okna, gdy nic nie trwa i nie ma automatycznych skanów w tle
func (p *Panel) pilnujOkna() {
	for {
		time.Sleep(5 * time.Second)
		cfg, err := p.cfg()
		if err != nil {
			continue
		}
		p.mu.Lock()
		trwa, ost, zamk := p.zad.Trwa, p.ostKontakt, p.zamknieteOkno
		p.mu.Unlock()
		if trwa || cfg.AutoPanelD1 || cfg.AutoPanelH4 {
			continue
		}
		cisza := time.Since(ost)
		if (!zamk.IsZero() && time.Since(zamk) > 15*time.Second && cisza > 15*time.Second) || cisza > 15*time.Minute {
			log.Printf("Okno skanera zamknięte – kończę pracę programu.")
			os.Remove(sciezkaPortu(p.baza))
			os.Exit(0)
		}
	}
}

// start aplikacji: otwiera okno działającej kopii albo uruchamia nową
func uruchomAplikacje(cfgPlik, baza, csvDir string, port int, otworzOkno bool) error {
	if pp, ok := dzialajacaKopia(baza); ok {
		log.Printf("Skaner już działa – otwieram jego okno.")
		if otworzOkno {
			otworzOknoAplikacji(fmt.Sprintf("http://127.0.0.1:%d/", pp.Port), baza)
		}
		return nil
	}
	return uruchomPanel(cfgPlik, baza, csvDir, port, otworzOkno, true)
}
