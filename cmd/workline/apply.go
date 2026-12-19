package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	wlreport "github.com/JN0V/workline/cmd/workline/report"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/role"
)

// applyCmd applies judged runs, in the order given — a line's pending runs
// are listed in the line's order — and stops at the first that does not pass.
func applyCmd(args []string) int {
	var dirs []string
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		dirs, args = append(dirs, args[0]), args[1:]
	}
	fs := newFlags("apply")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	lineFile := fs.String("line", "", "apply the runs `workline route --no-apply --json` listed as pending in this file")
	var summaryFiles multi
	fs.Var(&summaryFiles, "summary", "also add a Markdown summary of what was applied to this file, for a CI job's page (repeatable; a file named .html gets HTML)")
	fromMR := fs.Int("from-merge-request", 0, "the runs come from this merge request's own CI run, which its code can change: only their proposals are read, found by name in the runs folder; the repository, the roles and the forge are this job's, and only what that merge request's line may do is applied, to it")
	head := fs.String("head", "", "with --from-merge-request: the commit its run judged; nothing is applied once its branch moved on")
	repo := fs.String("repo", ".", "with --from-merge-request: this job's checkout of the base, whose settings are read")
	forgeSpec := fs.String("forge", "", "with --from-merge-request: github, gitlab (default: the project's `forge` setting)")
	gatesFile := fs.String("gates", "", "with --from-merge-request: show on it what its gates found the change adds, from the result `route --gates-only` printed in its own run: a check's annotations and one summary comment")
	mainFile := fs.String("main", "", "keep what main's run after a merge found, the result `route main --json` printed, in one issue, edited when what it lists changes; with --forge, --repo")
	dryFile := fs.String("release-dry-run", "", "post what a release's dry run found, the result `route release --dry-run --json` printed, in the default branch's issue, edited when what it lists changes; with --forge, --repo")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	if *dryFile != "" {
		if *mainFile != "" || *lineFile != "" || *gatesFile != "" || *fromMR != 0 || len(dirs) > 0 {
			fmt.Fprintln(os.Stderr, "workline: --release-dry-run posts what a release's dry run found, and applies nothing else: no run, --main, --line, --gates nor --from-merge-request")
			return 64
		}
		return keepDryRun(*dryFile, *repo, *forgeSpec, summaryFiles, *asJSON)
	}
	if *mainFile != "" {
		if *lineFile != "" || *gatesFile != "" || *fromMR != 0 || len(dirs) > 0 {
			fmt.Fprintln(os.Stderr, "workline: --main keeps main's findings in its issue, and applies nothing else: no run, --line, --gates nor --from-merge-request")
			return 64
		}
		return keepMain(*mainFile, *repo, *forgeSpec, summaryFiles, *asJSON)
	}
	if *gatesFile != "" && *fromMR == 0 {
		fmt.Fprintln(os.Stderr, "workline: --gates goes with --from-merge-request: its findings are shown on that merge request")
		return 64
	}
	resume := runner.Resume
	var from runner.FromMergeRequest
	if *fromMR != 0 {
		var err error
		if from, err = fromMergeRequest(*fromMR, *head, *repo, *forgeSpec); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 64
		}
		resume = func(listed string) *runner.Result { return runner.ResumeFrom(listed, from) }
	} else if *head != "" {
		fmt.Fprintln(os.Stderr, "workline: --head goes with --from-merge-request")
		return 64
	}
	// What the line's documentalist found on a merge request, shown beside
	// its lines on the head judged, a check's annotations (#412); what its
	// gates found the change adds, so too, with a summary comment (docs/adr/0049-the-inspector-judges-the-new-findings-of-the-projects-tools.md).
	var noted []verdict.Finding
	if *gatesFile != "" {
		shown, err := showGates(from, *gatesFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		noted = append(noted, shown...)
	}
	if *lineFile == "" && *gatesFile != "" && len(dirs) == 0 {
		return nothingToApply(noted, summaryFiles, *asJSON)
	}
	// The runs named here, never a line's result's: one with
	// --from-merge-request is found by name (ResumeFrom), its refusal said.
	var named []string
	if *fromMR == 0 {
		named = append(named, dirs...)
	}
	// What the line of states writes on the issues it ran a step for
	// (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md): after the runs, once they applied.
	var lineStates *states.Result
	if *lineFile != "" {
		data, err := os.ReadFile(*lineFile)
		var l states.Result
		if err == nil {
			err = json.Unmarshal(data, &l)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		if *fromMR != 0 {
			noted = append(landing.Annotate(from, func(read func(string) ([]byte, error)) ([]forge.Annotation, int) {
				var found []wlreport.Item
				for _, i := range wlreport.FromLine(&l) {
					if i.Role == "documentalist" {
						found = append(found, i)
					}
				}
				return wlreport.Annotations(read, found)
			}), noted...)
		}
		dirs = append(dirs, l.Pending...)
		if len(l.States) > 0 && *fromMR == 0 {
			lineStates = &l
		}
		if len(dirs) == 0 && lineStates == nil {
			return nothingToApply(noted, summaryFiles, *asJSON)
		}
		if len(dirs) == 0 {
			res := &runner.Result{Status: verdict.Pass, Summary: "the line's records written on their issues", Applied: []string{}, Refused: []string{}, Findings: noted}
			keepStates(res, lineStates, *repo)
			return applied(res, summaryFiles, *asJSON)
		}
	}
	if len(dirs) == 0 {
		fmt.Fprintln(os.Stderr, "usage: workline apply <run-dir>... | --line <route result> [--json] [--summary <file>]")
		return 64
	}
	for _, d := range named {
		if !runner.RunName(filepath.Base(d)) {
			fmt.Fprintf(os.Stderr, "workline: %q names no run's folder (<date>T<time>.<ns>-<role>): nothing applied\n", d)
			return 64
		}
	}
	res := resume(dirs[0])
	failed := res.Findings   // the findings of the run that did not apply
	stopped := len(dirs) - 1 // the last run applied
	var ran []string         // the runs applied, their folders: their tokens counted (docs/adr/0064-size-is-a-target-not-a-wall.md)
	if res.Status == verdict.Pass {
		ran = append(ran, res.RunDir)
	}
	for i, d := range dirs[1:] {
		if res.Status != verdict.Pass {
			stopped = i
			break
		}
		next := resume(d)
		failed = next.Findings
		if next.Status == verdict.Pass {
			ran = append(ran, next.RunDir)
		}
		res.Status, res.Summary, res.RunDir = next.Status, next.Summary, next.RunDir
		res.Applied = append(res.Applied, next.Applied...)
		res.Refused = append(res.Refused, next.Refused...)
		res.Findings = append(res.Findings, next.Findings...)
		res.Handoffs = append(res.Handoffs, next.Handoffs...)
		if next.Issues != "" {
			res.Issues, res.Waiting = next.Issues, next.Waiting
		}
	}
	res.Findings = append(noted, res.Findings...)
	// A run on a merge request counts on the issue it closes; one from that
	// merge request's own CI, on that merge request, whatever it names.
	var counter forge.Forge
	if *fromMR != 0 {
		counter, _ = forge.Open(from.Forge, from.Repo)
	}
	if *fromMR == 0 || counter != nil {
		res.Findings = append(res.Findings, states.CountRuns(counter, *fromMR, ran)...)
	}
	if lineStates != nil && res.Status == verdict.Pass {
		keepStates(res, lineStates, *repo)
	} else if lineStates != nil {
		countApplyFailure(res, lineStates, *repo, dirs[stopped], failed)
	}
	// The runs after the one that stopped are not applied: said, with the
	// command that resumes them all, never left out of the job's page.
	if left := dirs[stopped+1:]; len(left) > 0 {
		runs := "runs"
		if len(left) == 1 {
			runs = "run"
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "runs-not-applied", Where: dirs[stopped], Level: "error",
			Message: fmt.Sprintf("%d %s after it not applied; once it is fixed, resume with: workline apply %s",
				len(left), runs, strings.Join(dirs[stopped:], " "))})
	}
	return applied(res, summaryFiles, *asJSON)
}

