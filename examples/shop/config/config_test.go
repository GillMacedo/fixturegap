package config

import (
	_ "embed"
	"os"
	"testing"
)

//go:embed testdata/defaults.conf
var defaults string

func TestDefaults(t *testing.T) {
	if got := Parse(defaults)["currency"]; got != "EUR" {
		t.Fatalf("currency = %q", got)
	}
}

func TestProduction(t *testing.T) {
	if os.Getenv("SHOP_CONFIG_PROD") == "" {
		t.Skip("SHOP_CONFIG_PROD not set")
	}
	data, err := os.ReadFile("testdata/prod.conf")
	if err != nil {
		t.Fatal(err)
	}
	if got := Parse(string(data))["currency"]; got != "USD" {
		t.Fatalf("currency = %q", got)
	}
}
