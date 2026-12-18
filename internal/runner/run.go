package runner

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/release"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// withSection ends the task at file, when pre wrote one, with a section.
func withSection(file, title, text string) error {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(file, []byte(strings.TrimRight(string(data), "\n")+"\n\n## "+title+"\n\n"+text+"\n"), 0o644)
}

// writeWaiting writes in/waiting.yaml: for each of the role's tasks
// waiting for review, the files its change touches — an open merge
// request's, from where its branch left this commit to its tip; one an
// earlier round of this run proposed, the files its patches name. A role holds back
// what they change (docs/adr/0013-what-was-judged-is-not-asked-again.md, amended). A branch that cannot be read
// leaves its task out, said: the role knows it by name only.
func writeWaiting(repo, runDir, prefix string, open []string, local bool, res *Result) error {
	waiting := map[string][]string{}
	for _, b := range open {
		files, err := branchFiles(repo, b, local)
		if err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-request-unread", Level: "warn", Where: b,
				Message: "what this merge request changes could not be read (" + err.Error() + "): the role knows it by its task only, and may judge again a doc it holds"})
			continue
		}
		waiting[strings.TrimPrefix(b, prefix)] = files
	}
	for _, dir := range res.Pending {
		task := proposedTask(dir)
		if task == "" {
			continue
		}
		intents, err := intent.Read(filepath.Join(dir, "out", "intentions.yaml"))
		if err != nil {
			return err
		}
		files := waiting[task]
		if files == nil {
			files = []string{}
		}
		for _, in := range intents {
			if in.Kind != "patch" {
				continue
			}
			for _, p := range intent.PatchFiles(in.Value) {
				if !slices.Contains(files, p) {
					files = append(files, p)
				}
			}
		}
		sort.Strings(files)
		waiting[task] = files
	}
	if len(waiting) == 0 {
		return nil
	}
	data, err := yaml.Marshal(waiting)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(runDir, "in", "waiting.yaml"), data, 0o644)
}

// writeHeld lists, for a role opening merge requests, the files each other
// open merge request of this repository changes (in/held.yaml, by number):
// the role leaves them to it, so that neither conflicts with the other
// (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md). A fork's is not read; one whose change cannot be read is said.
func writeHeld(repo, runDir, prefix string, f forge.Forge, res *Result) error {
	mrs, err := f.ListMergeRequests()
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-requests-unread", Level: "warn",
			Message: "the open merge requests could not be listed (" + err.Error() + "): what they change is not left to them"})
		return nil
	}
	held := map[int][]string{}
	for _, mr := range mrs {
		if mr.ID == 0 || !mr.Here || mr.Branch == "" || strings.HasPrefix(mr.Branch, prefix) {
			continue
		}
		files, err := branchFiles(repo, mr.Branch, forge.KeepsBranches(f))
		if err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-request-unread", Level: "warn", Where: mr.Branch,
				Message: fmt.Sprintf("what merge request #%d changes could not be read (%v): the role may change what it changes", mr.ID, err)})
			continue
		}
		held[mr.ID] = files
	}
	if len(held) == 0 {
		return nil
	}
	data, err := yaml.Marshal(held)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(runDir, "in", "held.yaml"), data, 0o644)
}

