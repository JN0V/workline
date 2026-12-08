package devmark

import (
	"regexp"
	"strings"
)

// closingRef is a closing keyword the forges read as closing the issue
// named after it: the keyword, an optional colon or `issue`, then a
// reference (a number, another project's, a link, a tracker's key). With
// none after it, it closes nothing and is left as written
// (docs/research/hard-rules-audit-2026-12/developer-rules.md, B3).
var closingRef = regexp.MustCompile(`(?i)\b(close[sd]?|closing|fix(?:e[sd]|ing)?|resolve[sd]?|resolving|implement(?:s|ed|ing)?)(?:\s*:\s*|\s+)(?:issues?\s+)?(?:#|gh-\d|https?://|[\w.-]+(?:/[\w.-]+)+[#!]\d|[a-z][a-z0-9_]+-\d)`)

// InertText is the agent's text made safe in a forge's comment or body:
// outside a fence, a heading, a rule, a forge's command and a tag are
// escaped; inside one, the text is kept, a record's marker defused, an
// open fence closed at the end. An @ notifies no one, a closing keyword
// before a reference closes nothing. Twice inert, a text is the same.
func InertText(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	fence := "" // the fence open, "" outside one
	inFence := make([]bool, len(lines))
	for i, l := range lines {
		t := strings.TrimLeft(l, " \t")
		if fence != "" {
			inFence[i] = true
			if strings.HasPrefix(t, fence) && strings.Trim(strings.TrimSpace(t), fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if f := fenceOf(t); f != "" && len(l)-len(t) < 4 {
			fence, inFence[i] = f, true
			continue
		}
		if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "---") || strings.HasPrefix(t, "===") || strings.HasPrefix(t, "/") {
			lines[i] = "\\" + t
		}
	}
	if fence != "" {
		lines, inFence = append(lines, fence), append(inFence, true)
	}
	var out strings.Builder
	for i, l := range lines {
		if i > 0 {
			out.WriteByte('\n')
		}
		if inFence[i] {
			out.WriteString(breakAts([]rune(Unclosing(strings.ReplaceAll(l, "<!--", "<!- -"))), false))
			continue
		}
		out.WriteString(breakAts([]rune(Unclosing(l)), true))
	}
	return out.String()
}

// fenceOf is the fence a line opens, its run of ``` or ~~~, "" for none.
func fenceOf(t string) string {
	for _, c := range []string{"`", "~"} {
		if strings.HasPrefix(t, c+c+c) {
			n := len(t) - len(strings.TrimLeft(t, c))
			return strings.Repeat(c, n)
		}
	}
	return ""
}

// breakAts is rs, each @ broken, and outside a fence (tags) each < escaped.
func breakAts(rs []rune, tags bool) string {
	var out strings.Builder
	for i, r := range rs {
		switch {
		case tags && r == '<' && !escapedAt(rs, i):
			out.WriteString("\\<")
		case r == '@' && (i+1 == len(rs) || rs[i+1] != '\u200b'):
			out.WriteString("@\u200b")
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// Unclosing is s, each closing keyword before an issue's reference
// broken: a merge closes no issue.
func Unclosing(s string) string {
	return closingRef.ReplaceAllStringFunc(s, func(w string) string { return w[:1] + "\u200b" + w[1:] })
}

// escapedAt tells whether the rune at i is escaped in Markdown: preceded
// by an odd run of backslashes (an even run escapes only itself).
func escapedAt(rs []rune, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && rs[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}
