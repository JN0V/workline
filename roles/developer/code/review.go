package developer

// The review loop (ADR-0054, step 6): the same developer fixes the
// review's findings on its own pull request. "Same" is an identity and a
// written trace, never a live process: each reviewer verdict, or a
// person's comment, starts a fresh run that reads the pull request's
// record, the reviewer's comment and the issue, and nothing else. The
// findings that block and the Important ones are asked; nits are said, not
// asked. Its fix is held to the issue's bounds and proven on the project's
// tests, then pushed on its branch. At round three, a finding still there
// offers the shared five whys skill, its agent weighing whether its root
// cause was missed; past the last round, a person takes
// the pull request. Each round is kept in the record, for the next run and
// the auditor (ADR-0046).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/gitrange"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/whys"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/contract"
)

const roundFile = "round.json"

// round is what the review run's pre leaves for post.
type round struct {
	MR     int             `json:"merge-request"`
	Branch string          `json:"branch"`
	Record devmark.Act     `json:"record"`
	Asked  []devmark.Asked `json:"asked"`
	Heard  []string        `json:"heard,omitempty"` // the ids of a person's comments it reads
	// Body: its issue's body as the round reads it (BodyMark), when it
	// changed since the code was written (#1271).
	Body string `json:"body,omitempty"`
	Nits int    `json:"nits"`
	// NitRows: the nits, one line each, shown to its agent as optional.
	NitRows  []string `json:"nit-rows,omitempty"`
	Runs     int      `json:"review-runs"`
	ReviewAt string   `json:"review-at,omitempty"` // the head the reviewer's summary read
	FiveWhys bool     `json:"five-whys"`
	Person   bool     `json:"person"`          // past the last round: no agent, a person
	Ready    bool     `json:"ready,omitempty"` // its Draft green, nothing asked: marked ready, no agent (#969)
	// Backstop: why its issue's runs reached their backstop, no round run
	// (ADR-0064, §5; backstop.go).
	Backstop string `json:"backstop,omitempty"`
	// Stalled: the round's stop, its last two outcomes the same failure at
	// this head and base (#1769): no agent, said once on the pull request.
	Stalled  *stall `json:"stalled,omitempty"`
	At       string `json:"at,omitempty"`        // its branch's head, where its fix starts
	GatesAt  string `json:"gates-at,omitempty"`  // the head the gates' findings asked were read at
	ChecksAt string `json:"checks-at,omitempty"` // the head the project's red checks were read at
	// ChecksUnread: why the forge did not say the project's checks.
	ChecksUnread string `json:"checks-unread,omitempty"`
	// Back: the product owner sent the issue back since the record's ask
	// for files outside its Scope (#921): the round resumes, the checks
	// at its head asked again with the new bounds.
	Back bool `json:"back,omitempty"`
	// Taken: the tests the tester rewrote, each its blob, taken into its
	// branch this round (#939); Base, the commit its agent's worktree
	// starts from, they in it; From, the tester's Draft's head.
	Taken map[string]string `json:"taken,omitempty"`
	Base  string            `json:"base,omitempty"`
	From  string            `json:"from,omitempty"`
	// Kept: the tester's answers on its Draft that kept a test, as the
	// round read them (KeptRead): an objection of this round waits for
	// one more (#987).
	Kept     int  `json:"kept,omitempty"`
	KeptRead bool `json:"kept-read,omitempty"`
	// Told: while an objection waits, those the tester had the last word
	// on (testerKept).
	Told []string `json:"told,omitempty"`
	// Answered: the review's warnings a round asked before, not asked
	// again: a warning is asked once (the maintainer, 2026-12-10).
	Answered int `json:"answered,omitempty"`
	// Traced: a person's comments read as the trace of their accept
	// label, not asked, each said on each run.
	Traced []string `json:"traced,omitempty"`
	// RecordUnread: why a reviewer comment's findings were not read: its
	// record missing beside a table, or not parsing (#705). Said, not silent.
	RecordUnread string `json:"record-unread,omitempty"`
	// Merge: the base's commit a merge round merges in (ADR-0067), its
	// files in conflict; Base then the merge with their markers, where
	// its agent's worktree starts.
	Merge     string   `json:"merge,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	// Brought: the files the base changed since the branch forked, not
	// deleted there; the round may fix in them what its change makes
	// wrong. Edited: those it did, said on its comment for the reviewer.
	Brought []string `json:"brought,omitempty"`
	Edited  []string `json:"edited,omitempty"`
	// Behind: a round on its branch behind the base, merging clean
	// (decision 12): the developer merges it in, no agent; Proof, the
	// tests on that merge. Red, its agent fixes the merge, in the files
	// the base brought and its branch's own (Own).
	Behind bool           `json:"behind,omitempty"`
	Proof  *devmark.Proof `json:"proof,omitempty"`
	Own    []string       `json:"own,omitempty"`
	// NoAgent: why a round behind the base, red on the merge, waits for a
	// run with an agent; its record keeps the head and base (RedMerge).
	NoAgent string `json:"no-agent,omitempty"`
	// Description: its pull request's description as the round read it,
	// a person's edit in it kept apart; Draft, whether it was a Draft
	// (#2572). Rewrite: the description a ready run writes.
	Description string `json:"description,omitempty"`
	Draft       bool   `json:"draft,omitempty"`
	Rewrite     string `json:"rewrite,omitempty"`
}

// recordedFinding reads a reviewer's finding as the record's round
// wrote it (texts): "warns tests `a.go:3`: Important: …".
var recordedFinding = regexp.MustCompile("^(blocks|warns) (\\S+) `([^`]*)`: (.+)$")

// waited adds to asked the reviewer's findings the record's last round
// asked and could not fix, when the issue comes back to resume it
// (#1022): the reviewer's comment, read again since on a later head,
// may no longer hold them, and a green head asks no check. Those the
// review asks again are not doubled.
func waited(a devmark.Act, asked []devmark.Asked) []devmark.Asked {
	if len(a.Rounds) == 0 {
		return asked
	}
	for _, t := range a.Rounds[len(a.Rounds)-1].Asked {
		m := recordedFinding.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		f := devmark.ReviewFinding(m[1], m[2], m[3], m[4])
		if !slices.ContainsFunc(asked, func(x devmark.Asked) bool { return x.Key == f.Key }) {
			asked = append(asked, f)
		}
	}
	return asked
}

// lineDetails gives each finding of the reviewer's rows its text whole,
// from the reviewer's comment on its line: the row, when the finding has
// one, shows only its title. Only a comment workline's own account wrote
// is read, on the finding's file, carrying its title; an open one before
// one resolved, the latest first.
func lineDetails(asked []devmark.Asked, threads []forge.Thread, wrote func(forge.Note) bool) {
	for i, a := range asked {
		if a.Holds == "a person" || a.Holds == issueHolds || a.Holds == gateHolds || a.Holds == checkHolds || a.Holds == testerHolds || a.Holds == keptHolds {
			continue
		}
		_, title, _ := strings.Cut(strings.TrimPrefix(a.Key, a.Lens+"|"), "|")
		title, _, _ = strings.Cut(title, "; also ") // one row, two lenses: two comments
		file, _, _ := strings.Cut(a.Where, ":")
		head := "**Important: " + title + "**"
		found, open := "", false
		for _, t := range threads {
			if len(t.Comments) == 0 || t.Path != file || open && t.Resolved {
				continue
			}
			c := t.Comments[0]
			if !wrote(c) || !strings.HasPrefix(strings.TrimSpace(c.Body), "**workline reviewer**") || !strings.Contains(c.Body, head) {
				continue
			}
			found, open = c.Body, !t.Resolved
		}
		if found == "" {
			continue
		}
		_, body, _ := strings.Cut(found, head)
		var keep []string
		for _, l := range strings.Split(body, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(l), "<!-- workline:") {
				keep = append(keep, l)
			}
		}
		asked[i].Detail = strings.TrimSpace(strings.Join(keep, "\n"))
	}
}

// reviewPre reads the trace of its pull request and decides the round:
// nothing new, a round for the agent, or a person past the last.
func reviewPre(runDir, repo string, s Settings, id int) int {
	where := fmt.Sprintf("merge request %d", id)
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil {
		return fail(err)
	}
	if f == nil {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no forge to read the review from",
			Findings: []verdict.Finding{{Rule: "no-forge", Where: where, Message: "the developer reads the review on its pull request, on a forge; " + forge.Missing}}})
	}
	b, ok := f.(forge.Backlog)
	if !ok {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "the forge lists no comments",
			Findings: []verdict.Finding{{Rule: "no-backlog", Where: where, Message: "the review and its record are comments, which this forge does not list"}}})
	}
	mr, err := f.MergeRequest(id)
	if err != nil {
		return external(err)
	}
	issue := devmark.BranchIssue(mr.Branch)
	if issue == 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "not a developer's pull request",
			Findings: []verdict.Finding{{Rule: "not-a-developers-branch", Where: where,
				Message: "it comes from " + mr.Branch + ": the developer fixes the review of its own pull requests, on " + devmark.Branch + "<n>"}}})
	}
	target := forge.Target{Kind: "merge-request", ID: id}
	kept, err := forge.ReadKept(f, target)
	if err != nil {
		return external(err)
	}
	// The trace, never a memory: its record on the pull request.
	body, ok := kept.Last(forge.Marker("sticky=developer/" + devmark.RecordKey))
	a, read := devmark.ReadAct(body)
	if !ok || !read {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "its record on the pull request cannot be read",
			Findings: []verdict.Finding{{Rule: "record-unread", Where: where,
				Message: "a round reads what the last ones did from the developer's record on its pull request, workline's own comment: none it can read, so no round is counted; a person takes it"}}})
	}
	// The gates read at its branch's head, checked out; a head git
	// cannot read fails the round below.
	head, _ := gitcmd.Trimmed(repo, "rev-parse", "HEAD")
	r, newReview, err := readAsked(f, kept, repo, a, mr, head)
	if errors.Is(err, errOwnAccount) {
		return fail(err)
	}
	if err != nil {
		return external(err)
	}
	a = r.Record // its tests let go settled
	r.Branch, r.Description, r.Draft = mr.Branch, mr.Body, mr.Draft
	for _, t := range r.Traced {
		if err := verdict.SayCut(runDir, t); err != nil {
			return fail(err)
		}
	}
	if a.Handed {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "a person has its pull request: the developer runs no more rounds",
			Findings: []verdict.Finding{{Rule: "review-to-a-person", Level: "info", Where: where, Message: fmt.Sprintf("past round %d, a person of the project takes it from here", reviewRounds(a))}}})
	}
	// Its merge refused for a conflict with its base (ADR-0067): the
	// round merges the base in, and asks nothing else.
	if base, due := conflictNow(f, kept, a, repo, mr, head); due {
		if code, stopped := stallPre(runDir, f, kept, repo, mr, r, head); stopped {
			return code
		}
		return conflictPre(runDir, repo, s, f, b, mr, a, head, base)
	}
	// Behind its base, merging clean, its merge held for it: the developer
	// brings it up to date, no agent but for a red (decision 12).
	if base, due := behindDue(kept, a, repo, head); due {
		if code, stopped := stallPre(runDir, f, kept, repo, mr, r, head); stopped {
			return code
		}
		return behindPre(runDir, repo, s, f, b, mr, a, head, base)
	}
	var is *forge.Issue
	var bounds Bounds
	if len(r.Asked) == 0 {
		var kept string
		if mr.Draft {
			// Its Draft made green: marked ready, no agent asked (#969).
			var ready bool
			if ready, kept = devmark.DraftReady(f, a, head); ready {
				r.Ready = true
				var said []intent.Intention
				r.Rewrite, said = readySaid(a, mr.Body, head)
				if err := writeIn(runDir, roundFile, r); err != nil {
					return fail(err)
				}
				return writeIntents(runDir, "fallback.yaml", said)
			}
		}
		v := verdict.Verdict{Status: verdict.Pass, Summary: "nothing the review asks: no round"}
		if kept != "" {
			v.Findings = append(v.Findings, verdict.Finding{Rule: "draft-kept", Level: "info", Where: where, Message: "a Draft kept: " + kept})
		}
		if !newReview {
			v.Summary = "nothing new since its last round: it waits for the reviewer's next verdict, the gates' next report, or the project's checks on a new head"
		}
		if r.ChecksUnread != "" {
			v.Findings = append(v.Findings, checksUnread(where, r.ChecksUnread))
		}
		if r.RecordUnread != "" && newReview {
			v.Findings = append(v.Findings, verdict.Finding{Rule: "findings-record-unread", Level: "warn", Where: where,
				Message: "the reviewer's findings were not read, none asked: " + r.RecordUnread})
		}
		if r.Answered > 0 && newReview {
			v.Summary += fmt.Sprintf("; %d warning%s asked in a round before, not asked again", r.Answered, devmark.Plural(r.Answered))
		}
		if r.Nits > 0 && newReview {
			v.Findings = append(v.Findings, verdict.Finding{Rule: "nits-not-asked", Level: "info", Where: where,
				Message: fmt.Sprintf("%d nit%s shown by the reviewer, not asked: a nit never holds the merge", r.Nits, devmark.Plural(r.Nits))})
		}
		v.Findings = append(v.Findings, verdict.CutFindings(runDir, v.Findings)...) // no agent asked: said here
		return final(runDir, v)
	}
	if contract.Backstop != nil {
		// Its issue's runs at their backstop: no round more (ADR-0064, §5).
		said, err := contract.Backstop(f, repo, issue)
		if err != nil {
			return external(err)
		}
		if said != "" {
			r.Backstop = said
			if err := writeIn(runDir, roundFile, r); err != nil {
				return fail(err)
			}
			return writeIntents(runDir, "fallback.yaml", stopped(r, repo, issue))
		}
	}
	if disputes(a) >= s.Rounds || reviewRounds(a) >= 2*s.Rounds { // its disputes, or its rounds of any kind at twice that
		r.Person = true
		if err := writeIn(runDir, roundFile, r); err != nil {
			return fail(err)
		}
		return writeIntents(runDir, "fallback.yaml", handOff(r, repo))
	}
	if code, stopped := stallPre(runDir, f, kept, repo, mr, r, head); stopped {
		return code
	}
	if ai := os.Getenv("WORKLINE_AI"); ai == "" || ai == "none" {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("no agent: %d finding%s wait for a run with one, no round counted", len(r.Asked), devmark.Plural(len(r.Asked))),
			Findings: []verdict.Finding{{Rule: "no-agent", Level: "warn", Where: where, Message: "fixing a finding is judgement on code: with no agent, nothing is fixed (principle 5); waiting: " + strings.Join(texts(r.Asked), "; ")}}})
	}
	r.FiveWhys = reviewRounds(a)+1 >= 3 && !a.Whys && slices.ContainsFunc(r.Asked, func(x devmark.Asked) bool { return slices.Contains(a.Seen, x.Key) })
	if is == nil {
		if is, bounds, err = roundBounds(f, b, repo, a, issue); err != nil {
			return external(err)
		}
	}
	if !r.KeptRead && bounds.Draft != 0 {
		// The tester's answers so far: an objection of this round waits
		// for one more (#987).
		tests, _, err := testerKept(f, issue)
		if errors.Is(err, errOwnAccount) {
			return fail(err)
		}
		if err != nil {
			return external(err)
		}
		r.Kept, r.KeptRead = len(tests), true
	}
	elsewhere(repo, head, r.Asked, bounds)
	// A rewrite is taken as the tester's record names it, none other.
	if r.Asked, r.Taken = takeRewrites(r.Asked, bounds); len(r.Asked) == 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "nothing the review asks: no round",
			Findings: []verdict.Finding{{Rule: "rewrite-not-recorded", Level: "warn", Where: where,
				Message: "the tester's branch holds an acceptance test otherwise than this branch, and its record on its Draft does not name it: not taken, the record is the frozen test"}}})
	}
	// Its fix starts from its branch's head, checked out: a head git
	// cannot read fails the round, never counted for nothing.
	if r.At, err = gitcmd.Trimmed(repo, "rev-parse", "HEAD"); err != nil {
		return fail(fmt.Errorf("the round's code: git cannot read its branch's head in %s: %w", repo, err))
	}
	on := r.At
	if len(r.Taken) > 0 {
		held := heldBase(f, repo, mr, r.At)
		var both []string
		if r.Taken, both, err = withHeld(repo, bounds.Head, held, r.Taken); err != nil {
			return fail(err)
		}
		if len(both) > 0 { // nothing taken: the tester puts the two together first
			r.Merge, r.Conflicts = held, both
			r.Asked = []devmark.Asked{{Key: "conflict|" + held, Where: mr.Base, Holds: conflictHolds, Text: "conflicts with the tester's rewrite in " + strings.Join(both, ", ")}}
			return askTester(runDir, repo, f, r, bounds, both)
		}
		if r.Base, err = withRewrites(repo, r.At, r.Taken); err != nil {
			return fail(fmt.Errorf("the tester's rewritten tests, laid on its branch's head: %w", err))
		}
		on, r.From = r.Base, bounds.Head
	}
	checkLogs(f, r.Asked)
	if err := writeIn(runDir, roundFile, r); err != nil {
		return fail(err)
	}
	if r.FiveWhys {
		if err := os.WriteFile(filepath.Join(runDir, "in", agent.SkillsFile), []byte(whys.Skill+"\n"), 0o644); err != nil {
			return fail(err)
		}
	}
	ts, tsErr := testerSettings(repo)
	return ask(runDir, repo, on, bounds, roundTask(r, *is, bounds, s, ts.Command, tsErr))
}

