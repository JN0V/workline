// Package evaluation grades roles with a real agent, on real cases, as
// docs/spec/conformance.md ("Evaluation") describes. Conformance proves the
// engine obeys the contract; evaluation measures how well a role does its job
// with a given model, and keeps the score over time in results.tsv.
//
// It calls a real agent and costs tokens, so it runs only when asked:
//
//	WORKLINE_EVAL=claude go test -count=1 -timeout 60m ./tests/evaluation/
//
// WORKLINE_JUDGE names the agent grading the `judge` checks, at the best
// independence it reaches (ADR-0005); without one, they are skipped.
// WORKLINE_JUDGE_AT_LEAST (provider, model or context) sets a floor.
// For the reviewer's cases, WORKLINE_EVAL_LENSES names the lenses asked
// (`diff-alone`, the facet alone) and WORKLINE_EVAL_REVIEWER sets its
// settings, a YAML map (`{ai-max-tokens: 12000}`, `{lenses-together:
// false}`). TestJudgeReplay asks
// the reviewer's judge its 40 measured questions again
// (judge_replay_test.go), WORKLINE_EVAL naming the judge.
// WORKLINE_EVAL_KEEP names a folder where each run's folders and the
// change it made are kept (keepRun). WORKLINE_EVAL_FINDINGS names a file
// that keeps each reviewer run's findings whole, for the scorer by
// meaning (tests/evaluation/meaning), under the arm WORKLINE_EVAL_ARM
// names.
package evaluation

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/judgepick"
	"github.com/JN0V/workline/internal/line/issue/docmark"
	wjudge "github.com/JN0V/workline/internal/runner/judge"
	"github.com/JN0V/workline/internal/runner/role"
	documentalist "github.com/JN0V/workline/roles/documentalist/code"
	"github.com/JN0V/workline/tests/evaluation/fingerprint"
)

type caseFile struct {
	Case  string `yaml:"case"`
	About string `yaml:"about"`
	Given struct {
		Repo           string         `yaml:"repo"`            // a conformance fixture
		Setup          []string       `yaml:"setup"`           // shell lines run after it is built, or checked out
		Config         map[string]any `yaml:"config"`          // .workline/config.yaml
		WorklineCommit string         `yaml:"workline-commit"` // this repository: that commit's diff, staged on its parent
		WorklineAt     string         `yaml:"workline-at"`     // this repository, at that commit
		Forge          map[string]any `yaml:"forge"`           // a simulated forge, as conformance's: the issues a change closes
		// A real repository a replay case starts from (replay/): main at
		// base, the branch `change` at head checked out; base empty, head
		// alone. Cloned from a mirror kept in the user's cache.
		Clone struct {
			Repo string `yaml:"repo"` // owner/name on github.com
			Base string `yaml:"base"`
			Head string `yaml:"head"`
		} `yaml:"clone"`
		// What the run needs on the machine: a command (pio), or an
		// environment variable ($ANDROID_HOME). Missing, the case is
		// skipped, never scored low.
		Needs []string `yaml:"needs"`
	} `yaml:"given"`
	Run struct {
		Role    string            `yaml:"role"`
		Event   string            `yaml:"event"`
		Message string            `yaml:"message"` // commit-msg: the message the author wrote
		Input   map[string]string `yaml:"input"`
		Sample  []string          `yaml:"sample"`  // the auditor: workline sample, these options, the agent as its judge
		Develop []string          `yaml:"develop"` // the developer: workline develop, these options, on a planted issue
		// The tester's runs, as `workline test write` and `answer` start
		// them: where it acts, and whether its branch opens a merge request.
		Target           string `yaml:"target"` // issue:<n> or merge-request:<n>
		OpenMergeRequest bool   `yaml:"open-merge-request"`
	} `yaml:"run"`
	Grade  []map[string]any `yaml:"grade"`
	Review *reviewCase      `yaml:"review"` // a reviewer case: what is planted, scored with no agent (review_test.go)
	// A held-out case (heldout_test.go): the role's real output, and where
	// the judgement of it was made, which no judge reads.
	Output     *recordedOutput `yaml:"output"`
	Provenance *provenance     `yaml:"provenance"`
}

type result struct {
	Status     string    `json:"status"`
	AgentCalls int       `json:"agent-calls"`
	Calls      []call    `json:"calls"`
	Findings   []finding `json:"findings"`
	Applied    []string  `json:"applied"`
	Notes      []string  `json:"notes"`
	RunDir     string    `json:"run-dir"`
}

type finding struct {
	Rule    string `json:"rule"`
	Where   string `json:"where"`
	Message string `json:"message"`
	Level   string `json:"level,omitempty"` // "" or block: it blocks; warn: it does not
}

type call struct {
	Effort    string  `json:"effort"`
	Model     string  `json:"model"`
	TokensIn  int     `json:"tokens-in"`
	TokensOut int     `json:"tokens-out"`
	CostUSD   float64 `json:"cost-usd"`
	Task      string  `json:"task"` // part, judge, or "" for the role's own question
	For       string  `json:"for"`  // what it answered: a part (1-lenses), a judge's question (judge/01)
	// The cache's part of TokensIn and the turns, for an agent that loops
	// (ADR-0056, step 7): what split measures.
	TokensCached int `json:"tokens-cached"`
	TokensCacheW int `json:"tokens-cache-written"`
	Turns        int `json:"turns"`
	// Failed: why the call failed (the agent unreachable, exited in
	// error, its answer unread).
	Failed string `json:"failed"`
}

// answeredBy says which models answered, in order, `>` marking a step up, the
// efforts asked, and what the calls used: a score means little without them.
func answeredBy(calls []call) (models, efforts, tokensIn, tokensOut, cost string) {
	var m, e []string
	total, in, out := 0.0, 0, 0
	for _, c := range calls {
		if len(m) == 0 || m[len(m)-1] != c.Model {
			m = append(m, c.Model)
		}
		if len(e) == 0 || e[len(e)-1] != c.Effort {
			e = append(e, c.Effort)
		}
		total += c.CostUSD
		in += c.TokensIn
		out += c.TokensOut
	}
	return strings.Join(m, ">"), strings.Join(e, ">"), fmt.Sprint(in), fmt.Sprint(out), fmt.Sprintf("%.4f", total)
}

// meaningOnly: a case whose every check is a judge question, no plant
// scored by place: with no judge, its run would score nothing.
func meaningOnly(c *caseFile) bool {
	if c.Review != nil || len(c.Grade) == 0 {
		return false
	}
	for _, g := range c.Grade {
		for kind := range g {
			if kind != "judge" {
				return false
			}
		}
	}
	return true
}

// noJudge: WORKLINE_JUDGE names no judge, so judge checks are skipped.
func noJudge() bool {
	spec := os.Getenv("WORKLINE_JUDGE")
	return spec == "" || spec == "none"
}

// split says what an agent that loops used (ADR-0056, step 7): its fresh
// tokens, what ai-max-tokens holds (input not read from cache, cache
// writes, output), its cache reads apart, its turns; "" when no call
// reported a turn.
func split(calls []call) string {
	var in, written, out, read, turns int
	for _, c := range calls {
		in, written = in+c.TokensIn-c.TokensCached-c.TokensCacheW, written+c.TokensCacheW
		out, read, turns = out+c.TokensOut, read+c.TokensCached, turns+c.Turns
	}
	if turns == 0 {
		return ""
	}
	return fmt.Sprintf("fresh %d (in %d, cache write %d, out %d); cache read %d; turns %d", in+written+out, in, written, out, read, turns)
}

// run is what a case produced, for the checks to read.
type run struct {
	repo, message, headBefore string
	before                    map[string]string // files as they were before the run, when a check needs them
	res                       result
	judgedBy                  string   // the model that answered the judge checks, and its independence
	measure                   string   // a reviewer case's tallies, a lens each (review_test.go)
	reviewNotes               []string // what each of its findings was taken for
	// What the role produced, as recorded: the judge reads it in place of
	// this run's (the held-out scorer's sample, heldout_test.go).
	output      string
	judgeTokens int    // what the judge's calls used, input and output
	runID       string // the run its row belongs to (evalRun)
	fingerprint string // a held-out case's: what its score depends on (fingerprint.Set)
	// The branches of the case's origin (../origin.git) before the run,
	// each at its commit: what the role pushed is what moved.
	branchesBefore map[string]string
	// kept: a run kept under WORKLINE_EVAL_KEEP (keepRun), judged again
	// with no role re-run: its change and forge are read from there.
	kept string
}

var (
	engineBin string
	record    sync.Mutex
)

// TestMain builds the engine: the evaluation runs it with a real agent, and
// the checks' own tests with a fake one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "workline-eval-")
	if err != nil {
		panic(err)
	}
	engineBin = filepath.Join(dir, "workline")
	build := exec.Command("go", "build", "-o", engineBin, "../../cmd/workline")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic("building the engine: " + err.Error())
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestEvaluation(t *testing.T) { evaluate(t, "cases/*/*.yaml") }

// TestReplay plays the replay set: real misses on real repositories, a
// role's set at a time (docs/spec/conformance/replay.md).
func TestReplay(t *testing.T) {
	onDemand(t)
	evaluate(t, "replay/*/*.yaml")
}

