package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// Given a list of what is left whose items name their owner in `to`,
// When it is read, Then each item's lead says its owner, the field taken
// out of its words; an owner it does not know stays in its words, a
// person's.
func TestLeftItemsLeadByTheirToField(t *testing.T) {
	got, ok := leftIn([]byte("- open an issue for the cache: found on the way\n  to: product-owner\n- port it to .github/: a person's\n  to: person\n- measure it: on a device\n  to: tester\n- rename the job\n"))
	if !ok {
		t.Fatal("the list did not read")
	}
	want := []string{
		leftLeadOwner + "open an issue for the cache: found on the way",
		leftLeadPerson + "port it to .github/: a person's",
		leftLead + "measure it: on a device; to: tester",
		leftLead + "rename the job",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("read:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Given a round whose agent lists an item already sent and a new one,
// When the round ends, Then one new comment on the issue holds the new
// one alone, under its owner; with nothing new, none.
func TestLeftSentOnceEach(t *testing.T) {
	old := leftLeadPerson + "port it to .github/"
	sent := leftSent(3, []string{old}, []string{old, leftLeadOwner + "open an issue for the cache"})
	if len(sent) != 1 {
		t.Fatalf("%d comments, want 1", len(sent))
	}
	m, _ := sent[0].Value.(map[string]any)
	body, _ := m["body"].(string)
	if len(m) != 2 || m["issue"] != 3 || !strings.Contains(body, "**For the product owner**") || !strings.Contains(body, "- open an issue for the cache") || strings.Contains(body, "port it") {
		t.Errorf("the comment: %v", m)
	}
	if again := leftSent(3, []string{old}, []string{old}); len(again) != 0 {
		t.Errorf("nothing new, yet %d comments", len(again))
	}
}

// Given the task's own example of an item with a `to`, When an item left
// for the product owner whose text holds a colon is written its way,
// Then it reads with its owner; a quoted line with a `to` under it is
// not YAML, the shape the task's example avoids (#2943).
func TestLeftToTaskShowsAnItemWithItsOwner(t *testing.T) {
	const key, under = "`- \"what is left\": why`", "`  " + leftTo + ": person`"
	if !strings.Contains(leftToTask, key) || !strings.Contains(leftToTask, under) {
		t.Fatalf("the task shows no item with a `to` as a map, %s then %s: %q", key, under, leftToTask)
	}
	example := strings.Trim(key, "`") + "\n" + strings.Trim(under, "`") + "\n"
	got, ok := leftIn([]byte(example))
	if !ok || len(got) != 1 || got[0] != leftLeadPerson+"what is left: why" {
		t.Errorf("the task's example read %v, %v", got, ok)
	}
	text := "GitLab, same change: not made"
	owner := strings.ReplaceAll(strings.Replace(example, "what is left", text, 1), "person", "product-owner")
	got, ok = leftIn([]byte(owner))
	if !ok || len(got) != 1 || got[0] != leftLeadOwner+text+": why" {
		t.Errorf("an item with a colon, for the product owner, read %v, %v from:\n%s", got, ok, owner)
	}
	if _, ok := leftIn([]byte("- \"" + text + "\"\n  to: product-owner\n")); ok {
		t.Error("a quoted line with a `to` under it read as YAML")
	}
}

// Given items with no `to`, written as the task shows, When they are
// read, Then each reads as before, a person's by default.
func TestLeftPlainItemsStillRead(t *testing.T) {
	got, ok := leftIn([]byte("- what is left: why\n- \"GitLab, same change: not made\"\n"))
	want := []string{leftLead + "what is left: why", leftLead + "GitLab, same change: not made"}
	if !ok || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("read %v, %v, want %v", got, ok, want)
	}
}

// Given what is left at a review round, When its description is written,
// Then a follow-up for the product owner keeps `Closes` and is listed
// below; an item for a person beside it makes `Part of`, it alone on top.
func TestFollowUpKeepsTheIssueClosing(t *testing.T) {
	a := devmark.Act{Issue: 3}
	next := leftLeadOwner + "cache the parsed config: found on the way"
	open := leftLead + "By zero: not built yet"
	only := describe(a, false, Subjects{}, atHead{Round: 1}, []string{next})
	if !strings.HasPrefix(only, "Closes #3\n") || !strings.Contains(only, "\n## "+FollowUpHeading+"\n\n") || !strings.Contains(only, next) || strings.Contains(only, LeftHeading) {
		t.Errorf("a follow-up alone, its description:\n%s", only)
	}
	both := describe(a, false, Subjects{}, atHead{Round: 1}, []string{open, next})
	top, _, _ := strings.Cut(both, "## Changes")
	if !strings.HasPrefix(both, "Part of #3\n") || !strings.Contains(top, open) || strings.Contains(top, next) || !strings.Contains(both, next) {
		t.Errorf("a part left beside a follow-up, its description:\n%s", both)
	}
}
