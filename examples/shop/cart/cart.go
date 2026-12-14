// Package cart totals prices.
package cart

import (
	"strconv"
	"strings"
)

// Total adds up the second column of "sku,cents" lines.
func Total(csv string) (int, error) {
	sum := 0
	for _, line := range strings.Split(strings.TrimSpace(csv), "\n") {
		_, cents, _ := strings.Cut(line, ",")
		n, err := strconv.Atoi(cents)
		if err != nil {
			return 0, err
		}
		sum += n
	}
	return sum, nil
}
