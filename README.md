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

## Punktualny skan po zamknięciu D1 – zewnętrzny zegar (od 5.6)

Zegar GitHuba (`schedule`) bywa spóźniony o 20–90 minut, a w szczycie pomija przebiegi.
14.12.2026 skan D1 z 23:20 ruszył o 0:37. Skan uruchomiony przez **Run workflow** (`workflow_dispatch`)
startuje zwykle w ciągu minuty – dlatego zewnętrzny zegar woła go o stałej godzinie.
Stare harmonogramy zostają jako zapas; sygnał nie przyjdzie drugi raz (rejestr sytuacji).

**1. Token GitHub (tylko do uruchamiania skanu)**
GitHub → zdjęcie profilu → **Settings → Developer settings → Personal access tokens → Fine-grained tokens → Generate new token**:
- Token name: `zegar-skanera`, Expiration: 1 rok,
- Repository access: **Only select repositories** → `skaner-ichimoku`,
- Permissions → Repository permissions → **Actions: Read and write** (nic więcej),
- **Generate token** i skopiuj (pokazuje się tylko raz). Nie wklejaj go do czatu ani do plików w repozytorium.

**2. Zegar – [cron-job.org](https://cron-job.org) (darmowe konto)** → **Create cronjob**:
- Title: `Skaner D1`
- URL: `https://api.github.com/repos/alfaromeo196/skaner-ichimoku/actions/workflows/skan.yml/dispatches`
- Execution schedule: **Custom** – godzina **23:07**, dni **poniedziałek–piątek**, strefa czasowa **Europe/Warsaw**
  (świeca D1 zamyka się o 23:00 czasu polskiego przez cały rok; 23:07 daje Yahoo kilka minut na dane).
- Zakładka **Advanced**:
  - Request method: **POST**
  - Headers: `Authorization` = `Bearer TWÓJ_TOKEN`, `Accept` = `application/vnd.github+json`, `X-GitHub-Api-Version` = `2022-11-28`
  - Request body: `{"ref":"main","inputs":{"interwal":"D1","zegar":"tak"}}`
    (`"zegar":"tak"` – bez wiadomości „✅ skan zakończony”; przy teście jej więc nie będzie, sprawdź zakładkę Actions)
- **Create** → **Test run**: odpowiedź **204** = działa, a w zakładce **Actions** pojawia się skan D1.
  401 – zły token; 404 – zła nazwa repozytorium albo token bez dostępu do niego; 422 – zła treść (body).

Opcjonalnie tak samo skan H4 – body `{"ref":"main","inputs":{"interwal":"H4","zegar":"tak"}}`, godziny 3:07, 7:07, 11:07, 15:07, 19:07
(zamknięcia świec 4h w czasie polskim; latem w USA przez kilka tygodni przesunięcie o godzinę).

Wiadomość mówi teraz, skąd przyszła: na której świecy D1 oparty jest sygnał, kiedy i który przebieg go wykrył
(„chmura, skan D1 na zegar/ręcznie”, „chmura, skan H4”) oraz czy to **zmiana w ciągu dnia** na tej samej świecy
(skan H4 sprawdza też wykres 4h, bieżącą cenę i blokadę przed publikacjami) – wtedy tytuł „↻ Sygnał D1 – zmiana w ciągu dnia”.

## Telegram (opcjonalnie)

**Settings → Secrets and variables → Actions → New repository secret**, dodaj dwa sekrety:
- `ICHIMOKU_TELEGRAM_TOKEN` – token bota od @BotFather,
- `ICHIMOKU_TELEGRAM_CHAT` – Twój chat_id. Jak go odczytać: napisz do swojego bota w Telegramie, potem otwórz w przeglądarce
  `https://api.telegram.org/botTWÓJ_TOKEN/getUpdates` i znajdź `"chat":{"id":123456789` – ta liczba to chat_id.

Skaner napisze tylko wtedy, gdy coś się zmieni. Sekrety są niewidoczne dla innych.

Od 5.6 program **SkanerIchimoku.exe na komputerze nie wysyła** wiadomości na Telegram – robi to tylko chmura.
Wcześniej ten sam sygnał przychodził dwa razy, o różnych godzinach, bo komputer i chmura mają osobne rejestry.
Jeśli nie używasz chmury: panel → Ustawienia → Telegram → **Wysyłaj także z tego komputera**.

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
