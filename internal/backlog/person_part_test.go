package backlog

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/work"
)

// personPartFixture is a repository holding code, CI files and a
// CODEOWNERS giving the catch-all to @ann and docs/ to @lead, and a fake
// forge with issue #7, opened by ann, with the body and labels given.
func personPartFixture(t *testing.T, body string, labels ...string) (*forge.Fake, string) {
	t.Helper()
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for name, text := range map[string]string{
		"export.go":                    "package export\n",
		"util.go":                      "package export\n",
		"notes.txt":                    "notes\n",
		"docs/guide.md":                "# guide\n",
		".workline/config.yaml":        "roles: {}\n",
		".gitlab-ci.yml":               "stages: [test]\n",
		".github/actions/x/action.yml": "name: x\n",
		".github/workflows/ci.yml":     "name: ci\n",
		"CODEOWNERS":                   "* @ann\n/docs/ @lead\n",
	} {
		p := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=T", "-c", "user.email=t@x.invalid", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, c...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	item := forge.FakeItem{ID: 7, Author: "ann", Insider: true, Title: "Export keeps its last row", Body: body, Labels: labels}
	data, _ := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{item}})
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &forge.Fake{Path: path}, repo
}

// splitOfTwo is a split of issue #7 into two parts, the first on codePath,
// the second on otherPath, titled as given.
func splitOfTwo(codePath, otherPath, otherTitle string) Proposal {
	return Proposal{Do: "split", Issue: 7, Why: "the Scope holds a part only a person changes", Into: []Child{
		{Title: "Keep the last row", Need: "The export keeps its last row.", Validation: "- **Last row:** Given three rows, When exported, Then three are written.", Scope: "`" + codePath + "`", Sources: []string{codePath}},
		{Title: otherTitle, Need: "The other part is changed.", Validation: "- **Changed:** Given a push, When it runs, Then the other part works.", Scope: "`" + otherPath + "`", Sources: []string{otherPath}},
	}}
}

// Split said
// Given an issue whose Scope asks a change to a CI workflow and to code,
// or to another path only a person changes (`.workline`, an action,
// `.gitlab-ci.yml`, a path CODEOWNERS gives to an owner but the catch-all),
// When the product owner proposes its split into the code part and a
// `For a person: …` part, though `split` is off by default and no person
// asked it,
// Then the split is done, not held back; and a retitle `For a person: …`
// is not done on an issue whose Scope asks code too.
func TestSplitOfAPersonsPartIsDone(t *testing.T) {
	cfg := Config{
		Level:        Normal,
		Wait:         DefaultWait,
		MovedPercent: 100,
		Acts:         map[string]Setting{"split": {Mode: Off, Max: 2}, "rename": {Mode: Act}}, // the role's default for split
		Scope:        []int{7},
	}
	bodyOf := func(a, b string) string {
		return "## Need\n\nThe export keeps its last row, and the other part is changed.\n\n---\n\n## Scope\n\nChange `" + a + "`, and `" + b + "`.\n"
	}
	for _, c := range []struct {
		name, code, other, title string
	}{
		{"a CI workflow", "export.go", ".github/workflows/ci.yml", "For a person: run the tests in the CI workflow"},
		{"the settings", "export.go", ".workline/config.yaml", "For a person: change the settings"},
		{"a GitLab pipeline", "export.go", ".gitlab-ci.yml", "For a person: change the pipeline"},
		{"an action", "export.go", ".github/actions/x/action.yml", "For a person: change the action"},
		{"a path an owner has", "export.go", "docs/guide.md", "For a person: change the guide"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, repo := personPartFixture(t, bodyOf(c.code, c.other))
			plan, err := Decide(f, repo, role, cfg, map[int]Proposal{0: splitOfTwo(c.code, c.other, c.title)}, []int{7}, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			done := false
			for _, d := range plan.Decisions {
				if d.Act.Do == "split" && d.Mode == Act {
					done = true
				}
			}
			if !done {
				t.Errorf("the split of %s is not done: %+v %+v", c.name, plan.Decisions, plan.Findings)
			}
		})
	}
	t.Run("a retitle with code in the Scope", func(t *testing.T) {
		f, repo := personPartFixture(t, bodyOf("export.go", ".github/workflows/ci.yml"))
		rename := Proposal{Do: "rename", Issue: 7, Title: "For a person: run the tests in the CI workflow", Why: "only a person changes a workflow"}
		plan, err := Decide(f, repo, role, cfg, map[int]Proposal{0: rename}, []int{7}, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range plan.Decisions {
			if d.Act.Do == "rename" && d.Mode == Act {
				t.Errorf("an issue whose Scope asks code too is retitled `For a person:`: %+v", d)
			}
		}
	})
}

// Mention only
// Given an issue whose Scope names a CI workflow as context, not a change,
// When the product owner refines it and proposes it ready,
// Then it is readied as usual: no split, no retitle.
func TestScopeNamingAWorkflowAsContextIsReadied(t *testing.T) {
	need, valid, verif, scope := work.Name(work.Need), work.Name(work.Validation), work.Name(work.Verification), work.Name(work.Scope)
	body := "## " + need + "\n\nRows are lost on export.\n\n---\n\n## " + valid +
		"\n\n- **Every row:** Given a table, When it is exported, Then every row is written.\n\n## " + verif +
		"\n\nA test exports three rows.\n\n## " + scope +
		"\n\nChange `export.go`. The workflow `.github/workflows/ci.yml` runs the tests: named as context, not changed."
	f, repo := personPartFixture(t, body, LabelToRefine)
	cfg := Config{
		Level:        Normal,
		Wait:         DefaultWait,
		MovedPercent: 100,
		Acts:         map[string]Setting{"ready": {Mode: Act}, "split": {Mode: Off, Max: 2}, "rename": {Mode: Act}},
		Scope:        []int{7},
	}
	ready := Proposal{Do: "ready", Issue: 7, Why: "the spec is complete"}
	plan, err := Decide(f, repo, role, cfg, map[int]Proposal{0: ready}, []int{7}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	readied := false
	for _, d := range plan.Decisions {
		switch {
		case d.Act.Do == "ready" && d.Mode == Act:
			readied = true
		case (d.Act.Do == "split" || d.Act.Do == "rename") && (d.Mode == Act || d.Mode == Propose):
			t.Errorf("a workflow named as context only, yet %s is planned: %+v", d.Act.Do, d)
		}
	}
	if !readied {
		t.Fatalf("an issue naming a workflow as context is not readied as usual: %+v %+v", plan.Decisions, plan.Findings)
	}
}
