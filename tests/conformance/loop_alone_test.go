package conformance

import (
	enc "encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// The loop alone starts each role step: the template's loop lists the
// issues' steps, rounds and answers (`workline tick --issues`) and starts
// them; the develop and answer templates start nothing themselves. Only
// the templates are read: this repository's own workflows are ported by a
// person.

const (
	aloneLoop    = "../../defaults/ci/github/workline-loop.yml"
	aloneDevelop = "../../defaults/ci/github/workline-develop.yml"
	aloneAnswer  = "../../defaults/ci/github/workline-answer.yml"
)

// aloneBin: a bin whose workline lists items for `tick` (each call's
// arguments logged in args) and a gh logging each call in calls. The
// items are written to a file the fake workline prints, so a quote in
// an item's text never breaks the script.
func aloneBin(t *testing.T, items []string) (dir, bin, tmp, calls, args string) {
	t.Helper()
	for _, tool := range []string{"jq", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	dir = t.TempDir()
	bin, tmp = filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
	for _, d := range []string{bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	calls, args = filepath.Join(dir, "gh-calls"), filepath.Join(dir, "workline-args")
	listed := filepath.Join(dir, "items.json")
	if err := os.WriteFile(listed, []byte("["+strings.Join(items, ",")+"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\n[ \"$2\" = --help ] && exit 0\necho \"$*\" >> \""+args+"\"\ncat \""+listed+"\"\n")
	writeExec(t, filepath.Join(bin, "gh"), ghLogging(calls))
	return dir, bin, tmp, calls, args
}

// roleItems: three issues' steps, a review round and an answer, as
// `workline tick --issues` lists them (the answer names its Draft's branch).
var roleItems = []string{
	`{"job":"develop","role":"developer","target":"#1","why":"due","key":"workline develop #1"}`,
	`{"job":"develop","role":"developer","target":"#2","why":"due","key":"workline develop #2"}`,
	`{"job":"develop","role":"developer","target":"#3","why":"due","key":"workline develop #3"}`,
	`{"job":"round","role":"developer","target":"!7","why":"a review round is due on workline/developer/7","key":"workline develop round !7"}`,
	`{"job":"answer","role":"tester","target":"!9","branch":"workline/tester/9","why":"an objection waits on the tester's Draft workline/tester/9","key":"workline answer !9"}`,
}

// callLines: the lines a log holds, none for an empty one.
func callLines(path string) []string {
	b, _ := os.ReadFile(path)
	if s := strings.TrimSpace(string(b)); s != "" {
		return strings.Split(s, "\n")
	}
	return nil
}

// startOf reads a `workflow run` call: its workflow, its -f inputs in
// order, its --ref; ok is false for any other call.
func startOf(line string) (workflow string, inputs []string, ref string, ok bool) {
	f := strings.Fields(line)
	if len(f) < 3 || f[0] != "workflow" || f[1] != "run" {
		return "", nil, "", false
	}
	for i := 3; i < len(f); i++ {
		switch {
		case f[i] == "-f" && i+1 < len(f):
			inputs = append(inputs, f[i+1])
			i++
		case f[i] == "--ref" && i+1 < len(f):
			ref = f[i+1]
			i++
		}
	}
	return f[2], inputs, ref, true
}

// The loop alone starts role work
// Given a fake forge with three issues falling due and one pull request
// waiting for a round,
// When the apply step, a develop run and an answer run end, and then the
// loop's beat runs,
// Then every run start names the loop's beat as its starter, and none
// names workflow_run, the apply step or another role run: the beat starts
// the three steps, the round and the answer, from `workline tick
// --issues`, each with its own input; the develop and answer workflows
// have no workflow_run trigger and no step of any job that starts a run.
func TestLoopAloneStartsRoleWork(t *testing.T) {
	beat := loopStepNamed(t, readLoop(t, aloneLoop), aloneLoop, "The beat")
	dir, bin, tmp, calls, args := aloneBin(t, roleItems)
	runBeat(t, beat.Run, dir, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120")
	if ran := callLines(args); !slices.ContainsFunc(ran, func(a string) bool {
		return strings.HasPrefix(a, "tick") && strings.Contains(a, "--issues")
	}) {
		t.Errorf("the beat ran workline %q; want `tick --issues`", ran)
	}
	want := []struct{ workflow, input string }{
		{"workline-develop.yml", "issue=1"}, {"workline-develop.yml", "issue=2"}, {"workline-develop.yml", "issue=3"},
		{"workline-develop.yml", "pull-request=7"}, {"workline-answer.yml", "branch=workline/tester/9"},
	}
	got := callLines(calls)
	if len(got) != len(want) {
		t.Fatalf("the beat sent %q; want %d runs: the steps of #1, #2 and #3, the round of !7, the answer of !9", got, len(want))
	}
	for i, w := range want {
		wf, inputs, ref, ok := startOf(got[i])
		if !ok || wf != w.workflow || !slices.Equal(inputs, []string{w.input}) || ref != "main" {
			t.Errorf("start %d is %q; want workflow run %s -f %s --ref main", i+1, got[i], w.workflow, w.input)
		}
	}
	// The workflows themselves: no run's end starts another, whatever the
	// step is called.
	for _, f := range []string{aloneDevelop, aloneAnswer} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			On   map[string]any `yaml:"on"`
			Jobs map[string]struct {
				Steps []struct {
					Name string `yaml:"name"`
					Run  string `yaml:"run"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if _, ok := wf.On["workflow_run"]; ok {
			t.Errorf("%s: still started by workflow_run; want the loop alone", f)
		}
		for name, job := range wf.Jobs {
			for _, s := range job.Steps {
				if strings.Contains(s.Run, "gh workflow run") || strings.Contains(s.Run, "/dispatches") {
					t.Errorf("%s, job %s, step %q: starts a run; the loop alone starts them", f, name, s.Name)
				}
			}
		}
	}
}

// Within one beat
// Given an urgent issue and a normal issue that fall due,
// When the next beat runs,
// Then both steps start within 180 s, the urgent one first: its step
// before the normal issue's, though its number is higher.
func TestLoopStartsTheUrgentStepFirstWithinOneBeat(t *testing.T) {
	beat := loopStepNamed(t, readLoop(t, aloneLoop), aloneLoop, "The beat")
	st := loopState{name: "an urgent and a normal issue", jobs: 0, forge: map[string]any{"issues": []map[string]any{
		{"id": 2, "title": "Normal", "body": "x", "labels": []string{"workline:ready"}},
		{"id": 5, "title": "Urgent", "body": "x", "labels": []string{"workline:ready", "workline:priority/1"}},
	}}}
	repo, bin, tmp, calls, _ := loopFixture(t, st)
	began := time.Now()
	runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120")
	if took := time.Since(began); took > 180*time.Second {
		t.Errorf("the beat took %s; want both steps started within 180 s", took)
	}
	var issues []string
	for _, l := range callLines(calls) {
		if wf, inputs, _, ok := startOf(l); ok && wf == "workline-develop.yml" && len(inputs) == 1 && strings.HasPrefix(inputs[0], "issue=") {
			issues = append(issues, inputs[0])
		}
	}
	if !slices.Equal(issues, []string{"issue=5", "issue=2"}) {
		t.Errorf("the beat started the steps %v; want the urgent #5 first, then #2 (calls %q)", issues, callLines(calls))
	}
}

// tickTargets: the targets of the develop steps `workline tick --issues`
// lists on the fixture's fake forge.
func tickTargets(t *testing.T, repo, bin string) []string {
	t.Helper()
	cmd := exec.Command(filepath.Join(bin, "workline"), "tick", "--forge", "github", "--issues", "--json")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("workline tick --issues: %v", err)
	}
	var items []struct{ Job, Target string }
	if err := enc.Unmarshal(out, &items); err != nil {
		t.Fatalf("workline tick --issues --json: %v: %s", err, out)
	}
	var got []string
	for _, it := range items {
		if it.Job == "develop" {
			got = append(got, it.Target)
		}
	}
	return got
}

// Backed off
// Given a step that ended without moving its issue's state,
// When the next beat runs,
// Then that step is not started again at that beat: it waits exactly one
// beat (180 s) from the end of its run, so it is absent 60 s and 179 s
// after, listed 181 s after; a run that moved the issue's state label, or
// a comment or body edit that did not, decide it so.
func TestLoopBacksOffAStepThatMovedNothing(t *testing.T) {
	for _, c := range []struct {
		name, end, labeled string
		comment            bool
		listed             bool
	}{
		{"60 s after the end, the state unchanged", "2026-11-15T19:29:00Z", "2026-11-15T19:00:00Z", false, false},
		{"179 s after the end, the state unchanged", "2026-11-15T19:27:01Z", "2026-11-15T19:00:00Z", false, false},
		{"181 s after the end, the state unchanged", "2026-11-15T19:26:59Z", "2026-11-15T19:00:00Z", false, true},
		{"60 s after the end, the state label moved during the run", "2026-11-15T19:29:00Z", "2026-11-15T19:25:00Z", false, true},
		{"60 s after the end, a comment and an edit alone", "2026-11-15T19:29:00Z", "2026-11-15T19:00:00Z", true, false},
	} {
		issue := map[string]any{"id": 1, "title": "Item", "body": "x edited", "labels": []string{"workline:ready"},
			"labeled": map[string]string{"workline:ready": c.labeled}}
		if c.comment {
			issue["comments"] = []string{"a question"}
			issue["updated"] = "2026-11-15T19:28:30Z"
		}
		repo, bin, _, _, _ := loopFixture(t, loopState{name: c.name, forge: map[string]any{
			"issues": []map[string]any{issue},
			"runs": []map[string]any{{"name": "workline develop #1", "workflow": "workline-develop.yml", "status": "completed",
				"success": true, "started": "2026-11-15T19:20:00Z", "updated": c.end}},
		}})
		listed := slices.Contains(tickTargets(t, repo, bin), "#1")
		if listed != c.listed {
			t.Errorf("%s: #1 listed %v; want %v", c.name, listed, c.listed)
		}
	}
}

// tickWithBeat runs `workline tick --issues --json` on the fixture with
// extra arguments and environment (WORKLINE_LOOP_BEAT_SECONDS empty
// unless env sets it); it gives the develop targets listed, stderr and
// the exit code.
func tickWithBeat(t *testing.T, repo, bin string, env []string, args ...string) (targets []string, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(bin, "workline"), append([]string{"tick", "--forge", "github", "--issues", "--json"}, args...)...)
	cmd.Dir = repo
	cmd.Env = append(append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "WORKLINE_LOOP_BEAT_SECONDS="), env...)
	var errs strings.Builder
	cmd.Stderr = &errs
	out, err := cmd.Output()
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("workline tick: %v", err)
		}
		return nil, errs.String(), ee.ExitCode()
	}
	var items []struct{ Job, Target string }
	if err := enc.Unmarshal(out, &items); err != nil {
		t.Fatalf("workline tick --issues --json: %v: %s", err, out)
	}
	for _, it := range items {
		if it.Job == "develop" {
			targets = append(targets, it.Target)
		}
	}
	return targets, errs.String(), 0
}

// Backed off, the beat's length: --beat and WORKLINE_LOOP_BEAT_SECONDS
// set how long a step that moved nothing waits, the flag winning, and a
// negative or non-numeric value is a usage error.
// Given a step whose run ended 179 s ago without moving its issue's state,
// When `workline tick --issues` runs with --beat, with the variable, with
// both, and with a negative or non-numeric value,
// Then the step waits the beat given (the flag before the variable, 180 s
// with neither), and a bad value exits non-zero naming it.
func TestLoopBeatFlagAndVariableSetTheBackOff(t *testing.T) {
	repo, bin, _, _, _ := loopFixture(t, loopState{name: "a step ended 179 s ago", forge: map[string]any{
		"issues": []map[string]any{{"id": 1, "title": "Item", "body": "x edited", "labels": []string{"workline:ready"},
			"labeled": map[string]string{"workline:ready": "2026-11-15T19:00:00Z"}}},
		"runs": []map[string]any{{"name": "workline develop #1", "workflow": "workline-develop.yml", "status": "completed",
			"success": true, "started": "2026-11-15T19:20:00Z", "updated": "2026-11-15T19:27:01Z"}},
	}})
	for _, c := range []struct {
		name   string
		env    []string
		args   []string
		listed bool
	}{
		{"neither: 180 s", nil, nil, false},
		{"--beat 60", nil, []string{"--beat", "60"}, true},
		{"the variable 60", []string{"WORKLINE_LOOP_BEAT_SECONDS=60"}, nil, true},
		{"the variable 60, --beat 300: the flag wins", []string{"WORKLINE_LOOP_BEAT_SECONDS=60"}, []string{"--beat", "300"}, false},
		{"the variable 300, --beat 60: the flag wins", []string{"WORKLINE_LOOP_BEAT_SECONDS=300"}, []string{"--beat", "60"}, true},
	} {
		targets, stderr, code := tickWithBeat(t, repo, bin, c.env, c.args...)
		if code != 0 {
			t.Errorf("%s: exit %d; want 0: %s", c.name, code, stderr)
			continue
		}
		if listed := slices.Contains(targets, "#1"); listed != c.listed {
			t.Errorf("%s: #1 listed %v; want %v", c.name, listed, c.listed)
		}
	}
	for _, c := range []struct {
		name, names string
		env         []string
		args        []string
	}{
		{"--beat -1", "--beat", nil, []string{"--beat=-1"}},
		{"the variable -5", "WORKLINE_LOOP_BEAT_SECONDS", []string{"WORKLINE_LOOP_BEAT_SECONDS=-5"}, nil},
		{"the variable not a number", "WORKLINE_LOOP_BEAT_SECONDS", []string{"WORKLINE_LOOP_BEAT_SECONDS=soon"}, nil},
	} {
		_, stderr, code := tickWithBeat(t, repo, bin, c.env, c.args...)
		if code == 0 {
			t.Errorf("%s: exit 0; want a usage error", c.name)
		}
		if !strings.Contains(stderr, c.names) || !strings.Contains(stderr, "a number of seconds") {
			t.Errorf("%s: stderr %q; want it to name %s and say a number of seconds", c.name, stderr, c.names)
		}
	}
}

// The brake stops it
// Given WORKLINE_LOOP_DISPATCH=false,
// When the next beat runs,
// Then no role run starts, within one beat: the beat lists the steps,
// rounds and answers (`tick --issues`), says it would start them, and
// calls no `gh workflow run`.
func TestLoopBrakeStopsRoleWork(t *testing.T) {
	beat := loopStepNamed(t, readLoop(t, aloneLoop), aloneLoop, "The beat")
	dir, bin, tmp, calls, args := aloneBin(t, roleItems)
	began := time.Now()
	out := runBeat(t, beat.Run, dir, bin, tmp, "DISPATCH=false", "HOLD_SECONDS=120")
	if took := time.Since(began); took > 180*time.Second {
		t.Errorf("the beat took %s; want it done within one beat", took)
	}
	if ran := callLines(args); !slices.ContainsFunc(ran, func(a string) bool {
		return strings.HasPrefix(a, "tick") && strings.Contains(a, "--issues")
	}) {
		t.Errorf("the beat ran workline %q; want `tick --issues`, even braked", ran)
	}
	if n := strings.Count(out, "would dispatch "); n != len(roleItems) {
		t.Errorf("the braked beat says it would start %d runs; want %d:\n%s", n, len(roleItems), out)
	}
	for _, l := range callLines(calls) {
		if _, _, _, ok := startOf(l); ok {
			t.Errorf("WORKLINE_LOOP_DISPATCH=false, yet a run started: %q", l)
		}
	}
}
