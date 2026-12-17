package forge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Who turned auto-merge off last, since it was last turned on, as GitHub's
// timeline says it: an app named `<app>[bot]` as the REST API names it,
// a person by their login; an actor GitHub does not name, nobody; one
// turned on again since, none (ADR-0079: only a person's is a veto).
func TestGitHubAutoMergeOffBy(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n*mergeStateStatus*) cat \"$NODES\" ;;\n*) ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	on := map[string]any{"__typename": "AutoSquashEnabledEvent", "createdAt": "2026-01-04T09:10:00Z"}
	off := func(at string, actor map[string]any) map[string]any {
		return map[string]any{"__typename": "AutoMergeDisabledEvent", "createdAt": at, "actor": actor}
	}
	app := map[string]any{"login": "workline-jn0v", "__typename": "Bot"}
	person := map[string]any{"login": "dana", "__typename": "User"}
	for _, c := range []struct {
		name  string
		nodes []map[string]any
		auto  any
		want  string
	}{
		{"the App took it back", []map[string]any{on, off("2026-01-04T09:30:00Z", app)}, nil, "workline-jn0v[bot]"},
		{"a person turned it off", []map[string]any{on, off("2026-01-04T09:30:00Z", app), off("2026-01-04T09:40:00Z", person)}, nil, "dana"},
		{"an actor not named", []map[string]any{on, off("2026-01-04T09:30:00Z", nil)}, nil, ""},
		{"turned on again since", []map[string]any{off("2026-01-04T09:00:00Z", person), on}, nil, ""},
		{"on now", []map[string]any{on, off("2026-01-04T09:30:00Z", app)}, map[string]any{"enabledAt": "2026-01-04T09:50:00Z"}, ""},
	} {
		pr := map[string]any{"isDraft": false, "state": "OPEN", "headRefOid": "b2", "mergeStateStatus": "BLOCKED",
			"autoMergeRequest": c.auto, "timelineItems": map[string]any{"nodes": c.nodes}}
		data, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}})
		nodes := filepath.Join(t.TempDir(), "nodes.json")
		if err := os.WriteFile(nodes, data, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("NODES", nodes)
		st, err := (&github{repo: t.TempDir()}).MergeState(MergeRequest{ID: 7})
		if err != nil || st.AutoMergeOffBy != c.want {
			t.Errorf("%s: off by %q, %v; want %q", c.name, st.AutoMergeOffBy, err, c.want)
		}
	}
}

// The same on GitLab, from its system notes: "canceled the automatic
// merge" by its author; "aborted", GitLab's own, nobody named.
func TestGitLabAutoMergeOffBy(t *testing.T) {
	var notes []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fproj")
		switch p {
		case "/merge_requests/7":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "b2"})
		case "/merge_requests/7/notes":
			_ = json.NewEncoder(w).Encode(notes)
		case "/merge_requests/7/resource_label_events", "/merge_requests/7/versions":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	note := func(at, body, by string) map[string]any {
		return map[string]any{"system": true, "created_at": at, "body": body, "author": map[string]any{"username": by}}
	}
	on := note("2026-01-04T09:10:00Z", "enabled an automatic merge when the pipeline for b1 succeeds", "project_7_bot")
	for _, c := range []struct {
		name  string
		notes []map[string]any
		want  string
	}{
		{"the bot canceled it", []map[string]any{on, note("2026-01-04T09:30:00Z", "canceled the automatic merge", "project_7_bot")}, "project_7_bot"},
		{"a person canceled it", []map[string]any{on, note("2026-01-04T09:30:00Z", "canceled the automatic merge", "dana")}, "dana"},
		{"GitLab aborted it", []map[string]any{on, note("2026-01-04T09:30:00Z", "aborted the automatic merge because a new commit was pushed", "dana")}, ""},
		{"turned on again since", []map[string]any{note("2026-01-04T09:00:00Z", "canceled the automatic merge", "dana"), on}, ""},
	} {
		notes = c.notes
		st, err := (&gitlab{repo: t.TempDir()}).MergeState(MergeRequest{ID: 7})
		if err != nil || st.AutoMergeOffBy != c.want {
			t.Errorf("%s: off by %q, %v; want %q", c.name, st.AutoMergeOffBy, err, c.want)
		}
	}
}

// Every page of the auto-merge events is read: one turning it off, past
// a hundred turned on, names who did.
func TestGitHubAutoMergeOffByPastAPage(t *testing.T) {
	on := map[string]any{"__typename": "AutoSquashEnabledEvent", "createdAt": "2026-01-04T09:10:00Z"}
	var first []map[string]any
	for range 100 {
		first = append(first, on)
	}
	page := func(nodes []map[string]any, next bool) string {
		pr := map[string]any{"isDraft": false, "state": "OPEN", "headRefOid": "b2", "mergeStateStatus": "BLOCKED",
			"timelineItems": map[string]any{"pageInfo": map[string]any{"hasNextPage": next, "endCursor": "e"}, "nodes": nodes}}
		data, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}})
		return string(data)
	}
	nodes := filepath.Join(t.TempDir(), "nodes.json")
	off := map[string]any{"__typename": "AutoMergeDisabledEvent", "createdAt": "2026-01-04T09:30:00Z", "actor": map[string]any{"login": "dana", "__typename": "User"}}
	if err := os.WriteFile(nodes, []byte(page(first, true)+"\n"+page([]map[string]any{off}, false)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n*--paginate*mergeStateStatus*) cat " + nodes + " ;;\n*) ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	st, err := (&github{repo: t.TempDir()}).MergeState(MergeRequest{ID: 7})
	if err != nil || st.AutoMergeOffBy != "dana" || st.Head != "b2" {
		t.Errorf("off by %q, head %q, %v; want dana, from the second page", st.AutoMergeOffBy, st.Head, err)
	}
}
