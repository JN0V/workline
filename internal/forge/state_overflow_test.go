package forge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// overflowTestLimit is the most characters a comment holds on GitHub, the
// forge workline writes to.
const overflowTestLimit = 65536

// overflowRoles and overflowTexts are three roles' sections, 75,000
// characters together: more than one comment holds, the developer's the
// largest.
var overflowRoles = []string{"reviewer", "developer", "tester"}
var overflowTexts = []string{
	"reviewer section: " + strings.Repeat("a", 20000),
	"developer section: " + strings.Repeat("b", 30000),
	"tester section: " + strings.Repeat("c", 25000),
}

// overflowItem is a simulated forge holding issue 7 with no comment.
func overflowItem(t *testing.T) (*Fake, Target) {
	t.Helper()
	t.Setenv("WORKLINE_APP_ID", "")
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"issues": [{"id": 7, "title": "t", "body": "b", "labels": [], "comments": []}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Fake{Path: path}, Target{Kind: "issue", ID: 7}
}

// ownNotes are the comments workline's own account wrote on target.
func ownNotes(t *testing.T, f *Fake, target Target) []Note {
	t.Helper()
	notes, err := f.Notes(target)
	if err != nil {
		t.Fatal(err)
	}
	var own []Note
	for _, n := range notes {
		if n.Author == fakeBot {
			own = append(own, n)
		}
	}
	return own
}

// Overflow keeps it whole.
// Given sections that together pass 65,536 characters,
// When the line writes,
// Then the largest section moves to a second workline comment, and every
// section reads whole across the two.
func TestStateOverflowKeepsItWhole(t *testing.T) {
	f, target := overflowItem(t)
	for i, role := range overflowRoles {
		if err := KeepOwn(f, target, overflowTexts[i], Marker("sticky="+role+"/state"), true); err != nil {
			t.Fatalf("writing %s: %v", role, err)
		}
	}
	own := ownNotes(t, f, target)
	if len(own) != 2 {
		t.Fatalf("%d workline comments, want the main one and one overflow", len(own))
	}
	for _, n := range own {
		if c := utf8.RuneCountInString(n.Body); c > overflowTestLimit {
			t.Errorf("a comment of %d characters, over the limit", c)
		}
		if strings.Contains(n.Body, overflowTexts[1]) && (strings.Contains(n.Body, overflowTexts[0]) || strings.Contains(n.Body, overflowTexts[2])) {
			t.Error("the largest section did not move alone to the second comment")
		}
	}
	if !strings.Contains(own[0].Body+own[1].Body, overflowTexts[1]) {
		t.Error("the largest section is in neither comment whole")
	}
	k, err := ReadKept(f, target)
	if err != nil {
		t.Fatal(err)
	}
	for i, role := range overflowRoles {
		if body, ok := k.Last(Marker("sticky=" + role + "/state")); !ok || !strings.Contains(body, overflowTexts[i]) {
			t.Errorf("the %s section does not read whole: found %v, %d characters", role, ok, len(body))
		}
	}
}

// Overflow written first.
// Given the overflow write fails,
// When the line writes,
// Then the main comment is left as it was, and no section is lost.
func TestStateOverflowWrittenFirst(t *testing.T) {
	f, target := overflowItem(t)
	keep := func(i int) error {
		return KeepOwn(f, target, overflowTexts[i], Marker("sticky="+overflowRoles[i]+"/state"), true)
	}
	for i := 0; i < 2; i++ {
		if err := keep(i); err != nil {
			t.Fatalf("writing %s: %v", overflowRoles[i], err)
		}
	}
	before := ownNotes(t, f, target)
	s, err := f.loadState()
	if err != nil {
		t.Fatal(err)
	}
	s.RefuseWrite = s.Writes + 1 // the first write of the next section's
	if err := f.save(s); err != nil {
		t.Fatal(err)
	}
	if err := keep(2); err == nil {
		t.Fatal("the refused write was not said")
	}
	after := ownNotes(t, f, target)
	if len(after) != len(before) {
		t.Fatalf("%d workline comments after the refused write, want the %d as before", len(after), len(before))
	}
	for i := range before {
		if after[i].Body != before[i].Body {
			t.Errorf("comment %d changed though the overflow write was refused", i+1)
		}
	}
	if err := keep(2); err != nil {
		t.Fatal(err)
	}
	if own := ownNotes(t, f, target); len(own) != 2 {
		t.Fatalf("%d workline comments after the retry, want the main one and one overflow", len(own))
	}
	k, err := ReadKept(f, target)
	if err != nil {
		t.Fatal(err)
	}
	for i, role := range overflowRoles {
		if body, ok := k.Last(Marker("sticky=" + role + "/state")); !ok || !strings.Contains(body, overflowTexts[i]) {
			t.Errorf("the %s section is lost: found %v", role, ok)
		}
	}
}

// Overflow edited in place.
// Given an item with workline's overflow comment,
// When the line writes again,
// Then the overflow comment shows "edited" and no third workline comment
// appears.
func TestStateOverflowEditedInPlace(t *testing.T) {
	f, target := overflowItem(t)
	for i, role := range overflowRoles {
		if err := KeepOwn(f, target, overflowTexts[i], Marker("sticky="+role+"/state"), true); err != nil {
			t.Fatalf("writing %s: %v", role, err)
		}
	}
	before := ownNotes(t, f, target)
	if len(before) != 2 {
		t.Fatalf("%d workline comments, want the main one and one overflow", len(before))
	}
	s, err := f.loadState()
	if err != nil {
		t.Fatal(err)
	}
	posted := s.Issues[0].Posted
	again := "developer section: " + strings.Repeat("d", 30000)
	if err := KeepOwn(f, target, again, Marker("sticky=developer/state"), true); err != nil {
		t.Fatal(err)
	}
	after := ownNotes(t, f, target)
	if len(after) != 2 {
		t.Fatalf("%d workline comments after the second write, want still two", len(after))
	}
	if s, err = f.loadState(); err != nil || s.Issues[0].Posted != posted {
		t.Errorf("a comment was posted by the second write: %v", err)
	}
	moved := false
	for i := range after {
		if after[i].ID != before[i].ID {
			t.Errorf("comment %d is not the one edited: id %s, was %s", i+1, after[i].ID, before[i].ID)
		}
		moved = moved || strings.Contains(after[i].Body, again)
	}
	if !moved {
		t.Error("the new text of the largest section is in neither comment")
	}
}

// Overflow size limit.
// Given the sections moved to the overflow pass 65,536 characters,
// When the line writes,
// Then the overflow is cut at the limit, ends with a line saying it was
// cut, and the write succeeds.
func TestStateOverflowSizeLimit(t *testing.T) {
	f, target := overflowItem(t)
	for _, role := range []string{"reviewer", "developer", "tester", "inspector", "documentalist"} {
		text := role + " section: " + strings.Repeat("x", 40000)
		if err := KeepOwn(f, target, text, Marker("sticky="+role+"/state"), true); err != nil {
			t.Fatalf("writing %s: %v", role, err)
		}
	}
	own := ownNotes(t, f, target)
	if len(own) != 2 {
		t.Fatalf("%d workline comments, want the main one and one overflow", len(own))
	}
	cut := 0
	for _, n := range own {
		size := utf8.RuneCountInString(n.Body)
		if size > overflowTestLimit {
			t.Errorf("a comment of %d characters, over the limit", size)
		}
		lines := strings.Split(strings.TrimSpace(n.Body), "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "<!--") {
				if strings.Contains(strings.ToLower(l), "cut") {
					cut++
					if size < 60000 {
						t.Errorf("the cut comment is %d characters, far under the limit it is cut at", size)
					}
				}
				break
			}
		}
	}
	if cut != 1 {
		t.Errorf("%d comments end with a line saying they were cut, want the overflow alone", cut)
	}
}

