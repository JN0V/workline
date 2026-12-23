package developer

// Its branch behind the base, merging clean, its merge held for it
// (docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md,
// decision 12): `follow` says it on the request, its record in it, and
// merges nothing. Or its project checks red, nothing else asked: the
// round finds it behind itself (checksBehind, #3255). The developer's
// next round brings the branch up to date: its own code merges the base
// in, a merge commit, the branch's head first, and proves it on the
// tests, red on the base too aside (#2555). Green, pushed with no
// agent. Red, its agent fixes the merge, in the files the base brought
// and the branch's own; the engine proves it again and pushes it, a red
// still there said, the next round's (mergeReds). Not settled, its
// issue blocked for a person, as a merge round in conflict (conflict.go).

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/worktree"
)

// behindDue says a round is due to bring its branch up to date: `follow`
// said it behind at head, the branch's head now, its record the refused
// merge's (conflictAt), no round failed at it, and head does not hold the
// base yet; in conflict, conflictDue's (a base not fetched here counts).
func behindDue(kept forge.Kept, a devmark.Act, repo, head string) (base string, due bool) {
	h, b, ok := conflictAt(kept)
	if !ok || head == "" || h != head || a.Conflict == head {
		return "", false
	}
	if _, err := gitcmd.Trimmed(repo, "cat-file", "-e", b+"^{commit}"); err == nil {
		if exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", b, head).Run() == nil {
			return "", false // merged in since
		}
		if _, files, err := worktree.MergeTree(repo, head, b); err != nil || len(files) > 0 {
			return "", false // in conflict: the merge round's
		}
	}
	return b, true
}

// checksBehind says a round is due to bring its branch up to date before
// it asks its red project checks, nothing else asked: the base may have
// fixed them since the branch was cut, and no rule of the forge holds it
// behind for `follow` to say it. Due when head lacks the base's tip as
// this clone holds it (branchHead); in conflict with it, conflictNow took
// it before. Once a check: with the base merged in for each of them
// already (triedKey), still red, they are asked, the base not merged in
// again as it moves, until a person sends the issue back. A merge made
// for anything else (the one its branch was born with, a conflict's, a
// person's) tried nothing for them. Not due when a merge round failed at
// head (Conflict), but sent back with the base merging clean: a conflict
// gets one round, a person settles it; nor, with no agent, on a merge proven
// red here with none (RedMerge): its red is asked as any. A run with an
// agent proves that merge again and has it fixed.
func checksBehind(f forge.Forge, r round, repo, head string, mr forge.MergeRequest) (base string, due bool) {
	a := r.Record
	tried := func(x devmark.Asked) bool { return !r.Back && slices.Contains(a.Seen, triedKey(x)) }
	if head == "" || mr.Base == "" || a.Conflict == head && !r.Back || !slices.ContainsFunc(r.Asked, func(x devmark.Asked) bool { return !tried(x) }) ||
		slices.ContainsFunc(r.Asked, func(x devmark.Asked) bool { return x.Holds != checkHolds }) {
		return "", false
	}
	tip := branchHead(f, repo, mr.Base)
	ai := os.Getenv("WORKLINE_AI")
	if tip == "" || (ai == "" || ai == "none") && a.RedMerge == head+" "+tip || exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", tip, head).Run() == nil {
		return "", false
	}
	if a.Conflict == head {
		if _, files, err := worktree.MergeTree(repo, head, tip); err != nil || len(files) > 0 {
			return "", false
		}
	}
	return tip, true
}

// triedKey is a red check's key among those its record saw (Act.Seen)
// once the base was merged in for it.
func triedKey(check devmark.Asked) string { return "behind|" + check.Key }

// triedKeys are the keys of the red checks round r merged the base in
// for, those a keeps already left out.
func triedKeys(a devmark.Act, r round) []string {
	var out []string
	for _, x := range r.Asked {
		if x.Holds == checkHolds && !slices.Contains(a.Seen, x.Key) {
			out = append(out, x.Key)
		}
	}
	return out
}

// behindHolds is who asks a round to bring its branch up to date: the
// base, by its new commits.
const behindHolds = "the base"

