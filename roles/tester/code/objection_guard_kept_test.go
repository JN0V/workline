package tester

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
)

// Guards in an answer:
// Given a guard frozen green on the base, in a file of its own, and a
// test frozen red in another,
// When an answer rewrites the guard's file,
// Then the guard stays one with nothing declared, alone or beside a new
// file, and is refused once an entry gives it to a scenario not kept as
// today, or once another changed a frozen file.
func TestAnswerKeepsAFrozenGuard(t *testing.T) {
	const guardFile, redFile = "t/guard_test.sh", "t/red_test.sh"
	cases := map[string]struct {
		more  []intent.Intention
		spoil bool // another's commit changes a frozen file
		green string
	}{
		"nothing said":                  {},
		"its scenario, no reason":       {more: []intent.Intention{{Kind: CoversKind, Value: map[string]any{"scenario": "Kept", "tests": []any{"guard"}}}}},
		"a new red file beside":         {more: []intent.Intention{{Kind: "patch", Value: map[string]any{"file": "t/more_test.sh", "content": "red\n"}}}},
		"a new green file beside":       {more: []intent.Intention{{Kind: "patch", Value: map[string]any{"file": "t/more_test.sh", "content": "ok\n"}}}, green: "t.more"},
		"given to a scenario to prove":  {more: []intent.Intention{{Kind: CoversKind, Value: map[string]any{"scenario": "New", "tests": []any{"guard"}}}}, green: "t.guard"},
		"a frozen file another changed": {spoil: true, green: "t.guard"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			t.Setenv("WORKLINE_AI", "none")
			t.Setenv("WORKLINE_JUDGED", "")
			repo, run := gitRepo(t, map[string]string{"README.md": "t\n"})
			commit := func(files map[string]string) {
				for f, text := range files {
					if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, f)), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(repo, f), []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				run(repo, "add", "-A")
				run(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "tests")
			}
			commit(map[string]string{"t/old_test.sh": "ok\n", ".workline/config.yaml": "routing: {events: {merge-request: []}}\n"})
			base := run(repo, "rev-parse", "HEAD")
			commit(map[string]string{guardFile: "ok\n", redFile: "red\n"})
			a := answer{Mode: modeAgent, Issue: 3, Thread: "t1", File: guardFile, Kind: "over-specified", Record: draftRecord{Issue: 3, Base: base,
				Files:     map[string]string{guardFile: run(repo, "rev-parse", "HEAD:"+guardFile), redFile: run(repo, "rev-parse", "HEAD:"+redFile)},
				Tests:     []string{"t.guard", "t.red"},
				Scenarios: []worktext.Scenario{{Name: "Kept"}, {Name: "New"}},
				Covers:    map[string][]string{"Kept": {"t.guard"}, "New": {"t.red"}}}}
			if c.spoil {
				commit(map[string]string{redFile: "ok\n"})
			}
			// Each t/<name>_test.sh a test, red when it says so.
			s := Settings{Report: "junit.xml", Paths: []string{"**/*_test.sh"}, Command: `{ echo '<testsuite name="t">'; for f in t/*_test.sh; do n=$(basename $f _test.sh); ` +
				`if grep -q red $f; then echo "<testcase classname=\"t\" name=\"$n\"><failure message=\"$n\"/></testcase>"; else echo "<testcase classname=\"t\" name=\"$n\"/>"; fi; done; echo '</testsuite>'; } > {report}`}
			runDir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
				t.Fatal(err)
			}
			intents := append([]intent.Intention{{Kind: "patch", Value: map[string]any{"file": guardFile, "content": "ok, reworded\n"}}, {Kind: "note", Value: "reworded"}}, c.more...)
			if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
				t.Fatal(err)
			}
			judgeAnswer(runDir, repo, a, s)
			v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			var green []string
			for _, f := range v.Findings {
				if f.Rule == "test-green-on-base" {
					green = append(green, f.Where)
				}
			}
			if got := strings.Join(green, " "); got != c.green || (v.Status == verdict.Pass) != (c.green == "") {
				t.Errorf("status %s, green on the base %q, want %q: %s %v", v.Status, got, c.green, v.Summary, v.Findings)
			}
		})
	}
}
