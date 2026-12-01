package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A person's workline: label restarts a dead loop. The template and this
// repository's own copy are read: the own copy was ported by a person,
// the line's developer not editing .github/.

// ghIf evaluates a workflow `if` as GitHub does, for the forms a gate
// takes: ||, &&, !, ==, !=, parentheses, 'strings', true, false,
// startsWith, endsWith, contains, and contexts read from ctx (a context
// not in ctx is empty).
func ghIf(t *testing.T, expr string, ctx map[string]string) bool {
	t.Helper()
	s := strings.TrimSpace(expr)
	if rest, ok := strings.CutPrefix(s, "${{"); ok {
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), "}}"))
	}
	if s == "" {
		return true
	}
	pos := 0
	skip := func() {
		for pos < len(s) && s[pos] == ' ' {
			pos++
		}
	}
	eat := func(tok string) bool {
		skip()
		if strings.HasPrefix(s[pos:], tok) {
			pos += len(tok)
			return true
		}
		return false
	}
	truthy := func(v any) bool {
		if b, ok := v.(bool); ok {
			return b
		}
		return v != ""
	}
	var or func() any
	var prim func() any
	prim = func() any {
		skip()
		switch {
		case eat("!"):
			return !truthy(prim())
		case eat("("):
			v := or()
			eat(")")
			return v
		case pos < len(s) && s[pos] == '\'':
			end := strings.IndexByte(s[pos+1:], '\'')
			if end < 0 {
				t.Fatalf("if %q: a string never closed", expr)
			}
			v := s[pos+1 : pos+1+end]
			pos += end + 2
			return v
		}
		start := pos
		for pos < len(s) && (s[pos] == '.' || s[pos] == '_' || s[pos] == '-' ||
			(s[pos] >= '0' && s[pos] <= '9') || (s[pos] >= 'a' && s[pos] <= 'z') || (s[pos] >= 'A' && s[pos] <= 'Z')) {
			pos++
		}
		id := s[start:pos]
		if id == "" {
			t.Fatalf("if %q: a form this test does not read, at %q", expr, s[pos:])
		}
		switch id {
		case "true":
			return true
		case "false":
			return false
		}
		if !eat("(") {
			return ctx[id]
		}
		var args []string
		for !eat(")") {
			args = append(args, strings.ToLower(fmt.Sprint(or())))
			eat(",")
		}
		if len(args) != 2 {
			t.Fatalf("if %q: %s with %d arguments; this test reads two", expr, id, len(args))
		}
		switch strings.ToLower(id) {
		case "startswith":
			return strings.HasPrefix(args[0], args[1])
		case "endswith":
			return strings.HasSuffix(args[0], args[1])
		case "contains":
			return strings.Contains(args[0], args[1])
		}
		t.Fatalf("if %q: the function %s is not read by this test", expr, id)
		return nil
	}
	cmp := func() any {
		l := prim()
		if eat("==") {
			return strings.EqualFold(fmt.Sprint(l), fmt.Sprint(prim()))
		}
		if eat("!=") {
			return !strings.EqualFold(fmt.Sprint(l), fmt.Sprint(prim()))
		}
		return l
	}
	and := func() any {
		v := cmp()
		for eat("&&") {
			r := cmp()
			v = truthy(v) && truthy(r)
		}
		return v
	}
	or = func() any {
		v := and()
		for eat("||") {
			r := and()
			v = truthy(v) || truthy(r)
		}
		return v
	}
	v := or()
	skip()
	if pos != len(s) {
		t.Fatalf("if %q: a form this test does not read, at %q", expr, s[pos:])
	}
	return truthy(v)
}

