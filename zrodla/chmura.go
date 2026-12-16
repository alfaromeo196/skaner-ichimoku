package main

// Tryb „chmura” (5.0): skan D1 uruchamiany na serwerach GitHub (GitHub Actions) i publikowany
// jako strona (GitHub Pages). Strona działa w każdej przeglądarce i na telefonie (PWA).
// Uruchomienie: ./skaner -chmura docs

import (
	_ "embed"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed ikona_192.png
var ikona192 []byte

//go:embed ikona_512.png
var ikona512 []byte

const manifestPWA = `{
  "name": "Skaner Ichimoku",
  "short_name": "Ichimoku",
  "start_url": "./",
  "scope": "./",
  "display": "standalone",
  "background_color": "#14181f",
  "theme_color": "#14181f",
  "lang": "pl",
  "icons": [
    {"src": "ikona-192.png", "sizes": "192x192", "type": "image/png"},
    {"src": "ikona-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any maskable"}
  ]
}
`

// service worker: najpierw sieć, bez sieci ostatnia zapisana wersja (np. w metrze)
const swPWA = `const C='ichimoku-v1';
self.addEventListener('install',e=>self.skipWaiting());
self.addEventListener('activate',e=>e.waitUntil(self.clients.claim()));
self.addEventListener('fetch',e=>{
  if(e.request.method!=='GET'||new URL(e.request.url).origin!==location.origin)return;
  e.respondWith(fetch(e.request).then(r=>{const k=r.clone();caches.open(C).then(c=>c.put(e.request,k));return r;})
    .catch(()=>caches.match(e.request)));
});
`

// pasek u góry strony w chmurze + PWA w <head> + responsywność
func dodajPasekChmury(strona, tytul, aktywna string, dataSkanu time.Time) string {
	repo := os.Getenv("GITHUB_REPOSITORY")
	odswiez := ""
	if repo != "" {
		odswiez = fmt.Sprintf(`<a href="https://github.com/%s/actions/workflows/skan.yml" target="_blank" rel="noopener">Odśwież ↗</a>`, html.EscapeString(repo))
	}
	glowa := `<meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex, nofollow">` +
		`<link rel="manifest" href="manifest.webmanifest"><meta name="theme-color" content="#14181f">` +
		`<link rel="apple-touch-icon" href="ikona-192.png"><meta name="apple-mobile-web-app-capable" content="yes">` +
		`<meta name="apple-mobile-web-app-title" content="Ichimoku"><style>` + stylChmury + `</style>`
	strona = strings.Replace(strona, "</head>", glowa+"</head>", 1)
	strona = strings.Replace(strona, " Wersję 4h wybierzesz przełącznikiem „H4 · 4 godziny” u góry okna.", "", 1)
	strona = strings.Replace(strona, " Wersję dzienną wybierzesz przełącznikiem „D1 · dzienny” u góry okna.", "", 1)
	link := func(href, txt string) string {
		kl := ""
		if href == aktywna {
			kl = ` class="akt"`
		}
		return fmt.Sprintf(`<a href="%s"%s>%s</a>`, href, kl, txt)
	}
	pasek := `<nav class="pasek-chm"><b>Skaner Ichimoku</b><span>dane z ` + dataSkanu.In(strefaPL).Format("02.01 15:04") + `</span>` +
		link("./", "D1 dziś") + link("h4.html", "H4") + link("plan.html", "Plan tygodnia") + link("wyniki.html", "Wyniki") + link("archiwum.html", "Archiwum") + odswiez + `</nav>`
	strona = regexp.MustCompile(`<body[^>]*>`).ReplaceAllStringFunc(strona, func(s string) string { return s + pasek })
	strona = strings.Replace(strona, "</body>", `<script>if('serviceWorker' in navigator)navigator.serviceWorker.register('sw.js').catch(()=>{});</script></body>`, 1)
	return strona
}

const stylChmury = `
.pasek-chm{position:sticky;top:0;z-index:20;display:flex;flex-wrap:wrap;gap:6px 14px;align-items:center;background:#14181f;color:#fff;
 padding:10px 14px;margin:-24px -16px 14px;font:14px/1.3 "Segoe UI",system-ui,sans-serif}
.pasek-chm b{font-size:16px}.pasek-chm span{color:#9aa4b2;font-size:12.5px;margin-right:auto}
.pasek-chm a{color:#fff;text-decoration:none;padding:6px 10px;border-radius:8px;background:#262c36}
.pasek-chm a.akt{background:#1f8a5b}
img,svg{max-width:100%;height:auto}
table{display:block;overflow-x:auto}
@media(max-width:700px){body{margin:12px auto;padding:0 10px}.pasek-chm{margin:-12px -10px 12px}.k42-3{grid-template-columns:1fr}
 .tvp,.tvbox{display:none}h1{font-size:19px}}
`

func zapiszPlik(sc string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(sc), 0o755); err != nil {
		return err
	}
	return os.WriteFile(sc, b, 0o644)
}

