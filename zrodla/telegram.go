package main

// Powiadomienia Telegram – tylko o zmianach (nowy sygnał, zmiana decyzji, TP/SL otwartych sygnałów).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type CfgTelegram struct {
	Wlaczony      bool   `json:"wlaczony"`
	ZmiennaTokenu string `json:"zmienna_tokenu"`
	ChatID        string `json:"chat_id"`
	WyslijRaport  bool   `json:"wyslij_raport"`
	// Od 5.6 program na komputerze domyślnie NIE wysyła na Telegram – robi to chmura GitHub.
	// Dwa źródła dawały podwójne wiadomości o różnych porach (rejestry chmury i komputera są osobne).
	ZKomputera bool `json:"z_komputera"`
}

// wChmurze – skan uruchomiony w GitHub Actions (tryb -chmura); ustawiane w trybChmury.
var wChmurze bool

// opisSkanu – skąd pochodzi wiadomość: „chmura, skan H4”, „komputer”…
var opisSkanu = "komputer"

// telegramZTegoMiejsca – czy ten przebieg może wysyłać wiadomości.
func telegramZTegoMiejsca(cfg Konfig) bool {
	return cfg.Telegram.Wlaczony && (wChmurze || cfg.Telegram.ZKomputera)
}

func tokenTelegram(cfg Konfig) (string, error) {
	n := cfg.Telegram.ZmiennaTokenu
	if n == "" {
		n = "ICHIMOKU_TELEGRAM_TOKEN"
	}
	t := strings.TrimSpace(os.Getenv(n))
	if t == "" {
		if b, err := os.ReadFile(plikTokenu()); err == nil {
			t = strings.TrimSpace(string(b))
		}
	}
	if t == "" {
		return "", fmt.Errorf("brak tokenu bota – wklej go w panelu (Ustawienia → Telegram) albo ustaw zmienną %s", n)
	}
	return t, nil
}

func telegramPost(token, metoda string, body io.Reader, typ string) error {
	resp, err := klient.Post("https://api.telegram.org/bot"+token+"/"+metoda, typ, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var r struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if !r.Ok {
		return fmt.Errorf("Telegram: %s", r.Description)
	}
	return nil
}

func wyslijTelegram(cfg Konfig, tekst string) error {
	token, err := tokenTelegram(cfg)
	if err != nil {
		return err
	}
	if cfg.Telegram.ChatID == "" {
		return errors.New("brak chat_id w config.json (uruchom: SkanerIchimoku.exe -telegram-test)")
	}
	v := url.Values{"chat_id": {cfg.Telegram.ChatID}, "text": {tekst}, "parse_mode": {"HTML"}, "disable_web_page_preview": {"true"}}
	return telegramPost(token, "sendMessage", strings.NewReader(v.Encode()), "application/x-www-form-urlencoded")
}

func wyslijTelegramPlik(cfg Konfig, sciezka, podpis string) error {
	token, err := tokenTelegram(cfg)
	if err != nil {
		return err
	}
	dane, err := os.ReadFile(sciezka)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("chat_id", cfg.Telegram.ChatID)
	mw.WriteField("caption", podpis)
	fw, _ := mw.CreateFormFile("document", filepath.Base(sciezka))
	fw.Write(dane)
	mw.Close()
	return telegramPost(token, "sendDocument", &buf, mw.FormDataContentType())
}

// tryb pomocniczy: pokazuje chat_id z ostatnich wiadomości do bota i wysyła wiadomość testową
func telegramTest(cfg Konfig) error {
	token, err := tokenTelegram(cfg)
	if err != nil {
		return err
	}
	resp, err := klient.Get("https://api.telegram.org/bot" + token + "/getUpdates")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var r struct {
		Ok     bool `json:"ok"`
		Result []struct {
			Message struct {
				Chat struct {
					ID        int64  `json:"id"`
					FirstName string `json:"first_name"`
					Title     string `json:"title"`
				} `json:"chat"`
			} `json:"message"`
		} `json:"result"`
		Description string `json:"description"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if !r.Ok {
		return fmt.Errorf("Telegram: %s", r.Description)
	}
	widz := map[int64]bool{}
	for _, u := range r.Result {
		c := u.Message.Chat
		if c.ID != 0 && !widz[c.ID] {
			widz[c.ID] = true
			log.Printf("Telegram chat_id: %d  (%s%s)", c.ID, c.FirstName, c.Title)
		}
	}
	if len(widz) == 0 {
		log.Printf("Telegram: brak wiadomości do bota. Napisz do swojego bota dowolną wiadomość w Telegramie i uruchom test ponownie.")
	} else if cfg.Telegram.ChatID == "" {
		log.Printf("Wpisz powyższy chat_id w ustawieniach (albo config.json, sekcja telegram) i uruchom test ponownie.")
	}
	if cfg.Telegram.ChatID != "" {
		if err := wyslijTelegram(cfg, "✅ Skaner Ichimoku: powiadomienia działają."); err != nil {
			return err
		}
		log.Printf("Telegram: wysłano wiadomość testową.")
	}
	return nil
}

func emojiAkcji(a string) string {
	switch a {
	case "KUP":
		return "🟢"
	case "SPRZEDAJ":
		return "🔴"
	case "ZAMKNIJ CZĘŚĆ":
		return "🟠"
	case "CZEKAJ NA STREFĘ", "CZEKAJ NA H4":
		return "🔵"
	}
	return "⚪"
}

// zdarzenia z porównania decyzji z poprzednim skanem
func zdarzeniaDecyzji(wyniki []Wynik, d *Dziennik) []string {
	var out []string
	for _, w := range wyniki {
		a := w.Decyzja.Akcja
		poprz, byl := d.Stan[w.Symbol]
		d.Stan[w.Symbol] = a
		if a == "NIC" || (byl && poprz == a) {
			continue
		}
		dec := w.Decyzja
		t := fmt.Sprintf("%s <b>%s</b>: %s", emojiAkcji(a), html_(strings.TrimSuffix(w.Symbol, "=X")), html_(a))
		if dec.Poziomy {
			t += fmt.Sprintf(" %s, SL %s", f5(dec.Cena), f5(dec.SL))
			if len(dec.TP) > 0 {
				t += fmt.Sprintf(", TP1 %s", f5(dec.TP[0].Cena))
			}
			if dec.Loty > 0 {
				t += fmt.Sprintf(" · %.2f lota", dec.Loty)
			}
		}
		if dec.Zlecenie != "—" && dec.Zlecenie != "" {
			t += " · " + html_(dec.Zlecenie)
		}
		out = append(out, t)
	}
	return out
}

func html_(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
