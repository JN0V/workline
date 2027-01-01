package developer

// A request that conflicts with its base (ADR-0067, #1353): once another
// request merged, the developer's no longer merges. When the merge policy
// would merge it but git's merge of the base meets a conflict, `follow`
// says it on the request, the conflict's record in it; the next review
// round merges the base in, its agent settling the conflict markers only,
// and the engine commits the merge, two parents: the branch's head and the
// base, nothing rewritten, pushed with no force; a red on the merge said,
// the next round asked it (mergeReds). One round that leaves a marker
// stops: its issue blocked for a person. A conflict in a test the tester
// froze is the tester's: asked on its Draft with no agent (askTester), it
// merges the base there, both sides' tests kept; the round then merges the
// base in, its frozen tests taken from that Draft (mergeIn).

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/udiff"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/worktree"
)

var conflictRecord = regexp.MustCompile(`<!-- workline:conflict head=([0-9a-f]{40,64}) base=([0-9a-f]{40,64}) -->`)

// conflictAt reads the conflict `follow` said on the request: the head and
// the base it was read at; ok false when none.
func conflictAt(kept forge.Kept) (head, base string, ok bool) {
	body, read := kept.Last(forge.Marker("sticky=" + devmark.RefusedKey))
	m := conflictRecord.FindStringSubmatch(body)
	if !read || m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// conflictDue says a merge round is due: `follow` said a conflict at head,
// the branch's head now, no round failed at it, and git still meets it in
// repo (a base not fetched here counts it).
func conflictDue(kept forge.Kept, a devmark.Act, repo, head string) (base string, due bool) {
	h, b, ok := conflictAt(kept)
	if !ok || head == "" || h != head || a.Conflict == head {
		return "", false
	}
	_, files, err := worktree.MergeTree(repo, head, b)
	switch {
	case err == nil && len(files) == 0:
		return "", false // settled since, or merged clean now
	case err != nil:
		// A base not fetched here: the round fetches it. Any other
		// failure would fail each round alike: not due.
		if _, missing := gitcmd.Trimmed(repo, "cat-file", "-e", b+"^{commit}"); missing == nil {
			return "", false
		}
	}
	return b, true
}

// conflictNow is conflictDue with no record asked for: main moved into
// the branch's conflict since its round, so no `follow` said it yet. The
// base's tip as the forge keeps it in repo; git's merge says it conflicts.
// While the tester settles its frozen tests' conflict at head (askTester),
// due once its Draft holds the base's merge, and not before.
func conflictNow(f forge.Forge, kept forge.Kept, a devmark.Act, repo string, mr forge.MergeRequest, head string) (base string, due bool) {
	if w := a.Widen; w != nil && w.Objected && w.Merge != "" && head != "" && sameCommit(w.At, head) {
		if base, _, _ = testerMerged(f, repo, a, mr, head); base != "" {
			return base, true
		}
		if tests, err := testerFiles(f, a.Issue); err != nil || len(tests) > 0 {
			return "", false
		}
		// Its Draft closed meanwhile: nobody settles it there any more.
	}
	if base, due := conflictDue(kept, a, repo, head); due {
		return base, true
	}
	if head == "" || a.Conflict == head || mr.Base == "" {
		return "", false
	}
	refs := []string{"refs/remotes/origin/" + mr.Base, "refs/heads/" + mr.Base}
	if forge.KeepsBranches(f) {
		refs = refs[1:]
	}
	for _, ref := range refs {
		tip, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", ref+"^{commit}")
		if err != nil || tip == "" {
			continue
		}
		if _, files, err := worktree.MergeTree(repo, head, tip); err == nil && len(files) > 0 {
			return tip, true
		}
		return "", false
	}
	return "", false
}

// testerMerged is the base's commit the tester's Draft of a's issue holds
// and head lacks, that Draft's head, and its frozen tests, each its blob,
// as its record names them and the Draft holds them; "" none, or a record
// not read or naming another blob: the frozen test is the record's, never
// a branch's word alone.
func testerMerged(f forge.Forge, repo string, a devmark.Act, mr forge.MergeRequest, head string) (base, draft string, tests map[string]string) {
	draft, tip := branchHead(f, repo, fmt.Sprintf("%s%d", testmark.TestsBranch, a.Issue)), branchHead(f, repo, mr.Base)
	if draft == "" || tip == "" {
		return "", "", nil
	}
	base, err := gitcmd.Trimmed(repo, "merge-base", draft, tip)
	if err != nil || base == "" || exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", base, head).Run() == nil {
		return "", "", nil
	}
	tests, err = testerFiles(f, a.Issue)
	if err != nil || len(tests) == 0 {
		return "", "", nil
	}
	for t, blob := range tests {
		if at, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", draft+":"+t); at != blob {
			return "", "", nil
		}
	}
	return base, draft, tests
}