// applied says what apply did: in the job's summary, then as JSON or
// for a person.
func applied(res *runner.Result, summaryFiles []string, asJSON bool) int {
	if err := wlreport.AppendSummary(summaryFiles, wlreport.RoleSummary("apply", "", res)); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return exitFor(res.Status)
}

// keepStates writes the line's records on the issues it ran a step for
// (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md), on the forge the line read; one not written blocks.
func keepStates(res *runner.Result, l *states.Result, repo string) {
	fail := func(err error) {
		res.Status = verdict.Block
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unwritten", Message: err.Error()})
	}
	root, err := gitRoot(repo)
	if err != nil {
		fail(errors.New("not in a git repository"))
		return
	}
	spec := l.Forge
	if spec == "" {
		cfg, err := role.LoadProjectConfig(root)
		if err != nil {
			fail(err)
			return
		}
		spec = cfg.Forge
	}
	f, err := forge.Open(spec, root)
	if err != nil {
		fail(err)
		return
	}
	if err := states.WriteStates(f, root, l); err != nil {
		fail(err)
		return
	}
	for _, w := range l.States {
		res.Applied = append(res.Applied, fmt.Sprintf("the line's record on #%d", w.Issue))
	}
}

// countApplyFailure counts the failure of an apply on the issues the line
// ran a step for, as a machine error in their records (#1775, #2402): the
// next reconcile does not run the developer again at once, and its tries
// end in a block a person is told of. An engine error keeps its kind; any
// other failure, a branch not pushed or an intention refused, is said by
// the first error of the failed run, else its summary.
func countApplyFailure(res *runner.Result, l *states.Result, repo, run string, own []verdict.Finding) {
	said, engineError := "", false
	for _, f := range own {
		if f.Rule == "engine-error" {
			said, engineError = f.Message, true
			break
		}
	}
	if !engineError {
		// The first error, in the order listed: "error", or a finding
		// that blocks (no level), as the apply's own not-pushed is.
		for _, f := range own {
			if f.Level == "error" || f.Blocks() {
				said = f.Message
				break
			}
		}
	}
	if said == "" {
		said = res.Summary
	}
	if said == "" {
		said = "the apply failed"
	}
	fail := func(err error) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unwritten", Message: "the failure of " + filepath.Base(run) + " is not counted: " + err.Error()})
	}
	root, err := gitRoot(repo)
	if err != nil {
		fail(errors.New("not in a git repository"))
		return
	}
	spec := l.Forge
	if spec == "" {
		cfg, err := role.LoadProjectConfig(root)
		if err != nil {
			fail(err)
			return
		}
		spec = cfg.Forge
	}
	f, err := forge.Open(spec, root)
	if err != nil {
		fail(err)
		return
	}
	if err := states.CountApplyFailure(f, root, l, said, run, engineError); err != nil {
		fail(err)
	}
}