// skan D1 i strona w katalogu docs (GitHub Pages)
func adresStrony() string {
	if r := os.Getenv("GITHUB_REPOSITORY"); strings.Contains(r, "/") {
		c := strings.SplitN(r, "/", 2)
		return "https://" + c[0] + ".github.io/" + c[1] + "/"
	}
	return ""
}

// wysyła wiadomości, łącząc je w paczki do ok. 3500 znaków (limit Telegrama to 4096)
func wyslijWiadomosci(cfg Konfig, msgs []string) {
	var paczka []string
	dl := 0
	wyslij := func() {
		if len(paczka) == 0 {
			return
		}
		if err := wyslijTelegram(cfg, strings.Join(paczka, "\n\n")); err != nil {
			log.Printf("Telegram: błąd wysyłki – %v", err)
		} else {
			log.Printf("Telegram: wysłano %d wiadomości", len(paczka))
		}
		paczka, dl = nil, 0
	}
	for _, m := range msgs {
		if dl+len(m) > 3500 {
			wyslij()
		}
		paczka = append(paczka, m)
		dl += len(m) + 2
	}
	wyslij()
}

// iv: D1 – skan dzienny; H4 – skan po świecy 4h (D1 z aktualnym potwierdzeniem H4 + raport H4);
// TG – tylko komendy z Telegrama i prowadzenie pozycji; TYDZIEN – niedzielne podsumowanie
func trybChmury(cfgPlik, baza, katalog, csvDir, iv string) error {
	cfg, err := wczytajKonfig(cfgPlik)
	if err != nil {
		return err
	}
	iv = strings.ToUpper(iv)
	wChmurze, opisSkanu = true, "chmura, skan "+iv
	if zegarowy() {
		opisSkanu += " na zegar"
	} else if os.Getenv("GITHUB_EVENT_NAME") == "workflow_dispatch" {
		opisSkanu += " ręcznie"
	}
	cfg.Interwal = "D1"
	ustawInterwal("D1")
	cfg.TrybRaportu = "pelny" // strona otwiera się w widoku „Pełny”
	cfg.OtworzRaport = false
	if !filepath.IsAbs(katalog) {
		katalog = filepath.Join(baza, katalog)
	}
	cfg.KatalogRaportow = filepath.Join(katalog, "raporty")
	// Telegram z sekretów GitHub (gdy ustawione)
	if t := os.Getenv("ICHIMOKU_TELEGRAM_CHAT"); t != "" && os.Getenv("ICHIMOKU_TELEGRAM_TOKEN") != "" {
		cfg.Telegram.Wlaczony, cfg.Telegram.ChatID = true, t
	}
	// kapitał i ryzyko z ukrytych ustawień GitHub (nie trafiają do publicznego config.json)
	if v, ok := parsujLiczbe(strings.TrimSpace(os.Getenv("ICHIMOKU_KAPITAL"))); ok && v > 0 {
		cfg.Kapital = v
	}
	if v, ok := parsujLiczbe(strings.TrimSpace(os.Getenv("ICHIMOKU_RYZYKO"))); ok && v > 0 && v <= 5 {
		cfg.RyzykoProc = v
	}
	if os.Getenv("OANDA_TOKEN") != "" && cfg.OandaKonto != "" {
		cfg.ZrodloDanych = "oanda"
	}
	cfgTG := cfg
	cfg.Telegram.Wlaczony = false // skan nie wysyła sam – wiadomości składamy niżej, bez powtórzeń
	teraz := time.Now()
	if cfg.KalendarzMakro && csvDir == "" {
		wczytajKalendarz(baza, teraz)
	}
	var msgs []string
	switch iv {
	case "TG":
		msgs = obslugaTelegramu(cfgTG, baza, nil, nil, nil, teraz)
		if cfgTG.Telegram.Wlaczony && len(msgs) > 0 {
			wyslijWiadomosci(cfgTG, msgs)
		}
		return nil
	case "TYDZIEN":
		zapiszWyniki(katalog, baza, teraz)
		if cfgTG.Telegram.Wlaczony {
			wyslijWiadomosci(cfgTG, []string{podsumowanieTygodnia(baza, teraz, adresStrony())})
		}
		return nil
	}
	plik, err := skanuj(cfg, baza, csvDir)
	if err != nil {
		return err
	}
	wynikiD1, rej, nowe := ostatnieWyniki, ostatniRejestr, ostatnioNowe
	raport, err := os.ReadFile(plik)
	if err != nil {
		return err
	}
	// strona główna = najnowszy raport D1 (ścieżki do plików raportu względem katalogu docs)
	if err := zapiszPlik(filepath.Join(katalog, "index.html"), []byte(dodajPasekChmury(string(raport), "Dziś", "./", teraz))); err != nil {
		return err
	}
	if p, err := os.ReadFile(filepath.Join(filepath.Dir(plik), "plan_tygodnia.html")); err == nil {
		s := strings.Replace(string(p), "#plan{display:none}", "", 1)
		zapiszPlik(filepath.Join(katalog, "plan.html"), []byte(dodajPasekChmury(s, "Plan tygodnia", "plan.html", teraz)))
	}
	if iv == "H4" || iv == "D1" { // raport H4 – pełny skan wszystkich par na świecach 4h (bez osobnych powiadomień)
		cfgH4 := cfg
		cfgH4.Interwal, cfgH4.TrybPoczatkujacy = "H4", false
		cfgH4.Sledzenie = false // H4 tylko potwierdza D1 – wejścia z H4 są śledzone w dzienniku D1 (źródło „H4 w strefie D1”)
		ustawInterwal("H4")
		ph, err := skanuj(cfgH4, baza, csvDir)
		ustawInterwal("D1")
		if err != nil {
			log.Printf("Skan H4: %v", err)
		} else if r, err := os.ReadFile(ph); err == nil {
			zapiszPlik(filepath.Join(katalog, "h4.html"), []byte(dodajPasekChmury(string(r), "H4", "h4.html", teraz)))
		}
	}
	msgs = obslugaTelegramu(cfgTG, baza, wynikiD1, rej, nowe, teraz)
	zapiszWyniki(katalog, baza, teraz)
	zapiszPlik(filepath.Join(katalog, "manifest.webmanifest"), []byte(manifestPWA))
	zapiszPlik(filepath.Join(katalog, "sw.js"), []byte(swPWA))
	zapiszPlik(filepath.Join(katalog, "ikona-192.png"), ikona192)
	zapiszPlik(filepath.Join(katalog, "ikona-512.png"), ikona512)
	zapiszPlik(filepath.Join(katalog, ".nojekyll"), nil)
	if err := archiwumChmury(katalog, teraz); err != nil {
		log.Printf("Archiwum: %v", err)
	}
	log.Printf("Strona zapisana w %s", katalog)
	if os.Getenv("GITHUB_EVENT_NAME") == "workflow_dispatch" && !zegarowy() { // ręczne „Run workflow” – potwierdzenie, że Telegram działa
		msgs = append(msgs, "✅ Skaner Ichimoku w chmurze: skan "+iv+" z "+teraz.In(strefaPL).Format("02.01 15:04")+" zakończony. Powiadomienia działają.\n"+adresStrony())
	}
	if !cfgTG.Telegram.Wlaczony {
		if len(msgs) > 0 {
			log.Printf("Telegram: brak sekretów ICHIMOKU_TELEGRAM_TOKEN / ICHIMOKU_TELEGRAM_CHAT – %d wiadomości niewysłanych", len(msgs))
		}
	} else if len(msgs) > 0 {
		wyslijWiadomosci(cfgTG, msgs)
	} else {
		log.Printf("Telegram: nic nowego – bez powiadomienia")
	}
	return nil
}

