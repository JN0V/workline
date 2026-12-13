package forge

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
)

// readConditionally turns conditional reads on or off for a test (#1762);
// the engine turns them on with the incremental reads (ReadIncrementally)
// or in CI.
func readConditionally(on bool) { conditional = on }

// incrementalGH is a gh answering the open issues' listing from the file
// issues in dir, an issue's comments, and the timelines asked (one or
// several, each under its alias i<n>, or alone).
const incrementalGH = `hdr() { case "$*" in *--include*) printf 'HTTP/2.0 200 OK\r\n\r\n';; esac; }
case "$*" in
*issues\?state=open*) hdr; cat "$DIR/issues" ;;
*/comments*) hdr; echo '{"body":"a word","author":"alice","id":"7"}' ;;
*graphql*) hdr
  node='{"timelineItems":{"nodes":[{"__typename":"LabeledEvent","createdAt":"2026-11-28T10:00:00Z","label":{"name":"workline:ready"}}]}}'
  case "$*" in
  *'i1: issue'*'i2: issue'*) echo "{\"data\":{\"repository\":{\"i1\":$node,\"i2\":$node}}}" ;;
  *'i2: issue'*|*'i1: issue'*) echo "unexpected: one issue asked as several" >&2; exit 1 ;;
  *) echo "{\"data\":{\"repository\":{\"issue\":$node}}}" ;;
  esac ;;
esac
`

