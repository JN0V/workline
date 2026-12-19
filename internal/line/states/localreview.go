package states

// The local forge's merge requests (#1324): no job runs on a push nor on
// a comment there, so the reconciler does what a forge's would. On each
// open, ready developer's request whose head has no verdict kept, it
// runs the merge-request line and keeps the verdict, for `workline
// follow`; on each a review round is due on, it runs the round. Both
// work in a worktree of the head, detached, removed after: the person's
// checkout is never read nor written (#1328).

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/worktree"
)

// HeadVerdict is the line's verdict on head, as the merge policy reads it
// (ADR-0042).
func (r *Result) HeadVerdict(head string) landing.HeadVerdict {
	v := landing.HeadVerdict{Head: head, Status: r.Status, Findings: r.Findings}
	for _, s := range r.Steps {
		st := landing.StepStatus{Name: s.Name, Status: s.Status}
		if s.Status != verdict.Pass { // what blocked, said on the request (#1327)
			switch {
			case s.Result != nil:
				st.Findings = landing.Blocking(s.Result.Findings)
			case s.Gate != nil:
				st.Findings = landing.Blocking(s.Gate.Findings)
			}
		}
		v.Steps = append(v.Steps, st)
	}
	return v
}

// ShowGates shows on a merge request what its line's gates found the
// change adds, as `workline apply --gates` does in CI: the summary
// comment that wakes the developer's review round. Set by the command,
// whose report writes it; nil shows nothing.
var ShowGates func(from runner.FromMergeRequest, r *Result) []verdict.Finding

// runsHere says the reconciler runs the merge requests' events itself:
// a forge kept in this clone, on a person's machine, not listing, its
// acts applied (a run that applies nothing starts none).
func runsHere(f forge.Forge, o runner.Options) bool {
	return forge.KeepsBranches(f) && forge.InCI() == "" && o.Inputs[ReconcileInput] != "list" && !o.NoApply && !o.DryRun
}

// machineError says the line's findings hold a machine error: an agent
// out of reach, its answer unread, the engine failing. Its red is no
// verdict on the head: the next reconcile runs it again.
func machineError(findings []verdict.Finding) string {
	for _, f := range findings {
		switch f.Rule {
		case "agent-unavailable", "engine-error", "agent-invalid-output", "config-invalid":
			return f.Rule
		}
	}
	return ""
}

// CheckedOut says where branch is checked out, in repo or one of its
// worktrees; "" nowhere.
func CheckedOut(repo, branch string) string {
	out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return ""
	}
	tree := ""
	for _, l := range strings.Split(string(out), "\n") {
		if t, ok := strings.CutPrefix(l, "worktree "); ok {
			tree = t
		}
		if l == "branch refs/heads/"+branch {
			return tree
		}
	}
	return ""
}

