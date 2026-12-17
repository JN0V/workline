package worktext

import (
	"regexp"
	"strconv"
	"strings"
)

// estimateWords is a size as the product owner writes it in a Scope,
// "about N lines", a few words between allowed ("about 200 lines of
// non-test Go", "about 50 new lines"): N, its number.
var estimateWords = regexp.MustCompile(`(?i)\b(about\s+)([0-9][0-9,]*)(\s+(?:[a-z-]+\s+){0,2}?lines\b)`)

// Estimate is the lines of code, tests apart, a Scope estimates: the
// first size it gives ("about N lines"); 0 for none, nothing measured.
func Estimate(scope string) int {
	m := estimateWords.FindStringSubmatch(scope)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
	return n
}

// WithoutEstimates is text with the number of each size it gives ("about
// N lines") left out: an estimate re-planned is no change of what is
// asked, so a mark of the text kept to tell a change (devmark.BodyMark)
// reads it as the same text.
func WithoutEstimates(text string) string {
	return estimateWords.ReplaceAllString(text, "${1}N${3}")
}