func zapiszWyniki(katalog, baza string, teraz time.Time) {
	strona := "<!DOCTYPE html><html lang='pl'><head><meta charset='utf-8'><title>Wyniki – Skaner Ichimoku</title><style>" + stylHTML + stylWynikow + "</style></head><body>" +
		wynikiHTML(baza, teraz) + "</body></html>"
	zapiszPlik(filepath.Join(katalog, "wyniki.html"), []byte(dodajPasekChmury(strona, "Wyniki", "wyniki.html", teraz)))
}

// archiwum: ostatnie 40 raportów, starsze usuwane
func archiwumChmury(katalog string, teraz time.Time) error {
	kat := filepath.Join(katalog, "raporty")
	wpisy, err := os.ReadDir(kat)
	if err != nil {
		return err
	}
	var dni []string
	for _, w := range wpisy {
		if w.IsDir() {
			if _, err := os.Stat(filepath.Join(kat, w.Name(), "raport.html")); err == nil {
				dni = append(dni, w.Name())
			}
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dni)))
	var d1, h4 []string
	for _, d := range dni {
		if strings.HasPrefix(d, "H4_") {
			if len(h4) >= 18 { // ok. 3 dni świec 4h
				os.RemoveAll(filepath.Join(kat, d))
				continue
			}
			h4 = append(h4, d)
		} else {
			if len(d1) >= 40 {
				os.RemoveAll(filepath.Join(kat, d))
				continue
			}
			d1 = append(d1, d)
		}
	}
	dni = d1
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html lang='pl'><head><meta charset='utf-8'><title>Archiwum – Skaner Ichimoku</title><style>" + stylHTML + "</style></head><body>")
	b.WriteString("<h1>Archiwum raportów D1</h1><ul>")
	for _, d := range dni {
		fmt.Fprintf(&b, "<li><a href='raporty/%s/raport.html'>%s</a>", html.EscapeString(d), html.EscapeString(d))
		if _, err := os.Stat(filepath.Join(kat, d, "plan_tygodnia.html")); err == nil {
			fmt.Fprintf(&b, " · <a href='raporty/%s/plan_tygodnia.html'>plan tygodnia</a>", html.EscapeString(d))
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ul><p class='mn'>Raporty z ostatnich 40 skanów D1.</p>")
	if len(h4) > 0 {
		b.WriteString("<h2>Raporty H4</h2><ul>")
		for _, d := range h4 {
			fmt.Fprintf(&b, "<li><a href='raporty/%s/raport.html'>%s</a></li>", html.EscapeString(d), html.EscapeString(strings.Replace(strings.TrimPrefix(d, "H4_"), "_", " ", 1)))
		}
		b.WriteString("</ul><p class='mn'>Ostatnie 18 skanów H4.</p>")
	}
	b.WriteString("</body></html>")
	return zapiszPlik(filepath.Join(katalog, "archiwum.html"), []byte(dodajPasekChmury(b.String(), "Archiwum", "archiwum.html", teraz)))
}

// zegarowy – skan wywołany przez zewnętrzny zegar (cron-job.org, inputs.zegar = "tak"):
// bez wiadomości „✅ skan zakończony”, żeby co wieczór nie przychodziło nic zbędnego.
func zegarowy() bool { return strings.EqualFold(strings.TrimSpace(os.Getenv("SKAN_ZEGAR")), "tak") }