// keepMain keeps what main's run after a merge found in one issue
// (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md): opened when there is something to list, edited when what
// it lists changes, left as it is when nothing is new or gone. The run's
// result is data its job wrote: what it says is cut and defused.
func keepMain(file, repo, forgeSpec string, summaryFiles []string, asJSON bool) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fail(err)
	}
	var r states.Result
	if err := json.Unmarshal(data, &r); err != nil {
		return fail(fmt.Errorf("--main %s: %v", file, err))
	}
	if r.Event != states.MainEvent {
		return fail(fmt.Errorf("--main %s: not the result of `workline route main`", file))
	}
	root, err := gitRoot(repo)
	if err != nil {
		return fail(errors.New("not in a git repository"))
	}
	if forgeSpec == "" {
		cfg, err := role.LoadProjectConfig(root)
		if err != nil {
			return fail(err)
		}
		forgeSpec = cfg.Forge
	}
	f, err := forge.Open(forgeSpec, root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	b, ok := f.(forge.Backlog)
	if f == nil || !ok {
		fmt.Fprintln(os.Stderr, "workline: --main needs a forge (--forge github, gitlab…) to keep its issue")
		return 64
	}
	open, err := b.Issues()
	if err != nil {
		return fail(err)
	}
	now, id := "", 0
	for _, is := range open {
		if is.Title == wlreport.MainTitle && !is.Closed {
			now, id = is.Body, is.ID
			break
		}
	}
	body, changed, found := wlreport.MainIssue(&r, now)
	res := &runner.Result{Status: verdict.Pass, Applied: []string{}, Refused: []string{}}
	switch {
	case !changed && id != 0:
		res.Summary = fmt.Sprintf("nothing new nor gone on the default branch: issue #%d left as it is", id)
	case !changed:
		res.Summary = "nothing found on the default branch: no issue opened"
	default:
		n, err := f.KeepIssue(wlreport.MainTitle, record.Inert(body), found)
		if err != nil {
			return fail(err)
		}
		res.Summary = fmt.Sprintf("issue #%d kept: what the default branch's run found changed", n)
		res.Applied = append(res.Applied, fmt.Sprintf("issue #%d", n))
		id = n
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "main-issue", Message: res.Summary})
	// Red, each open merge request into it is told, once a red spell: a
	// check red there for it is the base's (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md, cut 2).
	if since := wlreport.RedSince(body); since != "" && id != 0 && r.Main != nil {
		n, err := noteBaseRed(f, root, r.Main.Head, since, id)
		if err != nil {
			return fail(err)
		}
		if n > 0 {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "base-red", Message: fmt.Sprintf("the default branch red since %s: the open merge requests into it told, once each: %d", since, n)})
		}
	}
	if err := wlreport.AppendSummary(summaryFiles, wlreport.RoleSummary("apply --main", "", res)); err != nil {
		return fail(err)
	}
	if asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return 0
}

