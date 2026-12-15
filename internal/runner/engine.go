// Package runner runs one role once: check, prepare, propose, judge, apply
// (docs/spec/role-contract.md, "One run").
package runner

import (
	"errors"
	"fmt"
	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/runner/worktree"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// Options describe one run.
type Options struct {
	Repo      string            // repository the role works on
	RolesDir  string            // folder holding the roles
	Role      string            // role name
	Event     string            // event the role runs on
	AI        string            // agent spec, see agent.Parse; empty = the project's setting
	DefaultAI string            // used when neither AI nor the project says (the user's own default)
	Inputs    map[string]string // name -> value, written to in/input/<name>
	Targets   map[string]string // name -> file an intention writes back to (e.g. the hook's message file)

	Forge  string        // forge spec, see forge.Open; empty = the project's `forge` setting
	Target *forge.Target // the issue or merge request comments and labels go on
	// Branch is the one the targeted merge request comes from, when the job
	// knows it without the forge (a CI job without the forge's token); else
	// the forge is asked. Its branch tells a release tool's (docs/adr/0017-the-release-manager.md).
	Branch string
	Scope  []string // paths the task is about; a patch outside is refused
	// NoApply stops after judging: the proposals and what apply needs are kept
	// in the run folder, for `workline apply` in another job holding the token.
	NoApply bool
	// OpenMergeRequest puts what the patches wrote on a branch of the role's,
	// and opens a merge request for it, or updates the one open (docs/adr/0006-gardening-opens-one-merge-request-per-task.md).
	OpenMergeRequest bool
	// Command names the command run, for the message of a missing forge
	// (default: the option --open-merge-request).
	Command string
	// DryRun: on `release`, the line's dry run (`--dry-run`, docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md):
	// every step run with no agent, nothing applied, what would hold the
	// release said, none of it blocking. The line's; a role never sees it.
	DryRun bool
	// ReleaseWait: on the release, how long the line waits for the checks
	// not done on the tip it is cut from (`--release-wait`, #640), then
	// reads them again; none, it reads them once.
	ReleaseWait time.Duration

	// TamperBeforeApply changes the prepared input between propose and apply.
	// It exists only for the conformance test that proves apply notices.
	TamperBeforeApply bool

	aiWaits string // why the agent was set aside: "ready" on a draft (DraftInput)
}

// Exit codes of pre and post (docs/spec/role-contract.md, "Exit codes").
const (
	exitOK       = 0
	exitBlock    = 1
	exitHuman    = 2
	exitExternal = 3
	exitNothing  = 10
)

// ErrNoVerdict is a run whose post left no verdict to read: it died, or
// its run folder went (#953). Nothing the run did is applied.
var ErrNoVerdict = errors.New("post wrote no readable verdict")

// maxRounds caps how many times one run of a role goes round, when its pre
// leaves work for the next round (in/more: the findings it defers, one
// "<rule> <where>" a line).
const maxRounds = 5

// Run executes one run and always returns a result with a status: an error
// inside the run becomes a blocking finding, never a silent pass. When pre
// took less than there was to do and said so in in/more, and the round
// passed and applied something, the role goes round again: the next round
// sees what this one applied. Calls and applied intentions add up; a later
// round's finding replaces an earlier one of the same rule and place, and
// what a round deferred is dropped: the next round reports what is left.
//
// Judged with NoApply for merge requests of its own (gardening in CI), a
// round applies nothing the next could see; it goes round again when it
// proposed a merge request for a task no earlier round proposed: the next
// round is told that task waits, as one open on the forge, and takes up
// what it deferred — the docs judged in parts after those judged whole
// (docs/adr/0013-what-was-judged-is-not-asked-again.md). Each round is a run folder to apply, in Pending.
func Run(o Options) *Result {
	res := &Result{Applied: []string{}, Refused: []string{}}
	deferred := map[string]bool{}
	for round := 1; ; round++ {
		var earlier []verdict.Finding
		for _, f := range res.Findings {
			if !deferred[f.Rule+" "+f.Where] {
				earlier = append(earlier, f)
			}
		}
		applied := len(res.Applied)
		res.Findings, res.ToApply = nil, false
		if err := run(o, res); err != nil {
			res.Status = verdict.Block
			res.NoVerdict = res.NoVerdict || errors.Is(err, ErrNoVerdict)
			rule := "engine-error"
			if role.IsConfigError(err) {
				rule = "config-invalid"
			}
			res.Findings = append(res.Findings, verdict.Finding{Rule: rule, Message: err.Error()})
		}
		res.Findings = supersede(earlier, res.Findings)
		if n, err := os.ReadFile(filepath.Join(res.RunDir, "out", "note.md")); err == nil && strings.TrimSpace(string(n)) != "" {
			res.Notes = append(res.Notes, strings.TrimSpace(string(n)))
		}
		more, err := os.ReadFile(filepath.Join(res.RunDir, "in", "more"))
		deferred = map[string]bool{}
		for _, l := range strings.Split(string(more), "\n") {
			deferred[strings.TrimSpace(l)] = true
		}
		goOn := changedSomething(res.Applied[applied:])
		if o.NoApply {
			goOn = false
			if res.ToApply && !slices.Contains(res.Pending, res.RunDir) {
				res.Pending = append(res.Pending, res.RunDir)
				if task := proposedTask(res.RunDir); o.OpenMergeRequest && task != "" && !slices.Contains(res.proposed, task) {
					res.proposed = append(res.proposed, task)
					goOn = true
				}
			}
			res.ToApply = len(res.Pending) > 0 // what earlier rounds proposed is still to apply
		}
		last := err != nil || res.Status != verdict.Pass || !goOn || round == maxRounds
		// A task the role asks for once the others are done (in/then): one
		// round more, that task alone, within what the run may still spend;
		// it may name the next (the documentalist's split, then reader).
		then, _ := os.ReadFile(filepath.Join(res.RunDir, "in", "then"))
		if t := strings.TrimSpace(string(then)); last && res.Status == verdict.Pass && t != "" && !slices.Contains(res.thenAsked, t) {
			res.then, res.thenAsked, last = t, append(res.thenAsked, t), false
		}
		tokens := res.capped || !last && res.overBudget()
		seconds := res.timeCapped || !last && res.overTime()
		next := "the next run"
		if tokens {
			// A cap is checked against what was spent, never estimated: the
			// call that crossed it is paid. What is left waits, said.
			res.Findings = append(res.Findings, verdict.Finding{Rule: "ai-max-tokens", Level: "warn",
				Message: fmt.Sprintf("%d tokens spent, the run allows %d: the agent was asked nothing more; what is left waits for %s", res.tokensSpent(), res.maxTokens, next)})
		}
		if seconds {
			// A wait has its budget (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md): the answer that crossed it
			// is not waited for, and nothing more is asked.
			res.Findings = append(res.Findings, verdict.Finding{Rule: "ai-max-seconds", Level: "warn",
				Message: fmt.Sprintf("the run waited %.0f s on its agents, it allows %d: the answer was not waited for, and nothing more was asked; what is left waits for a person or %s", res.waited.Seconds(), res.maxSeconds, next)})
		}
		if tokens || seconds {
			return res
		}
		if last {
			if len(res.Pending) > 1 {
				res.Summary = fmt.Sprintf("judged, not applied: %d rounds, a merge request each; apply with: workline apply %s", len(res.Pending), strings.Join(res.Pending, " "))
			}
			return res
		}
	}
}

// changedSomething says whether a round applied what the next one would
// see: a note changes nothing, and going round again would ask the same.
func changedSomething(applied []string) bool {
	for _, kind := range applied {
		if kind != "note" {
			return true
		}
	}
	return false
}

// supersede keeps the earlier findings no later one replaces, then the later ones.
func supersede(earlier, later []verdict.Finding) []verdict.Finding {
	seen := map[[2]string]bool{}
	for _, f := range later {
		seen[[2]string{f.Rule, f.Where}] = true
	}
	var out []verdict.Finding
	for _, f := range earlier {
		if !seen[[2]string{f.Rule, f.Where}] {
			out = append(out, f)
		}
	}
	return append(out, later...)
}

// gitRaw runs git in repo and returns what it printed, untrimmed. `diff
// --no-index` exits 1 when the files differ: that is its answer, not a
// failure.
func gitRaw(repo string, args ...string) (string, error) {
	out, err := gitcmd.Output(repo, args...)
	var e *gitcmd.Error
	if errors.As(err, &e) && e.ExitCode() == 1 && slices.Contains(args, "--no-index") {
		return e.Stdout, nil
	}
	return out, err
}

func statusForExit(code int) string {
	switch code {
	case exitOK:
		return verdict.Pass
	case exitBlock:
		return verdict.Block
	case exitHuman:
		return verdict.Human
	case exitExternal:
		return verdict.BlockedExternal
	}
	return ""
}

func Git(repo string, stdin io.Reader, args ...string) (string, error) {
	out, err := gitcmd.Cmd{Dir: repo, Args: args, Stdin: stdin}.Output()
	return strings.TrimSpace(out), err
}

// keepRuns is how many past runs are kept for inspection; what an older
// one's agent calls spent stays in the folder's tally (TallyFile).
const keepRuns = 50

// newRunDir creates the run's folder inside the repository's git directory,
// where it is never tracked and never shows up as a change.
func newRunDir(repo, roleName string) (string, error) {
	base := RunsDir(repo)
	id := fmt.Sprintf("%s-%s", time.Now().UTC().Format("20060102T150405.000000000"), roleName)
	dir := filepath.Join(base, id)
	for _, d := range []string{"in/input", "out"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return "", err
		}
	}
	if entries, err := os.ReadDir(base); err == nil {
		var old []os.DirEntry
		for _, e := range entries {
			if e.IsDir() { // the tally is no run
				old = append(old, e)
			}
		}
		for i := 0; i < len(old)-keepRuns; i++ { // names start with a timestamp, so the oldest come first
			past := filepath.Join(base, old[i].Name())
			if keepTally(base, past) != nil {
				continue // what it spent could not be kept: the folder stays, to be tried again
			}
			dropWorktree(repo, past) // an interrupted run's tree may lie outside it
			_ = os.RemoveAll(past)
		}
	}
	return dir, nil
}

