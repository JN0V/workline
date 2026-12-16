package devmark

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// closingRef is a closing keyword the forges read as closing the issue
// named after it: the keyword, an optional colon or `issue`, then a
// reference (a number, another project's, a link, a tracker's key). With
// none after it, it closes nothing and is left as written
// (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/developer-rules.md, B3).
var closingRef = regexp.MustCompile(`(?i)\b(close[sd]?|closing|fix(?:e[sd]|ing)?|resolve[sd]?|resolving|implement(?:s|ed|ing)?)(?:\s*:\s*|\s+)(?:issues?\s+)?(?:#\d|gh-\d|https?://|[\w.-]+(?:/[\w.-]+)+[#!]\d|[a-z][a-z0-9_]+-\d)`)

// InertText is the agent's text made safe in a forge's comment or body:
// outside a fence, a heading, a rule, a forge's command, a tag and any
// line a reader may take for a fence are escaped; inside one, the text is
// kept, a record's marker defused, an open fence closed at the end.
// Fences are record.Fenced's, opened at a line's start only: every
// other fence-like line is escaped, so the forge opens no fence this
// does not. An @ notifies no one, a closing keyword before a reference
// closes nothing, on the next line too. Twice inert, a text is the same.
func InertText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(Unclosing(s), "\n")
	inFence, open := record.Fenced(lines, false)
	for i, l := range lines {
		if inFence[i] {
			continue
		}
		t := strings.TrimLeftFunc(l, unicode.IsSpace)
		if record.FenceLike(l) {
			lines[i] = "\\" + t
			continue
		}
		for _, p := range []string{"#", "---", "===", "/"} {
			if strings.HasPrefix(t, p) {
				lines[i] = "\\" + t
				break
			}
		}
	}
	if open != "" {
		lines, inFence = append(lines, open), append(inFence, true)
	}
	var out strings.Builder
	for i, l := range lines {
		if i > 0 {
			out.WriteByte('\n')
		}
		if inFence[i] {
			out.WriteString(breakAts([]rune(strings.ReplaceAll(l, "<!--", "<!- -")), false))
			continue
		}
		out.WriteString(breakAts([]rune(l), true))
	}
	return out.String()
}

// InertLine is a text shown on one line, after a lead (an item of a
// list, a scenario's name): its line breaks spaces, made inert as
// InertText, with no fence kept, so that it never opens one below its
// lead.
func InertLine(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' }), " ")
	if record.FenceLike(s) {
		s = "\\" + strings.TrimLeftFunc(s, unicode.IsSpace)
	}
	return InertText(s)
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