var errOwnAccount = errors.New("workline's own account")

// roundBounds reads a round's issue and its bounds: its frozen tests
// those of its branch too, whatever the tester's Draft, and the test
// files an earlier round wrote beside the Scope, still beside it.
func roundBounds(f forge.Forge, b forge.Backlog, repo string, a devmark.Act, issue int) (*forge.Issue, Bounds, error) {
	is, err := f.Issue(issue)
	if err != nil {
		return nil, Bounds{}, err
	}
	bounds, err := readBounds(f, b, repo, *is)
	if err != nil {
		return nil, Bounds{}, err
	}
	for _, t := range a.Acceptance {
		bounds.Frozen[t] = issue
	}
	bounds.Beside = a.Beside
	return is, bounds, nil
}

// issueHolds is who asks a round its issue's new body: the issue.
const issueHolds = "the issue"

// issueRewritten is the mark of a's issue's body when it changed since the
// record's (#1271): the person's change is the developer's to hold its
// code to, as a person's comment on its pull request is. "" when it did
// not, or a record from before Body has none to compare.
func issueRewritten(f forge.Forge, a devmark.Act) (string, error) {
	if a.Body == "" || a.Issue == 0 {
		return "", nil
	}
	is, err := f.Issue(a.Issue)
	if err != nil {
		return "", err
	}
	if devmark.BodyChanged(a.Body, is.Body) {
		return devmark.BodyMark(is.Body), nil
	}
	return "", nil
}

