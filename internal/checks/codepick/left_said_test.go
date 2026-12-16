package codepick

import (
	"fmt"
	"strings"
	"testing"
)

// Files named past the bound are said: Given a text naming more files
// than are given, When the pick is written, Then the files past it are
// named for the agent, none of them shown.
func TestNamedPastTheBoundAreSaid(t *testing.T) {
	files := map[string]string{}
	var names []string
	for i := 1; i <= namedMax+2; i++ {
		f := fmt.Sprintf("src/f%02d.go", i)
		files[f] = "package src\n"
		names = append(names, f)
	}
	dir := repo(t, files)
	pk, text := pick(t, dir, Ask{Text: "Read " + strings.Join(names, ", ") + ".", Budget: 1500})
	if len(pk.Unnamed) != 2 || !strings.Contains(text, "past the 12 files given, none of it shown: `src/f13.go`, `src/f14.go`") {
		t.Errorf("unnamed %q in:\n%s", pk.Unnamed, text)
	}
}
