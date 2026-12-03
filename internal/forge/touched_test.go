package forge

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var touchedSince = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// The wake's counts read the merge requests opened, closed or merged in
// the window, whatever their state now (#2679): one opened and closed
// before it is left out.
func TestFakeTouchedSince(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	os.WriteFile(path, []byte(`{"merge-requests":[
		{"id":1,"branch":"a","body":"Part of #5","created":"2026-01-02T08:00:00Z","labels":[]},
		{"id":2,"branch":"b","created":"2025-12-01","merged":true,"merged-at":"2026-01-02T12:00:00Z","labels":[]},
		{"id":3,"branch":"c","created":"2025-12-01","closed":true,"closed-at":"2026-01-03","labels":[]},
		{"id":4,"branch":"d","created":"2025-12-01","closed":true,"closed-at":"2025-12-02","labels":[]}]}`), 0o644)
	got, err := (&Fake{Path: path, Repo: t.TempDir()}).TouchedSince(touchedSince)
	if err != nil || len(got) != 3 || got[0].Body != "Part of #5" || got[0].ClosedAt != "" || got[1].ClosedAt != "2026-01-02T12:00:00Z" || got[2].ClosedAt != "2026-01-03" {
		t.Errorf("%+v, %v", got, err)
	}
}

// GitHub's pull requests are read in any state, the last updated first,
// each with its description, opening and closing.
func TestGitHubTouchedSince(t *testing.T) {
	log := ghStub(t, "*state=all*) printf '%s\\n%s\\n' "+
		`'{"id":7,"created":"2026-01-02T08:00:00Z","closed":"","updated":"2026-01-02T08:00:00Z","branch":"workline/developer/7","body":"Part of #3","bot":true}' `+
		`'{"id":6,"created":"2025-11-02T08:00:00Z","closed":"2025-11-03T08:00:00Z","updated":"2025-11-03T08:00:00Z","branch":"x"}' ;;`+"\n")
	got, err := (&github{repo: t.TempDir()}).TouchedSince(touchedSince)
	calls, _ := os.ReadFile(log)
	if err != nil || len(got) != 1 || got[0].ID != 7 || got[0].Body != "Part of #3" || got[0].Created != "2026-01-02T08:00:00Z" || !got[0].Bot {
		t.Errorf("%+v, %v; calls:\n%s", got, err, calls)
	}
}

// GitLab's merge requests are read in any state updated since; one
// merged is closed when it merged.
func TestGitLabTouchedSince(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fproj")
		if p == "/merge_requests" && r.URL.Query().Get("state") == "all" && r.URL.Query().Get("updated_after") != "" {
			_, _ = w.Write([]byte(`[{"iid":8,"source_branch":"workline/developer/8","description":"Closes #2","created_at":"2025-12-01T00:00:00Z","merged_at":"2026-01-02T00:00:00Z","closed_at":null,"author":{"username":"project_1_bot_x"}},` +
				`{"iid":9,"source_branch":"f","created_at":"2025-12-01T00:00:00Z","closed_at":"2025-12-02T00:00:00Z"}]`))
			return
		}
		http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	got, err := (&gitlab{repo: t.TempDir()}).TouchedSince(touchedSince)
	if err != nil || len(got) != 1 || got[0].ID != 8 || got[0].ClosedAt != "2026-01-02T00:00:00Z" || got[0].Body != "Closes #2" || !got[0].Bot {
		t.Errorf("%+v, %v", got, err)
	}
}

// A change is part of an issue when its text opens on `Part of #n`.
func TestPartOf(t *testing.T) {
	for text, want := range map[string]bool{"Part of #3\n\n## Left": true, "part of: #3": true, "Closes #3": false, "x\nPart of #3": false, "Part of the work": false} {
		if got := PartOf(text); got != want {
			t.Errorf("PartOf(%q) = %v, want %v", text, got, want)
		}
	}
}
