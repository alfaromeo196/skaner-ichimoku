package main

// Samoinstalacja: pierwszy dwuklik na pobranym SkanerIchimoku.exe kopiuje program do stałego
// folderu (%LOCALAPPDATA%\SkanerIchimoku), przenosi ustawienia i dziennik, tworzy ikonę na pulpicie
// i w menu Start. Kolejne wersje instalują się tak samo – ustawienia i dziennik zostają.

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var plikiDoPrzeniesienia = []string{"config.json", "dziennik_sygnalow_D1.json", "dziennik_sygnalow_H4.json", "telegram_token.txt"}

func tenSamFolder(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func kopiujPlik(z, do string) error {
	src, err := os.Open(z)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := do + ".nowy"
	dst, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(tmp)
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	var e error
	for i := 0; i < 10; i++ { // stara kopia mogła się jeszcze nie zamknąć
		os.Remove(do)
		if e = os.Rename(tmp, do); e == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	os.Remove(tmp)
	return e
}

func kopiujKatalog(z, do string) {
	filepath.WalkDir(z, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(z, p)
		cel := filepath.Join(do, rel)
		if d.IsDir() {
			os.MkdirAll(cel, 0o755)
			return nil
		}
		if _, err := os.Stat(cel); err == nil {
			return nil
		}
		kopiujPlik(p, cel)
		return nil
	})
}

// zwraca true, gdy program został zainstalowany i uruchomiony z nowego miejsca (ta kopia ma się zakończyć)
func instalujJesliTrzeba(baza string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	cel := katalogInstalacji()
	if tenSamFolder(filepath.Dir(exe), cel) {
		go func() { // ikona usunięta z pulpitu? odtwórz ją w tle
			if !skrotIstnieje() {
				utworzSkroty(exe)
			}
		}()
		return false
	}
	celExe := filepath.Join(cel, plikAplikacji())
	_, jest := os.Stat(celExe)
	var tresc string
	if jest == nil {
		tresc = fmt.Sprintf("Zaktualizować %s do wersji %s?\n\nUstawienia, dziennik sygnałów i raporty zostaną zachowane.\n\n"+
			"Tak – zaktualizuj i otwórz.\nNie – uruchom tę kopię bez instalowania.", nazwaAplikacji(), wersja)
	} else {
		tresc = fmt.Sprintf("Zainstalować %s %s na tym komputerze?\n\nProgram zostanie zapisany w folderze:\n%s\n\n"+
			"Na pulpicie i w menu Start pojawi się ikona „%s” – później wystarczy ją kliknąć.\n\n"+
			"Tak – zainstaluj i otwórz.\nNie – uruchom bez instalowania.", nazwaAplikacji(), wersja, cel, nazwaAplikacji())
	}
	if !pytanie(nazwaAplikacji(), tresc) {
		return false
	}
	if pp, ok := dzialajacaKopia(cel); ok {
		zamknijKopie(pp)
		time.Sleep(1500 * time.Millisecond)
	}
	if err := os.MkdirAll(cel, 0o755); err != nil {
		komunikatBledu(nazwaAplikacji(), "Nie udało się utworzyć folderu "+cel+":\n"+err.Error())
		return false
	}
	if err := kopiujPlik(exe, celExe); err != nil {
		komunikatBledu(nazwaAplikacji(), "Nie udało się skopiować programu:\n"+err.Error()+
			"\n\nJeśli program jest otwarty, zamknij go i spróbuj ponownie.")
		return false
	}
	// ustawienia i dziennik z folderu, z którego uruchomiono pobrany program (np. poprzednia wersja)
	for _, f := range plikiDoPrzeniesienia {
		z, do := filepath.Join(baza, f), filepath.Join(cel, f)
		if _, err := os.Stat(z); err != nil {
			continue
		}
		if _, err := os.Stat(do); err == nil {
			continue // w instalacji już jest – nie nadpisujemy
		}
		kopiujPlik(z, do)
	}
	if st, err := os.Stat(filepath.Join(baza, "raporty")); err == nil && st.IsDir() {
		kopiujKatalog(filepath.Join(baza, "raporty"), filepath.Join(cel, "raporty"))
	}
	if err := utworzSkroty(celExe); err != nil {
		log.Printf("Nie udało się utworzyć skrótów: %v", err)
	}
	if err := uruchomOdlaczony(celExe, "-po-instalacji"); err != nil {
		komunikatBledu(nazwaAplikacji(), "Program zainstalowany, ale nie udało się go uruchomić:\n"+err.Error()+
			"\n\nUruchom go ikoną „"+nazwaAplikacji()+"” na pulpicie.")
	}
	return true
}

// po instalacji/aktualizacji: zadania Harmonogramu wskazują nowe miejsce programu
func aktualizujZadania(cfg Konfig) {
	if jestStart() {
		return
	}
	for _, z := range []struct {
		nazwa string
		iw    string
	}{{"Skaner Ichimoku", "D1"}, {"Skaner Ichimoku H4", "H4"}} {
		if zadanieIstnieje(z.nazwa) {
			ustawInterwal(z.iw)
			if err := zainstaluj(cfg, false); err != nil {
				log.Printf("Nie zaktualizowano zadania %s: %v", z.nazwa, err)
			} else {
				log.Printf("Zadanie „%s” wskazuje teraz nowy folder programu.", z.nazwa)
			}
		}
	}
	ustawInterwal(cfg.Interwal)
}