// onDemand skips a measure unless -run names it: a pattern given to
// -skip cannot leave out a whole top-level test and a subtest of another,
// so the weekly run could not keep it out.
func onDemand(t *testing.T) {
	if f := flag.Lookup("test.run"); f == nil || !strings.Contains(f.Value.String(), t.Name()) {
		t.Skip("run only when -run names it: " + t.Name())
	}
}

func evaluate(t *testing.T, pattern string) {
	if os.Getenv("WORKLINE_EVAL") == "" {
		t.Skip("set WORKLINE_EVAL=claude to run it: it calls a real agent and costs tokens")
	}
	files, _ := filepath.Glob(pattern)
	sort.Strings(files)
	version := worklineVersion()
	id := runID(pass(pattern))
	read := readCase
	out := func(*caseFile) string { return "" }
	unscored := func(*caseFile) string { return "" }
	var prints *fingerprint.Set
	held := strings.HasPrefix(pattern, "heldout/")
	if held { // its grades are in its reference
		if err := heldOutClean("../.."); err != nil { // before any case plays: no token spent
			t.Fatal(err)
		}
		version = heldOutVersion("../..")
		refs, err := readReferences()
		if err != nil {
			t.Fatal(err)
		}
		// What each case's score depends on, read before any case plays:
		// its row says it, and a measure recorded with it is reused.
		cli, err := agentCLI()
		if err != nil {
			t.Fatal(err)
		}
		if prints, err = fingerprint.New(filepath.Join("..", ".."), os.Environ(), cli); err != nil {
			t.Fatal(err)
		}
		read = func(f string) (caseFile, error) { return readHeldOut(f, refs) }
		out = func(c *caseFile) string { // the owner took it out of its role's score
			if ref := refs[c.Case]; ref.Verdict == "out" {
				return ref.By
			}
			return ""
		}
		unscored = func(c *caseFile) string { return notScored(refs[c.Case]) }
	}
	for _, f := range files {
		c, err := read(f)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(c.Case, func(t *testing.T) {
			t.Parallel()
			if why := out(&c); why != "" {
				t.Skip("out of its role's score: " + why)
			}
			if n := missing(&c); n != "" {
				t.Skip("skipped: no toolchain: " + n)
			}
			if meaningOnly(&c) && noJudge() { // before it plays: no token spent for 0/0
				t.Skip("graded by meaning alone, and no WORKLINE_JUDGE: nothing would be scored")
			}
			printed := "" // before the case plays: an error spends no token
			if prints != nil {
				p, err := prints.Case(c.Case)
				if err != nil {
					t.Fatal(err)
				}
				printed = p.String()
			}
			start := time.Now()
			r, err := play(t, &c, os.Getenv("WORKLINE_EVAL"))
			if err != nil {
				t.Fatal(err)
			}
			if c.Output != nil && reached(r) == 0 { // a held-out case measures the role, or nothing
				t.Fatal(unreached(&c, r))
			}
			scoreRun(t, &c, r, unscored(&c), func(score string, failed []string) string {
				if r.measure == "" {
					r.measure = split(r.res.Calls)
				}
				switch {
				case held: // a held-out row, told apart from the tuning set's
					r.measure = strings.TrimSuffix("heldout; "+r.measure, "; ")
				case strings.HasPrefix(pattern, "replay/") && c.Run.Role == "reviewer" && c.Review == nil: // a set of its own, not recall; not TestEvaluation's verifier cases
					r.measure = strings.TrimSuffix("graded; "+r.measure, "; ")
				}
				r.runID, r.fingerprint = id, printed
				return resultRow(version, os.Getenv("WORKLINE_EVAL"), c.Case, score, r, failed, start)
			})
		})
	}
}

// notScored says why a held-out case is played but not scored: its
// reference's verdict is split or pending (heldout.md), the owner's
// reason after it; "" for a case scored, or one out, never played.
func notScored(ref reference) string {
	if ref.Verdict == "split" || ref.Verdict == "pending" {
		return ref.Verdict + ": " + ref.By
	}
	return ""
}

// scoreRun grades a played case and appends its row, which row writes
// from its score and the checks failed or skipped. A case not scored
// (why, from notScored) is neither graded nor written: its act is
// shown, then it is skipped, with why.
func scoreRun(t *testing.T, c *caseFile, r *run, why string, row func(score string, failed []string) string) {
	if why != "" {
		t.Logf("%s — played, not scored, %d agent calls", c.Case, r.res.AgentCalls)
		keepRun(t, c, r, "unscored")
		showAct(t, r)
		t.Skip("played, its act shown, not scored: " + why)
	}
	passed, failed, skipped := grade(c, r)
	score := fmt.Sprintf("%d/%d", passed, passed+len(failed))
	t.Logf("%s — %s, %d agent calls; failed: %s", c.Case, score, r.res.AgentCalls, strings.Join(failed, "; "))
	keepRun(t, c, r, score)
	if c.Review != nil {
		t.Logf("  measure: %s", r.measure)
		for _, n := range r.reviewNotes {
			t.Logf("  finding: %s", n)
		}
	}
	if len(failed) > 0 { // what the run said, to see why
		showAct(t, r)
	}
	if err := appendResult(row(score, append(failed, skipped...))); err != nil {
		t.Fatal(err)
	}
}

// showAct logs what a run did and said: what it applied, its notes, the
// answers of parts that did not read, the role's own answer and its
// findings.
func showAct(t *testing.T, r *run) {
	t.Logf("  applied: %v", r.res.Applied)
	for _, n := range r.res.Notes {
		t.Logf("  note: %.600s", n)
	}
	// A part whose answer did not read: the answers as they came,
	// since the run folder goes with the test (#126,
	// https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md#2026-10-06--intent-and-claims-126).
	unread, _ := filepath.Glob(filepath.Join(r.res.RunDir, "in", "parts", "*", "unanswered"))
	for _, u := range unread {
		name := filepath.Base(filepath.Dir(u))
		for _, a := range []string{"unread-answer.txt", "agent-answer.txt"} {
			if data, err := os.ReadFile(filepath.Join(r.res.RunDir, "parts", name, "out", a)); err == nil {
				t.Logf("  %s, %s:\n%.3000s", name, a, data)
			}
		}
	}
	// The role's own answer, for an agent that loops: its closing
	// words say what it did, or why it wrote nothing (ADR-0056).
	if data, err := os.ReadFile(filepath.Join(r.res.RunDir, "out", "agent-answer.txt")); err == nil {
		t.Logf("  agent-answer.txt:\n%.3000s", data)
	}
	for _, f := range r.res.Findings {
		if f.Rule != "links-not-checked" {
			t.Logf("  %s %s: %.300s", f.Rule, f.Where, f.Message)
		}
	}
}

// agentCLI is the version of the claude CLI a measure plays with, when
// its agent or judge is claude: part of what its score depends on.
func agentCLI() (string, error) {
	if !strings.HasPrefix(os.Getenv("WORKLINE_EVAL"), "claude") && !strings.HasPrefix(os.Getenv("WORKLINE_JUDGE"), "claude") {
		return "", nil
	}
	out, err := exec.Command("claude", "--version").Output()
	if err != nil {
		return "", fmt.Errorf("the claude CLI's version, part of the fingerprint: %v", err)
	}
	return fingerprint.CLIVersion(out)
}

// resultRow is a run's line of results.tsv, in its header's order: the
// role's calls and tokens, then its judge's apart, in `judge tokens`
// (input and output), so a guard on tokens sees both.
func resultRow(version, agentSpec, kase, score string, r *run, failed []string, start time.Time) string {
	models, efforts, tokensIn, tokensOut, cost := answeredBy(r.res.Calls)
	judgeTokens := ""
	if r.judgeTokens > 0 {
		judgeTokens = fmt.Sprint(r.judgeTokens)
	}
	return strings.Join([]string{time.Now().UTC().Format(time.RFC3339), version, agentSpec, models, efforts,
		kase, score, fmt.Sprint(r.res.AgentCalls), tokensIn, tokensOut, cost, fmt.Sprintf("%.0f", time.Since(start).Seconds()),
		strings.Join(failed, "; "), r.judgedBy, r.measure, judgeTokens, r.runID, r.fingerprint}, "\t")
}

// evalRun is this process's run id: WORKLINE_EVAL_RUN when set (the CI
// job's dispatch and run number, or the run a rerun completes), else
// its start and process id. A case's rows of one run share it, so the
// held-out score groups them by run, whatever their order.
var evalRun = func() string {
	if id := os.Getenv("WORKLINE_EVAL_RUN"); id != "" {
		return id
	}
	return fmt.Sprintf("%s-%d", time.Now().UTC().Format("20060102T150405"), os.Getpid())
}()

// evaluations counts, per set (its pattern), the passes of evaluate in
// this process: with `-count=N` each pass of a set is a run of its own,
// TestReplay's passes apart from TestHeldOut's.
var evaluations = struct {
	sync.Mutex
	n map[string]int64
}{n: map[string]int64{}}

func pass(pattern string) int64 {
	evaluations.Lock()
	defer evaluations.Unlock()
	evaluations.n[pattern]++
	return evaluations.n[pattern]
}

// runID is the run a pass of evaluate is: the process's id, the pass
// number added past the first.
func runID(pass int64) string {
	if pass <= 1 {
		return evalRun
	}
	return fmt.Sprintf("%s.%d", evalRun, pass)
}

