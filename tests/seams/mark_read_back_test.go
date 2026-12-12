package seams

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// Seam 6 is a mark's writer against its readers. The normal hand-off:
// the developer's record, written in its comment on its pull request
// under a sentence for people, is read back from the forge as the line
// and the engine read it; a person's later comment quoting the mark,
// with another record in it, is not taken for the developer's.
func TestSeam6_NormalMarkWrittenIsReadBack(t *testing.T) {
	w := newWorld(t, "roles: {}\n")
	f, _ := w.fake(forge.FakeState{MergeRequests: []forge.FakeItem{{ID: 1, Branch: "workline/developer/7", Base: "main", Title: "Two hours", Body: "Closes #7"}}})
	on := forge.Target{Kind: "merge-request", ID: 1}
	marker := forge.Marker("sticky=developer/" + devmark.RecordKey)
	written := devmark.Act{Act: "code", Issue: 7, Code: []string{"src/auth/token.go"}}
	if err := f.Sticky(on, "**The developer**'s record of this pull request, for its next runs and the auditor.\n\n"+written.Line(), marker, true); err != nil {
		t.Fatal(err)
	}

	// A person quotes the comment, its marks and all, and changes a number.
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	quoted := "> " + strings.Replace(written.Line(), `"issue":7`, `"issue":99`, 1) + "\n> " + marker + "\n\nShould this not be #99?"
	if !strings.Contains(quoted, `"issue":99`) {
		t.Fatalf("the record's line does not write its issue as expected: %s", written.Line())
	}
	s.MergeRequests[0].Comments = append(s.MergeRequests[0].Comments, forge.FakeComment{Author: "JN0V", Insider: true, Created: "2026-12-03T14:24:00Z", Body: quoted})
	f, _ = w.fake(s)

	read, ok, err := devmark.ReadRecord(f, 1)
	if err != nil || !ok {
		t.Fatalf("the developer's record is not read back from its comment: read %v, %v", ok, err)
	}
	if read.Act != written.Act || read.Issue != written.Issue || strings.Join(read.Code, ",") != strings.Join(written.Code, ",") {
		t.Errorf("the record read back is %+v, written %+v", read, written)
	}
}