// mergeIn merges r.Merge into r.At in memory: the tree, the files in
// conflict. In conflict, and the tester's Draft holding a commit of the base
// head lacks (testerMerged), that commit is the one merged in, and each
// frozen test is the Draft's, whatever git makes of it: never in conflict,
// however many merges came before; r says so. A test the tester let go is
// the base's in the same way: given back by this merge.
func mergeIn(f forge.Forge, repo string, mr forge.MergeRequest, r *round) (tree string, files []string, err error) {
	tree, files, err = worktree.MergeTree(repo, r.At, r.Merge)
	if err != nil {
		return "", nil, err
	}
	tests := map[string]string{}
	if len(files) > 0 {
		if base, draft, own := testerMerged(f, repo, r.Record, mr, r.At); base != "" {
			r.Merge, r.From, r.Taken, tests = base, draft, own, maps.Clone(own)
			if tree, files, err = worktree.MergeTree(repo, r.At, base); err != nil {
				return "", nil, err
			}
		}
	}
	for _, t := range r.Record.LetGo {
		tests[t] = blobAt(repo, r.Merge, t)
	}
	if len(tests) == 0 {
		return tree, files, nil
	}
	takes, err := rewritePatches(repo, tree, tests)
	if err != nil {
		return "", nil, err
	}
	tree, err = worktree.Settled(repo, tree, takes)
	return tree, slices.DeleteFunc(files, func(t string) bool { _, ok := tests[t]; return ok }), err
}

// took is a, its record, once a round merged the base in: the tests let go
// given back (mergeIn); and, merged as the tester's Draft holds it, its
// frozen tests are that Draft's, the wait over.
func (r round) took(a devmark.Act) devmark.Act {
	a.LetGo = nil
	if r.From == "" {
		return a
	}
	a.At, a.From, a.Acceptance = r.Merge, r.From, slices.Sorted(maps.Keys(r.Taken))
	a.Widen = heard(a.Widen)
	return a
}

// heard is w once the tester's answer it waited for came: over.
func heard(w *devmark.Widen) *devmark.Widen {
	if w == nil {
		return nil
	}
	over := *w
	over.Objected = false
	return &over
}

// askTester asks the tester to settle a conflict of the base in its
// frozen tests, by an objection on its Draft, one a base's commit: a
// fact git says, so no agent is asked, no round counted. The issue stays
// as it is; the next round runs once the Draft holds the merge.
func askTester(runDir, repo string, f forge.Forge, r round, b Bounds, frozen []string) int {
	a, base := r.Record, r.Asked[0].Where
	kept, _, err := testerKept(f, a.Issue)
	if err != nil {
		return external(err)
	}
	w := devmark.Widen{At: r.At, Scope: scopeKey(b.Scope), Objected: true, Draft: b.Draft, Kept: len(kept), Merge: r.Merge}
	if x := a.Widen; x != nil && x.Objected && sameCommit(x.At, r.At) {
		w.Kept, w.Review = x.Kept, x.Review // another objection waits at this head: its answer is news still
	}
	a.Widen = &w
	names := "`" + strings.Join(frozen, "`, `") + "`"
	o := objection{Test: frozen[0], Line: firstAdded(repo, r.Merge, b.Head, frozen[0]), Kind: "conflict",
		Why: fmt.Sprintf("%s, at %s, changed %s too: merged in, git meets a conflict there. The file is frozen, so only the tester puts both sides together.", base, devmark.ShortSHA(r.Merge), names)}
	line := forge.LineComment{Path: o.Test, Line: o.Line, Key: "conflict-" + devmark.ShortSHA(r.Merge) + "-" + o.Test, Body: o.body()}
	if err := writeIn(runDir, roundFile, r); err != nil {
		return fail(err)
	}
	// Asked before the record says it waits: stopped between, asked again.
	return writeIntents(runDir, "fallback.yaml", []intent.Intention{objecting(b, []forge.LineComment{line}),
		{Kind: "comment", Value: map[string]any{"sticky": "round", "body": fmt.Sprintf(
			"**The developer**: %s conflicts with the tests of %s, frozen: the tester puts both sides together on its Draft !%d, then the next round takes them in. No agent asked, no review round counted.\n", base, names, b.Draft)}},
		{Kind: "comment", Value: map[string]any{"sticky": devmark.RecordKey, "body": recordBody(a)}}})
}

