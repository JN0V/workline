package productowner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/roles/product-owner/code/acts"
)

// personRun is a run of the product owner on a fake forge, in a
// repository whose CODEOWNERS the test writes.
type personRun struct {
	f    forge.Forge
	repo string
}

func (r *personRun) Forge() forge.Forge                 { return r.f }
func (r *personRun) Repo() string                       { return r.repo }
func (r *personRun) RunDir() string                     { return "" }
func (r *personRun) Role() string                       { return "product-owner" }
func (r *personRun) Settings() map[string]any           { return nil }
func (r *personRun) Index() int                         { return 0 }
func (r *personRun) Model() string                      { return "" }
func (r *personRun) Head() (string, error)              { return "d8c4dff", nil }
func (r *personRun) Marker() string                     { return "" }
func (r *personRun) Record(string, forge.Target) string { return "" }
func (r *personRun) FeatureMilestone(forge.Issue)       {}
func (r *personRun) Find(verdict.Finding)               {}

// personIssue is a fake forge holding issue 1, opened by a bot so no
// person authored it, and the act applying on it in a repository whose
// CODEOWNERS names owner for `.workline/` ("" writes no CODEOWNERS).
func personIssue(t *testing.T, scope, owner string) (*forge.Fake, *acting) {
	t.Helper()
	repo := t.TempDir()
	if owner != "" {
		if err := os.MkdirAll(filepath.Join(repo, ".github"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, ".github", "CODEOWNERS"), []byte("/.workline/ @"+owner+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := "## Need\n\nThe export's tests run on each push.\n\n## Validation\n\n- **On push:** Given a push, When CI runs, Then the export's tests run.\n\n---\n\n## Scope\n\n" + scope + "\n"
	data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{ID: 1, Title: "Test the export on push", Body: body,
		Labels: []string{record.LabelToRefine}, Author: "helper[bot]"}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	return f, applying(&planned{}, &personRun{f: f, repo: repo})
}

// Person-only issue, and Assignee on a retitled one:
// Given an issue whose whole Scope is a CI workflow,
// When the product owner's retitle to `For a person: …` is applied,
// Then the issue itself carries that title, its assignee is the first
// owner CODEOWNERS gives for `.workline/`, none when CODEOWNERS names
// none, its labels as they were, and no other issue opened.
func TestPersonOnlyIssueIsRetitledAndAssigned(t *testing.T) {
	title := "For a person: Run the export's tests on push"
	for _, owner := range []string{"carol", ""} {
		f, a := personIssue(t, "Add a test job to `.github/workflows/ci.yml`.", owner)
		d := &acts.Decision{Mode: record.Act, Act: record.Proposal{Do: "rename", Issue: 1, Title: title, Why: "its whole Scope is a file only a person changes"}}
		if err := a.act("rename", d); err != nil {
			t.Fatal(err)
		}
		is, err := f.Issue(1)
		if err != nil {
			t.Fatal(err)
		}
		if is.Title != title {
			t.Errorf("owner %q: title %q, want %q", owner, is.Title, title)
		}
		want := []string{}
		if owner != "" {
			want = []string{owner}
		}
		if !slices.Equal(append([]string{}, is.Assignees...), want) {
			t.Errorf("owner %q: assignees %v, want %v", owner, is.Assignees, want)
		}
		if !slices.Equal(is.Labels, []string{record.LabelToRefine}) {
			t.Errorf("owner %q: labels %v, want %v as they were", owner, is.Labels, []string{record.LabelToRefine})
		}
		if other, err := f.Issue(2); err == nil && other != nil {
			t.Errorf("owner %q: issue #2 %q opened, want no other issue", owner, other.Title)
		}
	}
}

// Assignee, on a split:
// Given an issue split into its code part and a `For a person: …` part,
// When the split is applied,
// Then the person's part is assigned to the first owner CODEOWNERS gives
// for `.workline/`, nobody when it names none; the code part to nobody;
// and the person's part gets no label beyond a split part's own.
func TestPersonPartOfASplitIsAssignedToTheSettingsOwner(t *testing.T) {
	person := "For a person: Run the export's tests on push"
	for _, owner := range []string{"carol", ""} {
		f, a := personIssue(t, "Edit `export.go`, and add a test job to `.github/workflows/ci.yml`.", owner)
		d := &acts.Decision{Mode: record.Act, Act: record.Proposal{Do: "split", Issue: 1, Why: "the workflow is a file only a person changes", Into: []record.Child{
			{Title: "Export orders as CSV", Need: "Orders are exported as CSV.", Validation: "- **CSV:** Given orders, When exported, Then a CSV is written.", Scope: "`export.go`", Sources: []string{"export.go"}},
			{Title: person, Need: "The export's tests run on each push.", Validation: "- **On push:** Given a push, When CI runs, Then the export's tests run.", Scope: "Add a test job to `.github/workflows/ci.yml`.", Sources: []string{".github/workflows/ci.yml"}},
		}}}
		if err := a.act("split", d); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, id := range []int{2, 3} {
			is, err := f.Issue(id)
			if err != nil || is == nil {
				t.Fatalf("owner %q: part #%d not opened: %v", owner, id, err)
			}
			if !strings.HasPrefix(is.Title, "For a person: ") {
				if len(is.Assignees) > 0 {
					t.Errorf("owner %q: the code part #%d is assigned to %v, want nobody", owner, id, is.Assignees)
				}
				continue
			}
			found = true
			want := []string{}
			if owner != "" {
				want = []string{owner}
			}
			if !slices.Equal(append([]string{}, is.Assignees...), want) {
				t.Errorf("owner %q: the person's part #%d is assigned to %v, want %v", owner, id, is.Assignees, want)
			}
			labels := slices.Clone(is.Labels)
			slices.Sort(labels)
			part := []string{record.LabelToRefine, record.LabelDraft}
			slices.Sort(part)
			if !slices.Equal(labels, part) {
				t.Errorf("owner %q: the person's part #%d has labels %v, want a split part's own %v", owner, id, is.Labels, part)
			}
		}
		if !found {
			t.Errorf("owner %q: no part titled %q opened", owner, person)
		}
	}
}
