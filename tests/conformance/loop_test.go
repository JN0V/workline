package conformance

import (
	enc "encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// The GitHub loop (ADR-0069's 2026-11-17 amendment, #1665): one long job
// runs `workline tick --json` every minute and, in its dry run, logs what
// it would dispatch, exactly the list tick prints, and starts nothing.
// Both copies are read: the template a project installs, and this
// repository's own.

var loopFiles = []string{"../../defaults/ci/github/workline-loop.yml", "../../.github/workflows/workline-loop.yml"}

type loopStep struct {
	Name string            `yaml:"name"`
	ID   string            `yaml:"id"`
	If   string            `yaml:"if"`
	Uses string            `yaml:"uses"`
	Run  string            `yaml:"run"`
	Env  map[string]string `yaml:"env"`
}

type loopWorkflow struct {
	On   map[string]any `yaml:"on"`
	Jobs map[string]struct {
		Needs       any               `yaml:"needs"`
		If          string            `yaml:"if"`
		Timeout     int               `yaml:"timeout-minutes"`
		Concurrency map[string]any    `yaml:"concurrency"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []loopStep        `yaml:"steps"`
	} `yaml:"jobs"`
}

func readLoop(t *testing.T, f string) loopWorkflow {
	t.Helper()
	data, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	var wf loopWorkflow
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatalf("%s: %v", f, err)
	}
	return wf
}

func loopStepNamed(t *testing.T, wf loopWorkflow, f, name string) loopStep {
	t.Helper()
	for _, s := range wf.Jobs["loop"].Steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("%s: no step %q in the job loop", f, name)
	return loopStep{}
}

// loopStates: fixed states on a fake forge, at loopNow, each with the
// number of jobs tick lists on it at least.
type loopState struct {
	name  string
	forge map[string]any
	jobs  int
}

const loopNow = "2026-11-15T19:30:00Z"

func loopStates() []loopState {
	ready := func(n int) []map[string]any {
		var is []map[string]any
		for i := 1; i <= n; i++ {
			is = append(is, map[string]any{"id": i, "title": "Item", "body": "x", "labels": []string{"workline:ready"}})
		}
		return is
	}
	return []loopState{
		{"three jobs due", map[string]any{"issues": ready(6), "runs": []map[string]any{
			{"name": "workline merge", "workflow": "workline-merge.yml", "status": "completed", "success": true, "started": "2026-11-15T19:00:00Z"},
			{"name": "workline sample", "workflow": "workline-sample.yml", "status": "completed", "success": true, "started": "2026-11-09T05:45:00Z"},
		}}, 3},
		{"nothing due", map[string]any{"issues": ready(10), "runs": []map[string]any{
			{"name": "workline develop reconcile", "workflow": "workline-develop.yml", "status": "in_progress", "started": "2026-11-15T19:29:00Z"},
			{"name": "workline merge", "workflow": "workline-merge.yml", "status": "completed", "success": true, "started": "2026-11-15T19:00:00Z"},
			{"name": "workline gardening docs", "workflow": "workline-gardening.yml", "status": "completed", "success": true, "started": "2026-11-15T18:30:00Z"},
			{"name": "workline sample", "workflow": "workline-sample.yml", "status": "completed", "success": true, "started": "2026-11-09T05:45:00Z"},
		}}, 0},
		{"no run yet", map[string]any{"issues": ready(6)}, 2},
	}
}

// loopFixture: a clone of a repository with a config, the fake forge
// holding st, and a bin where workline runs the engine on that forge at
// loopNow, gh logs each call in calls; tick's list on that state.
func loopFixture(t *testing.T, st loopState) (repo, bin, tmp, calls string, want []map[string]any) {
	t.Helper()
	for _, tool := range []string{"jq", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	dir := t.TempDir()
	origin := filepath.Join(dir, "origin")
	repo, bin, tmp = filepath.Join(dir, "repo"), filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
	for _, d := range []string{filepath.Join(origin, ".workline"), bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"
	if err := os.WriteFile(filepath.Join(origin, ".workline", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, origin, "init", "-q", "-b", "main")
	gitIn(t, origin, "add", ".")
	gitIn(t, origin, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "config")
	gitIn(t, dir, "clone", "-q", origin, repo)
	forgeFile := filepath.Join(dir, "forge.json")
	data, _ := enc.Marshal(st.forge)
	if err := os.WriteFile(forgeFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	calls = filepath.Join(dir, "gh-calls")
	writeExec(t, filepath.Join(bin, "workline"), `#!/bin/bash
args=(); for a in "$@"; do [ "$a" = github ] && a="fake:`+forgeFile+`"; args+=("$a"); done
[ "$1" = tick ] && [ "$2" != --help ] && args+=(--now `+loopNow+`)
exec "`+engineBin+`" "${args[@]}"
`)
	writeExec(t, filepath.Join(bin, "gh"), ghLogging(calls))
	want = tickJobs(t, repo, forgeFile, loopNow)
	if len(want) < st.jobs {
		t.Fatalf("%s: tick lists %d jobs, the state wants %d at least: %v", st.name, len(want), st.jobs, want)
	}
	return repo, bin, tmp, calls, want
}

// loggedItems: tick's items the beat logged after prefix, in order.
func loggedItems(t *testing.T, out, prefix string) []map[string]any {
	t.Helper()
	var got []map[string]any
	for _, line := range strings.Split(out, "\n") {
		js, ok := strings.CutPrefix(line, prefix)
		if !ok {
			continue
		}
		var it map[string]any
		if err := enc.Unmarshal([]byte(js), &it); err != nil {
			t.Fatalf("a line not in the format `%s<tick's JSON item>`: %q", prefix, line)
		}
		got = append(got, it)
	}
	return got
}