// labelRun: the template's run started by putting label on an issue
// (event "issues") or a pull request (event "pull_request_target"),
// with the id run, while runs (the loop's runs, as GitHub's API lists
// them) are going; whether that run's loop starts. Each loop file must
// be started by that event, labeled, and its alive job must let the
// label through; the template and this repository's copy must agree.
func labelRun(t *testing.T, event, label, runs string, run int) bool {
	t.Helper()
	got := labelRunIn(t, loopFiles[0], event, label, runs, run)
	for _, f := range loopFiles[1:] {
		if other := labelRunIn(t, f, event, label, runs, run); other != got {
			t.Fatalf("%s labeled %q: %s starts %v, %s %v; want both the same", event, label, loopFiles[0], got, f, other)
		}
	}
	return got
}

// labelRunIn is labelRun on the loop file f alone.
func labelRunIn(t *testing.T, f, event, label, runs string, run int) bool {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	wf := readLoop(t, f)
	spec, _ := wf.On[event].(map[string]any)
	types, _ := spec["types"].([]any)
	if !slices.Contains(types, any("labeled")) {
		t.Fatalf("%s: not started by %s labeled (on: %v); want a label to restart the loop", f, event, wf.On)
	}
	alive := wf.Jobs["alive"]
	if !ghIf(t, alive.If, map[string]string{"github.event_name": event, "github.event.label.name": label}) {
		return false
	}
	var step loopStep
	for _, s := range alive.Steps {
		if s.ID == "alive" {
			step = s
		}
	}
	if step.Run == "" {
		t.Fatalf("%s: no step alive in the job alive", f)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// gh api answers the runs of the status asked, filtered by its --jq.
	writeExec(t, filepath.Join(bin, "gh"), `#!/bin/bash
[ "$1" = api ] || exit 1
status=${2##*status=}; status=${status%%&*}
jq -r --arg s "$status" '{workflow_runs: [.[] | select(.status == $s)]}' "$RUNS" | jq -r "$4"
`)
	if err := os.WriteFile(filepath.Join(dir, "runs.json"), []byte(runs), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "output")
	cmd := exec.Command("bash", "-e", "-c", step.Run)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_OUTPUT="+out, "RUNS="+filepath.Join(dir, "runs.json"),
		"REPO=o/r", "GH_TOKEN=tok", fmt.Sprintf("RUN=%d", run), "AFTER=", "GITHUB_EVENT_NAME="+event)
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the alive step failed: %v\n%s", err, o)
	}
	b, _ := os.ReadFile(out)
	return strings.Contains(string(b), "start=true")
}

var labelEvents = []string{"issues", "pull_request_target"}

// Restarted by a label
// Given no loop run alive,
// When a person puts a `workline:` label on an issue or a pull request,
// Then a loop run starts: the workflow is started by the label on both,
// and its alive job, finding no loop, lets the run's loop start.
func TestLoopLabelRestartsADeadLoop(t *testing.T) {
	for _, event := range labelEvents {
		for _, label := range []string{"workline:accepted", "workline:ready"} {
			if !labelRun(t, event, label, `[{"id":101,"status":"in_progress"}]`, 101) {
				t.Errorf("%s labeled %q, no loop alive: the loop does not start", event, label)
			}
		}
	}
}

// Not doubled
// Given a loop run alive,
// When a person puts three `workline:` labels in the same minute,
// Then no second loop runs: each label's run ends at its alive job; and
// with no loop alive, only the oldest of the three goes on.
func TestLoopLabelsNeverDoubleTheLoop(t *testing.T) {
	for _, event := range labelEvents {
		live := `[{"id":50,"status":"in_progress"},{"id":101,"status":"in_progress"},{"id":102,"status":"queued"},{"id":103,"status":"in_progress"}]`
		for _, run := range []int{101, 102, 103} {
			if labelRun(t, event, "workline:ready", live, run) {
				t.Errorf("%s labeled, a loop alive: run %d starts a second loop", event, run)
			}
		}
		dead := `[{"id":101,"status":"in_progress"},{"id":102,"status":"queued"},{"id":103,"status":"in_progress"}]`
		for run, want := range map[int]bool{101: true, 102: false, 103: false} {
			if got := labelRun(t, event, "workline:ready", dead, run); got != want {
				t.Errorf("%s labeled three times, no loop alive: run %d starts %v; want %v", event, run, got, want)
			}
		}
	}
}

