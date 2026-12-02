package conformance

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The restart of the loop by a pull request's check reads the same run
// states as the loop's alive job (queued, in progress, pending, waiting),
// and a fork's pull request never restarts it, whichever event carries it.

// A fork's pull request, its condition evaluated
// Given a fork's pull request, on pull_request or pull_request_target,
// When the check's workflow decides whether its job loop runs,
// Then the job is skipped for every event the workflow starts on, and
// runs for a pull request of the repository's own branches.
func TestLoopRestartConditionSkipsAForkOnEveryEvent(t *testing.T) {
	for _, f := range restartingChecks {
		wf := readLoop(t, f)
		job, ok := wf.Jobs["loop"]
		if !ok {
			t.Fatalf("%s: no job loop", f)
		}
		events := 0
		for _, ev := range []string{"pull_request", "pull_request_target"} {
			if _, on := wf.On[ev]; !on {
				continue
			}
			events++
			fork := map[string]any{"github.event_name": ev, "github.repository": "o/r",
				"github.event.pull_request.head.repo.full_name": "someone/r"}
			if truthy(eval(t, job.If, fork)) {
				t.Errorf("%s: on %s from a fork the job loop runs: if %q", f, ev, job.If)
			}
			own := map[string]any{"github.event_name": ev, "github.repository": "o/r",
				"github.event.pull_request.head.repo.full_name": "o/r"}
			if !truthy(eval(t, job.If, own)) {
				t.Errorf("%s: on %s from the repository's own branch the job loop is skipped: if %q", f, ev, job.If)
			}
		}
		if events == 0 {
			t.Errorf("%s: starts on neither pull_request nor pull_request_target", f)
		}
	}
}

// Docs say what runs
// Given a fork's pull request,
// When its checks run,
// Then docs/tick.md says exactly which checks restart the loop and why
// that is safe: the restarts subsection says a fork's pull request
// skips the job, pull_request_target's too, bounds being one of them.
func TestTickDocsSayWhichChecksRestartTheLoopOnAFork(t *testing.T) {
	data, err := os.ReadFile("../../docs/tick.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "### Restarts")
	end := strings.Index(text, "### Turn dispatching on")
	if start < 0 || end < start {
		t.Fatal("docs/tick.md: no restarts subsection")
	}
	var forks []string
	for _, b := range regexp.MustCompile(`\n\s*- `).Split(text[start:end], -1) {
		if strings.Contains(b, "fork") {
			forks = append(forks, strings.Join(strings.Fields(b), " "))
		}
	}
	if len(forks) == 0 {
		t.Fatal("docs/tick.md: the restarts subsection says nothing of a fork's pull request")
	}
	said := strings.Join(forks, "\n")
	for _, want := range []string{"pull_request_target", "bounds", "skipped"} {
		if !strings.Contains(said, want) {
			t.Errorf("docs/tick.md: what the restarts say of a fork's pull request lacks %q:\n%s", want, said)
		}
	}
}

// No run for nothing
// Given a loop successor waiting in the concurrency group (or a loop run
// queued, in progress or pending: every state the loop's alive job reads),
// When a pull request check runs,
// Then it starts no new loop run: no `gh workflow run` is sent; and with
// no loop run in any state, it starts one.
func TestLoopRestartReadsEveryStateTheLoopCounts(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	for _, f := range restartingChecks {
		for _, s := range []string{"waiting", "pending", "queued", "in_progress"} {
			if _, got := runOwnRestart(t, f, map[string]string{s: "60"}, ""); len(got) != 0 {
				t.Errorf("%s: a loop run %s, the check started another: %q", f, s, got)
			}
		}
		if _, got := runOwnRestart(t, f, nil, ""); len(got) != 1 || !strings.Contains(got[0], "--ref main") {
			t.Errorf("%s: no loop run in any state, the check sent %q; want one dispatch on main", f, got)
		}
	}
}