// A dry run dispatches nothing, and logs exactly what tick lists
// Given a fixed state on a fake forge and a fixed clock,
// When the loop's beat runs once, dispatching unset or false,
// Then it logs one `would dispatch` line per job `workline tick --json`
// prints, the same jobs in the same order, and calls no dispatch.
func TestLoopDryRunLogsExactlyWhatTickLists(t *testing.T) {
	for _, f := range loopFiles {
		beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
		for _, st := range loopStates() {
			for _, dispatch := range []string{"", "false"} {
				repo, bin, tmp, calls, _ := loopFixture(t, st)
				want := beatJobs(t, beat, repo)
				out := runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH="+dispatch)
				got := loggedItems(t, out, "would dispatch ")
				if !reflect.DeepEqual(got, want) && (len(got) > 0 || len(want) > 0) {
					t.Errorf("%s, %s: the dry run logs %v, tick lists %v", f, st.name, got, want)
				}
				if b, _ := os.ReadFile(filepath.Join(tmp, "output")); !strings.Contains(string(b), "handover=true") {
					t.Errorf("%s, %s: a beat ended by its time hands over to no successor", f, st.name)
				}
				if b, _ := os.ReadFile(calls); len(b) > 0 {
					t.Errorf("%s, %s, DISPATCH=%q: the dry run called gh: %s", f, st.name, dispatch, b)
				}
				if len(want) == 0 && !strings.Contains(out, ": nothing due") {
					t.Errorf("%s, %s: a beat with nothing due does not say so:\n%s", f, st.name, out)
				}
				for _, it := range want {
					if !strings.Contains(out, it["key"].(string)+" ×1") || !strings.Contains(out, "would have dispatched") {
						t.Errorf("%s, %s: the run's notice does not count %q:\n%s", f, st.name, it["key"], out)
					}
				}
			}
		}
	}
}

// dispatchOf: each job tick lists without --issues, the workflow the loop
// dispatches it in, its inputs, and the part of the workflow's run-name
// (or its name) that names a dispatched run as tick's key.
var dispatchOf = map[string]struct {
	file   string
	inputs map[string]string
	named  string
}{
	"reconcile": {"workline-develop.yml", map[string]string{"reconcile": "true"}, "inputs.reconcile == 'true' && 'workline develop reconcile'"},
	"backlog":   {"workline-gardening.yml", map[string]string{"job": "backlog"}, "format('workline gardening {0}', inputs.job)"},
	"nightly":   {"workline-gardening.yml", map[string]string{"job": "nightly"}, "format('workline gardening {0}', inputs.job)"},
	"docs":      {"workline-gardening.yml", map[string]string{"job": "docs"}, "format('workline gardening {0}', inputs.job)"},
	"merge":     {"workline-merge.yml", nil, "name: workline merge"},
	"sample":    {"workline-sample.yml", nil, "name: workline sample"},
	"seeds":     {"test.yml", map[string]string{"job": "seeds"}, "inputs.job == 'seeds') && 'workline test seeds'"},
}

// ghCall: the `gh workflow run` the loop sends for a job.
func ghCall(job string) string {
	d := dispatchOf[job]
	c := "workflow run " + d.file
	keys := make([]string, 0, len(d.inputs))
	for k := range d.inputs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		c += " -f " + k + "=" + d.inputs[k]
	}
	return c + " --ref main"
}

// ghCallOf: the `gh workflow run` the loop sends for one of tick's
// items: an issue's step, a round and an answer in their workflow, with
// their target (#2444); a timed job as ghCall.
func ghCallOf(it map[string]any) string {
	target, _ := it["target"].(string)
	switch it["job"] {
	case "develop":
		return "workflow run workline-develop.yml -f issue=" + strings.TrimPrefix(target, "#") + " --ref main"
	case "round":
		return "workflow run workline-develop.yml -f pull-request=" + strings.TrimPrefix(target, "!") + " --ref main"
	case "answer":
		branch, _ := it["branch"].(string)
		return "workflow run workline-answer.yml -f branch=" + branch + " --ref main"
	}
	return ghCall(it["job"].(string))
}

