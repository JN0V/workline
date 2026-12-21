// Package worktext reads the text of a work item: its sections and
// headings, its scenarios and its scope.
package worktext

import (
	"regexp"
	"slices"
	"strings"
)

// Sections returns the text under each "## " or "### " heading (an issue
// form writes its fields as the latter) up to where the section ends
// (End), its sub-sections in it. A field left empty in a form
// ("_No response_") is empty. A heading written twice holds the text under
// both, the first one's first. A thematic break ending a section — the
// line between the person's part of an issue and the builder's — is not
// its text. A bold label is dropped where a heading of its meaning is
// written (parts).
func Sections(content string) map[string]string {
	out := map[string]string{}
	for _, p := range parts(content, Headings) {
		out[p.heading] = join(out[p.heading], p.text)
	}
	return out
}

// part is a section of a body as written: its heading and the text under
// it, up to where it ends (End); bold when its heading is a bold label.
type part struct {
	heading, text string
	bold          bool
}

// parts are a body's sections in its order, a heading written twice in two
// parts; the text above the first heading and the body's footer in none.
// A "## " or "### " section with text wins over a bold label of the same
// meaning in table t: a body holding a person's bold-label draft above the product
// owner's rewrite is read as the rewrite, the draft's labels it has no
// section for still read.
func parts(content string, t Table) []part {
	var out []part
	content, _ = Footer(content)
	lines := strings.Split(content, "\n")
	for i := 0; i < len(lines); {
		h, rest, ok := Label(lines[i])
		if !ok {
			i++
			continue
		}
		_, _, bold := BoldLabel(lines[i])
		p := part{heading: h, bold: bold}
		if rest != "" {
			p.text = rest + "\n"
		}
		end := t.end(lines, i)
		for _, l := range lines[i+1 : end] {
			p.text += l + "\n"
		}
		out = append(out, p)
		i = end
	}
	sectioned := map[Meaning]bool{}
	for _, p := range out {
		if m := t.Meaning(p.heading); !p.bold && m != "" && join("", p.text) != "" {
			sectioned[m] = true
		}
	}
	return slices.DeleteFunc(out, func(p part) bool { return p.bold && sectioned[t.Meaning(p.heading)] })
}

// End is the line where the section headed by line i of a body ends: the
// next heading of its level or above outside fenced code, or the body's
// end. "# " to "### " are levels 1 to 3, a bold label of the table
// (Label) the deepest; a scenario's heading is none, it stays in its
// section (Heading). A heading the table names ends any section, whatever
// its level: a person's "**Validation**" below the role's "## Scope", or
// their "### Validation" below a "## Bug", is a section of its own.
func End(lines []string, i int) int { return Headings.end(lines, i) }

// end is End read with table t: a heading t names ends any section.
func (t Table) end(lines []string, i int) int {
	at, fence := level(lines[i]), ""
	for j := i + 1; j < len(lines); j++ {
		was := fence
		if fence = Fenced(lines[j], fence); fence != "" || was != "" {
			continue
		}
		if l := level(lines[j]); l > 0 && (l <= at || t.names(lines[j])) {
			return j
		}
	}
	return len(lines)
}

// names says whether a line is a heading table t names.
func (t Table) names(line string) bool {
	h, ok := Heading(line)
	return ok && t.Meaning(h) != ""
}

// level is a heading line's level: 1 for "# ", a title's, 2 and 3 for a
// section's "## " and "### ", 4 for a bold label; 0 for no heading.
func level(line string) int {
	if _, ok := Heading(line); !ok {
		if strings.HasPrefix(line, "# ") {
			return 1
		}
		return 0
	}
	if n := len(line) - len(strings.TrimLeft(line, "#")); n > 0 {
		return n
	}
	return 4
}

// join is a section's text with the text under one more of its headings
// after it: nothing of a field an issue form left empty.
func join(have, text string) string {
	text = withoutBreak(text)
	if t := strings.TrimSpace(text); t == "" || t == NoResponse {
		return have
	}
	if have != "" {
		have = strings.TrimRight(have, "\n") + "\n\n"
	}
	return have + text
}

// withoutBreak is a section's text without the thematic break that ends
// it, a blank line above it, outside fenced code.
func withoutBreak(text string) string {
	lines := strings.Split(strings.TrimRight(text, " \r\n"), "\n")
	last, fence := len(lines)-1, ""
	for _, l := range lines[:last] {
		fence = Fenced(l, fence)
	}
	if fence != "" || !Break(lines[last]) || (last > 0 && strings.TrimSpace(lines[last-1]) != "") {
		return text
	}
	return strings.Join(lines[:last], "\n") + "\n"
}

// Break says whether a line is a thematic break: `---`, `***` or `___`,
// CommonMark's.
func Break(line string) bool {
	return thematicBreak.MatchString(strings.TrimRight(line, "\r"))
}

