package main

import "testing"

func TestParsujYahoo(t *testing.T) {
	js := `{"chart":{"result":[{"meta":{"gmtoffset":0},"timestamp":[1764547200,1764633600,1764720000],
	"indicators":{"quote":[{"open":[1.16,1.161,null],"high":[1.165,1.166,1.17],"low":[1.158,1.159,1.16],"close":[1.161,1.164,1.168]}]}}],"error":null}}`
	s, err := parsujYahoo([]byte(js))
	if err != nil || len(s) != 2 || s[1].C != 1.164 || s[0].Data.Format("2006-01-02") != "2025-12-01" {
		t.Fatalf("zły wynik: %v %+v", err, s)
	}
	_, err = parsujYahoo([]byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found, symbol may be delisted"}}}`))
	if err == nil {
		t.Fatal("brak błędu dla nieistniejącego symbolu")
	}
}
