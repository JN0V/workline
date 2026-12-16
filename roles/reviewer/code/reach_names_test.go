package reviewer

import (
	"fmt"
	"strings"
	"testing"
)

// Every function not shown is named
// Given a cause whose function calls fourteen functions, none of which
// fits the judge's lines,
// When the judge's code is written,
// Then each is named with the place it lies, never "and N more".
func TestReachNamesEveryFunctionNotShown(t *testing.T) {
	var calls, defs strings.Builder
	for i := 1; i <= 14; i++ {
		fmt.Fprintf(&calls, "\tf%d()\n", i)
		fmt.Fprintf(&defs, "\n// f%d does a thing.\nfunc f%d() {\n\tprintln(%d)\n\tprintln(%d)\n}\n", i, i, i, i)
	}
	repo := gitRepo(t, map[string]string{
		"calc/run.go":   "package calc\n\n// Run calls each.\nfunc Run() {\n" + calls.String() + "}\n",
		"calc/funcs.go": "package calc\n" + defs.String(),
	})
	g := Finding{Cause: Quote{Path: "calc/run.go", Quote: "f1()"}}
	got := reach(repo, "HEAD", nil, g, 5, 0, 20)
	for i := 1; i <= 14; i++ {
		if !strings.Contains(got, fmt.Sprintf("`f%d` (calc/funcs.go:", i)) {
			t.Errorf("f%d not named with its place:\n%s", i, got)
		}
	}
	if strings.Contains(got, " more") {
		t.Errorf("some left as a count:\n%s", got)
	}
}