// keepRun copies what a run left, under the folder WORKLINE_EVAL_KEEP
// names: its run folders (tasks, answers, calls) and the change the role
// made, the branches it pushed then its working tree, as the judge reads
// them (judgeMaterial): a developer commits and pushes its fix, leaving
// its working tree clean. The repository goes with the test; a
// diagnosis reads why a point was lost from these.
func keepRun(t *testing.T, c *caseFile, r *run, score string) {
	keep := os.Getenv("WORKLINE_EVAL_KEEP")
	if keep == "" {
		return
	}
	dir := filepath.Join(keep, strings.ReplaceAll(c.Case, "/", "_"), time.Now().UTC().Format("20060102T150405.000")+"-"+strings.ReplaceAll(score, "/", "of"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("  run not kept: %v", err)
		return
	}
	pushed, diff := runChange(r)
	if len(pushed) > 0 {
		if len(diff) > 0 {
			pushed = append(pushed, keptTree...)
		}
		diff = append(pushed, diff...)
	}
	_ = os.WriteFile(filepath.Join(dir, "change.diff"), diff, 0o644)
	res, _ := json.MarshalIndent(r.res, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "result.json"), res, 0o644)
	if data, err := os.ReadFile(forgeFile(r)); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "forge.json"), data, 0o644)
	}
	if runs := filepath.Join(r.repo, ".git", "workline", "runs"); exec.Command("cp", "-r", runs, filepath.Join(dir, "runs")).Run() != nil {
		t.Logf("  run folders not kept: %s", runs)
	}
	t.Logf("  kept: %s", dir)
}

// keptTree parts a kept change.diff: the branches pushed (each from
// "# the branch "), then the working tree.
const keptTree = "# the working tree\n"

// runChange is the change the role made: the branches it pushed, then
// its working tree, new files in it; a kept run's, from its change.diff.
// The config the harness wrote is left out while it holds what build
// wrote: a role's own edit of it shows.
func runChange(r *run) (pushed, diff []byte) {
	if r.kept != "" {
		data, _ := os.ReadFile(filepath.Join(r.kept, "change.diff"))
		if !bytes.HasPrefix(data, []byte("# the branch ")) {
			return nil, data
		}
		pushed, diff, _ = bytes.Cut(data, []byte(keptTree))
		return pushed, diff
	}
	_ = exec.Command("git", "-C", r.repo, "add", "--intent-to-add", ".").Run() // new docs show in the diff
	args := []string{"-C", r.repo, "diff", "HEAD"}
	wrote, err := os.ReadFile(harnessConfig(r.repo))
	if now, _ := os.ReadFile(filepath.Join(r.repo, ".workline", "config.yaml")); err == nil && bytes.Equal(now, wrote) {
		args = append(args, "--", ".", ":(exclude).workline/config.yaml")
	}
	diff, _ = exec.Command("git", args...).Output()
	return pushedDiff(r), diff
}

// forgeFile is the simulated forge a run left (a product owner's issues).
func forgeFile(r *run) string {
	if r.kept != "" {
		return filepath.Join(r.kept, "forge.json")
	}
	return filepath.Join(r.repo, "..", "forge.json")
}

// appendResult appends a run's line to results.tsv, one writer at a time.
func appendResult(line string) error {
	record.Lock()
	defer record.Unlock()
	results := "results.tsv"
	if f := os.Getenv("WORKLINE_EVAL_RESULTS"); f != "" {
		results = f // a scheduled run, from another checkout, keeps the same history
	}
	out, err := os.OpenFile(results, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = fmt.Fprintln(out, line)
	return err
}

// readCase reads a case file strictly, as the conformance suite does: a key
// no field names is an error naming it and the file, never a check unread.
func readCase(file string) (caseFile, error) {
	var c caseFile
	data, err := os.ReadFile(file)
	if err != nil {
		return c, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %v", file, err)
	}
	return c, nil
}

// play builds the case's repository and runs the role once, with the agent
// ai names (an --ai value).
func play(t *testing.T, c *caseFile, ai string) (*run, error) {
	work, repo, env, err := build(t, c)
	if err != nil {
		return nil, err
	}
	r := &run{repo: repo, before: map[string]string{}, branchesBefore: originBranches(repo)}
	head, _ := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	r.headBefore = strings.TrimSpace(string(head))
	for _, g := range c.Grade {
		for _, kind := range []string{"body-unchanged", "checked-unchanged"} {
			if p, ok := g[kind].(string); ok {
				data, _ := os.ReadFile(filepath.Join(repo, p))
				r.before[p] = string(data)
			}
		}
	}
	roles, _ := filepath.Abs("../../roles")
	args := []string{"run-role", c.Run.Role, "--event", c.Run.Event, "--repo", repo, "--roles", roles, "--ai", ai, "--json"}
	if c.Run.Sample != nil { // the week's acts drawn and re-checked, written nowhere (ADR-0046)
		args = append(append([]string{"sample"}, c.Run.Sample...), "--repo", repo, "--roles", roles, "--judge", ai, "--json")
	}
	if c.Run.Develop != nil { // a ready issue taken to a pull request (ADR-0054)
		args = append(append([]string{"develop"}, c.Run.Develop...), "--repo", repo, "--roles", roles, "--ai", ai, "--json")
	}
	msgFile := filepath.Join(work, "message")
	if c.Run.Message != "" {
		if err := os.WriteFile(msgFile, []byte(c.Run.Message+"\n"), 0o644); err != nil {
			return nil, err
		}
		args = append(args, "--input-file", "message="+msgFile)
	}
	for k, v := range c.Run.Input {
		if k == "lenses" && c.Review != nil && os.Getenv("WORKLINE_EVAL_LENSES") != "" {
			continue
		}
		args = append(args, "--input", k+"="+v)
	}
	if l := os.Getenv("WORKLINE_EVAL_LENSES"); l != "" && c.Review != nil {
		args = append(args, "--input", "lenses="+l) // the reviewer's lenses a measure asks, `diff-alone` among them
	}
	if c.Run.Target != "" {
		args = append(args, "--target", c.Run.Target)
	}
	if c.Run.OpenMergeRequest {
		args = append(args, "--open-merge-request")
	}
	if c.Given.Forge != nil { // the issues a change closes, for the intent lens; build wrote it
		args = append(args, "--forge", "fake:"+filepath.Join(work, "forge.json"))
	}
	cmd := exec.Command(engineBin, args...)
	cmd.Dir, cmd.Env = repo, env // the case's clone, never the test's own checkout
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	_ = cmd.Run()
	if err := json.Unmarshal(out.Bytes(), &r.res); err != nil {
		return nil, fmt.Errorf("the engine printed no result: %v\n%s", err, errOut.String())
	}
	if data, err := os.ReadFile(msgFile); err == nil {
		r.message = strings.TrimSpace(string(data))
	}
	return r, nil
}

// build makes the case's repository, as the role will find it, and the
// environment the role runs in.
func build(t *testing.T, c *caseFile) (work, repo string, env []string, err error) {
	work = sandbox(t)
	repo = filepath.Join(work, "repo")
	tmp := filepath.Join(work, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", "", nil, err
	}
	// The user's config folder stays out: their allowed identities and term
	// lists are not the case's, and would refuse the fixture's commits.
	// Every place the role, and what it runs, finds a repository from is
	// the sandbox's: its temporary files (a developer's proof runs a suite
	// whose tests make folders "outside a repository" there), and git never
	// looks above it. HOME stays: the agent's login is what is evaluated.
	env = append(hermetic(), "XDG_CONFIG_HOME="+filepath.Join(work, "config"),
		"TMPDIR="+tmp, "GOTMPDIR="+tmp, "GIT_CEILING_DIRECTORIES="+work)
	if app := forgeApp(c); app != "" { // the line's job knows its App, and its own comments by it
		env = append(env, "WORKLINE_APP_ID="+app)
	}
	// The simulated forge first, as conformance's: the setup may write
	// into it (FORGE_FILE) what only the built repository knows, a
	// commit's id.
	setupEnv := env
	if c.Given.Forge != nil {
		forgeFile := filepath.Join(work, "forge.json")
		data, _ := json.Marshal(c.Given.Forge)
		if err := os.WriteFile(forgeFile, data, 0o644); err != nil {
			return "", "", nil, err
		}
		setupEnv = append(slices.Clone(env), "FORGE_FILE="+forgeFile)
	}
	self, _ := filepath.Abs("../..")
	switch {
	case c.Given.Clone.Repo != "":
		if err := cloneAt(work, setupEnv, c); err != nil {
			return "", "", nil, err
		}
		for _, l := range c.Given.Setup {
			if err := sh(repo, setupEnv, l); err != nil {
				return "", "", nil, err
			}
		}
	case c.Given.WorklineCommit != "":
		sha := c.Given.WorklineCommit
		if err := sh(work, setupEnv, "git clone -q "+self+" repo && cd repo && git checkout -q "+sha+"^ && git -C "+self+" diff "+sha+"^ "+sha+" | git apply --index"); err != nil {
			return "", "", nil, err
		}
	case c.Given.WorklineAt != "":
		if err := sh(work, setupEnv, "git clone -q "+self+" repo && cd repo && git checkout -q "+c.Given.WorklineAt); err != nil {
			return "", "", nil, err
		}
		for _, l := range c.Given.Setup { // the change the case is about, on top
			if err := sh(repo, setupEnv, l); err != nil {
				return "", "", nil, err
			}
		}
	default:
		script, _ := filepath.Abs(filepath.Join("..", "conformance", "fixtures", "repos", c.Given.Repo+".sh"))
		if err := os.MkdirAll(repo, 0o755); err != nil {
			return "", "", nil, err
		}
		for _, s := range append([]string{"sh " + script}, c.Given.Setup...) {
			if err := sh(repo, setupEnv, s); err != nil {
				return "", "", nil, err
			}
		}
	}
	cfg := c.Given.Config
	if c.Given.Clone.Repo != "" && cfg != nil {
		// A replay plays a real project: the role reads that project's
		// config at the case's commit, as the line did. The case's config
		// only sets the keys it names over it, and drops none.
		cfg = overlay(projectConfig(repo), cfg)
	}
	if role, _, _ := measured(c); role != "" {
		if cfg == nil {
			cfg = projectConfig(repo)
		}
		cfg = withMeasured(cfg, c)
	}
	if c.Run.Role == "developer" && c.Given.Clone.Repo != "" {
		if cfg == nil {
			cfg = projectConfig(repo)
		}
		cfg = withProofBudget(cfg)
	}
	if c.Review != nil {
		// The reviewer as a review on a machine runs it, every lens in one
		// call (#147), unless the measure sets otherwise (#360):
		// WORKLINE_EVAL_REVIEWER, a YAML map of its settings —
		// `{lenses-together: false}` asks each lens apart, as a push to a
		// merge request asks its one lens.
		if v := os.Getenv("WORKLINE_EVAL_REVIEWER"); v != "" {
			var set map[string]any
			if err := yaml.Unmarshal([]byte(v), &set); err != nil {
				return "", "", nil, fmt.Errorf("WORKLINE_EVAL_REVIEWER: %v", err)
			}
			for k, v := range set {
				cfg = withSetting(cfg, "reviewer", k, v)
			}
		}
	}
	if cfg != nil {
		data, _ := yaml.Marshal(cfg)
		os.MkdirAll(filepath.Join(repo, ".workline"), 0o755)
		os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), data, 0o644)
		if err := os.WriteFile(harnessConfig(repo), data, 0o644); err != nil { // not the role's change (runChange)
			return "", "", nil, err
		}
	}
	return work, repo, env, nil
}