// localLines runs the merge-request line on each open, ready developer's
// request of a forge kept in this clone whose head has no verdict kept,
// up to reconcile-max (started), and keeps its verdict there. A draft
// waits to be marked ready: the merge policy merges none. It returns how
// many it ran.
func localLines(res *Result, cfg *routing.Config, f forge.Forge, spec string, o runner.Options, started *int) int {
	m, ok := f.(forge.Merger)
	if !ok || len(cfg.Events["merge-request"]) == 0 || !runsHere(f, o) {
		return 0
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "lines-unread", Level: "warn", Where: "merge requests",
			Message: "the developer's merge requests not read, so none is reviewed: " + forge.Said(err)})
		return 0
	}
	ran := 0
	for _, mr := range mrs {
		if !strings.HasPrefix(mr.Branch, devmark.Branch) || mr.Draft || mr.Base == "" {
			continue
		}
		where := fmt.Sprintf("!%d", mr.ID)
		head := TipOf(o.Repo, mr.Branch)
		if head == "" {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "line-not-run", Level: "warn", Where: where,
				Message: fmt.Sprintf("its branch %s is not in this clone: its line is not run", mr.Branch)})
			continue
		}
		if class, _, err := m.Verdict(head); err != nil || class != "" {
			continue // judged already, or said by follow
		}
		if *started >= cfg.ReconcileMax {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "reconcile-left", Level: "info", Where: where,
				Message: fmt.Sprintf("its head %s to review, past reconcile-max (%d) this run: the next run reviews it", wording.Short(head), cfg.ReconcileMax)})
			continue
		}
		*started++
		ran++
		inTree(res, o.Repo, head, where, func(tree string) {
			lo := inTreeOptions(o, tree)
			lo.Target, lo.Branch = &forge.Target{Kind: "merge-request", ID: mr.ID}, mr.Branch
			lo.Inputs = map[string]string{"range": mr.Base + ".." + head}
			r := RunWith("merge-request", lo, &Gates{})
			res.Steps = append(res.Steps, r.Steps...)
			res.Findings = append(res.Findings, r.Findings...)
			res.AgentCalls += r.AgentCalls
			res.Calls = append(res.Calls, r.Calls...)
			if why := machineError(r.Findings); r.Status == verdict.BlockedExternal || why != "" { // no verdict: run again
				if why == "" {
					why = r.Status
				}
				res.Findings = append(res.Findings, verdict.Finding{Rule: "line-ran", Level: "warn", Where: where,
					Message: fmt.Sprintf("its merge-request line failed on %s (%s): %s; no verdict kept, it runs again at the next reconcile", wording.Short(head), why, r.Summary)})
				return
			}
			v := r.HeadVerdict(head)
			kept, err := landing.KeepVerdict(m, v)
			if err != nil {
				res.Findings = append(res.Findings, verdict.Finding{Rule: "verdict-not-kept", Level: "warn", Where: where,
					Message: fmt.Sprintf("the line's verdict is not kept in the clone (%v): it runs again at the next reconcile", err)})
				return
			}
			if err := landing.SayVerdict(f, mr.ID, v); err != nil { // kept all the same (#1327)
				kept.Message += "; not said on the merge request: " + err.Error()
			}
			if ShowGates != nil { // no job shows them here
				res.Findings = append(res.Findings, ShowGates(runner.FromMergeRequest{Repo: o.Repo, RolesDir: o.RolesDir, Forge: spec, ID: mr.ID, Head: head}, r)...)
			}
			res.Findings = append(res.Findings, verdict.Finding{Rule: "line-ran", Level: "info", Where: where,
				Message: fmt.Sprintf("its merge-request line ran on %s: %s; %s", wording.Short(head), r.Summary, kept.Message)})
		})
	}
	return ran
}

// localRound runs the review round due on mr, the developer's, in a
// worktree of its head: its commit lands on its branch, never in the
// person's checkout.
func localRound(res *Result, cfg *routing.Config, o runner.Options, mr forge.MergeRequest) {
	where := fmt.Sprintf("!%d", mr.ID)
	head := TipOf(o.Repo, mr.Branch)
	if head == "" {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "round-not-run", Level: "warn", Where: where,
			Message: fmt.Sprintf("its branch %s is not in this clone: its review round is not run", mr.Branch)})
		return
	}
	// Its commit moves the branch: git moves none checked out elsewhere,
	// and the round's work would be lost with its worktree.
	if at := CheckedOut(o.Repo, mr.Branch); at != "" {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "round-not-run", Level: "warn", Where: where,
			Message: fmt.Sprintf("its branch %s is checked out in %s: its review round is not run; check another branch out there, or run `workline develop --merge-request %d` in it", mr.Branch, at, mr.ID)})
		return
	}
	inTree(res, o.Repo, head, where, func(tree string) {
		ro := inTreeOptions(o, tree)
		ro.Role, ro.Event, ro.Command = developerRole, "review", "workline develop"
		ro.Target = &forge.Target{Kind: "merge-request", ID: mr.ID}
		ran := len(res.Steps)
		_, status := runRole(res, cfg, ro, 0)
		res.Status = worst(res.Status, status)
		if status == verdict.Pass {
			res.Findings = append(res.Findings, CountRuns(nil, 0, runDirs(res.Steps[ran:]))...) // a round's tokens, on its issue (ADR-0064)
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "round-ran", Level: "info", Where: where,
			Message: fmt.Sprintf("its review round ran on %s: %s", wording.Short(head), status)})
	})
}