// dropWorktree removes the worktree, or the read tree, a role's pre made
// in the run for its agent, kept through every attempt (docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md,
// docs/adr/0063-every-open-issue-is-due-waiting-or-done.md §8); none, nothing.
func dropWorktree(repo, runDir string) {
	for name, tree := range map[string]string{agent.WorktreeDir: agent.Worktree(runDir), agent.ReadTreeDir: agent.ReadTree(runDir)} {
		if tree != "" {
			worktree.RemoveRunTree(repo, runDir, name, tree)
		}
	}
}

// RunsDir is where repo's runs are kept: WORKLINE_RUNS_DIR when set — in
// CI, somewhere an artifact can carry them to the job that applies —, else
// its git folder's workline/runs: the main clone's, which its worktrees
// share, so a run made in one outlives it (#1324).
func RunsDir(repo string) string {
	if d := os.Getenv(forge.RunsDirEnv); d != "" {
		return d
	}
	if out, err := exec.Command("git", "-C", repo, "rev-parse", "--path-format=absolute", "--git-common-dir").Output(); err == nil {
		return filepath.Join(strings.TrimSpace(string(out)), "workline", "runs")
	}
	return filepath.Join(repo, ".workline", "runs")
}

// runsSharedPre tells whether the role's pre is the shared one: no built-in
// code and no file of its own, as script chooses it.
func runsSharedPre(r *role.Role) bool {
	if _, ok := contract.Builtins().Step(r.Name, "pre"); ok {
		return false
	}
	_, err := os.Stat(filepath.Join(r.Dir, "pre"))
	return errors.Is(err, fs.ErrNotExist)
}

