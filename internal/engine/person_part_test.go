package engine

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/intent"
)

// personPartPlace is a repository holding export.go and a CI workflow,
// with the CODEOWNERS text given (none when empty), a fake forge holding
// issue 1 with the body given, and an applier of the product owner on it.
func personPartPlace(t *testing.T, codeowners, body string) (*forge.Fake, *applier) {
	t.Helper()
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	files := map[string]string{"export.go": "package export\n", ".github/workflows/ci.yml": "name: ci\n"}
	if codeowners != "" {
		files["CODEOWNERS"] = codeowners
	}
	for name, text := range files {
		p := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=T", "-c", "user.email=t@x.invalid", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, c...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{
		ID: 1, Title: "Keep the last row and run the tests", Body: body, Author: "ann", Insider: true,
		Labels: []string{}, Comments: []forge.FakeComment{},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	return f, &applier{forge: f, role: "product-owner", repo: repo}
}

// Assignee
// Given a `For a person: …` issue opened by a split, and a CODEOWNERS
// giving `.workline/` to @lead then @other (then no CODEOWNERS at all),
// When the product owner assigns it, and again on a rerun,
// Then its assignee is the first owner, @lead (then nobody), the code
// part is assigned to no one, the person's part carries no label the
// code part does not, and the rerun changes none of it.
func TestPersonPartOfASplitIsAssignedToTheSettingsOwner(t *testing.T) {
	body := "## Need\n\nThe export keeps its last row, and CI runs the tests.\n\n---\n\n## Scope\n\nChange `export.go`, and `.github/workflows/ci.yml` to run the tests.\n"
	split := backlog.Proposal{Do: "split", Issue: 1, Why: "the workflow is a person's to change, the code the line's", Into: []backlog.Child{
		{Title: "Keep the last row", Need: "The export keeps its last row.", Validation: "- **Last row:** Given three rows, When exported, Then three are written.", Scope: "`export.go`", Sources: []string{"export.go"}},
		{Title: "For a person: run the tests in the CI workflow", Need: "CI runs the tests.", Validation: "- **Tests run:** Given a push, When CI runs, Then the tests run.", Scope: "`.github/workflows/ci.yml`", Sources: []string{".github/workflows/ci.yml"}},
	}}
	for _, c := range []struct {
		name, codeowners, want string
	}{
		{"owners for .workline/", "* @ann\n/.workline/ @lead @other\n", "lead"},
		{"no CODEOWNERS", "", ""},
	} {
		f, a := personPartPlace(t, c.codeowners, body)
		var firstLabels []string
		for run := 1; run <= 2; run++ {
			if err := a.split(split); err != nil {
				t.Fatalf("%s: run %d: %v", c.name, run, err)
			}
			all, err := f.AllIssues()
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 3 {
				t.Fatalf("%s: run %d: %d issues, want the parent and its two parts: %+v", c.name, run, len(all), all)
			}
			var person, code *forge.Issue
			for i := range all {
				switch {
				case strings.HasPrefix(all[i].Title, "For a person:"):
					person = &all[i]
				case all[i].ID != 1:
					code = &all[i]
				}
			}
			if person == nil || code == nil {
				t.Fatalf("%s: run %d: the split opened %+v, want a code part and a `For a person:` part", c.name, run, all)
			}
			got := strings.Join(person.Assignees, ",")
			if got != c.want {
				t.Errorf("%s: run %d: the person's part is assigned to %q, want %q", c.name, run, got, c.want)
			}
			if len(code.Assignees) != 0 {
				t.Errorf("%s: run %d: the code part is assigned to %v, want no one", c.name, run, code.Assignees)
			}
			pl, cl := slices.Sorted(slices.Values(person.Labels)), slices.Sorted(slices.Values(code.Labels))
			if !slices.Equal(pl, cl) {
				t.Errorf("%s: run %d: the person's part has labels %v, the code part %v: no new label is added", c.name, run, pl, cl)
			}
			if run == 1 {
				firstLabels = pl
			} else if !slices.Equal(pl, firstLabels) {
				t.Errorf("%s: the rerun changed the person's part's labels from %v to %v", c.name, firstLabels, pl)
			}
		}
	}
}

// Person-only issue
// Given an issue whose whole Scope is a CI workflow, and a CODEOWNERS
// giving `.workline/` to @lead,
// When the product owner retitles it `For a person: …`,
// Then the issue itself keeps that title and is assigned to @lead, and no
// other issue is created; a retitle to an ordinary title assigns no one.
func TestPersonOnlyIssueIsRetitledAndAssigned(t *testing.T) {
	body := "## Need\n\nCI runs the tests.\n\n---\n\n## Scope\n\nChange `.github/workflows/ci.yml` to run the tests.\n"
	for _, c := range []struct {
		title string
		want  []string
	}{
		{"For a person: run the tests in the CI workflow", []string{"lead"}},
		{"Keep the last row", nil},
	} {
		f, a := personPartPlace(t, "* @ann\n/.workline/ @lead\n", body)
		a.plan = &backlog.Plan{Decisions: []backlog.Decision{{Index: 0, Mode: backlog.Act, Act: backlog.Proposal{Do: "rename", Issue: 1, Title: c.title, Why: "a rename"}}}}
		a.index = 0
		if err := a.apply(intent.Intention{Kind: "rename", Value: map[string]any{"issue": 1, "title": c.title, "why": "a rename"}}); err != nil {
			t.Fatal(err)
		}
		is, err := f.Issue(1)
		if err != nil {
			t.Fatal(err)
		}
		if is.Title != c.title {
			t.Errorf("title = %q, want %q", is.Title, c.title)
		}
		if !slices.Equal(is.Assignees, c.want) {
			t.Errorf("%q: assignees = %v, want %v: only a `For a person:` issue is assigned, to the owner CODEOWNERS gives for .workline/", c.title, is.Assignees, c.want)
		}
		all, err := f.AllIssues()
		if err != nil {
			t.Fatal(err)
		}
		if len(all) != 1 {
			t.Errorf("%d issues after the retitle, want the one: no parent issue is created: %+v", len(all), all)
		}
	}
}