// One section too long.
// Given one section alone over 65,536 characters,
// When the line writes,
// Then that section is cut at the limit, says it was cut, and both writes
// succeed.
func TestStateOverflowOneSectionTooLong(t *testing.T) {
	f, target := overflowItem(t)
	small := "reviewer section: short"
	long := "developer section: " + strings.Repeat("y", 70000)
	if err := KeepOwn(f, target, small, Marker("sticky=reviewer/state"), true); err != nil {
		t.Fatal(err)
	}
	if err := KeepOwn(f, target, long, Marker("sticky=developer/state"), true); err != nil {
		t.Fatalf("the write with a section over the limit: %v", err)
	}
	own := ownNotes(t, f, target)
	if len(own) != 2 {
		t.Fatalf("%d workline comments, want the main one and one overflow", len(own))
	}
	cut := 0
	for _, n := range own {
		if size := utf8.RuneCountInString(n.Body); size > overflowTestLimit {
			t.Errorf("a comment of %d characters, over the limit", size)
		}
		if strings.Contains(n.Body, long) {
			t.Error("the section over the limit is whole")
		}
		if strings.Contains(n.Body, "developer section: yyyy") && strings.Contains(strings.ToLower(n.Body), "cut") {
			cut++
		}
	}
	if cut != 1 {
		t.Errorf("%d comments hold the long section and say it was cut, want one", cut)
	}
	k, err := ReadKept(f, target)
	if err != nil {
		t.Fatal(err)
	}
	if body, ok := k.Last(Marker("sticky=reviewer/state")); !ok || !strings.Contains(body, small) {
		t.Errorf("the short section does not read whole: found %v", ok)
	}
}

// Overflow gone when it fits.
// Given an item with an overflow comment,
// When the sections fit again in one comment,
// Then the overflow comment is emptied or removed, and the main one holds
// every section.
func TestStateOverflowGoneWhenItFits(t *testing.T) {
	f, target := overflowItem(t)
	texts := append([]string(nil), overflowTexts...)
	for i, role := range overflowRoles {
		if err := KeepOwn(f, target, texts[i], Marker("sticky="+role+"/state"), true); err != nil {
			t.Fatalf("writing %s: %v", role, err)
		}
	}
	if own := ownNotes(t, f, target); len(own) != 2 {
		t.Fatalf("%d workline comments, want the main one and one overflow", len(own))
	}
	texts[1] = "developer section: short again"
	if err := KeepOwn(f, target, texts[1], Marker("sticky=developer/state"), true); err != nil {
		t.Fatal(err)
	}
	holding := 0
	for _, n := range ownNotes(t, f, target) {
		all := true
		for _, text := range texts {
			all = all && strings.Contains(n.Body, text)
		}
		if all {
			holding++
		} else if strings.Contains(n.Body, "section: ") {
			t.Errorf("a comment still holds some of the sections: %d characters", len(n.Body))
		}
	}
	if holding != 1 {
		t.Errorf("%d comments hold every section, want the main one", holding)
	}
}
