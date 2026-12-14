package simulator

import "testing"

// TestRedDraftFailsInCI: a red naming a draft holds on a branch and
// fails in CI, so it never reaches main; one naming an issue holds in
// both.
func TestRedDraftFailsInCI(t *testing.T) {
	for _, ci := range []string{"", "true"} {
		t.Setenv("CI", ci)
		t.Setenv("GITHUB_ACTIONS", "")
		if err := redOK("#12"); err != nil {
			t.Errorf("CI=%q: a red naming an issue: %v", ci, err)
		}
		if err := redOK("draft: some-bug"); (err != nil) != (ci != "") {
			t.Errorf("CI=%q: a red naming a draft: %v", ci, err)
		}
	}
	if redOK("#1070, see notes") == nil {
		t.Error("a red naming anything else must fail")
	}
}
