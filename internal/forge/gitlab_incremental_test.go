package forge

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
)

// gitlabRef is the commit the system note of issue id says it is
// mentioned in: one for each issue.
func gitlabRef(id int) string { return fmt.Sprintf("abcde%02x", id) }

// gitlabLabeled is when issue id got its label: one time for each issue.
func gitlabLabeled(id int) string { return fmt.Sprintf("2026-11-28T10:%02d:00Z", id) }

// gitlabIncremental serves a GitLab project whose open issues are ids, in a
// clone of its own, each last updated at 2026-11-28T10:00:00Z, and reads
// incrementally as the tick does. Each issue has its own comment
// ("word on #id"), its own label time and its own commit. It returns set,
// which changes an issue's updated_at and, when comment is not empty,
// adds that comment to it; beat, which runs one command (a new process: the
// issues listed, then each one's comments, notes and timeline) and returns
// the requests the server got and what was read; and the clock the beats
// run on.
func gitlabIncremental(t *testing.T, ids ...int) (set func(id int, at, comment string), beat func() ([]string, string), now *time.Time) {
	t.Helper()
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	var mu sync.Mutex
	var paths []string
	updated := map[int]string{}
	extra := map[int][]string{}
	for _, id := range ids {
		updated[id] = "2026-11-28T10:00:00Z"
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		paths = append(paths, r.URL.EscapedPath())
		p := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fproj")
		issue := 0
		if rest, ok := strings.CutPrefix(p, "/issues/"); ok {
			num, _, _ := strings.Cut(rest, "/")
			issue, _ = strconv.Atoi(num)
		}
		switch {
		case r.URL.EscapedPath() == "/api/graphql":
			_, _ = w.Write([]byte(`{"errors":[{"message":"not here"}]}`))
		case p == "/members/all":
			_, _ = w.Write([]byte(`[]`))
		case p == "/issues":
			var list []map[string]any
			for _, id := range ids {
				list = append(list, map[string]any{"iid": id, "title": "t" + strconv.Itoa(id), "description": "",
					"labels": []string{"workline:ready"}, "author": map[string]any{"username": "alice"},
					"state": "opened", "updated_at": updated[id]})
			}
			_ = json.NewEncoder(w).Encode(list)
		case strings.HasSuffix(p, "/notes"):
			notes := []map[string]any{
				{"id": 1, "body": fmt.Sprintf("word on #%d", issue), "system": false, "author": map[string]any{"username": "alice"}},
			}
			for i, b := range extra[issue] {
				notes = append(notes, map[string]any{"id": 100 + i, "body": b, "system": false, "author": map[string]any{"username": "alice"}})
			}
			notes = append(notes, map[string]any{"id": 900, "body": "mentioned in commit " + gitlabRef(issue), "system": true,
				"created_at": "2026-11-28T10:30:00Z", "author": map[string]any{"username": "bob"}})
			_ = json.NewEncoder(w).Encode(notes)
		case strings.HasSuffix(p, "/resource_label_events"):
			_, _ = fmt.Fprintf(w, `[{"action":"add","created_at":%q,"label":{"name":"workline:ready"}}]`, gitlabLabeled(issue))
		default:
			http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")

	at := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	was := clock.Now
	clock.Now = func() time.Time { return at }
	ReadIncrementally(true)
	t.Cleanup(func() {
		clock.Now = was
		ReadIncrementally(false)
		readConditionally(false)
		answers.m, answers.repo, answers.path = nil, "", ""
	})

	set = func(id int, when, comment string) {
		mu.Lock()
		defer mu.Unlock()
		updated[id] = when
		if comment != "" {
			extra[id] = append(extra[id], comment)
		}
	}
	beat = func() ([]string, string) {
		t.Helper()
		answers.m, answers.repo, answers.path = nil, "", ""
		mu.Lock()
		paths = nil
		mu.Unlock()
		g := &gitlab{repo: repo}
		open, err := g.Issues()
		if err != nil || len(open) != len(ids) {
			t.Fatalf("issues: %+v, %v", open, err)
		}
		view := fmt.Sprintf("%+v", open)
		for _, id := range ids {
			target := Target{Kind: "issue", ID: id}
			comments, err := g.Comments(target)
			if err != nil || len(comments) == 0 || comments[0] != fmt.Sprintf("word on #%d", id) {
				t.Fatalf("#%d's comments: %q, %v", id, comments, err)
			}
			notes, err := g.Notes(target)
			var bodies []string
			for _, n := range notes {
				bodies = append(bodies, n.Body)
			}
			if err != nil || !slices.Equal(bodies, comments) {
				t.Fatalf("#%d's notes: %q, %v; want the comments %q", id, bodies, err, comments)
			}
			trail, err := g.Trail(id, "workline:ready")
			if err != nil || trail.Labeled != gitlabLabeled(id) || len(trail.Links) != 1 || trail.Links[0].Ref != gitlabRef(id) {
				t.Fatalf("#%d's timeline: %+v, %v", id, trail, err)
			}
			// Its label events: the listing its trail kept, never read twice.
			events, err := g.LabelEvents(id)
			if err != nil || len(events) != 1 || !events[0].Added || events[0].Created != gitlabLabeled(id) {
				t.Fatalf("#%d's label events: %+v, %v", id, events, err)
			}
			view += fmt.Sprintf("\n%d %q %q %+v", id, comments, bodies, trail)
		}
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(paths), view
	}
	return set, beat, &at
}

// gitlabReadsOf counts the requests in paths that read issue id's comments
// or timeline.
func gitlabReadsOf(paths []string, id int) (n int) {
	for _, p := range paths {
		if strings.Contains(p, "/issues/"+strconv.Itoa(id)+"/notes") || strings.Contains(p, "/issues/"+strconv.Itoa(id)+"/resource_label_events") {
			n++
		}
	}
	return n
}

// Quiet beat: Given a GitLab project whose open issues were all read on the
// last beat, When the tick beats again with nothing changed, Then no
// issue's comments or timeline are read again.
func TestGitLabQuietBeatReadsNoIssue(t *testing.T) {
	_, beat, _ := gitlabIncremental(t, 1, 2)
	first, _ := beat()
	if gitlabReadsOf(first, 1) == 0 || gitlabReadsOf(first, 2) == 0 {
		t.Fatalf("a first beat sent %q: want each issue's comments and timeline read", first)
	}
	quiet, _ := beat()
	if n1, n2 := gitlabReadsOf(quiet, 1), gitlabReadsOf(quiet, 2); n1 != 0 || n2 != 0 {
		t.Errorf("a beat with nothing moved sent %q: want no issue's comments or timeline read again", quiet)
	}
}

// One issue moved: Given the same project, When a person comments on one
// issue and the tick beats, Then only that issue's comments and timeline are
// read again.
func TestGitLabOnlyTheIssueThatMovedIsRead(t *testing.T) {
	set, beat, _ := gitlabIncremental(t, 1, 2)
	beat()
	set(2, "2026-11-28T11:00:00Z", "a second word on #2")
	moved, view := beat()
	if gitlabReadsOf(moved, 1) != 0 {
		t.Errorf("a beat with #2 moved sent %q: want #1's comments and timeline not read again", moved)
	}
	if !slices.ContainsFunc(moved, func(p string) bool { return strings.HasSuffix(p, "/issues/2/notes") }) ||
		!slices.ContainsFunc(moved, func(p string) bool { return strings.HasSuffix(p, "/issues/2/resource_label_events") }) {
		t.Errorf("a beat with #2 moved sent %q: want #2's comments and timeline read again", moved)
	}
	if !strings.Contains(view, `"word on #2" "a second word on #2"`) {
		t.Errorf("a beat with #2 moved read:\n%s\nwant #2's new comment", view)
	}
	if strings.Contains(view, "a second word on #1") || strings.Count(view, "a second word") != 2 { // once as comments, once as notes
		t.Errorf("a beat with #2 moved read:\n%s\nwant the new comment on #2 alone", view)
	}
}

// The same list: Given the same project, When one beat reads incrementally
// and another reads everything from scratch, Then both list the same jobs:
// the issues, their comments and their timelines read are the same.
func TestGitLabIncrementalReadsListTheSameAsFromScratch(t *testing.T) {
	set, beat, _ := gitlabIncremental(t, 1, 2)
	beat()
	set(2, "2026-11-28T11:00:00Z", "a second word on #2")
	_, incremental := beat()
	ReadIncrementally(false)
	readConditionally(false)
	_, scratch := beat()
	if incremental != scratch {
		t.Errorf("read incrementally:\n%s\nread from scratch:\n%s", incremental, scratch)
	}
	if !strings.Contains(incremental, "a second word on #2") {
		t.Errorf("read incrementally:\n%s\nwant #2's new comment", incremental)
	}
}

// Kept reads expire: Given reads kept for more than an hour, When the tick
// beats, Then they are read again, spread over the beats, never all on one
// beat: an issue's by its number, an hour and a tenth of half an hour for each
// last digit (#10 at 60 minutes, #15 at 75, #19 at 87).
func TestGitLabKeptReadsExpireSpreadOverTheBeats(t *testing.T) {
	_, beat, now := gitlabIncremental(t, 10, 15, 19)
	start := *now
	beat()
	for _, step := range []struct {
		after time.Duration
		want  int // the one issue read again; 0 none
	}{
		{59 * time.Minute, 0},
		{61 * time.Minute, 10},
		{74 * time.Minute, 0},
		{76 * time.Minute, 15},
		{86 * time.Minute, 0},
		{88 * time.Minute, 19},
	} {
		*now = start.Add(step.after)
		paths, _ := beat()
		for _, id := range []int{10, 15, 19} {
			if got := gitlabReadsOf(paths, id) > 0; got != (id == step.want) {
				t.Errorf("%v after the first beat, #%d read again: %v; want only #%d's reads (0: none), sent %q", step.after, id, got, step.want, paths)
			}
		}
	}
}
