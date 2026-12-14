// Package wording holds the small helpers on text that the engine and the
// roles share, one copy each: a commit's short id, a word for a count.
package wording

import "strings"

// Short is a commit's id cut to its first seven characters, as a person
// reads it; a shorter id whole.
func Short(sha string) string { return sha[:min(7, len(sha))] }

// Plural is one when n is 1, many otherwise: a word for a count.
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// OneLine is s on one line: each run of white space, new lines included,
// one space; none at either end.
func OneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// OneLineCut is s on one line (OneLine), cut to max characters, an
// ellipsis "…" past them.
func OneLineCut(s string, max int) string {
	s = OneLine(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max]) + "…"
	}
	return s
}
