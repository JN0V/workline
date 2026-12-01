package forge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Under 30% left, a run starts fewer steps, in proportion to what is
// left, at least one; at 30% and over, all of them (#2460).
func TestBudgetDose(t *testing.T) {
	for _, c := range []struct {
		left, limit, n, want int
		held                 bool
	}{
		{600, 1000, 8, 8, false},
		{300, 1000, 8, 8, false},
		{299, 1000, 8, 7, true},
		{250, 1000, 3, 2, true},
		{378, 5000, 8, 2, true},
		{10, 5000, 8, 1, true},
		{0, 5000, 8, 1, true},
		{0, 5000, 0, 0, true},
		{0, 0, 8, 8, false}, // none said: no dose
	} {
		b := Budget{Remaining: c.left, Limit: c.limit}
		if got := b.Dose(c.n); got != c.want || b.Held() != c.held {
			t.Errorf("%d of %d, %d steps: dose %d, held %t; want %d, %t", c.left, c.limit, c.n, got, b.Held(), c.want, c.held)
		}
	}
}

// GitLab says its budget in each answer's RateLimit-* headers, no free
// call: the forge says the last ones it read, and before any, that it
// knows none.
func TestGitLabBudget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("RateLimit-Limit", "2000")
		w.Header().Set("RateLimit-Remaining", "412")
		w.Header().Set("RateLimit-Reset", "1793539440")
		_, _ = w.Write([]byte(`{"iid": 3, "title": "Add", "state": "opened"}`))
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	g := &gitlab{repo: t.TempDir()}
	var f Forge = g
	bf, ok := f.(Budgeted)
	if !ok {
		t.Fatal("GitLab says no budget")
	}
	if _, err := bf.Budget(); !errors.Is(err, errNoBudgetSaid) {
		t.Errorf("before any answer: %v, want no budget said", err)
	}
	if _, err := g.api("projects/:id/issues/3"); err != nil {
		t.Fatal(err)
	}
	b, err := bf.Budget()
	if err != nil {
		t.Fatal(err)
	}
	if b.Remaining != 412 || b.Limit != 2000 || !b.Reset.Equal(time.Unix(1793539440, 0)) || !b.Held() {
		t.Errorf("budget %+v, want 412 of 2000, held", b)
	}
}