// noteBaseRed says, on each open merge request whose base holds head, that
// the default branch's run is red since a commit, from merges each green
// alone: a check red there for it is not the merge request's own. One
// comment each, by the commit main turned red at. It returns how many it
// looked at.
func noteBaseRed(f forge.Forge, repo, head, since string, issue int) (int, error) {
	open, err := f.ListMergeRequests()
	if err != nil {
		return 0, err
	}
	holds, n := map[string]bool{}, 0
	for _, mr := range open {
		held, read := holds[mr.Base]
		if !read {
			for _, ref := range []string{"refs/remotes/origin/" + mr.Base, "refs/heads/" + mr.Base} {
				if exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", head, ref).Run() == nil {
					held = true
					break
				}
			}
			holds[mr.Base] = held
		}
		if !held {
			continue
		}
		body := fmt.Sprintf("**Base red, not yours**: the default branch's run is red since `%.7s`, from merges each green alone (#%d). A check red here for that is the base's, not this merge request's: it clears once the base is fixed.", since, issue)
		// Its state comment, edited at each red: nobody on it acts (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
		if err := f.Sticky(forge.Target{Kind: "merge-request", ID: mr.ID}, body, forge.Marker("base-red"), true); err != nil {
			return 0, err
		}
		n++
	}
	return n, nil
}

// keepDryRun posts what a release's dry run found (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md) in a part of
// the default branch's issue, put in, edited, or taken out when nothing
// holds. The run's result is data its job wrote: what it says is cut and
// defused.
func keepDryRun(file, repo, forgeSpec string, summaryFiles []string, asJSON bool) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fail(err)
	}
	var r states.Result
	if err := json.Unmarshal(data, &r); err != nil {
		return fail(fmt.Errorf("--release-dry-run %s: %v", file, err))
	}
	if r.DryRun == nil {
		return fail(fmt.Errorf("--release-dry-run %s: not the result of `workline route release --dry-run`", file))
	}
	d := r.DryRun
	root, err := gitRoot(repo)
	if err != nil {
		return fail(errors.New("not in a git repository"))
	}
	if forgeSpec == "" {
		cfg, err := role.LoadProjectConfig(root)
		if err != nil {
			return fail(err)
		}
		forgeSpec = cfg.Forge
	}
	f, err := forge.Open(forgeSpec, root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	b, ok := f.(forge.Backlog)
	if f == nil || !ok {
		fmt.Fprintln(os.Stderr, "workline: --release-dry-run needs a forge (--forge github, gitlab…) to post what it found")
		return 64
	}
	res := &runner.Result{Status: verdict.Pass, Applied: []string{}, Refused: []string{}}
	open, err := b.Issues()
	if err != nil {
		return fail(err)
	}
	now, id := "", 0
	for _, is := range open {
		if is.Title == wlreport.MainTitle && !is.Closed {
			now, id = is.Body, is.ID
			break
		}
	}
	var said []string
	if body, changed := wlreport.WithDryRun(now, d); changed && (id != 0 || len(d.Holds) > 0) {
		n, err := f.KeepIssue(wlreport.MainTitle, record.Inert(body), true)
		if err != nil {
			return fail(err)
		}
		said = append(said, fmt.Sprintf("issue #%d kept: what would hold the release changed", n))
		res.Applied = append(res.Applied, fmt.Sprintf("issue #%d", n))
	} else if id != 0 {
		said = append(said, fmt.Sprintf("nothing new nor gone for the release: issue #%d left as it is", id))
	} else {
		said = append(said, "nothing would hold the release: no issue opened")
	}
	res.Summary = strings.Join(said, "; ")
	res.Findings = append(res.Findings, verdict.Finding{Rule: "release-dry-run", Message: res.Summary})
	if err := wlreport.AppendSummary(summaryFiles, wlreport.RoleSummary("apply --release-dry-run", "", res)); err != nil {
		return fail(err)
	}
	if asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return 0
}

