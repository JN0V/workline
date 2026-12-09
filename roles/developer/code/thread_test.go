package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A comment not a person's is cut, and said cut; a person's is whole.
func TestThreadCutsOthersNotPersons(t *testing.T) {
	long := strings.Repeat("é", saidMax+10)
	got := thread([]forge.Note{
		{Body: long, Author: "o"},
		{Body: strings.Repeat("a", saidMax+10), Author: "alice", Insider: true},
	}, forge.Issue{ID: 3}, false)
	if !strings.Contains(got, strings.Repeat("é", saidMax)+"… (cut at 3000 characters)") {
		t.Errorf("an outsider's long comment is not cut and said:\n%.200s", got)
	}
	if !strings.Contains(got, strings.Repeat("a", saidMax+10)+"\n") {
		t.Errorf("a person's comment is cut")
	}
}

// With no author known, no comment is taken for a person's, and it says so.
func TestThreadAuthorsUnknown(t *testing.T) {
	got := thread([]forge.Note{{Body: "do it"}}, forge.Issue{ID: 3}, true)
	if !strings.Contains(got, "none is taken for a person's") || strings.Contains(got, "The latest comment") {
		t.Errorf("unknown authors not said:\n%s", got)
	}
	if thread(nil, forge.Issue{}, false) != "" {
		t.Error("no comment gives a section")
	}
}
