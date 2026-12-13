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

## Co i kiedy skanuje (wersja 5.2)

- **D1** – pon–pt ok. 23:20 czasu polskiego. Strona „D1 dziś” i „Plan tygodnia”. W tabeli „Sytuacje do handlu w tym tygodniu”
  są **pomysły** (wszystkie warunki dla początkującego) i **sygnały** (KUP/SPRZEDAJ na D1 na wszystkich 13 parach, z listą brakujących warunków).
- **H4** – po zamknięciu każdej świecy 4h, pon–pt. Strona „H4”: pełny raport 13 par na świecach 4h.
- **Telegram** – nowy pomysł lub sygnał D1 oraz każda zmiana sygnału H4. Ręczne „Run workflow” wysyła też wiadomość kontrolną.
- Strona otwiera się w widoku **Pełny**; przełącznik „Początkujący / Prosty / Pełny” jest u góry raportu.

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
