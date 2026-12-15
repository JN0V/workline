package states

// The per-issue backstop (ADR-0064, §5, amended): the fresh tokens every
// run on an issue spent, all roles, the runs on its pull request included
// (Record.Spent), against backstopTimes its normal, times its tier's
// factor: 4×, 8× at `large`, 16× at a person's `x-large`. At it, no role
// runs on it: the issue is blocked for the product owner, asked once on
// its size, the size question a crossing asks (crossed.go), to split it
// into new issues, or, with no tier yet, to grant it `large`, which
// doubles its backstop (#2947); a part is never split again, but may be
// granted. One asked already, at the top tier, a part with a tier, or
// where no product owner reads blocked issues, waits for a person, and no
// delay takes an answer for the person. Checked before a step runs, and
// after, so a run that takes the issue past it blocks it at once. Each
// part of a split is an issue of its own, its record its own: its own
// backstop.
// The liveness caps stay as they are: max-hops, the turns, the seconds,
// the machine-error budget.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/tokens"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

const (
	// backstopTimes: an issue's backstop, in its normals, at the normal
	// size; backstopXLarge, at a person's `x-large` (4× the x-large
	// normal), what a person's label lifts it to.
	backstopTimes  = 4
	backstopXLarge = backstopTimes * 4
)

// backstop is an issue's: Tokens, its fresh tokens in all; Normal, the
// base normal it is counted from, Measured or the seed; Tier, the
// issue's; Part, whether it is a part of a split.
type backstop struct {
	Tokens, Normal int
	Measured, Part bool
	Tier           string
}

// backstopOf is issue is's backstop: its normal (baseNormal), from the
// normals kept on the forge among open, times backstopTimes, times its
// tier's factor (record.TierFactor).
func backstopOf(b forge.Backlog, open []forge.Issue, is forge.Issue) backstop {
	n, measured := baseNormal(b, open, is)
	bs := backstop{Normal: n, Measured: measured, Part: record.PartOf(is.Body) > 0, Tier: record.SizeTier(is.Labels)}
	bs.Tokens = n * backstopTimes * record.TierFactor(bs.Tier)
	return bs
}

// largeTier is how reason names the `large` tier, which backstopNext
// reads again from the block's reason.
var largeTier = fmt.Sprintf("at the size tier `%s`", record.LabelSizeLarge)

// reason is why an issue that spent spent waits at bs, as its block
// keeps it; said, with what a person does about it.
func (bs backstop) reason(spent int) string {
	normal := tokens.Tokens(bs.Normal) + " (seed)"
	if bs.Measured {
		normal = tokens.Tokens(bs.Normal) + " (p85)"
	}
	if bs.Tier == record.TierXLarge {
		return fmt.Sprintf("%s fresh tokens spent on it, all runs, reaching its backstop of %s, %d× its normal of %s at the top size tier (`%s`)",
			tokens.Tokens(spent), tokens.Tokens(bs.Tokens), backstopXLarge, normal, record.LabelSizeXLarge)
	}
	tier := ""
	if bs.Tier == record.TierLarge {
		tier = " " + largeTier
	}
	return fmt.Sprintf("%s fresh tokens spent on it, all runs, reaching its backstop of %s, %d× its normal of %s%s",
		tokens.Tokens(spent), tokens.Tokens(bs.Tokens), backstopTimes*record.TierFactor(bs.Tier), normal, tier)
}

func (bs backstop) said(spent int) string {
	return bs.reason(spent) + ": " + personDoes(bs.Tier == record.TierXLarge, bs.Normal*backstopXLarge)
}

// asked is said, the product owner asked first on its size (keeperFirst).
func (bs backstop) asked(spent int) string {
	return bs.reason(spent) + ": " + bs.keeperAsked() + "; if it cannot, " + personDoes(bs.Tier == record.TierXLarge, bs.Normal*backstopXLarge)
}

