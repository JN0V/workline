package landing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A person's own pull request refused (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act): Given a person's own
// pull request whose merge the forge refuses for a conflict, When the line
// says it, Then a new comment names that person and says what they can
// do; workline's own refused is said in its state comment alone.
func TestRefusedPersonsOwnIsACall(t *testing.T) {
	data, err := json.Marshal(forge.FakeState{MergeRequests: []forge.FakeItem{
		{ID: 2, Branch: "feat/sub", Base: "main", Author: "dana", Labels: []string{}, Comments: []forge.FakeComment{}},
		{ID: 3, Branch: "workline/developer/4", Base: "main", Author: "workline-bot", Bot: true, Labels: []string{}, Comments: []forge.FakeComment{}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	say := func(rule, level, msg string) { t.Errorf("%s (%s): %s", rule, level, msg) }
	refused := &forge.Conflict{Base: "main", Files: []string{"lib.sh"}}
	open, err := f.ListMergeRequests()
	if err != nil || len(open) != 2 {
		t.Fatalf("%v, %v", open, err)
	}
	for _, mr := range open {
		sayRefused(f, mr, "1111111111111111111111111111111111111111", "with a person's yes", refused, say)
		sayRefused(f, mr, "1111111111111111111111111111111111111111", "with a person's yes", refused, say) // said again: no second call
	}
	persons, err := f.Comments(forge.Target{Kind: "merge-request", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(persons) != 2 || !strings.HasPrefix(persons[1], "@dana: ") || !strings.Contains(persons[1], "What you can do: bring `feat/sub` up to date with main") {
		t.Errorf("a person's own: want its state comment and one call naming dana, got %q", persons)
	}
	own, err := f.Comments(forge.Target{Kind: "merge-request", ID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 1 || strings.Contains(own[0], "@") {
		t.Errorf("workline's own: want its state comment alone, no mention, got %q", own)
	}
}