// Read incrementally (#2443): each listing once a process; an open
// issue's comments and timeline read once, the timelines of those that
// moved together, and kept in the clone from one command to the next
// while the issue does not move.
func TestGitHubReadsOnlyTheIssuesThatMoved(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Setenv("DIR", dir)
	list := func(updated2 string) {
		t.Helper()
		issues := `{"id":1,"updated":"2026-11-28T10:00:00Z","title":"a","body":"","labels":["workline:ready"]}` + "\n" +
			`{"id":2,"updated":"` + updated2 + `","title":"b","body":"","labels":["workline:ready"]}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "issues"), []byte(issues), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	calls := fakeGH(t, incrementalGH)
	ReadIncrementally(true)
	t.Cleanup(func() {
		ReadIncrementally(false)
		readConditionally(false)
		answers.m, answers.repo, answers.path = nil, "", ""
	})
	// beat runs one command: the issues listed (twice, read once), then
	// each one's comments and timeline; it returns the calls it sent.
	beat := func() []string {
		t.Helper()
		answers.m, answers.repo, answers.path = nil, "", ""
		_ = os.Remove(calls)
		g := &github{repo: repo}
		for range 2 {
			if open, err := g.Issues(); err != nil || len(open) != 2 {
				t.Fatalf("issues: %+v, %v", open, err)
			}
		}
		for _, id := range []int{1, 2} {
			notes, err := g.Notes(Target{Kind: "issue", ID: id})
			if err != nil || len(notes) != 1 || notes[0].Body != "a word" {
				t.Fatalf("#%d's comments: %+v, %v", id, notes, err)
			}
			trail, err := g.Trail(id, "workline:ready")
			if err != nil || trail.Labeled != "2026-11-28T10:00:00Z" {
				t.Fatalf("#%d's timeline: %+v, %v", id, trail, err)
			}
		}
		return callsIn(t, calls)
	}
	count := func(sent []string, part string) (n int) {
		for _, c := range sent {
			if strings.Contains(c, part) {
				n++
			}
		}
		return n
	}

	list("2026-11-28T10:00:00Z")
	first := beat()
	if len(first) != 4 || count(first, "state=open") != 1 || count(first, "/comments") != 2 || count(first, "graphql") != 1 {
		t.Errorf("a first beat sent %q: want the listing once, each issue's comments, the two timelines in one call", first)
	}
	if quiet := beat(); len(quiet) != 1 || count(quiet, "state=open") != 1 {
		t.Errorf("a beat with nothing moved sent %q: want the listing alone", quiet)
	}
	list("2026-11-28T11:00:00Z")
	moved := beat()
	if len(moved) != 3 || count(moved, "issues/2/comments") != 1 || count(moved, "graphql") != 1 || count(moved, "number=2") != 1 {
		t.Errorf("a beat with #2 moved sent %q: want the listing, #2's comments and timeline alone", moved)
	}
}

// Incremental reads off, as in a command that writes, an issue's
// comments are read each time asked.
func TestGitHubCommentsReadEachTimeWhenNotIncremental(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Setenv("DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "issues"), []byte(`{"id":1,"updated":"2026-11-28T10:00:00Z","title":"a","body":"","labels":[]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls := fakeGH(t, incrementalGH)
	readConditionally(true)
	t.Cleanup(func() { readConditionally(false); answers.m, answers.repo, answers.path = nil, "", "" })
	answers.m, answers.repo, answers.path = nil, "", ""
	g := &github{repo: repo}
	if _, err := g.Issues(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := g.Notes(Target{Kind: "issue", ID: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if sent := callsIn(t, calls); len(sent) != 3 {
		t.Errorf("sent %q: want the listing, then the comments each time", sent)
	}
}

// blockedGH is a gh answering the open issues' listing from the file
// issues in dir, an issue's blockers and a parent's sub-issues.
const blockedGH = `hdr() { case "$*" in *--include*) printf 'HTTP/2.0 200 OK\r\n\r\n';; esac; }
case "$*" in
*issues\?state=open*) hdr; cat "$DIR/issues" ;;
*/dependencies/blocked_by*) hdr; echo 2 ;;
*/sub_issues*) hdr; echo 2 ;;
esac
`

// Read incrementally (#2443), a blocked issue's blockers and a parent's
// sub-issues are read again only when it moved, or when the listing
// counts another number of them: a quiet beat reads the listing alone.
func TestGitHubReadsBlockersAndSubIssuesOnlyWhenMoved(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Setenv("DIR", dir)
	list := func(updated1 string, blocked int) {
		t.Helper()
		issues := `{"id":1,"updated":"` + updated1 + `","title":"a","body":"","labels":[],"blocked":` + strconv.Itoa(blocked) + `}` + "\n" +
			`{"id":3,"updated":"2026-11-28T10:00:00Z","title":"c","body":"","labels":[],"subs":1}` + "\n" +
			`{"id":2,"updated":"2026-11-28T10:00:00Z","title":"b","body":"","labels":[]}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "issues"), []byte(issues), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	calls := fakeGH(t, blockedGH)
	ReadIncrementally(true)
	t.Cleanup(func() {
		ReadIncrementally(false)
		readConditionally(false)
		answers.m, answers.repo, answers.path = nil, "", ""
	})
	beat := func() []string {
		t.Helper()
		answers.m, answers.repo, answers.path = nil, "", ""
		_ = os.Remove(calls)
		open, err := (&github{repo: repo}).Issues()
		if err != nil || len(open) != 3 || !slices.Equal(open[0].BlockedBy, []int{2}) || !slices.Equal(open[2].Children, []int{2}) {
			t.Fatalf("issues: %+v, %v", open, err)
		}
		return callsIn(t, calls)
	}

	list("2026-11-28T10:00:00Z", 1)
	if first := beat(); len(first) != 3 {
		t.Errorf("a first beat sent %q: want the listing, #1's blockers, #3's sub-issues", first)
	}
	if quiet := beat(); len(quiet) != 1 || !strings.Contains(quiet[0], "state=open") {
		t.Errorf("a beat with nothing moved sent %q: want the listing alone", quiet)
	}
	list("2026-11-28T11:00:00Z", 1)
	if moved := beat(); len(moved) != 2 || !strings.Contains(moved[1], "issues/1/dependencies/blocked_by") {
		t.Errorf("a beat with #1 moved sent %q: want the listing, #1's blockers", moved)
	}
	list("2026-11-28T11:00:00Z", 2)
	if counted := beat(); len(counted) != 2 || !strings.Contains(counted[1], "issues/1/dependencies/blocked_by") {
		t.Errorf("a beat with #1's blockers counted anew sent %q: want the listing, #1's blockers", counted)
	}
}

// labelGH is a gh answering the open issues' listing from the file
// issues in dir, an issue's label events, put on by alice, and her
// access.
const labelGH = `hdr() { case "$*" in *--include*) printf 'HTTP/2.0 200 OK\r\n\r\n';; esac; }
case "$*" in
*issues\?state=open*) hdr; cat "$DIR/issues" ;;
*/events*) echo '{"label":"workline:ready","added":true,"author":"alice","bot":false,"created":"2026-11-28T10:00:00Z"}' ;;
*/permission*) echo write ;;
esac
`

// Read incrementally, an open issue's label events, and the access of
// who put them, are read again only when it moved: a quiet beat reads
// the listing alone (the tick's backlog trigger reads them each beat).
func TestGitHubReadsLabelEventsOnlyWhenMoved(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Setenv("DIR", dir)
	list := func(updated1 string) {
		t.Helper()
		issues := `{"id":1,"updated":"` + updated1 + `","title":"a","body":"","labels":["workline:ready"]}` + "\n" +
			`{"id":2,"updated":"2026-11-28T10:00:00Z","title":"b","body":"","labels":["workline:ready"]}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "issues"), []byte(issues), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	calls := fakeGH(t, labelGH)
	ReadIncrementally(true)
	t.Cleanup(func() {
		ReadIncrementally(false)
		readConditionally(false)
		answers.m, answers.repo, answers.path = nil, "", ""
	})
	beat := func() []string {
		t.Helper()
		answers.m, answers.repo, answers.path = nil, "", ""
		_ = os.Remove(calls)
		g := &github{repo: repo}
		if _, err := g.Issues(); err != nil {
			t.Fatal(err)
		}
		for _, id := range []int{1, 2} {
			events, err := g.LabelEvents(id)
			if err != nil || len(events) != 1 || !events[0].Added || !events[0].Writer || events[0].Author != "alice" {
				t.Fatalf("#%d's label events: %+v, %v", id, events, err)
			}
		}
		return callsIn(t, calls)
	}
	list("2026-11-28T10:00:00Z")
	if first := beat(); len(first) != 4 {
		t.Errorf("a first beat sent %q: want the listing, each issue's label events, alice's access once", first)
	}
	if quiet := beat(); len(quiet) != 1 || !strings.Contains(quiet[0], "state=open") {
		t.Errorf("a beat with nothing moved sent %q: want the listing alone", quiet)
	}
	list("2026-11-28T11:00:00Z")
	if moved := beat(); len(moved) != 3 || !strings.Contains(moved[1], "issues/1/events") {
		t.Errorf("a beat with #1 moved sent %q: want the listing, #1's label events, alice's access", moved)
	}
}

// pullsGH is a gh answering the open pull requests' listing from the
// file pulls in dir, a pull request's comments and who edited them.
const pullsGH = `hdr() { case "$*" in *--include*) printf 'HTTP/2.0 200 OK\r\n\r\n';; esac; }
case "$*" in
*pulls\?state=open*) hdr; cat "$DIR/pulls" ;;
*/comments*) hdr; echo '{"body":"a word","author":"alice","id":"7"}' ;;
*graphql*) echo '{"id":"7","editor":"bob"}' ;;
esac
`

// Read incrementally, an open pull request's comments and who edited
// them are read again only when the pull requests' listing says it
// moved: a quiet beat reads the listing alone (the tick reads them for
// each claim that holds files, each beat Ready is at its limit).
func TestGitHubReadsPullCommentsOnlyWhenMoved(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Setenv("DIR", dir)
	list := func(updated5 string) {
		t.Helper()
		pulls := `{"id":5,"updated":"` + updated5 + `","branch":"workline/developer/1","base":"main","here":true,"labels":[]}` + "\n" +
			`{"id":6,"updated":"2026-11-28T10:00:00Z","branch":"workline/developer/2","base":"main","here":true,"labels":[]}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "pulls"), []byte(pulls), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	calls := fakeGH(t, pullsGH)
	ReadIncrementally(true)
	t.Cleanup(func() {
		ReadIncrementally(false)
		readConditionally(false)
		answers.m, answers.repo, answers.path = nil, "", ""
	})
	beat := func() []string {
		t.Helper()
		answers.m, answers.repo, answers.path = nil, "", ""
		_ = os.Remove(calls)
		g := &github{repo: repo}
		if mrs, err := g.ListMergeRequests(); err != nil || len(mrs) != 2 {
			t.Fatalf("pull requests: %+v, %v", mrs, err)
		}
		for _, id := range []int{5, 6} {
			pr := Target{Kind: "merge-request", ID: id}
			notes, err := g.Notes(pr)
			if err != nil || len(notes) != 1 || notes[0].Body != "a word" {
				t.Fatalf("!%d's comments: %+v, %v", id, notes, err)
			}
			if by, err := g.editors(pr); err != nil || by["7"] != "bob" {
				t.Fatalf("!%d's editors: %v, %v", id, by, err)
			}
		}
		return callsIn(t, calls)
	}
	list("2026-11-28T10:00:00Z")
	if first := beat(); len(first) != 5 {
		t.Errorf("a first beat sent %q: want the listing, each pull request's comments and editors", first)
	}
	if quiet := beat(); len(quiet) != 1 || !strings.Contains(quiet[0], "pulls?state=open") {
		t.Errorf("a beat with nothing moved sent %q: want the listing alone", quiet)
	}
	list("2026-11-28T11:00:00Z")
	if moved := beat(); len(moved) != 3 || !strings.Contains(moved[1], "issues/5/comments") || !strings.Contains(moved[2], "number=5") {
		t.Errorf("a beat with !5 moved sent %q: want the listing, !5's comments and editors", moved)
	}
}

// tipGH is a gh answering the open pull requests' listing from the file
// pulls in dir, a tip's checks from the file tip there, and the default
// branch, main.
const tipGH = `hdr() { case "$*" in *--include*) printf 'HTTP/2.0 200 OK\r\n\r\n';; esac; }
case "$*" in
*pulls\?state=open*) hdr; cat "$DIR/pulls" ;;
*graphql*) cat "$DIR/tip" ;;
*default_branch*) echo main ;;
esac
`

// tipPull is one open pull request's tip as the stub answers it: the
// listing's head and branch, whether it is this repository's, and the
// tip GitHub reads, its commit, its suite's status and its run's, and a
// commit status's state when one is there. Beside its suite, the tip
// has an app's suite never begun, as GitHub makes on each push.
type tipPull struct {
	branch, head, oid string
	fork              bool
	suite, run, ended string
	status            string
}

// Read incrementally, the checks of an open pull request's tip are kept
// by its head commit once settled: a quiet beat reads the listing alone
// (the tick reads the tip of each pull request waiting only for a yes,
// each beat Ready is at its limit). What is not settled, or not that
// pull request's listed head, is read again each beat.
func TestGitHubKeepsASettledTipByItsHead(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Setenv("DIR", dir)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := func(p tipPull) {
		t.Helper()
		write("pulls", `{"id":5,"updated":"2026-11-28T10:00:00Z","branch":"`+p.branch+`","base":"main","here":`+strconv.FormatBool(!p.fork)+`,"labels":[],"head":"`+p.head+`"}`+"\n")
		status := "null"
		if p.status != "" {
			status = `{"contexts":[{"__typename":"StatusContext","context":"ext-ci","state":"` + p.status + `"}]}`
		}
		write("tip", `{"data":{"repository":{"ref":{"target":{"oid":"`+p.oid+`","checkSuites":{"nodes":[`+
			`{"status":"`+p.suite+`","conclusion":"","workflowRun":{"event":"push","workflow":{"name":"ci"}},"checkRuns":{"nodes":[{"__typename":"CheckRun","name":"test","status":"`+p.run+`","conclusion":"`+p.ended+`"}]}},`+
			`{"status":"QUEUED","app":{"slug":"workline-app"},"workflowRun":null,"checkRuns":{"nodes":[]}}`+
			`]},"status":`+status+`}}}}}`)
	}
	calls := fakeGH(t, tipGH)
	ReadIncrementally(true)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	was := clock.Now
	clock.Now = func() time.Time { return now }
	t.Cleanup(func() {
		clock.Now = was
		ReadIncrementally(false)
		readConditionally(false)
		answers.m, answers.repo, answers.path = nil, "", ""
	})
	const branch = "workline/developer/1"
	// beat lists the pull requests, reads the tip of branch, and says
	// whether it read the tip from GitHub.
	beat := func(branch, want string) bool {
		t.Helper()
		answers.m, answers.repo, answers.path = nil, "", ""
		_ = os.Remove(calls)
		g := &github{repo: repo}
		if mrs, err := g.ListMergeRequests(); err != nil || len(mrs) != 1 {
			t.Fatalf("pull requests: %+v, %v", mrs, err)
		}
		if tip, err := g.Tip(branch); err != nil || tip.State != want {
			t.Fatalf("the tip: %+v, %v; want %s", tip, err, want)
		}
		return slices.ContainsFunc(callsIn(t, calls), func(c string) bool { return strings.Contains(c, "graphql") })
	}
	settled := tipPull{branch: branch, head: "aaa", oid: "aaa", suite: "COMPLETED", run: "COMPLETED", ended: "SUCCESS"}
	read := func(name string, p tipPull, want string) {
		t.Helper()
		at(p)
		for i, beat := range []bool{beat(p.branch, want), beat(p.branch, want)} {
			if !beat {
				t.Errorf("%s: beat %d did not read the tip again", name, i+1)
			}
		}
	}

	pending := settled
	pending.suite, pending.run, pending.ended = "IN_PROGRESS", "IN_PROGRESS", ""
	read("a check running", pending, "pending")
	running := settled
	running.suite = "IN_PROGRESS"
	read("a suite in progress, its runs done", running, "success")
	outside := settled
	outside.status = "PENDING"
	read("a commit status pending, every suite completed", outside, "pending")
	// A push the listing did not see: ddd read while ccc was listed is
	// not kept, so the beat that lists ddd reads it.
	past := settled
	past.head, past.oid = "ccc", "ddd"
	at(past)
	if !beat(branch, "success") {
		t.Errorf("a tip read past the listed head: the first beat did not read it")
	}
	past.head = "ddd"
	at(past)
	if !beat(branch, "success") {
		t.Errorf("a tip read past the listed head was kept: the beat listing it did not read it")
	}
	fork := settled
	fork.fork = true
	read("a fork's pull request", fork, "success")
	main := settled
	main.branch = "main"
	at(main)
	for i, b := range []bool{beat("", "success"), beat("", "success")} {
		if !b {
			t.Errorf("the default branch: beat %d did not read the tip again", i+1)
		}
	}

	at(settled)
	if !beat(branch, "success") {
		t.Errorf("a settled tip's first beat did not read it")
	}
	if beat(branch, "success") {
		t.Errorf("a settled tip was read again on a quiet beat: want the listing alone")
	}
	now = now.Add(issueKept + time.Minute)
	if !beat(branch, "success") {
		t.Errorf("a settled tip kept past the hour was not read again")
	}
	if beat(branch, "success") {
		t.Errorf("a settled tip read again past the hour was not kept again")
	}
	pushed := settled
	pushed.head, pushed.oid, pushed.ended = "bbb", "bbb", "FAILURE"
	at(pushed)
	if !beat(branch, "failure") {
		t.Errorf("a beat after a push did not read the new tip")
	}
}
