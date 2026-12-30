package runner

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
)

// outOfBounds lists the files patches would touch outside the role's duties
// or the task's scope.
func outOfBounds(repo string, in []intent.Intention, writes, scope []string) []string {
	var bad []string
	for _, i := range in {
		if i.Kind != "patch" {
			continue
		}
		for _, f := range patchFiles(repo, i.Value) {
			if !pathglob.Any(writes, f) || (len(scope) > 0 && !pathglob.Any(scope, f)) {
				bad = append(bad, f)
			}
		}
	}
	return bad
}

// patchFiles lists the files a patch touches; an unreadable diff lists nothing
// here and fails at apply.
func patchFiles(repo string, v any) []string {
	if m, ok := v.(map[string]any); ok {
		if f, ok := m["file"].(string); ok {
			return []string{filepath.ToSlash(filepath.Clean(f))}
		}
		return nil
	}
	diff, _ := v.(string)
	out, err := Git(repo, strings.NewReader(intent.NormalizeDiff(diff)), "apply", "--recount", "--unidiff-zero", "--numstat", "-")
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 3 {
			files = append(files, f[2])
		}
	}
	return files
}

// taskKind is the kind of question pre named in in/task-kind, if any.
func taskKind(runDir string) string {
	data, _ := os.ReadFile(filepath.Join(runDir, "in", "task-kind"))
	return strings.TrimSpace(string(data))
}

// askAgain says whether a refused proposal is asked for again, and on which
// tier: `promote-after` refusals on the role's tier, then one last attempt a
// tier up (docs/spec/model-grid.md). 0 never asks again. failures counts the
// refusals so far, this one included.
func askAgain(failures, promoteAfter int, tier string) (bool, string) {
	if promoteAfter <= 0 || failures > promoteAfter {
		return false, tier
	}
	if i := slices.Index(tiers, tier); failures == promoteAfter && i >= 0 && i+1 < len(tiers) {
		return true, tiers[i+1]
	}
	return true, tier
}

var tiers = []string{"light", "standard", "frontier"}

type attemptResult struct {
	intents       []intent.Intention
	verdict       *verdict.Verdict
	findings      []verdict.Finding // why proposals were refused before judging
	askedAgent    bool
	external      bool
	unread        string             // why the agent's answer could not be read, if it could not
	refused       string             // why the engine refused the answer's proposals whole, if it did
	said          []intent.Intention // what post said of its block (out/on-block.yaml)
}

