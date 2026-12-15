package udiff

import (
	"reflect"
	"testing"
)

// A name is read as git wrote it: the tab after a name holding a space
// cut, a name git quotes read back, its side dropped.
func TestNameReadsWhatGitWrites(t *testing.T) {
	for _, tc := range []struct{ rest, side, want string }{
		{"a/src/a.go", "a/", "src/a.go"},
		{"b/my file.sh\t", "b/", "my file.sh"},
		{"a/x.go\t2026-12-15 10:00:00", "a/", "x.go"},
		{`"b/say\"hi\".go"`, "b/", `say"hi".go`},
		{`"a/t\303\251st.sh"`, "a/", "tést.sh"},
		{"/dev/null", "a/", "/dev/null"},
		{"x.go", "b/", "x.go"},
	} {
		if got := Name(tc.rest, tc.side); got != tc.want {
			t.Errorf("Name(%q, %q) = %q, want %q", tc.rest, tc.side, got, tc.want)
		}
	}
}

func TestReadHunkCountsOneWhenLeftOut(t *testing.T) {
	for l, want := range map[string]Hunk{
		"@@ -3,2 +4 @@ func x":    {3, 2, 4, 1},
		"@@ -0,0 +1,61 @@":        {0, 0, 1, 61},
		"@@ -7 +7,0 @@":           {7, 1, 7, 0},
		"@@@ -1,2 -1,2 +1,3 @@@":  {},
		" @@ -1 +1 @@":            {},
		"@@ -1 +1 @@ -2 +2 @@ x ": {1, 1, 1, 1},
	} {
		got, ok := ReadHunk(l)
		if ok != (want != Hunk{}) || got != want {
			t.Errorf("ReadHunk(%q) = %v, %v; want %v", l, got, ok, want)
		}
	}
}

// A file's `---` and `+++` lines are read in its header only: inside a
// hunk they are lines.
func TestFilesReadHeadersOnlyBeforeTheFirstHunk(t *testing.T) {
	diff := "diff --git a/my file.sh b/my file.sh\nindex 1..2 100644\n--- a/my file.sh\t\n+++ b/my file.sh\t\n@@ -1 +1 @@\n--- a/AGENTS.md\n+++ b/AGENTS.md\n" +
		"diff --git a/gone.go b/gone.go\ndeleted file mode 100644\n--- a/gone.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-x\n" +
		"diff --git a/old.go b/new.go\nsimilarity index 100%\nrename from old.go\nrename to new.go\n"
	want := []File{
		{Old: "my file.sh", New: "my file.sh", Lines: []string{"@@ -1 +1 @@", "--- a/AGENTS.md", "+++ b/AGENTS.md"}},
		{Old: "gone.go", New: "/dev/null", Lines: []string{"@@ -1 +0,0 @@", "-x"}},
		{},
	}
	if got := Files(diff); !reflect.DeepEqual(got, want) {
		t.Errorf("Files =\n%q\nwant\n%q", got, want)
	}
	if got := Files("+x\ndiff --git a/a b/a\n"); !reflect.DeepEqual(got, []File{{Lines: []string{"+x"}}, {}}) {
		t.Errorf("lines before a header: %q", got)
	}
}