// firstAdded is the first line of file the commit head adds to what it
// forked from base with: one its merge request shows, where a comment goes.
func firstAdded(repo, base, head, file string) int {
	out, _ := gitcmd.Output(repo, "diff", "-U0", "--no-ext-diff", "--no-color", base+"..."+head, "--", file)
	for _, l := range strings.Split(out, "\n") {
		if h, ok := udiff.ReadHunk(l); ok && h.NewLines > 0 {
			return h.New
		}
	}
	return 1
}

// branchHead is a request's branch's head in repo: this clone's own
// branch on a forge that keeps them here (the local one), else as
// fetched from origin; "" neither.
func branchHead(f forge.Forge, repo, branch string) string {
	refs := []string{"refs/remotes/origin/" + branch, "refs/heads/" + branch}
	if forge.KeepsBranches(f) {
		refs = refs[1:]
	}
	for _, ref := range refs {
		if h, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", ref+"^{commit}"); err == nil && h != "" {
			return h
		}
	}
	return ""
}

// draftOnBase is the commit the agent's code starts from on the tester's
// Draft at head: head itself when it holds base already, else base merged
// into it, in this clone only, nothing pushed (#1941): the same commit at
// each call, dated as head is, so post finds pre's again. The engine makes
// the one its branch starts from (`merged:`). The files in conflict when
// it does not merge clean; no Draft, "".
func draftOnBase(repo, head, base string) (from string, conflicts []string, err error) {
	if head == "" || base == "" {
		return head, nil, nil
	}
	if exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", base, head).Run() == nil {
		return head, nil, nil
	}
	tree, files, err := worktree.MergeTree(repo, head, base)
	if err != nil {
		return "", nil, fmt.Errorf("the base merged into the tester's Draft, in memory: %w", err)
	}
	if len(files) > 0 {
		return "", files, nil
	}
	date, err := gitcmd.Trimmed(repo, "log", "-1", "--format=%cI", head)
	if err != nil {
		return "", nil, fmt.Errorf("the tester's Draft's date: %w", err)
	}
	from, err = worktree.MergeCommit(repo, tree, head, base, "workline: the base merged into the tester's Draft",
		"GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	return from, nil, err
}

// draftBehind stops the pick on a tester's Draft the base no longer
// merges into: no code built on a stale base, the issue blocked, the
// files in conflict said on it. Nothing claimed.
func draftBehind(runDir, repo string, id int, head, base string, files []string, said []intent.Intention) int {
	where := fmt.Sprintf("#%d", id)
	add, remove := []string{record.LabelBlocked}, []string{record.LabelReady}
	if line, err := routing.Load(repo); err == nil {
		if ad, rm, err := line.Move("blocked"); err == nil {
			add, remove = ad, rm
		}
	}
	why := fmt.Sprintf("the tester's Draft at %s does not merge with the base at %s: they conflict in %s; code written on the Draft as it is would not apply on the base",
		devmark.ShortSHA(head), devmark.ShortSHA(base), "`"+strings.Join(files, "`, `")+"`")
	body := record.Said(who, "blocks this issue", why,
		"the tester's Draft is brought up to date with the base, by the tester or a person, then the issue moved back by its label")
	v := verdict.Verdict{Status: verdict.Pass, Summary: where + ": the tester's Draft conflicts with the base; blocked for a person",
		Findings: []verdict.Finding{{Rule: "draft-behind", Level: "warn", Where: where, Message: why}}}
	return say(runDir, v, append(said,
		intent.Intention{Kind: "label", Value: map[string]any{"issue": id, "add": add, "remove": remove}},
		sayOn(id, body)))
}