// behindPre merges base into its branch's head, in this clone, and proves
// it: green, post pushes it, no agent asked; red, its agent fixes the
// merge; not run whole, nothing pushed, tried again at the next round;
// or, unproven given (red, the round of red checks, checksBehind), why it
// was not proven set in it, nothing written: that round asks them as any.
func behindPre(runDir, repo string, s Settings, f forge.Forge, b forge.Backlog, mr forge.MergeRequest, a devmark.Act, head, base string, red round, unproven *string) int {
	where := fmt.Sprintf("merge request %d", mr.ID)
	if _, err := gitcmd.Trimmed(repo, "cat-file", "-e", base+"^{commit}"); err != nil {
		_ = exec.Command("git", "-C", repo, "fetch", "-q", "origin", mr.Base).Run()
	}
	tree, files, err := worktree.MergeTree(repo, head, base)
	if err != nil {
		return fail(fmt.Errorf("%s merged into its head, in memory: %w", mr.Base, err))
	}
	if len(files) > 0 {
		return conflictPre(runDir, repo, s, f, b, mr, a, head, base) // in conflict since
	}
	// Proven red here already, with no agent then and none now: the whole
	// test command is not run again on the same merge.
	ai := os.Getenv("WORKLINE_AI")
	noAgent := ai == "" || ai == "none"
	tried := head + " " + base
	if noAgent && a.RedMerge == tried {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no agent: the merge's red waits for a run with one, no round counted",
			Findings: []verdict.Finding{{Rule: "no-agent", Level: "warn", Where: where,
				Message: fmt.Sprintf("behind %[1]s, it merges clean, but its tests were red on this merge already, at this head and this %[1]s: not proven again until either moves or a run has an agent", mr.Base)}}})
	}
	a.RedMerge = ""
	brought, err := broughtBy(repo, head, base)
	if err != nil {
		return fail(err)
	}
	own, err := broughtBy(repo, base, head) // what its branch changed since it forked
	if err != nil {
		return fail(err)
	}
	r := round{MR: mr.ID, Branch: mr.Branch, Record: a, At: head, Merge: base, Behind: true, Brought: brought, Own: own, Back: red.Back,
		Asked: []devmark.Asked{{Key: "behind|" + base, Where: mr.Base, Holds: behindHolds, Text: "its branch is behind " + mr.Base + ", which merges in clean"}}}
	for _, x := range red.Asked { // what the base is merged in for, kept once it is pushed
		r.Asked = append(r.Asked, devmark.Asked{Key: triedKey(x), Where: x.Where, Holds: x.Holds, Text: x.Text})
	}
	if r.Base, err = mergeCommit(repo, tree, head, base, "workline: "+mr.Base+" merged in"); err != nil {
		return fail(err)
	}
	// The proof on the merge itself, both parents' code: the whole test
	// command; a red on the base too is not the merge's.
	sorted := s
	sorted.sortCommit = true
	p, _ := Prove(repo, r.Base, nil, union(a.Acceptance, union(a.Code, a.Tests)), Again(a.Proof), sorted)
	r.Proof = &p
	switch p.Result {
	case devmark.Green:
		if err := writeIn(runDir, roundFile, r); err != nil {
			return fail(err)
		}
		return 0 // post pushes it, no agent asked
	case devmark.Red:
	default:
		if unproven != nil {
			*unproven = p.Said()
			return 0
		}
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "behind " + mr.Base + ": its merge not proven, nothing pushed",
			Findings: []verdict.Finding{{Rule: "merge-unproven", Level: "warn", Where: where,
				Message: fmt.Sprintf("behind %s, it merges clean, but the tests could not be run whole on the merge (%s): nothing pushed, no round counted; tried again at the next round", mr.Base, p.Said())}}})
	}
	if noAgent {
		// Its record keeps the head and base proven red: the next run with
		// no agent does not prove them again (RedMerge).
		r.NoAgent = fmt.Sprintf("behind %s, it merges clean, but %s on the merge: fixing it is judgement on code; with no agent, nothing is pushed (principle 5)", mr.Base, p.Said())
		r.Record.RedMerge = tried
		if err := writeIn(runDir, roundFile, r); err != nil {
			return fail(err)
		}
		return writeIntents(runDir, "fallback.yaml", []intent.Intention{{Kind: "comment", Value: map[string]any{"sticky": devmark.RecordKey, "body": recordBody(r.Record)}}})
	}
	if contract.Backstop != nil {
		said, err := contract.Backstop(f, repo, a.Issue)
		if err != nil {
			return external(err)
		}
		if said != "" {
			r.Backstop = said
			if err := writeIn(runDir, roundFile, r); err != nil {
				return fail(err)
			}
			return writeIntents(runDir, "fallback.yaml", stopped(r, repo, a.Issue))
		}
	}
	is, bounds, err := roundBounds(f, b, repo, a, a.Issue)
	if err != nil {
		return external(err)
	}
	if err := writeIn(runDir, roundFile, r); err != nil {
		return fail(err)
	}
	ts, tsErr := testerSettings(repo)
	return ask(runDir, repo, r.Base, bounds, behindTask(r, mr.Base, p, *is, bounds, s, ts.Command, tsErr))
}

