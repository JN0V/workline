package role

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/count"
)

// Given the tester's role.yaml, which declares curator-removals in
// tests, When its declaration is asked, Then it is read with its name
// and unit; a count it does not declare is its name alone, said once on
// stderr.
func TestCountedReadsTheRolesDeclaration(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	t.Setenv("WORKLINE_ROLES_DIR", filepath.Join(filepath.Dir(here), "..", "..", "..", "roles"))
	said := fresh(t)
	if d := Counted("tester", "curator-removals"); d.Name != "curator-removals" || d.Unit != "tests" {
		t.Errorf("read %+v", d)
	}
	if said.Len() != 0 {
		t.Errorf("a declared count said %q", said.String())
	}
	for range 2 {
		if d := Counted("tester", "no-such-count"); d.Name != "no-such-count" || d.Unit != "" {
			t.Errorf("an undeclared count read %+v", d)
		}
	}
	if want := "workline: tester: the count no-such-count is said with no unit: its role.yaml declares no count no-such-count\n"; said.String() != want {
		t.Errorf("said %q, want %q once", said.String(), want)
	}
}

// Given no roles folder, When a role's count is asked, Then it is its
// name alone, and why its role.yaml did not read is said once.
func TestCountedSaysARoleYAMLNotRead(t *testing.T) {
	t.Setenv("WORKLINE_ROLES_DIR", t.TempDir())
	said := fresh(t)
	for range 2 {
		if d := Counted("committer", "subject-chars"); d.Name != "subject-chars" || d.Unit != "" {
			t.Errorf("read %+v", d)
		}
	}
	if s := said.String(); strings.Count(s, "\n") != 1 || !strings.HasPrefix(s, "workline: committer: the count subject-chars is said with no unit: role \"committer\": ") {
		t.Errorf("said %q", s)
	}
}

// fresh empties what Counted read and said in the process, for a test
// run again in it (-count=N) to read and say as the first did, and
// returns where it says, set back to stderr after the test.
func fresh(t *testing.T) *bytes.Buffer {
	t.Helper()
	declared.Clear()
	unread.Clear()
	said := &bytes.Buffer{}
	saidTo = said
	t.Cleanup(func() { saidTo = os.Stderr; declared.Clear(); unread.Clear() })
	return said
}

// Given the declarations a caller holds already, the engine's, When a
// count is looked up in them, Then it reads as Counted reads it: its
// name set, and one they do not declare said once, with its role.
func TestCountOfLooksUpAsCounted(t *testing.T) {
	said := fresh(t)
	decls := map[string]count.Decl{"title-chars": {Kind: count.Indicator, Unit: "characters"}}
	if d := CountOf(decls, "product-owner", "title-chars"); d.Name != "title-chars" || d.Unit != "characters" {
		t.Errorf("read %+v", d)
	}
	for range 2 {
		if d := CountOf(decls, "product-owner", "split-children"); d.Name != "split-children" || d.Unit != "" {
			t.Errorf("an undeclared count read %+v", d)
		}
	}
	if want := "workline: product-owner: the count split-children is said with no unit: its role.yaml declares no count split-children\n"; said.String() != want {
		t.Errorf("said %q, want %q once", said.String(), want)
	}
}
