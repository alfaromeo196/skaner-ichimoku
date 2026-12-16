//go:build windows

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32  = syscall.NewLazyDLL("kernel32.dll")
	user32    = syscall.NewLazyDLL("user32.dll")
	maKonsole bool
)

const (
	bezOkna        = 0x08000000 // CREATE_NO_WINDOW
	odlaczony      = 0x00000008 // DETACHED_PROCESS
	nowaGrupa      = 0x00000200 // CREATE_NEW_PROCESS_GROUP
	mbTakNie       = 0x00000004
	mbIkonaInfo    = 0x00000040
	mbIkonaPytanie = 0x00000020
	mbIkonaBlad    = 0x00000010
	idTak          = 6
)

// Program jest aplikacją okienkową (bez czarnego okna). Uruchomiony z wiersza poleceń
// podłącza się do jego konsoli, żeby wypisywać komunikaty.
func przygotujKonsole() {
	r, _, _ := kernel32.NewProc("AttachConsole").Call(uintptr(0xFFFFFFFF))
	if r != 0 {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout, os.Stderr = f, f
			maKonsole = true
		}
	} else if h, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != syscall.InvalidHandle {
		maKonsole = true // przekierowane wyjście lub zwykła konsola
	}
	kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	kernel32.NewProc("SetConsoleCP").Call(65001)
}

func wyjscieKonsoli() io.Writer {
	if maKonsole {
		return os.Stdout
	}
	return io.Discard
}

func okno(tytul, tekst string, styl uintptr) int {
	t, _ := syscall.UTF16PtrFromString(tytul)
	m, _ := syscall.UTF16PtrFromString(tekst)
	r, _, _ := user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), styl|0x00010000) // MB_SETFOREGROUND
	return int(r)
}

func komunikat(tytul, tekst string)      { okno(tytul, tekst, mbIkonaInfo) }
func komunikatBledu(tytul, tekst string) { okno(tytul, tekst, mbIkonaBlad) }
func pytanie(tytul, tekst string) bool   { return okno(tytul, tekst, mbTakNie|mbIkonaPytanie) == idTak }

func ukryte(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: bezOkna}
	return cmd
}

func uruchomOdlaczony(exe string, arg ...string) error {
	cmd := exec.Command(exe, arg...)
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: odlaczony | nowaGrupa}
	return cmd.Start()
}

// przeglądarka w trybie aplikacji: osobne okno bez paska adresu i kart
func znajdzPrzegladarke() string {
	var kand []string
	for _, zm := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if d := os.Getenv(zm); d != "" {
			kand = append(kand,
				filepath.Join(d, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(d, "Google", "Chrome", "Application", "chrome.exe"))
		}
	}
	for _, p := range kand {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func otworzOknoAplikacji(adres, baza string) {
	if p := znajdzPrzegladarke(); p != "" {
		profil := filepath.Join(baza, "okno")
		cmd := exec.Command(p, "--app="+adres, "--window-size=1440,920", "--user-data-dir="+profil,
			"--no-first-run", "--no-default-browser-check", "--disable-features=Translate")
		if cmd.Start() == nil {
			return
		}
	}
	otworz(adres)
}

func katalogInstalacji() string {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" {
		d = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
	}
	return filepath.Join(d, "SkanerIchimoku")
}

func psTekst(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// skrót .lnk na pulpicie i w menu Start (przez Windows Script Host)
func utworzSkroty(exe string) error {
	skrypt := `$w = New-Object -ComObject WScript.Shell
foreach ($f in @([Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('Programs'))) {
  if ($f) {
    $s = $w.CreateShortcut((Join-Path $f ` + psTekst(nazwaAplikacji()+".lnk") + `))
    $s.TargetPath = ` + psTekst(exe) + `
    $s.WorkingDirectory = ` + psTekst(filepath.Dir(exe)) + `
    $s.IconLocation = ` + psTekst(exe+",0") + `
    $s.Description = ` + psTekst(nazwaAplikacji()+" – pary FX i metale") + `
    $s.Save()
  }
}`
	return ukryte(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", skrypt)).Run()
}

func skrotIstnieje() bool {
	out, err := ukryte(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Test-Path (Join-Path ([Environment]::GetFolderPath('Desktop')) "+psTekst(nazwaAplikacji()+".lnk")+")")).Output()
	return err == nil && strings.Contains(string(out), "True")
}

func zadanieIstnieje(nazwa string) bool {
	return ukryte(exec.Command("schtasks", "/query", "/tn", nazwa)).Run() == nil
}
