package cart

import (
	"os"
	"testing"
)

func TestTotal(t *testing.T) {
	data, err := os.ReadFile("testdata/prices.csv")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Total(string(data))
	if err != nil || got != 1748 {
		t.Fatalf("Total = %d, %v; want 1748", got, err)
	}
}