// attempt asks the agent (when there is a question and an agent), merges the
// fallback proposals, refuses what cannot be applied, and runs the judge.
func attempt(r *role.Role, o Options, ag agent.Agent, hasTask bool, tier, runDir string, env []string,
	line *routing.Config, settings map[string]any, cfg *role.ProjectConfig, res *Result) (*attemptResult, error) {
	a := &attemptResult{}
	// A kind of task may give its own instruction and fewer intentions
	// (model.tasks, #878): the agent reads those, and answers with those.
	asked := r.Asked()
	if hasTask && ag != nil {
		a.askedAgent = true
		req := agent.Request{RunDir: runDir, Repo: o.Repo, Role: asked, Tier: tier}
		err := callAgent(ag, req, taskKind(runDir), runDir, res)
		if err == nil {
			err = laidOver(runDir)
		}
		if err == nil && readsSecond(r, o, runDir, res) {
			// The tester's tests read again before their proof (#2326): the
			// second reader's objection asks it once more, its second answer
			// the one post proves.
			err = secondRead(ag, req, runDir, res)
		}
		switch {
		case err == nil:
		case errors.Is(err, errTokensSpent), errors.Is(err, errTimeSpent):
			a.askedAgent = false // not asked, or not waited for: no answer to refuse, none to ask again
		case errors.Is(err, agent.ErrUnavailable):
			a.external = true
			a.findings = append(a.findings, verdict.Finding{Rule: "agent-unavailable", Message: err.Error()})
		case errors.Is(err, agent.ErrInvalidOutput):
			a.unread = err.Error()
			a.findings = append(a.findings, verdict.Finding{Rule: "agent-invalid-output", Message: err.Error()})
		default:
			return nil, err
		}
	}
	intents, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		a.unread = err.Error()
		a.findings = append(a.findings, verdict.Finding{Rule: "agent-invalid-output", Message: err.Error()})
		intents = nil
	}
	if asked != r {
		// What the agent answered outside its task's intentions is
		// dropped, said; the rest of its answer, and what pre falls back
		// on, stand.
		var dropped []string
		intents = slices.DeleteFunc(intents, func(in intent.Intention) bool {
			if asked.Allows(in.Kind) || (taskKind(runDir) == "" && !r.Allows(in.Kind)) {
				return false // a kind the role has not at all is refused below, as before
			}
			dropped = append(dropped, in.Kind)
			return true
		})
		if len(dropped) > 0 {
			a.findings = append(a.findings, verdict.Finding{Rule: "intention-refused", Level: "warn",
				Message: fmt.Sprintf("%s dropped: a %s task answers with %s only", strings.Join(slices.Compact(slices.Sorted(slices.Values(dropped))), ", "), cmp.Or(taskKind(runDir), r.Name+"'s"), strings.Join(asked.Intentions, ", "))})
		}
	}
	inPlace := keepsIssue(intents) // the agent's own: pre's fallbacks may keep one
	fallback, err := intent.Read(filepath.Join(runDir, "in", "fallback.yaml"))
	if err != nil {
		return nil, err
	}
	if !a.askedAgent || a.external || a.unread != "" {
		// A fallback marked if-answered records that the agent read what it
		// was given: without an answer that reads, it is not written.
		fallback = slices.DeleteFunc(fallback, func(f intent.Intention) bool {
			m, _ := f.Value.(map[string]any)
			only, _ := m["if-answered"].(bool)
			return only
		})
	}
	intents = intent.Merge(fallback, intents)
	_ = os.Remove(filepath.Join(runDir, "out", "intentions.yaml"))
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		return nil, err
	}
	res.Refused = append([]string{}, res.partRefused...)
	if refused, why := invalid(r, intents, line); len(refused) > 0 {
		res.Refused = append(res.Refused, refused...) // the set is refused whole; these are the kinds that caused it
		a.findings = append(a.findings, verdict.Finding{Rule: "intention-refused", Message: why})
		a.refused = why
		intents = nil
		_ = os.Remove(filepath.Join(runDir, "out", "intentions.yaml"))
	}
	if inPlace && intents != nil {
		res.Refused = append(res.Refused, "issue")
		a.refused = "an issue proposed with `sticky` or `update-only` would rewrite one that exists: only a role's own code keeps an issue in place; propose it without them"
		a.findings = append(a.findings, verdict.Finding{Rule: "intention-refused", Message: a.refused})
		intents = nil
		_ = os.Remove(filepath.Join(runDir, "out", "intentions.yaml"))
	}
	if line := forgedRecord(intents); line != "" {
		res.Refused = append(res.Refused, "record")
		a.refused = "a proposal holds a line in the form of an act's record, which only the apply step writes: " + line
		a.findings = append(a.findings, verdict.Finding{Rule: "record-forged", Message: a.refused})
		intents = nil
		_ = os.Remove(filepath.Join(runDir, "out", "intentions.yaml"))
	}
	if bad := outOfBounds(o.Repo, intents, r.Writes(settings), o.Scope); len(bad) > 0 {
		res.Refused = append(append([]string{}, res.partRefused...), "patch")
		a.refused = "a patch reaches outside the task or the role's duties: " + strings.Join(bad, ", ") + "; anything found there belongs in an issue"
		a.findings = append(a.findings, verdict.Finding{Rule: "intention-refused", Message: a.refused})
		intents = nil
		_ = os.Remove(filepath.Join(runDir, "out", "intentions.yaml"))
	}
	a.intents = intents

	// post is told why the answer did not read, or was refused whole, to
	// say it; what it leaves in out/on-block.yaml is its own, never an
	// agent's: removed first.
	postEnv := env
	if a.unread != "" {
		postEnv = append(env[:len(env):len(env)], "WORKLINE_AGENT_UNREAD="+a.unread)
	} else if a.refused != "" {
		postEnv = append(env[:len(env):len(env)], "WORKLINE_AGENT_REFUSED="+a.refused)
	} else if a.askedAgent && !a.external {
		// Its answer read and kept: what it holds, or lacks, is the
		// agent's word (#794).
		postEnv = append(env[:len(env):len(env)], "WORKLINE_AGENT_ANSWERED=true")
	}
	onBlockFile := filepath.Join(runDir, "out", "on-block.yaml")
	if err := os.Remove(onBlockFile); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	code, err := postAsking(r, o, ag, runDir, postEnv, res)
	if err != nil {
		return nil, err
	}
	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoVerdict, err)
	}
	if want := statusForExit(code); want == "" {
		return nil, fmt.Errorf("post exited with code %d", code)
	} else if want != v.Status {
		return nil, fmt.Errorf("post exited %d but its verdict says %q", code, v.Status)
	}
	verdict.Enforce(v, r.Enforcement(cfg))
	// post may narrow the proposals it passes: a place it refuses taken out,
	// the rest kept, rather than the whole task asked again for it (the
	// documentalist, docs/adr/0014-checked-is-earned-by-what-was-read.md step 4). What it leaves in out/intentions.yaml
	// is what is applied, held to the same catalogue and bounds. A release
	// held for what the run did not settle keeps them as a pass does (#543).
	// An agent that edited a worktree may answer nothing: its diff is its
	// proposal, post's to write (docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md). One that proposed nothing may
	// leave post moving its issue all the same: the tester's "no test
	// possible", its label and comment, are applied (#1194).
	// The verifier asked (verify), post may have changed the proposals
	// with its verdict: a pass or a block, what it left is applied. So
	// does a role's post that ends blocked-external, what it left telling
	// why (on-block).
	_, verified := os.Stat(filepath.Join(runDir, "out", "shadow", "out"))
	if v.Status == verdict.Pass || verified == nil && a.intents != nil || v.Status == verdict.BlockedExternal && len(r.OnBlock) > 0 {
		if a.intents, err = narrowedByPost(r, o, runDir, line, settings); err != nil {
			return nil, err
		}
	}
	if v.Status == verdict.Pass && a.askedAgent {
		if err := askJudge(o, res, runDir, v, a); err != nil {
			return nil, err
		}
	}
	// Blocked, post may tell why where its target is read, as pre's
	// on-block proposals do (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, decision 1): held to the role's
	// catalogue and bounds, applied though the run blocks.
	if v.Status == verdict.Block {
		said, err := intent.Read(onBlockFile)
		if err != nil {
			return nil, fmt.Errorf("post's out/on-block.yaml: %w", err)
		}
		if refused, why := invalid(r, said, line); len(refused) > 0 {
			return nil, fmt.Errorf("post's out/on-block.yaml: %s", why)
		}
		if bad := outOfBounds(o.Repo, said, r.Writes(settings), o.Scope); len(bad) > 0 {
			return nil, fmt.Errorf("post's out/on-block.yaml reaches outside the role's duties: %s", strings.Join(bad, ", "))
		}
		a.said = said
	}
	v.Findings = append(a.findings, v.Findings...)
	// Its task read in parts, past the role's context budget: its
	// verdict is the role's, on the whole, and says so.
	if res.inParts > 0 && a.askedAgent {
		v.Summary = inPartsSummary(v.Summary, res.inParts)
	}
	a.verdict = v
	return a, nil
}

