package tester

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/intent"
	"github.com/JN0V/workline/internal/kit/verdict"
	"github.com/JN0V/workline/internal/work"
)

// shippedPost runs the tester's post on the case of #2430: a repository
// whose CODEOWNERS lists .github/, its own workflow and the copy it
// ships in defaults/, both with a heartbeat step; an issue whose Scope
// asks both to drop it; the agent's one test being test.
func shippedPost(t *testing.T, test string) (code int, runDir string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("WORKLINE_EVENT", "")
	t.Setenv("WORKLINE_JUDGED", "")
	t.Setenv("WORKLINE_AI", "none")
	repo, git := gitRepo(t, map[string]string{"CODEOWNERS": ".github/ @owner\n"})
	loop := "name: loop\njobs:\n  heartbeat:\n    runs-on: ubuntu-latest\n  loop:\n    runs-on: ubuntu-latest\n"
	for name, body := range map[string]string{
		"app/test_old.sh":                      "true\n",
		".github/workflows/workline-loop.yml":  loop,
		"defaults/ci/github/workline-loop.yml": loop,
		".workline/config.yaml":                "routing: {events: {merge-request: []}}\n",
	} {
		p := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(repo, "add", ".")
	git(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "base: a workflow and its shipped copy")
	base := git(repo, "rev-parse", "HEAD")
	runDir = t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	settings, err := json.Marshal(map[string]any{"test-command": gradleLike("1"), "test-report": "junit.xml", "test-paths": []string{"**/test_*.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "settings.json"), settings, 0o644); err != nil {
		t.Fatal(err)
	}
	body := "## Need\n\nNo heartbeat.\n\n## Validation\n\n- **No heartbeat:** Given the loop's workflow, When it is installed, Then it holds no heartbeat job.\n\n" +
		"## Scope\n\n- `defaults/ci/github/workline-loop.yml` and `.github/workflows/workline-loop.yml`: drop the heartbeat job.\n"
	data, err := json.Marshal(task{Issue: 8, Title: "No heartbeat", Base: base, Text: "No heartbeat\n" + body, Scenarios: []work.Scenario{
		{Name: "No heartbeat", Text: "Given the loop's workflow, When it is installed, Then it holds no heartbeat job."}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", taskFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{
		{Kind: "patch", Value: map[string]any{"file": "app/test_loop.sh", "content": test}},
		{Kind: "covers", Value: map[string]any{"scenario": "No heartbeat", "tests": []any{"app.test_loop"}}},
	}); err != nil {
		t.Fatal(err)
	}
	return Post(runDir, repo), runDir
}

// The test of #2430 read the .github/workflows copy, which only a person
// changes: sent back, naming the file, told to test the shipped copy. The
// same test on the shipped copy is kept.
func TestTestOnTheGuardedWorkflowCopyIsSentBack(t *testing.T) {
	_, runDir := shippedPost(t, "! grep -q heartbeat .github/workflows/workline-loop.yml\n")
	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != verdict.Block || !v.Again || len(v.Findings) != 1 || v.Findings[0].Rule != guardedRead ||
		!strings.Contains(v.Findings[0].Message, "`.github/workflows/workline-loop.yml`") || !strings.Contains(v.Findings[0].Message, "shipped copy") {
		t.Errorf("verdict = %+v; want it sent back, naming .github/workflows/workline-loop.yml and the shipped copy", v)
	}
	if _, err := os.Stat(filepath.Join(runDir, "out", "merge-request.yaml")); err == nil {
		t.Error("a Draft opened on a test of the guarded copy")
	}

	code, runDir := shippedPost(t, "! grep -q heartbeat defaults/ci/github/workline-loop.yml\n")
	said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
	if code != 0 || strings.Contains(string(said), guardedRead) {
		t.Errorf("Post = %d, want 0 for a test of the shipped copy; its verdict:\n%s", code, said)
	}
}

// The tester's instruction says a test reads no guarded file the change
// edits, and tests the shipped copy instead.
func TestInstructionSaysGuardedFiles(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"guarded file the change edits", "shipped copy the\n  builder may change"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the tester's instruction does not say %q", want)
		}
	}
}
