package forge

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A GitLab project runs a merge train when its merge_trains_enabled is true.
// Absent or false is no train, with no error to warn of; only an API error
// leaves it unread, and that is returned as one.
func TestGitLabNativeQueue(t *testing.T) {
	var body string
	var code int
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.EscapedPath())
		if code != http.StatusOK {
			http.Error(w, `{"message":"403 Forbidden"}`, code)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	for _, c := range []struct {
		name, body string
		code       int
		train, err bool
	}{
		{"a train", `{"id":3,"merge_trains_enabled":true}`, http.StatusOK, true, false},
		{"no train", `{"id":3,"merge_trains_enabled":false}`, http.StatusOK, false, false},
		{"the field absent", `{"id":3,"name":"proj"}`, http.StatusOK, false, false},
		{"an API error", ``, http.StatusForbidden, false, true},
	} {
		body, code, paths = c.body, c.code, nil
		g := &gitlab{repo: t.TempDir()}
		got, err := g.NativeQueue("main")
		if got != c.train || (err != nil) != c.err {
			t.Errorf("%s: %v, %v; want %v, error %v", c.name, got, err, c.train, c.err)
		}
		if len(paths) != 1 || paths[0] != "GET /api/v4/projects/group%2Fproj" {
			t.Errorf("%s: calls %q, want the project's read alone", c.name, paths)
		}
	}
}
