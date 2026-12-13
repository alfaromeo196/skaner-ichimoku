# Skaner Ichimoku – wersja internetowa (D1 + H4)

Skaner liczy się sam od poniedziałku do piątku ok. 23:20 czasu polskiego, na darmowych serwerach GitHub,
bez Twojego komputera. Wynik jest stroną internetową, którą otworzysz w pracy i na telefonie.
To narzędzie do nauki metody Ichimoku, nie porada inwestycyjna.

## Jednorazowe ustawienie (ok. 15 minut)

1. **Konto.** Załóż darmowe konto na [github.com](https://github.com) (Sign up).
2. **Repozytorium.** Kliknij **+** (prawy górny róg) → **New repository**.
   Nazwa: `skaner-ichimoku`, zaznacz **Public**, kliknij **Create repository**.
3. **Wgraj pliki.** Na stronie nowego repozytorium kliknij link **uploading an existing file**.
   Otwórz rozpakowany folder `skaner-ichimoku`, zaznacz **wszystko** w środku
   (`.github`, `docs`, `skaner`, `config.json`, `README.md`) i przeciągnij do okna przeglądarki.
   Na dole kliknij **Commit changes**.
   - Sprawdź, czy na liście plików repozytorium jest folder `.github`. Jeśli go nie ma:
     **Add file → Create new file**, w polu nazwy wpisz `.github/workflows/skan.yml`,
     wklej zawartość pliku `skan.yml` z folderu `.github/workflows` i kliknij **Commit changes**.
4. **Włącz stronę.** **Settings** (zakładka repozytorium) → **Pages** →
   **Build and deployment → Source: GitHub Actions**.
5. **Pierwszy skan.** Zakładka **Actions** (jeśli pojawi się przycisk *I understand my workflows, go ahead and enable them* – kliknij go)
   → po lewej **Skan Ichimoku** → **Run workflow** (wybierz D1 albo H4) → zielony **Run workflow**.
   Po 3–5 minutach przy skanie pojawi się zielony ✓.
6. **Adres strony.** **Settings → Pages** – na górze: *Your site is live at*
   `https://TWÓJ-LOGIN.github.io/skaner-ichimoku/`. Zapisz go w zakładkach w pracy.
7. **Telefon jak aplikacja.**
   - Android (Chrome): otwórz adres → menu ⋮ → **Dodaj do ekranu głównego** (albo **Zainstaluj aplikację**).
   - iPhone (Safari): otwórz adres → **Udostępnij** → **Do ekranu początkowego**.

Od teraz strona odświeża się sama po każdym skanie. Na górze: **Dziś** (raport z pomysłem tygodnia),
**Plan tygodnia**, **Archiwum** (40 ostatnich skanów) i **Odśwież** (ręczny skan – wymaga zalogowania do GitHub).

## Co i kiedy skanuje (wersja 5.3)

- **D1** – pon–pt ok. 23:20 czasu polskiego. Strony „D1 dziś”, „Plan tygodnia” (z listą ważnych publikacji) i „H4”.
  W tabeli tygodnia są **pomysły** (wszystkie warunki) i **sygnały** (KUP/SPRZEDAJ na 13 parach z listą braków).
- **H4** – po zamknięciu każdej świecy 4h. Sprawdza aktywne sytuacje D1 z aktualnym potwierdzeniem H4.
  Gdy D1 i H4 są zgodne, przychodzi **jedna** wiadomość „✅ WEJDŹ TERAZ” z gotowym zleceniem (wejście, stop, TP, lot).
- **Telegram – komendy** (sprawdzane co godzinę, pon–pt):
  - `/wszedlem EURUSD` – zapis wejścia wg ostatniej sytuacji (albo `/wszedlem EURUSD 1.0852 0.05`)
  - `/wszedlem EURUSD sprzedaj 1.0852 1.0920` – pozycja spoza skanera (kierunek, cena, stop)
  - `/stop EURUSD 1.0870`, `/wyszedlem EURUSD 1.0790`, `/pozycje`, `/pomoc`
- **Prowadzenie pozycji**: TP1 (zamknij połowę, stop na wejście), stop, TP2, dzień zmiany jutro, zamknięcie D1 za chmurą,
  26 sesji bez TP1.
- **Kalendarz makro** (Forex Factory): ostrzeżenie przy sygnale; w trybie początkującego wejście wstrzymane na 24 h przed ważną publikacją.
- **Wyniki** – zakładka z wynikami Twoich transakcji i sygnałów skanera (pomysł vs sygnał). W niedzielę ok. 18:00 podsumowanie tygodnia na Telegram.
- Kapitał i ryzyko możesz ukryć: sekrety `ICHIMOKU_KAPITAL` (np. 25000) i `ICHIMOKU_RYZYKO` (np. 1) mają pierwszeństwo przed config.json.

## Ustawienia

W repozytorium kliknij `config.json` → ikona ołówka → zmień → **Commit changes**. Najważniejsze:

| Ustawienie | Co oznacza |
|---|---|
| `kapital`, `waluta_konta` | kapitał do liczenia wielkości pozycji |
| `ryzyko_proc` | ryzyko na transakcję w % (w trybie początkującym najwyżej 0,5) |
| `tryb_poczatkujacy` | `true` – pomysł tygodnia i proste słowa; `false` – pełny skaner |
| `pary_poczatkujacego` | pary w trybie początkującym, np. `["EURUSD=X","GBPUSD=X","USDJPY=X","AUDUSD=X"]` |
| `min_lot`, `krok_lota` | najmniejsza pozycja u brokera (np. `0.01`) |
| `prog_okazji`, `min_rr` | progi sygnałów (pełny skaner) |

## Telegram (opcjonalnie)

**Settings → Secrets and variables → Actions → New repository secret**, dodaj dwa sekrety:
- `ICHIMOKU_TELEGRAM_TOKEN` – token bota od @BotFather,
- `ICHIMOKU_TELEGRAM_CHAT` – Twój chat_id. Jak go odczytać: napisz do swojego bota w Telegramie, potem otwórz w przeglądarce
  `https://api.telegram.org/botTWÓJ_TOKEN/getUpdates` i znajdź `"chat":{"id":123456789` – ta liczba to chat_id.

Skaner napisze tylko wtedy, gdy coś się zmieni. Sekrety są niewidoczne dla innych.

## Gdy skan się nie udaje

W zakładce **Actions** skan ma czerwony ✗. Kliknij go, potem **skan**, i przeczytaj błąd.
Najczęściej Yahoo Finance zablokowało pobieranie z serwerów GitHub. Wtedy:
1. Załóż darmowe konto demo w OANDA (fxTrade Practice) i wygeneruj token API (Manage API Access).
2. Dodaj sekret `OANDA_TOKEN` z tym tokenem (jak przy Telegramie).
Skaner sam przełączy się na dane OANDA.

## Prywatność – przeczytaj

- Repozytorium i strona są **publiczne**. Adres jest trudny do zgadnięcia, a strona jest zablokowana dla wyszukiwarek,
  ale każdy, kto ma link, ją zobaczy – razem z kwotami liczonymi od kapitału z `config.json` i dziennikiem sygnałów.
  Jeśli nie chcesz pokazywać swojego kapitału, wpisz w `config.json` kwotę umowną.
- Tokeny Telegrama i OANDA trzymaj **tylko w sekretach**, nigdy w `config.json`.

## Dobrze wiedzieć

- GitHub może opóźnić start skanu o kilkanaście minut. Druga próba jest ok. 00:50.
- Harmonogram GitHub wyłącza się po 60 dniach bez zmian w repozytorium. Skaner zapisuje wyniki po każdym skanie,
  więc nie powinno się to zdarzyć – gdyby jednak: **Actions → Skan D1 → Enable workflow**.
- Nowa wersja programu: **Add file → Upload files**, przeciągnij nowy plik `skaner` i zatwierdź.
- Program na komputer (Skaner Ichimoku 4.4) działa dalej niezależnie od strony.