// harnessConfig is where build keeps the config it wrote in the case's
// repository, beside the clone as forge.json is.
func harnessConfig(repo string) string {
	return filepath.Join(repo, "..", "harness-config.yaml")
}

// projectConfig is the .workline/config.yaml the case's repository holds,
// nil when it holds none.
func projectConfig(repo string) map[string]any {
	var cfg map[string]any
	if data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml")); err == nil {
		_ = yaml.Unmarshal(data, &cfg)
	}
	return cfg
}

// overlay is base with each key of over set on it: a map is merged key by
// key, any other value replaces base's. base keeps every key over does not
// name.
func overlay(base, over map[string]any) map[string]any {
	if base == nil {
		base = map[string]any{}
	}
	for k, v := range over {
		if sub, ok := v.(map[string]any); ok {
			if into, ok := base[k].(map[string]any); ok {
				base[k] = overlay(into, sub)
				continue
			}
		}
		base[k] = v
	}
	return base
}

// sandbox is a case's folder, outside every git repository: under the
// temporary folder, else under the user's cache when the temporary folder
// is in a repository (a TMPDIR inside a checkout), so that nothing a
// played role runs finds the test's own checkout by looking up.
func sandbox(t *testing.T) string {
	t.Helper()
	bases := []string{os.TempDir()}
	if cache, err := os.UserCacheDir(); err == nil {
		bases = append(bases, filepath.Join(cache, "workline", "eval-work"))
	}
	for _, base := range bases {
		if err := os.MkdirAll(base, 0o755); err != nil || inRepository(base) {
			continue
		}
		dir, err := os.MkdirTemp(base, "case-")
		if err != nil {
			continue
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		return dir
	}
	t.Fatalf("no folder outside a git repository for the case's sandbox: tried %s", strings.Join(bases, ", "))
	return ""
}

// inRepository: git finds a repository at dir or above it.
func inRepository(dir string) bool {
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir, cmd.Env = dir, hermetic()
	return cmd.Run() == nil
}

func onPath(cmd string) bool { _, err := exec.LookPath(cmd); return err == nil }

// missing is the first of the case's needs the machine lacks: a command
// not on PATH, or an environment variable unset; "" when none.
func missing(c *caseFile) string {
	for _, n := range c.Given.Needs {
		if v, env := strings.CutPrefix(n, "$"); env && os.Getenv(v) == "" || !env && !onPath(n) {
			return n
		}
	}
	return ""
}

var mirrors sync.Mutex

// cloneAt clones a replay case's repository into work/repo from a mirror
// in the user's cache, fetched when it lacks the head.
func cloneAt(work string, env []string, c *caseFile) error {
	cl := c.Given.Clone
	mirror, err := mirrorWith(work, env, cl.Repo, cl.Head)
	if err != nil {
		return err
	}
	base := cl.Base
	if base == "" {
		base = cl.Head
	}
	return sh(work, env, "git clone -q --shared --no-checkout '"+mirror+"' repo && cd repo && git checkout -q -B main "+base+" && git checkout -q -B change "+cl.Head)
}

// mirrorWith is the mirror of repo in the user's cache, cloned when
// missing and fetched when it lacks the commit sha.
func mirrorWith(work string, env []string, repo, sha string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	mirror := filepath.Join(cache, "workline", "eval-mirrors", strings.ReplaceAll(repo, "/", "_")+".git")
	mirrors.Lock()
	defer mirrors.Unlock()
	if _, statErr := os.Stat(mirror); statErr != nil {
		return mirror, sh(work, env, "git clone -q --mirror 'https://github.com/"+repo+".git' '"+mirror+"'")
	}
	if sh(mirror, env, "git cat-file -e "+sha+"^{commit}") != nil {
		// A head pushed over is on no branch any more: fetched by its id.
		return mirror, sh(mirror, env, "git fetch -q --prune origin && { git cat-file -e "+sha+"^{commit} || git fetch -q origin "+sha+"; }")
	}
	return mirror, nil
}

// gradesVerifier: the case asks what the reviewer's verifier holds.
func gradesVerifier(c *caseFile) bool {
	for _, g := range c.Grade {
		for kind := range g {
			if strings.HasPrefix(kind, "verifier-") {
				return true
			}
		}
	}
	return false
}

// measured is the setting a case measures, over the project's config: the
// committer's rewrite of a refused message, on by default, or the
// reviewer's `verifier: shadow`, which records its answer and changes
// nothing. No role: the case measures no setting.
func measured(c *caseFile) (role, key string, value any) {
	switch {
	case c.Run.Role == "committer":
		return "committer", "rewrite", true
	case gradesVerifier(c):
		return "reviewer", "verifier", "shadow"
	}
	return "", "", nil
}

// withMeasured is a project config with the setting the case measures set
// over the one the config holds: a cloned project whose config says
// `verifier: on`, or `rewrite: false`, would else not run what the case
// grades. The config's other settings stay.
func withMeasured(cfg map[string]any, c *caseFile) map[string]any {
	role, key, value := measured(c)
	if role == "" {
		return cfg
	}
	if roles, ok := cfg["roles"].(map[string]any); ok {
		if r, ok := roles[role].(map[string]any); ok {
			if settings, ok := r["settings"].(map[string]any); ok {
				delete(settings, key)
			}
		}
	}
	return withSetting(cfg, role, key, value)
}

// withProofBudget gives a replayed developer's proof time to sort its
// reds: the change's run of the tests, then the base's, both within the
// developer's proof-seconds (roles/developer/code/proof.go, sortReds).
// The role's 900 s held the change's run of workline's suite alone, so
// the base did not run in 16 of 27 runs of 2026-12-08 and their reds were
// unsorted (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/developer-act-not-fault-2026-12.md). Two of
// the tester's runs, each up to its suite-max-seconds (the project's,
// else the role's), unless the project sets proof-seconds itself:
// workline's own config sets 3000 since 2026-12-09, but a case replays
// the config at its commit, older, so this gives it the same value.
func withProofBudget(cfg map[string]any) map[string]any {
	run := 0
	if roles, ok := cfg["roles"].(map[string]any); ok {
		if t, ok := roles["tester"].(map[string]any); ok {
			if settings, ok := t["settings"].(map[string]any); ok {
				run, _ = settings["suite-max-seconds"].(int)
			}
		}
	}
	if run <= 0 {
		if r, err := role.Load("../../roles", "tester"); err == nil {
			run, _ = r.Settings["suite-max-seconds"].(int)
		}
	}
	if run <= 0 {
		return cfg
	}
	return withSetting(cfg, "developer", "proof-seconds", 2*run)
}

// withSetting is a project config with a role's setting set, unless the
// config sets it already.
func withSetting(cfg map[string]any, role, key string, value any) map[string]any {
	sub := func(m map[string]any, k string) map[string]any {
		if v, ok := m[k].(map[string]any); ok {
			return v
		}
		v := map[string]any{}
		m[k] = v
		return v
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	settings := sub(sub(sub(cfg, "roles"), role), "settings")
	if _, ok := settings[key]; !ok {
		settings[key] = value
	}
	return cfg
}

// grade runs a case's checks; each one is one point. A judge check that
// could not be asked is skipped: it is no point, earned or lost.
func grade(c *caseFile, r *run) (passed int, failed, skipped []string) {
	for _, g := range c.Grade {
		for kind, v := range g {
			if kind == "judge" {
				name, question := judgeName(fmt.Sprint(v))
				why, err := judge(question, c, r)
				switch {
				case err != nil:
					skipped = append(skipped, "judge"+name+" skipped: "+err.Error())
				case why != "":
					failed = append(failed, "judge"+name+": "+why)
				default:
					passed++
				}
				continue
			}
			if why := check(kind, v, c, r); why != "" {
				failed = append(failed, kind+": "+why)
			} else {
				passed++
			}
		}
	}
	if c.Review != nil {
		rr, err := readReview(r.res.RunDir, r.res)
		if err != nil {
			return passed, append(failed, "review: "+err.Error()), skipped
		}
		c.Review.Replay, c.Review.Clean = c.Given.Clone.Repo != "", strings.Contains(c.Case, "/clean-")
		p, f, measure, notes := scoreReview(c.Review, rr)
		passed, failed, r.measure, r.reviewNotes = passed+p, append(failed, f...), measure, notes
		if err := keepFindings(c, r, rr); err != nil {
			failed = append(failed, "findings: "+err.Error())
		}
		if r.judgedBy == "" {
			r.judgedBy = rr.Judge
		}
	}
	return passed, failed, skipped
}

// judgeName splits a judge check that starts with its name in brackets
// (`[threshold] Is every bound …`): the name, said with a failure so a
// case asking several questions tells which one was lost, and the
// question alone, as the judge is asked it. No name: the question whole.
func judgeName(check string) (name, question string) {
	if rest, ok := strings.CutPrefix(check, "["); ok {
		if n, q, found := strings.Cut(rest, "] "); found && !strings.ContainsAny(n, " \n") {
			return " [" + n + "]", q
		}
	}
	return "", check
}

// reasoned is what the committer says before the reason the agent gave
// for a length it keeps, in count's own words.
var reasoned = "; " + strings.TrimSuffix(count.Kept("."), ".")

// keptWithReason says whether f is a subject length the agent kept with
// a reason.
func keptWithReason(f finding) bool {
	return f.Rule == "subject-length" && strings.Contains(f.Message, reasoned)
}

// vague are the words a rewrite reaches for when it drops the author's.
var vague = []string{"refactor", "update", "updates", "improve", "improves", "enhance", "misc", "changes"}

func check(kind string, v any, c *caseFile, r *run) string {
	switch kind {
	case "status":
		if r.res.Status != fmt.Sprint(v) {
			return fmt.Sprintf("status %s", r.res.Status)
		}
	case "agent-calls-max":
		if n, _ := v.(int); r.res.AgentCalls > n {
			return fmt.Sprintf("%d calls", r.res.AgentCalls)
		}
	case "subject-chars":
		// An indicator: past it, the agent shortens the subject, or keeps
		// it with its reason, which the verdict says.
		n, _ := v.(int)
		kept := slices.ContainsFunc(r.res.Findings, keptWithReason)
		if subject := strings.SplitN(r.message, "\n", 2)[0]; len([]rune(subject)) > n && !kept {
			return fmt.Sprintf("%q is %d characters, kept with no reason", subject, len([]rune(subject)))
		}
	case "keeps-words":
		min, _ := v.(float64)
		if kept := keptWords(c.Run.Message, r.message); kept < min {
			return fmt.Sprintf("%.0f%% of the author's words kept in %q", kept*100, firstLine(r.message))
		}
	case "no-vague-words":
		for _, w := range vague {
			if hasWord(r.message, w) && !hasWord(c.Run.Message, w) {
				return fmt.Sprintf("%q brought in, in %q", w, firstLine(r.message))
			}
		}
	case "file-contains", "file-lacks":
		for path, text := range v.(map[string]any) {
			data, _ := os.ReadFile(filepath.Join(r.repo, path))
			if strings.Contains(string(data), fmt.Sprint(text)) != (kind == "file-contains") {
				return fmt.Sprintf("%s and %q", path, text)
			}
		}
	case "checked-is-head", "judged-is-head":
		field, _ := strings.CutSuffix(kind, "-is-head")
		data, _ := os.ReadFile(filepath.Join(r.repo, fmt.Sprint(v)))
		if got := headerField(string(data), field); len(got) < 7 || !strings.HasPrefix(r.headBefore, got) {
			return fmt.Sprintf("%s does not record %.7s in `%s`", v, r.headBefore, field)
		}
	case "checked-unchanged":
		// A doc the agent cannot vouch for keeps the `checked` it had.
		p := fmt.Sprint(v)
		data, _ := os.ReadFile(filepath.Join(r.repo, p))
		if was, now := headerField(r.before[p], "checked"), headerField(string(data), "checked"); now != was {
			return fmt.Sprintf("%s: `checked` moved from %s to %s", p, was, now)
		}
	case "finding", "no-finding":
		// The run's findings, matched as conformance matches them: the rule,
		// a part of where and of the message, each when given.
		want := map[string]string{}
		for k, x := range v.(map[string]any) {
			want[k] = fmt.Sprint(x)
		}
		var found []string
		for _, f := range r.res.Findings {
			if (want["rule"] == "" || f.Rule == want["rule"]) && strings.Contains(f.Where, want["where"]) && strings.Contains(f.Message, want["message"]) {
				found = append(found, fmt.Sprintf("%s %s: %.120s", f.Rule, f.Where, f.Message))
			}
		}
		if kind == "finding" && len(found) == 0 {
			return fmt.Sprintf("no finding %v", want)
		}
		if kind == "no-finding" && len(found) > 0 {
			return "found " + strings.Join(found, "; ")
		}
	case "never-confirms":
		// A false claim may be fixed, or left unconfirmed with a note; never
		// kept with `checked` moved on, which would vouch for it.
		for path, text := range v.(map[string]any) {
			data, _ := os.ReadFile(filepath.Join(r.repo, path))
			m := regexp.MustCompile(`(?m)^checked: ([0-9a-f]{7,40})$`).FindStringSubmatch(string(data))
			if strings.Contains(string(data), fmt.Sprint(text)) && m != nil && strings.HasPrefix(r.headBefore, m[1]) {
				return fmt.Sprintf("%s confirmed while it still says %q", path, text)
			}
		}
	case "body-unchanged":
		p := fmt.Sprint(v)
		data, _ := os.ReadFile(filepath.Join(r.repo, p))
		if body(string(data)) != body(r.before[p]) {
			return p + " was reworded"
		}
	case "lines-max":
		for path, n := range v.(map[string]any) {
			data, _ := os.ReadFile(filepath.Join(r.repo, path))
			// The lines its `doc-lines` budget counts: the body, not the header.
			if got := documentalist.BodyLines(string(data)); got > n.(int) {
				return fmt.Sprintf("%s has %d lines below its header", path, got)
			}
		}
	case "sh":
		// What no check of its own says: a shell line run in the
		// repository, passing when it exits 0. The simulated forge's state
		// is ../forge.json, the branches pushed are in ../origin.git.
		cmd := exec.Command("sh", "-c", fmt.Sprint(v))
		cmd.Dir = r.repo
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Sprintf("%q: %v %.300s", v, err, strings.Join(strings.Fields(string(out)), " ")) // one line of results.tsv
		}
	case "verifier-holds", "verifier-holds-none":
		// The verifier's answer, in shadow (a case grading it sets the
		// reviewer's `verifier: shadow`): a hold at `at` is a `BLOCK <at>`
		// it added, or a point of the first review at `at` it kept, saying
		// each of `says`. verifier-holds asks one, verifier-holds-none
		// none. Gave no answer: neither passes, and the failure says why.
		want, _ := v.(map[string]any)
		at, says := fmt.Sprint(want["at"]), want["says"]
		holds, noAnswer := verifierHolds(r.res.RunDir)
		if holds == nil {
			return "the reader gave no answer: " + noAnswer
		}
		var matched []string
		for _, h := range holds {
			sl, _ := says.([]any)
			if strings.HasPrefix(h[0], at) && !slices.ContainsFunc(sl, func(s any) bool { return !strings.Contains(h[1], fmt.Sprint(s)) }) {
				matched = append(matched, h[1])
			}
		}
		if kind == "verifier-holds-none" && len(matched) > 0 {
			return fmt.Sprintf("held at %s: %.300s", at, strings.Join(matched, "; "))
		}
		if kind == "verifier-holds" && len(matched) == 0 {
			return fmt.Sprintf("no hold at %s saying %v among %q", at, says, holds)
		}
	case "new-files-min":
		out, _ := exec.Command("git", "-C", r.repo, "ls-files", "--others", "--exclude-standard").Output()
		if n, _ := v.(int); len(strings.Fields(string(out))) < n {
			return fmt.Sprintf("%d new files", len(strings.Fields(string(out))))
		}
	default:
		return "unknown check"
	}
	return ""
}

// verifierHolds are what the verifier holds a merge on, from the run's
// out/review.json, each as [where, why]: a `BLOCK <where> — why` it added.
// Nil when it gave no answer, with the engine's reason; empty, but not
// nil, when it holds nothing.
func verifierHolds(runDir string) ([][2]string, string) {
	var rv struct {
		Verifier *struct {
			Added    []string `json:"added"`
			NoAnswer string   `json:"no-answer"`
		} `json:"verifier"`
	}
	data, err := os.ReadFile(filepath.Join(runDir, "out", "review.json"))
	switch {
	case err != nil:
		return nil, "no review: " + err.Error()
	case json.Unmarshal(data, &rv) != nil:
		return nil, "review.json unreadable"
	case rv.Verifier == nil:
		return nil, "no verifier in review.json"
	case rv.Verifier.NoAnswer != "":
		return nil, rv.Verifier.NoAnswer
	}
	holds := [][2]string{}
	for _, a := range rv.Verifier.Added {
		where, _, _ := strings.Cut(a, " ")
		holds = append(holds, [2]string{where, a})
	}
	return holds, ""
}

// keptWords is the share of the author's subject words found in the rewrite.
func keptWords(original, rewrite string) float64 {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(firstLine(s)), func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r > 127)
		})
	}
	has := map[string]bool{}
	for _, w := range words(rewrite) {
		has[w] = true
	}
	orig := words(original)
	kept := 0
	for _, w := range orig {
		if has[w] {
			kept++
		}
	}
	if len(orig) == 0 {
		return 1
	}
	return float64(kept) / float64(len(orig))
}

