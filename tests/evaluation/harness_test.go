package evaluation

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The harness's own parts, with no agent: what the judge reads of a run's
// pushes, which calls are the role's own, and what the played role's
// environment keeps.

func TestPushedDiffReadsWhatMoved(t *testing.T) {
	work := t.TempDir()
	repo := filepath.Join(work, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	env := hermetic()
	setup := "git init -q -b main && printf 'one\\n' > a.txt && git add . && git commit -qm start" +
		" && git init -q --bare ../origin.git && git remote add origin ../origin.git" +
		" && git checkout -q -b kept && printf 'kept\\n' > k.txt && git add . && git commit -qm kept" +
		" && git checkout -q main && git push -q origin main kept"
	if err := sh(repo, env, setup); err != nil {
		t.Fatal(err)
	}
	r := &run{repo: repo, branchesBefore: originBranches(repo)}
	if got := pushedDiff(r); len(got) != 0 {
		t.Fatalf("nothing pushed yet, got:\n%s", got)
	}
	// The run moves main, makes a branch, leaves kept as it was.
	run := "printf 'main moved\\n' >> a.txt && git commit -qam main && git push -q origin main" +
		" && git checkout -q -b workline/tester/issue-3 && printf 'test\\n' > t.txt && git add . && git commit -qm test" +
		" && git push -q origin workline/tester/issue-3"
	if err := sh(repo, env, run); err != nil {
		t.Fatal(err)
	}
	got := string(pushedDiff(r))
	for _, want := range []string{"# the branch workline/tester/issue-3", "+test"} {
		if !strings.Contains(got, want) {
			t.Errorf("pushedDiff lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"kept", "main moved", "# the branch main"} {
		if strings.Contains(got, not) {
			t.Errorf("pushedDiff holds %q, which the run did not push as a branch:\n%s", not, got)
		}
	}
}

// TestKeepRunKeepsThePushedChange: a developer commits and pushes its
// fix, its working tree left clean; the change kept is what it pushed.
func TestKeepRunKeepsThePushedChange(t *testing.T) {
	work := t.TempDir()
	repo := filepath.Join(work, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	env := hermetic()
	setup := "git init -q -b main && printf 'one\\n' > a.txt && git add . && git commit -qm start" +
		" && git init -q --bare ../origin.git && git remote add origin ../origin.git && git push -q origin main"
	if err := sh(repo, env, setup); err != nil {
		t.Fatal(err)
	}
	r := &run{repo: repo, branchesBefore: originBranches(repo)}
	fix := "git checkout -q -b workline/developer/7 && printf 'fixed\\n' > f.txt && git add . && git commit -qm fix" +
		" && git push -q origin workline/developer/7"
	if err := sh(repo, env, fix); err != nil {
		t.Fatal(err)
	}
	keep := t.TempDir()
	t.Setenv("WORKLINE_EVAL_KEEP", keep)
	keepRun(t, &caseFile{Case: "developer/x"}, r, "1/2")
	kept, _ := filepath.Glob(filepath.Join(keep, "developer_x", "*", "change.diff"))
	if len(kept) != 1 {
		t.Fatalf("change.diff kept %d times, want once", len(kept))
	}
	data, _ := os.ReadFile(kept[0])
	for _, want := range []string{"# the branch workline/developer/7", "+fixed"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("change.diff lacks %q, the fix pushed:\n%s", want, data)
		}
	}
}

func TestPushedDiffWithNoOrigin(t *testing.T) {
	if got := pushedDiff(&run{repo: filepath.Join(t.TempDir(), "repo")}); len(got) != 0 {
		t.Fatalf("no origin, got:\n%s", got)
	}
}

func TestOwnCallsLeaveTheJudgeOut(t *testing.T) {
	r := &run{}
	r.res.Calls = []call{{Task: ""}, {Task: "judge"}, {Task: "part"}, {Task: "judge"}}
	if got := ownCalls(r); got != 2 {
		t.Fatalf("ownCalls = %d, want 2: the role's question and its part, not the judge's two", got)
	}
	if got := ownCalls(&run{}); got != 0 {
		t.Fatalf("no call, ownCalls = %d", got)
	}
}

func TestReachedLeavesAnAgentThatNeverRanOut(t *testing.T) {
	unavailable := "agent unavailable: claude's shell needs bubblewrap and socat, socat not installed"
	r := &run{}
	r.res.Calls = []call{{Failed: unavailable}, {Task: "part", Failed: unavailable}, {Task: "judge", TokensIn: 500}}
	if got := reached(r); got != 0 {
		t.Fatalf("reached = %d, want 0: an agent unavailable never ran, its case unreached", got)
	}
	if msg := unreached(&caseFile{Case: "developer/x"}, r); !strings.Contains(msg, "socat not installed") {
		t.Fatalf("unreached does not say why the call failed:\n%s", msg)
	}
	r.res.Calls = append(r.res.Calls, call{Failed: "agent unavailable: claude failed: exit 1", TokensIn: 900, TokensOut: 40}, call{})
	if got := reached(r); got != 2 {
		t.Fatalf("reached = %d, want 2: a call that spent tokens ran, its failure the role's to score; a command agent reports none", got)
	}
}

func TestHermeticKeepsTheMeasureOut(t *testing.T) {
	for k, v := range map[string]string{
		"WORKLINE_EVAL": "claude", "WORKLINE_EVAL_KEEP": "/x", "WORKLINE_HELDOUT_TOKENS": "9",
		"WORKLINE_JUDGE_AT_LEAST": "provider", "CI": "true", "GITHUB_ACTIONS": "true",
		"WORKLINE_JUDGE": "claude:opus", "WORKLINE_AI": "claude", "GIT_DIR": "/x/.git", "GIT_WORK_TREE": "/x",
	} {
		t.Setenv(k, v)
	}
	env := hermetic()
	for _, gone := range []string{"WORKLINE_EVAL=", "WORKLINE_EVAL_KEEP=", "WORKLINE_HELDOUT_TOKENS=", "WORKLINE_JUDGE_AT_LEAST=", "CI=", "GITHUB_ACTIONS=", "GIT_DIR=", "GIT_WORK_TREE="} {
		if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, gone) }) {
			t.Errorf("the role's environment holds %s…, the measure's, the CI's or the caller's git", gone)
		}
	}
	// The engine reads WORKLINE_JUDGE as the judge of the role's own
	// questions: the role keeps it, its judge unchanged by the measure.
	for _, kept := range []string{"WORKLINE_JUDGE=claude:opus", "WORKLINE_AI=claude", "GIT_CONFIG_GLOBAL=/dev/null"} {
		if !slices.Contains(env, kept) {
			t.Errorf("the role's environment lacks %s", kept)
		}
	}
}