// Footer splits a body from its footer, which belongs to no section
// (docs/spec/backlog-acts.md, "A body's footer"): from a thematic break
// (`---`, `***`, `___`, a blank line above it) after the last heading, or
// else the body's last line when it is a tool's signature alone in its
// paragraph ("🤖 Generated with …", "Generated by …"). It returns the body
// without it, its trailing blank lines too, and the footer, "" when there
// is none.
func Footer(body string) (string, string) {
	lines := strings.Split(body, "\n")
	last, fence := -1, ""
	for i, l := range lines { // the last heading, outside fenced code
		if fence = Fenced(l, fence); fence != "" {
			continue
		}
		if _, ok := Heading(l); ok {
			last = i
		}
	}
	at := -1
	fence = ""
	for i, l := range lines {
		was := fence
		if fence = Fenced(l, fence); fence != "" || was != "" || i <= last || last < 0 {
			continue
		}
		if Break(l) && strings.TrimSpace(lines[i-1]) == "" {
			at = i
			break
		}
	}
	if at < 0 && fence == "" {
		end := len(lines) - 1
		for end >= 0 && strings.TrimSpace(lines[end]) == "" {
			end--
		}
		if end > last+1 && strings.TrimSpace(lines[end-1]) == "" && signature.MatchString(strings.TrimSpace(lines[end])) {
			at = end
		}
	}
	if at < 0 {
		return body, ""
	}
	main := strings.TrimRight(strings.Join(lines[:at], "\n"), " \r\n")
	return main, strings.Join(lines[at:], "\n")
}

// WithFooter is a body rewritten without its footer, the footer put back
// after it: a section added goes above it.
func WithFooter(main, footer string) string {
	if footer == "" {
		return main
	}
	return strings.TrimRight(main, " \r\n") + "\n\n" + footer
}

var (
	// thematicBreak is CommonMark's: three or more `-`, `*` or `_`, spaces
	// between, up to three before.
	thematicBreak = regexp.MustCompile(`^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	// signature is the line a tool appends to what it wrote: "Generated
	// with" or "by", after an emoji or a mark.
	signature = regexp.MustCompile(`(?i)^\W*generated (?:with|by)\s+\S`)
)

// Fenced is the fence open after line l, given the one open before it:
// "" outside fenced code. As CommonMark: a fence opens with three or more
// backticks or tildes, an info string after them; it closes on a line of
// the same character alone, as long as the opening one at least.
func Fenced(l, open string) string {
	t := strings.TrimSpace(l)
	if open != "" {
		if len(t) >= len(open) && strings.Trim(t, open[:1]) == "" {
			return ""
		}
		return open
	}
	for _, c := range []string{"`", "~"} {
		rest := strings.TrimLeft(t, c)
		// A backtick fence's info string holds no backtick: "```x```" is
		// inline code.
		if run := len(t) - len(rest); run >= 3 && !(c == "`" && strings.Contains(rest, "`")) {
			return strings.Repeat(c, run)
		}
	}
	return ""
}

// NoResponse is what an issue form writes for a field left empty.
const NoResponse = "_No response_"

// Heading reads a section's heading line, "## Name" or "### Name". One
// naming a Gherkin scenario, "### Scenario: Old debt", is no section: a
// scenario of the section it lies in (Scenarios). A bold label of the
// table's on its own line, "**Need:** …" or "**Validation**", is read as
// that section's heading too, as a person reads it (Label).
func Heading(line string) (string, bool) {
	h, _, ok := Label(line)
	return h, ok
}

// boldLabel is a line opening on a bold label: "**Need:** text",
// "**Need**: text", "**Validation**"; its colon inside the bold or after
// it, or none.
var boldLabel = regexp.MustCompile(`^ {0,3}(?:\*\*|__)([^*_:\n]+?)\s*(:?)\s*(?:\*\*|__)\s*(:?)[ \t]*(.*)$`)

// Label reads a section's heading line, and the text on the same line
// after it: none for "## Name" or "### Name"; for a bold label the table
// names (BoldLabel), the text after it, its heading the table's own.
func Label(line string) (heading, rest string, ok bool) {
	line = strings.TrimRight(line, "\r")
	for _, p := range []string{"## ", "### "} {
		if h, ok := strings.CutPrefix(line, p); ok && !keyword.MatchString(strings.TrimSpace(h)) {
			return strings.TrimSpace(h), "", true
		}
	}
	return BoldLabel(line)
}

// BoldLabel reads a line that opens on a bold label naming a section of
// the table, matched whatever its case: its heading as the table writes
// it, and the text after it on the line. A label the table does not hold
// is no heading; a bullet ("- **Scenario: …**") never is one.
func BoldLabel(line string) (heading, rest string, ok bool) {
	m := boldLabel.FindStringSubmatch(strings.TrimRight(line, "\r"))
	if m == nil {
		return "", "", false
	}
	h := strings.TrimSpace(m[1])
	for _, r := range Headings {
		for _, name := range r.Headings {
			if strings.EqualFold(name, h) {
				rest = strings.TrimSpace(m[4])
				if rest != "" && m[2] == "" && m[3] == "" {
					return "", "", false // "**Need** of the users…": a bold word in a sentence
				}
				return r.Headings[0], rest, true
			}
		}
	}
	return "", "", false
}