// keeperAsked is what the line says of an issue at its backstop the
// product owner is asked on: to split it, a part never split again, or,
// with no tier yet, to grant it `large`, which doubles its backstop.
func (bs backstop) keeperAsked() string {
	who := "the " + roleSaid(record.Keeper) + " is asked at once to "
	grant := fmt.Sprintf("grant it `%s`, which doubles its backstop to %s", record.LabelSizeLarge, tokens.Tokens(bs.Tokens*record.TierFactor(record.TierLarge)))
	switch {
	case bs.Tier != "":
		return who + "split it into new issues, each with its own backstop"
	case bs.Part:
		return who + grant + " (a part of a split is never split again)"
	}
	return who + "split it or " + grant + "; each new issue has its own backstop"
}

// keeperFirst says whether the product owner is asked on the size of
// issue is at its backstop, its record sized (the states it was asked on
// its size from): never asked on its size, so once an issue (#2383),
// below the top tier (a person's), something open to it — a split, or a
// grant with no tier yet, so a part with a tier waits for a person —
// and where the product owner reads blocked issues.
func keeperFirst(cfg *routing.Config, is forge.Issue, sized []string) bool {
	tier := record.SizeTier(is.Labels)
	if cfg == nil || tier == record.TierXLarge || len(sized) > 0 || (tier != "" && record.PartOf(is.Body) > 0) {
		return false
	}
	ok, _ := revisits(cfg)
	return ok
}

// sizeAt makes r, a record blocking an issue at its backstop, the size
// question to the product owner, asked from state from on role's run.
func sizeAt(r Record, from, role string) Record {
	if !slices.Contains(r.Sized, from) {
		r.Sized = append(slices.Clone(r.Sized), from)
	}
	r.SizeOf = cmp.Or(role, record.Keeper)
	return r
}

// personDoes is what a person does on an issue at its backstop: at the
// top tier, splits it or finishes it; below, gives it `x-large`, which
// lifts the backstop to lifted, or splits it.
func personDoes(top bool, lifted int) string {
	if top {
		return "a person splits it into new issues, each with its own backstop, or finishes it by hand"
	}
	return fmt.Sprintf("a person gives it `%s`, which lifts the backstop to %s, and moves it back by its label; or splits it into new issues, each with its own backstop",
		record.LabelSizeXLarge, tokens.Tokens(lifted))
}