// broughtBy are the files base changed since head forked from it, not
// deleted there: what a merge round may fix beyond its conflicts.
func broughtBy(repo, head, base string) ([]string, error) {
	fork, err := gitcmd.Trimmed(repo, "merge-base", head, base)
	if err != nil {
		return nil, fmt.Errorf("where the branch forked from the base: %w", err)
	}
	files, err := gitcmd.Paths(repo, "diff", "--name-only", "--no-renames", "--diff-filter=d", fork, base)
	if err != nil {
		return nil, fmt.Errorf("the files the base changed since the branch forked: %w", err)
	}
	return files, nil
}

// conflictHolds is who asks a merge round: the base, by its conflict.
const conflictHolds = "the base"

// mergeRedHolds is who asks a round a test red on the merge of its base.
const mergeRedHolds = "the merge"

// mergeReds are the tests a round is asked to fix that the merge of the
// base turned red: the reds of the last round that proved its head, when
// it was that merge, or asked them before. A round after it that ran no
// proof (no fix, or its fix not pushed) left them red: asked again once
// the issue is sent back or the tester answered (resumed), never while
// it waits, and only at the head where that round held (a.Widen.At): a
// person's commit since ends them, that head proven by the project's
// checks, as any head is. Each found in a frozen test, read at head, says
// it is the tester's; in a test the tester answered (answered, its
// files), to follow that answer.
func mergeReds(repo, head string, a devmark.Act, resumed bool, answered []string) []devmark.Asked {
	i := len(a.Rounds) - 1
	for i >= 0 && a.Rounds[i].Merge == "" && a.Rounds[i].Result != devmark.Green && a.Rounds[i].Result != devmark.Red {
		i--
	}
	if i < 0 || i < len(a.Rounds)-1 && !resumed {
		return nil
	}
	if i < len(a.Rounds)-1 && head != "" && (a.Widen == nil || !sameCommit(a.Widen.At, head)) {
		return nil // a person's commit since: the record's red is not this head's
	}
	x := a.Rounds[i]
	var out []devmark.Asked
	for _, t := range x.Own {
		key := "merge-red|" + t
		if x.Merge != "settled" && !slices.Contains(a.Seen, key) {
			continue
		}
		r := devmark.Asked{Key: key, Where: t, Holds: mergeRedHolds, Text: "red on the merge of the base, not on the base"}
		if x.Unsorted != "" {
			r.Text = "red on the merge of the base, the base not run"
		}
		switch {
		case head == "" || len(frozenRed(repo, head, a.Acceptance, []string{t})) == 0:
		case len(frozenRed(repo, head, answered, []string{t})) > 0:
			r.Detail = "It is a frozen test the tester answered your objection to, above: follow that answer; it stays read-only to you"
		default:
			r.Detail = "It is a frozen test, read-only to you: object to it, as below, so that the tester rewrites it; change nothing for it"
		}
		out = append(out, r)
	}
	return out
}

// givenBack are the tests let go that the merge gives back, as a round asks
// them: said in its task, its comment and its record.
func (r round) givenBack(repo string) []devmark.Asked {
	var out []devmark.Asked
	for _, t := range r.Record.LetGo {
		out = append(out, devmark.Asked{Key: "tester|" + t + letGoKey, Where: t, Holds: testerHolds, Detail: blobAt(repo, r.Merge, t)})
	}
	return out
}

// givenBackSaid is the lines on them, after a blank one; "" for none.
func givenBackSaid(asked []devmark.Asked) string {
	var b strings.Builder
	for _, x := range asked {
		if letGo(x) {
			fmt.Fprintf(&b, "\nAlso: %s.\n", rewriteLine(x))
		}
	}
	return b.String()
}