// Only a restart
// Given a label restarted the loop,
// When the loop runs,
// Then it reads state and starts what is due, exactly tick's list; the
// label's workflow itself starts no role work: it holds the alive and
// loop jobs only, the alive job able to read runs and nothing more.
func TestLoopLabelRestartOnlyReadsStateAndStartsWhatIsDue(t *testing.T) {
	for _, f := range loopFiles {
		wf := readLoop(t, f)
		var jobs []string
		for j := range wf.Jobs {
			jobs = append(jobs, j)
		}
		slices.Sort(jobs)
		if !slices.Equal(jobs, []string{"alive", "loop"}) {
			t.Errorf("%s: jobs %v; want the alive and loop jobs only, a label starting no role work", f, jobs)
		}
		if p := wf.Jobs["alive"].Permissions; !reflect.DeepEqual(p, map[string]string{"actions": "read"}) {
			t.Errorf("%s: the alive job's permissions %v; want actions: read alone", f, p)
		}
	}
	f := loopFiles[0]
	beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
	for _, event := range labelEvents {
		if !labelRun(t, event, "workline:ready", `[{"id":101,"status":"in_progress"}]`, 101) {
			t.Fatalf("%s labeled, no loop alive: the loop does not start", event)
		}
		repo, bin, tmp, calls, want := loopFixture(t, loopStates()[0])
		runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH=true", "GITHUB_EVENT_NAME="+event)
		var wantCalls []string
		for _, it := range want {
			wantCalls = append(wantCalls, ghCall(it["job"].(string)))
		}
		b, _ := os.ReadFile(calls)
		var gotCalls []string
		if c := strings.TrimSpace(string(b)); c != "" {
			gotCalls = strings.Split(c, "\n")
		}
		if !slices.Equal(gotCalls, wantCalls) {
			t.Errorf("%s labeled: the loop sent %q; tick lists %v, so %q", event, gotCalls, want, wantCalls)
		}
	}
}

// Other labels ignored
// Given no loop run alive,
// When a label not starting with `workline:` is put,
// Then no loop run starts: a run, if GitHub makes one, ends before its loop.
func TestLoopOtherLabelsStartNothing(t *testing.T) {
	for _, event := range labelEvents {
		for _, label := range []string{"bug", "workline", "area:workline:x", "documentation"} {
			if labelRun(t, event, label, `[{"id":101,"status":"in_progress"}]`, 101) {
				t.Errorf("%s labeled %q, no loop alive: the loop starts; want it ignored", event, label)
			}
		}
	}
}

// A dry run stays dry
// Given WORKLINE_LOOP_DISPATCH unset,
// When a label restarts the loop,
// Then the loop logs what it would start, exactly tick's list, and starts
// nothing: no gh call.
func TestLoopLabelRestartDryRunStaysDry(t *testing.T) {
	f := loopFiles[0]
	beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
	for _, event := range labelEvents {
		if !labelRun(t, event, "workline:ready", `[{"id":101,"status":"in_progress"}]`, 101) {
			t.Fatalf("%s labeled, no loop alive: the loop does not start", event)
		}
		repo, bin, tmp, calls, want := loopFixture(t, loopStates()[0])
		out := runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH=", "GITHUB_EVENT_NAME="+event)
		if got := loggedItems(t, out, "would dispatch "); !reflect.DeepEqual(got, want) {
			t.Errorf("%s labeled: the dry run logs %v, tick lists %v", event, got, want)
		}
		if b, _ := os.ReadFile(calls); len(b) > 0 {
			t.Errorf("%s labeled: the dry run called gh: %s", event, b)
		}
	}
}
