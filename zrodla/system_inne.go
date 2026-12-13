//go:build !windows

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func przygotujKonsole()                  {}
func wyjscieKonsoli() io.Writer          { return os.Stdout }
func komunikat(tytul, tekst string)      { fmt.Printf("[%s] %s\n", tytul, tekst) }
func komunikatBledu(tytul, tekst string) { fmt.Printf("[%s] BŁĄD: %s\n", tytul, tekst) }
func pytanie(tytul, tekst string) bool   { return false }
func ukryte(cmd *exec.Cmd) *exec.Cmd     { return cmd }
func uruchomOdlaczony(exe string, arg ...string) error {
	cmd := exec.Command(exe, arg...)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}
func otworzOknoAplikacji(adres, baza string) { otworz(adres) }
func katalogInstalacji() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".skaner-ichimoku")
}
func utworzSkroty(exe string) error     { return nil }
func skrotIstnieje() bool               { return true }
func zadanieIstnieje(nazwa string) bool { return false }