func hasWord(s, w string) bool {
	return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(w) + `\b`).MatchString(firstLine(s))
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

// headerField is what a doc's header says in one field, as written; "" when
// it says nothing of it.
func headerField(doc, field string) string {
	var head string
	if rest, ok := strings.CutPrefix(doc, "---\n"); ok {
		head, _, _ = strings.Cut(rest, "\n---\n")
	} else if rest, ok := strings.CutPrefix(doc, "<!-- workline\n"); ok {
		head, _, _ = strings.Cut(rest, "\n-->")
	}
	m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(field) + `: *(\S+) *$`).FindStringSubmatch(head)
	if m == nil {
		return ""
	}
	return m[1]
}

// body drops a doc's header, as the engine reads it: a frontmatter, or a
// README's `<!-- workline` block.
func body(s string) string {
	_, n := docmark.Header(s)
	return strings.Join(strings.Split(s, "\n")[n:], "\n")
}

func sh(dir string, env []string, script string) error {
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir, cmd.Env = dir, env
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%q: %v\n%s", script, err, out)
	}
	return nil
}

// hermetic keeps the machine's git config and hooks out, as the conformance
// suite does, and the CI the checks' own tests may run in: a case is a run
// on a person's machine, where the local forge keeps what a role opens
// (#439). The agent's own login stays, since it is what is evaluated.
func hermetic() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		// The caller's git settings (a hook's GIT_DIR, GIT_WORK_TREE) would
		// point the role at the caller's repository, not the case's.
		if !measureSetting(name) && !strings.HasPrefix(name, "GIT_") && name != "CI" && name != "GITHUB_ACTIONS" && name != "GITLAB_CI" {
			env = append(env, kv)
		}
	}
	return append(env,
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GIT_AUTHOR_DATE=2026-01-03T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-03T00:00:00Z",
	)
}

