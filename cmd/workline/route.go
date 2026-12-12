package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/gitrange"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	wlreport "github.com/JN0V/workline/internal/runner/report"
	"github.com/JN0V/workline/internal/runner/role"
)

func routeCmd(args []string) int {
	fs := newFlags("route")
	repo := fs.String("repo", ".", "repository to work on")
	ai := fs.String("ai", "", "agent for every role (default: the project's, else yours, else none)")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	forgeSpec := fs.String("forge", "", "forge: github, gitlab, none, fake:<file> (default: the project's `forge` setting)")
	target := fs.String("target", "", "issue:<n> or merge-request:<n>, where comments and labels go")
	branch := fs.String("branch", "", "the branch the merge request --target names comes from, when the forge is not to be asked (default: the forge says)")
	var scope multi
	fs.Var(&scope, "scope", "a path pattern the task is about (repeatable)")
	noApply := fs.Bool("no-apply", false, "judge every step, apply none; apply later with `workline apply` and the runs listed as pending")
	openMR := fs.Bool("open-merge-request", false, "put what the patches write on a branch of the role, and open a merge request for it (needs a forge; on by default for the issue and reconcile events when a forge is set: =false to turn it off)")
	sarifFile := fs.String("sarif", "", "also write every step's findings to this file as SARIF, for code scanning")
	cqFile := fs.String("code-quality", "", "also write every step's findings to this file as a GitLab Code Quality report")
	var summaryFiles multi
	fs.Var(&summaryFiles, "summary", "also add a Markdown summary of the line to this file, for a CI job's page (repeatable; a file named .html gets HTML)")
	verdictFile := fs.String("verdict", "", "also write the line's verdict on the head it judged (the range's end) to this file, for `workline follow --verdict` and the merge policy")
	verdictHead := fs.String("verdict-head", "", "with --verdict: the head the verdict is for, when the commit judged is a merge result (GitLab's merged results pipelines)")
	gatesOnly := fs.Bool("gates-only", false, "run the event's gate steps alone, each one: a CI job of their own, with no write token and no agent's (the result, --json, is what --gates-from and `apply --gates` read)")
	gatesFrom := fs.String("gates-from", "", "take each gate step's verdict from this file, the result a run with --gates-only printed, rather than running it; with --warn-only, the gates' findings for what triages them (the inspector), never their verdict")
	gatesKept := fs.String("gates-kept", "", "the folder of the gates' findings kept by commit: on main, the head's are written there, the next base; on a merge request, the merge base's are read there when kept with the same command, config and tool, rather than running the tools again")
	warnApart := fs.Bool("warn-apart", false, "leave what only warns to a run apart, which --warn-only makes: the reviewer's lenses that warn, on a merge request; the verdict waits only for what can block")
	warnOnly := fs.Bool("warn-only", false, "the run apart from the verdict: only what a line with --warn-apart left, posted when done; never the head's verdict")
	dryRun := fs.Bool("dry-run", false, "on release: what would hold the release if it were cut now, every step run with no agent, nothing applied, said as warnings, never a block (`workline apply --release-dry-run` posts it)")
	releaseWait := fs.Duration("release-wait", 0, "on the release, wait this long for the checks not done on the tip it is cut from, read again till they end, rather than block at once (e.g. 30m, a CI job's)")
	inputs := pairs{}
	fs.Var(inputs, "input", "input name=value, given to every step (repeatable)")
	event, code, done := parseAfter(fs, args, "an event")
	if done {
		return code
	}
	// A release's dry run (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md) asks no agent, applies and writes
	// nothing: it says what would hold the release cut from the branch
	// checked out.
	if *dryRun {
		switch {
		case event != "release":
			return misuse(fs, "--dry-run goes with the event release: what would hold the release")
		case *ai != "" && *ai != "none":
			return misuse(fs, "a release's dry run asks no agent: no --ai "+*ai)
		case *target != "" || *openMR:
			return misuse(fs, "a release's dry run writes nothing: no --target nor --open-merge-request (`workline apply --release-dry-run` posts what it found)")
		case *verdictFile != "" || *gatesOnly || *gatesFrom != "" || *warnApart || *warnOnly:
			return misuse(fs, "a release's dry run runs the release's whole line, giving no verdict: no --verdict, --gates-only, --gates-from, --warn-apart nor --warn-only")
		}
	}
	if *gatesOnly && *gatesFrom != "" {
		return misuse(fs, "--gates-only runs the gates, --gates-from reads them: one or the other")
	}
	flagged := map[bool]string{true: states.WarnApart, false: states.WarnOnly}[*warnApart]
	switch given, told := inputs[states.WarnInput]; {
	case *warnApart && *warnOnly:
		return misuse(fs, "--warn-apart leaves what only warns, --warn-only runs it alone: one or the other")
	case (*warnApart || *warnOnly) && told && given != flagged:
		return misuse(fs, fmt.Sprintf("--warn-%s and --input %s=%s say two runs: one or the other", flagged, states.WarnInput, given))
	case *warnApart || *warnOnly:
		inputs[states.WarnInput] = flagged
	}
	switch w := inputs[states.WarnInput]; {
	case w != "" && w != states.WarnApart && w != states.WarnOnly:
		return misuse(fs, fmt.Sprintf("--input %s=%s: %s or %s", states.WarnInput, w, states.WarnApart, states.WarnOnly))
	case w == states.WarnOnly && *gatesOnly:
		return misuse(fs, "--warn-only runs no gate: no --gates-only (--gates-from gives the gates' findings to what triages them)")
	case w == states.WarnOnly && *verdictFile != "":
		return misuse(fs, "--warn-only gives no verdict: what only warns never holds the head's (--verdict goes with the line's own run)")
	}
	// A merge queue's or train's run (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md) guards the merged result:
	// the head's verdict and the person's yes stay the merge request's
	// (docs/adr/0042-the-engine-merges-by-the-projects-policy.md), never the queue's to write.
	switch q := inputs[states.QueueInput]; {
	case q != "" && q != "true" && q != "false":
		return misuse(fs, fmt.Sprintf("--input %s=%s: true or false", states.QueueInput, q))
	case q == "true" && *verdictFile != "":
		return misuse(fs, "a queue's run (--input queue=true) gives no verdict on the head: the head's stays its merge request's (--verdict goes with that line's run)")
	case q == "true" && inputs[states.WarnInput] == states.WarnOnly:
		return misuse(fs, "--warn-only reads what only warns, a queue's run (--input queue=true) only the gates: one or the other")
	}
	abs, _ := filepath.Abs(*repo)
	rolesDir, err := resolveRoles(*roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	t, err := parseTarget(*target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	if *gatesFrom != "" {
		*gatesFrom, _ = filepath.Abs(*gatesFrom)
	}
	if *gatesKept != "" {
		*gatesKept, _ = filepath.Abs(*gatesKept)
	}
	spec := projectForge(abs, *forgeSpec)
	// The issue's line hands each role's work over in a merge request, the
	// tester's Draft, the developer's, as CI runs it: on a machine too,
	// unless the person says otherwise (#1280).
	if (event == states.IssueEvent || event == states.ReconcileEvent) && spec != "" && spec != "none" && !isSet(fs, "open-merge-request") {
		*openMR = true
	}
	// A merge request's line judges a range: one not given is read from a
	// merge request whose branches are here, else asked for (#1285).
	if event == "merge-request" && t != nil && t.Kind == "merge-request" && inputs["range"] == "" {
		rng, from, why := localRange(abs, spec, t.ID)
		if why != "" {
			return misuse(fs, fmt.Sprintf("%s: %s; give the commits it judges with --input range=<base>..<head> and its branch with --branch", t, why))
		}
		inputs["range"] = rng
		if *branch == "" {
			*branch = from
		}
	}
	res := states.RunWith(event, runner.Options{Repo: abs, RolesDir: rolesDir, AI: *ai, DefaultAI: userDefaultAI(), Inputs: inputs,
		Forge: *forgeSpec, Target: t, Branch: *branch, Scope: scope, NoApply: *noApply, OpenMergeRequest: *openMR,
		DryRun: *dryRun, ReleaseWait: *releaseWait},
		&states.Gates{Only: *gatesOnly, From: *gatesFrom, Kept: *gatesKept})
	if err := wlreport.Write(abs, event, wlreport.FromLine(res), *sarifFile, *cqFile); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if err := wlreport.AppendSummary(summaryFiles, wlreport.LineSummary("route "+event, res)); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if *verdictFile != "" {
		rng := inputs["range"]
		if *verdictHead != "" {
			rng = *verdictHead
		}
		if err := writeVerdict(abs, *verdictFile, rng, res); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
	} else if event == "merge-request" && t != nil && t.Kind == "merge-request" && !*dryRun && !*gatesOnly && inputs[states.WarnInput] != states.WarnOnly {
		// Keeping it is a side act: a failure is said, the run's status
		// stays the line's.
		said, err := keepLocalVerdict(abs, spec, inputs["range"], t.ID, res)
		switch {
		case err != nil:
			res.Findings = append(res.Findings, verdict.Finding{Rule: "verdict-not-kept", Level: "warn", Where: fmt.Sprintf("!%d", t.ID),
				Message: fmt.Sprintf("the line's verdict is not kept in the clone (%v): `workline follow` finds none for this head, and it waits", err)})
		case said != "":
			res.Findings = append(res.Findings, verdict.Finding{Rule: "verdict-kept", Where: fmt.Sprintf("!%d", t.ID), Message: said + "; `workline follow` weighs it"})
		}
	}
	if *asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(&runner.Result{Status: res.Status, Summary: res.Summary, Findings: res.Findings})
	} else {
		fmt.Fprintf(os.Stderr, "%s — %s\n", res.Status, res.Summary)
		for _, s := range res.Steps {
			fmt.Fprintf(os.Stderr, "  %-28s %s\n", s.Name, s.Status)
		}
		if t := res.Times(); t != "" {
			fmt.Fprintf(os.Stderr, "  seconds: %s\n", t)
		}
		if over := res.OverBudget(); over != "" {
			fmt.Fprintf(os.Stderr, "  over its budget: %s\n", over)
		}
		for _, f := range res.Findings {
			where := ""
			if f.Where != "" {
				where = " " + f.Where
			}
			fmt.Fprintf(os.Stderr, "  %s%s: %s\n", f.Rule, where, f.Message)
		}
		if len(res.Pending) > 0 {
			fmt.Fprintf(os.Stderr, "  to apply: workline apply %s\n", strings.Join(res.Pending, " "))
		}
	}
	return exitFor(res.Status)
}

// localRange is the range a merge request of a forge kept in this clone
// judges, its base to its branch, and that branch; why, when the forge
// keeps its branches elsewhere or the request is not here to read.
func localRange(repo, spec string, id int) (rng, branch, why string) {
	f, err := forge.Open(spec, repo)
	switch {
	case err != nil:
		return "", "", err.Error()
	case f == nil:
		return "", "", "no forge to read it from"
	case !forge.KeepsBranches(f):
		return "", "", "its commits are on the forge, not read from here"
	}
	mr, err := f.MergeRequest(id)
	if err != nil {
		return "", "", err.Error()
	}
	tip := ""
	for _, b := range []string{mr.Base, mr.Branch} {
		out, err := exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", "refs/heads/"+b).Output()
		if b == "" || err != nil {
			return "", "", fmt.Sprintf("its branch %q is not in this clone", b)
		}
		tip = strings.TrimSpace(string(out))
	}
	// The line reads the working tree as CI's checkout of the head: one
	// on another commit would be judged in its place.
	if head, _ := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output(); strings.TrimSpace(string(head)) != tip {
		return "", "", fmt.Sprintf("its branch %s is not checked out: run `git switch %s` first, as CI checks out its head", mr.Branch, mr.Branch)
	}
	return mr.Base + ".." + mr.Branch, mr.Branch, ""
}

// writeVerdict writes the line's verdict on the head it judged — the
// range's end, else HEAD — for the merge policy (docs/adr/0042-the-engine-merges-by-the-projects-policy.md).
func writeVerdict(repo, file, rng string, res *states.Result) error {
	v, err := headVerdict(repo, rng, res)
	if err != nil {
		return fmt.Errorf("--verdict: %w", err)
	}
	return landing.WriteVerdict(file, v)
}

// keepLocalVerdict keeps the line's verdict on the head of a merge
// request of the local forge in the clone, for `workline follow` and the
// merge policy (#1322): no job between them to hand a file over. Another
// forge, a project with no merge policy, or CI — whose clone is thrown
// away — keeps nothing, and the route goes on as before.
// The verdict is said on the merge request too: no job's check shows it
// there (#1327).
func keepLocalVerdict(repo, spec, rng string, id int, res *states.Result) (string, error) {
	if spec != "local" || forge.InCI() != "" {
		return "", nil
	}
	if cfg, err := role.LoadProjectConfig(repo); err != nil || cfg.Merge == nil {
		return "", nil
	}
	f, err := forge.Open(spec, repo)
	if err != nil || f == nil || !forge.KeepsBranches(f) {
		return "", nil
	}
	m, ok := f.(forge.Merger)
	if !ok {
		return "", nil
	}
	v, err := headVerdict(repo, rng, res)
	if err != nil {
		return "", err
	}
	kept, err := landing.KeepVerdict(m, v)
	if err != nil {
		return "", err
	}
	if err := landing.SayVerdict(f, id, v); err != nil {
		// Kept all the same: only the comment failed.
		return kept.Message + "; not said on the merge request: " + err.Error(), nil
	}
	return kept.Message, nil
}

// headVerdict is the line's verdict on the head it judged.
func headVerdict(repo, rng string, res *states.Result) (landing.HeadVerdict, error) {
	head := "HEAD"
	if rng != "" {
		head = gitrange.Head(rng)
	}
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--verify", head+"^{commit}").Output()
	switch {
	case err == nil:
		head = strings.TrimSpace(string(out))
	case len(head) != 40 || strings.Trim(head, "0123456789abcdef") != "":
		return landing.HeadVerdict{}, fmt.Errorf("the head judged, %s, is no commit here", head)
	} // a full id not fetched here: the source head of a merge result
	return res.HeadVerdict(head), nil
}
