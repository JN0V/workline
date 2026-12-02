package developer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/contract"
)

// The developer offers its rule telling a person's commits from the
// line's agents' through the contract, for the reviewer to send to a
// person only a finding on a guarded file the agents may not change
// (#2490).
func TestTheContractTellsAPersonsCommitsFromTheAgents(t *testing.T) {
	repo := gitRepo(t, map[string]string{".github/CODEOWNERS": "* @owner\n", "a.md": "a\n", "b.md": "b\n"})
	base := gitIn(t, repo, "rev-parse", "HEAD")
	write := func(name, text, msg string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, repo, "add", name)
		gitIn(t, repo, "commit", "-q", "-m", msg)
	}
	write("a.md", "a, a person's\n", "a person's change")
	write("b.md", "b, the agent's\n", "the agent's change\n\nWorkline-Role: developer")
	head := gitIn(t, repo, "rev-parse", "HEAD")
	by := contract.BuiltinCode().ByPerson
	if by == nil {
		t.Fatal("the developer offers no ByPerson")
	}
	if !by(repo, base, head, "a.md") {
		t.Error("a.md, changed by a person alone: want a person's")
	}
	if by(repo, base, head, "b.md") {
		t.Error("b.md, changed with a Workline-Role trailer: want the agents'")
	}
	if by(repo, base, head, ".") {
		t.Error("the whole change, one commit the agents': want not a person's")
	}
}