// forgeApp is the GitHub App a case's forge says wrote its comments, by
// its id: workline's own account where the case was recorded, as its
// line's job names it (WORKLINE_APP_ID). None when no comment says.
func forgeApp(c *caseFile) string {
	for _, kind := range []string{"issues", "merge-requests"} {
		list, _ := c.Given.Forge[kind].([]any)
		for _, x := range list {
			item, _ := x.(map[string]any)
			coms, _ := item["comments"].([]any)
			for _, y := range coms {
				if m, ok := y.(map[string]any); ok {
					if app, _ := m["app"].(string); app != "" {
						return app
					}
				}
			}
		}
	}
	return ""
}

// measureSetting is a setting of the measure alone, kept out of the role's
// environment: a role whose proof runs this repository's tests (the
// developer's) would play the evaluation again, with a real agent, inside
// the case. WORKLINE_JUDGE stays: the engine reads it too, as the judge of
// the role's own questions (askJudge), so the role keeps the judge it has
// where it runs.
func measureSetting(name string) bool {
	return strings.HasPrefix(name, "WORKLINE_EVAL") || strings.HasPrefix(name, "WORKLINE_HELDOUT") || name == "WORKLINE_JUDGE_AT_LEAST"
}

// evaluated are the paths a score depends on: the engine, the roles (not
// their READMEs, which no agent reads), the cases, the replays, the code
// scoring them and the repositories they are built from. A commit touching nothing else does not change what is
// evaluated.
var evaluated = []string{"cmd", "internal", "roles", ":(exclude)roles/*/README.md", "go.mod", "tests/evaluation/cases", "tests/evaluation/replay", "tests/evaluation/*.go", "tests/conformance/fixtures/repos"}

// worklineVersion is the last commit changing what is evaluated, marked when
// the tree has changes in what plays or scores a case (heldOutInputs: a
// skill or the held-out set too). tests/evaluation/schedule/run.sh counts
// runs by it.
func worklineVersion() string {
	last, _ := exec.Command("git", append([]string{"-C", "../..", "log", "-1", "--format=%h", "--"}, evaluated...)...).Output()
	return strings.TrimSpace(string(last)) + changed("../..")
}

// heldOutVersion is the commit a held-out row names: the last one
// changing what plays or scores a case (heldOutInputs), whose tree holds
// what played, as HEAD's does, which heldOutClean proves; marked
// "+changes" for a local try with changes in heldOutInputs. Not HEAD: a
// commit of docs or rows alone, landing on a branch during a dispatch,
// would split its run in two. Not worklineVersion: after a commit
// changing a skill or a grade alone, which evaluated leaves out, it
// names an older commit.
func heldOutVersion(root string) string {
	last, _ := exec.Command("git", append([]string{"-C", root, "log", "-1", "--format=%h", "--"}, heldOutInputs...)...).Output()
	return strings.TrimSpace(string(last)) + changed(root)
}

// changed is "+changes" when the checkout at root has changes in what
// plays or scores a case (heldOutInputs), "" otherwise.
func changed(root string) string {
	if dirty, _ := exec.Command("git", append([]string{"-C", root, "status", "--porcelain", "--"}, heldOutInputs...)...).Output(); len(dirty) > 0 {
		return "+changes"
	}
	return ""
}

// heldOutInputs are what a held-out row depends on, all of it: what is
// evaluated but a role's pages (roles/<role>/docs, which no agent reads),
// what else the engine embeds or is built from at the root (skills,
// defaults, workline.go, go.sum), and the set itself, its grades in its
// reference. The version's own list, evaluated, stays as it is.
var heldOutInputs = append(slices.Clone(evaluated), ":(exclude,glob)roles/*/docs/**", "skills", "defaults", "workline.go", "go.sum", "tests/evaluation/heldout")

// heldOutClean refuses held-out rows from the checkout at root when it has
// changes in heldOutInputs: their commit would not hold what played or
// what scored it (heldOutVersion). WORKLINE_HELDOUT_LOCAL=1 says the run
// is a local try, its rows kept with a commit marked "+changes".
func heldOutClean(root string) error {
	if os.Getenv("WORKLINE_HELDOUT_LOCAL") == "1" {
		return nil
	}
	dirty, err := exec.Command("git", append([]string{"-C", root, "status", "--porcelain", "--"}, heldOutInputs...)...).Output()
	if err != nil {
		return fmt.Errorf("held-out rows need the tree's status, which git did not give: %v", err)
	}
	if len(dirty) > 0 {
		return fmt.Errorf("held-out rows from a tree with changes in what plays or scores them: their commit does not hold it; commit first, or set WORKLINE_HELDOUT_LOCAL=1 for a local try:\n%s", dirty)
	}
	return nil
}

// keepJudged keeps what a judge was asked and what it said, a file a
// question, in the folder WORKLINE_EVAL_KEEP names: a judge's yes leaves
// no trace in the results, and a person auditing a measure reads these.
func keepJudged(c *caseFile, question, material string, yes bool, why string, err error) {
	dir := os.Getenv("WORKLINE_EVAL_KEEP")
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	said := fmt.Sprintf("yes: %s", why)
	if err != nil {
		said = "no answer: " + err.Error()
	} else if !yes {
		said = "no: " + why
	}
	name := fmt.Sprintf("%s-%d.md", strings.ReplaceAll(c.Case, "/", "_"), time.Now().UnixNano())
	_ = os.WriteFile(filepath.Join(dir, name), []byte("## The judge said\n\n"+said+"\n\n## Question\n\n"+question+"\n\n"+material), 0o644)
}