// leaveOut takes out of the patches the files the refusals name, and says
// why each was left: a finding a person reads. Nothing is left out when the
// refusals name no file a patch touches, or when no fix of the agent's is
// left to apply: then the refusal stands.
func leaveOut(intents, fallback []intent.Intention, refusals []verdict.Finding) ([]intent.Intention, []verdict.Finding) {
	why := map[string]string{}
	for _, f := range refusals {
		if f.Where != "" && !strings.ContainsAny(f.Where, " \t") && f.Where != "patch" && f.Where != "proposal" {
			if why[f.Where] == "" {
				why[f.Where] = f.Rule + ": " + f.Message
			}
		}
	}
	var kept []intent.Intention
	var left []verdict.Finding
	seen := map[string]bool{}
	agentKept := 0
	for _, in := range intents {
		diff, ok := in.Value.(string)
		if in.Kind != "patch" || !ok || isFallbackOf(in, fallback) {
			kept = append(kept, in)
			continue
		}
		var keep []string
		for _, s := range splitDiff(diff) {
			if reason := why[s.path]; reason != "" {
				if !seen[s.path] {
					seen[s.path] = true
					left = append(left, verdict.Finding{Rule: "left-out", Where: s.path, Level: "warn",
						Message: "its fix was refused, after asking again (" + reason + "): left out, the other docs' fixes applied; it stays as it was"})
				}
				continue
			}
			keep = append(keep, s.text)
		}
		if len(keep) > 0 {
			in.Value = strings.Join(keep, "")
			kept = append(kept, in)
			agentKept += len(keep)
		}
	}
	if len(left) == 0 || agentKept == 0 {
		return intents, nil
	}
	return kept, left
}