// readAsked reads what a round on merge request mr asks, no agent: the
// reviewer's findings when it reviewed since the last round, the gates'
// new findings reported on head since it (head "": not known), a
// person's comments not heard yet. fresh: either said something new.
func readAsked(f forge.Forge, kept forge.Kept, repo string, a devmark.Act, mr forge.MergeRequest, head string) (r round, fresh bool, err error) {
	r = round{MR: mr.ID, Record: a}
	back, err := backFromAsk(f, a)
	if err != nil {
		return r, false, err
	}
	// The tester's answer to the round's objection (#987): a test kept
	// asks again what the round held, at the same head. A rewrite is
	// asked below, as any.
	var keptNow []devmark.Asked
	if a.Widen != nil && a.Widen.Objected && !back {
		tests, told, err := testerKept(f, a.Issue)
		if err != nil {
			return r, false, err
		}
		r.Kept, r.KeptRead, r.Told = len(tests), true, told
		if len(tests) > a.Widen.Kept {
			for _, t := range tests[a.Widen.Kept:] {
				keptNow = append(keptNow, devmark.Asked{Key: "kept|" + t, Where: t, Holds: keptHolds, Text: "kept on its Draft"})
			}
		}
	}
	if (back || len(keptNow) > 0) && a.Widen.Review {
		a.ReviewRuns, a.ReviewAt = 0, "" // the findings it held off a green head, asked again
	}
	for _, m := range devmark.ReviewerMarkers {
		c, ok := kept.Last(m)
		if !ok {
			continue
		}
		asked, nits := devmark.ReviewRows(c)
		r.Asked, r.Nits, r.NitRows = append(r.Asked, asked...), r.Nits+nits, append(r.NitRows, devmark.ReviewNits(c)...)
		if why := devmark.RecordUnread(c); why != "" && r.RecordUnread == "" {
			r.RecordUnread = why
		}
		if m := devmark.ReviewerRuns.FindStringSubmatch(c); m != nil {
			n, _ := strconv.Atoi(m[1])
			r.Runs += n
		}
		if at := devmark.ReviewerAt.FindStringSubmatch(c); at != nil && r.ReviewAt == "" {
			r.ReviewAt = at[1]
		}
	}
	// A review is new when the reviewer ran its lenses since, or read
	// another head: its rules alone, holding the lenses, count no run
	// (#1040).
	newReview := r.Runs > a.ReviewRuns || r.ReviewAt != "" && r.ReviewAt != a.ReviewAt
	// A review read on another head than the branch's is stale: its
	// findings are never sent again, its runs bring no round; the verdict
	// on this head wakes the next one. The head is read as the merge reads
	// it (reviewedHead): past a clean merge of the base, the review stands.
	readAt := func(h string) bool { return strings.HasPrefix(h, r.ReviewAt) || strings.HasPrefix(r.ReviewAt, h) }
	if r.Runs > 0 && r.ReviewAt != "" && head != "" && !readAt(head) && !readAt(reviewedHead(f, repo, mr, head)) {
		newReview = false
	}
	if !newReview { // the review read already
		r.Asked = nil
	}
	// A warning is owed one answer, never a fix (the maintainer,
	// 2026-12-10): one a round asked before is not asked again. The
	// reviewer read that answer; kept, it waits for the person who labels.
	r.Asked = slices.DeleteFunc(r.Asked, func(x devmark.Asked) bool {
		if x.Holds == "warns" && slices.Contains(a.Seen, x.Key) {
			r.Answered++
			return true
		}
		return false
	})
	if back {
		r.Asked = waited(a, r.Asked)
	}
	if th, ok := f.(forge.Threaded); ok && len(r.Asked) > 0 {
		threads, err := th.Threads(mr.ID)
		if err != nil {
			return r, false, err
		}
		lineDetails(r.Asked, threads, kept.Wrote)
	}
	at, gates := gatesAsked(kept, a, head)
	r.GatesAt, r.Asked = at, append(r.Asked, gates...)
	// The documentalist's block, a user page taken over its budget: the
	// route stops there, no reviewer runs, the round asks it (#2248).
	if r.Back = back; back || len(keptNow) > 0 {
		a.ChecksAt = "" // asked again at its head: new bounds, or a test kept
	}
	r.Asked = append(r.Asked, keptNow...)
	checksAt, checks, unread := checksAsked(f, a, head)
	r.ChecksAt, r.ChecksUnread, r.Asked = checksAt, unread, append(r.Asked, checks...)
	rewrites, err := rewritesAsked(f, repo, a, mr, head)
	if err != nil {
		return r, false, err
	}
	r.Record, a = settled(r.Record, rewrites), settled(a, rewrites)
	// A test kept, then let go: the tester's last word is the second.
	r.Asked = slices.DeleteFunc(r.Asked, func(x devmark.Asked) bool { return x.Holds == keptHolds && slices.Contains(a.LetGo, x.Where) })
	r.Asked = append(r.Asked, rewrites...)
	// The merge's red, pushed: the next round's (#2556); after a round
	// with no proof, once sent back or the tester answered.
	var answered []string
	for _, x := range slices.Concat(keptNow, rewrites) {
		answered = append(answered, x.Where)
	}
	reds := mergeReds(repo, head, a, back || len(keptNow) > 0 || len(rewrites) > 0, answered)
	r.Asked = append(r.Asked, reds...)
	notes, err := f.(forge.Backlog).Notes(forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil && !errors.Is(err, forge.ErrAuthorsUnknown) {
		return r, false, err
	}
	if _, err = forge.OwnAccount(f); err != nil {
		return r, false, fmt.Errorf("%w: %w", errOwnAccount, err)
	}
	st := forge.MergeState{} // its labels' events: a person's yes and its trace, within two minutes by the same account, a record and no request
	if m, ok := f.(forge.Merger); ok {
		st, _ = m.MergeState(mr) // unread: a trace asks, as any comment
	}
	// A person's comment in a review thread is asked as one in its conversation.
	if th, ok := f.(forge.Threaded); ok {
		threads, err := th.Threads(mr.ID)
		if err != nil {
			return r, false, err
		}
		for _, t := range threads {
			notes = append(notes, t.Comments...)
		}
	}
	// Workline's own comments, marked or not, are skipped by who wrote
	// them (kept.Wrote), never by their text: a person's quoting a
	// marker's name is asked as any other (#2669).
	for _, n := range notes {
		if !n.Insider || n.Bot || kept.Wrote(n) || slices.Contains(a.Heard, n.ID) {
			continue
		}
		who := "a person"
		if n.Author != "" {
			who = "@" + n.Author
		}
		at, timed := record.Moment(n.Created)
		if i := slices.IndexFunc(st.Labels, func(e forge.LabelEvent) bool {
			t, ok := record.Moment(e.Created)
			return ok && e.Added && e.Author == n.Author && slices.Contains(forge.AcceptedLabels, strings.TrimSuffix(e.Label, "-whole")) && t.Sub(at).Abs().Minutes() <= 2
		}); timed && i >= 0 {
			// Its yes's trace, not a request: said, so that one meant as
			// a request is written again, once.
			r.Traced = append(r.Traced, fmt.Sprintf("%s's comment of %s, written within two minutes of their `%s` label, is read as that label's trace and not asked of the developer: if it asks a change, comment again",
				who, n.Created, st.Labels[i].Label))
			continue
		}
		r.Heard = append(r.Heard, n.ID)
		r.Asked = append(r.Asked, devmark.Asked{Key: "person|" + n.ID, Where: who, Text: strings.TrimSpace(n.Body), Holds: "a person"})
	}
	if r.Body, err = issueRewritten(f, a); err != nil {
		return r, false, err
	}
	if r.Body != "" {
		r.Asked = append(r.Asked, devmark.Asked{Key: "issue|" + r.Body, Where: fmt.Sprintf("#%d", a.Issue), Holds: issueHolds,
			Text: "its body changed since its code was written"})
	}
	return r, newReview || at != "" || checksAt != "" || len(rewrites) > 0 || len(keptNow) > 0 || len(reds) > 0, nil
}

// reviewedHead is the commit of head, mr's, a review must read, as the
// merge reads it (states.ReviewedTip): past the clean merges of its base
// into it, the head they merged into. Its base is read in repo as its
// branch's head is (baseTip); the project's main when the forge names none.
func reviewedHead(f forge.Forge, repo string, mr forge.MergeRequest, head string) string {
	return states.ReviewedTip(repo, head, baseTip(f, repo, mr))
}

// baseTip is the tip of mr's base in repo, "" when it is not there.
func baseTip(f forge.Forge, repo string, mr forge.MergeRequest) string {
	if mr.Base != "" {
		return branchHead(f, repo, mr.Base)
	}
	tip, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", gitrange.MainRef(repo, gitrange.Fetched, gitrange.Local)+"^{commit}")
	return tip
}

// RoundDue says whether a review round is due on the developer's merge
// request mr, no agent: the reconciler's fallback for an event missed
// (ADR-0059). Due when the round would ask something new; not, on
// another's branch, with no record of the developer's that reads, or
// handed to a person. Its branch's head is read in repo as the round
// reads it (branchHead); not found, the round itself compares the
// gates' head.
func RoundDue(f forge.Forge, repo string, mr forge.MergeRequest) (bool, error) {
	if devmark.BranchIssue(mr.Branch) == 0 {
		return false, nil
	}
	if _, ok := f.(forge.Backlog); !ok {
		return false, nil
	}
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		return false, err
	}
	body, ok := kept.Last(forge.Marker("sticky=developer/" + devmark.RecordKey))
	a, read := devmark.ReadAct(body)
	if !ok || !read {
		return false, devmark.ErrRecordUnread
	}
	if a.Handed {
		return false, nil
	}
	head := branchHead(f, repo, mr.Branch)
	if s, _ := stalled(f, kept, repo, mr, head); s != nil {
		// The same failure twice at this head: no agent round (#1769). Due
		// only to say the stop, once: the round itself comments, no agent.
		return !s.Said, nil
	}
	if _, due := conflictNow(f, kept, a, repo, mr, head); due {
		return true, nil // its merge refused for a conflict: a merge round (ADR-0067)
	}
	if _, due := behindDue(kept, a, repo, head); due {
		return true, nil // its merge held behind its base: the developer merges it in (decision 12)
	}
	r, _, err := readAsked(f, kept, repo, a, mr, head)
	if err == nil && len(r.Asked) == 0 && r.ChecksUnread != "" {
		err = fmt.Errorf("its project's checks: %s", r.ChecksUnread)
	}
	if err == nil && len(r.Asked) == 0 && mr.Draft {
		ready, _ := devmark.DraftReady(f, a, head) // its Draft made green: its round marks it ready (#969)
		return ready, nil
	}
	return len(r.Asked) > 0, err
}