// localAnswers runs the tester's answer on each of its open Drafts an
// objection waits on (#1265): the review's test findings the developer
// sent there, or the developer's own objection. A forge's job runs it on
// the comment (ADR-0055); in this clone none does, so the reconciler
// does, in a worktree of the Draft's head, counted in reconcile-max.
func localAnswers(res *Result, cfg *routing.Config, f forge.Forge, o runner.Options, started *int) int {
	th, ok := f.(forge.Threaded)
	if !ok || !cfg.Runs("tester") || !runsHere(f, o) {
		return 0
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "answers-unread", Level: "warn", Where: "merge requests",
			Message: "the tester's Drafts not read, so no objection on them is answered: " + forge.Said(err)})
		return 0
	}
	answered := 0
	for _, mr := range mrs {
		if !strings.HasPrefix(mr.Branch, testmark.TestsBranch) {
			continue
		}
		where := fmt.Sprintf("!%d", mr.ID)
		threads, err := th.Threads(mr.ID)
		if err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answers-unread", Level: "warn", Where: where,
				Message: "its conversations on lines not read, so no objection there is answered: " + forge.Said(err)})
			continue
		}
		if !testmark.ObjectionsWait(threads) {
			continue
		}
		target := forge.Target{Kind: "merge-request", ID: mr.ID}
		tried, said, err := answerTried(f, target)
		if err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answers-unread", Level: "warn", Where: where,
				Message: "its comments not read, so no objection there is answered: " + forge.Said(err)})
			continue
		}
		if said {
			// Its answer ran on these comments and wrote none: said on the
			// Draft already; a new comment, or the command, runs it again.
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-waits", Level: "info", Where: where,
				Message: fmt.Sprintf("the tester's answer ran on its objection and wrote none, as said on it: a comment there runs it again, or `workline test answer --merge-request %d`", mr.ID)})
			continue
		}
		if *started >= cfg.ReconcileMax {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "reconcile-left", Level: "info", Where: where,
				Message: fmt.Sprintf("an objection waits on the tester's answer, past reconcile-max (%d) this run: the next run answers it", cfg.ReconcileMax)})
			continue
		}
		head := TipOf(o.Repo, mr.Branch)
		if head == "" {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-not-run", Level: "warn", Where: where,
				Message: fmt.Sprintf("its branch %s is not in this clone: the objection on it is not answered", mr.Branch)})
			continue
		}
		if at := CheckedOut(o.Repo, mr.Branch); at != "" {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-not-run", Level: "warn", Where: where,
				Message: fmt.Sprintf("its branch %s is checked out in %s: the objection on it is not answered; check another branch out there, or run `workline test answer --merge-request %d` in it", mr.Branch, at, mr.ID)})
			continue
		}
		*started++
		status := ""
		inTree(res, o.Repo, head, where, func(tree string) {
			ao := inTreeOptions(o, tree)
			ao.Role, ao.Event, ao.Command = "tester", "objection", "workline test answer"
			ao.Target, ao.Branch = &target, mr.Branch
			ran := len(res.Steps)
			_, status = runRole(res, cfg, ao, 0)
			res.Status = worst(res.Status, status)
			if status == verdict.Pass {
				res.Findings = append(res.Findings, CountRuns(nil, 0, runDirs(res.Steps[ran:]))...) // an answer's tokens, on its issue (ADR-0064)
			}
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-ran", Level: "info", Where: where,
				Message: fmt.Sprintf("the tester's answer to an objection on it ran on %s: %s", wording.Short(head), status)})
			out := outcomeOf(res.Steps[ran:], status)
			if status != verdict.Pass || !needsCode(out) {
				return
			}
			// It said it lacks code (#1443): run again at once, given the
			// files it named; lacking again, a person is asked to name them.
			said := oneLine(out.Said)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-given", Level: "info", Where: where,
				Message: fmt.Sprintf("the tester said it lacks code: its answer runs again at once, given %s", said)})
			in := maps.Clone(ao.Inputs)
			if in == nil {
				in = map[string]string{}
			}
			in[inputname.NeedsInput] = said
			ao.Inputs = in
			ran = len(res.Steps)
			_, status = runRole(res, cfg, ao, 0)
			res.Status = worst(res.Status, status)
			if status == verdict.Pass {
				res.Findings = append(res.Findings, CountRuns(nil, 0, runDirs(res.Steps[ran:]))...)
			}
			if again := outcomeOf(res.Steps[ran:], status); status == verdict.Pass && needsCode(again) {
				why := fmt.Sprintf("the tester said again it lacks code, given what it named: %s; a person names the files it needs in a comment here", oneLine(again.Said))
				res.Findings = append(res.Findings, verdict.Finding{Rule: "needs-spent", Level: "warn", Where: where, Message: why})
				body := "**workline's line** asks a person: " + why + ".\n\n" + needsSpentMarker
				err := f.Sticky(target, body, needsSpentMarker, true)
				if err == nil {
					// A call: a person names the files, and only a new comment mails them (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
					who := forge.Whom(f, o.Repo, testmark.BranchIssue(mr.Branch))
					ask := "the tester lacks code to answer the objection here, given what it named: " + oneLine(again.Said) + ". Please name the files it needs in a comment here."
					if who == "" {
						ask = "The" + strings.TrimPrefix(ask, "the")
					}
					err = forge.Call(f, target, who, record.Inert(ask), forge.CallMarker("needs-spent "+head), needsSpentMarker)
				}
				if err != nil {
					res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-not-said", Level: "warn", Where: where,
						Message: "the tester lacks code, and that is not said on the Draft: " + forge.Said(err)})
				}
			}
		})
		if after, err := th.Threads(mr.ID); err == nil && !testmark.ObjectionsWait(after) {
			answered++
			continue
		}
		// Ran and answered nothing: said on the Draft, never run again on
		// the same comments, each reconcile spending a run (#1265).
		body := fmt.Sprintf("**workline's line** ran the tester's answer on an objection here, and it wrote none (%s). "+
			"Run `workline test answer --merge-request %d` to see why; a new comment here has the next reconcile run it again.\n\n<!-- workline:answer-tried n=%d -->",
			status, mr.ID, tried.n)
		if err := f.Sticky(target, body, answerMarker, true); err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-not-said", Level: "warn", Where: where,
				Message: "its answer wrote nothing, and that is not said on it: " + forge.Said(err)})
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-none", Level: "warn", Where: where,
			Message: fmt.Sprintf("the tester's answer to its objection wrote none (%s): said on it, not run again until a comment there", status)})
	}
	return answered
}

