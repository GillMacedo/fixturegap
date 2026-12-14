// Package config reads "key=value" settings.
package config

import "strings"

// Parse returns the settings in text.
func Parse(text string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			m[k] = v
		}
	}
	return m
}