// roundTask is the round's question: the trace of the rounds before, the
// findings to fix, then what an issue run asks (the issue, its bounds,
// the test command), and the round's answer. No code: its agent reads its
// branch in its worktree (ADR-0056, step 6).
func roundTask(r round, is forge.Issue, b Bounds, s Settings, test string, testErr error) string {
	var t strings.Builder
	fmt.Fprintf(&t, "# Review %s, on your pull request %d, for issue #%d: %s\n\n", roundOf(r, s), r.MR, is.ID, is.Title)
	t.WriteString("You wrote this pull request's code; you remember none of it. What you did is below, from its record; your worktree holds its branch.\n\n")
	if len(r.Record.Rounds) > 0 {
		t.WriteString("## The rounds before, from its record\n\n")
		for _, x := range r.Record.Rounds {
			fmt.Fprintf(&t, "- %s: %d asked, the tests %s", devmark.RoundName(x, "Round"), len(x.Asked), x.Result)
			if x.Whys {
				t.WriteString(", the five whys run")
			}
			t.WriteString(".\n")
			for _, a := range x.Asked {
				fmt.Fprintf(&t, "  - %s\n", a)
			}
		}
		t.WriteString("\n")
	}
	t.WriteString("## What to fix\n\n")
	for _, a := range r.Asked {
		seen := ""
		if slices.Contains(r.Record.Seen, a.Key) {
			seen = " — **still there** after a round"
		}
		if a.Holds == "a person" {
			fmt.Fprintf(&t, "- A person of the project, %s%s:\n\n  > %s\n\n", a.Where, seen, strings.ReplaceAll(a.Text, "\n", "\n  > "))
			continue
		}
		if a.Holds == issueHolds {
			fmt.Fprintf(&t, "- The issue, %s: %s. Its body as it reads now is below: hold your code to it.\n", a.Where, a.Text)
			continue
		}
		if a.Holds == checkHolds {
			fmt.Fprintf(&t, "- %s%s. The end of its failed steps' log:\n\n  ~~~~\n  %s\n  ~~~~\n\n", checkLine(a), seen, strings.ReplaceAll(a.Detail, "\n", "\n  "))
			continue
		}
		if letGo(a) {
			how := "Your worktree no longer holds it: write nothing in its place"
			switch {
			case a.Detail != "" && a.Still > 0:
				how = "Your worktree holds it so, without what the tester had added. " + frozenElsewhere(a.Still)
			case a.Detail != "":
				how = "Your worktree holds it so, without what the tester had added: it is yours to change, as the issue asks"
			}
			fmt.Fprintf(&t, "- %s. %s.\n", rewriteLine(a), how)
			continue
		}
		if a.Holds == testerHolds {
			fmt.Fprintf(&t, "- %s. Your worktree holds it as rewritten: make it pass; it stays read-only to you.\n", rewriteLine(a))
			continue
		}
		if a.Holds == mergeRedHolds {
			how := "Make it pass: the cause, in any file the issue's bounds allow, a test main brought too"
			if a.Detail != "" {
				how = a.Detail
			}
			fmt.Fprintf(&t, "- %s%s. %s.\n", mergeRedLine(a), seen, how)
			continue
		}
		if a.Holds == keptHolds {
			fmt.Fprintf(&t, "- %s. Make it pass; or, if you cannot, say why in a note: the issue goes to a person, no second objection waited for at this head.\n", keptLine(a))
			continue
		}
		if a.Holds == gateHolds {
			fmt.Fprintf(&t, "- %s%s%s\n", gateLine(a), seen, frozenNote(a, b))
			if a.Detail != "" {
				fmt.Fprintf(&t, "\n  > The inspector: %s\n\n", strings.ReplaceAll(a.Detail, "\n", "\n  > "))
			}
			continue
		}
		fmt.Fprintf(&t, "- %s, the %s lens, `%s`%s: %s%s\n", a.Holds, a.Lens, a.Where, seen, a.Text, frozenNote(a, b))
		if a.Detail != "" {
			fmt.Fprintf(&t, "\n  > %s\n\n", strings.ReplaceAll(a.Detail, "\n", "\n  > "))
		}
	}
	switch {
	case len(r.NitRows) > 0:
		// This round runs anyway: its nits shown, optional, never asked
		// (C1 in https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/developer-rules.md).
		t.WriteString("\n## Optional: the reviewer's nits\n\nNot asked, and never a round of their own. Fix one in this change only when it is small and safe; leave the rest.\n\n")
		for _, n := range r.NitRows {
			fmt.Fprintf(&t, "- %s\n", n)
		}
	case r.Nits > 0:
		fmt.Fprintf(&t, "\nThe reviewer showed %d nit%s too: not asked.\n", r.Nits, devmark.Plural(r.Nits))
	}
	t.WriteString("\n" + question(is, b, test, testErr, s))
	t.WriteString("What the change still leaves after this round, that keeps the issue open: list it in `" + LeftFile + "`, YAML, one item each, `- what is left: why`; an empty list, `[]`, says nothing is left any more; no file, your last list stands. " +
		leftToTask +
		"A fix that lies in a file beyond the issue's " + worktext.Name(worktext.Scope) + ": make it there, and say why in `" + BeyondFile + "`, as above. " +
		"Never a fix of the symptom within the " + worktext.Name(worktext.Scope) + " in its place.\n\n")
	t.WriteString("A finding whose fix would turn a frozen test red: never undo the code a frozen test needs for it. " +
		"Object to the test, as above; say so in the finding's note. " +
		"On a green head, a fix the proof finds red on a frozen test is not pushed.\n\n")
	t.WriteString("Its diff is your fix: the cause, not the symptom. Then answer a `note` a finding, what you did; " +
		"a finding you hold wrong: say why in its note, change nothing for it, the reviewer decides a finding is fixed. An objection, if any, as above. " +
		"Your fix commit's summary, if you write one: one line in `" + SubjectFile + "`; with none, the commit names the round.\n")
	if slices.ContainsFunc(r.Asked, func(a devmark.Asked) bool { return a.Holds == "warns" }) {
		t.WriteString(warnsAnswer)
	}
	if r.FiveWhys {
		t.WriteString("\n**The five whys, if they help**: a finding is still there at this round, the third. Weigh whether its root cause was missed. " +
			"If so, run the five whys skill below on it, give the analysis as its own `note` opening with `Five whys`, and fix the root cause it names; its form helps the next reader, your fix is kept whatever its form. " +
			"If not, say why in the finding's `note`, one line, and fix it as you judge.\n")
	}
	return t.String()
}

// warnsAnswer is what a round asks of a finding that warns: an answer,
// never necessarily a fix, asked once (the maintainer, 2026-12-10).
const warnsAnswer = "\nA finding that warns is owed an answer, never necessarily a fix, and is asked once. " +
	"Fix it when it is right and in this change's reach; or say in its note why no change is needed; " +
	"or, when it is not yours to decide, name in its note who must (the product owner, the tester, a person) and list it in `" + LeftFile + "`. " +
	"The reviewer reads your answer, then drops the warning, keeps it for the person who labels, or holds the merge on it when your answer shows something breaks.\n"

// frozenElsewhere tells the round's agent what to do about a test frozen by
// the open Draft of another issue: an objection reaches its own tester alone.
func frozenElsewhere(issue int) string {
	return fmt.Sprintf("It stays read-only to you: a change to it is reverted, and no objection to it is posted. "+
		"If a test in it goes against this issue, change nothing for it, and say in a note which one and that #%d freezes it: a person reads it", issue)
}

// frozenNote tells a finding on a line of a frozen test whose it is to fix:
// the tester's, by an objection, never a dead end the developer waits on
// (#1040). "" for any other finding.
func frozenNote(a devmark.Asked, b Bounds) string {
	file, _, _ := strings.Cut(a.Where, ":")
	n, frozen := b.Frozen[file]
	if !frozen || file == "" {
		return ""
	}
	if n != b.Issue {
		return fmt.Sprintf(". It lies in a test the tests of #%d freeze. ", n) + frozenElsewhere(n)
	}
	if b.Draft == 0 {
		return ". It lies in a frozen test, read-only to you, and the tester's Draft is closed: change nothing for it, say so in its note"
	}
	return fmt.Sprintf(". It lies in a frozen test, read-only to you: object to that test at that line in `%s`, as below, the finding as its why, so that the tester rewrites it; change nothing for it", ObjectionsFile)
}