// beatJobs is what the beat's tick lists on the fixture's state: with
// --issues where the beat asks it (the template, #2444), each issue's
// step as its own job; else the reconcile.
func beatJobs(t *testing.T, beat loopStep, repo string) []map[string]any {
	t.Helper()
	forgeFile := filepath.Join(filepath.Dir(repo), "forge.json")
	if strings.Contains(beat.Run, "workline tick --forge github --issues --json") {
		return tickJobs(t, repo, forgeFile, loopNow, "--issues")
	}
	return tickJobs(t, repo, forgeFile, loopNow)
}

// The loop dispatches exactly what tick lists, once
// Given a fixed state on a fake forge, a fixed clock, and
// WORKLINE_LOOP_DISPATCH=true,
// When the loop's beat runs once, then once more at once,
// Then the first beat sends one `gh workflow run` per job tick lists, the
// same jobs in the same order, none for a job whose run is going, and
// logs each `dispatched`; the second sends none: each key is held while
// its run may not be listed yet.
func TestLoopDispatchesExactlyWhatTickLists(t *testing.T) {
	for _, f := range loopFiles {
		beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
		if beat.Env["HOLD_SECONDS"] == "" {
			t.Fatalf("%s: the beat sets no HOLD_SECONDS", f)
		}
		for _, st := range loopStates() {
			repo, bin, tmp, calls, _ := loopFixture(t, st)
			want := beatJobs(t, beat, repo)
			out := runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120")
			var wantCalls []string
			for _, it := range want {
				wantCalls = append(wantCalls, ghCallOf(it))
			}
			b, _ := os.ReadFile(calls)
			var gotCalls []string
			if c := strings.TrimSpace(string(b)); c != "" {
				gotCalls = strings.Split(c, "\n")
			}
			if !slices.Equal(gotCalls, wantCalls) {
				t.Errorf("%s, %s: the loop sent %q; tick lists %v, so %q", f, st.name, gotCalls, want, wantCalls)
			}
			if got := loggedItems(t, out, "dispatched "); !reflect.DeepEqual(got, want) && (len(got) > 0 || len(want) > 0) {
				t.Errorf("%s, %s: the loop logs %v dispatched, tick lists %v", f, st.name, got, want)
			}
			if strings.Contains(out, "would dispatch") {
				t.Errorf("%s, %s: dispatching on, the beat still logs a dry run:\n%s", f, st.name, out)
			}
			for _, it := range want {
				if !strings.Contains(out, "dispatched: ") || !strings.Contains(out, it["key"].(string)+" ×1") {
					t.Errorf("%s, %s: the run's notice does not count %q dispatched:\n%s", f, st.name, it["key"], out)
				}
			}
			// The same job, the beat after: held, not dispatched again.
			if err := os.Remove(calls); err != nil && len(want) > 0 {
				t.Fatal(err)
			}
			again := runBeatKeeping(t, beat.Run, repo, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120")
			if b, _ := os.ReadFile(calls); len(b) > 0 {
				t.Errorf("%s, %s: a job dispatched a beat before is dispatched again: %s", f, st.name, b)
			}
			if got := loggedItems(t, again, "held "); !reflect.DeepEqual(got, want) && (len(got) > 0 || len(want) > 0) {
				t.Errorf("%s, %s: the beat after holds %v, tick lists %v", f, st.name, got, want)
			}
		}
	}
}

// Each job tick lists starts in its workflow, under its key
// Given a tick that lists every timed job, and one the loop does not know,
// When the loop's beat runs with WORKLINE_LOOP_DISPATCH=true,
// Then each job is dispatched in its workflow with its inputs, the job
// it does not know is said and not dispatched; and each such workflow
// can be dispatched (workflow_dispatch, those inputs), its run named by
// tick's key.
func TestLoopDispatchesEachJobInItsWorkflow(t *testing.T) {
	var jobs []string
	for j := range dispatchOf {
		jobs = append(jobs, j)
	}
	slices.Sort(jobs)
	var items []string
	for _, j := range jobs {
		items = append(items, `{"job":"`+j+`","why":"due","key":"k-`+j+`"}`)
	}
	items = append(items, `{"job":"unheard","why":"due","key":"k-unheard"}`)
	for _, f := range loopFiles {
		beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
		dir := t.TempDir()
		bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
		for _, d := range []string{bin, tmp} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		calls := filepath.Join(dir, "gh-calls")
		writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho '["+strings.Join(items, ",")+"]'\n")
		writeExec(t, filepath.Join(bin, "gh"), ghLogging(calls))
		out := runBeat(t, beat.Run, dir, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120")
		var want []string
		for _, j := range jobs {
			want = append(want, ghCall(j))
		}
		b, _ := os.ReadFile(calls)
		if got := strings.Split(strings.TrimSpace(string(b)), "\n"); !slices.Equal(got, want) {
			t.Errorf("%s: the loop sent %q; want %q", f, got, want)
		}
		if !strings.Contains(out, "unheard: no workflow known to start it") || !strings.Contains(out, "k-unheard not dispatched") {
			t.Errorf("%s: a job the loop does not know is not said:\n%s", f, out)
		}
	}
	// Each workflow, in this repository and the template where it is one.
	for _, j := range jobs {
		d := dispatchOf[j]
		for _, dir := range []string{"../../.github/workflows", "../../defaults/ci/github"} {
			p := filepath.Join(dir, d.file)
			data, err := os.ReadFile(p)
			if os.IsNotExist(err) && strings.Contains(dir, "defaults") && d.file == "test.yml" {
				continue // a project's own tests: workline's seeds are its own
			} else if err != nil {
				t.Fatal(err)
			}
			var wf struct {
				On struct {
					Dispatch *struct {
						Inputs map[string]any `yaml:"inputs"`
					} `yaml:"workflow_dispatch"`
				} `yaml:"on"`
			}
			if err := yaml.Unmarshal(data, &wf); err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			wd := wf.On.Dispatch
			if !strings.Contains(string(data), "\n  workflow_dispatch:") {
				t.Errorf("%s: no workflow_dispatch; tick lists %s, the loop dispatches it there", p, j)
				continue
			}
			for in := range d.inputs {
				if _, ok := wd.Inputs[in]; wd == nil || !ok {
					t.Errorf("%s: workflow_dispatch has no input %q, which the loop passes for %s", p, in, j)
				}
			}
			if !strings.Contains(string(data), d.named) {
				t.Errorf("%s: its runs are not named %s's key (want %q in its run-name or name)", p, j, d.named)
			} else if strings.HasPrefix(d.named, "name: ") && strings.Contains(string(data), "\nrun-name:") {
				t.Errorf("%s: a run-name hides its name, %s's key", p, j)
			}
		}
	}
}

// A dispatch is held a beat and a minute at least, then let go
// Given a beat of 300 s, HOLD_SECONDS 120, and a job tick lists,
// When the job was dispatched 200 s before, then 400 s before,
// Then the first beat holds it: the hold is never under the beat + 60 s,
// or the beat after a dispatch would start it again; the second sends it
// again: a hold ends.
func TestLoopHoldsADispatchABeatAndAMinute(t *testing.T) {
	for _, f := range loopFiles {
		beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
		for _, c := range []struct {
			ago  int
			held bool
		}{{200, true}, {400, false}} {
			dir := t.TempDir()
			bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
			for _, d := range []string{bin, tmp} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			calls := filepath.Join(dir, "gh-calls")
			writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho '[{\"job\":\"merge\",\"why\":\"due\",\"key\":\"workline merge\"}]'\n")
			writeExec(t, filepath.Join(bin, "gh"), ghLogging(calls))
			at := time.Now().Unix() - int64(c.ago)
			if err := os.WriteFile(filepath.Join(tmp, "dispatched"), []byte(fmt.Sprintf("%d\tworkline merge\n", at)), 0o644); err != nil {
				t.Fatal(err)
			}
			out := runBeatKeeping(t, beat.Run, dir, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120", "BEAT_SECONDS=300")
			b, _ := os.ReadFile(calls)
			if sent := len(b) > 0; sent == c.held {
				t.Errorf("%s: dispatched %d s before, a beat of 300 s: sent %q, held %v; want held %v:\n%s", f, c.ago, b, !sent, c.held, out)
			}
		}
	}
}

// A dispatch that fails is said and tried again
// Given a job tick lists, and a `gh workflow run` that fails,
// When the beat runs, then the next beat with gh answering,
// Then the first says the key not dispatched and holds nothing; the
// next dispatches it.
func TestLoopTriesAFailedDispatchAgain(t *testing.T) {
	for _, f := range loopFiles {
		beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
		dir := t.TempDir()
		bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
		for _, d := range []string{bin, tmp} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		calls := filepath.Join(dir, "gh-calls")
		writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho '[{\"job\":\"merge\",\"why\":\"due\",\"key\":\"workline merge\"}]'\n")
		writeExec(t, filepath.Join(bin, "gh"), "#!/bin/bash\necho 'HTTP 502' >&2; exit 1\n")
		out := runBeat(t, beat.Run, dir, bin, tmp, "DISPATCH=true")
		if !strings.Contains(out, "workline merge not dispatched") || strings.Contains(out, "\ndispatched ") {
			t.Errorf("%s: a failed dispatch is not said, or said dispatched:\n%s", f, out)
		}
		writeExec(t, filepath.Join(bin, "gh"), ghLogging(calls))
		again := runBeatKeeping(t, beat.Run, dir, bin, tmp, "DISPATCH=true")
		if b, _ := os.ReadFile(calls); strings.TrimSpace(string(b)) != ghCall("merge") {
			t.Errorf("%s: the beat after a failed dispatch sent %q; want %q:\n%s", f, b, ghCall("merge"), again)
		}
	}
}

// A dispatched job that must not double waits for its own
// Given the gardening workflows (workline's and the template) and
// workline's test.yml,
// When they are read,
// Then a docs run and a backlog run each sit in one fixed concurrency
// group, cancelling none, and workline's seeds job in its own: a run the
// loop dispatches waits for the one going, never runs beside it.
func TestLoopDispatchedJobsWaitForTheirOwn(t *testing.T) {
	type conc struct {
		Group  string `yaml:"group"`
		Cancel bool   `yaml:"cancel-in-progress"`
	}
	for _, p := range []string{"../../.github/workflows/workline-gardening.yml", "../../defaults/ci/github/workline-gardening.yml"} {
		var wf struct {
			Concurrency conc `yaml:"concurrency"`
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(data, &wf); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		g := wf.Concurrency.Group
		if wf.Concurrency.Cancel || !strings.Contains(g, "'workline-gardening-docs'") || !strings.Contains(g, "'workline-gardening-backlog'") || strings.Contains(g, "run_id") {
			t.Errorf("%s: concurrency %+v; want a fixed group for the docs and one for the backlog, cancelling none", p, wf.Concurrency)
		}
	}
	var tw struct {
		Jobs map[string]struct {
			Concurrency conc `yaml:"concurrency"`
		} `yaml:"jobs"`
	}
	data, err := os.ReadFile("../../.github/workflows/test.yml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &tw); err != nil {
		t.Fatal(err)
	}
	if c := tw.Jobs["seeds"].Concurrency; c.Group == "" || strings.Contains(c.Group, "${{") || c.Cancel {
		t.Errorf("test.yml: the seeds job's concurrency %+v; want one fixed group, cancelling none", c)
	}
}

// A release with no tick skips
// Given a WORKLINE_VERSION with no tick (the line's pin before v0.79.0),
// When the loop's beat runs,
// Then it says so, exits 0, and starts no successor.
func TestLoopSkipsAReleaseWithNoTick(t *testing.T) {
	for _, f := range loopFiles {
		wf := readLoop(t, f)
		beat := loopStepNamed(t, wf, f, "The beat")
		dir := t.TempDir()
		bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
		for _, d := range []string{bin, tmp} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho 'workline: unknown command' >&2; exit 64\n")
		out := runBeat(t, beat.Run, dir, bin, tmp)
		if !strings.Contains(out, "has no tick") {
			t.Errorf("%s: a release with no tick is not said:\n%s", f, out)
		}
		if b, _ := os.ReadFile(filepath.Join(tmp, "output")); strings.Contains(string(b), "handover=true") {
			t.Errorf("%s: a release with no tick still hands over to a successor", f)
		}
	}
}

// A crash hands over to no successor
// Given a beat that fails (a wait that is not a number),
// When the loop's beat runs,
// Then the step fails and hands over to no successor: no chain of
// crashing runs; the hourly schedule restarts it.
func TestLoopCrashHandsOverToNoSuccessor(t *testing.T) {
	for _, f := range loopFiles {
		wf := readLoop(t, f)
		beat := loopStepNamed(t, wf, f, "The beat")
		dir := t.TempDir()
		bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
		for _, d := range []string{bin, tmp} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho '[]'\n")
		cmd := exec.Command("bash", "-e", "-c", beat.Run)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "RUNNER_TEMP="+tmp, "GITHUB_OUTPUT="+filepath.Join(tmp, "output"),
			"GIT_CONFIG_GLOBAL=/dev/null", "BRANCH=main", "LOOP_MINUTES=1", "BEAT_SECONDS=x", "WORKLINE_VERSION=v0.0.0")
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("%s: a beat whose wait fails still succeeds:\n%s", f, out)
		}
		if b, _ := os.ReadFile(filepath.Join(tmp, "output")); strings.Contains(string(b), "handover=true") {
			t.Errorf("%s: a crashed beat hands over to a successor", f)
		}
		next := loopStepNamed(t, wf, f, "The next loop")
		if next.If != "steps.beat.outputs.handover == 'true'" {
			t.Errorf("%s: the next loop's if is %q; want the beat's handover alone, so a crash or a cancel starts none", f, next.If)
		}
	}
}

// Tick failing beat after beat stops the loop
// Given a tick that fails on every beat,
// When the loop's beat runs,
// Then it stops after FAILS_MAX beats in a row, fails, and hands over to
// no successor: no endless loop of warnings.
func TestLoopStopsWhenTickKeepsFailing(t *testing.T) {
	for _, f := range loopFiles {
		wf := readLoop(t, f)
		beat := loopStepNamed(t, wf, f, "The beat")
		if beat.Env["FAILS_MAX"] == "" {
			t.Fatalf("%s: the beat sets no FAILS_MAX", f)
		}
		dir := t.TempDir()
		bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
		for _, d := range []string{bin, tmp} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\n[ \"$2\" = --help ] && exit 0\necho 'forge down' >&2; exit 1\n")
		cmd := exec.Command("bash", "-e", "-c", beat.Run)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "RUNNER_TEMP="+tmp, "GITHUB_OUTPUT="+filepath.Join(tmp, "output"),
			"GIT_CONFIG_GLOBAL=/dev/null", "BRANCH=main", "LOOP_MINUTES=60", "BEAT_SECONDS=0", "FAILS_MAX=3", "WORKLINE_VERSION=v0.0.0")
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "failed 3 beats in a row: the loop stops") {
			t.Errorf("%s: a tick failing beat after beat does not stop the loop (err %v):\n%s", f, err, out)
		}
		if b, _ := os.ReadFile(filepath.Join(tmp, "output")); strings.Contains(string(b), "handover=true") {
			t.Errorf("%s: a loop stopped by failures hands over to a successor", f)
		}
	}
}

