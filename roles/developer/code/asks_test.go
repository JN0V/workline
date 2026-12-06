package developer

import (
	"strings"
	"testing"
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