// branchFiles lists the files a branch changes from where it left the
// checked-out commit: its tip fetched from origin, or the clone's own
// branch for a forge kept there. None changed is an empty list, never nil.
func branchFiles(repo, branch string, local bool) ([]string, error) {
	tip := "refs/heads/" + branch
	if !local {
		if _, err := Git(repo, nil, "fetch", "-q", "origin", "refs/heads/"+branch); err != nil {
			return nil, err
		}
		tip = "FETCH_HEAD"
	}
	tip, err := Git(repo, nil, "rev-parse", "--verify", tip+"^{commit}")
	if err != nil {
		return nil, err
	}
	from, err := Git(repo, nil, "merge-base", "HEAD", tip)
	if err != nil {
		return nil, err
	}
	out, err := Git(repo, nil, "diff", "--name-only", "--no-renames", "-z", from, tip)
	if err != nil {
		return nil, err
	}
	files := []string{}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

// AgentOf is the agent spec a run of o uses: its own, else its project's
// (.workline/config.yaml), else the person's default; "" or "none" when
// it has none.
func AgentOf(o Options) string {
	cfg, err := role.LoadProjectConfig(o.Repo)
	if err != nil {
		cfg = &role.ProjectConfig{} // unread, the run says why
	}
	return agentOf(o, cfg)
}

func agentOf(o Options, cfg *role.ProjectConfig) string {
	for _, spec := range []string{o.AI, cfg.AI, o.DefaultAI} {
		if spec != "" {
			return spec
		}
	}
	return ""
}

func run(o Options, res *Result) error {
	// 1. Check.
	r, err := role.Load(o.RolesDir, o.Role)
	if err != nil {
		return err
	}
	if !r.Accepts(o.Event) {
		return fmt.Errorf("role %q does not run on event %q", r.Name, o.Event)
	}
	for _, bin := range r.Requires {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("role %q requires %q, which is not on PATH", r.Name, bin)
		}
	}
	cfg, err := role.LoadProjectConfig(o.Repo)
	if err != nil {
		return err
	}
	o.AI = agentOf(o, cfg)
	if o.Inputs[inputname.DraftInput] == "true" && o.AI != "" && o.AI != "none" {
		o.AI, o.aiWaits, res.AIWaits = "none", AIWaitsReady, AIWaitsReady
	} else if v, said := o.Inputs[inputname.ReadyInput]; said && v != "true" && o.Event == "merge-request" && r.MergeRequestAI == "ready" && o.AI != "" && o.AI != "none" {
		o.AI, o.aiWaits = "none", AIJudgedAtReady
	}
	ag, err := agent.Parse(o.AI)
	if err != nil {
		return err
	}
	runDir, err := newRunDir(o.Repo, r.Name)
	if err != nil {
		return err
	}
	res.RunDir = runDir
	defer dropWorktree(o.Repo, runDir)
	for _, said := range r.Unread(o.RolesDir, cfg) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "setting-gone", Level: "warn", Message: said})
	}
	settings := personalSettings(r, r.MergedSettings(cfg), res)
	tier := o.Inputs[inputname.SizeTierInput]
	if n := record.TierFactor(tier); n > 1 {
		// Its issue's tier (docs/adr/0064-size-is-a-target-not-a-wall.md, §3): every size target multiplied,
		// said, never silent.
		settings, r.Context.Budget = role.Tiered(settings, n), r.Context.Budget*n
		res.Findings = append(res.Findings, verdict.Finding{Rule: "size-tier", Level: "info",
			Message: fmt.Sprintf("its issue's size tier is %s (`%s`): every size target of this run ×%d — context.budget, %s", tier, record.TierLabel(tier), n, strings.Join(role.TieredSettings, ", "))})
	}
	// Its counts: one out of its range said and run with, written so in
	// in/settings.json; one that is no whole number stops the run.
	counts, settings, err := runWith(r, settings, record.TierFactor(tier))
	if err != nil {
		return err
	}
	res.Findings = append(res.Findings, counts.Said()...)
	if err := writeInputs(runDir, o.Inputs, settings); err != nil {
		return err
	}
	res.maxTokens, _ = counts.Int("ai-max-tokens")
	res.maxSeconds, _ = counts.Int("ai-max-seconds")
	res.maxTurns, _ = counts.Int("ai-max-turns")
	if o.Forge == "" {
		o.Forge = cfg.Forge
	}
	if keepsBacklog(r) {
		if f, err := forge.Open(o.Forge, o.Repo); err == nil {
			links(f, res) // its summary names issues: each linked to its page
		}
	}
	env := scriptEnv(runDir, r.Name, o)
	if branch := releaseRequest(o); branch != "" {
		env = append(env, "WORKLINE_RELEASE_BRANCH="+branch)
	}
	if res.then != "" {
		env = append(env, "WORKLINE_THEN="+res.then)
	}
	if o.OpenMergeRequest {
		// The role decides what it proposes when enough of its merge requests wait.
		f, err := forge.Open(o.Forge, o.Repo)
		if err != nil {
			return err
		}
		if f == nil {
			return errors.New(cmp.Or(o.Command, "--open-merge-request") + " needs a forge: " + forge.Missing)
		}
		open, err := f.OpenMergeRequests(branchPrefix(r.Name))
		if err != nil {
			return err
		}
		// How many wait, and which tasks: the branches, the role's prefix cut;
		// those an earlier round of this run proposed wait as well.
		tasks := make([]string, len(open))
		for i, b := range open {
			tasks[i] = strings.TrimPrefix(b, branchPrefix(r.Name))
		}
		n := len(open)
		for _, t := range res.proposed {
			if !slices.Contains(tasks, t) {
				tasks, n = append(tasks, t), n+1
			}
		}
		if err := writeWaiting(o.Repo, runDir, branchPrefix(r.Name), open, forge.KeepsBranches(f), res); err != nil {
			return err
		}
		if err := writeHeld(o.Repo, runDir, branchPrefix(r.Name), f, res); err != nil {
			return err
		}
		env = append(env, fmt.Sprintf("WORKLINE_OPEN_MERGE_REQUESTS=%d", n),
			"WORKLINE_OPEN_MERGE_REQUEST_TASKS="+strings.Join(tasks, " "),
			"WORKLINE_PROPOSED_TASKS="+strings.Join(res.proposed, " "))
	}

	// 2. Prepare.
	code, err := script(r, "pre", o.Repo, env)
	if err != nil {
		return err
	}
	if stop, err := prepared(code, r, cfg, runDir, res); stop || err != nil {
		return err
	}
	// A question too large for one call is asked in parts; pre then puts
	// their answers together, and writes the one question that follows.
	if parts, _ := filepath.Glob(filepath.Join(runDir, "in", "parts", "*", "task.md")); len(parts) > 0 {
		if err := askParts(r, o, ag, runDir, parts, res); err != nil {
			return err
		}
		code, err := script(r, "pre", o.Repo, append(env[:len(env):len(env)], "WORKLINE_PARTS=answered"))
		if err != nil {
			return err
		}
		if stop, err := prepared(code, r, cfg, runDir, res); stop || err != nil {
			return err
		}
	}
	// Questions only a judge answers, one each (a reviewer's findings,
	// docs/adr/0020-the-reviewer-finds-the-engine-verifies-the-person-merges.md): each asked apart, at the best independence; pre then
	// settles what follows from the answers. A judge that asked to read
	// (docs/adr/0045-the-judge-asks-for-the-code-it-needs.md) is asked again once pre served its reads: every judge
	// answers once before any is asked again.
	questions, _ := filepath.Glob(filepath.Join(runDir, "in", "judge", "*", "question.yaml"))
	for round := 1; len(questions) > 0; round++ {
		var err error
		switch {
		case round > maxJudgeRounds+1: // a role that asks again even so
			return fmt.Errorf("pre asked its judges again past %d rounds", maxJudgeRounds)
		case round > maxJudgeRounds: // not asked, said: pre settles them
			err = notAsked(questions, fmt.Sprintf("not asked: past %d rounds of the judge", maxJudgeRounds))
		default:
			err = askQuestions(o, ag, runDir, questions, res)
		}
		if err != nil {
			return err
		}
		answered := judgeAnswered(runDir)
		code, err := script(r, "pre", o.Repo, append(env[:len(env):len(env)], "WORKLINE_PARTS=answered", "WORKLINE_JUDGED=answered"))
		if err != nil {
			return err
		}
		if stop, err := prepared(code, r, cfg, runDir, res); stop || err != nil {
			return err
		}
		questions = askedAgain(runDir, answered)
	}
	// A run again after a machine error carries what failed (docs/adr/0063-every-open-issue-is-due-waiting-or-done.md,
	// §6): the agent reads it, and its input is not the one that failed.
	if failed := strings.TrimSpace(o.Inputs[inputname.FailedInput]); failed != "" {
		if err := withSection(filepath.Join(runDir, "in", "task.md"), "Your last run on this failed", failed+
			"\n\nThe engine could not use that run: answer again, whole, with this fixed."); err != nil {
			return err
		}
	}
	// Run again for the code its agent said it lacked: told what it is
	// given now (docs/adr/0063-every-open-issue-is-due-waiting-or-done.md, §6).
	if needs := strings.TrimSpace(o.Inputs[inputname.NeedsInput]); needs != "" {
		if err := withSection(filepath.Join(runDir, "in", "task.md"), "The code you said you lacked", "`"+strings.ReplaceAll(needs, ", ", "`, `")+
			"`: given in this task, as far as it fits. Answer with it; name a file only if it is still missing."); err != nil {
			return err
		}
	}
	// What pre cut of the task past a cap is said to the person, not to
	// the agent alone (#1159).
	// The cuts a role declares are listed for its agent by the shared pre,
	// which cuts nothing itself: they are no cut of this run.
	for _, f := range verdict.CutFindings(runDir, res.Findings) {
		if !runsSharedPre(r) || !slices.Contains(r.Cuts, f.Message) {
			res.Findings = append(res.Findings, f)
		}
	}
	digest, err := dirDigest(filepath.Join(runDir, "in"))
	if err != nil {
		return err
	}

	// 3. Propose and 4. Judge. A proposal the judge refuses is asked for again,
	// with the reasons, when the role allows it — one tier up after
	// `promote-after` refusals (docs/spec/model-grid.md).
	line, err := routing.Load(o.Repo)
	if err != nil {
		return err
	}
	_, taskErr := os.Stat(filepath.Join(runDir, "in", "task.md"))
	// This task's needs, instruction and answers in place of the role's.
	r = r.ForTask(taskKind(runDir))
	tier, failures := r.Model.Tier, 0
	var intents, said []intent.Intention
	var v *verdict.Verdict
	// Asked again, an answer unread or one post said to mend: as often as
	// the role's `asks` says, once unset, each with its reason.
	asks, maxAsks := 0, r.MaxAsks()
	unasked := false       // a task the agent was not asked, nor answered: what pre gave it read by no one
	var unreads []string   // why each answer of this run read not at all, the first first (#2092)
	res.readSecond = false // a round's own task: its tester's answer read once
	for {
		// A size counts on the first call alone (#1160): one asked again
		// carries what its first answer needs mended, an unread answer's
		// or a refused one's (`promote-after`).
		res.askedAgain = asks > 0 || failures > 0
		a, err := attempt(r, o, ag, taskErr == nil, tier, runDir, env, line, settings, cfg, res)
		if err != nil {
			return err
		}
		unasked = taskErr == nil && (!a.askedAgent || a.external || a.unread != "")
		intents, v, said = a.intents, a.verdict, a.said
		// Its login refused, the agent is out of reach for every run
		// after it: a pass on the rules alone would hide it. Said so, a
		// caller that goes on on the rules alone (a person's commit) can.
		if a.external && (v.Status != verdict.Pass || agent.Refused() != nil) {
			res.Status, res.Summary = verdict.BlockedExternal, v.Summary
			res.LoginRefused = v.Status == verdict.Pass
			res.Findings = append(res.Findings, v.Findings...)
			return nil
		}
		// An answer that could not be read is asked for again once, on the
		// same tier, with what the reader said: nothing of it was judged or
		// applied, and a quote left unescaped is a slip, not a refusal. The
		// documentalist's post passes with no proposal, and such a doc was
		// judged again, whole, the next night (DomoticsCore, docs/adr/0014-checked-is-earned-by-what-was-read.md step 4).
		// A role that never asks a refused answer again (`promote-after`
		// 0) still asks an unread one again, whatever post said: its block
		// comes of nothing read, as the tester's no test written (#761).
		if a.askedAgent && a.unread != "" && asks < maxAsks && !v.Final && (v.Status != verdict.Block || r.Model.PromoteAfter <= 0) {
			asks++
			unreads = append(unreads, a.unread)
			if err := readyNextAsk(runDir, unreadFeedback(unreads...), "unread"); err != nil {
				return err
			}
			continue
		}
		// A block post says the answer can mend (`again`: the tester's
		// tests that do not lint, #964) is asked again the same way, with
		// its findings, by a role that asks no refused answer again: the
		// asks an unread answer gets, shared, never more.
		if a.askedAgent && v.Status == verdict.Block && v.Again && asks < maxAsks && !v.Final && r.Model.PromoteAfter <= 0 {
			asks++
			fb := feedback(v.Findings) + "\nYour answer was read, and refused for these findings alone: send it again whole, each of them fixed.\n"
			if r.ReAsk == role.ReAskDelta {
				fb = feedback(v.Findings) + "\nYour answer was read, and refused for these findings alone: send only what you change, each of them fixed; the rest of it is kept.\n"
			}
			name := fmt.Sprintf("refused-%d", asks)
			if err := readyNextAsk(runDir, fb, name); err != nil {
				return err
			}
			if r.ReAsk == role.ReAskDelta {
				if err := os.WriteFile(filepath.Join(runDir, "out", agent.DeltaFile), []byte(name+".yaml\n"), 0o644); err != nil {
					return err
				}
			}
			continue
		}
		if !a.askedAgent || v.Status != verdict.Block || v.Final {
			break
		}
		failures++
		var retry bool
		if retry, tier = askAgain(failures, r.Model.PromoteAfter, tier); !retry || warnsOnMergeRequest(r, o) {
			break
		}
		if err := readyNextAsk(runDir, feedback(v.Findings), fmt.Sprintf("refused-%d", failures)); err != nil {
			return err
		}
	}
	// The agent is asked no more: the worktree its role gave it goes, its
	// diff already read by post (docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md).
	dropWorktree(o.Repo, runDir)
	// Asked as often as the role allows and still refused: the docs the
	// refusals name are left out, and the rest judged again, without them.
	// A final block met after a refusal is no refusal: not the answer's,
	// nothing left out of the answer would lift it.
	if v.Status == verdict.Block && failures > 0 && !v.Final {
		fallback, _ := intent.Read(filepath.Join(runDir, "in", "fallback.yaml"))
		if kept, left := leaveOut(intents, fallback, v.Findings); len(left) > 0 {
			nv, err := judgeAgain(r, o, runDir, env, cfg, kept, res)
			if err != nil {
				return err
			}
			if nv.Status == verdict.Pass {
				if kept, err = narrowedByPost(r, o, runDir, line, settings); err != nil {
					return err
				}
				intents, v = kept, nv
				v.Findings = append(left, v.Findings...)
			}
		}
	}
	// On an event whose steps all run (schedule, docs/adr/0037-the-schedule-runs-every-step.md), a proposal
	// still refused once asked again is upkeep left for later: nothing of
	// it applied, each refusal said as a warning, the next run asks again.
	// The check did its job: the line is not failed for it (docs/adr/0037-the-schedule-runs-every-step.md,
	// amended). Anything else that does not pass still fails it, a final
	// block met once asked again too: a person must repair it (#361).
	// A role whose agent only warns on a merge request (`merge-request-ai:
	// ready`, docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md): asked once, its refused proposal is said the same
	// way, never holding the merge, and no stronger model is asked.
	if v.Status == verdict.Block && failures > 0 && !v.Final && (line != nil && !line.StopsAtFirst(o.Event) || warnsOnMergeRequest(r, o)) {
		warned := make([]verdict.Finding, len(v.Findings))
		for i, f := range v.Findings {
			if f.Level == "" {
				f.Level = "warn"
			}
			warned[i] = f
		}
		next := "asked again at the next run"
		if warnsOnMergeRequest(r, o) {
			next = "the weekly docs pull request judges it again"
		}
		v = &verdict.Verdict{Status: verdict.Pass, Findings: warned,
			Summary: "the agent's proposal was refused, nothing of it applied; " + next + " (" + v.Summary + ")"}
		intents = said // what post said of its refusal, on its target still
	}
	res.Status, res.Summary = v.Status, v.Summary
	res.Findings = append(res.Findings, v.Findings...)
	// A role keeping a backlog reads its report on every run, acts or not:
	// a closing undone, a box ticked, runs nobody answered (docs/adr/0025-a-persons-tick-is-done-ignored-runs-pause.md).
	keeps := keepsBacklog(r)
	// Blocked, a run applies only what its role names to tell why
	// (`on-block`): the reviewer's comment, its record in it (#226). The
	// run still blocks. A proposal pre made itself marked `on-block: true`
	// tells why too: a refusal written on its issue (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, decision 1);
	// so does what post left in out/on-block.yaml, blocking. A post that
	// ends blocked-external tells why the same way, its role's `on-block`
	// alone: the reviewer's comment that the change was not reviewed, which
	// nothing runs again on the same head (#2927).
	fallback, _ := intent.Read(filepath.Join(runDir, "in", "fallback.yaml"))
	tells := func(i intent.Intention) bool {
		m, _ := i.Value.(map[string]any)
		b, _ := m["on-block"].(bool)
		return b && isFallbackOf(i, fallback)
	}
	onBlock := res.Status == verdict.Block && (len(r.OnBlock) > 0 || len(said) > 0 || slices.ContainsFunc(intents, tells)) ||
		res.Status == verdict.BlockedExternal && len(r.OnBlock) > 0
	if onBlock {
		intents = slices.DeleteFunc(intents, func(i intent.Intention) bool { return !slices.Contains(r.OnBlock, i.Kind) && !tells(i) })
		intents = append(intents, said...)
		keeps = false
	}
	if res.Status != verdict.Pass && !onBlock || (len(intents) == 0 && !keeps) {
		return nil
	}

	// 5. Apply — only what was prepared, unchanged.
	if o.TamperBeforeApply {
		if err := os.WriteFile(filepath.Join(runDir, "in", "tampered"), []byte("x"), 0o644); err != nil {
			return err
		}
	}
	now, err := dirDigest(filepath.Join(runDir, "in"))
	if err != nil {
		return err
	}
	if now != digest {
		res.Status = verdict.Block
		res.Findings = append(res.Findings, verdict.Finding{Rule: "input-changed", Message: "the prepared input changed before apply; nothing was applied"})
		return nil
	}
	// A claim says why a patch takes words out: judged, never applied. It is
	// kept apart in the run folder, so that the evidence an accepted fix gave
	// can be checked afterwards.
	var claims []intent.Intention
	for _, i := range intents {
		if i.Kind == "claim" {
			claims = append(claims, i)
		}
	}
	if len(claims) > 0 {
		if err := intent.Write(filepath.Join(runDir, "out", "claims.yaml"), claims); err != nil {
			return err
		}
	}
	// A skip says why an item of a file an import reads is not opened:
	// judged, never applied, kept apart for the import's map.
	var skips []intent.Intention
	for _, i := range intents {
		if i.Kind == "skip" {
			skips = append(skips, i)
		}
	}
	if len(skips) > 0 {
		if err := intent.Write(filepath.Join(runDir, "out", "skips.yaml"), skips); err != nil {
			return err
		}
	}
	// A covers entry tells post which test covers which scenario: read
	// there, never applied (docs/adr/0065-code-only-what-converges-language-knowledge-in-packs.md).
	intents = slices.DeleteFunc(intents, func(i intent.Intention) bool { return i.Kind == "claim" || i.Kind == "skip" || i.Kind == "covers" })
	intents = splitEffort(intents)
	intent.SortForApply(intents)
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		return err
	}
	if o.Forge == "" {
		o.Forge = cfg.Forge
	}
	st := runState{Role: r.Name, RolesDir: o.RolesDir, Repo: o.Repo, Forge: o.Forge, Target: o.Target, Scope: o.Scope, Digest: digest, Targets: o.Targets,
		OpenMergeRequest: o.OpenMergeRequest, Models: authors(res.Calls),
		Unasked: unasked}
	if err := st.save(runDir); err != nil {
		return err
	}
	if o.NoApply {
		switch {
		case onBlock:
			res.Summary = fmt.Sprintf("%s; what says why judged, not applied (%d proposals); apply with: workline apply %s", res.Summary, len(intents), runDir)
		default:
			res.Summary = fmt.Sprintf("judged, not applied (%d proposals); apply with: workline apply %s", len(intents), runDir)
		}
		res.ToApply = true
		for _, in := range intents {
			if in.Kind == "handoff" {
				res.Findings = append(res.Findings, deferred(r.Name, in.Value))
			}
		}
		// A role keeping a backlog decides its acts now, as the job that
		// applies them will do them: the summary says what will be done
		// alone and what proposed (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md). Reading only.
		if keeps && !onBlock {
			if err := planAhead(r, settings, st, runDir, intents, res); err != nil {
				return err
			}
			// What a person will see on the issues, not the writes it takes.
			res.Summary = fmt.Sprintf("judged, not applied (%s); apply with: workline apply %s", onIssues(res.Findings, true, st.Unasked), runDir)
		}
		return nil
	}
	return applyAll(r, settings, st, runDir, intents, res)
}