// behindTask is the round's question when the base, merged in clean,
// turns the tests red: the reds, the files it may edit, then the issue.
func behindTask(r round, baseName string, p devmark.Proof, is forge.Issue, b Bounds, s Settings, test string, testErr error) string {
	var t strings.Builder
	fmt.Fprintf(&t, "# Bring your pull request %d up to date with %s, for issue #%d: %s\n\n", r.MR, baseName, is.ID, is.Title)
	fmt.Fprintf(&t, "Other changes merged into %[1]s since your pull request was written. Your worktree holds your branch with %[1]s merged in, with no conflict; "+
		"but on that merge, the tests are red: %[2]s.\n\n", baseName, p.Said())
	if len(r.Brought) > 0 {
		fmt.Fprintf(&t, "The files %s changed since your branch forked from it:\n\n", baseName)
		for _, f := range r.Brought {
			fmt.Fprintf(&t, "- `%s`\n", f)
		}
		t.WriteString("\n")
	}
	t.WriteString("## What to do\n\n" +
		"- Make the tests green on the merge: your change and " + baseName + "'s, as one code that does both.\n" +
		"- Edit only your branch's own files and those " + baseName + " changed: an edit to another file is refused.\n" +
		"- Never a frozen test: one that is wrong is the tester's; object to it, as below.\n" +
		"- No commit, no git command that moves the branch: the engine makes the merge commit, two parents, your branch and " + baseName + ".\n" +
		"- Run the tests: the engine proves the merge again, the whole test command. A test still red outside these files: leave it; the engine pushes the merge with its red said, and your next round fixes it.\n" +
		"- In your answer, a `note` per file you edited, one line: why. A note is an item of your answer, never a file you write.\n\n")
	t.WriteString(question(is, b, test, testErr, s))
	return t.String()
}

// cleanPost pushes the merge behindPre proved green, no agent asked: the
// engine commits it, two parents, the branch's head and the base,
// nothing rewritten, and pushes it with no force.
func cleanPost(runDir, repo string, r round) int {
	where := fmt.Sprintf("merge request %d", r.MR)
	base := r.Asked[0].Where
	tree, err := gitcmd.Trimmed(repo, "rev-parse", r.Base+"^{tree}")
	if err != nil {
		return fail(fmt.Errorf("the merge's tree: %w", err))
	}
	if err := writeMergeRequest(runDir, map[string]any{"push": fmt.Sprintf("Merge branch '%s' into %s", base, r.Branch), "merge": r.Merge, "tree": tree}); err != nil {
		return fail(err)
	}
	if err := bundleMerge(runDir, repo, tree, r.At, r.Merge); err != nil {
		return fail(err)
	}
	p := *r.Proof
	a := r.Record
	n := a.Round + 1
	// No review round, unnumbered (devmark.RoundName): N 0.
	this := devmark.Round{Asked: texts(r.Asked), Result: p.Result, Merge: "clean", Own: p.Red, OnBase: p.OnBase, Unsorted: p.Unsorted}
	a.Proof, a.Round, a.Rounds = &p, n, append(a.Rounds, this)
	a.Seen = append(a.Seen, triedKeys(a, r)...)
	if r.Back {
		a.Widen.Back = true
	}
	body := fmt.Sprintf("**The developer**: %s merged in, no conflict, the tests %s on the merge (%s). A merge commit, two parents, nothing rewritten, no agent asked, no review round counted: the checks and the reviewer read it next.\n",
		base, p.Result, p.Said())
	if reds := roundReds(this); reds != "" {
		body += "\n" + strings.TrimSuffix(reds, "\n")
	}
	out := []intent.Intention{
		{Kind: "comment", Value: map[string]any{"sticky": "round", "body": body}},
		{Kind: "comment", Value: map[string]any{"sticky": devmark.RecordKey, "body": recordBody(a)}},
	}
	if r.Back {
		out = append(out, takenAgain(repo, a.Issue))
	}
	if code := writeIntents(runDir, "", out); code != 0 {
		return code
	}
	return writeVerdict(runDir, verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("%s: %s merged in, no review round counted, the tests %s", where, base, p.Result),
		Findings: []verdict.Finding{{Rule: "merged-from-base", Level: "info", Where: where,
			Message: fmt.Sprintf("behind %s, it merges clean: %[1]s merged into %s, the tests %s on the merge (%s); a merge commit pushed, nothing rewritten, no agent asked", base, r.Branch, p.Result, p.Said())}}})
}