// backstopped is st, the step due on issue is, unless its runs reached
// the issue's backstop: then no step, and what the line writes instead —
// the issue blocked for the product owner, asked on its size
// (keeperFirst), else for a person; one blocked already, the product
// owner woken on it only to answer the size question its backstop asked,
// its record kept. st keeps how to read the backstop for the check after
// its run (passed): an issue with nothing spent reads nothing more
// before it.
func backstopped(res *Result, cfg *routing.Config, b forge.Backlog, is forge.Issue, open *[]forge.Issue, t *tally, st *stateStep) (*stateStep, *StateWrite, error) {
	var read *backstop
	st.backstop = func() (backstop, error) {
		if read != nil {
			return *read, nil
		}
		if *open == nil {
			issues, err := b.Issues()
			if err != nil {
				return backstop{}, err
			}
			*open = issues
		}
		if !t.effort {
			// The issues' effort, read as the product owner reads it: a
			// scheme that does not read is said, the seed not doubled.
			t.effort = true
			if note := effortScheme(t.repo, b, *open); note != nil {
				res.Findings = append(res.Findings, *note)
			}
		}
		bs := backstopOf(b, *open, is)
		read = &bs
		return bs, nil
	}
	spent := st.write.Record.Fresh()
	if spent == 0 {
		return st, nil, nil
	}
	bs, err := st.backstop()
	if err != nil {
		return nil, nil, err
	}
	if bs.Tokens == 0 || spent < bs.Tokens {
		return st, nil, nil
	}
	where, why, said := fmt.Sprintf("#%d", is.ID), bs.reason(spent), bs.said(spent)
	if st.write.Record.State == BlockedState {
		if st.rec.SizeOf != "" && st.rec.Backstop > 0 {
			// The size question its backstop asked (#2383): the product
			// owner answers it, a split or a person's.
			return st, nil, nil
		}
		from := st.write.Record.From
		if st.write.Record.Backstop == 0 && st.rec.SizeOf == "" && keeperFirst(cfg, is, st.write.Record.Sized) {
			// Blocked for another reason, at its backstop now: the
			// product owner is asked to split it, at the line's next run.
			said = bs.asked(spent)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-crossed", Level: "warn", Where: where, Message: said + ": kept " + BlockedState})
			rec := sizeAt(st.write.Record, from, roleOf(cfg, from))
			rec.Backstop, rec.Why = bs.Tokens, why
			return nil, &StateWrite{Issue: is.ID, Record: rec, Seen: said}, nil
		}
		// Blocked already: the product owner is not woken on it, no
		// delay answers for the person (ADR-0064, §5). Said, with no
		// write: a quiet line stays quiet. Its record is written once,
		// when it does not say its backstop yet, or holds a size
		// question for the product owner.
		said = "blocked, past its backstop: it waits for a person, the " + roleSaid(record.Keeper) + " not woken; " + said
		res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-waits", Level: "info", Where: where, Message: said})
		if st.rec.SizeOf == "" && st.write.Record.Backstop == bs.Tokens {
			return nil, nil, nil
		}
		rec := st.write.Record
		rec.SizeOf, rec.Backstop, rec.Why = "", bs.Tokens, why
		return nil, &StateWrite{Issue: is.ID, Record: rec, Seen: said}, nil
	}
	comments, err := b.Comments(forge.Target{Kind: "issue", ID: is.ID})
	if err != nil {
		return nil, nil, err
	}
	ask := keeperFirst(cfg, is, st.write.Record.Sized)
	if ask {
		said = bs.asked(spent)
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-crossed", Level: "warn", Where: where, Message: said + ": moved to " + BlockedState})
	rec := blocking(st.write.Record, st.from.Name, why, comments, clock())
	rec.Backstop = bs.Tokens
	if ask {
		rec = sizeAt(rec, st.from.Name, st.role)
	}
	return nil, &StateWrite{Issue: is.ID, Record: rec, Blocked: said}, nil
}

// roleOf is the role state name wakes, "" for none or one not read.
func roleOf(cfg *routing.Config, name string) string {
	if s, ok := cfg.State(name); ok {
		return s.Role
	}
	return ""
}

// passed blocks st's issue when its run took it to its backstop
// (backstopped kept it), for the product owner on its size (keeperFirst),
// else for a person: over whatever its run's outcome asked, a crossing's
// size question too, and wherever its role moved it on
// the line — a state that wakes no role, as the developer's pull request
// waiting, would leave it there unsaid. Its role's work is kept: a pull
// request it opened stays open. A closed issue is left closed.
func passed(res *Result, f forge.Forge, cfg *routing.Config, st *stateStep) {
	spent := st.write.Record.Fresh()
	if st.backstop == nil || spent == 0 {
		return
	}
	if st.rec.SizeOf != "" && st.rec.Backstop > 0 {
		return // the product owner answering the size question its backstop asked: its answer stands
	}
	bs, err := st.backstop()
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-unread", Level: "warn", Where: fmt.Sprintf("#%d", st.write.Issue),
			Message: "its backstop was not read after its run: its next step's check reads it again, " + forge.Said(err)})
		return
	}
	if bs.Tokens == 0 || spent < bs.Tokens {
		return
	}
	is, err := f.Issue(st.write.Issue)
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-unread", Level: "warn", Where: fmt.Sprintf("#%d", st.write.Issue),
			Message: "its state was not read after its run took it to its backstop: its next step's check blocks it, " + forge.Said(err)})
		return
	}
	if _, ok := cfg.StateOf(is.Labels); !ok || is.Closed {
		return // closed, or taken off the line: no step runs on it
	}
	var comments []string
	if b, ok := f.(forge.Backlog); ok {
		comments, _ = b.Comments(forge.Target{Kind: "issue", ID: st.write.Issue})
	}
	from := cmp.Or(st.from.Name, st.write.Record.From)
	sized := st.write.Record.Sized
	if n := len(sized); st.write.Record.SizeOf != "" && n > 0 && sized[n-1] == from && !slices.Contains(st.rec.Sized, from) {
		sized = sized[:n-1] // a crossing's question in this step gives way to the backstop's
	}
	said, ask := bs.said(spent), keeperFirst(cfg, *is, sized)
	if ask {
		said = bs.asked(spent)
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-crossed", Level: "warn", Where: fmt.Sprintf("#%d", st.write.Issue),
		Message: said + ": moved to " + BlockedState})
	st.write.Record = blocking(st.write.Record, from, bs.reason(spent), comments, clock())
	st.write.Record.SizeOf, st.write.Record.Backstop = "", bs.Tokens
	if ask {
		st.write.Record = sizeAt(st.write.Record, from, st.role)
	}
	st.write.Blocked, st.write.Failed = said, false
}