// handOff ends the rounds, past the last one: their counts said, never
// that two roles disagree. Its issue goes to the blocked state, the reason
// on it and on the pull request (ADR-0059, decision 6); no person is
// asked: one on the loop reads it on the issue.
func handOff(r round, repo string) []intent.Intention {
	a := r.Record
	a.Handed = true
	a.Rounds = append(a.Rounds, devmark.Round{N: reviewRounds(a) + 1, Asked: texts(r.Asked), Person: true})
	a.ReviewRuns = max(a.ReviewRuns, r.Runs)
	if r.ReviewAt != "" {
		a.ReviewAt = r.ReviewAt
	}
	if r.GatesAt != "" {
		a.GatesAt = r.GatesAt
	}
	if r.ChecksAt != "" {
		a.ChecksAt = r.ChecksAt
	}
	add, remove := blockedMove(repo)
	why := fmt.Sprintf("%d review rounds on merge request %d, %d of them answering a blocking finding, and the review still asks %d finding%s: the rounds end at review-rounds answers to a blocking finding, or twice that of any kind",
		reviewRounds(r.Record), r.MR, disputes(r.Record), len(r.Asked), devmark.Plural(len(r.Asked)))
	said := record.Said(who, "blocks this issue", why,
		"a person on the loop reads the pull request, fixes the findings or closes it, and moves the issue back by its label")
	// The merge's red named on the issue too, its test said (#2556); the
	// other findings, a person's comment quoted among them, stay on the
	// pull request's.
	if reds := slices.DeleteFunc(slices.Clone(r.Asked), func(x devmark.Asked) bool { return x.Holds != mergeRedHolds }); len(reds) > 0 {
		said += "\nThe merge's red it still asks:\n\n" + askedList(reds)
	}
	return []intent.Intention{
		{Kind: "label", Value: map[string]any{"issue": a.Issue, "add": add, "remove": remove}},
		sayOn(a.Issue, said),
		{Kind: "comment", Value: map[string]any{"sticky": "round", "body": fmt.Sprintf(
			"**Blocked**: %d rounds, and the review still asks %d finding%s. #%d is blocked, its reason on it: a person of the project fixes them, or closes this pull request.\n\n%s",
			reviewRounds(r.Record), len(r.Asked), devmark.Plural(len(r.Asked)), a.Issue, askedList(r.Asked))}},
		{Kind: "comment", Value: map[string]any{"sticky": devmark.RecordKey, "body": recordBody(a)}},
	}
}

// blockedMove are the labels its issue takes, blocked: the line's, or
// workline's own with no line.
func blockedMove(repo string) (add, remove []string) {
	add, remove = []string{record.LabelBlocked}, []string{record.LabelReady}
	if line, err := routing.Load(repo); err == nil {
		if ad, rm, err := line.Move("blocked"); err == nil {
			add, remove = ad, rm
		}
	}
	return add, remove
}

func texts(l []devmark.Asked) []string {
	out := make([]string, len(l))
	for i, a := range l {
		switch a.Holds {
		case "a person":
			out[i] = "a person, " + strings.ReplaceAll(a.Where, "@", "")
		case issueHolds:
			out[i] = fmt.Sprintf("the issue, %s: %s", a.Where, a.Text)
		case gateHolds:
			out[i] = gateLine(a)
		case checkHolds:
			out[i] = checkLine(a)
		case testerHolds:
			out[i] = rewriteLine(a)
		case keptHolds:
			out[i] = keptLine(a)
		case conflictHolds:
			out[i] = "merge " + a.Where + " in: it " + a.Text
		case mergeRedHolds:
			out[i] = mergeRedLine(a)
		default:
			out[i] = fmt.Sprintf("%s %s `%s`: %s", a.Holds, a.Lens, a.Where, a.Text)
		}
	}
	return out
}

func askedList(l []devmark.Asked) string {
	var b strings.Builder
	for _, t := range texts(l) {
		fmt.Fprintf(&b, "- %s\n", t)
	}
	return b.String()
}