// answersDue lists, with `--input reconcile=list`, the tester's open
// Drafts an objection waits on (#1701): an answer run answers one, and a
// reply or a run that stopped first wakes none, so the CI job starts each
// one's answer. One said tried and answering none waits for a comment.
func answersDue(res *Result, cfg *routing.Config, f forge.Forge, o runner.Options) []Review {
	th, ok := f.(forge.Threaded)
	if !ok || !cfg.Runs("tester") || o.Inputs[ReconcileInput] != "list" {
		return nil
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "answers-unread", Level: "warn", Where: "merge requests",
			Message: "the tester's Drafts not read, so no objection on them is listed: " + forge.Said(err)})
		return nil
	}
	var due []Review
	for _, mr := range mrs {
		if !strings.HasPrefix(mr.Branch, testmark.TestsBranch) {
			continue
		}
		threads, err := th.Threads(mr.ID)
		if err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answers-unread", Level: "warn", Where: fmt.Sprintf("!%d", mr.ID),
				Message: "its conversations on lines not read, so no objection there is listed: " + forge.Said(err)})
			continue
		}
		if !testmark.ObjectionsWait(threads) {
			// None waits for the tester's answer; one may wait for nobody:
			// the tester's word last, its answer refused or code lacked,
			// past 24 h asks a person (#2590).
			askSilent(res, f, o, mr, threads, false)
			continue
		}
		if _, said, err := answerTried(f, forge.Target{Kind: "merge-request", ID: mr.ID}); err == nil && said {
			askSilent(res, f, o, mr, threads, true)
			continue
		}
		// Its answer ran on these same objections at this same head, and
		// left them waiting: refused, failed or wrote none. Started again
		// only on a change (#1701), never each reconcile; past 24 h with
		// no word on either side, a person is asked (#2590).
		if _, _, tried, err := answerState(o.Repo, f, mr, threads); err == nil && tried {
			if askSilent(res, f, o, mr, threads, true) {
				continue
			}
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-tried", Level: "info", Where: fmt.Sprintf("!%d", mr.ID),
				Message: "its answer ran on these objections at this head and left them waiting: a new comment there, or a new head, starts it again"})
			continue
		}
		askSilent(res, f, o, mr, threads, false)
		due = append(due, Review{ID: mr.ID, Branch: mr.Branch})
	}
	return due
}

