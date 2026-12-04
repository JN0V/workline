package reviewer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/kit/verdict"
)

// workflowYAML is a YAML file of n lines once the change is made. With
// replaced == 0 the change inserts one line in the middle (the file
// before is n-1 lines). With replaced > 0 the file is n lines before and
// after, and the change rewrites `replaced` lines from the 101st: the
// change then removes as many lines as it adds.
func workflowYAML(n, replaced int, edited bool) string {
	var b strings.Builder
	b.WriteString("jobs:\n")
	lines := n - 2
	if replaced > 0 {
		lines = n - 1
	}
	for i := 1; i <= lines; i++ {
		word := "step"
		if edited && replaced > 0 && i > 100 && i <= 100+replaced {
			word = "changed"
		}
		fmt.Fprintf(&b, "  key-%04d: echo %s-%04d\n", i, word, i)
		if edited && replaced == 0 && i == n/2 {
			b.WriteString("  key-edited: echo edited-step\n")
		}
	}
	return b.String()
}

// askOnWorkflows runs the lens input of a change to each YAML file given
// (name: its lines once changed; replaced as workflowYAML says), with the
// given code-lines-max, and returns the input the first lens part is
// given and the input-cut findings said.
func askOnWorkflows(t *testing.T, codeLinesMax int, sizes map[string]int, replaced int) (string, []verdict.Finding) {
	t.Helper()
	t.Setenv("WORKLINE_ROLE", "reviewer")
	t.Setenv("WORKLINE_ROLES_DIR", t.TempDir())
	repo := gitRepo(t, map[string]string{"README.md": "x\n"})
	run, commit := gitSteps(t, repo)
	for name, n := range sizes {
		commit(name, workflowYAML(n, replaced, false))
	}
	base := run("rev-parse", "HEAD")
	var head string
	for name, n := range sizes {
		head = commit(name, workflowYAML(n, replaced, true))
	}
	lensDir := filepath.Join(repo, ".workline", "roles", "reviewer", "lenses")
	if err := os.MkdirAll(lensDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lensDir, "correctness.md"), []byte("Look for defects.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := changedFiles(repo, base, head)
	if err != nil || len(files) != len(sizes) {
		t.Fatalf("changed files: %v, %v", files, err)
	}
	runDir := t.TempDir()
	s := Settings{CodeLinesMax: codeLinesMax, PartsMax: 2}
	st := &state{Head: head, From: base, Base: base, Lenses: []string{"correctness"}}
	why, err := ask(runDir, repo, s, st, files)
	if err != nil || why != "" {
		t.Fatalf("ask: %q, %v", why, err)
	}
	task, err := os.ReadFile(filepath.Join(runDir, "in", "parts", "1-correctness", "task.md"))
	if err != nil {
		t.Fatal(err)
	}
	var cuts []verdict.Finding
	for _, f := range st.Advisories {
		if f.Rule == verdict.CutRule {
			cuts = append(cuts, f)
		}
	}
	return string(task), cuts
}

// A workflow whole: Given a pull request that changes a 690-line workflow
// file (and one of 709 lines, the size of the develop workflow) and
// rewrites 80 of its lines, When the reviewer reads it with the
// code-lines-max this repository's .workline/config.yaml sets, Then each
// lens gets the file whole, and no input-cut finding is shown: the file
// is under the limit, whatever the lines the change removes.
func TestWorkflowOf690LinesIsGivenWhole(t *testing.T) {
	text, err := os.ReadFile("../../../.workline/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Roles struct {
			Reviewer struct {
				Settings struct {
					CodeLinesMax int `yaml:"code-lines-max"`
				} `yaml:"settings"`
			} `yaml:"reviewer"`
		} `yaml:"roles"`
	}
	if err := yaml.Unmarshal(text, &cfg); err != nil {
		t.Fatal(err)
	}
	limit := cfg.Roles.Reviewer.Settings.CodeLinesMax
	if limit < 709 {
		t.Fatalf("roles.reviewer.settings.code-lines-max of .workline/config.yaml = %d, want at least 709, the develop workflow's lines", limit)
	}
	for _, n := range []int{690, 709} {
		task, cuts := askOnWorkflows(t, limit, map[string]int{"workline-develop.yml": n}, 80)
		for _, line := range []string{"key-0001: echo step-0001", "key-0101: echo changed-0101", "key-0101: echo step-0101", fmt.Sprintf("key-%04d: echo step-%04d", n-1, n-1)} {
			if !strings.Contains(task, line) {
				t.Errorf("a %d-line workflow with 80 lines rewritten is not whole in the input: %q missing", n, line)
			}
		}
		if len(cuts) != 0 {
			t.Errorf("an input-cut finding is shown for a %d-line file under %d: %+v", n, limit, cuts)
		}
	}
}

