package landing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// The call for open conversations on a developer's pull request (#2550):
// once a wait, a push mailing nobody again, naming the settings' owner
// CODEOWNERS names, never its optional section's.
func TestHeldByConversationsCallsOnceTheSettingsOwner(t *testing.T) {
	state := forge.FakeState{
		Issues: []forge.FakeItem{{ID: 1, Title: "a bug", Author: "workline-bot", Labels: []string{}, Comments: []forge.FakeComment{}}},
		MergeRequests: []forge.FakeItem{{ID: 2, Branch: "workline/developer/1", Base: "main", Author: "workline-bot", Labels: []string{}, Comments: []forge.FakeComment{},
			Threads: []forge.FakeThread{{Path: "a.go", Line: 3, Body: "Why this?", Author: "carol"}}}},
		ConversationsRequired: []string{"main"},
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "CODEOWNERS"), []byte("^[Optional] @opt\n/.workline/\n[Settings] @lead\n/.workline/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mr := forge.MergeRequest{ID: 2, Branch: "workline/developer/1", Base: "main", Title: "fix: b", Body: "Closes #1", Author: "workline-bot", Bot: true}
	say := func(rule, level, msg string) {}
	for _, tip := range []string{"1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222", "3333333333333333333333333333333333333333"} {
		if err := heldByConversations(f, repo, mr, tip, forge.MergeState{Checks: "success", AutoMerge: true}, say, "accepted"); err != nil {
			t.Fatal(err)
		}
	}
	all, err := f.Comments(forge.Target{Kind: "merge-request", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	for _, c := range all {
		if strings.Contains(c, "**Held by") {
			calls = append(calls, c)
		}
	}
	if len(calls) != 1 {
		t.Fatalf("%d calls after a wait and two pushes, want one: %q", len(calls), calls)
	}
	if !strings.HasPrefix(calls[0], "@lead: ") {
		t.Errorf("the call does not name the settings' owner @lead: %q", calls[0])
	}
}
