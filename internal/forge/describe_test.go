package forge

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A pull request's description is rewritten on GitHub: its body, through
// the pulls API (#2572).
func TestGitHubDescribeMergeRequest(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := (&github{repo: t.TempDir()}).DescribeMergeRequest(6, "Closes #3\n\n## Tried\n"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(log)
	if w := "-X PATCH repos/{owner}/{repo}/pulls/6 -f body=Closes #3\n\n## Tried\n"; !strings.Contains(string(data), w) {
		t.Errorf("gh not asked %q: %s", w, data)
	}
}

// A merge request's description is rewritten on GitLab (#2572).
func TestGitLabDescribeMergeRequest(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		got = append(got, r.Method+" "+strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fproj")+" "+form.Get("description"))
		if _, err := w.Write([]byte(`{}`)); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	if err := (&gitlab{repo: t.TempDir()}).DescribeMergeRequest(7, "Part of #3"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "PUT /merge_requests/7 Part of #3" {
		t.Errorf("asked %q", got)
	}
}

// The local forge keeps the description written.
func TestDescribeMergeRequestKept(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "") // in CI, the local forge refuses writes
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	l := &Local{Repo: repo}
	id, err := l.OpenMergeRequest("workline/developer/3", "main", "t", "old", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.DescribeMergeRequest(id, "new"); err != nil {
		t.Fatal(err)
	}
	if mr, err := l.MergeRequest(id); err != nil || mr.Body != "new" {
		t.Errorf("local: %+v %v", mr, err)
	}
}
