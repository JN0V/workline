package tester

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/intent"
	"github.com/JN0V/workline/internal/kit/verdict"
	"github.com/JN0V/workline/internal/work"
)

// guardedRepo is a repository whose CODEOWNERS lists .github/ and
// docs/policy/, holding a workflow there, a policy page, a library with
// `add` and its one passing test, and no routed gate. Git's global
// config is pointed at the null device.
func guardedRepo(t *testing.T) (repo, base string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("WORKLINE_EVENT", "")
	t.Setenv("WORKLINE_JUDGED", "")
	t.Setenv("WORKLINE_AI", "none")
	repo, git := gitRepo(t, map[string]string{
		"lib.sh":     "add() { echo $(($1 + $2)); }\n",
		"CODEOWNERS": ".github/ @owner\ndocs/policy/ @owner\n",
	})
	for name, body := range map[string]string{
		"app/test_old.sh":          ". ./lib.sh\n[ \"$(add 1 1)\" = 2 ]\n",
		".github/workflows/ci.yml": "name: ci\njobs:\n  test:\n    runs-on: ubuntu-latest\n",
		"docs/policy/rules.md":     "# Rules\n\nA person decides.\n",
		".workline/config.yaml":    "routing: {events: {merge-request: []}}\n",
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
	git(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "base: a library, its test and a workflow")
	return repo, git(repo, "rev-parse", "HEAD")
}

// guardedPost runs the tester's post on an issue adding mul, whose Scope
// is scope, the agent's one test, app/test_mul.sh, being test.
func guardedPost(t *testing.T, scope, test string) (code int, runDir string) {
	t.Helper()
	repo, base := guardedRepo(t)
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
	body := "## Need\n\nMultiply.\n\n## Validation\n\n- **Multiply two numbers:** Given 2 and 3, When mul is called, Then it gives 6.\n\n## Scope\n\n" + scope + "\n"
	issue := task{Issue: 7, Title: "Multiply", Base: base, Text: "Multiply\n" + body, Scenarios: []work.Scenario{
		{Name: "Multiply two numbers", Text: "Given 2 and 3, When mul is called, Then it gives 6."},
	}}
	data, err := json.Marshal(issue)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", taskFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	intents := []intent.Intention{
		{Kind: "patch", Value: map[string]any{"file": "app/test_mul.sh", "content": test}},
		{Kind: "covers", Value: map[string]any{"scenario": "Multiply two numbers", "tests": []any{"app.test_mul"}}},
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		t.Fatal(err)
	}
	return Post(runDir, repo), runDir
}

// The test reads the workflow, then checks mul last, so it is red on the
// base by mul and by nothing else.
const guardedReadingTest = "grep -q jobs .github/workflows/ci.yml\n. ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n"

// A test that reads no guarded file at all.
const guardedNotReadingTest = ". ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n"

