package tokens

import (
	"fmt"
	"strings"
)

// Tokens says a count of tokens short: 950, 10.5k, 400k, 1.6M.
func Tokens(n int) string {
	trim := func(f float64, unit string) string {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0") + unit
	}
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 1000000:
		return trim(float64(n)/1000, "k")
	}
	return trim(float64(n)/1000000, "M")
}
