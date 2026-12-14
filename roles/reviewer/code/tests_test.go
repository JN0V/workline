package reviewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A lens's front matter is read empty, closed on the last line, or not at
// all; left open, it is refused, and so is a judge reading what no judge
// is shown, tests among them.
func TestReadLensFrontMatter(t *testing.T) {
	roles := t.TempDir()
	t.Setenv("WORKLINE_ROLES_DIR", roles)
	dir := filepath.Join(roles, roleName(), "lenses")
	os.MkdirAll(dir, 0o755)
	for _, c := range []struct{ text, body, question, err string }{
		{"**Plain.**\n", "**Plain.**\n", "", ""},
		{"---\n---\n**Empty.**\n", "**Empty.**\n", "", ""},
		{"---\r\njudge:\r\n  question: Asked?\r\n---\r\n**CRLF.**\r\n", "**CRLF.**\n", "Asked?", ""},
		{"---\njudge:\n  question: Asked?\n---\n**Lens.**\n", "**Lens.**\n", "Asked?", ""},
		{"---\njudge:\n  question: Asked?\n---", "", "Asked?", ""},
		{"---\njudge:\n  question: Asked?\n", "", "", "not closed"},
		{"---\njudge: {reads: lint}\n---\n", "", "", "only `issue` and `code`"},
		{"---\njudge: {reads: tests}\n---\n", "", "", "only `issue` and `code`"},
		{"---\nsubject: plan\n---\n", "", "", "only `spec`"},
		{"---\nseverity: important\n---\n", "", "", "only `nit`"},
	} {
		os.WriteFile(filepath.Join(dir, "l.md"), []byte(c.text), 0o644)
		l, err := readLens(t.TempDir(), "l")
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%q: error %v, want %q", c.text, err, c.err)
			}
			continue
		}
		if err != nil || strings.TrimSpace(l.Text) != strings.TrimSpace(c.body) || l.Judge.Question != c.question {
			t.Errorf("%q: %q, %q, %v; want %q, %q", c.text, l.Text, l.Judge.Question, err, c.body, c.question)
		}
	}
}