// prepared reads pre's exit code: stop is true when the run ends there, with
// no question for the agent or an outside service failed.
func prepared(code int, r *role.Role, cfg *role.ProjectConfig, runDir string, res *Result) (stop bool, err error) {
	switch code {
	case exitOK:
		return false, nil
	case exitNothing:
		// No question for the agent. A verdict pre wrote is final; none means pass.
		res.Status, res.Summary = verdict.Pass, "nothing to do"
		if v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml")); err == nil {
			verdict.Enforce(v, r.Enforcement(cfg))
			res.Status, res.Findings = v.Status, append(res.Findings, v.Findings...)
			if v.Summary != "" {
				res.Summary = v.Summary
			}
		}
		return true, nil
	case exitExternal:
		res.Status, res.Summary = verdict.BlockedExternal, "pre: an outside service failed"
		// What pre found before the service failed is still said.
		if v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml")); err == nil {
			res.Findings = append(res.Findings, v.Findings...)
			if v.Summary != "" {
				res.Summary = v.Summary
			}
		}
		return true, nil
	}
	return true, fmt.Errorf("pre exited with code %d", code)
}

// warnsOnMergeRequest says whether the role's agent only warns on this
// run: a merge request, for a role whose agent judges it once, at ready.
func warnsOnMergeRequest(r *role.Role, o Options) bool {
	return o.Event == "merge-request" && r.MergeRequestAI == "ready"
}