// probeAgent is a scripted agent that fails at once, no token spent, after
// doing what a played role's own tests do: from a fresh temporary folder,
// it finds the repository above and writes in it. A sandbox that holds
// leaves that write in the sandbox, or nowhere.
const probeAgent = `cmd:cd "$(mktemp -d)" && top=$(git rev-parse --show-toplevel 2>/dev/null) && touch "$top/.heldout-leak"; exit 1`

// checkoutState is what a played case must leave as it was in a checkout:
// its branch, its head, its status and its config.
func checkoutState(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	for _, args := range [][]string{
		{"symbolic-ref", "-q", "HEAD"}, {"rev-parse", "HEAD"},
		{"status", "--porcelain=v1", "--untracked-files=normal"}, {"config", "--get-all", "core.hooksPath"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = dir, hermetic()
		out, _ := cmd.Output()
		fmt.Fprintf(&b, "git %s:\n%s", strings.Join(args, " "), out)
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".workline", "config.yaml"))
	fmt.Fprintf(&b, ".workline/config.yaml: %x\n", sha256.Sum256(data))
	return b.String()
}

// TestPlayedCaseStaysInItsSandbox plays a case with the temporary folder
// inside another repository, as a builder's worktree has it: the role and
// what it runs act in the case's sandbox, never in that repository.
func TestPlayedCaseStaysInItsSandbox(t *testing.T) {
	outer := t.TempDir()
	if err := sh(outer, hermetic(), "git init -q -b main && printf 'x\\n' > a.txt && git add . && git commit -qm start"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(outer, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outer, ".git", "info", "exclude"), []byte("tmp/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", filepath.Join(outer, "tmp"))
	before := checkoutState(t, outer)
	c, err := readCase("cases/committer/drops-a-reference-from-the-subject.yaml")
	if err != nil {
		t.Fatal(err)
	}
	r, err := play(t, &c, probeAgent)
	if err != nil {
		t.Fatal(err)
	}
	if ownCalls(r) == 0 {
		t.Fatal(unreached(&c, r))
	}
	if rel, err := filepath.Rel(outer, r.repo); err == nil && !strings.HasPrefix(rel, "..") {
		t.Errorf("the case's sandbox %s is inside the repository %s", r.repo, outer)
	}
	if after := checkoutState(t, outer); after != before {
		t.Errorf("the played case changed the repository its temporary folder is in:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// A replayed case reads its project's own config at the case's commit, as
// the line did: the case's config sets the keys it names and drops none.
func TestReplayKeepsTheProjectsConfig(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("TMPDIR", t.TempDir())
	project := "routing:\n  events: {issue: [product-owner, reviewer]}\nroles:\n  product-owner:\n    settings: {autonomy: normal, issues-per-run: 15}\n  tester: {}\n"
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(filepath.Join(src, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, ".workline", "config.yaml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	mirror := filepath.Join(cache, "workline", "eval-mirrors", "owner_project.git")
	if err := sh(src, hermetic(), "git init -q -b main && git add . && git commit -qm start && git clone -q --mirror . '"+mirror+"'"); err != nil {
		t.Fatal(err)
	}
	head, err := exec.Command("git", "-C", src, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := yaml.Unmarshal([]byte(project), &want); err != nil {
		t.Fatal(err)
	}
	for name, over := range map[string]map[string]any{
		"no config":       nil,
		"a key set again": {"roles": map[string]any{"product-owner": map[string]any{"settings": map[string]any{"autonomy": "normal"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			var c caseFile
			c.Given.Clone.Repo, c.Given.Clone.Head = "owner/project", strings.TrimSpace(string(head))
			c.Given.Config = over
			_, repo, _, err := build(t, &c)
			if err != nil {
				t.Fatal(err)
			}
			if got := projectConfig(repo); !reflect.DeepEqual(got, want) {
				t.Errorf("the played config is not the project's at the case's commit:\ngot  %v\nwant %v", got, want)
			}
		})
	}
}

// TestRunChangeLeavesTheHarnesssConfig: the config the harness writes
// for a replayed developer (its proof budget, comments dropped) is not the
// role's change; a role's own edit of that file still is.
func TestRunChangeLeavesTheHarnesssConfig(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("TMPDIR", t.TempDir())
	project := "# the project's own comment\nroles:\n  tester:\n    settings: {suite-max-seconds: 1500}\n"
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(filepath.Join(src, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, ".workline", "config.yaml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mirror := filepath.Join(cache, "workline", "eval-mirrors", "owner_project.git")
	if err := sh(src, hermetic(), "git init -q -b main && git add . && git commit -qm start && git clone -q --mirror . '"+mirror+"'"); err != nil {
		t.Fatal(err)
	}
	head, err := exec.Command("git", "-C", src, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		edit string // what the role does in its worktree
		want bool   // the tree's diff holds the config
	}{
		"config left alone": {edit: "printf 'two\\n' >> a.txt", want: false},
		"config edited":     {edit: "printf 'two\\n' >> a.txt && sed -i 's/proof-seconds: 3000/proof-seconds: 60/' .workline/config.yaml", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			var c caseFile
			c.Given.Clone.Repo, c.Given.Clone.Head = "owner/project", strings.TrimSpace(string(head))
			c.Run.Role = "developer"
			_, repo, env, err := build(t, &c)
			if err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml")); !strings.Contains(string(data), "proof-seconds: 3000") {
				t.Fatalf("the harness wrote no proof budget, the case tests nothing:\n%s", data)
			}
			if err := sh(repo, env, tc.edit); err != nil {
				t.Fatal(err)
			}
			_, diff := runChange(&run{repo: repo})
			if !strings.Contains(string(diff), "+two") {
				t.Errorf("the tree's diff lacks the role's change to a.txt:\n%s", diff)
			}
			if got := strings.Contains(string(diff), ".workline/config.yaml"); got != tc.want {
				t.Errorf("the tree's diff holds .workline/config.yaml: %v, want %v:\n%s", got, tc.want, diff)
			}
		})
	}
}

// TestJudgeMaterialHoldsTheRunsRecord: a tester's tests are red on the
// base by the engine's run there, never by their diff; the judge reads
// that record and the Draft the run opened, as a person does. A run that
// recorded nothing adds no section.
func TestJudgeMaterialHoldsTheRunsRecord(t *testing.T) {
	work := t.TempDir()
	repo := filepath.Join(work, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := sh(repo, hermetic(), "git init -q -b main && printf 'one\\n' > a.txt && git add . && git commit -qm start"); err != nil {
		t.Fatal(err)
	}
	c := &caseFile{Case: "tester/x", About: "an issue with three scenarios"}
	c.Run.Role = "tester"
	bare := judgeMaterial(c, &run{repo: repo})
	if strings.Contains(bare, "## What the run recorded") || strings.Contains(bare, "the run opened") {
		t.Errorf("a run that recorded nothing gets a record:\n%s", bare)
	}

	runDir := filepath.Join(work, "run")
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	mr := "title: 'test: the acceptance tests of #3'\ndraft: true\nbody: |\n  | Scenario | Test |\n  |---|---|\n  | Sticky growth | `t.sticky` |\n"
	if err := os.WriteFile(filepath.Join(runDir, "out", "merge-request.yaml"), []byte(mr), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &run{repo: repo}
	r.res.Status, r.res.RunDir = "pass", runDir
	r.res.Findings = append(r.res.Findings, finding{Rule: "red-read", Where: "t.sticky", Message: "t.sticky fails on the base on: the sticky store has no bound", Level: "info"},
		finding{Rule: "long-comment", Where: "t.lua:1", Message: "a comment of 12 lines", Level: "warn"},
		finding{Rule: "derived-behind", Message: "the count is behind"})
	r.res.Notes = []string{"assumes: the fix bounds the sticky store"}
	got := judgeMaterial(c, r)
	for _, want := range []string{
		"## The Draft pull request the run opened", "The role's own words", "test: the acceptance tests of #3", "| Sticky growth | `t.sticky` |",
		"## What the run recorded", "Status: pass", "- red-read t.sticky (info): t.sticky fails on the base on: the sticky store has no bound",
		"- long-comment t.lua:1 (warn): a comment of 12 lines",
		"- derived-behind (blocks): the count is behind",
		"- note, the role's own words: assumes: the fix bounds the sticky store",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the judge's material lacks %q:\n%s", want, got)
		}
	}
	// A review is judged on what it said, its findings once: no record twice.
	c.Run.Role = "reviewer"
	if got := judgeMaterial(c, r); strings.Contains(got, "## What the run recorded") {
		t.Errorf("a review's material holds the record besides its findings:\n%s", got)
	}
}

// TestJudgeMaterialSaysTheRecordCut: a finding past 800 characters and
// a note past 1,500 are cut, each said cut with what it left out; the
// judge read a silent cut as proof the role did not give. A short
// record reads whole, no mark.
func TestJudgeMaterialSaysTheRecordCut(t *testing.T) {
	c := &caseFile{Case: "tester/x", About: "an issue"}
	c.Run.Role = "tester"
	r := &run{repo: t.TempDir()}
	note, message := strings.Repeat("a…", 1000), strings.Repeat("x", 1000)
	r.res.Status = "pass"
	r.res.Findings = []finding{{Rule: "red-read", Where: "t.long", Message: message, Level: "info"}, {Rule: "red-read", Where: "t.short", Message: "fails on the base", Level: "info"}}
	r.res.Notes = []string{note, "assumes: the fix bounds the store"}
	got := judgeMaterial(c, r)
	for _, want := range []string{
		"- red-read t.long (info): " + message[:800] + " [cut: 200 characters left out]\n",
		"- note, the role's own words: " + strings.Repeat("a…", 750) + " [cut: 500 characters left out]\n",
		"- red-read t.short (info): fails on the base\n",
		"- note, the role's own words: assumes: the fix bounds the store\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the judge's material lacks %.120q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "[cut"); n != 2 {
		t.Errorf("the material says %d cuts, want 2, the short ones whole:\n%s", n, got)
	}
}

// TestKeptRunJudgedAsPlayed: a run kept with the branch it pushed
// (keepRun since #2777) gives the judge, for TestHeldOutScorerReplay, the
// sections it gave when played: the branch pushed and the working tree
// apart, the Draft from its run folder moved under the kept one, the
// findings with their level. A run kept earlier, with no branch in its
// change.diff, is not judged: TestKeptChangeLostIsNotJudged.
func TestKeptRunJudgedAsPlayed(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("change.diff", "# the branch test/3\n+pushed line\n"+keptTree+"+tree line\n")
	write("result.json", `{"status":"pass","findings":[{"rule":"red-read","where":"t.sticky","message":"fails on the base"},{"rule":"gone","message":"not in the verdict"}],"run-dir":"/gone/runs/20261206T1-tester"}`)
	write("runs/20261206T1-tester/out/merge-request.yaml", "title: 'test: the acceptance tests of #3'\ndraft: true\nbody: the table\n")
	write("runs/20261206T1-tester/out/verdict.yaml", "status: pass\nfindings:\n  - rule: red-read\n    where: t.sticky\n    message: fails on the base\n    level: info\n")
	r, err := readKept(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := &caseFile{Case: "tester/x", About: "an issue"}
	c.Run.Role = "tester"
	got := judgeMaterial(c, r)
	for _, want := range []string{
		"## The change, as the role pushed it\n\n```diff\n# the branch test/3\n+pushed line\n```",
		"## The change, as the working tree holds it after the role\n\n```diff\n+tree line\n```",
		"## The Draft pull request the run opened", "test: the acceptance tests of #3",
		"- red-read t.sticky (info): fails on the base", // its level from its verdict, kept before result.json held it
		"- gone (unknown): not in the verdict",          // no level, none in the verdict: never read as blocking
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the kept run's material lacks %q:\n%s", want, got)
		}
	}
	if keptChangeLost(c, r) {
		t.Error("a run kept with its branch is taken for one whose change was lost")
	}
}

// TestKeptChangeLostIsNotJudged: a run kept before keepRun kept pushed
// branches has an empty change.diff; the judge would say no to a change
// it cannot see, so TestHeldOutScorerReplay asks it nothing.
func TestKeptChangeLostIsNotJudged(t *testing.T) {
	kept := func(role, diff string, opened bool) (*caseFile, *run) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "runs", "r", "out"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "change.diff"), []byte(diff), 0o644); err != nil {
			t.Fatal(err)
		}
		if opened {
			if err := os.WriteFile(filepath.Join(dir, "runs", "r", "out", "merge-request.yaml"), []byte("title: t\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		c := &caseFile{Case: role + "/x"}
		c.Run.Role = role
		r := &run{kept: dir}
		r.res.RunDir = filepath.Join(dir, "runs", "r")
		return c, r
	}
	for _, tc := range []struct {
		role, diff string
		opened     bool
		lost       bool
	}{
		{"tester", "", true, true},                           // a Draft opened, no branch kept
		{"tester", "+tree only\n", true, true},               // the working tree alone
		{"developer", "", false, true},                       // a developer pushes its fix
		{"tester", "# the branch test/3\n+a\n", true, false}, // its branch kept
		{"tester", "+tree only\n", false, false},             // no pull request: the tree is the change
		{"reviewer", "", true, false},                        // a review is judged on what it said
	} {
		c, r := kept(tc.role, tc.diff, tc.opened)
		if got := keptChangeLost(c, r); got != tc.lost {
			t.Errorf("%s, change %q, opened %v: lost %v, want %v", tc.role, tc.diff, tc.opened, got, tc.lost)
		}
	}
}

// TestJudgeMaterialHoldsTheNamedGuards: a tester names a scenario kept as
// today "guarded by" an existing test, which its change does not show;
// the judge reads that test as the base held it (G1's check, 2026-12-07:
// given the change alone, it said a named guard did not exist). A played
// run reads its own clone; a kept run, its case's commit in the mirror.
// A name the base lacks is said, never shown as found.
func TestJudgeMaterialHoldsTheNamedGuards(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	src := filepath.Join(t.TempDir(), "src")
	files := map[string]string{
		"tests/conformance/cases/merge/queue-updates-only-the-head.yaml": "about: only the first is updated\n",
		"internal/forge/threads_test.go":                                 "package forge\n\nfunc helper() {}\n\nfunc TestThreadsInsider(t *testing.T) {\n\t// checks Insider\n}\n",
		"test/test_wifi.cpp":                                             "void test_wifi_connects(void) {\n  TEST_ASSERT_EQUAL_STRING(\"net\", ssid);\n}\n",
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(src, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mirror := filepath.Join(cache, "workline", "eval-mirrors", "owner_project.git")
	if err := sh(src, hermetic(), "git init -q -b main && git add . && git commit -qm start && git clone -q --mirror . '"+mirror+"'"); err != nil {
		t.Fatal(err)
	}
	head, err := exec.Command("git", "-C", src, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(t.TempDir(), "run")
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	mr := "title: 'test: the acceptance tests of #3'\ndraft: true\nbody: |\n  - A forge with none: kept as today: guarded by TestConformance/merge/queue-updates-only-the-head\n  - Insider: kept as today: guarded by `github.com/o/p/internal/forge.TestThreadsInsider` and TestGone\n  - Left: kept as today: guarded by the checks and/or the reviewer, see tests/conformance and a/b\n"
	if err := os.WriteFile(filepath.Join(runDir, "out", "merge-request.yaml"), []byte(mr), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &caseFile{Case: "tester/x", About: "an issue"}
	c.Run.Role = "tester"
	c.Given.Clone.Repo, c.Given.Clone.Head = "owner/project", strings.TrimSpace(string(head))
	played := &run{repo: src, headBefore: strings.TrimSpace(string(head))}
	played.res.Status, played.res.RunDir = "pass", runDir
	played.res.Notes = []string{"Same behaviour: guarded by test_wifi_connects in test/test_wifi.cpp, the connect checked."}
	kept := &run{kept: t.TempDir()}
	kept.res = played.res
	fixture := *c // a case on a fixture: the played clone, at its head before
	fixture.Given.Clone.Repo, fixture.Given.Clone.Head = "", ""
	for name, tc := range map[string]struct {
		c *caseFile
		r *run
	}{"played": {c, played}, "kept": {c, kept}, "on a fixture": {&fixture, played}} {
		t.Run(name, func(t *testing.T) {
			got := judgeMaterial(tc.c, tc.r)
			for _, want := range []string{
				"## The tests the role names as guards, at the case's starting commit",
				"### `TestConformance/merge/queue-updates-only-the-head`: tests/conformance/cases/merge/queue-updates-only-the-head.yaml\n\n```\nabout: only the first is updated\n```",
				"### `github.com/o/p/internal/forge.TestThreadsInsider`: internal/forge/threads_test.go\n\n```\nfunc TestThreadsInsider(t *testing.T) {\n\t// checks Insider\n}\n```",
				"### `test/test_wifi.cpp`: test/test_wifi.cpp",
				"- `TestGone`: not found at the starting commit",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("the judge's material lacks %q:\n%s", want, got)
				}
			}
			if strings.Contains(got, "func helper") {
				t.Errorf("a test in a file of many is shown from its own line:\n%s", got)
			}
			for _, noise := range []string{"`and/or`", "`tests/conformance`", "`a/b`", "`test_wifi_connects`"} {
				if strings.Contains(got, noise) {
					t.Errorf("a word that names no test is taken for a guard, %s:\n%s", noise, got)
				}
			}
		})
	}
	// A base that cannot be read is said not read, never "not found".
	gone := *c
	gone.Given.Clone.Head = strings.Repeat("0", 40)
	if got := judgeMaterial(&gone, kept); !strings.Contains(got, "Not read: ") || strings.Contains(got, "not found at the starting commit") {
		t.Errorf("an unread base is not said so:\n%s", got)
	}
	// A review is judged on what it said: no guards read for it.
	c.Run.Role = "reviewer"
	if got := judgeMaterial(c, played); strings.Contains(got, "names as guards") {
		t.Errorf("a review's material holds guards:\n%s", got)
	}
	// No "guarded by", no section.
	if got := guardNames("Not tested: a forge with none."); len(got) != 0 {
		t.Errorf("guards named where none is: %v", got)
	}
}
