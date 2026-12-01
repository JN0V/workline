package forge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cmdClosing is a forge command that logs each operation and answers
// open-merge-requests from a file: the open branches before the close,
// then, after close-merge-request, those after it.
func cmdClosing(t *testing.T, before, after string) (c *command, ops func() []string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "ops")
	list := filepath.Join(dir, "open")
	if err := os.WriteFile(list, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "after"), []byte(after), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `cat >/dev/null; printf '%s\n' "$WORKLINE_FORGE_OPERATION" >> ` + log + `
case "$WORKLINE_FORGE_OPERATION" in
open-merge-requests) cat ` + list + ` ;;
close-merge-request) cp ` + filepath.Join(dir, "after") + " " + list + `; echo '{}' ;;
*) echo '{}' ;;
esac`
	return &command{repo: dir, script: script}, func() []string {
		data, _ := os.ReadFile(log)
		return strings.Fields(string(data))
	}
}

func deletes(ops []string) bool {
	for _, op := range ops {
		if op == "delete-branch" {
			return true
		}
	}
	return false
}

// The cmd: forge deletes the line's branch of the merge request it closed.
func TestCommandCloseMergeRequestDeletesTheBranch(t *testing.T) {
	c, ops := cmdClosing(t, `{"branches": ["workline/tester/42"]}`, `{"branches": []}`)
	if err := c.CloseMergeRequest("workline/tester/42", "superseded", "<!-- m -->"); err != nil {
		t.Fatal(err)
	}
	if got := ops(); !deletes(got) || got[len(got)-1] != "delete-branch" {
		t.Errorf("operations %v, want delete-branch after the close", got)
	}
}

// Another open merge request on the branch keeps it.
func TestCommandCloseMergeRequestKeepsABranchInUse(t *testing.T) {
	c, ops := cmdClosing(t, `{"branches": ["workline/tester/42"]}`, `{"branches": ["workline/tester/42"]}`)
	if err := c.CloseMergeRequest("workline/tester/42", "superseded", "<!-- m -->"); err != nil {
		t.Fatal(err)
	}
	if got := ops(); deletes(got) {
		t.Errorf("operations %v: a branch in use deleted", got)
	}
}

// A person's branch is kept, and nothing more is asked than the close.
func TestCommandCloseMergeRequestKeepsAPersonsBranch(t *testing.T) {
	c, ops := cmdClosing(t, `{"branches": ["alice/fix"]}`, `{"branches": []}`)
	if err := c.CloseMergeRequest("alice/fix", "superseded", "<!-- m -->"); err != nil {
		t.Fatal(err)
	}
	if got := ops(); len(got) != 1 || got[0] != "close-merge-request" {
		t.Errorf("operations %v, want the close alone", got)
	}
}

// With no merge request open on it, the close changes nothing, and the
// branch stays (docs/spec/forge-command.md).
func TestCommandCloseMergeRequestNoneOpenKeepsTheBranch(t *testing.T) {
	c, ops := cmdClosing(t, `{"branches": []}`, `{"branches": []}`)
	if err := c.CloseMergeRequest("workline/tester/42", "superseded", "<!-- m -->"); err != nil {
		t.Fatal(err)
	}
	if got := ops(); deletes(got) {
		t.Errorf("operations %v: a branch with nothing closed deleted", got)
	}
}

// A forge that refuses delete-branch, or the listing, still closes: the
// delete is best effort.
func TestCommandCloseMergeRequestRefusedDeleteStillCloses(t *testing.T) {
	dir := t.TempDir()
	c := &command{repo: dir, script: `cat >/dev/null; case "$WORKLINE_FORGE_OPERATION" in
open-merge-requests) [ -f closed ] && echo '{"branches": []}' || echo '{"branches": ["workline/a"]}' ;;
close-merge-request) touch closed; echo '{}' ;;
*) echo '{"error": "unknown operation"}' ;;
esac`}
	if err := c.CloseMergeRequest("workline/a", "b", "<!-- m -->"); err != nil {
		t.Fatalf("a refused delete failed the close: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "closed")); err != nil {
		t.Fatal("not closed")
	}
}