// mergeRedLine is how a round names a test red on the merge.
func mergeRedLine(a devmark.Asked) string {
	return fmt.Sprintf("the merge's red `%s`: %s", a.Where, a.Text)
}

// conflictPre starts the merge round on the request: its agent's worktree
// starts from the branch's head with base merged in, the markers in it.
func conflictPre(runDir, repo string, s Settings, f forge.Forge, b forge.Backlog, mr forge.MergeRequest, a devmark.Act, head, base string) int {
	where := fmt.Sprintf("merge request %d", mr.ID)
	if _, err := gitcmd.Trimmed(repo, "cat-file", "-e", base+"^{commit}"); err != nil {
		_ = exec.Command("git", "-C", repo, "fetch", "-q", "origin", mr.Base).Run()
	}
	r := round{MR: mr.ID, Branch: mr.Branch, Record: a, At: head, Merge: base}
	tree, files, err := mergeIn(f, repo, mr, &r)
	if err != nil {
		return fail(fmt.Errorf("main merged into its head, in memory: %w", err))
	}
	base = r.Merge
	if len(files) == 0 && exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", base, head).Run() != nil {
		// Clean once the base is fetched (a clone that lacked it counts a
		// conflict, conflictDue): behind it, brought up to date as such.
		return behindPre(runDir, repo, s, f, b, mr, a, head, base)
	}
	if len(files) == 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "its head merges clean with " + mr.Base + " now: no round",
			Findings: []verdict.Finding{{Rule: "conflict-gone", Level: "info", Where: where, Message: "the conflict said on it is no more: the merge policy merges it as it is"}}})
	}
	// No agent: nothing recorded, so a later run with one takes the round
	// at this head; the reconciler's listing runs with none (#1676).
	if ai := os.Getenv("WORKLINE_AI"); ai == "" || ai == "none" {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no agent: the conflict waits for a run with one, no round counted",
			Findings: []verdict.Finding{{Rule: "no-agent", Level: "warn", Where: where, Message: "settling a conflict is judgement on code: with no agent, nothing is merged (principle 5); in conflict: " + strings.Join(files, ", ")}}})
	}
	brought, err := broughtBy(repo, head, base)
	if err != nil {
		return fail(err)
	}
	r.Conflicts, r.Brought = files, brought
	r.Asked = append([]devmark.Asked{{Key: "conflict|" + base, Where: mr.Base, Holds: conflictHolds, Text: "conflicts with " + mr.Base + " in " + strings.Join(files, ", ")}}, r.givenBack(repo)...)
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
	elsewhere(repo, head, r.Asked, bounds)
	// One the base deleted is no conflict of lines: it stays as frozen.
	frozen := slices.DeleteFunc(slices.Clone(files), func(t string) bool {
		_, gone := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", base+":"+t)
		return bounds.Frozen[t] != a.Issue || gone != nil
	})
	if _, threads := f.(forge.Threaded); len(frozen) > 0 && bounds.Draft != 0 && bounds.Head != "" && threads {
		return askTester(runDir, repo, f, r, bounds, frozen)
	}
	if r.Base, err = worktree.MergeCommit(repo, tree, head, base, "workline: "+mr.Base+" merged in, its conflicts' markers left"); err != nil {
		return fail(err)
	}
	if err := writeIn(runDir, roundFile, r); err != nil {
		return fail(err)
	}
	ts, tsErr := testerSettings(repo)
	return ask(runDir, repo, r.Base, bounds, conflictTask(r, mr.Base, *is, bounds, s, ts.Command, tsErr))
}

