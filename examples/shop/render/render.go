// Package render formats an order line.
package render

import "fmt"

// Line formats a quantity and a name.
func Line(qty int, name string) string {
	return fmt.Sprintf("%dx %s", qty, name)
}