// sharedPre is the pre of a role that has none: the role's instruction
// is its system prompt (the task only points at it), its cuts are
// listed and its declared skills are loaded. A prompt missing is an
// error naming the file; nothing here judges.
func sharedPre(r *role.Role, env []string) error {
	runDir := envValue(env, "WORKLINE_RUN_DIR")
	if runDir == "" {
		return fmt.Errorf("WORKLINE_RUN_DIR is not set")
	}
	// A role with a prompts/ folder is read under it only, as the other
	// prompts are; one without it, at its root.
	path := filepath.Join(r.Dir, "instruction.md")
	if st, err := os.Stat(filepath.Join(r.Dir, "prompts")); err == nil && st.IsDir() {
		path = filepath.Join(r.Dir, "prompts", "instruction.md")
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("role %q has no instruction.md (looked for %s)", r.Name, path)
	}
	if err := os.MkdirAll(filepath.Join(runDir, "in"), 0o755); err != nil {
		return err
	}
	if len(strings.TrimSpace(string(text))) == 0 {
		return fmt.Errorf("role %q has an empty instruction.md", r.Name)
	}
	// The instruction is said once, in the system prompt: the task only
	// points at it.
	task := "Do what your instruction says.\n"
	given, cuts, err := readInputs(r, env)
	if err != nil {
		return err
	}
	task += given
	if err := os.WriteFile(filepath.Join(runDir, "in", "task.md"), []byte(task), 0o644); err != nil {
		return err
	}
	if len(r.Cuts) > 0 {
		list := strings.Join(r.Cuts, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(runDir, "in", "cuts"), []byte(list), 0o644); err != nil {
			return err
		}
	}
	if err := sayInputCuts(runDir, cuts); err != nil {
		return err
	}
	if len(r.Context.Skills) > 0 {
		list := strings.Join(r.Context.Skills, "\n") + "\n"
		return os.WriteFile(filepath.Join(runDir, "in", "skills"), []byte(list), 0o644)
	}
	return nil
}

// sharedPost is the post of a role that has none: it blocks on nothing
// and applies nothing. What the agent proposed is held to the role's
// intentions and duties.writes by the apply step: invalid (intention
// kinds the role does not declare) and outOfBounds (writes outside
// duties.writes), which refuse and apply nothing.
func sharedPost(env []string) (int, error) {
	runDir := envValue(env, "WORKLINE_RUN_DIR")
	if runDir == "" {
		return 0, fmt.Errorf("WORKLINE_RUN_DIR is not set")
	}
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		return 0, err
	}
	// An answer the engine refused whole is a block, so the answer is
	// asked for again as a role's own post blocks it (`promote-after`).
	if why := envValue(env, "WORKLINE_AGENT_REFUSED"); why != "" {
		data, _ := yaml.Marshal(map[string]string{"status": "block", "summary": "the agent's proposal was refused: " + why})
		return 1, os.WriteFile(filepath.Join(runDir, "out", "verdict.yaml"), data, 0o644)
	}
	return 0, os.WriteFile(filepath.Join(runDir, "out", "verdict.yaml"), []byte("status: pass\n"), 0o644)
}