// One loop at a time, handed over before 6 h
// Given the loop's workflow,
// When it is read,
// Then only a dispatch, a schedule and a workline: label (#2446) start
// it; its job is in one
// concurrency group that cancels none; it ends its beats before its
// timeout, under GitHub's 6 h, and dispatches its successor.
func TestLoopOneAtATimeHandedOverBeforeSixHours(t *testing.T) {
	for _, f := range loopFiles {
		wf := readLoop(t, f)
		var on []string
		for k := range wf.On {
			on = append(on, k)
		}
		slices.Sort(on)
		want := []string{"issues", "pull_request_target", "schedule", "workflow_dispatch"}
		if !slices.Equal(on, want) {
			t.Errorf("%s: started by %v; want %v only", f, on, want)
		}
		loop := wf.Jobs["loop"]
		if loop.Concurrency["group"] != "workline-loop" || loop.Concurrency["cancel-in-progress"] != false {
			t.Errorf("%s: the loop's concurrency is %v; want one group, cancelling none", f, loop.Concurrency)
		}
		if loop.Timeout <= 0 || loop.Timeout >= 360 {
			t.Errorf("%s: the loop's timeout-minutes is %d; want under GitHub's 360", f, loop.Timeout)
		}
		beat := loopStepNamed(t, wf, f, "The beat")
		var minutes int
		if err := yaml.Unmarshal([]byte(beat.Env["LOOP_MINUTES"]), &minutes); err != nil || minutes <= 0 || minutes+5 > loop.Timeout {
			t.Errorf("%s: LOOP_MINUTES %q; want its beats to end 5 minutes before the timeout, %d", f, beat.Env["LOOP_MINUTES"], loop.Timeout)
		}
		if loop.Permissions["actions"] != "write" || loop.Permissions["contents"] != "read" {
			t.Errorf("%s: the loop's permissions %v; want actions: write for its successor, contents read", f, loop.Permissions)
		}
		next := loopStepNamed(t, wf, f, "The next loop")
		if !strings.Contains(next.Run, "gh workflow run workline-loop.yml") ||
			!strings.Contains(next.Run, `after="$RUN"`) {
			t.Errorf("%s: the next loop does not dispatch the loop, handing over: %q", f, next.Run)
		}
		checkouts := 0
		for _, s := range loop.Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") {
				checkouts++
			}
		}
		if checkouts != 1 {
			t.Errorf("%s: %d checkouts in the loop; want one, kept between beats with its .git/workline", f, checkouts)
		}
	}
}