// issueBackstop reads issue id's record, its comments and its backstop,
// as a step reads them, for a run outside the line's steps: a review
// round on its pull request. spent: its runs' fresh tokens so far.
func issueBackstop(f forge.Forge, b forge.Backlog, repo string, id int) (is *forge.Issue, rec Record, comments []string, bs backstop, spent int, err error) {
	if is, err = f.Issue(id); err != nil {
		return nil, Record{}, nil, backstop{}, 0, err
	}
	if comments, err = b.Comments(forge.Target{Kind: "issue", ID: id}); err != nil {
		return nil, Record{}, nil, backstop{}, 0, err
	}
	rec, _ = recordIn(comments)
	if spent = rec.Fresh(); spent == 0 {
		return is, rec, comments, backstop{}, 0, nil
	}
	open, err := b.Issues()
	if err != nil {
		return nil, Record{}, nil, backstop{}, 0, err
	}
	effortScheme(repo, b, open) // a scheme not read leaves the seed undoubled, said by the line's own steps
	return is, rec, comments, backstopOf(b, open, *is), spent, nil
}

// BackstopSaid says why issue id's runs reached its backstop, and what
// a person does about it if the product owner, asked first, can neither
// split it nor grant it a tier; "" when they did not, or when f lists no
// comments. The developer's review round reads it (contract.Backstop).
func BackstopSaid(f forge.Forge, repo string, id int) (string, error) {
	b, ok := f.(forge.Backlog)
	if !ok {
		return "", nil
	}
	_, _, _, bs, spent, err := issueBackstop(f, b, repo, id)
	if err != nil || bs.Tokens == 0 || spent < bs.Tokens {
		return "", err
	}
	return bs.reason(spent) + ": " + bs.keeperAsked() + ", once, when it reads blocked issues; else, or if it cannot, " +
		personDoes(bs.Tier == record.TierXLarge, bs.Normal*backstopXLarge), nil
}

// SpentSaid says what issue is spent so far, its record read from
// comments, against its normal (IssueNormal, its tier in) and its
// backstop: the facts the product owner asked on its size judges on
// (#1193, round 6's RC3), never "too big" alone. The product owner reads
// it through contract.SpentSaid.
func SpentSaid(b forge.Backlog, open []forge.Issue, is forge.Issue, comments []string) string {
	rec, _ := recordIn(comments)
	n, measured := IssueNormal(b, open, is)
	from := "the seed, until about 10 issues of its kind are done here"
	if measured {
		from = "this project's own, its 85th percentile"
	}
	if tier := record.SizeTier(is.Labels); tier != "" {
		from += fmt.Sprintf(", ×%d its tier `%s`", record.TierFactor(tier), record.TierLabel(tier))
	}
	return fmt.Sprintf("%s fresh tokens, all runs, against its normal of %s an issue of its kind (%s), and its backstop of %s, where its runs stop: the product owner is asked on its size once, then a person",
		tokens.Tokens(rec.Fresh()), tokens.Tokens(n), from, tokens.Tokens(backstopOf(b, open, is).Tokens))
}

