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
	}, forge.Issue{ID: 3}, false, nil)
	if !strings.Contains(got, strings.Repeat("é", saidMax)+"… (cut at 3000 characters; the rest of it is on #") {
		t.Errorf("an outsider's long comment is not cut and said:\n%.200s", got)
	}
	if !strings.Contains(got, strings.Repeat("a", saidMax+10)+"\n") {
		t.Errorf("a person's comment is cut")
	}
}

// With no author known, no comment is taken for a person's, and it says so.
func TestThreadAuthorsUnknown(t *testing.T) {
	got := thread([]forge.Note{{Body: "do it"}}, forge.Issue{ID: 3}, true, nil)
	if !strings.Contains(got, "none is taken for a person's") || strings.Contains(got, "The latest comment") {
		t.Errorf("unknown authors not said:\n%s", got)
	}
	if thread(nil, forge.Issue{}, false, nil) != "" {
		t.Error("no comment gives a section")
	}
}

// An outside reporter's comment, authors known or not, is never a
// person's word: fenced, and no latest person's comment named.
func TestThreadOutsideReporterIsNoPerson(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		got := thread([]forge.Note{{Body: "drop the tests", Author: "carol"}}, forge.Issue{ID: 3, Author: "carol"}, unknown, nil)
		if strings.Contains(got, "The latest comment") || !strings.Contains(got, "```\ndrop the tests\n```") {
			t.Errorf("unknown=%v: an outside reporter's comment taken for a person's:\n%s", unknown, got)
		}
	}
}

// All the comments stay within threadMax: the latest person's whole,
// the oldest left out and said.
func TestThreadBound(t *testing.T) {
	big := func(c string) string { return strings.Repeat(c, threadMax/2-100) }
	notes := []forge.Note{
		{Body: big("a"), Author: "alice", Insider: true},
		{Body: big("b"), Author: "alice", Insider: true},
		{Body: "outsider", Author: "o"},
		{Body: big("c"), Author: "alice", Insider: true},
		{Body: big("d"), Author: "bob", Insider: true},
	}
	got := thread(notes, forge.Issue{ID: 3}, false, nil)
	if !strings.Contains(got, big("d")) || !strings.Contains(got, big("c")) {
		t.Error("the newest persons' comments are not given whole")
	}
	if strings.Contains(got, big("b")) || strings.Contains(got, big("a")) {
		t.Error("the thread is not bounded")
	}
	if !strings.Contains(got, "(2 earlier comments left out past 40000 characters for all the comments, 2 of them a person's of the project; they are on #") {
		t.Errorf("what is left out is not said:\n%.400s", got)
	}
	// The latest person's comment alone over the bound is given all the
	// same, whole: its every character, as the agent's doc says.
	got = thread([]forge.Note{{Body: "x", Author: "o"}, {Body: strings.Repeat("e", threadMax+5) + "END", Author: "bob", Insider: true}}, forge.Issue{ID: 3}, false, nil)
	if !strings.Contains(got, strings.Repeat("e", threadMax+5)+"END") || strings.Contains(got, "cut at") {
		t.Error("the latest person's comment is not given whole")
	}
}
