package parser

import (
	"os"
	"path/filepath"
	"testing"
)

// Each case compares Normalize(input) with testdata/<name>.golden.
var cases = []struct{ name, input string }{
	{"basic", "Host: shop.example\nAccept: text/plain\n"},
	{"quoted", "X-Token: \"abc\"\n"},
}

func TestNormalize(t *testing.T) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata", c.name+".golden"))
			if err != nil {
				t.Fatal(err)
			}
			if got := Normalize(c.input); got != string(want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
