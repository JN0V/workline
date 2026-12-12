package devmark

import (
	"strings"
	"testing"
)

// A fence the forge reads elsewhere than at a line's start, or not at
// all, is escaped, never kept: inline code on one line, a tab-indented
// fence, one in a list item, one after a no-break space, a form feed or
// a vertical tab, a run of ~. A closing fence indented four spaces, or
// followed by a no-break space, closes nothing; at two spaces it closes.
// The fence appended closes what is open, so a section after the text
// stays a section. Each expected text is written out.
func TestInertTextReadsFencesAsTheForge(t *testing.T) {
	const tail = "# heading\n<details>\n/merge"
	const esc = "\\# heading\n\\<details>\n\\/merge"
	for _, c := range []struct{ name, in, want string }{
		{"inline code", "```go test``` passes\n" + tail, "\\```go test``` passes\n" + esc},
		{"a tab-indented fence", "\t```\n" + tail, "\\```\n" + esc},
		{"a fence in a list item", "- x\n  ```\n" + tail, "- x\n\\```\n" + esc},
		{"a fence after a no-break space", "\u00a0```\n" + tail, "\\```\n" + esc},
		{"a fence after a form feed", "\f```\n" + tail, "\\```\n" + esc},
		{"a fence after a vertical tab", "\v```\n" + tail, "\\```\n" + esc},
		{"a run of tildes", "~~~\n" + tail, "\\~~~\n" + esc},
		{"a closing fence at four", "```\nkept\n    ```\n# in\n```\n" + tail, "```\nkept\n    ```\n# in\n```\n" + esc},
		{"a closing fence at two", "```\nkept\n  ```\n" + tail, "```\nkept\n  ```\n" + esc},
		{"a closing fence, a no-break space after", "```\nkept\n```\u00a0\n" + tail, "```\nkept\n```\u00a0\n" + tail + "\n```"},
		{"a closing fence after a no-break space", "```\nkept\n ```\n" + tail, "```\nkept\n ```\n" + tail + "\n```"},
		{"left open", "```sh\n" + tail, "```sh\n" + tail + "\n```"},
		{"a carriage return alone", "x\r# heading", "x\n\\# heading"},
	} {
		got := InertText(c.in)
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		if InertText(got) != got {
			t.Errorf("%s: inert twice changes it: %q", c.name, InertText(got))
		}
	}
}

// A one-line text after a lead keeps no fence: one opening it, or a
// line break, never opens a block below its lead.
func TestInertLineKeepsNoFence(t *testing.T) {
	for in, want := range map[string]string{
		"```sh":                "\\```sh",
		"  ~~~ x":              "\\~~~ x",
		"a\n```\n# b":          "a ``` # b",
		"# x <b> @me fixes #3": "\\# x \\<b> @\u200bme f\u200bixes #3",
	} {
		if got := InertLine(in); got != want {
			t.Errorf("InertLine(%q) = %q, want %q", in, got, want)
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
