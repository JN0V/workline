package conformance

import (
	"os"
	"strings"
	"testing"
)

// GitLab said as it is
// Given a GitLab forge,
// When I read docs/tick.md,
// Then, in the hold, it says where GitLab's quota is read (the
// reconcile's RateLimit-* headers) and names what is not built for GitLab.
func TestTickDocsSayGitLabAsItIs(t *testing.T) {
	data, err := os.ReadFile("../../docs/tick.md")
	if err != nil {
		t.Fatal(err)
	}
	_, hold, ok := strings.Cut(string(data), "\n## The hold")
	if !ok {
		t.Fatal("docs/tick.md has no section 'The hold'")
	}
	if i := strings.Index(hold, "\n## "); i >= 0 {
		hold = hold[:i]
	}
	var gitlab []string
	for _, bullet := range strings.Split(hold, "\n- ") {
		if strings.Contains(bullet, "GitLab") {
			gitlab = append(gitlab, bullet)
		}
	}
	said := strings.Join(gitlab, "\n")
	if said == "" {
		t.Fatal("the hold says nothing of GitLab")
	}
	for _, want := range []string{"RateLimit-", "reconcile's", "not built"} {
		if !strings.Contains(said, want) {
			t.Errorf("the hold's words on GitLab lack %q:\n%s", want, said)
		}
	}
}
