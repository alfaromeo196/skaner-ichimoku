package main

// Wersja 3.1: dni bez notowań (święta), jedno pobranie danych godzinowych na parę,
// zamykanie pozycji przy sygnale przeciwnym, token Telegrama zapisywany z panelu.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ----------------------------------------------------------------------------- święta

var (
	swietaMu sync.RWMutex
	swieta   = map[string]bool{"12-25": true, "01-01": true}
)

func ustawSwieta(m map[string]bool) {
	swietaMu.Lock()
	swieta = m
	swietaMu.Unlock()
}

// dzień handlowy bez notowań (format daty: dzień handlowy, UTC 00:00)
func dzienBezNotowan(d time.Time) bool {
	swietaMu.RLock()
	defer swietaMu.RUnlock()
	return swieta[d.Format("01-02")]
}

// Sprawdza w historii, czy w dni z listy (MM-DD) były świece. Dzień bez świecy w ostatnim
// wystąpieniu w danych (w dzień roboczy) uznaje za dzień bez notowań; brak wystąpienia
// w zakresie danych – też (tak robi większość brokerów).
func wykryjSwieta(s []Swieca, lista []string) map[string]bool {
	out := map[string]bool{}
	if len(s) == 0 {
		for _, md := range lista {
			out[md] = true
		}
		return out
	}
	sa := map[string]bool{}
	for _, c := range s {
		sa[dzienHandlowy(c.Data).Format("2006-01-02")] = true
	}
	pocz, kon := dzienHandlowy(s[0].Data), dzienHandlowy(s[len(s)-1].Data)
	for _, md := range lista {
		var mies, dzien int
		if n, _ := fmt.Sscanf(md, "%d-%d", &mies, &dzien); n != 2 {
			continue
		}
		swieto, znal := true, false
		for r := kon.Year(); r >= pocz.Year() && !znal; r-- {
			d := time.Date(r, time.Month(mies), dzien, 0, 0, 0, 0, time.UTC)
			if d.After(kon) || d.Before(pocz) || d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
				continue
			}
			znal = true
			swieto = !sa[d.Format("2006-01-02")]
		}
		out[fmt.Sprintf("%02d-%02d", mies, dzien)] = swieto
	}
	return out
}

// ----------------------------------------------------------------------------- pamięć danych godzinowych

var (
	pamGodzMu sync.Mutex
	pamGodz   = map[string]pamWpis{}
)

type pamWpis struct {
	kiedy time.Time
	dane  []swiecaH
}

// dane godzinowe pary z pamięci (ważne 10 minut) – D1 i H4 korzystają z jednego pobrania
func zPamieci(sym string) ([]swiecaH, bool) {
	pamGodzMu.Lock()
	defer pamGodzMu.Unlock()
	w, ok := pamGodz[sym]
	if !ok || time.Since(w.kiedy) > 10*time.Minute {
		return nil, false
	}
	return w.dane, true
}

func doPamieci(sym string, d []swiecaH) {
	pamGodzMu.Lock()
	pamGodz[sym] = pamWpis{time.Now(), d}
	pamGodzMu.Unlock()
}

// ----------------------------------------------------------------------------- sygnał przeciwny

func (p *Pozycja) zamknijPoCenie(cena float64, data time.Time, wynik string) string {
	if p.Oczekuje {
		return p.anuluj(wynik, data)
	}
	return p.zamknijZ(wynik, cena, data, rWartosc(*p, cena))
}

func przeciwny(a, b string) bool {
	return (a == "wzrost" && b == "spadek") || (a == "spadek" && b == "wzrost")
}

// ----------------------------------------------------------------------------- token Telegrama w pliku

var katalogBazowy = "."

var wzorTokenu = regexp.MustCompile(`^[0-9]{5,15}:[A-Za-z0-9_-]{30,60}$`)

func plikTokenu() string { return filepath.Join(katalogBazowy, "telegram_token.txt") }

func zapiszTokenTelegram(t string) error {
	t = strings.TrimSpace(strings.Trim(strings.TrimSpace(t), `"'`))
	if !wzorTokenu.MatchString(t) {
		return errors.New("to nie wygląda na token bota (wzór: cyfry, dwukropek, ok. 35 znaków) – skopiuj go jeszcze raz od BotFather")
	}
	return os.WriteFile(plikTokenu(), []byte(t+"\n"), 0o600)
}

func usunTokenTelegram() error {
	err := os.Remove(plikTokenu())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// skąd pochodzi token: "zmienna", "plik" albo ""
func zrodloTokenu(cfg Konfig) string {
	n := cfg.Telegram.ZmiennaTokenu
	if n == "" {
		n = "ICHIMOKU_TELEGRAM_TOKEN"
	}
	if strings.TrimSpace(os.Getenv(n)) != "" {
		return "zmienna"
	}
	if b, err := os.ReadFile(plikTokenu()); err == nil && strings.TrimSpace(string(b)) != "" {
		return "plik"
	}
	return ""
}