// isFallbackOf says whether a proposal is one the role made itself, not the
// agent: a derived block regenerated, never a fix to keep or leave out.
func isFallbackOf(in intent.Intention, fallback []intent.Intention) bool {
	for _, f := range fallback {
		if f.Kind == in.Kind && fmt.Sprint(f.Value) == fmt.Sprint(in.Value) {
			return true
		}
	}
	return false
}

// fileDiff is the part of a unified diff about one file.
type fileDiff struct{ path, text string }

// splitDiff cuts a unified diff into its files: each starts at `diff --git`,
// or at a `--- ` line followed by `+++ `.
func splitDiff(diff string) []fileDiff {
	lines := strings.SplitAfter(diff, "\n")
	var out []fileDiff
	for i, l := range lines {
		start := strings.HasPrefix(l, "diff --git ") ||
			strings.HasPrefix(l, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ ") && (i == 0 || !strings.HasPrefix(lines[i-1], "diff --git "))
		if start || len(out) == 0 {
			out = append(out, fileDiff{})
		}
		cur := &out[len(out)-1]
		cur.text += l
		if p, ok := strings.CutPrefix(l, "+++ "); ok && cur.path == "" {
			cur.path = strings.TrimPrefix(strings.TrimSpace(p), "b/")
		}
	}
	return out
}

// judgeAgain runs post on the proposals kept, without asking the agent.
func judgeAgain(r *role.Role, o Options, runDir string, env []string, cfg *role.ProjectConfig, kept []intent.Intention, res *Result) (*verdict.Verdict, error) {
	for _, f := range []string{"intentions.yaml", "verdict.yaml", "judge.yaml"} {
		_ = os.Remove(filepath.Join(runDir, "out", f))
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), kept); err != nil {
		return nil, err
	}
	code, err := postAsking(r, o, nil, runDir, env, res)
	if err != nil {
		return nil, err
	}
	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoVerdict, err)
	}
	if want := statusForExit(code); want != v.Status {
		return nil, fmt.Errorf("post exited %d but its verdict says %q", code, v.Status)
	}
	verdict.Enforce(v, r.Enforcement(cfg))
	if v.Status == verdict.Pass {
		if err := askJudge(o, res, runDir, v, &attemptResult{askedAgent: true}); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// narrowedByPost reads the proposals post passed, as it left them in
// out/intentions.yaml: post may take out a place it refuses and keep the
// rest (the documentalist, docs/adr/0014-checked-is-earned-by-what-was-read.md step 4). They are held to the same
// catalogue and bounds as the agent's.
func narrowedByPost(r *role.Role, o Options, runDir string, line *routing.Config, settings map[string]any) ([]intent.Intention, error) {
	narrowed, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		return nil, fmt.Errorf("post left out/intentions.yaml unreadable: %w", err)
	}
	// A claim cites why a patch takes words out: post taking out every
	// patch leaves its claims citing nothing, and they go with them, never
	// applied anyway. The agent's own claim with no patch was refused
	// before post (invalid), asked again as the role allows.
	if r.Allows("claim") && !slices.ContainsFunc(narrowed, func(i intent.Intention) bool { return i.Kind == "patch" }) &&
		slices.ContainsFunc(narrowed, func(i intent.Intention) bool { return i.Kind == "claim" }) {
		narrowed = slices.DeleteFunc(narrowed, func(i intent.Intention) bool { return i.Kind == "claim" })
		// Write leaves no file for none, and no file reads as none.
		if err := os.Remove(filepath.Join(runDir, "out", "intentions.yaml")); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), narrowed); err != nil {
			return nil, err
		}
	}
	if refused, why := invalid(r, narrowed, line); len(refused) > 0 {
		return nil, fmt.Errorf("post narrowed the proposals to an invalid set: %s", why)
	}
	if bad := outOfBounds(o.Repo, narrowed, r.Writes(settings), o.Scope); len(bad) > 0 {
		return nil, fmt.Errorf("post narrowed the proposals outside the task: %s", strings.Join(bad, ", "))
	}
	return narrowed, nil
}

