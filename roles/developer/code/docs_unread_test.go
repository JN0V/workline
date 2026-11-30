package developer

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/devmark"
	"github.com/JN0V/workline/internal/kit/docmark"
)

// findingsBroken is a forge whose read of the check `workline findings`
// fails with why; everything else is the simulated forge's.
type findingsBroken struct {
	*forge.Fake
	why string
}

func (b findingsBroken) Findings(head string) ([]forge.Annotation, error) {
	return nil, errors.New(b.why)
}

// docsRoundForge is the developer's pull request 2 of threadForge, the
// check `workline findings` on docsHead holding these annotations.
func docsRoundForge(t *testing.T, notes ...forge.Annotation) (*forge.Fake, forge.Kept) {
	t.Helper()
	f := threadForge(t, nil, nil)
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s.Checks = append(s.Checks, forge.FakeCheck{Commit: docsHead, Name: forge.FindingsCheck, Conclusion: "neutral", Annotations: notes})
	if data, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.Path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	return f, kept
}

// Read error said: Given a pull request whose documentalist check blocks
// on a budget, When the developer's round cannot read the `workline
// findings` check (the forge errors on the read), Then the round keeps
// the forge's own error text to say the findings were not read and why,
// as it keeps why the project's checks were not read; the round is not
// failed by it.
func TestReadAskedSaysTheFindingsUnread(t *testing.T) {
	why := "the check-runs read answered 502 Bad Gateway"
	f, kept := docsRoundForge(t, forge.Annotation{Path: "README.md", Line: 1, Level: "failure", Title: "documentalist/doc-too-long", Message: "5 lines; the budget is 4: split whole parts into linked pages; " + docmark.TakenOver})
	r, _, err := readAsked(findingsBroken{Fake: f, why: why}, kept, t.TempDir(), devmark.Act{Act: "code", Issue: 1}, forge.MergeRequest{ID: 2}, docsHead)
	if err != nil {
		t.Fatalf("a findings read that fails failed the round: %v", err)
	}
	if len(r.Asked) != 0 {
		t.Errorf("asked what it could not read: %+v", r.Asked)
	}
	left, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(string(left), why) {
		t.Errorf("the round says nothing of why the findings were not read, want %q in what it leaves for its comment: %s", why, left)
	}
}

// Take-over text only: Given a documentalist annotation whose message
// carries the shared take-over text, When the round reads it, Then it is
// asked whatever the annotation level; one at the level real checks use
// (`failure`) with no take-over text, a page over on the base, asks
// nothing.
func TestReadAskedDocsTakeOverTextAtAnyLevel(t *testing.T) {
	const key = "docs|README.md|documentalist/doc-too-long"
	over := "5 lines; the budget is 4: split whole parts into linked pages; " + docmark.TakenOver
	for _, level := range []string{"failure", "warning", "notice", ""} {
		f, kept := docsRoundForge(t, forge.Annotation{Path: "README.md", Line: 1, Level: level, Title: "documentalist/doc-too-long", Message: over})
		r, _, err := readAsked(f, kept, t.TempDir(), devmark.Act{Act: "code", Issue: 1}, forge.MergeRequest{ID: 2}, docsHead)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(r.Asked, func(a devmark.Asked) bool { return a.Key == key && a.Holds == docsHolds && a.Text == over }) {
			t.Errorf("level %q: the take-over text is not asked: %+v", level, r.Asked)
		}
	}
	debt := "201 lines; the budget is 200: split whole parts into linked pages"
	f, kept := docsRoundForge(t, forge.Annotation{Path: "README.md", Line: 1, Level: "failure", Title: "documentalist/doc-too-long", Message: debt})
	r, _, err := readAsked(f, kept, t.TempDir(), devmark.Act{Act: "code", Issue: 1}, forge.MergeRequest{ID: 2}, docsHead)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(r.Asked, func(a devmark.Asked) bool { return a.Holds == docsHolds }) || r.DocsAt != "" {
		t.Errorf("a failure with no take-over text asked: %+v, read at %q", r.Asked, r.DocsAt)
	}
}

// contains says s holds sub.
func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
