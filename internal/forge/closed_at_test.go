package forge

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// An issue read says when it was last closed, as the forge gives it: one
// reopened and closed again has another date (#3266). One deleted is not
// there, never the forge unreachable.
func TestIssueClosedAt(t *testing.T) {
	fakeGH(t, `case "$*" in
*issues/2*) echo '{"number":2,"state":"closed","closed_at":"2026-11-04T09:00:00Z"}' ;;
*issues/3*) echo '{"number":3,"state":"open","closed_at":null}' ;;
*) echo 'gh: This issue was deleted (HTTP 410)' >&2; exit 1 ;;
esac
`)
	g := &github{repo: t.TempDir()}
	for id, want := range map[int]string{2: "2026-11-04T09:00:00Z", 3: ""} {
		if is, err := g.Issue(id); err != nil || is.ClosedAt != want || is.Closed != (want != "") {
			t.Errorf("#%d: %+v, %v: want it closed at %q", id, is, err, want)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"iid":2,"state":"closed","closed_at":"2026-11-04T09:00:00.000Z"}`))
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL)
	t.Setenv("CI_PROJECT_ID", "1")
	t.Setenv("GITLAB_TOKEN", "x")
	if is, _ := (&gitlab{repo: t.TempDir()}).Issue(2); is == nil || is.ClosedAt != "2026-11-04T09:00:00.000Z" {
		t.Errorf("on GitLab: %+v, want its closing's date", is)
	}
	if _, err := g.Issue(4); !NotFound(err) {
		t.Errorf("a deleted issue: %v, want it not found", err)
	}
}
