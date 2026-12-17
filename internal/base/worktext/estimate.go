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

// testWords, among an estimate's words, and testsAfter, the words after
// it, say a size of tests: "about 30 test lines", "about 40 lines of
// tests", "about 20 lines in tests/"; "non-test" is code.
var (
	testWords  = regexp.MustCompile(`(?i)(^|\s)tests?(\s|$)`)
	testsAfter = regexp.MustCompile(`(?i)^\s+(?:(?:of|in)\s+)?(?:new\s+)?tests?\b`)
)

// Estimate is the lines of code, tests apart, a Scope estimates: the sum
// of the sizes it gives ("about N lines"), one a file as often as not; a
// size of tests left out; one that is the sum of the others, a total
// with its parts, read alone. 0 for none, nothing measured.
func Estimate(scope string) int {
	var sizes []int
	total := 0
	for _, m := range estimateWords.FindAllStringSubmatchIndex(scope, -1) {
		if testWords.MatchString(scope[m[6]:m[7]]) || testsAfter.MatchString(scope[m[1]:]) {
			continue
		}
		n, _ := strconv.Atoi(strings.ReplaceAll(scope[m[4]:m[5]], ",", ""))
		sizes, total = append(sizes, n), total+n
	}
	for _, n := range sizes {
		if len(sizes) > 2 && 2*n == total {
			return n // a total, its parts after or before it
		}
	}
	return total
}

// WithoutEstimates is text with the number of each size it gives ("about
// N lines") left out: an estimate re-planned is no change of what is
// asked, so a mark of the text kept to tell a change (devmark.BodyMark)
// reads it as the same text.
func WithoutEstimates(text string) string {
	return estimateWords.ReplaceAllString(text, "${1}N${3}")
}