// reviewPost holds the round's answer: its patches to the bounds, the
// five whys when due, its proof on the branch's head; the fix pushed on
// its branch, the round kept in its record.
func reviewPost(runDir, repo string, s Settings) int {
	var r round
	if err := readIn(runDir, roundFile, &r); err != nil {
		return fail(err)
	}
	where := fmt.Sprintf("merge request %d", r.MR)
	if r.Ready {
		return readyPost(runDir, r)
	}
	if r.Behind && r.Proof != nil && r.Proof.Result == devmark.Green && r.Backstop == "" && r.Stalled == nil {
		return cleanPost(runDir, repo, r)
	}
	if r.NoAgent != "" {
		return writeVerdict(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no agent: the merge's red waits for a run with one, no round counted",
			Findings: []verdict.Finding{{Rule: "no-agent", Level: "warn", Where: where, Message: r.NoAgent}}})
	}
	if r.Merge != "" && r.Backstop == "" && r.Stalled == nil {
		return mergePost(runDir, repo, s, r)
	}
	if r.Stalled != nil {
		return writeVerdict(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "the same failure twice at this head: no round run",
			Findings: []verdict.Finding{{Rule: "round-stalled", Level: "warn", Where: where, Message: r.Stalled.Message}}})
	}
	if r.Backstop != "" {
		return writeVerdict(runDir, verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("at its backstop: its issue #%d blocked, no round run", r.Record.Issue),
			Findings: []verdict.Finding{{Rule: "backstop-crossed", Level: "warn", Where: where,
				Message: fmt.Sprintf("%s: no review round runs; #%d blocked, this pull request kept open", r.Backstop, r.Record.Issue)}}})
	}
	if r.Person {
		return writeVerdict(runDir, verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("past round %d: its issue #%d blocked", reviewRounds(r.Record), r.Record.Issue),
			Findings: []verdict.Finding{{Rule: "review-blocked", Level: "warn", Where: where,
				Message: fmt.Sprintf("%d rounds did not settle the review: #%d blocked, its reason on it", reviewRounds(r.Record), r.Record.Issue)}}})
	}
	var b Bounds
	if err := readIn(runDir, boundsFile, &b); err != nil {
		return fail(err)
	}
	proposed, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		return fail(err)
	}
	var notes, analyses []string
	var rest []intent.Intention
	for _, in := range proposed {
		if in.Kind != "note" {
			rest = append(rest, in)
			continue
		}
		if text := noteText(in.Value); r.FiveWhys && whys.Is(text) {
			analyses = append(analyses, text)
		} else if text != "" {
			notes = append(notes, text)
		}
	}
	// Its agent could not be reached (its provider overloaded, its quota
	// spent), spent nothing and said nothing: unless it changed the
	// worktree before, the round did not happen (unreached, below); if it
	// did, its five whys are owed as any round's, asked once its change is
	// known. A call that spent tokens, turns or tools is a round, counted:
	// never a loop of rounds that cost and count nothing. A claude at its
	// limit reports the one turn of its own refusal, no token nor tool
	// (#2436): that turn spent nothing, so a call of one turn at most is
	// still unreached; two turns in a call are work, counted.
	u := used(runDir)
	unreached := strings.HasPrefix(u.failed, agent.ErrUnavailable.Error()) && u.Tokens == 0 && u.Cached == 0 && u.mostTurns <= 1 && len(u.Tools) == 0 &&
		len(notes) == 0 && len(analyses) == 0
	// The five whys are offered, never required nor a reason to drop the
	// round's fix (the audit's B9): what came is posted, its form's slips
	// warned; none given is the agent's judgement, said.
	analysis, whysSaid := fiveWhysPosted(r.FiveWhys && !unreached, analyses)
	// Its worktree's diff from its branch's head, held as an issue run's.
	base := r.At
	if r.Base != "" {
		base = r.Base // the tester's rewrites in it: its agent's diff is its own
	}
	kept, refused, said, left, unread, why, err := held(runDir, repo, base, b, nil, rest)
	if err != nil {
		return fail(err)
	}
	takes, err := rewritePatches(repo, r.At, r.Taken)
	if err != nil {
		return fail(err)
	}
	for _, u := range unread {
		analysis += "\n" + u // as it came, in a fence of its own: not a note's one line
	}
	a := r.Record
	a.Acceptance = takenAcceptance(a.Acceptance, r.Taken, b) // pushed below, or held by its head already
	a.LetGo = slices.DeleteFunc(slices.Clone(a.LetGo), func(t string) bool { _, back := r.Taken[t]; return back })
	n := a.Round + 1
	num := reviewRounds(a) + 1 // its number as the review rounds count
	v := verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("%s, on %s", roundOf(r, s), where),
		Findings: append([]verdict.Finding{rightsFinding(where)}, refusalFindings(where, refused, said)...)}
	if len(unread) > 0 {
		v.Findings = append(v.Findings, unreadFinding(where, unread, true))
	}
	if r.ChecksUnread != "" {
		v.Findings = append(v.Findings, checksUnread(where, r.ChecksUnread))
	}
	var patches, others []intent.Intention
	for _, in := range kept {
		if in.Kind == "patch" && unchanged(repo, in.Value) {
			continue // nothing to commit: a fix that changes nothing is none
		}
		if in.Kind == "patch" {
			patches = append(patches, in)
		} else {
			others = append(others, in) // an objection on the tester's Draft
		}
	}
	// A round whose agent could not be reached, that changed nothing nor
	// said anything, is no round: none counted, nothing posted, the run
	// blocked-external; the next run asks the findings again, its rounds
	// all left (DomoticsCore #239).
	// Said in one line on the pull request, edited each time, so a cause
	// that stays (a login expired) is seen.
	if unreached && len(patches) == 0 && len(takes) == 0 && len(others) == 0 && len(unread) == 0 && len(refused) == 0 {
		said := fmt.Sprintf("**The developer**: review round %d not run at `%.9s`, its agent could not be reached (%s). No round counted; the next verdict, or a comment here, asks the findings again. Seen again and again, the agent's login or quota needs a person.", num, r.At, u.failed)
		if code := writeIntents(runDir, "", []intent.Intention{{Kind: "comment", Value: map[string]any{"sticky": roundNotRunKey, "body": said}}}); code != 0 {
			return code
		}
		return writeVerdict(runDir, verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("%s, on %s, not run: its agent could not be reached", roundOf(r, s), where),
			Findings: []verdict.Finding{{Rule: "round-not-run", Level: "warn", Where: where,
				Message: fmt.Sprintf("its agent could not be reached (%s), spent nothing and changed nothing: no round counted, said on the pull request; the next run asks the findings again", u.failed)}}})
	}
	if r.FiveWhys && unreached { // it changed something before it failed: its change kept, no whys given said
		_, whysSaid = fiveWhysPosted(true, nil)
	}
	for _, w := range whysSaid {
		v.Findings = append(v.Findings, verdict.Finding{Rule: w.rule, Level: w.level, Where: where, Message: w.msg})
	}
	this := devmark.Round{N: num, Asked: texts(r.Asked), Heard: len(r.Heard), Nits: r.Nits, Whys: analysis != ""}
	a.Refused = append(a.Refused, refused...)
	if r.Back {
		a.Widen.Back = true
	}
	var ask []intent.Intention
	objected := objectedOn(others)
	// Objected already at this head: an answer of the tester's since, no
	// second wait at the same head (#987); none, the same wait goes on.
	waiting := a.Widen != nil && a.Widen.Objected && sameCommit(a.Widen.At, r.At)
	answered := waiting && (r.Kept > a.Widen.Kept || objectedAgain(others, r.Told))
	// A green head (#987): its last proof green, no red check nor rewrite
	// asked. A fix of the review that turns its frozen tests red is not
	// pushed: the green code is never undone for a finding.
	green := a.Proof != nil && a.Proof.Result == devmark.Green && len(redChecks(r.Asked)) == 0 && len(takes) == 0
	var heldRed []string
	mr := map[string]any{}
	if len(patches) > 0 || len(takes) > 0 {
		// The tester's rewrites first, as its record names them, then
		// its agent's code: proven together, pushed together.
		p, u, caps, found := proven(runDir, repo, r.At, where, slices.Concat(takes, patches), union(a.Acceptance, union(a.Code, a.Tests)), Again(a.Proof), s)
		this.Result, this.Turns, this.Tokens, this.Cached, this.Tools = p.Result, u.Turns, u.Tokens, u.Cached, u.Tools
		this.Own, this.OnBase, this.Unsorted = p.Red, p.OnBase, p.Unsorted
		// Only a frozen test red holds it: a red of its own tests is the
		// next round's to fix, pushed as before.
		if frozen := frozenRed(repo, r.At, a.Acceptance, p.Red); green && p.Result == devmark.Red && len(frozen) > 0 {
			heldRed = frozen
			this.Result, patches = "not-pushed", nil
			msg := fmt.Sprintf("its fix turns the tests red on a green head (%s): not pushed, the green head kept", strings.Join(heldRed, ", "))
			v.Findings = append(v.Findings, verdict.Finding{Rule: "green-kept", Level: "warn", Where: where, Message: msg})
			v.Summary += "; its fix turns the tests red on a green head: not pushed"
		} else {
			a.Proof, a.Caps = &p, caps
			code, tests := written(patches, b.tests())
			was := union(a.Code, draftCode(repo, a.At, a.From, b))
			a.Code, a.Tests = union(a.Code, code), union(a.Tests, tests)
			if this.Beside = besideKept(repo, b, patches); len(this.Beside) > 0 {
				a.Beside = union(a.Beside, this.Beside)
			}
			if this.Beyond = beyondKept(repo, b, patches, why); len(this.Beyond) > 0 {
				a.Beyond = unionBeyond(a.Beyond, this.Beyond)
				v.Findings = append(v.Findings, beyondFinding(where, this.Beyond))
			}
			if len(takes) > 0 && r.From != "" {
				a.From = r.From // the Draft's head the frozen tests are read at now
			}
			for _, f := range found {
				f.Message = strings.ReplaceAll(f.Message, "; its pull request opens as a Draft", "; pushed, the forge's checks and the reviewer read it next")
				v.Findings = append(v.Findings, f)
			}
			v.Summary += ", its fix pushed, the tests " + p.Result
			cs, unread := committerSettings(repo, where)
			v.Findings = append(v.Findings, unread...)
			own, _ := os.ReadFile(filepath.Join(runDir, "out", "subject"))
			push := reviewSubject(a.Issue, num, string(own), cs)
			if len(this.Beyond) > 0 {
				// In its commit, where the reviewer's intent lens reads
				// it with the commits not reviewed yet.
				push += "\n\n" + BeyondHeading + ":\n\n" + strings.TrimRight(devmark.BeyondLines(this.Beyond), "\n")
			}
			mr["push"] = push
			now := union(a.Code, draftCode(repo, a.At, a.From, b))
			if commitType(b.Kind, was) != commitType(b.Kind, now) {
				// A round that changes what the pull request ships retypes it
				// (#2208): its title, as the opening writes it.
				mr["title"] = subjects(a.Issue, "", issueTitle(runDir, a.Issue), b.Kind, b.Scope, now, cs).Code
			}
		}
	}
	// Silent on a red check or the reviewer's block (no fix, no note,
	// nothing listed nor objected): asked once more in this run, the
	// check's log as its feedback, before a person is (C4 in
	// https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/developer-rules.md); an
	// answer that says why it cannot, or why the finding is wrong, goes
	// to a person at once; so does an agent that failed, never silent by
	// its choice.
	silent := u.failed == "" && len(notes) == 0 && len(analyses) == 0 && len(others) == 0 && left == nil && len(unread) == 0 && len(refused) == 0 && len(said) == 0
	red, blocks := redChecks(r.Asked), reviewBlocks(r.Asked)
	if len(patches) == 0 && len(takes) == 0 && heldRed == nil && len(red)+len(blocks) > 0 && silent && !askedAgain(runDir) {
		var what []string
		if len(red) > 0 {
			what = append(what, "the red check "+strings.Join(red, ", "))
		}
		if len(blocks) > 0 {
			what = append(what, "the reviewer's block on "+strings.Join(blocks, ", "))
		}
		return refuseAnswer(runDir, verdict.Verdict{Status: verdict.Block, Again: true, Summary: "the round's answer has no fix and says nothing: asked once more",
			Findings: []verdict.Finding{{Rule: "round-silent", Where: where,
				Message: fmt.Sprintf("%s has no fix and no note in your answer: fix it, or say in a note why you cannot or why it is wrong, then a person is asked", strings.Join(what, " and "))}}})
	}
	if len(patches) == 0 && len(takes) == 0 {
		this.Bounds = "held"
		if this.Result == "" {
			this.Result = "no-code"
			v.Findings = append(v.Findings, verdict.Finding{Rule: "no-code", Level: "warn", Where: where,
				Message: "its agent wrote no fix that changes the branch: the round is counted, nothing pushed"})
		}
		if objected && !answered && b.Draft != 0 {
			// Its objection is on the tester's Draft (#987): the issue
			// waits for its answer, not for a person. A rewrite is the
			// next round; a test kept asks it again at this head.
			w := devmark.Widen{At: r.At, Scope: scopeKey(b.Scope), Objected: true, Draft: b.Draft, Kept: r.Kept}
			if waiting {
				w = *a.Widen
			}
			w.Review = w.Review || heldRed != nil
			a.Widen, this.Bounds = &w, "objected"
			msg := fmt.Sprintf("its objection to the frozen tests is on the tester's Draft !%d: #%d waits for its answer", b.Draft, a.Issue)
			v.Findings = append(v.Findings, verdict.Finding{Rule: "objected", Level: "info", Where: where, Message: msg})
			v.Summary += "; " + msg
		} else if len(red) > 0 {
			// A red check it holds wrong, or cannot fix, and no file to
			// ask for (#938): the check is not asked again at this head,
			// so nothing would move. Blocked for a person, its reason
			// written; one who sends it back resumes the round.
			ask = holdCheck(repo, a, r, red, notes, others)
			a.Widen, this.Bounds = &devmark.Widen{At: r.At, Scope: scopeKey(b.Scope), Held: true}, "blocked"
			msg := fmt.Sprintf("no fix for the red check %s: #%d blocked for a person", strings.Join(red, ", "), a.Issue)
			v.Findings = append(v.Findings, verdict.Finding{Rule: "check-held", Level: "warn", Where: where, Message: msg})
			v.Summary += "; " + msg
		} else if heldRed != nil {
			// Its fix held off a green head, no objection waited for nor
			// file asked (#987): nothing else would move. Blocked for a
			// person; one who sends it back has the findings asked again.
			ask = holdGreen(repo, a, r, heldRed, notes, others)
			a.Widen, this.Bounds = &devmark.Widen{At: r.At, Scope: scopeKey(b.Scope), Held: true, Review: true}, "blocked"
			msg := fmt.Sprintf("no objection left for the tester at this head: #%d blocked for a person", a.Issue)
			v.Findings = append(v.Findings, verdict.Finding{Rule: "green-held", Level: "warn", Where: where, Message: msg})
			v.Summary += "; " + msg
		} else if objected && answered {
			// Objected again at this head, the tester's answer read
			// (#987): no second wait, nothing else would move.
			why := fmt.Sprintf("its round on pull request %d objected again at this head, after the tester's answer, and pushed no fix: no second wait for the tester at the same head", r.MR)
			next := "a person on the loop reads the tester's answer and the developer's note below, then settles the test or the finding; and moves the issue back to ready: the next round asks the findings again at the same head"
			ask = holdFor(repo, a, r, why, next, notes, others)
			a.Widen, this.Bounds = &devmark.Widen{At: r.At, Scope: scopeKey(b.Scope), Held: true, Review: true}, "blocked"
			msg := fmt.Sprintf("objected again at this head after the tester's answer: #%d blocked for a person", a.Issue)
			v.Findings = append(v.Findings, verdict.Finding{Rule: "objection-held", Level: "warn", Where: where, Message: msg})
			v.Summary += "; " + msg
		} else if len(blocks) > 0 {
			// The reviewer's block it holds wrong, or cannot fix (#2926):
			// no push, so the reviewer is not asked again at this head and
			// nothing would move. Blocked for a person, as a red check.
			why := fmt.Sprintf("its round on pull request %d pushed no fix for the reviewer's block: no new head, so the reviewer is not asked again at this head", r.MR)
			// Sent back with no commit, the block stands (the reviewer
			// is not run again): a wrong one has its own way out.
			next := "a person on the loop reads the finding and the developer's note below. The finding right: they fix the code and move the issue back to ready. " +
				"The finding wrong: the block stands until a commit answers it, and moved back as it is, the next round is asked it again at the same head; " +
				"they merge where the forge lets them, or set the reviewer's lens to `warn` (`ai-findings`)"
			ask = holdFor(repo, a, r, why, next, notes, others)
			a.Widen, this.Bounds = &devmark.Widen{At: r.At, Scope: scopeKey(b.Scope), Held: true}, "blocked"
			msg := fmt.Sprintf("no fix for the reviewer's block: #%d blocked for a person", a.Issue)
			v.Findings = append(v.Findings, verdict.Finding{Rule: "block-held", Level: "warn", Where: where, Message: msg})
			v.Summary += "; " + msg
		}
	}
	switch {
	case a.Widen == nil || !a.Widen.Objected || this.Bounds == "objected":
	case len(patches) > 0 || len(takes) > 0:
		a.Widen.Objected = false // a new head pushed: the wait ends with the old one
	case r.KeptRead:
		a.Widen.Kept = r.Kept // the tester's answers read: one more is news
	}
	if this.Whys {
		v.Summary += ", the five whys with it"
	}
	a.Round, a.Whys = n, a.Whys || r.FiveWhys // offered once
	a.ReviewRuns = max(a.ReviewRuns, r.Runs)
	if r.ReviewAt != "" {
		a.ReviewAt = r.ReviewAt
	}
	if r.GatesAt != "" {
		a.GatesAt = r.GatesAt
	}
	if r.ChecksAt != "" {
		a.ChecksAt = r.ChecksAt
	}
	a.Heard = append(a.Heard, r.Heard...)
	if r.Body != "" {
		a.Body = r.Body // read: the same body is not asked again
	}
	for _, x := range r.Asked {
		if x.Holds != "a person" && !slices.Contains(a.Seen, x.Key) {
			a.Seen = append(a.Seen, x.Key)
		}
	}
	a.Rounds = append(a.Rounds, this)
	before := a.Left
	// Its description rewritten at the head the round ends at (#2572).
	if a.WroteMark == "" {
		v.Findings = append(v.Findings, oldRecord(where))
	}
	a = described(runDir, repo, b, r, a, num, len(patches) > 0 || len(takes) > 0, left, slices.Concat(notes, unread), mr)
	if err := writeMergeRequest(runDir, mr); err != nil {
		return fail(err)
	}
	// A person's files it needed, as it wrote them: each change posted
	// once, its record keeping it before it is written.
	var sugg []intent.Intention
	sugg, a.Suggested = suggested(a.Issue, refused, a.Suggested)
	out := append(slices.Concat(takes, patches), intent.Intention{Kind: "comment", Value: map[string]any{"sticky": "round", "body": roundBody(this, roundOf(r, s), notes, analysis, a.Widen, refused)}},
		intent.Intention{Kind: "comment", Value: map[string]any{"sticky": devmark.RecordKey, "body": recordBody(a)}})
	out = append(out, others...)
	out = append(out, leftSent(a.Issue, before, a.Left)...) // what its agent cannot do, to who can (#2573)
	out = append(out, sugg...)
	if len(this.Beside) > 0 {
		out = append(out, besideSaid(a))
	}
	switch {
	case len(ask) > 0:
		out = append(out, ask...)
	case r.Back:
		// Back from the product owner, its bounds wider: taken again.
		out = append(out, moveTo(repo, "doing", a.Issue, []string{record.LabelDoing}, []string{record.LabelReady}))
	}
	if err := writeIntents(runDir, "", out); err != 0 {
		return err
	}
	return writeVerdict(runDir, v)
}

