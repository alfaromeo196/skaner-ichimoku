package main

import (
	"math"
	"testing"
)

func TestMetaleIPaaryKrzyzowe(t *testing.T) {
	cfg := domyslnaKonfig()
	ile := 0
	for _, g := range cfg.Grupy {
		ile += len(cfg.Instrumenty[g])
	}
	if ile != 24 {
		t.Fatalf("instrumentów: %d", ile)
	}
	if symbolYahoo("XAUUSD=X") != "GC=F" || symbolYahoo("XAGUSD=X") != "SI=F" || symbolYahoo("EURGBP=X") != "EURGBP=X" {
		t.Fatal("symbol Yahoo")
	}
	if rozmiarPipsa("XAUUSD=X") != 0.1 || rozmiarPipsa("XAGUSD=X") != 0.01 || rozmiarPipsa("GBPNZD=X") != 0.0001 {
		t.Fatal("pips")
	}
	// złoto: wejście 2650, stop 2630 = 200 pipsów, 1 pips = 0,1 USD × 100 uncji = 10 USD/lot
	k := &Kursy{zamk: map[string]float64{"USDPLN": 4.0}, cache: map[string]float64{}, brak: map[string]bool{}}
	cfg.Kapital, cfg.RyzykoProc = 100000, 1
	d := Decyzja{Poziomy: true, Cena: 2650, SL: 2630}
	wielkoscPozycji(&d, "XAUUSD=X", cfg, k)
	if math.Abs(d.SLPips-200) > 1e-6 || math.Abs(d.WartPipsa-40) > 1e-6 || math.Abs(d.Loty-0.12) > 1e-9 {
		t.Fatalf("złoto: %+v", d)
	}
	if _, _, ok := walutyPary("XAUUSD=X"); !ok || !jestMetal("XAGUSD=X") || jestMetal("EURUSD=X") {
		t.Fatal("waluty metalu")
	}
}
