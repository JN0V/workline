package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/states/routing"
)

// A repository set up at v0.33.0, checked by a v0.71.0 engine: the pin is
// said with its file, and `issue` routed with no workflow running it; with
// the templates of the running release, nothing (#1016).
func TestWorkflowsOutdatedOrMissing(t *testing.T) {
	repo := t.TempDir()
	dir := filepath.Join(repo, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, pin, routes string) {
		t.Helper()
		body := "run-name: workline\nenv:\n  WORKLINE_VERSION: " + pin + "          # a release of workline\njobs:\n  line:\n    steps:\n"
		for _, e := range strings.Fields(routes) {
			body += "      - run: workline route " + e + "\n"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	line := &routing.Config{Events: map[string][]string{
		"commit-msg": {"committer"}, "merge-request": {"committer"}, "main": {"documentalist"},
		"schedule": {"documentalist"}, "release": {}, "issue": {"product-owner", "developer"}}}
	run := func(engine string) map[string]Check {
		r := &Report{}
		ciTemplates(r, Options{Repo: repo, Engine: engine}, line)
		got := map[string]Check{}
		for _, c := range r.Checks {
			got[c.Rule+" "+c.Where] = c
		}
		return got
	}

	write("workline.yml", "v0.33.0", "merge-request main")
	write("workline-gardening.yml", "v0.71.0", "schedule")
	got := run("v0.71.0")
	old, ok := got["workflow-outdated .github/workflows/workline.yml"]
	if !ok || !strings.Contains(old.Message, "runs workline v0.33.0, this engine is v0.71.0") || !strings.Contains(old.Fix, "blob/v0.71.0/defaults/ci/github/workline.yml") {
		t.Errorf("an old pin: %+v; want workline.yml said, v0.33.0 against v0.71.0", got)
	}
	if _, ok := got["workflow-outdated .github/workflows/workline-gardening.yml"]; ok {
		t.Errorf("a pin of this release said outdated: %+v", got)
	}
	miss, ok := got["workflow-missing .github/workflows/workline-develop.yml"]
	if !ok || !strings.Contains(miss.Fix, "blob/v0.71.0/defaults/ci/github/workline-develop.yml") || len(got) != 2 {
		t.Errorf("issue routed, not run: %+v; want workline-develop.yml to copy, and nothing else", got)
	}
	if got := run("(devel)"); len(got) != 1 || !strings.Contains(got["workflow-missing .github/workflows/workline-develop.yml"].Fix, "blob/main/defaults/ci/github/workline-develop.yml") {
		t.Errorf("a build that is no release compares no pin, reads main's template: %+v", got)
	}
	if got := run("v0.72.0-rc.1"); !strings.Contains(got["workflow-missing .github/workflows/workline-develop.yml"].Fix, "blob/v0.72.0-rc.1/defaults/ci/github/workline-develop.yml") {
		t.Errorf("a pre-release reads its own template, as its doc links: %+v", got)
	}

	write("workline.yml", "v0.71.0", "merge-request main")
	write("workline-develop.yml", "v0.71.0", "issue")
	if got := run("v0.71.0"); len(got) != 0 {
		t.Errorf("every template of this release: %+v; want nothing said", got)
	}
}

// A gardening workflow with no run-name, copied before the template named
// each run by its job: its runs are all `workline gardening`, which the
// tick counts as no job's; said, with the template to copy again.
func TestGardeningWorkflowWithNoRunNameSaid(t *testing.T) {
	repo := t.TempDir()
	dir := filepath.Join(repo, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "name: workline gardening\non:\n  schedule: [{cron: '7 18 * * 0'}]\njobs:\n  gardening:\n    steps:\n      - run: workline route schedule\n"
	if err := os.WriteFile(filepath.Join(dir, "workline-gardening.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	line := &routing.Config{Events: map[string][]string{"schedule": {"documentalist"}}}
	r := &Report{}
	ciTemplates(r, Options{Repo: repo, Engine: "v0.110.0"}, line)
	if len(r.Checks) != 1 || r.Checks[0].Rule != "workflow-outdated" || !strings.Contains(r.Checks[0].Message, "names no `run-name`") ||
		!strings.Contains(r.Checks[0].Fix, "blob/v0.110.0/defaults/ci/github/workline-gardening.yml") {
		t.Errorf("a gardening workflow with no run-name: %+v; want it said outdated, its template to copy", r.Checks)
	}
	if err := os.WriteFile(filepath.Join(dir, "workline-gardening.yml"), []byte("run-name: workline gardening nightly\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	r = &Report{}
	ciTemplates(r, Options{Repo: repo, Engine: "v0.110.0"}, line)
	if len(r.Checks) != 0 {
		t.Errorf("a gardening workflow naming its runs: %+v; want nothing said", r.Checks)
	}
}
