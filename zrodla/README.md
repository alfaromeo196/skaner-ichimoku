# Źródła skanera (wersja 5.3)

Go, tylko biblioteka standardowa. Plik binarny `skaner` w katalogu głównym repozytorium jest budowany z tych źródeł.

## Budowanie

```
cd zrodla
go test ./...

# wersja dla GitHub Actions (Linux) – podmienia ../skaner
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o ../skaner .

# aplikacja na Windows (okno, ikona z rsrc_windows_amd64.syso)
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o SkanerIchimoku.exe .

# wariant „Ichimoku Start” (dla początkujących)
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui -X main.wariant=start" -o IchimokuStart.exe .
```

Uwaga: przy budowaniu wariantu Start ikona w `rsrc_windows_amd64.syso` jest ta sama co w pełnej wersji (osobny plik ikony Start nie jest w repozytorium).

## Ważniejsze pliki

- `main.go` – konfiguracja, analiza (Ichimoku, fale, czas, cena), ocena, skan, raport
- `iwm.go`, `raport_iwm.go` – pomiar fal, zasięgi ZN/ZP (także od A), Box Range, warunki końca fali
- `decyzja.go`, `potwierdzenie.go` – decyzja KUP/SPRZEDAJ, potwierdzenie z H4, wielkość pozycji
- `sytuacje.go` – rejestr sytuacji tygodnia (pomysł / sygnał)
- `transakcje.go` – „WEJDŹ TERAZ”, komendy Telegram, prowadzenie pozycji
- `makro.go` – kalendarz ważnych publikacji (Forex Factory)
- `wyniki.go` – zakładka Wyniki i podsumowanie tygodnia
- `chmura.go` – tryb GitHub Actions/Pages (D1, H4, TG, TYDZIEN)
- `panel.go`, `panel.html`, `aplikacja.go`, `instalacja.go` – aplikacja na komputer
- `pocz.go`, `plan.go`, `start.go` – tryb początkującego, plan tygodnia, Ichimoku Start

Narzędzie wskazuje sytuacje zgodne z metodą – nie jest poradą inwestycyjną.
