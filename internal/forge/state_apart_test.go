package forge

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The product owner's state, posted anew (Renew), stays its own comment,
// edited where it is, never folded into the state comment (#2372).
func TestStateProductOwnersStateKeptApart(t *testing.T) {
	f := stateFake(t)
	issue := Target{Kind: "issue", ID: 1}
	po := Marker("sticky=product-owner/state")
	if err := f.Renew(issue, "The proposal.", po); err != nil {
		t.Fatal(err)
	}
	stateWrite(t, f, issue, "tester", "The tester's record.")
	if err := f.Sticky(issue, "The proposal, revised.", po, false); err != nil {
		t.Fatal(err)
	}
	_, it := stateItem(t, f, issue)
	if len(it.Comments) != 2 || it.Comments[0].Body != "The proposal, revised.\n\n"+po {
		t.Fatalf("the product owner's state not kept apart: %+v", it.Comments)
	}
}

// A person's edit in the browser sends \r\n: the sections they left are
// still read.
func TestStateBrowserEditKeepsSectionsRead(t *testing.T) {
	f := stateFake(t)
	issue := Target{Kind: "issue", ID: 1}
	stateWrite(t, f, issue, "reviewer", "The reviewer's record.")
	s, it := stateItem(t, f, issue)
	it.Comments[0].Body = strings.ReplaceAll(it.Comments[0].Body, "\n", "\r\n")
	it.Comments[0].Editor = "dana"
	if err := f.save(s); err != nil {
		t.Fatal(err)
	}
	k, err := ReadKept(f, issue)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := k.Last(stateMarker("reviewer")); !ok {
		t.Error("a section a browser's line endings changed is read as edited")
	}
}

// A person's edit of one section stays read as edited when another role
// writes its own: the rewrite never signs it workline's.
func TestStatePersonsEditKeptAcrossAnotherWrite(t *testing.T) {
	f := stateFake(t)
	issue := Target{Kind: "issue", ID: 1}
	stateWrite(t, f, issue, "reviewer", "The reviewer's record.")
	stateWrite(t, f, issue, "tester", "The tester's record.")
	s, it := stateItem(t, f, issue)
	it.Comments[0].Body = strings.Replace(it.Comments[0].Body, "The tester's record.", "A person's words.", 1)
	it.Comments[0].Editor = "dana"
	if err := f.save(s); err != nil {
		t.Fatal(err)
	}
	stateWrite(t, f, issue, "reviewer", "The reviewer's record, again.")
	k, err := ReadKept(f, issue)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := k.Last(stateMarker("tester")); ok {
		t.Error("the person's edit of the tester's section is read as workline's once the reviewer wrote")
	}
	if b, ok := k.Last(stateMarker("reviewer")); !ok || !strings.Contains(b, "again") {
		t.Errorf("the reviewer's section not read: %q", b)
	}
	stateWrite(t, f, issue, "tester", "The tester's record, again.")
	if k, _ = ReadKept(f, issue); !func() bool { _, ok := k.Last(stateMarker("tester")); return ok }() {
		t.Error("the tester's own write does not make its section workline's again")
	}
}

// An older comment a person edited last is folded as edited: its section
// is not read as workline's.
func TestStateFoldsAPersonsEditAsEdited(t *testing.T) {
	f := stateFake(t)
	issue := Target{Kind: "issue", ID: 1}
	s, it := stateItem(t, f, issue)
	it.Comments = []FakeComment{
		{Body: "A person's words.\n\n" + stateMarker("reviewer"), Author: fakeBot, Bot: true, Editor: "dana"},
		{Body: "The developer's record.\n\n" + stateMarker("developer"), Author: fakeBot, Bot: true},
	}
	if err := f.save(s); err != nil {
		t.Fatal(err)
	}
	stateWrite(t, f, issue, "tester", "The tester's record.")
	if _, it = stateItem(t, f, issue); len(it.Comments) != 1 {
		t.Fatalf("%d comments, want them folded into one", len(it.Comments))
	}
	k, err := ReadKept(f, issue)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := k.Last(stateMarker("reviewer")); ok {
		t.Error("a comment a person edited is read as workline's once folded")
	}
	if _, ok := k.Last(stateMarker("developer")); !ok {
		t.Error("the developer's folded comment is read as edited")
	}
}

// memoryForge is a remote forge's comments in memory, for writeState.
type memoryForge struct {
	notes []Note
	next  int
}

func (m *memoryForge) write(t *testing.T, body, marker string) error {
	t.Helper()
	settle := stateSettle
	stateSettle = 0
	t.Cleanup(func() { stateSettle = settle })
	_, err := writeState(func() ([]Note, error) { return slices.Clone(m.notes), nil },
		func() (map[string]string, error) { return map[string]string{}, nil },
		func(id, body string) error {
			for i := range m.notes {
				if m.notes[i].ID == id {
					m.notes[i].Body = body
				}
			}
			return nil
		}, func(body string) error {
			m.next++
			m.notes = append(m.notes, Note{ID: strconv.Itoa(m.next), Author: "bot", Body: body})
			return nil
		}, func(id string) error {
			m.notes = slices.DeleteFunc(m.notes, func(n Note) bool { return n.ID == id })
			return nil
		}, Own{logins: []string{"bot"}}, body, marker, true)
	return err
}

// Two state comments, two writers' posted at once: the write edits the
// one it reads back, and folds the other into it.
func TestStateWriteReadsBackTheOneItEdits(t *testing.T) {
	m := &memoryForge{}
	for _, r := range []string{"reviewer", "tester"} {
		m.next++
		m.notes = append(m.notes, Note{ID: strconv.Itoa(m.next), Author: "bot", Body: renderState([]section{{stateMarker(r), "The " + r + "'s record.\n\n" + stateMarker(r), ""}}, nil)})
	}
	if err := m.write(t, "The developer's record.", stateMarker("developer")); err != nil {
		t.Fatal(err)
	}
	if len(m.notes) != 1 {
		t.Fatalf("%d comments, want the state comments folded into one", len(m.notes))
	}
	for _, r := range []string{"reviewer", "tester", "developer"} {
		if !strings.Contains(m.notes[0].Body, "The "+r+"'s record.") {
			t.Errorf("the %s's section lost:\n%s", r, m.notes[0].Body)
		}
	}
}

// A section cut at the limit is read back as cut: the write succeeds.
func TestStateCutSectionReadBack(t *testing.T) {
	m := &memoryForge{}
	if err := m.write(t, strings.Repeat("a", 70000), stateMarker("tester")); err != nil {
		t.Fatal(err)
	}
	if len(m.notes) != 1 || !strings.Contains(m.notes[0].Body, "This section was cut") {
		t.Fatalf("the section not cut: %d comments", len(m.notes))
	}
}