// askSilent asks a person on each objection of the tester's Draft mr
// that waits for nobody, its thread with no word on either side for
// testmark.Silence (#2590): the builder's word last, the tester's answer
// run on it (ran) and leaving it waiting; or the tester's word last, its
// answer refused or code lacked (testmark.LeftOpen), which no run takes
// up. No side's answer can be assumed: the tests are the tester's, frozen
// to the developer, who may only object to them, and only the tester
// keeps or rewrites them (docs/adr/0055-the-tester-writes-the-acceptance-
// tests-before-the-code.md), so neither side's silence is a yes, and a
// person decides. The call is the one the tester posts on a blocked
// objection, on the issue, keyed by its thread, and its own time says
// which silence it asked on: one posted after the thread's last word is
// this silence's, never posted again; one before it, a later stall's, is
// posted anew. Its labels are left as they are. Says whether one such
// thread is asked about, now or before.
func askSilent(res *Result, f forge.Forge, o runner.Options, mr forge.MergeRequest, threads []forge.Thread, ran bool) bool {
	issue := testmark.BranchIssue(mr.Branch)
	b, ok := f.(forge.Backlog)
	if issue == 0 || !ok {
		return false
	}
	now, asked, where := clock().UTC(), false, fmt.Sprintf("!%d", mr.ID)
	var notes []forge.Note
	read := false
	for _, t := range threads {
		waitsOnRun := ran && testmark.ObjectionWaits(t) // the tester's answer ran and left it waiting
		if !waitsOnRun && !testmark.LeftOpen(t) {
			continue // neither waiting after a run nor left open: not this silence
		}
		objection, answer, again := testmark.Words(t)
		at, dated := testmark.LastWord(t)
		if answer == "" || !dated || now.Sub(at) < testmark.Silence {
			continue // never answered, undated, or a word within the day: its clock runs
		}
		if !read {
			var err error
			if notes, err = b.Notes(forge.Target{Kind: "issue", ID: issue}); err != nil && !errors.Is(err, forge.ErrAuthorsUnknown) {
				res.Findings = append(res.Findings, verdict.Finding{Rule: "answers-unread", Level: "warn", Where: fmt.Sprintf("#%d", issue),
					Message: "its comments not read, so no person is asked about the silent objection on " + where + ": " + forge.Said(err)})
				return false
			}
			read = true
		}
		asked = true
		call, called := testmark.LastCall(notes, t.ID)
		if when, ok := testmark.When(call); called && (!ok || !when.Before(at)) {
			// Posted after the last word, or undated: this silence's call.
			res.Findings = append(res.Findings, verdict.Finding{Rule: "objection-silent", Level: "info", Where: where,
				Message: fmt.Sprintf("its objection (%s) had no word for %s, and a person is asked on #%d: their word in the thread runs the tester's answer again", t.URL, silenceSaid, issue)})
			continue
		}
		renew, renews := f.(forge.Renewer)
		if called && !renews {
			// A forge that posts no call anew would edit the one there,
			// which mails nobody and keeps its time: left as it is.
			res.Findings = append(res.Findings, verdict.Finding{Rule: "objection-silent", Level: "warn", Where: where,
				Message: fmt.Sprintf("its objection (%s) had no word for %s again: a person was asked on #%d before, and this forge posts no call anew, so none is mailed: their word in the thread runs the tester's answer again", t.URL, silenceSaid, issue)})
			continue
		}
		who := forge.Whom(f, o.Repo, issue)
		ask := "A person, " + testmark.DecideAsk + "."
		if who != "" {
			ask = "@" + who + ", " + testmark.DecideAsk + "."
		}
		quote := func(s string) string { return "> " + strings.ReplaceAll(record.Inert(s), "\n", "\n> ") }
		var body strings.Builder
		fmt.Fprintf(&body, "%s\n\n**workline's line** asks a person: the objection to the tester's test `%s`, merge request %d ([the thread](%s)), "+
			"had no word on either side for %s, since %s. The tester's answer ran on it and left it waiting: neither side will answer the other.\n\n",
			ask, t.Path, mr.ID, t.URL, silenceSaid, at.UTC().Format("2006-01-02 15:04 UTC"))
		fmt.Fprintf(&body, "The developer objects:\n\n%s\n\n", quote(objection))
		fmt.Fprintf(&body, "The tester's last answer:\n\n%s\n\n", quote(answer))
		if again != "" {
			fmt.Fprintf(&body, "The developer's last word, after it:\n\n%s\n\n", quote(again))
		}
		body.WriteString("**Next**: a person decides in the thread whether the test is kept or changed, and why; the tester's answer then follows the decision.")
		target, marker := forge.Target{Kind: "issue", ID: issue}, testmark.CallMarker(t.ID)
		post := func() error { return f.Sticky(target, body.String(), marker, true) }
		if called {
			// An earlier call edited would mail nobody: posted anew.
			post = func() error { return renew.Renew(target, body.String(), marker) }
		}
		if err := post(); err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-not-said", Level: "warn", Where: where,
				Message: fmt.Sprintf("its objection (%s) had no word for %s, and no person is asked on #%d: %s", t.URL, silenceSaid, issue, forge.Said(err))})
			continue
		}
		notes = append(notes, forge.Note{Body: body.String() + "\n\n" + marker, Created: now.Format(time.RFC3339)})
		res.Findings = append(res.Findings, verdict.Finding{Rule: "objection-silent", Level: "warn", Where: where,
			Message: fmt.Sprintf("its objection (%s) had no word for %s: a person is asked on #%d", t.URL, silenceSaid, issue)})
	}
	return asked
}