// conflictTask is the merge round's question: the files in conflict, the
// markers to settle and nothing else, then the issue an issue run reads.
func conflictTask(r round, baseName string, is forge.Issue, b Bounds, s Settings, test string, testErr error) string {
	var t strings.Builder
	fmt.Fprintf(&t, "# Merge %s into your pull request %d, for issue #%d: %s\n\n", baseName, r.MR, is.ID, is.Title)
	fmt.Fprintf(&t, "Another change merged into %s since your pull request was written, and the two conflict. "+
		"Your worktree holds your branch with %[1]s merged in; git left its conflict markers in these files:\n\n", baseName)
	for _, f := range r.Conflicts {
		fmt.Fprintf(&t, "- `%s`\n", f)
	}
	fmt.Fprintf(&t, "\nIn each, the side after `<<<<<<<` is your branch's (%s), the side before `>>>>>>>` is %s's (%s).\n\n", devmark.ShortSHA(r.At), baseName, devmark.ShortSHA(r.Merge))
	if len(r.Brought) > 0 {
		fmt.Fprintf(&t, "The files %s changed since your branch forked from it:\n\n", baseName)
		for _, f := range r.Brought {
			fmt.Fprintf(&t, "- `%s`\n", f)
		}
		t.WriteString("\n")
	}
	if said := givenBackSaid(r.Asked); said != "" {
		t.WriteString(strings.TrimPrefix(said, "\n") + "\n")
	}
	t.WriteString("## What to do\n\n" +
		"- Settle each conflict: keep both intents, yours and " + baseName + "'s, as one code that does both. Read both changes before you choose.\n" +
		"- Remove every marker.\n" +
		"- Then read what " + baseName + " brought: where your change makes one of its files wrong (a doc it added that still states what your change removes, a call to what you renamed), fix that, and only that, in that file. " +
		"Nothing else: no new work, no file " + baseName + " did not change outside the conflicts. An edit to another file is refused.\n" +
		"- Never a frozen test: a conflict in one is the tester's; object to it, as below, and leave its markers.\n" +
		"- No commit, no git command that moves the branch: the engine makes the merge commit, two parents, your branch and " + baseName + ".\n" +
		"- Run the tests: the engine proves the merge, the whole test command. A test red on the merge outside these files: leave it; the engine pushes the merge with its red said, and your next round fixes it.\n" +
		"- In your answer, a `note` a file in conflict, one line: how you settled it. A note is an item of your answer, never a file you write: " +
		"the engine puts it in the round's comment on the pull request. Write nothing outside your worktree.\n\n" +
		"One round settles the conflict, or the issue goes to a person.\n\n")
	t.WriteString(question(is, b, test, testErr, s))
	return t.String()
}

// conflictRule refuses a merge round's edit beyond its files in conflict.
const conflictRule = "beyond-the-conflict"