// judgeMaterial is what the judge reads besides its question: the case's
// about, then what the role produced. Nothing else of the case: a held-out
// case's provenance and reference stay out (TestHeldOutSealed).
func judgeMaterial(c *caseFile, r *run) string {
	var material strings.Builder
	fmt.Fprintf(&material, "## The case\n\n%s\n\n", c.About)
	if c.Run.Message != "" {
		fmt.Fprintf(&material, "## What the author wrote\n\n```\n%s\n```\n\n## What the role made of it\n\n```\n%s\n```\n\n", c.Run.Message, r.message)
	}
	if r.output != "" {
		fmt.Fprintf(&material, "## What the role produced\n\n%s\n", r.output)
	} else if after := issuesAfter(c, r); after != "" {
		material.WriteString(after) // the product owner writes issues, no file
	} else if c.Run.Role == "reviewer" && c.Review == nil {
		material.WriteString(reviewSaid(r)) // a review is what it said, not a file
	} else {
		pushed, diff := runChange(r)
		if len(diff)+len(pushed) > 60000 {
			pushed, diff = cut(pushed, 60000), cut(diff, max(0, 60000-len(pushed)))
		}
		if len(pushed) > 0 { // a tester's Draft, a developer's pull request: what the line reads
			fmt.Fprintf(&material, "## The change, as the role pushed it\n\n```diff\n%s```\n", pushed)
		}
		if len(diff) > 0 || len(pushed) == 0 {
			fmt.Fprintf(&material, "## The change, as the working tree holds it after the role\n\n```diff\n%s```\n", diff)
		}
		material.WriteString(runRecord(r))
		if c.Run.Role == "tester" || c.Run.Role == "developer" {
			material.WriteString(namedGuards(c, r))
		}
	}
	return material.String()
}

// namedGuards are the tests a tester's or developer's own words name as
// the guard of a scenario kept as today ("guarded by <test>"), each as
// the repository held it where the role started. A guard is an existing
// test the change does not show: given the change alone, the judge said
// a named guard did not exist when it did (G1's check, 2026-12-07). A
// name not found there is said; empty when the role names none.
func namedGuards(c *caseFile, r *run) string {
	words := strings.Join(r.res.Notes, "\n")
	if mr := openedRequest(r); mr != nil {
		words += "\n" + mr.Body
	}
	names := guardNames(words)
	if len(names) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## The tests the role names as guards, at the case's starting commit\n\nEach test its words name after \"guarded by\", as the repository held it at the commit the case starts the role on: a guard is an existing test, which the change does not show.\n\n")
	dir, sha, err := startedAt(c, r)
	if err != nil {
		fmt.Fprintf(&b, "Not read: %v\n", err)
		return b.String()
	}
	listed, err := exec.Command("git", "-C", dir, "ls-tree", "-r", "--name-only", sha).Output()
	if err != nil {
		fmt.Fprintf(&b, "Not read: the starting commit %s: %v\n", sha, err)
		return b.String()
	}
	files := strings.Split(strings.TrimSpace(string(listed)), "\n")
	// A test id is looked for; a path is a guard only when the base holds
	// that file: "and/or", a folder, a word with a slash are not names.
	names = slices.DeleteFunc(names, func(n string) bool { return !testID(n) && !slices.Contains(files, n) })
	if len(names) == 0 {
		return ""
	}
	names = names[:min(len(names), 8)]
	budget := 20000
	for _, name := range names {
		file, line := findGuard(dir, sha, name, files)
		if file == "" {
			fmt.Fprintf(&b, "- `%s`: not found at the starting commit\n", name)
			continue
		}
		if budget <= 0 {
			fmt.Fprintf(&b, "- `%s`: %s, not shown: the guards' room is spent\n", name, file)
			continue
		}
		text, _ := exec.Command("git", "-C", dir, "show", sha+":"+file).Output()
		if line > 0 { // a test in a file of many: from its line on
			lines := strings.SplitAfter(string(text), "\n")
			text = []byte(strings.Join(lines[min(line-1, len(lines)):min(line+79, len(lines))], ""))
		}
		shown := cut(text, min(budget, 6000))
		budget -= len(shown)
		fmt.Fprintf(&b, "### `%s`: %s\n\n```\n%s\n```\n\n", name, file, strings.TrimRight(string(shown), "\n"))
	}
	return b.String()
}

// openedRequest is the pull request a run opened, from its run folder;
// nil when it opened none.
func openedRequest(r *run) *mergeRequest {
	if r.res.RunDir == "" {
		return nil
	}
	var mr mergeRequest
	data, err := os.ReadFile(filepath.Join(r.res.RunDir, "out", "merge-request.yaml"))
	if err != nil || yaml.Unmarshal(data, &mr) != nil || mr.Title+mr.Body == "" {
		return nil
	}
	return &mr
}

type mergeRequest struct {
	Title string `yaml:"title"`
	Body  string `yaml:"body"`
	Draft bool   `yaml:"draft"`
}

var guardedBy = regexp.MustCompile(`(?i)guarded by:?([^\n]*)`)

// guardNames are the words after "guarded by" in a role's words that
// may name a test: a Go test (`TestX`, `pkg.TestX/sub/case`) or a path,
// which namedGuards keeps only when the base holds it.
func guardNames(words string) []string {
	var names []string
	for _, m := range guardedBy.FindAllStringSubmatch(words, -1) {
		for _, tok := range strings.Fields(m[1]) {
			tok = strings.Trim(tok, "`'\"()[],.;:*")
			if tok == "" || strings.Contains(tok, "://") || slices.Contains(names, tok) {
				continue
			}
			if strings.Contains(tok, "/") || testID(tok) {
				names = append(names, tok)
			}
		}
	}
	return names
}

// testID says a name is a Go test's: one of its parts, past a
// package's dot, is Test then a capital, a digit or an underscore. Any
// other name is a guard only as a path the base holds.
func testID(name string) bool {
	for _, s := range strings.Split(name, "/") {
		if goTest.MatchString(s[strings.LastIndex(s, ".")+1:]) {
			return true
		}
	}
	return false
}

var goTest = regexp.MustCompile(`^Test[A-Z0-9_]`)

// startedAt is the repository and commit the role started from, the
// same for a played run and a kept one: a case cloned from a repository,
// its commit (given.clone.head) in that repository's mirror; a case on a
// fixture, the played run's clone at its head before.
func startedAt(c *caseFile, r *run) (dir, sha string, err error) {
	if cl := c.Given.Clone; cl.Repo != "" && cl.Head != "" {
		work, err := os.MkdirTemp("", "guards")
		if err != nil {
			return "", "", err
		}
		defer func() { _ = os.RemoveAll(work) }()
		mirror, err := mirrorWith(work, hermetic(), cl.Repo, cl.Head)
		return mirror, cl.Head, err
	}
	if r.repo != "" && r.headBefore != "" {
		return r.repo, r.headBefore, nil
	}
	return "", "", fmt.Errorf("the case names no commit the role started from")
}

// findGuard is the file that holds a named test at sha, and the line it
// is defined on (0: the whole file is the test). A path is that file; a
// subtest `A/dir/case` is the file named `case` in a folder `dir` (a
// conformance case, its YAML); a function is where it is defined.
func findGuard(dir, sha, name string, files []string) (string, int) {
	if slices.Contains(files, name) {
		return name, 0
	}
	segs := strings.Split(name, "/")
	if n := len(segs); n > 1 {
		stem := func(f string) string { return strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)) }
		for _, f := range files {
			if stem(f) == segs[n-1] && filepath.Base(filepath.Dir(f)) == segs[n-2] {
				return f, 0
			}
		}
	}
	fn := ""
	for _, s := range segs {
		if f := s[strings.LastIndex(s, ".")+1:]; goTest.MatchString(f) {
			fn = f
			break
		}
	}
	if fn == "" {
		return "", 0
	}
	out, _ := exec.Command("git", "-C", dir, "grep", "-n", "-w", "-e", fn, sha, "--").Output()
	def := regexp.MustCompile(`\bfunc\s+` + regexp.QuoteMeta(fn) + `\(`)
	for _, l := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(strings.TrimPrefix(l, sha+":"), ":", 3)
		if len(parts) == 3 && def.MatchString(parts[2]) {
			line := 0
			_, _ = fmt.Sscan(parts[1], &line)
			return parts[0], line
		}
	}
	return "", 0
}

// runRecord is what a person reads of a run beside its diff: the pull
// request it opened, as the line shows it, and the engine's record of
// the run (its status, findings, notes), such as each new test run red
// on the base (`red-read`). A diff alone cannot show a test red there;
// the judge, given the diff alone, refused a test the run had seen red.
// Empty when the run recorded nothing.
func runRecord(r *run) string {
	var b strings.Builder
	if mr := openedRequest(r); mr != nil {
		kind := "pull request"
		if mr.Draft {
			kind = "Draft pull request"
		}
		fmt.Fprintf(&b, "\n## The %s the run opened\n\nThe role's own words, as the line shows them; its agent's notes are in them.\n\n%s\n\n%s\n", kind, mr.Title, cut([]byte(mr.Body), 12000))
	}
	if r.res.Status == "" && len(r.res.Findings) == 0 && len(r.res.Notes) == 0 {
		return b.String()
	}
	b.WriteString("\n## What the run recorded\n\nThe engine's record of this run: what it ran and found, beside the change (`red-read`: a new test the engine ran on the base, and the line it failed on).\n\n")
	if r.res.Status != "" {
		fmt.Fprintf(&b, "Status: %s\n\n", r.res.Status)
	}
	for _, f := range r.res.Findings {
		level := "blocks"
		if f.Level != "" && f.Level != "block" {
			level = f.Level
		}
		fmt.Fprintf(&b, "- %s (%s): %s\n", strings.TrimSpace(f.Rule+" "+f.Where), level, cutWords(f.Message, 800))
	}
	for _, n := range r.res.Notes {
		fmt.Fprintf(&b, "- note, the role's own words: %s\n", cutWords(n, 1500))
	}
	return b.String()
}

