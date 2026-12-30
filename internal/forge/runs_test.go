package forge

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeGH puts a gh on PATH that logs each call's arguments to the file
// it returns and runs script.
func fakeGH(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho \"$*\" >> "+calls+"\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func callsIn(t *testing.T, file string) []string {
	t.Helper()
	data, _ := os.ReadFile(file)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// The runs going are one listing of the last day's runs, every workflow,
// those not completed kept, requested too (#1761, #1762): one call, and
// the next page only when its Link says one follows.
func TestGitHubRunsGoing(t *testing.T) {
	calls := fakeGH(t, `case "$2" in
*page=1\&*) printf 'HTTP/2.0 200 OK\r\nLink: <https://api.github.com/x?page=2>; rel="next"\r\n\r\n'
  echo '{"name":"workline gardening backlog","workflow":"workline-gardening.yml","status":"requested","started":"2026-11-16T02:15:00Z"}' ;;
*page=2\&*) printf 'HTTP/2.0 200 OK\r\n\r\n'
  echo '{"name":"workline merge","workflow":"workline-merge.yml","status":"in_progress","started":"2026-11-16T02:00:00Z"}'
  echo '{"name":"workline review","workflow":"workline-review.yml","status":"completed","started":"2026-11-16T01:00:00Z"}' ;;
esac
`)
	runs, err := (&github{repo: t.TempDir()}).RunsGoing()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Status != "requested" || runs[1].Name != "workline merge" {
		t.Errorf("runs going %+v: want the requested one and the next page's", runs)
	}
	sent := callsIn(t, calls)
	if len(sent) != 2 || !strings.Contains(sent[0], "actions/runs?per_page=100&page=1&created=%3E%3D") {
		t.Errorf("calls %q: want one listing of every workflow's runs a page, the completed left out", sent)
	}
}

// How a run ended is the forge's own word, asked of GitHub; a run whose
// conclusion was not read says only whether it ended green.
func TestRunEndIsTheForgesWord(t *testing.T) {
	if !strings.Contains(githubRunJQ, " conclusion,") {
		t.Errorf("GitHub is not asked the runs' conclusion: %s", githubRunJQ)
	}
	for want, r := range map[string]Run{
		"skipped":     {Status: "completed", Conclusion: "skipped"},
		"timed_out":   {Status: "completed", Conclusion: "timed_out"},
		"in_progress": {Status: "in_progress"},
		"success":     {Status: "completed", Success: true},
		"not success": {Status: "completed"},
	} {
		if got := r.End(); got != want {
			t.Errorf("%+v ended %q: want %q", r, got, want)
		}
	}
}

// A listing read again sends its last ETag; GitHub's 304 Not Modified
// costs no quota, and the answer kept, in the clone's git folder from one
// command to the next, is used (#1762).
func TestGitHubListingsReadConditionally(t *testing.T) {
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	calls := fakeGH(t, `case "$*" in
*'If-None-Match: W/"e1"'*) printf 'HTTP/2.0 304 Not Modified\r\nEtag: W/"e1"\r\n\r\n'; echo "unexpected end of JSON input" >&2; exit 1 ;;
*) printf 'HTTP/2.0 200 OK\r\nEtag: W/"e1"\r\n\r\n'
   echo '{"name":"workline merge","workflow":"workline-merge.yml","status":"in_progress","started":"2026-11-16T02:00:00Z"}' ;;
esac
`)
	readConditionally(true)
	t.Cleanup(func() { readConditionally(false); answers.m, answers.repo, answers.path = nil, "", "" })
	answers.m, answers.repo, answers.path = nil, "", ""
	sent0, free0 := Calls()
	g := &github{repo: repo}
	for i := range 2 {
		runs, err := g.RunsGoing()
		if err != nil || len(runs) != 1 || runs[0].Name != "workline merge" {
			t.Fatalf("read %d: %+v, %v: want the run going, from the answer kept the second time", i+1, runs, err)
		}
	}
	// Another command, the answers read back from the clone.
	answers.m, answers.repo, answers.path = nil, "", ""
	if runs, err := g.RunsGoing(); err != nil || len(runs) != 1 {
		t.Fatalf("a next command: %+v, %v: want the answer kept in the clone", runs, err)
	}
	sent, free := Calls()
	if sent-sent0 != 3 || free-free0 != 2 {
		t.Errorf("%d calls, %d free: want 3, the last 2 answered 304", sent-sent0, free-free0)
	}
	if got := callsIn(t, calls); len(got) != 3 || strings.Contains(got[0], "If-None-Match") || !strings.Contains(got[2], `If-None-Match: W/"e1"`) {
		t.Errorf("calls %q: the first with no ETag, the next with the one kept", got)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "workline", "etags.json")); err != nil {
		t.Errorf("the answers are not kept in the clone: %v", err)
	}
}

