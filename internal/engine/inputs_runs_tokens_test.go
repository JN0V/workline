package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/clock"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/role"
)

// keepRun keeps in a runs folder a run of role that started at start and
// spent fresh fresh tokens (none: it called no agent), and returns its id.
// Its call also read 500,000 tokens from cache, so that fresh tokens, the
// input and the output, and the whole input are told apart. With folder,
// the run's folder is kept; without, only its record in tally.jsonl, as
// after its folder was dropped.
func keepRun(t *testing.T, base string, start time.Time, roleName string, fresh int, folder bool) string {
	t.Helper()
	id := start.UTC().Format("20060102T150405.000000000") + "-" + roleName
	const cached, out = 500000, 10000
	in := fresh - out + cached
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if !folder {
		tally := RunTally{Run: id, Role: roleName}
		if fresh > 0 {
			tally = RunTally{Run: id, Role: roleName, Calls: 1, Fresh: fresh, TokensIn: in, TokensCached: cached, TokensOut: out}
		}
		if err := appendTally(base, tally); err != nil {
			t.Fatal(err)
		}
		return id
	}
	dir := filepath.Join(base, id)
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "out", "run.yaml"), []byte("role: "+roleName+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fresh > 0 {
		call := fmt.Sprintf(`{"agent":"claude","tokens-in":%d,"tokens-cached":%d,"tokens-out":%d,"seconds":30}`+"\n", in, cached, out)
		if err := os.WriteFile(filepath.Join(dir, "out", "calls.jsonl"), []byte(call), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// lineOf is the line of text holding word.
func lineOf(text, word string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, word) {
			return l
		}
	}
	return ""
}

// showsTokens says whether line shows exactly n tokens (a figure such as
// 1,120,000 is not 120,000).
func showsTokens(line, n string) bool {
	return regexp.MustCompile(`(^|[^\d,.])` + regexp.QuoteMeta(n) + ` tokens`).MatchString(line)
}

// Tokens shown
// Given a run whose agent calls spent 120,000 fresh tokens in the last 7 days,
// When a role declaring `runs` runs,
// Then its task shows that run with 120,000 tokens.
func TestInputsRunsShowTokens(t *testing.T) {
	now := clock.Now()
	stamp := func(start time.Time, d time.Duration) string { return start.Add(d).UTC().Format(time.RFC3339) }
	a, b, c := now.Add(-48*time.Hour), now.Add(-24*time.Hour), now.Add(-12*time.Hour)
	run := func(name string, start time.Time) forge.Run {
		return forge.Run{Name: name, Workflow: "ci.yml", Status: "completed", Success: true,
			Started: stamp(start, 0), Updated: stamp(start, 10*time.Minute)}
	}
	env, _ := lineInputsEnv(t, forge.FakeState{Runs: []forge.Run{run("tokrun-a", a), run("tokrun-b", b), run("tokrun-c", c)}})
	base := t.TempDir()
	t.Setenv(forge.RunsDirEnv, base)
	keepRun(t, base, a.Add(time.Minute), "reviewer", 120000, true)
	keepRun(t, base, b.Add(time.Minute), "reviewer", 30000, true)
	// Its folder dropped: its tally only.
	keepRun(t, base, c.Add(time.Minute), "reviewer", 120000, false)
	// A folder of no run listed.
	keepRun(t, base, now.Add(-72*time.Hour), "reviewer", 45000, true)

	out, _, err := readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	for name, want := range map[string]string{"tokrun-a": "120,000", "tokrun-b": "30,000", "tokrun-c": "120,000"} {
		line := lineOf(out, name)
		if line == "" {
			t.Errorf("the task lacks the run %s: %q", name, out)
			continue
		}
		if !showsTokens(line, want) {
			t.Errorf("the line of %s does not show its %s tokens: %q", name, want, line)
		}
		for _, other := range []string{"120,000", "30,000"} {
			if other != want && showsTokens(line, other) {
				t.Errorf("the line of %s shows %s tokens, another run's: %q", name, other, line)
			}
		}
	}
	if strings.Contains(out, "45,000") {
		t.Errorf("the task shows the tokens of a folder that is no run listed: %q", out)
	}
}

// None recorded
// Given a run that called no agent, or whose record is not reachable,
// When the role runs,
// Then its task says the tokens are not known, never 0.
func TestInputsRunsNoTokensRecorded(t *testing.T) {
	now := clock.Now()
	started := now.Add(-48 * time.Hour)
	stamp := func(d time.Duration) string { return started.Add(d).UTC().Format(time.RFC3339) }
	state := forge.FakeState{Runs: []forge.Run{
		{Name: "okrun-spent", Workflow: "ci.yml", Status: "completed", Success: true, Started: stamp(0), Updated: stamp(10 * time.Minute)},
		{Name: "quietrun-noagent", Workflow: "ci.yml", Status: "completed", Success: true, Started: stamp(3 * time.Hour), Updated: stamp(3*time.Hour + 10*time.Minute)},
		{Name: "lostrun-norecord", Workflow: "ci.yml", Status: "completed", Success: true, Started: stamp(6 * time.Hour), Updated: stamp(6*time.Hour + 10*time.Minute)},
	}}
	zero := regexp.MustCompile(`(^|[^\d,.])0 tokens`)
	unknown := func(label, out string, names ...string) {
		t.Helper()
		for _, name := range names {
			line := lineOf(out, name)
			if line == "" {
				t.Errorf("%s: the task lacks the run %s: %q", label, name, out)
				continue
			}
			if !strings.Contains(line, "not known") {
				t.Errorf("%s: the line of %s does not say its tokens are not known: %q", label, name, line)
			}
			if zero.MatchString(line) {
				t.Errorf("%s: the line of %s says 0 tokens: %q", label, name, line)
			}
		}
	}

	// A run that spent tokens, one that called no agent, one with no folder.
	env, _ := lineInputsEnv(t, state)
	base := t.TempDir()
	t.Setenv(forge.RunsDirEnv, base)
	keepRun(t, base, started.Add(time.Minute), "reviewer", 120000, true)
	keepRun(t, base, started.Add(3*time.Hour+time.Minute), "reviewer", 0, true)
	out, _, err := readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	unknown("a run with no call, a run with no record", out, "quietrun-noagent", "lostrun-norecord")
	if line := lineOf(out, "okrun-spent"); !showsTokens(line, "120,000") || strings.Contains(line, "not known") {
		t.Errorf("the run that spent 120,000 tokens is shown as %q", line)
	}

	// No record reachable at all: a runs folder that is not there.
	t.Setenv(forge.RunsDirEnv, filepath.Join(t.TempDir(), "absent"))
	out, _, err = readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err != nil {
		t.Fatalf("readInputs, no records: %v", err)
	}
	unknown("no record reachable", out, "okrun-spent", "quietrun-noagent", "lostrun-norecord")
}

// On a person's machine
// Given the line run on a person's PC with no forge,
// When a role declaring `runs` runs there,
// Then it reads the runs and their tokens from that machine's records.
func TestInputsRunsOnAPersonsMachine(t *testing.T) {
	env, _ := lineInputsEnv(t, forge.FakeState{})
	repo := strings.TrimPrefix(env[0], "WORKLINE_REPO=")
	// No forge.
	env = env[:1]
	t.Setenv(forge.RunsDirEnv, "")
	base := RunsDir(repo)
	now := clock.Now()
	folder := keepRun(t, base, now.Add(-24*time.Hour), "reviewer", 120000, true)
	// Its folder dropped: its tally only.
	dropped := keepRun(t, base, now.Add(-48*time.Hour), "reviewer", 30000, false)
	// Past the 7 days.
	old := keepRun(t, base, now.Add(-10*24*time.Hour), "reviewer", 45000, true)

	out, _, err := readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err != nil {
		t.Fatalf("readInputs with no forge: %v", err)
	}
	for id, want := range map[string]string{folder: "120,000", dropped: "30,000"} {
		line := lineOf(out, id)
		if line == "" {
			t.Errorf("the task lacks the run %s of this machine's records: %q", id, out)
			continue
		}
		if !showsTokens(line, want) {
			t.Errorf("the line of %s does not show its %s tokens: %q", id, want, line)
		}
	}
	if strings.Contains(out, old) || strings.Contains(out, "45,000") {
		t.Errorf("the task shows a run older than 7 days (%s): %q", old, out)
	}
}