// mergePost holds the merge round's answer: its agent's edits within the
// files in conflict, no marker left; then proves the merge and asks the
// engine for the merge commit, its red said, the next round's to fix
// (mergeReds). Else nothing is pushed, and its issue is blocked for a
// person: no second round at this head.
func mergePost(runDir, repo string, s Settings, r round) int {
	where := fmt.Sprintf("merge request %d", r.MR)
	if r.Base == "" { // no merge made for an agent: askTester's, said by pre
		what := "it"
		if len(r.Taken) > 0 {
			what = "the tester's rewrite"
		}
		return writeVerdict(runDir, verdict.Verdict{Status: verdict.Pass, Summary: where + ": its conflict in a frozen test is the tester's, asked on its Draft",
			Findings: []verdict.Finding{{Rule: "conflict-to-the-tester", Level: "info", Where: where,
				Message: fmt.Sprintf("%s conflicts with %s in %s, a frozen test among them: no agent asked, no round counted; the next round goes on once the tester's Draft holds %[2]s", what, r.Asked[0].Where, strings.Join(r.Conflicts, ", "))}}})
	}
	var b Bounds
	if err := readIn(runDir, boundsFile, &b); err != nil {
		return fail(err)
	}
	proposed, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		return fail(err)
	}
	var notes []string
	var rest []intent.Intention
	for _, in := range proposed {
		if in.Kind != "note" {
			rest = append(rest, in)
		} else if text := noteText(in.Value); text != "" {
			notes = append(notes, text)
		}
	}
	// Its edits from the merge with its markers: its own, none of base's.
	kept, refused, said, left, unread, _, err := held(runDir, repo, r.Base, b, nil, rest)
	if err != nil {
		return fail(err)
	}
	var patches, others []intent.Intention
	for _, in := range kept {
		if in.Kind != "patch" {
			others = append(others, in) // an objection on the tester's Draft
			continue
		}
		files, _ := touched(in.Value)
		if out := slices.DeleteFunc(slices.Clone(files), func(f string) bool {
			return slices.Contains(r.Conflicts, f) || slices.Contains(r.Brought, f) || slices.Contains(r.Own, f)
		}); len(out) > 0 {
			for _, f := range out {
				refused = append(refused, devmark.Refusal{File: f, Rule: conflictRule})
			}
			continue
		}
		patches = append(patches, in)
		for _, f := range files {
			if !slices.Contains(r.Conflicts, f) && !slices.Contains(r.Edited, f) {
				r.Edited = append(r.Edited, f)
			}
		}
	}
	a := r.Record
	n := a.Round + 1
	num := reviewRounds(a) + 1 // its number as the review rounds count
	this := devmark.Round{N: num, Asked: texts(r.Asked)}
	v := verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("round %d on %s: %s merged in", num, where, r.Asked[0].Where),
		Findings: append([]verdict.Finding{rightsFinding(where)}, refusalFindings(where, refused, said)...)}
	if len(unread) > 0 {
		v.Findings = append(v.Findings, unreadFinding(where, unread, true))
	}
	failed := ""
	tree, err := worktree.Settled(repo, r.Base, patches)
	switch {
	case err != nil:
		failed = "its edits do not apply on the merge: " + err.Error()
	default:
		if left := worktree.MarkersLeft(repo, tree, r.Conflicts); len(left) > 0 {
			failed = "conflict markers are left in " + strings.Join(left, ", ")
		}
	}
	var p devmark.Proof
	u := used(runDir)
	if failed == "" {
		// The proof on the merge itself, both parents' code: the whole
		// test command, the frozen tests of both requests in it.
		at, err := worktree.MergeCommit(repo, tree, r.At, r.Merge, "workline: the merge proven")
		if err != nil {
			return fail(err)
		}
		var caps []devmark.Cap
		var found []verdict.Finding
		// Its reds sorted against main (#2555): a red on main too is not
		// the merge's, not counted.
		sorted := s
		sorted.sortCommit = true
		p, u, caps, found = proven(runDir, repo, at, where, nil, union(a.Acceptance, union(a.Code, a.Tests)), Again(a.Proof), sorted)
		this.Own, this.OnBase, this.Unsorted = p.Red, p.OnBase, p.Unsorted
		pushed := ""
		if len(p.Red) > 0 {
			pushed = "; pushed with the merge, the next round's to fix"
		}
		for _, f := range found {
			f.Message = strings.ReplaceAll(f.Message, "; its pull request opens as a Draft", pushed)
			v.Findings = append(v.Findings, f)
		}
		a.Proof, a.Caps = &p, caps
	}
	this.Turns, this.Tokens, this.Cached, this.Tools = u.Turns, u.Tokens, u.Cached, u.Tools
	a.Refused = append(a.Refused, refused...)
	var out []intent.Intention
	if failed == "" {
		this.Result, this.Merge, a = p.Result, "settled", r.took(a)
		msg := fmt.Sprintf("Merge branch '%s' into %s", r.Asked[0].Where, r.Branch)
		if len(r.Conflicts) > 0 {
			msg += "\n\nConflicts settled: " + strings.Join(r.Conflicts, ", ")
		}
		mr := map[string]any{"push": msg, "merge": r.Merge, "tree": tree}
		// Its description rewritten at the merge's head (#2572).
		if a.WroteMark == "" {
			v.Findings = append(v.Findings, oldRecord(where))
		}
		a = described(runDir, repo, b, r, a, num, true, left, slices.Concat(notes, unread), mr)
		if err := writeMergeRequest(runDir, mr); err != nil {
			return fail(err)
		}
		if err := worktree.BundleMerge(filepath.Join(runDir, devmark.MergeBundle), repo, tree, r.At, r.Merge); err != nil {
			return fail(err)
		}
		v.Summary += ", its conflicts settled, the tests " + p.Result
		if r.Behind {
			v.Summary = fmt.Sprintf("round %d on %s: %s merged in, no conflict, the tests %s", num, where, r.Asked[0].Where, p.Result)
		}
	} else {
		this.Result, this.Merge = "no-code", "failed"
		r.Asked, this.Asked = r.Asked[:1], this.Asked[:1] // nothing given back: the next round's
		a.Conflict = r.At // no second round at this head
		v.Summary += "; not settled: " + failed
		v.Findings = append(v.Findings, verdict.Finding{Rule: "conflict-not-settled", Level: "warn", Where: where,
			Message: fmt.Sprintf("%s: nothing pushed; #%d blocked for a person", failed, a.Issue)})
		why := fmt.Sprintf("its round on pull request %d could not merge %s in: %s", r.MR, r.Asked[0].Where, failed)
		settle := "settles the conflict"
		if r.Behind {
			settle = "fixes the tests"
		}
		next := fmt.Sprintf("a person merges %s into `%s`, %s and pushes, never a rebase; then moves the issue back by its label", r.Asked[0].Where, r.Branch, settle)
		out = append(out, holdFor(repo, a, r, why, next, notes, others)...)
		switch {
		case r.From != "": // the tester settled its part already: no second wait at this head
			a.Widen = heard(a.Widen)
		case objectedOn(others):
			a.Widen = &devmark.Widen{At: r.At, Scope: scopeKey(b.Scope), Objected: true, Draft: b.Draft, Kept: r.Kept}
		}
	}
	a.Round = n
	a.Rounds = append(a.Rounds, this)
	out = append([]intent.Intention{
		{Kind: "comment", Value: map[string]any{"sticky": "round", "body": mergeBody(this, r, notes, failed)}},
		{Kind: "comment", Value: map[string]any{"sticky": devmark.RecordKey, "body": recordBody(a)}},
	}, append(out, others...)...)
	if err := writeIntents(runDir, "", out); err != 0 {
		return err
	}
	return writeVerdict(runDir, v)
}