// roundBody is the round's comment on its pull request: what was asked,
// what the developer did, its proof, the five whys.
func roundBody(x devmark.Round, of string, notes []string, analysis string, w *devmark.Widen, refused []devmark.Refusal) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**The developer**, review %s: ", of)
	if x.Result == "not-pushed" {
		b.WriteString("its fix turns the frozen tests red on a green head, not pushed: the green head kept. ")
	}
	switch {
	case x.Bounds == "objected":
		fmt.Fprintf(&b, "Nothing pushed; its objection is on the tester's Draft !%d, on its lines: its issue waits for the tester's answer. A rewrite is taken by the next round; a test kept asks it again here.\n\n", w.Draft)
	case x.Bounds == "blocked" && x.Result == "not-pushed":
		b.WriteString("No objection left for the tester at this head: its issue is blocked for a person, its reason on it; moved back to ready, the next round asks the findings again here.\n\n")
	case x.Bounds == "blocked" && w.Review:
		b.WriteString("no fix, and it objected again at this head after the tester's answer: its issue is blocked for a person, its reason on it; moved back to ready, the next round asks the findings again here.\n\n")
	case x.Result == "not-pushed" && x.Bounds == "held":
		b.WriteString("\n\n")
	case x.Bounds == "blocked":
		b.WriteString("no fix: its issue is blocked for a person, its reason on it; moved back to ready, the next round runs here.\n\n")
	case x.Result == "no-code" && len(refused) > 0:
		b.WriteString("its change is refused at apply, nothing landed.\n\n")
	case x.Result == "no-code":
		b.WriteString("no fix.\n\n")
	default:
		fmt.Fprintf(&b, "its fix pushed, the project's tests %s.\n\n", x.Result)
	}
	if len(refused) > 0 {
		b.WriteString("Refused at apply, left out of its change:\n\n")
		for _, r := range refused {
			fmt.Fprintf(&b, "- `%s`: %s\n", r.File, r.Rule)
		}
		b.WriteString("\n")
	}
	if len(x.Beside) > 0 {
		fmt.Fprintf(&b, "New test files beside the issue's %s: `%s`; the product owner adds them to the %[1]s at its next run.\n\n", scopeName, strings.Join(x.Beside, "`, `"))
	}
	if len(x.Beyond) > 0 {
		fmt.Fprintf(&b, "%s, the issue's %s a hint; the reviewer's intent lens judges each:\n\n%s\n", BeyondHeading, scopeName, devmark.BeyondLines(x.Beyond))
	}
	b.WriteString(roundReds(x))
	b.WriteString("Asked:\n\n")
	for _, t := range x.Asked {
		fmt.Fprintf(&b, "- %s\n", t)
	}
	if x.Nits > 0 {
		fmt.Fprintf(&b, "\n%d nit%s shown, not asked.\n", x.Nits, devmark.Plural(x.Nits))
	}
	if len(notes) > 0 {
		b.WriteString("\nWhat it did:\n\n")
		said := map[string]bool{}
		for _, n := range notes {
			named := false
			for _, r := range refused {
				if !strings.Contains(n, r.File) {
					continue
				}
				named = true
				if !said[r.File] {
					said[r.File] = true
					fmt.Fprintf(&b, "- `%s`: refused at apply (%s); a person must write this change.\n", r.File, r.Rule)
				}
			}
			if !named {
				fmt.Fprintf(&b, "- %s\n", strings.ReplaceAll(strings.TrimSpace(n), "\n", " "))
			}
		}
	}
	if analysis != "" {
		b.WriteString("\n" + analysis)
	}
	if x.Bounds != "blocked" { // blocked: a person decides next, its reason on the issue
		b.WriteString("\nThe reviewer decides a finding is fixed.\n")
	}
	return b.String()
}

// roundReds are the round's reds, sorted against the base (#2487): its
// own and those red on the base too; unsorted when the
// base did not run, never called its own. "" when none.
func roundReds(x devmark.Round) string {
	if len(x.Own)+len(x.OnBase) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Its proof's reds:\n\n")
	switch {
	case len(x.Own) > 0 && x.Unsorted != "":
		fmt.Fprintf(&b, "- unsorted, the base did not run (%s): `%s`\n", x.Unsorted, strings.Join(x.Own, "`, `"))
	case len(x.Own) > 0:
		fmt.Fprintf(&b, "- its own, passed on the base or not there: `%s`\n", strings.Join(x.Own, "`, `"))
	}
	if len(x.OnBase) > 0 {
		fmt.Fprintf(&b, "- red on the base too, not counted: `%s`\n", strings.Join(x.OnBase, "`, `"))
	}
	b.WriteString("\n")
	return b.String()
}

