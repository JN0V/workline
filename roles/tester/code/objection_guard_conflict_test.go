package tester

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// A guard and a red test through a conflict:
// Given a guard frozen green on the base and a test frozen red there,
// When the base moves, conflicts in the frozen file and makes the red test
// pass, and the tester puts both sides together,
// Then the answer is taken, and at the next rewrite the guard is still a
// guard, the test once red is not one: green on the base, it is refused.
func TestARedTestTheBaseTurnsGreenIsNoGuard(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("WORKLINE_AI", "none")
	t.Setenv("WORKLINE_JUDGED", "")
	const file = "t/own_test.sh"
	repo, run := gitRepo(t, map[string]string{"README.md": "t\n"})
	commit := func(files map[string]string) string {
		t.Helper()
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
		return run(repo, "rev-parse", "HEAD")
	}
	branch := run(repo, "rev-parse", "--abbrev-ref", "HEAD")
	base := commit(map[string]string{file: "old ok\n", "code": "ok\n", ".workline/config.yaml": "routing: {events: {merge-request: []}}\n"})
	run(repo, "checkout", "-q", "-b", "workline/tester/issue-3")
	commit(map[string]string{file: "old ok\nguard ok\nred mul\nmore pow\n"})
	run(repo, "checkout", "-q", branch)
	commit(map[string]string{file: "old ok\ntheirs ok\n", "code": "ok\nmul\n"}) // the red test passes here, the other not
	run(repo, "checkout", "-q", "workline/tester/issue-3")

	// Each line `<name> <needs>` of a test file a test, green when `code`
	// holds what it needs.
	s := Settings{Report: "junit.xml", Paths: []string{"**/*_test.sh"}, Command: `{ echo '<testsuite name="t">'; while read n w; do ` +
		`if grep -qx "$w" code; then echo "<testcase classname=\"t\" name=\"$n\"/>"; else echo "<testcase classname=\"t\" name=\"$n\"><failure message=\"$n\"/></testcase>"; fi; done < t/own_test.sh; echo '</testsuite>'; } > {report}`}
	answered := func(a answer, content string) (*verdict.Verdict, string) {
		t.Helper()
		runDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{
			{Kind: "patch", Value: map[string]any{"file": file, "content": content}}, {Kind: "note", Value: "both kept"}}); err != nil {
			t.Fatal(err)
		}
		judgeAnswer(runDir, repo, a, s)
		v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		said, err := os.ReadFile(filepath.Join(runDir, "out", "intentions.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		return v, string(said)
	}
	a := answer{Mode: modeAgent, Issue: 3, Thread: "t1", File: file, Kind: "conflict", Record: draftRecord{Issue: 3, Base: base,
		Files:     map[string]string{file: run(repo, "rev-parse", "HEAD:"+file)},
		Tests:     []string{"t.guard", "t.more", "t.red"},
		Scenarios: []worktext.Scenario{{Name: "Kept"}, {Name: "New"}, {Name: "More"}},
		Covers:    map[string][]string{"Kept": {"t.guard"}, "New": {"t.red"}, "More": {"t.more"}}}}
	if err := a.withMain(&forge.Local{Repo: repo}, repo, branch); err != nil {
		t.Fatal(err)
	}
	both := "old ok\ntheirs ok\nguard ok\nred mul\nmore pow\n"
	v, said := answered(a, both)
	if v.Status != verdict.Pass {
		t.Fatalf("both sides together: %s, %s %v; want pass", v.Status, v.Summary, v.Findings)
	}
	found := regexp.MustCompile(`workline:tester-record (\{.*\}) -->`).FindStringSubmatch(said)
	if found == nil {
		t.Fatalf("no record in the answer:\n%s", said)
	}
	var r draftRecord
	if err := json.Unmarshal([]byte(found[1]), &r); err != nil {
		t.Fatal(err)
	}
	if r.Base != a.Main || !slices.Equal(r.Reds, []string{"t.more", "t.red"}) {
		t.Fatalf("the record: base %s, reds %v; want %s and the two tests once red", r.Base, r.Reds, a.Main)
	}

	run(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "merge", "-q", "--no-commit", "-s", "ours", branch)
	commit(map[string]string{file: both, "code": "ok\nmul\n"})
	if r.Files[file] != run(repo, "rev-parse", "HEAD:"+file) {
		t.Fatalf("the merge pushed is not the one recorded")
	}
	next := answer{Mode: modeAgent, Issue: 3, Thread: "t2", File: file, Kind: "over-specified", Record: r}
	v, _ = answered(next, both+"extra pow\n")
	var green, guards []string
	for _, f := range v.Findings {
		switch f.Rule {
		case "test-green-on-base":
			green = append(green, f.Where)
		case "guard-frozen":
			guards = append(guards, f.Where)
		}
	}
	if v.Status == verdict.Pass || strings.Join(green, " ") != "t.red" || strings.Join(guards, " ") != "t.guard" {
		t.Errorf("the next rewrite: %s, green on the base %v, guards %v; want refused on t.red alone, t.guard the guard: %s %v", v.Status, green, guards, v.Summary, v.Findings)
	}
}
