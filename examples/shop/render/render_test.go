package render

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Each case file holds three lines: quantity, name, expected output.
func TestLineCases(t *testing.T) {
	files, err := filepath.Glob("testdata/cases/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			qty, _ := strconv.Atoi(lines[0])
			if got := Line(qty, lines[1]); got != lines[2] {
				t.Errorf("got %q, want %q", got, lines[2])
			}
		})
	}
}