// silenceSaid is testmark.Silence as the line says it.
const silenceSaid = "24 h"

// needsSpentMarker keys the line's word asking a person to name the files
// the tester's answer lacks.
var needsSpentMarker = forge.Marker("sticky=line/needs-spent")

// answerMarker keys the line's word on a Draft whose objection its
// answer run left unanswered.
var answerMarker = forge.Marker("sticky=line/answer")

// attempt is a Draft's comments as the line counts them for its answer
// run: how many, its own word left out.
type attempt struct{ n int }

var answerTriedAt = regexp.MustCompile(`<!-- workline:answer-tried n=(\d+) -->`)

// answerTried counts the Draft's comments, its own word left out, and
// says whether that word names the same count: its answer ran on these
// comments and wrote none.
func answerTried(f forge.Forge, t forge.Target) (attempt, bool, error) {
	b, ok := f.(forge.Backlog)
	if !ok {
		return attempt{}, false, nil
	}
	comments, err := b.Comments(t)
	if err != nil {
		return attempt{}, false, err
	}
	a, said := attempt{}, -1
	for _, c := range comments {
		if strings.Contains(c, answerStateMarker) {
			continue // the CI's word, not a comment the answer reads
		}
		if strings.Contains(c, answerMarker) {
			if m := answerTriedAt.FindStringSubmatch(c); m != nil {
				said, _ = strconv.Atoi(m[1])
			}
			continue
		}
		a.n++
	}
	return a, said == a.n, nil
}

// TipOf is branch's commit in repo, "" when it is not there.
func TipOf(repo, branch string) string {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", "refs/heads/"+branch+"^{commit}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// inTreeOptions is o for a run in tree: its roles' folder, given relative to
// where the command runs, made absolute.
func inTreeOptions(o runner.Options, tree string) runner.Options {
	a := runner.Options{Repo: tree, RolesDir: o.RolesDir, AI: o.AI, DefaultAI: o.DefaultAI, Forge: o.Forge}
	if a.RolesDir != "" {
		if abs, err := filepath.Abs(a.RolesDir); err == nil {
			a.RolesDir = abs
		}
	}
	return a
}

// inTree runs do in a worktree of repo at head, detached, removed after;
// one that could not be made is said, do not run.
func inTree(res *Result, repo, head, where string, do func(tree string)) {
	dir, done, err := HeadTree(repo, head)
	if err != nil {
		res.Status = worst(res.Status, verdict.Block)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "tree-not-made", Where: where, Message: err.Error()})
		return
	}
	defer done()
	do(dir)
}

// HeadTree checks head out in a worktree of repo apart, detached, repo's
// .workline/config.yaml laid in it; done removes it. A round or a line
// run there leaves the person's checkout as it was (#1328).
func HeadTree(repo, head string) (tree string, done func(), err error) {
	dir, err := os.MkdirTemp("", "workline-review-")
	if err == nil {
		_ = os.Remove(dir) // git makes it
		err = worktree.Worktree(repo, head, dir)
	}
	if err != nil {
		return "", nil, fmt.Errorf("its head %s could not be checked out apart: %v", wording.Short(head), err)
	}
	done = func() { worktree.RemoveWorktree(repo, dir) }
	if err := sameConfig(repo, dir); err != nil {
		done()
		return "", nil, fmt.Errorf("the project's config could not be laid in its head %s's tree: %v", wording.Short(head), err)
	}
	return dir, done, nil
}

// sameConfig lays repo's .workline/config.yaml, as the reconciler read
// it, in tree: its runs take the line the person runs, even a config not
// committed yet, as a checkout of the head would keep it.
func sameConfig(repo, tree string) error {
	data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(tree, ".workline"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tree, ".workline", "config.yaml"), data, 0o644)
}
