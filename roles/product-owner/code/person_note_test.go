package productowner

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/roles/product-owner/code/acts"
)

// The parent of a person's part (#2186): its comment leaves it to a
// person, pointing to that part; the split run again assigns no one a
// person took off.
func TestPersonsPartPointedToFromItsParent(t *testing.T) {
	f, a := personIssue(t, "Edit `export.go`, and add a test job to `.github/workflows/ci.yml`.", "carol")
	editFake(t, f, func(s *forge.FakeState) {
		s.Issues[0].Comments = []forge.FakeComment{{Body: record.FormatState(record.State{Confirmed: "abc1234"}) + "\n\n" + record.StateMarker("product-owner")}}
	})
	d := &acts.Decision{Mode: record.Act, Act: record.Proposal{Do: "split", Issue: 1, Why: "the workflow is a file only a person changes", Into: []record.Child{
		{Title: "Export orders as CSV", Need: "Orders are exported as CSV.", Validation: "- **CSV:** Given orders, When exported, Then a CSV is written.", Scope: "`export.go`", Sources: []string{"export.go"}},
		{Title: "For a person: Run the export's tests on push", Need: "The export's tests run on each push.", Validation: "- **On push:** Given a push, When CI runs, Then the export's tests run.", Scope: "Add a test job to `.github/workflows/ci.yml`.", Sources: []string{".github/workflows/ci.yml"}},
	}}}
	if err := a.act("split", d); err != nil {
		t.Fatal(err)
	}
	comments, err := f.Comments(forge.Target{Kind: "issue", ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	st, _, err := record.ReadState(comments, "product-owner")
	if err != nil || st == nil || len(st.Persons) != 1 || st.Persons[0] != 3 {
		t.Fatalf("the parent's state does not hold its person's part #3: %+v %v", st, err)
	}
	if said := strings.Join(comments, "\n"); !strings.Contains(said, "leaves this issue to a person, in #3") {
		t.Errorf("the parent's comment does not point to #3:\n%s", said)
	}

	editFake(t, f, func(s *forge.FakeState) {
		for i := range s.Issues {
			if s.Issues[i].ID == 3 {
				s.Issues[i].Assignees = nil // a person took carol off
			}
		}
	})
	if err := a.act("split", d); err != nil {
		t.Fatal(err)
	}
	if is, err := f.Issue(3); err != nil || len(is.Assignees) > 0 {
		t.Errorf("the split run again assigns #3 to %v (%v), a person took them off", is.Assignees, err)
	}
}

// editFake changes the fake forge's state as a person would on the forge.
func editFake(t *testing.T, f *forge.Fake, edit func(*forge.FakeState)) {
	t.Helper()
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	edit(&s)
	if data, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.Path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