// BackstopAsked says whether the line blocked the issue whose comments
// are comments at its backstop: the product owner, asked on its size, is
// asked to split it (#2383) or, with no tier yet, to grant it `large`
// (#2947), never to narrow it, which lifts nothing. It reads it through
// contract.BackstopAsked.
func BackstopAsked(comments []string) bool {
	rec, _ := recordIn(comments)
	return rec.State == BlockedState && rec.Backstop > 0
}

// roundStopped says whether the review round due on mr is stopped, its
// issue's runs at their backstop (ADR-0064, §5, the panel of
// 2026-11-08): said on the pull request, kept open, and the write that
// blocks its issue, for the product owner on its size (keeperFirst), else
// for a person; nil when the line blocked it at its backstop already.
// One not read is said, and runs: the round's own check reads it again.
func roundStopped(res *Result, f forge.Forge, cfg *routing.Config, repo string, mr forge.MergeRequest) (bool, *StateWrite) {
	id := devmark.BranchIssue(mr.Branch)
	b, ok := f.(forge.Backlog)
	if id == 0 || !ok {
		return false, nil
	}
	where := fmt.Sprintf("merge request %d", mr.ID)
	is, rec, comments, bs, spent, err := issueBackstop(f, b, repo, id)
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-unread", Level: "warn", Where: where,
			Message: fmt.Sprintf("#%d's backstop was not read: its round's own check reads it again, %s", id, forge.Said(err))})
		return false, nil
	}
	if bs.Tokens == 0 || spent < bs.Tokens {
		return false, nil
	}
	if rec.State == BlockedState && rec.Backstop == bs.Tokens {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-crossed", Level: "warn", Where: where,
			Message: fmt.Sprintf("%s: no review round runs; #%d moved to %s, this pull request kept open", bs.said(spent), id, BlockedState)})
		return true, nil
	}
	from := rec.State
	if s, ok := cfg.StateOf(is.Labels); ok {
		from = s.Name
	}
	said, ask := bs.said(spent), keeperFirst(cfg, *is, rec.Sized)
	if ask {
		said = bs.asked(spent)
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "backstop-crossed", Level: "warn", Where: where,
		Message: fmt.Sprintf("%s: no review round runs; #%d moved to %s, this pull request kept open", said, id, BlockedState)})
	r := blocking(rec, from, bs.reason(spent), comments, clock())
	r.Backstop = bs.Tokens
	if ask {
		r = sizeAt(r, from, developerRole)
	}
	return true, &StateWrite{Issue: id, Record: r, Blocked: said}
}

// backstopNext is what comes next on an issue blocked at its backstop,
// as the line's comment says it: the product owner asked to split it or,
// with no tier yet, to grant it `large`, else what a person does — the
// product owner having found neither, or never asked. The tier is read
// from the block's reason, the `x-large` figure counted from the base
// normal.
func backstopNext(r Record) string {
	tier := ""
	switch {
	case strings.Contains(r.Why, "at the top size tier"):
		tier = record.TierXLarge
	case strings.Contains(r.Why, largeTier):
		tier = record.TierLarge
	}
	person := personDoes(tier == record.TierXLarge, r.Backstop/(backstopTimes*record.TierFactor(tier))*backstopXLarge)
	switch {
	case r.SizeOf != "":
		grant := ""
		if tier == "" {
			grant = fmt.Sprintf(", or, its need atomic, to grant it `%s`, which doubles its backstop", record.LabelSizeLarge)
		}
		return "the line asks the " + roleSaid(record.Keeper) + " at once to split it into new issues, each with its own backstop, each part's runs counted on its own" + grant + "; if it cannot, it waits for a person: " + person + "; a person may move it back by its label at any time"
	case len(r.Sized) > 0:
		return person + "; the " + roleSaid(record.Keeper) + " was asked on its size already, and no delay answers for a person"
	}
	return person + "; no product owner reads it again, and no delay answers for a person"
}
