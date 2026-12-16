package codepick

import (
	"fmt"
	"slices"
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

// A file named past the bound but given by another path is not said:
// Given a text naming 13 files and a line of the 13th, When the pick is
// written, Then the 13th's line is shown and it is not said unshown.
func TestNamedPastTheBoundGivenIsNotSaid(t *testing.T) {
	files := map[string]string{}
	var names []string
	for i := 1; i <= namedMax+1; i++ {
		f := fmt.Sprintf("src/f%02d.go", i)
		files[f] = fmt.Sprintf("package src\n\nfunc Number%02d() int {\n\treturn %d\n}\n", i, i)
		names = append(names, f)
	}
	dir := repo(t, files)
	pk, text := pick(t, dir, Ask{Text: "Read " + strings.Join(names, ", ") + "; it breaks at src/f13.go:4.", Budget: 1500})
	if !strings.Contains(text, "return 13") || len(pk.Unnamed) != 0 || strings.Contains(text, "none of it shown") {
		t.Errorf("unnamed %q in:\n%s", pk.Unnamed, text)
	}
}

// A callee past the bound is said unless its lines are shown: Given a
// definition calling four functions of its file, When the file is named
// and shown whole, Then no callee is said unshown; When it is not, Then
// the fourth is.
func TestUncalledSaidUnlessShown(t *testing.T) {
	code := "package src\n\nfunc Alpha() {\n\talpha()\n\talpha()\n\talpha()\n\talpha()\n}\n\n" +
		"func Bravo() {\n\tbravo()\n\tbravo()\n\tbravo()\n}\n\nfunc Charlie() {\n\tcharlie()\n\tcharlie()\n}\n\n" +
		"func Delta() {\n\tdelta()\n}\n\nfunc Top() {\n\tAlpha()\n\tBravo()\n\tCharlie()\n\tDelta()\n}\n"
	dir := repo(t, map[string]string{"src/a.go": code + filler(400, "// line %d")})
	pk, text := pick(t, dir, Ask{Text: "It breaks in `Top`.", Budget: 100})
	if !slices.Equal(pk.Uncalled, []string{"`Delta`, called by `Top`"}) || !strings.Contains(text, "not shown: `Delta`, called by `Top`") {
		t.Errorf("file not given whole: uncalled %q in:\n%s", pk.Uncalled, text)
	}
	dir = repo(t, map[string]string{"src/a.go": code})
	pk, text = pick(t, dir, Ask{Text: "It breaks in `Top`, in src/a.go.", Budget: 1500})
	if !strings.Contains(text, "delta()") || len(pk.Uncalled) != 0 || strings.Contains(text, "Called by a definition given") {
		t.Errorf("file given whole: uncalled %q in:\n%s", pk.Uncalled, text)
	}
}