// mergeBody is the merge round's comment on its pull request.
func mergeBody(x devmark.Round, r round, notes []string, failed string) string {
	var b strings.Builder
	base := r.Asked[0].Where
	switch {
	case failed == "" && r.Behind:
		fixed := "fixed"
		if len(x.Own) > 0 {
			fixed = "not fixed yet"
		}
		fmt.Fprintf(&b, "**The developer**, round %d: %s merged in, no conflict, its red on the merge %s, the tests %s. A merge commit, two parents, nothing rewritten: the checks and the reviewer read it next.\n",
			x.N, base, fixed, x.Result)
	case failed == "":
		fmt.Fprintf(&b, "**The developer**, round %d: %s merged in, its conflicts settled (`%s`), the tests %s. A merge commit, two parents, nothing rewritten: the checks and the reviewer read it next.\n",
			x.N, base, strings.Join(r.Conflicts, "`, `"), x.Result)
	default:
		fmt.Fprintf(&b, "**The developer**, round %[1]d: %[2]s not merged in, %[3]s. Nothing pushed; its issue #%[4]d is blocked for a person, who merges %[2]s into `%[5]s` and settles the conflict.\n",
			x.N, base, failed, r.Record.Issue, r.Branch)
	}
	if failed == "" && len(x.Own) > 0 {
		fmt.Fprintf(&b, "\nThe merge's red is the next round's to fix: `%s`.\n", strings.Join(x.Own, "`, `"))
	}
	if failed == "" && len(r.Edited) > 0 {
		what := "a file " + base + " changed"
		if len(r.Edited) > 1 {
			what = "files " + base + " changed"
		}
		if r.Behind {
			what = "its branch's or " + base + "'s"
		}
		fmt.Fprintf(&b, "\nAlso edited, %s: `%s`.\n", what, strings.Join(r.Edited, "`, `"))
	}
	if failed == "" {
		b.WriteString(givenBackSaid(r.Asked))
	}
	if reds := roundReds(x); reds != "" {
		b.WriteString("\n" + strings.TrimSuffix(reds, "\n"))
	}
	if len(notes) > 0 {
		b.WriteString("\nWhat it did:\n\n")
		for _, n := range notes {
			fmt.Fprintf(&b, "- %s\n", strings.ReplaceAll(strings.TrimSpace(n), "\n", " "))
		}
	}
	return b.String()
}