// tickJobs is what the engine's tick lists on that state.
func tickJobs(t *testing.T, repo, forgeFile, now string, more ...string) []map[string]any {
	t.Helper()
	cmd := exec.Command(engineBin, append([]string{"tick", "--forge", "fake:" + forgeFile, "--now", now, "--json"}, more...)...)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("workline tick: %v", err)
	}
	var items []map[string]any
	if err := enc.Unmarshal(out, &items); err != nil {
		t.Fatalf("workline tick --json: %v: %s", err, out)
	}
	return items
}

// runBeat runs the beat's script as GitHub does (bash -e), once: no
// minute left, no wait between beats; env adds to or overrides the
// runner's.
func runBeat(t *testing.T, script, dir, bin, tmp string, env ...string) string {
	t.Helper()
	cmd := exec.Command("bash", "-e", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "RUNNER_TEMP="+tmp,
		"GITHUB_OUTPUT="+filepath.Join(tmp, "output"),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "BRANCH=main", "DISPATCH=", "LOOP_MINUTES=0", "BEAT_SECONDS=0", "WORKLINE_VERSION=v0.0.0", "GH_TOKEN=x"), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the beat failed: %v\n%s", err, out)
	}
	return string(out)
}

// runBeatKeeping runs one more beat in the same job: what the beats
// before kept in RUNNER_TEMP is kept, as between two beats of one run.
func runBeatKeeping(t *testing.T, script, dir, bin, tmp string, env ...string) string {
	t.Helper()
	kept, err := os.ReadFile(filepath.Join(tmp, "dispatched"))
	if err != nil {
		t.Fatalf("the beat kept no dispatched list: %v", err)
	}
	// The script starts a job's list empty: a beat in the same job is
	// the loop's body run again, its list as the beat before left it.
	body := strings.Replace(script, `: > "$RUNNER_TEMP/dispatched"`, `cat "$RUNNER_TEMP/dispatched.kept" > "$RUNNER_TEMP/dispatched"`, 1)
	if body == script {
		t.Fatal("the beat no longer starts its dispatched list empty: this test runs it again as the next beat")
	}
	if err := os.WriteFile(filepath.Join(tmp, "dispatched.kept"), kept, 0o644); err != nil {
		t.Fatal(err)
	}
	return runBeat(t, body, dir, bin, tmp, env...)
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// The restart never fails a check
// Given a pull request's check whose loop restart cannot read the loop's
// runs, or whose dispatch is refused,
// When the check runs,
// Then the restart says so and its job stays green, the check's verdict
// untouched; and a fork's pull request, whose token cannot dispatch, skips it.
func TestLoopRestartNeverFailsTheCheck(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	for _, f := range []string{
		"../../defaults/ci/github/workline.yml",
		"../../defaults/ci/github/workline-bounds.yml",
		"../../defaults/ci/github/workline-warn.yml",
	} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Jobs map[string]struct {
				If          string            `yaml:"if"`
				Permissions map[string]string `yaml:"permissions"`
				Steps       []loopStep        `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		job, ok := wf.Jobs["loop"]
		if !ok || len(job.Steps) != 1 {
			t.Fatalf("%s: no job loop of one step restarting the loop", f)
		}
		if !reflect.DeepEqual(job.Permissions, map[string]string{"actions": "write"}) {
			t.Errorf("%s, job loop: permissions %v; want actions: write alone", f, job.Permissions)
		}
		if !strings.Contains(job.If, "github.event.pull_request.head.repo.full_name == github.repository") {
			t.Errorf("%s, job loop: runs on a fork's pull request, whose token cannot dispatch: if %q", f, job.If)
		}
		for _, c := range []struct{ name, gh, want string }{
			{"runs unread", "#!/bin/bash\necho 'HTTP 404' >&2; exit 1\n", "not read"},
			{"dispatch refused", "#!/bin/bash\n[ \"$1 $2\" = 'workflow run' ] && { echo 'HTTP 403' >&2; exit 1; }\necho ''\n", "could not be started"},
		} {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			writeExec(t, filepath.Join(bin, "gh"), c.gh)
			cmd := exec.Command("bash", "-e", "-c", job.Steps[0].Run)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "REPO=o/r", "BRANCH=main", "GH_TOKEN=tok")
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), c.want) {
				t.Errorf("%s, %s: the restart failed the job or said nothing (err %v):\n%s", f, c.name, err, out)
			}
		}
	}
}

// Restarts started together leave exactly one loop
// Given several loop runs started in the same minute with no loop alive
// (the restarts of several pull request checks, the schedule), each seen
// by the others queued or in progress,
// When each run's alive job looks for a loop,
// Then exactly one of them, the oldest, starts the loop: never two, never
// none; a run newer than a live loop, or than one about to start, ends; a
// loop's successor always starts.
func TestLoopRestartsTogetherLeaveExactlyOne(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	f := "../../defaults/ci/github/workline-loop.yml"
	wf := readLoop(t, f)
	var alive loopStep
	for _, s := range wf.Jobs["alive"].Steps {
		if s.ID == "alive" {
			alive = s
		}
	}
	if alive.Run == "" {
		t.Fatalf("%s: no step alive in the job alive", f)
	}
	// gh api answers the runs of the status asked, filtered by its --jq.
	gh := `#!/bin/bash
[ -n "$GH_FAIL" ] && { echo 'HTTP 502' >&2; exit 1; }
[ "$1" = api ] || exit 1
status=${2##*status=}; status=${status%%&*}
jq -r --arg s "$status" '{workflow_runs: [.[] | select(.status == $s)]}' "$RUNS" | jq -r "$4"
`
	starts := func(t *testing.T, runs string, run int, after string, env ...string) bool {
		t.Helper()
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeExec(t, filepath.Join(bin, "gh"), gh)
		if err := os.WriteFile(filepath.Join(dir, "runs.json"), []byte(runs), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "output")
		cmd := exec.Command("bash", "-e", "-c", alive.Run)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_OUTPUT="+out, "RUNS="+filepath.Join(dir, "runs.json"),
			"REPO=o/r", "GH_TOKEN=tok", fmt.Sprintf("RUN=%d", run), "AFTER="+after)
		cmd.Env = append(cmd.Env, env...)
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("the alive step failed: %v\n%s", err, o)
		}
		b, _ := os.ReadFile(out)
		return strings.Contains(string(b), "start=true")
	}
	for _, c := range []struct {
		name string
		runs string
		want map[int]bool
	}{
		{"three restarts together, none alive",
			`[{"id":101,"status":"in_progress"},{"id":102,"status":"in_progress"},{"id":103,"status":"in_progress"}]`,
			map[int]bool{101: true, 102: false, 103: false}},
		{"the oldest still queued",
			`[{"id":101,"status":"queued"},{"id":102,"status":"in_progress"}]`,
			map[int]bool{101: true, 102: false}},
		{"a loop alive",
			`[{"id":50,"status":"in_progress"},{"id":101,"status":"in_progress"},{"id":102,"status":"in_progress"}]`,
			map[int]bool{101: false, 102: false}},
		{"a successor waiting in the group",
			`[{"id":60,"status":"pending"},{"id":101,"status":"in_progress"}]`,
			map[int]bool{101: false}},
	} {
		for run, want := range c.want {
			if got := starts(t, c.runs, run, ""); got != want {
				t.Errorf("%s, run %d: start %v; want %v", c.name, run, got, want)
			}
		}
	}
	if !starts(t, `[{"id":50,"status":"in_progress"},{"id":101,"status":"in_progress"}]`, 101, "50") {
		t.Errorf("a loop's successor did not start")
	}
	if !starts(t, `[]`, 101, "", "GH_FAIL=1") {
		t.Errorf("the loop's runs unread: the run did not start; want it started, the group keeping one")
	}
}

// ghLogging is a gh that logs each call in calls, but the job token's
// rate_limit, which the beat reads each beat at no cost (#2460): no
// dispatch.
func ghLogging(calls string) string {
	return "#!/bin/bash\ncase \"$*\" in \"api rate_limit\"*) exit 0 ;; esac\necho \"$*\" >> \"" + calls + "\"\n"
}

// The back-off follows the beat
// Given a step whose run ended 200 s ago with its issue's state unchanged,
// When the tick runs under a beat of 300 s (WORKLINE_LOOP_BEAT_SECONDS),
// or the loop's beat runs with that beat,
// Then the step is backed off, still within its beat; under a beat of
// 120 s, past it, it is listed and started; unset, the beat is 180 s,
// and it is listed (#2444).
func TestLoopBackOffFollowsTheBeat(t *testing.T) {
	beat := loopStepNamed(t, readLoop(t, aloneLoop), aloneLoop, "The beat")
	for _, c := range []struct {
		name, beat string
		listed     bool
	}{
		{"a beat of 300 s", "300", false},
		{"a beat of 120 s", "120", true},
		{"no beat set: 180 s", "", true},
	} {
		repo, bin, tmp, calls, _ := loopFixture(t, loopState{name: c.name, forge: map[string]any{
			"issues": []map[string]any{{"id": 1, "title": "Item", "body": "x", "labels": []string{"workline:ready"},
				"labeled": map[string]string{"workline:ready": "2026-11-15T19:00:00Z"}}},
			"runs": []map[string]any{{"name": "workline develop #1", "workflow": "workline-develop.yml", "status": "completed",
				"success": true, "started": "2026-11-15T19:20:00Z", "updated": "2026-11-15T19:26:40Z"}},
		}})
		cmd := exec.Command(filepath.Join(bin, "workline"), "tick", "--forge", "github", "--issues", "--json")
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "WORKLINE_LOOP_BEAT_SECONDS="+c.beat)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: workline tick --issues: %v", c.name, err)
		}
		if listed := strings.Contains(string(out), `"target":"#1"`); listed != c.listed {
			t.Errorf("%s: tick listed #1 %v; want %v: %s", c.name, listed, c.listed, out)
		}
		if c.beat == "" {
			continue
		}
		runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120", "BEAT_SECONDS="+c.beat)
		started := slices.ContainsFunc(callLines(calls), func(l string) bool {
			wf, inputs, _, ok := startOf(l)
			return ok && wf == "workline-develop.yml" && slices.Equal(inputs, []string{"issue=1"})
		})
		if started != c.listed {
			t.Errorf("%s: the loop's beat started #1 %v; want %v (calls %q)", c.name, started, c.listed, callLines(calls))
		}
	}
}
