package forge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Assign adds a login to an issue's assignees once, keeping those it had;
// "" assigns nobody (#2186).
func TestAssignAddsOnce(t *testing.T) {
	data, _ := json.Marshal(FakeState{Issues: []FakeItem{{ID: 1, Title: "x", Assignees: []string{"dan"}}}})
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &Fake{Path: path}
	for _, login := range []string{"carol", "carol", ""} {
		if err := Assign(f, 1, login); err != nil {
			t.Fatal(err)
		}
	}
	is, err := f.Issue(1)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"dan", "carol"}; !slices.Equal(is.Assignees, want) {
		t.Errorf("assignees %v, want %v", is.Assignees, want)
	}
}

// GitLab takes assignees by user id, all at once: the login's id is
// added to those the issue has.
func TestGitLabAssignKeepsTheOthers(t *testing.T) {
	var put string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v4/users" && r.URL.Query().Get("username") == "carol":
			_, _ = w.Write([]byte(`[{"id":42}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v4/projects/1/issues/5":
			_, _ = w.Write([]byte(`{"iid":5,"assignees":[{"id":7}]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/v4/projects/1/issues/5":
			_ = r.ParseForm()
			put = strings.Join(r.PostForm["assignee_ids[]"], ",")
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	if err := Assign(gitlabAt(t, srv.URL), 5, "carol"); err != nil {
		t.Fatal(err)
	}
	if put != "7,42" {
		t.Errorf("assignee_ids %q, want 7,42", put)
	}
}
