package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/runner/role"
)

// Every role's output contract says how to write code and quotes so that
// they read (#138), and an answer asked for again repeats it.
func TestPromptAsksForBlockScalars(t *testing.T) {
	dir, run := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Review."), 0o644)
	os.MkdirAll(filepath.Join(run, "in"), 0o755)
	os.MkdirAll(filepath.Join(run, "out"), 0o755)
	os.WriteFile(filepath.Join(run, "in", "task.md"), []byte("The change."), 0o644)
	req := Request{RunDir: run, Repo: t.TempDir(), Role: &role.Role{Name: "reviewer", Dir: dir, Intentions: []string{"finding"}}}
	system, _, err := Prompt(req)
	if err != nil || !strings.Contains(system, BlockScalars) {
		t.Errorf("the output contract does not ask for block scalars: %v\n%s", err, system)
	}
}

// A kind of task's own instruction is read in place of the role's, and
// the output contract lists only the intentions it answers with (#878).
func TestPromptOfAKindOfTask(t *testing.T) {
	dir, run := t.TempDir(), t.TempDir()
	for _, err := range []error{
		os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Read every issue in full."), 0o644),
		os.MkdirAll(filepath.Join(dir, "tasks"), 0o755),
		os.WriteFile(filepath.Join(dir, "tasks", "kind.md"), []byte("Give each issue its kind."), 0o644),
		os.MkdirAll(filepath.Join(run, "in"), 0o755),
		os.MkdirAll(filepath.Join(run, "out"), 0o755),
		os.WriteFile(filepath.Join(run, "in", "task.md"), []byte("#1 A title"), 0o644),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	r := &role.Role{Name: "product-owner", Dir: dir, Intentions: []string{"kind", "note", "close"},
		InstructionFacet: "tasks/kind.md", TaskIntentions: []string{"kind", "note"}}
	system, _, err := Prompt(Request{RunDir: run, Repo: t.TempDir(), Role: r.Asked()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(system, "Give each issue its kind.") || strings.Contains(system, "in full") {
		t.Errorf("the kind task's instruction is not the one read:\n%s", system)
	}
	if !strings.Contains(system, "- kind: {") || strings.Contains(system, "- close: {") {
		t.Errorf("the contract lists other intentions than the task's:\n%s", system)
	}
}

// A kind of task's own rules end its message in place of the role's
// policy.md (#3027), a refused answer's re-ask included; a kind naming
// none ends on the role's; one naming a facet that is not there stops.
func TestPromptOfAKindOfTaskEndsOnItsOwnRules(t *testing.T) {
	dir, run := t.TempDir(), t.TempDir()
	for _, err := range []error{
		os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Find what a spec leaves out."), 0o644),
		os.WriteFile(filepath.Join(dir, "policy.md"), []byte("A lens answers findings only."), 0o644),
		os.MkdirAll(filepath.Join(dir, "tasks"), 0o755),
		os.WriteFile(filepath.Join(dir, "tasks", "read.md"), []byte("Read the change."), 0o644),
		os.WriteFile(filepath.Join(dir, "tasks", "read-policy.md"), []byte("Your answer is one note."), 0o644),
		os.MkdirAll(filepath.Join(run, "in"), 0o755),
		os.MkdirAll(filepath.Join(run, "out"), 0o755),
		os.WriteFile(filepath.Join(run, "in", "task.md"), []byte("The change."), 0o644),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	ask := func(r *role.Role) string {
		t.Helper()
		system, user, err := Prompt(Request{RunDir: run, Repo: t.TempDir(), Role: r})
		if err != nil {
			t.Fatal(err)
		}
		return system + user
	}
	reader := &role.Role{Name: "reviewer", Dir: dir, Intentions: []string{"note"},
		InstructionFacet: "tasks/read.md", PolicyFacet: "tasks/read-policy.md"}
	if p := ask(reader); !strings.HasSuffix(p, "# Rules\n\nYour answer is one note.") || strings.Contains(p, "lens") {
		t.Errorf("the task does not end on its own rules alone:\n%s", p)
	}
	if err := os.WriteFile(filepath.Join(run, "out", "feedback.md"), []byte("Refused: no note."), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := ask(reader); !strings.HasSuffix(p, "# Rules\n\nYour answer is one note.") || strings.Contains(p, "lens") {
		t.Errorf("asked again, the task does not end on its own rules alone:\n%s", p)
	}
	lens := &role.Role{Name: "reviewer", Dir: dir, Intentions: []string{"finding"}}
	if p := ask(lens); !strings.HasSuffix(p, "# Rules\n\nA lens answers findings only.") {
		t.Errorf("the role's call does not end on policy.md:\n%s", p)
	}
	reader.PolicyFacet = "tasks/gone-policy.md"
	if _, _, err := Prompt(Request{RunDir: run, Repo: t.TempDir(), Role: reader}); err == nil || !strings.Contains(err.Error(), "tasks/gone-policy.md") {
		t.Errorf("a task's rules not there: %v, want the run stopped, naming them", err)
	}
}

// An intention the engine applies but the agent is never shown the shape
// of is one no agent proposes: the product owner's refine went unproposed
// on DomoticsCore for that.
func TestEveryIntentionHasItsShape(t *testing.T) {
	for kind := range intent.Catalogue {
		if contracts[kind] == "" && !engineOnly[kind] {
			t.Errorf("%s: no shape in the output contract (contracts, prompt.go)", kind)
		}
	}
}

// A role's budget stops a prompt really over it (#235): estimated at four
// characters a token, a reviewer's call of 96.6k tokens passed a budget of
// 40000 as 29k. Code over the budget at the measured ratio is refused;
// prose within it is not.
func TestPromptBudgetCountsCodeAtTheMeasuredRatio(t *testing.T) {
	ask := func(task string) error {
		dir, run := t.TempDir(), t.TempDir()
		os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Review."), 0o644)
		os.MkdirAll(filepath.Join(run, "in"), 0o755)
		os.MkdirAll(filepath.Join(run, "out"), 0o755)
		os.WriteFile(filepath.Join(run, "in", "task.md"), []byte(task), 0o644)
		r := &role.Role{Name: "reviewer", Dir: dir, Intentions: []string{"note"}}
		r.Context.Budget = 4000
		_, _, err := Prompt(Request{RunDir: run, Repo: t.TempDir(), Role: r})
		return err
	}
	// About 5,000 characters of Go: 1,250 tokens at four a token, 4,800 measured.
	code := strings.Repeat("\tif n, err := f(x[i]); err != nil {\n\t\treturn 0, err\n\t}\n", 90)
	err := ask(code)
	if err == nil || !strings.Contains(err.Error(), "over the role's budget of 4000") || !strings.Contains(err.Error(), TokensRatio) {
		t.Errorf("code over the budget at the measured ratio is not refused, or not said: %v", err)
	}
	prose := strings.Repeat("The reviewer reads the change and the files it touches. ", 35)
	if err := ask(prose); err != nil {
		t.Errorf("prose within the budget is refused: %v", err)
	}
	if got := Tokens(117000); got < 96000 || got > 97200 {
		t.Errorf("a lens's call of 117k characters (96.6k tokens reported, #147) is estimated at %d", got)
	}
}

// A person's facets are read from the folder their config.yaml is read
// from, then from ~/.config/workline, where they were read before (#104):
// on macOS, Go's config folder is ~/Library/Application Support.
func TestFacetDirs(t *testing.T) {
	defer func(c, h func() (string, error)) { userConfigDir, userHomeDir = c, h }(userConfigDir, userHomeDir)
	req := Request{Repo: "/work/repo", Role: &role.Role{Name: "committer", Dir: "/roles/committer"}}
	for _, c := range []struct {
		name, cfg, home string
		want            []string
	}{
		{"macOS", "/Users/me/Library/Application Support", "/Users/me", []string{"/work/repo/.workline/roles/committer",
			"/Users/me/Library/Application Support/workline/roles/committer", "/Users/me/.config/workline/roles/committer", "/roles/committer"}},
		{"Linux, searched once", "/home/me/.config", "/home/me", []string{"/work/repo/.workline/roles/committer",
			"/home/me/.config/workline/roles/committer", "/roles/committer"}},
	} {
		userConfigDir = func() (string, error) { return c.cfg, nil }
		userHomeDir = func() (string, error) { return c.home, nil }
		if got := facetDirs(req); strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: facets looked for in\n%s\nwant\n%s", c.name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

// The config folder's facet is used before the one in ~/.config, and one
// only in ~/.config is still found.
func TestFacetFromTheConfigFolderFirst(t *testing.T) {
	defer func(c, h func() (string, error)) { userConfigDir, userHomeDir = c, h }(userConfigDir, userHomeDir)
	cfg, home, own := t.TempDir(), t.TempDir(), t.TempDir()
	userConfigDir = func() (string, error) { return cfg, nil }
	userHomeDir = func() (string, error) { return home, nil }
	write := func(dir, name, text string) {
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
	}
	write(filepath.Join(cfg, "workline", "roles", "committer"), "policy.md", "from the config folder")
	write(filepath.Join(home, ".config", "workline", "roles", "committer"), "policy.md", "from ~/.config")
	write(filepath.Join(home, ".config", "workline", "roles", "committer"), "persona.md", "only in ~/.config")
	write(own, "policy.md", "the role's own")
	req := Request{Repo: t.TempDir(), Role: &role.Role{Name: "committer", Dir: own}}
	if got, _ := facet(req, "policy.md"); got != "from the config folder" {
		t.Errorf("policy.md read %q, want the config folder's", got)
	}
	if got, _ := facet(req, "persona.md"); got != "only in ~/.config" {
		t.Errorf("persona.md read %q, want the one in ~/.config", got)
	}
}

// A shared skill is given after the task when the run's pre names it and
// the role declares it; a project's copy wins over the shipped one; one
// the role does not declare is refused.
func TestPromptLoadsTheSkillsThePreNames(t *testing.T) {
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	ask := func(declared []string, project string) (string, error) {
		dir, run, repo := t.TempDir(), t.TempDir(), t.TempDir()
		must(os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Answer."), 0o644))
		must(os.MkdirAll(filepath.Join(run, "in"), 0o755))
		must(os.MkdirAll(filepath.Join(run, "out"), 0o755))
		must(os.WriteFile(filepath.Join(run, "in", "task.md"), []byte("The thread."), 0o644))
		must(os.WriteFile(filepath.Join(run, "in", SkillsFile), []byte("five-whys\n"), 0o644))
		if project != "" {
			must(os.MkdirAll(filepath.Join(repo, ".workline", "skills", "five-whys"), 0o755))
			must(os.WriteFile(filepath.Join(repo, ".workline", "skills", "five-whys", "SKILL.md"), []byte(project), 0o644))
		}
		r := &role.Role{Name: "tester", Dir: dir, Intentions: []string{"note"}}
		r.Context.Skills = declared
		_, user, err := Prompt(Request{RunDir: run, Repo: repo, Role: r})
		return user, err
	}
	user, err := ask([]string{"five-whys"}, "")
	if err != nil || !strings.Contains(user, "# Skill: five-whys") || !strings.Contains(user, "Root cause:") || strings.Contains(user, "description:") {
		t.Errorf("the shipped skill, its body only, is not given: %v\n%s", err, user)
	}
	if strings.Index(user, "# Skill") < strings.Index(user, "# Task") {
		t.Error("the skill comes before the task")
	}
	if user, _ := ask([]string{"five-whys"}, "---\nname: five-whys\ndescription: ours\n---\nOur own whys."); !strings.Contains(user, "Our own whys.") {
		t.Errorf("the project's copy is not the one given:\n%s", user)
	}
	if _, err := ask(nil, ""); err == nil || !strings.Contains(err.Error(), "context.skills") {
		t.Errorf("a skill the role does not declare is not refused: %v", err)
	}
}

// What every call of a role shares, persona, knowledge, instruction and
// output contract, is its system prompt, the same byte for byte from one
// task to the next: Claude Code caches it, and the role's next call reads
// it back (#1128). The task, a refusal to answer again and the policy,
// last, are the user message.
func TestPromptKeepsTheSharedPartApart(t *testing.T) {
	dir := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "knowledge"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "persona.md"), []byte("You keep the backlog."), 0o644))
	must(os.WriteFile(filepath.Join(dir, "knowledge", "labels.md"), []byte("Labels say the state."), 0o644))
	must(os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Refine each issue."), 0o644))
	must(os.WriteFile(filepath.Join(dir, "policy.md"), []byte("Never close an issue a person opened today."), 0o644))
	r := &role.Role{Name: "product-owner", Dir: dir, Intentions: []string{"refine", "note"}}
	r.Context.Knowledge = []string{"labels.md"}
	ask := func(task, feedback string) (string, string) {
		run := t.TempDir()
		must(os.MkdirAll(filepath.Join(run, "in"), 0o755))
		must(os.MkdirAll(filepath.Join(run, "out"), 0o755))
		must(os.WriteFile(filepath.Join(run, "in", "task.md"), []byte(task), 0o644))
		if feedback != "" {
			must(os.WriteFile(filepath.Join(run, "out", "feedback.md"), []byte(feedback), 0o644))
		}
		system, user, err := Prompt(Request{RunDir: run, Repo: t.TempDir(), Role: r})
		must(err)
		return system, user
	}
	system1, user1 := ask("#41 Login fails on Safari", "")
	system2, user2 := ask("#42 Dates exported in US format", "Your answer did not read.")
	if system1 != system2 {
		t.Errorf("the system prompt differs from one task to the next:\n%s\n---\n%s", system1, system2)
	}
	for _, part := range []string{"You keep the backlog.", "Labels say the state.", "Refine each issue.", "- refine: {", BlockScalars} {
		if !strings.Contains(system1, part) {
			t.Errorf("the system prompt lacks %q:\n%s", part, system1)
		}
	}
	if i, j, k := strings.Index(system1, "You keep"), strings.Index(system1, "Labels say"), strings.Index(system1, "Refine each"); i >= j || j >= k {
		t.Errorf("not persona, knowledge, then instruction:\n%s", system1)
	}
	if strings.Contains(system1, "#41") || strings.Contains(system1, "Never close") {
		t.Errorf("the system prompt holds the task or the policy:\n%s", system1)
	}
	if !strings.HasPrefix(user1, "# Task\n\n#41 Login fails on Safari") || !strings.HasSuffix(user1, "Never close an issue a person opened today.") {
		t.Errorf("the user message is not the task first, the policy last:\n%s", user1)
	}
	if !strings.Contains(user2, "Your answer did not read.") || strings.Index(user2, "did not read") > strings.Index(user2, "# Rules") {
		t.Errorf("a refusal is not in the user message, before the policy:\n%s", user2)
	}
}

// A role whose post reads each file whole is shown that shape, never a
// diff; one that sends diffs keeps the diff (the tester's probe of
// 2026-12-13: shown a diff while its instruction said whole files).
func TestPromptShowsEachRoleItsPatchShape(t *testing.T) {
	for _, c := range []struct {
		shape     string
		has, lack string
	}{
		{role.PatchWhole, "    content: |\n", "a unified diff"},
		{"", "- patch: |\n    a unified diff", "content: |"},
		{role.PatchDiff, "- patch: |\n    a unified diff", "content: |"},
	} {
		dir, run := t.TempDir(), t.TempDir()
		for _, err := range []error{
			os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Write."), 0o644),
			os.MkdirAll(filepath.Join(run, "in"), 0o755),
			os.MkdirAll(filepath.Join(run, "out"), 0o755),
			os.WriteFile(filepath.Join(run, "in", "task.md"), []byte("The task."), 0o644),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		r := &role.Role{Name: "tester", Dir: dir, Intentions: []string{"patch", "note"}, PatchShape: c.shape}
		system, _, err := Prompt(Request{RunDir: run, Repo: t.TempDir(), Role: r})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(system, c.has) || strings.Contains(system, c.lack) {
			t.Errorf("patch-shape %q: the contract does not show %q alone:\n%s", c.shape, c.has, system)
		}
	}
}