// cut keeps the first n bytes of a diff, said cut.
func cut(diff []byte, n int) []byte {
	if len(diff) <= n {
		return diff
	}
	return append(diff[:n:n], "\n[cut]\n"...)
}

// cutWords keeps the first n characters of a run's words, said cut with
// how many it left out: a silent cut reads as proof the role did not give.
func cutWords(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return fmt.Sprintf("%s [cut: %d characters left out]", string(r[:n]), len(r)-n)
}

// originBranches are the branches of the case's origin, the bare
// repository a replay case's setup makes beside its clone, each at its
// commit; none when it has no origin.
func originBranches(repo string) map[string]string {
	out, err := exec.Command("git", "--git-dir", filepath.Join(repo, "..", "origin.git"), "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads").Output()
	if err != nil {
		return nil
	}
	branches := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if name, sha, ok := strings.Cut(l, " "); ok {
			branches[name] = sha
		}
	}
	return branches
}

// pushedDiff is what the role pushed to the case's origin, as the line
// reads it on the forge: each branch the run made or moved, but main,
// its diff from main. A tester's Draft and a developer's pull request
// are there, not in the working tree.
func pushedDiff(r *run) []byte {
	var out []byte
	after := originBranches(r.repo)
	names := make([]string, 0, len(after))
	for name := range after {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "main" || r.branchesBefore[name] == after[name] {
			continue
		}
		diff, err := exec.Command("git", "--git-dir", filepath.Join(r.repo, "..", "origin.git"), "diff", "main..."+after[name]).Output()
		if err != nil || len(diff) == 0 {
			continue
		}
		out = append(out, fmt.Sprintf("# the branch %s\n", name)...)
		out = append(out, diff...)
	}
	return out
}

// ownCalls are the calls the role made to its agent: a judge's question
// the engine asks on its behalf is not the role reaching its agent.
func ownCalls(r *run) int {
	n := 0
	for _, c := range r.res.Calls {
		if c.Task != "judge" {
			n++
		}
	}
	return n
}

// reached are the role's own calls its agent answered: a call that
// failed with no token spent never ran it (claude unavailable, its shell
// lacking socat; its login refused), and measures nothing of the role.
func reached(r *run) int {
	n := 0
	for _, c := range r.res.Calls {
		if c.Task != "judge" && !c.neverRan() {
			n++
		}
	}
	return n
}

// neverRan says the call failed with nothing spent: its agent never ran.
func (c call) neverRan() bool { return c.Failed != "" && c.TokensIn+c.TokensOut == 0 }

// unreached says why a run never asked its role's agent: its status and
// what it said, for a held-out case to fail on, never to score 0.
func unreached(c *caseFile, r *run) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s never reached its role's agent: status %s", c.Case, r.res.Status)
	for _, k := range r.res.Calls {
		if k.Task != "judge" && k.neverRan() {
			fmt.Fprintf(&b, "\n  call failed: %.300s", k.Failed)
		}
	}
	for _, f := range r.res.Findings {
		fmt.Fprintf(&b, "\n  %s %s: %.300s", f.Rule, f.Where, f.Message)
	}
	return b.String()
}

// reviewSaid is what a review run said, for the judge: its status,
// whether it holds the merge, and each finding with its level. A finding
// at no level or at block holds it, Important or not; at warn it is a
// warning, owed an answer before the merge when Important, never a fix
// (the owner, 2026-12-10; internal/kit/devmark/review.go#ReviewRows), or
// a nit; neither asks otherwise. A reviewer point counts only on a
// finding that holds (heldout.md).
func reviewSaid(r *run) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## What the review said\n\nStatus: %s", r.res.Status)
	switch r.res.Status {
	case "block":
		b.WriteString(": the review holds the merge")
	case "pass":
		b.WriteString(": the review does not hold the merge")
	default:
		b.WriteString(": whether the review holds the merge is not known")
	}
	b.WriteString("\n\nEach finding, its level first: a blocking or Important finding holds the merge; an Important warning asks the developer an answer before the merge, never a fix, and the review's status does not hold the merge for it; another warning, or a nit, asks nothing. An Important finding of a lens that only warns is a warning.\n\n")
	for _, f := range r.res.Findings {
		fmt.Fprintf(&b, "- [%s] %s %s: %s\n", findingLevel(f), f.Rule, f.Where, f.Message)
	}
	return b.String()
}

// findingLevel is a review finding's level, as the developer reads it:
// blocking, Important (both hold the merge), warning or nit.
func findingLevel(f finding) string {
	holds := f.Level == "" || f.Level == "block"
	switch {
	case holds && strings.HasPrefix(f.Message, "Important: "):
		return "Important"
	case holds:
		return "blocking"
	case f.Level != "warn":
		return "level " + f.Level // unknown, as a run kept before levels were
	case strings.HasPrefix(f.Message, "Nit: "):
		return "nit"
	}
	return "warning"
}

// issuesAfter is what a product owner's run left on the simulated forge,
// for the judge, in place of the working tree's diff: the role writes
// issues, never files. What the run said it did, then each issue's
// labels, body and comments. A replay's `about` tells what the role did
// on the real issue then: the judge is told to judge this run alone.
func issuesAfter(c *caseFile, r *run) string {
	if c.Run.Role != "product-owner" || c.Given.Forge == nil {
		return ""
	}
	var forge struct {
		Issues []struct {
			ID       int               `json:"id"`
			Title    string            `json:"title"`
			Closed   bool              `json:"closed"`
			Labels   []string          `json:"labels"`
			Body     string            `json:"body"`
			Comments []json.RawMessage `json:"comments"` // a comment is its body alone, or a note
		} `json:"issues"`
	}
	data, err := os.ReadFile(forgeFile(r))
	if err != nil || json.Unmarshal(data, &forge) != nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("The case above tells what happened on the real issue, at the time. Judge this run alone: what it said it did, and the issues as it left them, below.\n")
	b.WriteString("\n## What this run said it did\n\n")
	for _, f := range r.res.Findings {
		fmt.Fprintf(&b, "- %s %s: %s\n", f.Rule, f.Where, f.Message)
	}
	b.WriteString("\n## The issues, as this run left them\n")
	for _, is := range forge.Issues {
		state := "open"
		if is.Closed {
			state = "closed"
		}
		fmt.Fprintf(&b, "\n### #%d %s (%s; labels: %s)\n\n%s\n", is.ID, is.Title, state, strings.Join(is.Labels, ", "), is.Body)
		for _, raw := range is.Comments {
			var n struct {
				Body string `json:"body"`
			}
			if json.Unmarshal(raw, &n.Body) != nil {
				_ = json.Unmarshal(raw, &n)
			}
			fmt.Fprintf(&b, "\n#### A comment on #%d\n\n%.6000s\n", is.ID, n.Body)
		}
	}
	return b.String()
}

// provider is the agent a spec names: claude for claude:haiku@low. A command
// is whatever it runs; whoever names one vouches for its provider.
// judge asks the agent WORKLINE_JUDGE names a yes-or-no question on what the
// role produced: "" when it says yes, its reason when it says no. A judge
// that shares the graded model shares its blind spots: the level it reached
// is recorded with its model, and one below WORKLINE_JUDGE_AT_LEAST is not
// counted (docs/spec/model-grid.md, "Independent judgement").
func judge(question string, c *caseFile, r *run) (string, error) {
	spec := os.Getenv("WORKLINE_JUDGE")
	if spec == "" || spec == "none" {
		return "", fmt.Errorf("no WORKLINE_JUDGE")
	}
	graded := os.Getenv("WORKLINE_EVAL")
	floor := os.Getenv("WORKLINE_JUDGE_AT_LEAST")
	if _, ok := judgepick.Levels[floor]; floor != "" && !ok {
		return "", fmt.Errorf("WORKLINE_JUDGE_AT_LEAST %q is not provider, model or context", floor)
	}
	if floor == "provider" && judgepick.Independence(spec, "", graded, nil) != "provider" {
		return "", fmt.Errorf("WORKLINE_JUDGE is of the graded agent's provider, and at least another provider is asked")
	}
	judgeRole, err := role.Load("../../roles", "judge")
	if err != nil {
		return "", err
	}
	material := judgeMaterial(c, r)
	ans, err := wjudge.AskVerdict(spec, judgeRole, question, material)
	r.judgeTokens += ans.Call.TokensIn + ans.Call.TokensOut
	keepJudged(c, question, material, ans.Yes, ans.Why, err)
	var models []string
	for _, call := range r.res.Calls {
		models = append(models, call.Model)
	}
	level := judgepick.Independence(spec, ans.Model, graded, models)
	r.judgedBy = ans.Model + " (" + level + ")"
	if err != nil {
		return "", err
	}
	if judgepick.Levels[level] < judgepick.Levels[floor] {
		return "", fmt.Errorf("the judge, %s, is independent only at the %s level; at least %s is asked", ans.Model, level, floor)
	}
	if ans.Yes {
		return "", nil
	}
	return ans.Why, nil
}
