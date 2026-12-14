// Package parser turns "key: value" headers into lines of key=value.
package parser

import "strings"

// Normalize lowercases keys and trims values.
func Normalize(in string) string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(in), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		out = append(out, strings.ToLower(strings.TrimSpace(k))+"="+strings.Trim(strings.TrimSpace(v), `"`))
	}
	return strings.Join(out, "\n") + "\n"
}
