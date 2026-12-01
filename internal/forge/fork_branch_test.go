package forge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A fork's pull request on a branch named as the line's: closed, and this
// repository's same-named branch kept; a fork's open pull request on that
// name is another branch, and does not keep this repository's.
func TestGitHubCloseMergeRequestKeepsTheBranchOfAFork(t *testing.T) {
	g, setPulls, calls := ghClosing(t, "6\tworkline/tester/42\tfalse\n")
	if err := g.CloseMergeRequest("workline/tester/42", "Closed by workline: superseded.", "<!-- workline:closed -->"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(calls(), "-X PATCH repos/{owner}/{repo}/pulls/6 -f state=closed") {
		t.Fatalf("the pull request not closed: %s", calls())
	}
	if del := deletedRefs(calls()); len(del) != 0 {
		t.Fatalf("a fork's pull request closed, this repository's branch deleted: %q", del)
	}
	setPulls("6\tworkline/tester/42\ttrue\n9\tworkline/tester/42\tfalse\n")
	if err := g.CloseMergeRequest("workline/tester/42", "Closed by workline: superseded.", "<!-- workline:closed -->"); err != nil {
		t.Fatal(err)
	}
	if del := deletedRefs(calls()); len(del) != 1 || !strings.Contains(del[0], "refs/heads/workline/tester/42") {
		t.Errorf("this repository's pull request closed, a fork's alone on the name: want the branch deleted: %q", del)
	}
	if !strings.Contains(calls(), `(.head.repo.full_name // "") == .base.repo.full_name`) {
		t.Errorf("the list asks no fork column: %s", calls())
	}
}

// GitLab, the same: a merge request from a fork closed, the project's
// same-named branch kept.
func TestGitLabCloseMergeRequestKeepsTheBranchOfAFork(t *testing.T) {
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fproj")
		switch {
		case r.Method == http.MethodGet && p == "/merge_requests":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"iid": 6, "source_branch": "workline/tester/42", "source_project_id": 2, "target_project_id": 1},
			})
		case r.Method == http.MethodGet && strings.HasSuffix(p, "/notes"):
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && strings.HasSuffix(p, "/notes"),
			r.Method == http.MethodPut && strings.HasPrefix(p, "/merge_requests/"):
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodDelete:
			deleted = append(deleted, p)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	g := &gitlab{repo: t.TempDir()}
	if err := g.CloseMergeRequest("workline/tester/42", "Closed by workline: superseded.", "<!-- workline:closed -->"); err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 0 {
		t.Fatalf("a fork's merge request closed, the project's branch deleted: %q", deleted)
	}
}
