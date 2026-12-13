package tester

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

func TestParseObjection(t *testing.T) {
	o, missing := parseObjection("workline:objection\n- **test:** `TestTwoByThree`\n- Scenario: Two by three\n- kind: Wrong interface\n- why: mul takes a list,\nnot two numbers.")
	if len(missing) > 0 || o.Test != "TestTwoByThree" || o.Scenario != "Two by three" || kindOf(o.Kind) != "interface" || o.Why != "mul takes a list,\nnot two numbers." {
		t.Fatalf("%+v, missing %v", o, missing)
	}
	// Free-form: no field is required, the words are the why.
	if _, missing = parseObjection("workline:objection\ntest: x\nwhy: too strict"); len(missing) > 0 {
		t.Fatalf("missing %v", missing)
	}
	if o := freeForm("workline:objection\nThis test checks a word, not the limit."); o.Why != "This test checks a word, not the limit." || len(o.missing()) > 0 {
		t.Fatalf("free form %+v", o)
	}
	if o := freeForm("workline:objection\n"); !slices.Equal(o.missing(), []string{"why"}) {
		t.Fatalf("an empty objection is answered: %+v", o)
	}
	if o, _ := parseObjection("workline:objection\nwhy: use the `validate`"); o.Why != "use the `validate`" {
		t.Fatalf("why %q", o.Why)
	}
	if o, _ := parseObjection("workline:objection\nscenario: **Two** by **three**"); o.Scenario != "**Two** by **three**" {
		t.Fatalf("scenario %q", o.Scenario)
	}
	for in, want := range map[string]string{"the need itself": "need", "need": "need", "`Need`": "need", "not needed": "", "a need, partly": "", "over-specified": "over-specified", "too much": ""} {
		if k := kindOf(in); k != want {
			t.Errorf("kind of %q: %q, want %q", in, k, want)
		}
	}
}

// The answer's task gives each scenario's declared tests, and how a
// rewrite that renames them says so: a covers entry.
func TestAnswerTaskGivesDeclaredTests(t *testing.T) {
	runDir, repo := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "test_console.py"), []byte("def test_old(): pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := answer{Issue: 3, File: "test_console.py", Kind: "over-specified", Scenario: worktext.Scenario{Name: "Restart", Text: "Given …"},
		Record: draftRecord{Covers: map[string][]string{"Restart": {"tests.test_old"}, "Enabled console": {"tests.test_old"}}}}
	if code := writeAnswerTask(runDir, repo, a, forge.Thread{}, &forge.Issue{Title: "Console"}, Settings{}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	data, err := os.ReadFile(filepath.Join(runDir, "in", "task.md"))
	if err != nil {
		t.Fatal(err)
	}
	task := string(data)
	for _, want := range []string{"- **Enabled console:** `tests.test_old`", "- **Restart:** `tests.test_old`", "- covers: {scenario: <its name>"} {
		if !strings.Contains(task, want) {
			t.Errorf("the task lacks %q:\n%s", want, task)
		}
	}
	if strings.Contains(task, "names the scenario") {
		t.Errorf("the task still asks the test to name its scenario:\n%s", task)
	}
}

// A fixture is read by the frozen tests in its folder or above it that
// name it, by its path from the test's folder or its base name; a test
// in another folder, or one not naming it, does not read it (#2484).
func TestFixtureReaders(t *testing.T) {
	repo := t.TempDir()
	files := map[string]string{
		"calc/read_test.sh":        "cat testdata/in.txt\n",
		"calc/base_test.sh":        "load in.txt\n",
		"calc/other_test.sh":       "cat other.txt\n",
		"calc/sub/deep_test.sh":    "cat testdata/in.txt\n",
		"misc/far_test.sh":         "cat calc/testdata/in.txt\n",
		"root_test.sh":             "cat calc/testdata/in.txt\n",
		"calc/testdata/in.txt":     "2 3\n",
		"calc/testdata/helper.txt": "testdata/in.txt\n",
	}
	r := draftRecord{Files: map[string]string{}}
	for name, text := range files {
		full := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		r.Files[name] = "" // no blob: the checkout's file is read
	}
	defs := Settings{Paths: []string{"**/*_test.sh"}}.Tests()
	got := fixtureReaders(repo, r, "calc/testdata/in.txt", defs)
	if want := []string{"calc/base_test.sh", "calc/read_test.sh", "root_test.sh"}; !slices.Equal(got, want) {
		t.Fatalf("readers %v, want %v", got, want)
	}
	if got := fixtureReaders(repo, r, "calc/testdata/none.txt", defs); len(got) != 0 {
		t.Fatalf("a fixture no test names is read by %v", got)
	}
}