// Too big still said: Given changed files over the limit, When the
// reviewer reads them, Then input-cut is still shown, naming the files
// and the limit; a file of exactly the limit is whole, one line more is
// cut.
func TestFilesOverTheLimitStillSayInputCut(t *testing.T) {
	task, cuts := askOnWorkflows(t, 750, map[string]int{"big-one.yml": 800, "big-two.yml": 800}, 0)
	if len(cuts) != 1 {
		t.Fatalf("want one input-cut finding, got %+v", cuts)
	}
	for _, want := range []string{"big-one.yml", "big-two.yml", "750"} {
		if !strings.Contains(cuts[0].Message, want) {
			t.Errorf("the input-cut finding does not name %q: %q", want, cuts[0].Message)
		}
	}
	if strings.Contains(task, "key-0001: echo step-0001") {
		t.Errorf("a file past the limit is given whole")
	}

	task, cuts = askOnWorkflows(t, 750, map[string]int{"exact.yml": 750}, 0)
	if len(cuts) != 0 || !strings.Contains(task, "key-0001: echo step-0001") || !strings.Contains(task, "key-0748: echo step-0748") {
		t.Errorf("a file of exactly 750 lines is not given whole, or says input-cut: %+v", cuts)
	}

	task, cuts = askOnWorkflows(t, 750, map[string]int{"one-over.yml": 751}, 0)
	if len(cuts) != 1 || !strings.Contains(cuts[0].Message, "one-over.yml") || !strings.Contains(cuts[0].Message, "750") {
		t.Fatalf("a file of 751 lines under 750 does not say input-cut naming it and the limit: %+v", cuts)
	}
	if strings.Contains(task, "key-0001: echo step-0001") {
		t.Errorf("a file of 751 lines is given whole under 750")
	}
}

// Other projects unchanged: Given a project with the role's default,
// When its reviewer runs, Then it reads as today: the role's shipped
// code-lines-max is 600, and a 690-line file is given by its hunks, with
// input-cut said naming 600.
func TestRoleDefaultCodeLinesMaxReadsAsToday(t *testing.T) {
	text, err := os.ReadFile("../role.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var role struct {
		Settings struct {
			CodeLinesMax int `yaml:"code-lines-max"`
		} `yaml:"settings"`
	}
	if err := yaml.Unmarshal(text, &role); err != nil {
		t.Fatal(err)
	}
	limit := role.Settings.CodeLinesMax
	if limit != 600 {
		t.Fatalf("the role's default code-lines-max in role.yaml = %d, want 600", limit)
	}
	task, cuts := askOnWorkflows(t, limit, map[string]int{"workline-develop.yml": 690}, 0)
	if strings.Contains(task, "key-0001: echo step-0001") {
		t.Errorf("a 690-line file is given whole under the default of 600")
	}
	if !strings.Contains(task, "edited-step") {
		t.Errorf("the change's hunk is missing from the input")
	}
	if len(cuts) != 1 || !strings.Contains(cuts[0].Message, "workline-develop.yml") || !strings.Contains(cuts[0].Message, "600") {
		t.Errorf("input-cut not said as today: %+v", cuts)
	}
}