// A change is read (#1762): after a 304, an answer 200 with a new ETag
// replaces the one kept, and its ETag is sent the next time.
func TestGitHubListingANewAnswerReplacesTheOneKept(t *testing.T) {
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	state := filepath.Join(t.TempDir(), "changed")
	calls := fakeGH(t, `case "$*" in
*'If-None-Match: W/"e2"'*) printf 'HTTP/2.0 304 Not Modified\r\nEtag: W/"e2"\r\n\r\n'; exit 1 ;;
*'If-None-Match: W/"e1"'*) if [ -f `+state+` ]; then
     printf 'HTTP/2.0 200 OK\r\nEtag: W/"e2"\r\n\r\n'
     echo '{"name":"workline gardening docs","workflow":"workline-gardening.yml","status":"queued","started":"2026-11-16T02:30:00Z"}'
   else printf 'HTTP/2.0 304 Not Modified\r\nEtag: W/"e1"\r\n\r\n'; exit 1; fi ;;
*) printf 'HTTP/2.0 200 OK\r\nEtag: W/"e1"\r\n\r\n'
   echo '{"name":"workline merge","workflow":"workline-merge.yml","status":"in_progress","started":"2026-11-16T02:00:00Z"}' ;;
esac
`)
	readConditionally(true)
	t.Cleanup(func() { readConditionally(false); answers.m, answers.repo, answers.path = nil, "", "" })
	answers.m, answers.repo, answers.path = nil, "", ""
	g := &github{repo: repo}
	names := func() string {
		runs, err := g.RunsGoing()
		if err != nil {
			t.Fatal(err)
		}
		var n []string
		for _, r := range runs {
			n = append(n, r.Name)
		}
		return strings.Join(n, ",")
	}
	if a, b := names(), names(); a != "workline merge" || b != "workline merge" {
		t.Fatalf("read, then 304: %q, %q; want the merge run both times", a, b)
	}
	if err := os.WriteFile(state, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if c, d := names(), names(); c != "workline gardening docs" || d != "workline gardening docs" {
		t.Errorf("a new run, then 304 on its ETag: %q, %q; want the new answer both times", c, d)
	}
	if got := callsIn(t, calls); len(got) != 4 || !strings.Contains(got[3], `If-None-Match: W/"e2"`) {
		t.Errorf("calls %q: the last one with the new ETag", got)
	}
}

// A workflow's runs since a time are read to the last page, however
// many: a job whose last run is on the seventh page is found, never said
// due for a page left unread.
func TestGitHubRunsSinceReadsEveryPage(t *testing.T) {
	calls := fakeGH(t, `case "$2" in
*page=7\&*) printf 'HTTP/2.0 200 OK\r\n\r\n'
  echo '{"name":"workline nightly","workflow":"workline-nightly.yml","status":"completed","success":true,"started":"2026-11-16T02:00:00Z"}' ;;
*) printf 'HTTP/2.0 200 OK\r\nLink: <https://api.github.com/x?page=2>; rel="next"\r\n\r\n'
  echo '{"name":"workline other","workflow":"workline-nightly.yml","status":"completed","started":"2026-11-17T02:00:00Z"}' ;;
esac
`)
	runs, err := (&github{repo: t.TempDir()}).RunsSince("workline-nightly.yml", time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC))
	if err != nil || len(runs) != 7 || runs[6].Name != "workline nightly" {
		t.Errorf("RunsSince = %d runs, %v: want 7, the last the nightly", len(runs), err)
	}
	if got := callsIn(t, calls); len(got) != 7 {
		t.Errorf("%d calls: want 7, a page each, the last naming no next", len(got))
	}
}

