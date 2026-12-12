package productowner

import (
	"encoding/json"
	"errors"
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

// stateLabelsOf are the labels each naming a state of the line.
var stateLabelsOf = []string{record.LabelToRefine, record.LabelReady, record.LabelNeedsTests, "workline:developing", record.LabelBlocked}

// fakeRun is a run of the product owner on a fake forge, intention 0
// applied: what an act reads of it, and what it found.
type fakeRun struct {
	f        forge.Forge
	findings []verdict.Finding
}

func (r *fakeRun) Forge() forge.Forge                 { return r.f }
func (r *fakeRun) Repo() string                       { return "" }
func (r *fakeRun) RunDir() string                     { return "" }
func (r *fakeRun) Role() string                       { return "product-owner" }
func (r *fakeRun) Settings() map[string]any           { return nil }
func (r *fakeRun) Index() int                         { return 0 }
func (r *fakeRun) Model() string                      { return "" }
func (r *fakeRun) Head() (string, error)              { return "", errors.New("no repository") }
func (r *fakeRun) Marker() string                     { return "" }
func (r *fakeRun) Record(string, forge.Target) string { return "" }
func (r *fakeRun) FeatureMilestone(forge.Issue)       {}
func (r *fakeRun) Find(f verdict.Finding)             { r.findings = append(r.findings, f) }

// issueIn is a fake forge holding issue 1, complete, carrying labels, and
// an act of the product owner on it.
func issueIn(t *testing.T, labels ...string) (*forge.Fake, *acting) {
	t.Helper()
	body := "## Need\n\nThe export keeps its last row.\n\n## Validation\n\n- **Last row:** Given three rows, When Ann exports them, Then she reads three.\n\n---\n\n## Scope\n\nEdit `export.go`.\n"
	data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{ID: 1, Title: "Keep the last row", Body: body, Labels: labels, Author: "ann", Insider: true}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	return f, applying(&planned{}, &fakeRun{f: f})
}

// carried is the issue's labels and the number of them that are states.
func carried(t *testing.T, f *forge.Fake) ([]string, int) {
	t.Helper()
	is, err := f.Issue(1)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range is.Labels {
		if slices.Contains(stateLabelsOf, l) {
			n++
		}
	}
	return is.Labels, n
}

// Scope refined on a ready issue
// Given an issue in workline:ready,
// When the product owner's refine rewrites its Scope,
// Then the issue keeps workline:ready and does not get workline:to-refine.
func TestScopeRefinedOnAReadyIssue(t *testing.T) {
	f, a := issueIn(t, record.LabelReady)
	err := a.refining(record.Proposal{Do: "refine", Issue: 1, Scope: "Edit `export.go` and `csv.go`.", Revise: []string{"Scope"}})
	if err != nil {
		t.Fatal(err)
	}
	is, err := f.Issue(1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(is.Body, "csv.go") {
		t.Fatalf("the refine did not rewrite the Scope: %q", is.Body)
	}
	if !slices.Contains(is.Labels, record.LabelReady) {
		t.Errorf("labels %v: workline:ready was lost, want it kept", is.Labels)
	}
	if slices.Contains(is.Labels, record.LabelToRefine) {
		t.Errorf("labels %v: workline:to-refine was added to a ready issue, want it not", is.Labels)
	}
}

// Never two states
// Given an issue in workline:ready, workline:needs-tests or workline:developing,
// When any product owner act is applied,
// Then the issue carries one state label at most.
func TestNeverTwoStates(t *testing.T) {
	for _, from := range []string{record.LabelReady, record.LabelNeedsTests, "workline:developing"} {
		acts := map[string]func(a *acting) error{
			"refine": func(a *acting) error {
				return a.refining(record.Proposal{Do: "refine", Issue: 1, Scope: "Edit `export.go` and `csv.go`.", Revise: []string{"Scope"}})
			},
			"ask": func(a *acting) error {
				return a.refining(record.Proposal{Do: "ask", Issue: 1, Questions: "Which export: CSV or JSON?", Round: 1})
			},
			"unready": func(a *acting) error {
				p := &planned{p: &acts.Plan{Decisions: []acts.Decision{{Index: 0, Mode: record.Act, Act: record.Proposal{Do: "unready", Issue: 1}}}}}
				return p.Apply(a.run, "unready")
			},
		}
		for name, act := range acts {
			f, a := issueIn(t, from)
			if err := act(a); err != nil {
				t.Fatalf("%s on %s: %v", name, from, err)
			}
			if labels, n := carried(t, f); n > 1 {
				t.Errorf("%s on an issue in %s: labels %v carry %d states, want one at most", name, from, labels, n)
			}
		}
	}
}