// personalSettings are the role's settings with what the person's own
// config sets for it laid over, as far as the role lets a person set it
// (role.Role.WithPersonal); what it may not set, and a config that cannot
// be read, are said, and change nothing.
func personalSettings(r *role.Role, merged map[string]any, res *Result) map[string]any {
	personal, err := role.PersonalSettings(r.Name)
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "personal-config-invalid", Level: "warn", Where: role.PersonalConfig(),
			Message: "your own config could not be read (" + err.Error() + "): the project's settings stand"})
		return merged
	}
	out, refused := r.WithPersonal(merged, personal)
	for _, x := range refused {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "personal-setting-ignored", Level: "warn", Where: role.PersonalConfig(),
			Message: fmt.Sprintf("your own config sets roles.%s.settings.%s, left out: %s; the project's stands", r.Name, x.Key, x.Why)})
	}
	return out
}

// runWith reads r's counts in settings, a size tier of tiered already
// in them: their Set, and settings with each count at the value the run
// runs with. A run reads them so, and so does applying a run apart
// (Resume, ResumeFrom): its plan weighs with the values its pre said.
func runWith(r *role.Role, settings map[string]any, tiered int) (count.Set, map[string]any, error) {
	counts, err := count.Load(countsOf(r, settings), settings, 1, tiered)
	if err != nil {
		return count.Set{}, nil, fmt.Errorf("role %q: settings: %w", r.Name, err)
	}
	return counts, counts.Into(settings), nil
}