// invalid returns the kinds that cannot be applied, and why: not in the
// catalogue, not allowed for the role, or a handoff routing does not declare.
func invalid(r *role.Role, in []intent.Intention, line *routing.Config) ([]string, string) {
	var bad, why []string
	patches := false
	for _, i := range in {
		patches = patches || i.Kind == "patch"
	}
	for _, i := range in {
		switch {
		case i.Kind == "claim" && (!r.Allows("claim") || !patches):
			// Beside a patch, a claim cites why it takes words out (docs/adr/0014-checked-is-earned-by-what-was-read.md).
			bad, why = append(bad, i.Kind), append(why, "a claim answers a part of a question (in/parts), or cites why a patch takes words out, beside it; never the question itself")
		case !intent.Catalogue[i.Kind] || !r.Allows(i.Kind):
			bad, why = append(bad, i.Kind), append(why, fmt.Sprintf("%s is not allowed for this role", i.Kind))
		case len(r.Acts) > 0 && !slices.Contains(r.Acts, i.Kind):
			bad, why = append(bad, i.Kind), append(why, fmt.Sprintf("%s is not an act this role declares (acts: %s)", i.Kind, strings.Join(r.Acts, ", ")))
		case i.Kind == "handoff":
			m, _ := i.Value.(map[string]any)
			to, _ := m["role"].(string)
			if !line.Allowed(r.Name, to) {
				bad, why = append(bad, i.Kind), append(why, fmt.Sprintf("routing declares no handoff from %s to %q", r.Name, to))
			}
		}
	}
	return bad, strings.Join(why, "; ")
}

// keepsIssue says whether a proposal asks to keep an issue in place, which
// rewrites the open issue of that title past the cap, the label and the
// look for a duplicate a new issue meets.
func keepsIssue(in []intent.Intention) bool {
	return slices.ContainsFunc(in, func(i intent.Intention) bool {
		m, _ := i.Value.(map[string]any)
		_, sticky := m["sticky"]
		_, only := m["update-only"]
		return i.Kind == "issue" && (sticky || only)
	})
}

// inPartsSummary is the summary of a run whose task was read in n
// parts: what post said, then how it was read.
func inPartsSummary(said string, n int) string {
	how := fmt.Sprintf("its task read in %d parts, past the role's context budget", n)
	if said == "" {
		return how
	}
	return said + " (" + how + ")"
}