// runsPages writes ten full pages of runs, the newest first, a minute
// apart from noon on 2026-11-16, each but the last naming a next page,
// as GitHub serves the most of one listing filtered by created; and gh,
// serving them by their page, a window ending at a time with older.
func runsPages(t *testing.T, older string) string {
	t.Helper()
	dir := t.TempDir()
	noon := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	for p := 1; p <= 10; p++ {
		var b strings.Builder
		b.WriteString("HTTP/2.0 200 OK\r\n")
		if p < 10 {
			b.WriteString("Link: <https://api.github.com/x?page=2>; rel=\"next\"\r\n")
		}
		b.WriteString("\r\n")
		for i := range 100 {
			n := (p-1)*100 + i
			at := noon.Add(-time.Duration(n) * time.Minute).Format(time.RFC3339)
			fmt.Fprintf(&b, `{"name":"r","workflow":"w.yml","status":"completed","started":%q,"created":%q,"id":%d}`+"\n", at, at, 5000-n)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("page%d", p)), []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := "case \"$2\" in\n"
	if older != "" {
		if err := os.WriteFile(filepath.Join(dir, "older"), []byte("HTTP/2.0 200 OK\r\n\r\n"+older), 0o644); err != nil {
			t.Fatal(err)
		}
		script += "*..*) cat " + filepath.Join(dir, "older") + " ;;\n"
	}
	for p := 10; p >= 1; p-- {
		script += fmt.Sprintf("*page=%d\\&*) cat %s ;;\n", p, filepath.Join(dir, fmt.Sprintf("page%d", p)))
	}
	return fakeGH(t, script+"esac\n")
}

// Past the 1,000 runs GitHub serves for one listing filtered by created,
// the older ones are asked in a window ending at the oldest read: every
// run read, the one at the edge kept once.
func TestGitHubRunsPastWhatOneListingServes(t *testing.T) {
	older := `{"name":"r","workflow":"w.yml","status":"completed","started":"2026-11-15T19:21:00Z","created":"2026-11-15T19:21:00Z","id":4001}` + "\n" +
		`{"name":"oldest","workflow":"w.yml","status":"completed","started":"2026-11-15T19:00:00Z","created":"2026-11-15T19:00:00Z","id":3999}` + "\n"
	calls := runsPages(t, older)
	runs, err := (&github{repo: t.TempDir()}).RunsAfter(time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC))
	if err != nil || len(runs) != 1001 || runs[1000].Name != "oldest" {
		t.Errorf("%d runs, %v: want the 1,000 of the listing and the one older", len(runs), err)
	}
	sent := callsIn(t, calls)
	if len(sent) != 11 || !strings.Contains(sent[10], "page=1&created=2026-11-15T00%3A00%3A00Z..2026-11-15T19%3A21%3A00Z") {
		t.Errorf("%d calls, the last %q: want ten pages, then the window ending at the oldest read", len(sent), sent[len(sent)-1])
	}
}

// A window whose oldest run does not move, GitHub serving its most at
// one time, is said, with what was read: never a list cut with no word.
func TestGitHubRunsStuckWindowSaid(t *testing.T) {
	runsPages(t, "")
	runs, err := (&github{repo: t.TempDir()}).RunsAfter(time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC))
	if err == nil || !strings.Contains(err.Error(), "1000 runs created since 2026-11-15T00:00:00Z read") || !strings.Contains(err.Error(), "the rest was not read") || len(runs) != 1000 {
		t.Errorf("%d runs, %v: want the 1,000 read and the stop said", len(runs), err)
	}
}