// unchanged says a patch writes what the branch's head holds already:
// given whole, {file, content}, its file's content; given as a diff, the
// tree it leaves, laid as the engine lays it on an index of its own (a
// diff removing and adding the same lines). A diff git cannot lay is not
// said unchanged: the apply refuses it.
func unchanged(repo string, v any) bool {
	if diff, ok := v.(string); ok {
		return diffChangesNothing(repo, diff)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	file, _ := m["file"].(string)
	content, ok := m["content"].(string)
	if file == "" || !ok {
		return false
	}
	out, err := exec.Command("git", "-C", repo, "show", "HEAD:"+file).Output()
	return err == nil && string(out) == content
}

func diffChangesNothing(repo, diff string) bool {
	tmp, err := os.MkdirTemp("", "workline-unchanged-")
	if err != nil {
		return false
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	env := append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
	run := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env, cmd.Stdin = env, strings.NewReader(stdin)
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	if _, err := run("", "read-tree", "HEAD"); err != nil {
		return false
	}
	if _, err := run(intent.NormalizeDiff(diff), "apply", "--cached", "--recount", "--unidiff-zero", "-"); err != nil {
		return false
	}
	tree, err := run("", "write-tree")
	head, herr := run("", "rev-parse", "HEAD^{tree}")
	return err == nil && herr == nil && tree == head
}

// noteText is a note's text, given bare or as {text}.
func noteText(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		s, _ := t["text"].(string)
		return strings.TrimSpace(s)
	}
	return ""
}

func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	slices.Sort(out)
	return out
}

// writeIntents writes in/<name> (pre's fallback) or, name "", the run's
// out/intentions.yaml, replacing the agent's.
func writeIntents(runDir, name string, l []intent.Intention) int {
	p := filepath.Join(runDir, "in", name)
	if name == "" {
		p = filepath.Join(runDir, "out", "intentions.yaml")
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(err)
		}
	}
	if err := intent.Write(p, l); err != nil {
		return fail(err)
	}
	return 0
}

// refuseAnswer blocks a round's answer, nothing of it kept: on a block,
// the engine still applies the role's comments (on-block), meant for the
// bounds' record, never for what an agent proposed.
func refuseAnswer(runDir string, v verdict.Verdict) int {
	if code := writeIntents(runDir, "", nil); code != 0 {
		return code
	}
	return max(writeVerdict(runDir, v), 1) // blocked: the exit its verdict says (role contract)
}

func writeVerdict(runDir string, v verdict.Verdict) int {
	if err := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &v); err != nil {
		return fail(err)
	}
	return 0
}

// roundOf names round r: its number among the review rounds, clean merges
// of the base not counted (reviewRounds), its disputes of s.Rounds, itself
// one when it answers a blocking finding.
func roundOf(r round, s Settings) string {
	return fmt.Sprintf("round %d, %d of %d on a blocking finding", reviewRounds(r.Record)+1, disputes(devmark.Act{Rounds: append(slices.Clone(r.Record.Rounds), devmark.Round{Asked: texts(r.Asked)})}), s.Rounds)
}

// reviewRounds counts its rounds of any kind but a clean merge of its base:
// keeping its branch current asks no agent and settles no finding, so a busy
// base never spends the review's rounds.
func reviewRounds(a devmark.Act) int {
	clean := 0
	for _, x := range a.Rounds {
		if x.Merge == "clean" {
			clean++
		}
	}
	return max(a.Round, len(a.Rounds)) - clean
}

// disputes counts the rounds that answered a reviewer's blocking finding, no red check, rewrite
// or warning alone (#1598); a record with no round listed, its round number.
func disputes(a devmark.Act) int {
	if len(a.Rounds) == 0 {
		return a.Round
	}
	n := 0
	for _, x := range a.Rounds {
		if slices.ContainsFunc(x.Asked, func(t string) bool { return strings.HasPrefix(t, "blocks ") }) {
			n++
		}
	}
	return n
}

// stall is a round's stop (#1769): the failure it came twice, at a head
// and a base.
type stall struct {
	Head    string `json:"head"`
	Base    string `json:"base"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
	Said    bool   `json:"said,omitempty"` // said on the pull request already
}

var failedRound = regexp.MustCompile(`<!-- workline:round-failed (\{.*\}) -->`)

// roundNotRunKey is the comment saying a round's agent could not be
// reached, edited each time.
const roundNotRunKey = "round-not-run"

// stalled reads the last two failed outcomes the engine left on the pull
// request: the same head, base, rule and message as printed, at the
// branch's head and its base's tip now, the round stops.
func stalled(f forge.Forge, kept forge.Kept, repo string, mr forge.MergeRequest, head string) (*stall, bool) {
	var last []stall
	for _, body := range kept.Each("<!-- workline:round-failed ") {
		for _, m := range failedRound.FindAllStringSubmatch(body, -1) { // its last two, in one comment edited
			var x stall
			if json.Unmarshal([]byte(m[1]), &x) == nil {
				last = append(last, x)
			}
		}
	}
	if len(last) < 2 || head == "" {
		return nil, false
	}
	x, y := last[len(last)-1], last[len(last)-2]
	if x != y || x.Head != head || x.Rule == "" {
		return nil, false
	}
	base := ""
	refs := []string{"refs/remotes/origin/" + mr.Base, "refs/heads/" + mr.Base}
	if forge.KeepsBranches(f) {
		refs = refs[1:]
	}
	for _, ref := range refs {
		if tip, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", ref+"^{commit}"); err == nil && tip != "" {
			base = tip
			break
		}
	}
	if x.Base != base {
		return nil, false
	}
	if len(kept.Each(stallRecord(x))) > 0 { // its call, or the comment it was before (round-stop)
		x.Said = true
	}
	return &x, true
}

func stallRecord(x stall) string {
	return fmt.Sprintf("<!-- workline:round-stopped head=%s base=%s -->", x.Head, x.Base)
}

// stallPre stops the round when stalled: said once on the pull request,
// no agent; said already, nothing is added.
func stallPre(runDir string, f forge.Forge, kept forge.Kept, repo string, mr forge.MergeRequest, r round, head string) (int, bool) {
	x, ok := stalled(f, kept, repo, mr, head)
	if !ok {
		return 0, false
	}
	where := fmt.Sprintf("merge request %d", r.MR)
	if x.Said {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "the same failure twice at this head: no round run, said already",
			Findings: []verdict.Finding{{Rule: "round-stalled", Level: "info", Where: where, Message: x.Message}}}), true
	}
	r.Stalled = x
	if err := writeIn(runDir, roundFile, r); err != nil {
		return fail(err), true
	}
	who := "A person"
	if is, err := f.Issue(r.Record.Issue); err == nil && is.Author != "" && !record.Bot(is.Author) {
		who = "@" + is.Author
	}
	// A call, a new comment each stall: a person must act, and only a new comment mails them; a round only edits the state comment.
	body := fmt.Sprintf("%s, the developer **stopped**: the last two rounds at this head ended the same way, `%s`: %s\n\n"+
		"Their records are in its comment above; no third round runs, no agent is called. "+
		"The rounds start again when the branch's head or its base moves: a push to the branch, or a new commit on %s.\n\n%s",
		who, x.Rule, x.Message, mr.Base, stallRecord(*x))
	return writeIntents(runDir, "fallback.yaml", []intent.Intention{{Kind: "comment", Value: body}}), true
}

// whySaid is what the round's verdict says of the five whys: a slip of
// their form, warned; none given, the agent's judgement, said as info.
type whySaid struct{ rule, level, msg string }

// fiveWhysPosted is the five whys a round posts when offered: each
// analysis its agent gave, as the skill's form reads it, else as it
// came, fenced; none given, none, said. Their form is asked, never a reason to drop the
// round's fix (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/developer-rules.md,
// B9).
func fiveWhysPosted(due bool, analyses []string) (string, []whySaid) {
	if !due {
		return "", nil
	}
	if len(analyses) == 0 {
		return "", []whySaid{{"five-whys-not-given", "info", "a finding is still there at round three; the five whys were offered and its agent gave none, its notes saying what it judged: its fix kept, the round counted"}}
	}
	var out []string
	var said []whySaid
	for _, t := range analyses {
		w, err := whys.Parse(t)
		if err == nil {
			out = append(out, w.Markdown())
			for _, o := range w.Past { // a size is no form: read, posted, said
				said = append(said, whySaid{"five-whys-long", "warn", o.Finding("", "", count.Unweighed, "read as written and posted, its fix kept").Message})
			}
			continue
		}
		said = append(said, whySaid{"five-whys-unreadable", "warn", "its five whys do not follow the skill's form (" + err.Error() + "): posted as they came, its fix kept"})
		out = append(out, "**Five whys**, as its agent wrote them:\n\n"+quoted(t))
	}
	if len(analyses) > 1 {
		said = append(said, whySaid{"five-whys-several", "warn", fmt.Sprintf("%d five whys given, one asked: each posted", len(analyses))})
	}
	return strings.Join(out, "\n"), said
}

// askedAgain says its agent was asked again in this run already: the
// engine left it its feedback.
func askedAgain(runDir string) bool {
	_, err := os.Stat(filepath.Join(runDir, "out", "feedback.md"))
	return err == nil
}
