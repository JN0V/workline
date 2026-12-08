package devmark

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/backlog"
)

// live is each line of text a forge reads as written, outside any fence
// it reads (backlog.Fenced, tildes counted as a forge counts them), that
// opens a heading, a tag, a forge's command or a rule.
func live(text string) []string {
	lines := strings.Split(text, "\n")
	fenced, _ := backlog.Fenced(lines, true)
	var out []string
	for i, l := range lines {
		t := strings.TrimLeft(l, " \t")
		if fenced[i] || len(l)-len(t) > 3 {
			continue
		}
		for _, p := range []string{"#", "<", "/", "---", "==="} {
			if strings.HasPrefix(t, p) {
				out = append(out, l)
			}
		}
	}
	return out
}

// A fence the forge reads differently from a naive reading, inline code
// on one line, a tab-indented fence, a closing fence indented four
// spaces, a run of ~, never lets a heading, a tag or a command pass as
// written; the fence appended at the end closes what the forge has open,
// so the description's own sections after the text stay sections.
func TestInertTextReadsFencesAsTheForge(t *testing.T) {
	tail := "# heading\n<details>\n/merge\n---"
	for name, in := range map[string]string{
		"inline code":           "```go test``` passes\n" + tail,
		"a tab-indented fence":  "\t```\n" + tail,
		"a fence four spaces":   "    ```\n" + tail,
		"a closing fence at 4":  "```\nkept\n    ```\n" + tail + "\n```\n" + tail,
		"a run of tildes":       "~~~\n" + tail,
		"a run of tildes, open": "```\nkept\n~~~\n```\n" + tail,
		"left open":             "```sh\n" + tail,
		"a longer fence open":   "````\n```\n" + tail,
	} {
		got := InertText(in)
		if l := live(got); len(l) > 0 {
			t.Errorf("%s: lines read as written: %q\nin %q", name, l, got)
		}
		desc := got + "\n\n## Tried\n\nNot tried."
		lines := strings.Split(desc, "\n")
		fenced, open := backlog.Fenced(lines, true)
		if open != "" || fenced[len(lines)-3] {
			t.Errorf("%s: the section after it swallowed in a fence: %q", name, desc)
		}
		if InertText(got) != got {
			t.Errorf("%s: inert twice changes it: %q -> %q", name, got, InertText(got))
		}
	}
}

// A closing keyword and its reference on two lines close nothing either;
// a keyword before a bare # names nothing and is left as written.
func TestInertTextBreaksAKeywordAcrossLines(t *testing.T) {
	if got := InertText("it Closes\n#5"); strings.Contains(got, "Closes") {
		t.Errorf("a keyword before a reference on the next line left live: %q", got)
	}
	if got := InertText("/close\n# Heading"); got != "\\/close\n\\# Heading" {
		t.Errorf("a keyword before a heading broken: %q", got)
	}
}