// nothingToApply ends an apply the line proposed nothing to, its findings
// said.
func nothingToApply(noted []verdict.Finding, summaryFiles []string, asJSON bool) int {
	res := &runner.Result{Status: verdict.Pass, Summary: "nothing to apply: the line proposed nothing",
		Applied: []string{}, Refused: []string{}, Findings: noted}
	if err := wlreport.AppendSummary(summaryFiles, wlreport.Summary{Title: "apply", Status: verdict.Pass, NothingToApply: true, Findings: noted}); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return 0
}

// showGates shows on the merge request what its gates found the change
// adds, from the result a run of the gates alone printed in its own CI
// run: data that run's code could have written, capped and defused.
func showGates(from runner.FromMergeRequest, file string) ([]verdict.Finding, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var r states.Result
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("--gates %s: %v", file, err)
	}
	return gatesShown(from, &r), nil
}

// gatesShown shows on the merge request what the gates of r, a run of
// its line, found the change adds: from a CI job's result, or from the
// reconciler's run on a forge kept in this clone (states.ShowGates). The
// summary comment lists as many rules as the reviewer's `findings-weigh-at`
// lets it list findings (docs/adr/0049-the-inspector-judges-the-new-findings-of-the-projects-tools.md).
func gatesShown(from runner.FromMergeRequest, r *states.Result) []verdict.Finding {
	g := wlreport.Gates(r, from.Head)
	entries := 10 // the reviewer's default
	if cfg, err := role.LoadProjectConfig(from.Repo); err == nil {
		// A whole number from 1, however it was read: YAML's int, JSON's
		// float; any other value leaves the default.
		switch n := cfg.Roles["reviewer"].Settings["findings-weigh-at"].(type) {
		case int:
			if n >= 1 {
				entries = n
			}
		case int64:
			if n >= 1 {
				entries = int(n)
			}
		case float64:
			if n >= 1 && n == float64(int(n)) {
				entries = int(n)
			}
		}
	}
	return landing.ShowGates(from, landing.GatesToShow{Notes: g.Notes, Title: g.Title(), Summary: g.Summary(),
		Comment: func(url string) string { return g.Comment(url, entries) }, Worth: g.Worth(), New: g.New})
}

// fromMergeRequest is what `apply --from-merge-request` takes from this
// job: its checkout of the base, its engine's roles, its forge.
func fromMergeRequest(id int, head, repo, forgeSpec string) (runner.FromMergeRequest, error) {
	if head == "" {
		return runner.FromMergeRequest{}, errors.New("--from-merge-request needs --head, the commit its run judged")
	}
	root, err := gitRoot(repo)
	if err != nil {
		return runner.FromMergeRequest{}, errors.New("not in a git repository")
	}
	if forgeSpec == "" {
		cfg, err := role.LoadProjectConfig(root)
		if err != nil {
			return runner.FromMergeRequest{}, err
		}
		forgeSpec = cfg.Forge
	}
	roles, err := resolveRoles(os.Getenv("WORKLINE_ROLES"))
	if err != nil {
		return runner.FromMergeRequest{}, err
	}
	return runner.FromMergeRequest{Repo: root, RolesDir: roles, Forge: forgeSpec, ID: id, Head: head}, nil
}