// countsOf are the counts a run of r reads, each one its settings hold:
// its own, then each of role.EngineCaps that it does not declare
// itself. A count a project sets to null is no longer in them
// (role.MergeSettings): the role reads it as unset, as it always did.
func countsOf(r *role.Role, settings map[string]any) map[string]count.Decl {
	out := map[string]count.Decl{}
	for name, d := range r.Counts {
		if count.Holds(settings, name) {
			out[name] = d
		}
	}
	for name, d := range role.EngineCaps {
		if _, own := r.Counts[name]; !own && count.Holds(settings, name) {
			out[name] = d
		}
	}
	return out
}

func writeInputs(runDir string, inputs map[string]string, settings map[string]any) error {
	for k, v := range inputs {
		if err := os.WriteFile(filepath.Join(runDir, "in", "input", k), []byte(v), 0o644); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(runDir, "in", "settings.json"), data, 0o644)
}

// releaseRequest tells whether the merge request a run targets is a release
// tool's, by its branch (docs/adr/0017-the-release-manager.md). The role is told the branch, which the
// reviewer reads to leave the versions the tool bumps (#384). It returns
// the branch, "" when it is not a release's or cannot be learnt.
func releaseRequest(o Options) string {
	if o.Event != "merge-request" {
		return ""
	}
	rs, err := release.Load(o.Repo)
	if err != nil {
		return ""
	}
	branch := o.Branch
	if branch == "" && o.Target != nil && o.Target.Kind == "merge-request" {
		f, err := forge.Open(o.Forge, o.Repo)
		if err != nil || f == nil {
			return ""
		}
		mr, err := f.MergeRequest(o.Target.ID)
		if err != nil {
			return ""
		}
		branch = mr.Branch
	}
	if !rs.IsBranch(branch) {
		return ""
	}
	return branch
}