// Guarded files named
// Given a repository whose CODEOWNERS lists `.github/` (and a folder
// beyond the CI files, `docs/policy/`), When the tester is given an
// issue, Then its task lists the files the builder may not change,
// holding `.github/workflows/` and what CODEOWNERS lists.
func TestTaskNamesTheFilesTheBuilderMayNotChange(t *testing.T) {
	repo, _ := guardedRepo(t)
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	settings, err := json.Marshal(map[string]any{
		"test-command": `echo '<testsuite name="app"><testcase classname="app" name="t"/></testsuite>' > {report}`,
		"test-report":  "junit.xml", "test-paths": []string{"**/test_*.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "settings.json"), settings, 0o644); err != nil {
		t.Fatal(err)
	}
	body := "## Need\n\nMultiply.\n\n## Validation\n\n- **Multiply two numbers:** Given 2 and 3, When mul is called, Then it gives 6.\n\n## Scope\n\n- `lib.sh`: a `mul` function beside `add`.\n"
	data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{ID: 5, Title: "Multiply", Body: body,
		Labels: []string{"workline:needs-tests"}, Comments: []forge.FakeComment{}}}})
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(state, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_TARGET", "issue:5")
	t.Setenv("WORKLINE_FORGE", "fake:"+state)
	t.Setenv("WORKLINE_OPEN_MERGE_REQUESTS", "1")
	if code := Pre(runDir, repo); code != 0 {
		said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
		t.Fatalf("Pre = %d, want 0; its verdict:\n%s", code, said)
	}
	text, err := os.ReadFile(filepath.Join(runDir, "in", "task.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), ".github/workflows/") {
		t.Errorf("the task lists no guarded file, `.github/workflows/` among them:\n%s", text)
	}
	if !strings.Contains(string(text), "docs/policy/") {
		t.Errorf("the task lists no file CODEOWNERS lists beyond the CI files, `docs/policy/` among them:\n%s", text)
	}
}

// Test on a guarded file refused
// Given an issue's Scope that asks a guarded file to change, and the
// tester writes a test that reads that file, When its Draft is proven,
// Then the Draft is sent back, naming the file and telling the tester to
// test the shipped copy the builder may change; no Draft is opened. A
// test that does not read that file is kept all the same.
func TestTestReadingAGuardedFileTheScopeChangesIsRefused(t *testing.T) {
	scope := "- `lib.sh`: a `mul` function beside `add`.\n- `.github/workflows/ci.yml`: change it to run the multiplication test."
	_, runDir := guardedPost(t, scope, guardedReadingTest)
	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil {
		t.Fatalf("no verdict: %v", err)
	}
	if v.Status != verdict.Block {
		t.Errorf("status = %s %q, want %s: a test reading a guarded file the change edits is sent back", v.Status, v.Summary, verdict.Block)
	}
	var said []string
	for _, f := range v.Findings {
		said = append(said, strings.ToLower(f.Where+" "+f.Message))
	}
	all := strings.Join(said, "\n")
	if !strings.Contains(all, ".github/workflows/ci.yml") {
		t.Errorf("the refusal does not name the file .github/workflows/ci.yml: %+v", v.Findings)
	}
	if !strings.Contains(all, "shipped copy") {
		t.Errorf("the refusal does not tell the tester to test the shipped copy the builder may change: %+v", v.Findings)
	}
	if _, err := os.Stat(filepath.Join(runDir, "out", "merge-request.yaml")); err == nil {
		t.Error("a Draft opened, its test reading a guarded file the change edits")
	}

	// The Scope asks the same file to change, but the test never reads it.
	code, runDir := guardedPost(t, scope, guardedNotReadingTest)
	said2, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
	if code != 0 {
		t.Fatalf("Post = %d, want 0: a test not reading the guarded file is kept; its verdict:\n%s", code, said2)
	}
	if v2, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml")); err == nil {
		for _, f := range v2.Findings {
			if strings.Contains(f.Where+" "+f.Message, ".github/workflows/ci.yml") {
				t.Errorf("a finding names the guarded file the test never reads: %+v", f)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(runDir, "out", "merge-request.yaml")); err != nil {
		t.Errorf("no Draft opened for a test that does not read the guarded file: %v", err)
	}
}

// Guard reads stay
// Given a test that only reads a guarded file the change does not need
// to edit (the Scope only mentions it, in any words), When its Draft is
// proven, Then it is kept: the Draft is opened, no finding naming the
// file.
func TestTestOnlyReadingAGuardedFileIsKept(t *testing.T) {
	for _, mention := range []string{
		"- Read: `.github/workflows/ci.yml`, where the tests run.",
		"- the tests run in `.github/workflows/ci.yml`.",
		"- `.github/workflows/ci.yml` is where CI runs the tests.",
		"- `.github/workflows/ci.yml`",
	} {
		code, runDir := guardedPost(t, "- `lib.sh`: a `mul` function beside `add`.\n"+mention, guardedReadingTest)
		said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
		if code != 0 {
			t.Errorf("Scope %q: Post = %d, want 0: a test only reading a guarded file is kept; its verdict:\n%s", mention, code, said)
			continue
		}
		if strings.Contains(string(said), ".github/workflows/ci.yml") {
			t.Errorf("Scope %q: the verdict names the guarded file the test only reads:\n%s", mention, said)
		}
		if _, err := os.Stat(filepath.Join(runDir, "out", "merge-request.yaml")); err != nil {
			t.Errorf("Scope %q: no Draft opened for a test that only reads a guarded file: %v", mention, err)
		}
	}
}
