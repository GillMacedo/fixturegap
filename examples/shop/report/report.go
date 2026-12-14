// Package report counts rows.
package report

import "strings"

// Rows counts non-empty lines.
func Rows(csv string) int {
	n := 0
	for _, l := range strings.Split(csv, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}
