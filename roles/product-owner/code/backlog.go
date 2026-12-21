package productowner

// How the role applies its acts on the backlog, through the run that
// applies them (contract.Applying; docs/adr/0018-the-product-owner.md and after):
// an issue announced obsolete or kept open, an issue opened through the one
// way, an order, a rename, a split, a link set or taken off, a refine; the
// run's plan of those acts, and what it leaves on each issue.

import (
	"errors"
	"fmt"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/roles/product-owner/code/acts"
	"go.yaml.in/yaml/v3"
)

// announce tells an issue it looks obsolete (docs/adr/0024-obsolete-is-announced-then-closed-on-silence-and-a-second-judge.md): the label first —
// a comment without it reads as kept open, never the other way round —,
// then the comment to its reporter, with the block read back at the next
// runs.
func (a *acting) announce(c record.Proposal) error {
	b := a.forge.(forge.Backlog)
	is, err := a.forge.Issue(c.Issue)
	if err != nil {
		return err
	}
	head, err := a.run.Head()
	if err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	if err := b.EnsureLabel(acts.LabelObsolete, "cfd3d7", "Announced obsolete: closed after a delay unless someone writes or takes this label off"); err != nil {
		return err
	}
	if err := a.forge.Label(t, []string{acts.LabelObsolete}, nil); err != nil {
		return err
	}
	days := acts.Settings(a.settings)["close-obsolete"].Delay()
	ann := acts.Announcement{Quote: *c.Quote, Why: c.Why, Commit: head,
		Announced: clock.Now().Format("2006-01-02"), By: a.model}
	return a.forge.Comment(t, record.Inert(acts.AnnouncementComment(is.Author, c, a.role, ann, days)), acts.AnnounceMarker(a.role))
}

// keepOpen settles an issue's announcement as obsolete: kept open, its
// label taken off, its evidence recorded in the state so it is not
// announced again for it, and the issue told why when no person kept it.
func keepOpen(f forge.Forge, role string, c record.Proposal) error {
	b := f.(forge.Backlog)
	t := forge.Target{Kind: "issue", ID: c.Issue}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	key := acts.ObsoleteKey(*c.Quote)
	if !slices.Contains(st.Kept, key) {
		st.Kept = append(st.Kept, key)
	}
	if err := f.Label(t, nil, []string{acts.LabelObsolete}); err != nil {
		return err
	}
	if err := f.Sticky(t, record.FormatState(*st), record.StateMarker(role), false); err != nil {
		return err
	}
	if !c.Say {
		return nil
	}
	return f.Comment(t, record.Inert(acts.KeptComment(c.Why)), acts.KeptMarker(role))
}

// where is where the project keeps each axis, detected once, at the first
// act that writes one, as the plan was decided (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
func (a *acting) where() (scale.Scheme, error) {
	if a.scheme != nil {
		return *a.scheme, nil
	}
	cfg, err := acts.ReadConfig(a.settings)
	if err != nil {
		return scale.Before, err
	}
	s := scale.Before
	if cfg.Detects() {
		b := a.forge.(forge.Backlog)
		open, err := b.Issues()
		if err != nil {
			return s, err
		}
		if s, _, err = record.Where(b, cfg, open); err != nil {
			return s, err
		}
	}
	a.scheme = &s
	return s, nil
}

// level sets an issue's priority (order) or effort (effort) where the
// project keeps it, one label of the family, its others taken off, and
// records it in the issue's state (docs/spec/backlog-acts/order.md):
// workline's own label created when missing, the forge's words all at
// once and ranked, a project's labels used as they are. Read again
// first: a value changed since the plan, or no longer placeable, gets
// nothing written, said (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
func (a *acting) level(c record.Proposal) error {
	where, err := a.where()
	if err != nil {
		return err
	}
	src, l := where.Priority, c.Priority
	if c.Do == "effort" {
		src, l = where.Effort, c.Effort
	}
	f := a.forge
	b := f.(forge.Backlog)
	is, err := f.Issue(c.Issue)
	if err != nil {
		return err
	}
	axis := src.Family.Scale.Axis
	rule, why := acts.Placeable(src, *is, l)
	if now := src.Read(record.On(*is)); rule == "" && (len(now) != 0 || c.Had != 0) && (len(now) != 1 || now[0] != c.Had) {
		rule, why = axis+"-changed", fmt.Sprintf("its %s changed since the run read it: a person's, kept", axis)
	}
	if rule != "" {
		a.run.Find(verdict.Finding{Rule: rule, Level: "warn", Where: fmt.Sprintf("#%d", c.Issue),
			Message: why + " (found when applying)"})
		return nil
	}
	label, _ := src.Family.Label(l)
	t := forge.Target{Kind: "issue", ID: c.Issue}
	switch {
	case src.Weight:
		// GitLab's weight: 1, 3 or 5, read back (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
		if err := forge.SetWeight(f, c.Issue, scale.WeightOf(l)); err != nil {
			return err
		}
	case src.InField():
		// The forge's own field, by the option's name (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
		if err := forge.SetField(f, c.Issue, forge.Field{ID: src.Field.ID, Name: src.Field.Name}, label.Name); err != nil {
			return err
		}
	default:
		create := []scale.Label{label}
		if src.Words {
			create = src.Family.Labels
		}
		for _, x := range create {
			if x.Color == "" || a.ensured[x.Name] {
				continue
			}
			if err := forge.EnsureRankedLabel(b, x.Name, x.Color, x.Describe(strings.ReplaceAll(a.role, "-", " ")), x.Rank); err != nil {
				return err
			}
			if a.ensured == nil {
				a.ensured = map[string]bool{}
			}
			a.ensured[x.Name] = true
		}
		if err := f.Label(t, []string{label.Name}, src.Family.Others(l)); err != nil {
			return err
		}
	}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	if src.Hidden() {
		l = acts.HiddenLevel // set by the role, its value never shown on a public issue
	}
	if c.Do == "effort" {
		st.Effort = l
	} else {
		st.Priority = l
	}
	return f.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// kind sets an issue's kind label and records it in its state (docs/adr/0039-issue-sections-are-read-by-meaning-the-kind-is-the-forges.md
// (c)): read again first, a kind label put or taken off since is a
// person's, kept, said; only the role's own label is swapped, once.
func (a *acting) kind(c record.Proposal) error {
	f := a.forge
	is, err := f.Issue(c.Issue)
	if err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	comments, err := f.(forge.Backlog).Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	var guess []string // the role's own label, corrected by a full read
	if _, l := record.KindOf(is.Labels); strings.EqualFold(l, c.KindLabel) {
		return nil // labelled so already: nothing to swap
	} else if !strings.EqualFold(l, st.Kind) {
		a.run.Find(verdict.Finding{Rule: "kind-kept", Level: "warn", Where: fmt.Sprintf("#%d", c.Issue),
			Message: fmt.Sprintf("its kind label (`%s`) changed since the run read it: a person's, kept (found when applying)", l)})
		return nil
	} else if l != "" {
		guess = []string{l}
	}
	if err := f.Label(t, []string{c.KindLabel}, guess); err != nil {
		return err
	}
	st.Kind = c.KindLabel
	if guess != nil {
		st.Kind += ", corrected" // once: never swapped again
	}
	return f.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// fullRead marks an issue its light read found asking more than a kind:
// its state loses `judged`, so a later run reads it in full.
// One with no state is read in full anyway.
func (a *acting) fullRead(id int) error {
	t := forge.Target{Kind: "issue", ID: id}
	comments, err := a.forge.(forge.Backlog).Comments(t)
	if err != nil {
		return err
	}
	st, found, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", id, err)
	}
	if !found || st.Judged == "" {
		return nil
	}
	st.Judged = ""
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// size grants an issue a size tier and records it in its state
// (docs/adr/0064-size-is-a-target-not-a-wall.md, §3): read again first, a tier put since is a person's,
// kept, said; the label created where the project has none.
func (a *acting) size(c record.Proposal) error {
	f := a.forge
	is, err := f.Issue(c.Issue)
	if err != nil {
		return err
	}
	if tier := record.SizeTier(is.Labels); tier != "" {
		a.run.Find(verdict.Finding{Rule: "size-kept", Level: "warn", Where: fmt.Sprintf("#%d", c.Issue),
			Message: fmt.Sprintf("its label `%s` says its tier since the run read it: a person's, kept (found when applying)", record.TierLabel(tier))})
		return nil
	}
	b := f.(forge.Backlog)
	if err := record.EnsureTierLabel(b, c.Tier); err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	if err := f.Label(t, []string{record.TierLabel(c.Tier)}, nil); err != nil {
		return err
	}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	st.Size = c.Tier
	return f.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// rename sets an issue's title and records it in its state: a title other
// than the one recorded is a person's (docs/adr/0022-a-split-keeps-the-need-a-rename-keeps-a-persons-title.md).
func rename(f forge.Forge, role string, c record.Proposal) error {
	b := f.(forge.Backlog)
	title := strings.TrimSpace(c.Title)
	if err := b.SetTitle(c.Issue, title); err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	st.Title = title
	return f.Sticky(t, record.FormatState(*st), record.StateMarker(role), false)
}

// assignPerson assigns a `For a person: …` issue, a split's part or an
// issue retitled so (#2186), to whom forge.Whom names for the project's
// settings: the first owner CODEOWNERS gives for `.workline/`; nobody
// when it names none. Any other title is left unassigned, and no label is
// added: its title is how a person finds it.
func (a *acting) assignPerson(id int, title string) error {
	if !acts.ForAPerson(title) {
		return nil
	}
	return forge.Assign(a.forge, id, forge.Whom(a.forge, a.repo, 0))
}

// split opens a need's children through the one way, each with its four
// sections, links them to it — a sub-issue where the forge has them, a task
// list in its body elsewhere — and records them in its state, last: a run
// stopped half-way, resumed, finds the children it opened (docs/adr/0022-a-split-keeps-the-need-a-rename-keeps-a-persons-title.md).
func (a *acting) split(c record.Proposal) error {
	b := a.forge.(forge.Backlog)
	o, err := a.openings()
	if err != nil {
		return err
	}
	head, err := a.run.Head()
	if err != nil {
		return err
	}
	if err := b.EnsureLabel(record.AcceptedLabel(a.forge), "0e8a16", record.AcceptedSays); err != nil {
		return err
	}
	var ids, listed []int
	closed := map[int]bool{} // children closed already: left as they are
	for _, ch := range c.Into {
		body, wrote := acts.ChildBody(c.Issue, ch, a.role)
		outcome, id, err := o.Open(record.Opening{Role: a.role, Key: acts.SplitKey(c.Issue, ch.Title), Title: strings.TrimSpace(ch.Title),
			Body: body, From: fmt.Sprintf(" from #%d", c.Issue), Sources: ch.Sources, Commit: head, Wrote: wrote})
		if err != nil {
			return err
		}
		if outcome == record.Settled {
			a.run.Find(verdict.Finding{Rule: "issue-closed", Level: "warn", Where: fmt.Sprintf("#%d", id),
				Message: fmt.Sprintf("%q, a part of #%d: #%d, closed, holds it; not opened again", ch.Title, c.Issue, id)})
			ids = append(ids, id) // still one of its children: the issue is not split again
			closed[id] = true
			continue
		}
		ids = append(ids, id)
		t := forge.Target{Kind: "issue", ID: id}
		if err := a.forge.Label(t, []string{record.LabelToRefine, record.LabelDraft}, nil); err != nil {
			return err
		}
		if outcome == record.Opened {
			// Opened now, never on a run resumed: a person who assigned
			// it since keeps their choice.
			if err := a.assignPerson(id, ch.Title); err != nil {
				return err
			}
		}
		native, err := b.AddSubIssue(c.Issue, id)
		if err != nil {
			return err
		}
		if !native {
			listed = append(listed, id)
		}
	}
	// What a child waits on among its siblings (docs/adr/0028-an-issue-names-what-it-waits-on.md): opened, never
	// read yet, so its state's digest is left; the parent's state keeps
	// them, the role's own links.
	after := map[int][]int{}
	for i, ch := range c.Into {
		var blockers []int
		for _, k := range ch.After {
			blockers = append(blockers, ids[k-1])
		}
		if len(blockers) > 0 && !closed[ids[i]] {
			if err := a.depend(ids[i], blockers, false); err != nil {
				return err
			}
			after[ids[i]] = blockers
		}
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	read, body := "", ""
	if len(listed) > 0 {
		is, err := a.forge.Issue(c.Issue)
		if err != nil {
			return err
		}
		read = is.Body
		if body = acts.ListChildren(is.Body, listed); body != is.Body {
			if err := b.SetBody(c.Issue, body); err != nil {
				return err
			}
		}
	}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	st.Split = ids
	st.Persons = nil
	for i, ch := range c.Into {
		if acts.ForAPerson(ch.Title) && !closed[ids[i]] {
			st.Persons = append(st.Persons, ids[i])
		}
	}
	if len(after) > 0 {
		st.After = after
	}
	if body != "" {
		st.Written(read, body) // the engine's own change: not read again for it
	}
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// undepend takes off links the role set (docs/adr/0028-an-issue-names-what-it-waits-on.md): those the check found
// in the forge's own relation, and the rest from the engine's line in the
// body, whose new digest the issue's state gets.
func (a *acting) undepend(c record.Proposal) error {
	b := a.forge.(forge.Backlog)
	for _, bl := range c.Native {
		if err := b.RemoveBlocker(c.Issue, bl); err != nil {
			return err
		}
	}
	is, err := a.forge.Issue(c.Issue)
	if err != nil {
		return err
	}
	body := acts.WithoutBlockers(is.Body, c.BlockedBy)
	if body == is.Body {
		return nil
	}
	if err := b.SetBody(c.Issue, body); err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, found, err := record.ReadState(comments, a.role)
	if err != nil || !found {
		return err // no state yet: the body is read as it is at its first
	}
	st.Written(is.Body, body)
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// depend records what an issue waits on (docs/adr/0028-an-issue-names-what-it-waits-on.md): the forge's own
// relation where it has one, else the engine's line in its body, rewritten
// with them; with digest, the issue's state gets the body's digest, so the
// engine's own change is not read as a person's.
func (a *acting) depend(id int, blockers []int, digest bool) error {
	b := a.forge.(forge.Backlog)
	var inBody []int
	for _, bl := range blockers {
		native, err := b.AddBlocker(id, bl)
		if err != nil {
			return err
		}
		if !native {
			inBody = append(inBody, bl)
		}
	}
	if len(inBody) == 0 {
		return nil
	}
	is, err := a.forge.Issue(id)
	if err != nil {
		return err
	}
	body := acts.WithBlockers(is.Body, inBody)
	if body == is.Body {
		return nil
	}
	if err := b.SetBody(id, body); err != nil || !digest {
		return err
	}
	t := forge.Target{Kind: "issue", ID: id}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", id, err)
	}
	st.Written(is.Body, body)
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// assume writes an assumption under the issue's Assumptions, or marks
// those a person answered after (docs/adr/0060-the-person-is-on-the-loop.md); the issue's state keeps the
// question it was taken on, and the body the engine left.
func (a *acting) assume(c record.Proposal) error {
	b := a.forge.(forge.Backlog)
	is, err := a.forge.Issue(c.Issue)
	if err != nil {
		return err
	}
	body := is.Body
	if c.Answered != "" {
		body = acts.WithAnswered(body, c.Answered, clock.Now().UTC().Format("2006-01-02"))
	} else if c.Written != "" {
		body = acts.WithAssumption(body, c.Written)
	}
	if body != is.Body {
		if err := b.SetBody(c.Issue, body); err != nil {
			return err
		}
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	if c.Answered == "" {
		st.Assumed, st.AssumedAt = max(st.Assumed, c.Round), clock.Now().UTC().Format(time.RFC3339)
	}
	st.Written(is.Body, body)
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// refining applies a refine, a ready or an ask, against the issue as it is
// now (docs/spec/backlog-acts.md, "Refining to ready").
func (a *acting) refining(c record.Proposal) error {
	f, role := a.forge, a.role
	b := f.(forge.Backlog)
	is, err := f.Issue(c.Issue)
	if err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	switch c.Do {
	case "ask":
		return f.Comment(t, record.Inert(acts.Ask(is.Author, c.Questions, c.Round)), record.AskMarker(role, c.Round))
	case "refine":
		if !c.ToReporter {
			break
		}
		// An outsider's issue: the text proposed to its reporter, nothing
		// written in the body until they or a person of the project agree.
		if err := b.EnsureLabel(record.AcceptedLabel(f), "0e8a16", record.AcceptedSays); err != nil {
			return err
		}
		if err := f.Label(t, []string{record.LabelToRefine}, nil); err != nil {
			return err
		}
		return f.Comment(t, record.Inert(acts.ProposalComment(is.Author, c, role)), record.ProposalMarker(role, c.Round))
	case "ready":
		accepted := record.Accepted(*is)
		comments, err := b.Comments(t)
		if err != nil {
			return err
		}
		st, _, _ := record.ReadState(comments, role) // its drafts told from a person's edit
		assumed := len(c.Assumed) > 0 && !accepted   // its drafts taken as assumptions past the delay (docs/adr/0060-the-person-is-on-the-loop.md)
		if missing := record.NotReady(*is, st, accepted || assumed); len(missing) > 0 {
			return nil // changed since the plan: it stays to refine
		}
		a.run.FeatureMilestone(*is)
		if assumed {
			body := acts.WithAssumption(acts.StripDrafts(is.Body), c.Written)
			if err := b.SetBody(c.Issue, body); err != nil {
				return err
			}
			read := is.Body
			is.Body = body
			st.AssumedAt = clock.Now().UTC().Format(time.RFC3339)
			st.Written(read, body)
			if err := f.Sticky(t, record.FormatState(*st), record.StateMarker(role), false); err != nil {
				return err
			}
		}
		if c.Proof == nil && record.Readied(*is) {
			// Ready already, kept: it goes to its tests only when it waits
			// for them, no Draft nor proof kind of its own (#788); its
			// labels left as they are otherwise.
			if slices.Contains(is.Labels, record.LabelNeedsTests) || !toTestsFirst(a.repo) {
				return nil
			}
			drafts, err := f.OpenMergeRequests(testmark.TestsBranch)
			if err != nil {
				return err
			}
			if !testmark.Untested(*is, comments, drafts) {
				return nil
			}
		}
		if strings.Contains(is.Body, record.DraftMarker) {
			// The drafts are the person's, accepted or edited: their marks go.
			body := acts.StripDrafts(is.Body)
			if err := b.SetBody(c.Issue, body); err != nil {
				return err
			}
			if err := keepBody(f, role, t, is.Body, body, nil, nil); err != nil {
				return err
			}
		}
		if c.Proof != nil {
			// A kind picked where the tester found no test possible: kept
			// in its state for the developer, while the tester's word is
			// the one it answers (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, decision 4).
			if err := a.recordProof(t, c.Proof); err != nil {
				return err
			}
		}
		if c.Retest && c.Retested != "" {
			// Sent back to its tests unchanged, the tester's reason its
			// own: kept in its state, the tester tries again once (#1053).
			if err := a.recordRetest(t, c.Retested); err != nil {
				return err
			}
		}
		if c.TooBig && !st.SplitTests {
			// A bug predicted past its normal (#1212): its tests first,
			// then the line asks its split, before the developer.
			st.SplitTests = true
			if err := f.Sticky(t, record.FormatState(*st), record.StateMarker(role), false); err != nil {
				return err
			}
		}
		add, remove := []string{record.LabelReady}, acts.ReadyRemoves(*is)
		// Where the project routes the tester, an issue goes to its
		// tests first: the tester's result makes it
		// ready (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, decision 3); with a kind picked, to ready.
		if c.Proof == nil && toTestsFirst(a.repo) {
			add = []string{record.LabelNeedsTests}
			remove = append(remove, record.LabelReady)
		}
		return f.Label(t, add, remove)
	}
	body, added, _ := acts.Refine(is.Body, c, role)
	if len(added) > 0 {
		if err := b.SetBody(c.Issue, body); err != nil {
			return err
		}
	}
	labels := []string{record.LabelToRefine}
	if slices.ContainsFunc(is.Labels, func(l string) bool {
		return l == record.LabelBlocked || l == record.LabelReady || l == record.LabelNeedsTests || l == record.LabelDoing
	}) {
		// Blocked, read again (revisit.go), or already past refine (ready,
		// needs-tests, developing): a refine writes its body and moves
		// nothing; an `unblock` or `unready` does, one state label at a
		// time (#1126, #1747).
		labels = nil
	}
	if slices.ContainsFunc(added, record.Drafted) {
		labels = append(labels, record.LabelDraft)
		// The label a person accepts the drafts with, there to be picked
		// from the forge's list.
		if err := b.EnsureLabel(record.AcceptedLabel(f), "0e8a16", record.AcceptedSays); err != nil {
			return err
		}
	}
	if len(labels) > 0 {
		if err := f.Label(t, labels, nil); err != nil {
			return err
		}
	}
	return keepBody(f, role, t, is.Body, body, c.Sources, added)
}

// recordProof keeps in an issue's state the proof kind a ready picked,
// read again from the forge: nothing kept when the tester's word changed
// since the plan read it.
func (a *acting) recordProof(t forge.Target, p *record.Proof) error {
	b := a.forge.(forge.Backlog)
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	if _, digest, ok := record.NoTest(comments); !ok || digest != p.Answers {
		return fmt.Errorf("#%d: the tester's word on it changed since the plan read it: no proof kind kept", t.ID)
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	st.Proof = p
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// recordRetest keeps in an issue's state the tester's "no test possible"
// a ready sent back to its tests unchanged, read again from the forge:
// nothing kept when the tester's word changed since the plan read it.
func (a *acting) recordRetest(t forge.Target, digest string) error {
	b := a.forge.(forge.Backlog)
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	if now, ok := record.RetestKey(comments); !ok || now != digest {
		return fmt.Errorf("#%d: the tester's word on it changed since the plan read it: no retest kept", t.ID)
	}
	st, _, err := record.ReadState(comments, a.role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	st.Retest = digest
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(a.role), false)
}

// keepBody records in an issue's state the body the engine left over the
// body read, so only a person's change has it read again, the files its scope names when it
// had none, and the sections it wrote, so a text there is told from a
// person's (#128).
func keepBody(f forge.Forge, role string, t forge.Target, read, body string, sources, wrote []string) error {
	b := f.(forge.Backlog)
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, _, err := record.ReadState(comments, role)
	if err != nil {
		return fmt.Errorf("#%d: its state comment: %w", t.ID, err)
	}
	if len(st.Sources) == 0 {
		st.Sources = sources
	}
	for _, name := range wrote {
		if name == record.DescriptionName {
			continue // its text on top taken into the Need: no description left to keep
		}
		st.SetWrote(name, record.SectionDigest(body, name))
	}
	st.Written(read, body)
	return f.Sticky(t, record.FormatState(*st), record.StateMarker(role), false)
}

// toTestsFirst says whether the product owner's ready sends an issue to
// its tests (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md): the project routes the tester. A
// Validation in prose goes too: the tester names its scenarios (#855,
// #1019). A ready kept from before stays ready in prose (#788).
func toTestsFirst(repo string) bool {
	line, err := routing.Load(repo)
	return err == nil && line.Runs("tester")
}

// planned is a run's plan of its acts on the backlog, as the runner
// reads it (contract.ActsPlan), and what the run keeps from one act to
// the next.
type planned struct {
	p       *acts.Plan
	opens   *record.Openings // the run's issues opened, made on the first
	scheme  *scale.Scheme    // where the project keeps each axis, detected at the first act writing one (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md)
	ensured map[string]bool  // the labels this run made sure the project has
}

func (p *planned) Acts(i int) bool { return p.p.Acts(i) }

func (p *planned) Apply(run contract.Applying, kind string) error {
	return applying(p, run).act(kind, p.p.Decision(run.Index()))
}

func (p *planned) WriteBack(run contract.Applying) error {
	applying(p, run).recordBacklogActs(p.p)
	return report(run.Forge(), run.Role(), p.p)
}

func (p *planned) Findings() []verdict.Finding { return p.p.Findings }

// acting is an act of a run on the backlog being applied: what it reads of
// the run, read once, and what the run keeps (planned).
type acting struct {
	*planned
	run                       contract.Applying
	forge                     forge.Forge // nil when the project has no forge
	repo, runDir, role, model string
	settings                  map[string]any
	index                     int // position of the intention being applied
}

// applying is the act of intention run.Index(), on the run's plan p.
func applying(p *planned, run contract.Applying) *acting {
	return &acting{planned: p, run: run, forge: run.Forge(), repo: run.Repo(), runDir: run.RunDir(), role: run.Role(),
		model: run.Model(), settings: run.Settings(), index: run.Index()}
}

// openings is the run's one way to open an issue (record.Openings), made
// on the first one. No act opens a finding of its own (Triage): no cap.
func (a *acting) openings() (*record.Openings, error) {
	if a.opens == nil {
		o, err := record.NewOpenings(a.forge, 0)
		if err != nil {
			return nil, err
		}
		a.opens = o
	}
	return a.opens, nil
}

// recordBacklogActs sets the record of each act on an issue this run
// applied from the backlog's plan, which Persist writes in the state the
// role keeps there, its one comment: a comment of its own for each act
// would crowd the issue.
func (a *acting) recordBacklogActs(p *acts.Plan) {
	if a.forge == nil || p == nil {
		return
	}
	for _, d := range p.Decisions {
		if d.Mode != record.Act || d.Act.Issue <= 0 || d.Act.Do == "" {
			continue
		}
		if p.Records == nil {
			p.Records = map[int][]string{}
		}
		p.Records[d.Act.Issue] = append(p.Records[d.Act.Issue], a.run.Record(d.Act.Do, forge.Target{Kind: "issue", ID: d.Act.Issue}))
	}
}

// planFrom decides what becomes of the run's acts on the backlog, once: a
// resumed run reads the plan the first attempt wrote, as the forge it reads
// has changed since. Nil when the run proposes none.
func planFrom(from contract.PlanFrom) (contract.ActsPlan, error) {
	f, role, runDir := from.Forge, from.Role, from.RunDir
	closes := map[int]record.Proposal{}
	for i, in := range from.Intents {
		if !slices.Contains(acts.Kinds, in.Kind) {
			continue
		}
		var c record.Proposal
		data, _ := yaml.Marshal(in.Value)
		if err := yaml.Unmarshal(data, &c); err != nil {
			c = record.Proposal{Reason: "unreadable: " + err.Error()}
		}
		c.Do = in.Kind
		m, _ := in.Value.(map[string]any)
		c.Own = m["own"] == true
		if !c.Own {
			c.Parent = false // the engine's alone, never an agent's (docs/adr/0029-a-parent-is-accepted-by-a-person-from-what-its-parts-delivered.md)
			c.Symptom = ""
		}
		closes[i] = c
	}
	// A role keeping a backlog reads its record on every run, acts or not:
	// a closing a person undid is found at the next run, whatever it does.
	if len(closes) == 0 && !from.Keeps {
		return nil, nil
	}
	if len(closes) == 0 && f == nil {
		return nil, nil
	}
	file := filepath.Join(runDir, "out", "acts.yaml")
	if data, err := os.ReadFile(file); err == nil {
		var p acts.Plan
		return &planned{p: &p}, yaml.Unmarshal(data, &p)
	}
	if f == nil {
		return nil, fmt.Errorf("an act on an issue needs a forge; %s", forge.Missing)
	}
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil, errors.New("this forge cannot list or close issues")
	}
	// The issues pre gave the agent, read only once it answered (#427).
	var read []int
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "issues-read")); err == nil && !from.Unasked {
		for _, f := range strings.Fields(string(data)) {
			if n, err := strconv.Atoi(f); err == nil {
				read = append(read, n)
			}
		}
	}
	// The second judge's answers on the issues announced obsolete, as the
	// engine wrote them beside pre's questions (docs/adr/0024-obsolete-is-announced-then-closed-on-silence-and-a-second-judge.md).
	judged := map[int]acts.Judged{}
	answers, _ := filepath.Glob(filepath.Join(runDir, "in", "judge", acts.JudgeKeyPrefix+"*", "answer.yaml"))
	for _, file := range answers {
		id, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(filepath.Dir(file)), acts.JudgeKeyPrefix))
		if err != nil {
			continue
		}
		var j acts.Judged
		if data, err := os.ReadFile(file); err == nil && yaml.Unmarshal(data, &j) == nil {
			judged[id] = j
		}
	}
	cfg, err := acts.ReadConfig(from.Settings)
	if err != nil {
		return nil, err
	}
	cfg.Counts = from.Counts
	// The reviewer after the role in a line: ready waits on its spec
	// review (#128).
	line, err := routing.Load(from.Repo)
	if err != nil {
		return nil, err
	}
	cfg.SpecReview = line.Follows(role, record.SpecReviewer)
	cfg.Tester = line.Runs("tester")
	if cfg.Tester && f != nil {
		// A bug goes to its tests before its split, and its parent is
		// closed alone on its reproduction test, green on the default
		// branch (#1212): the tester's Drafts listed once, at first need.
		var drafts []string
		var listed bool
		cfg.Tested = func(issue int) (bool, error) {
			if !listed {
				var err error
				if drafts, err = f.OpenMergeRequests(testmark.TestsBranch); err != nil {
					return false, err
				}
				listed = true
			}
			return slices.Contains(drafts, testmark.TestsBranch+strconv.Itoa(issue)), nil
		}
		// After the tester's run the line started on it: an older proof,
		// that run having failed, proves nothing now.
		after, _ := os.ReadFile(filepath.Join(runDir, "in", "input", record.SymptomAfterInput))
		cfg.Symptom = func(issue int) (record.Symptom, bool, error) {
			s, found, err := record.ReadSymptom(f, issue)
			return acts.SymptomSince(s, strings.TrimSpace(string(after))), found, err
		}
	}
	// What the run read — the commit, each issue's body — and the agents
	// and models it asked, kept with each act (docs/adr/0046-the-auditor-re-checks-every-roles-acts.md).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", acts.ReadFile)); err == nil {
		if err := yaml.Unmarshal(data, &cfg.Read); err != nil {
			return nil, fmt.Errorf("in/%s: %v", acts.ReadFile, err)
		}
	}
	cfg.Read.Model = strings.Join(from.Models, ", ")
	// The issues whose code pre gave the agent: an effort is estimated on
	// them only (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", acts.CodeReadFile)); err == nil && !from.Unasked {
		for _, f := range strings.Fields(string(data)) {
			if n, err := strconv.Atoi(f); err == nil {
				cfg.CodeRead = append(cfg.CodeRead, n)
			}
		}
	}
	// The files whose code it gave, by issue: sources naming only those
	// leave nothing to read again (#1089).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", acts.CodeGivenFile)); err == nil && !from.Unasked {
		cfg.CodeGiven = map[int][]string{}
		for _, line := range strings.Split(string(data), "\n") {
			if f := strings.Fields(line); len(f) > 1 {
				if n, err := strconv.Atoi(f[0]); err == nil {
					cfg.CodeGiven[n] = append(cfg.CodeGiven[n], f[1:]...)
				}
			}
		}
	}
	// The agent's notes: the reason said on an issue it left with nothing
	// (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, decision 1).
	cfg.Notes = from.Notes
	// The issues an event woke the run for (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md): their records
	// alone read and written (#804).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", acts.ScopeFile)); err == nil {
		for _, f := range strings.Fields(string(data)) {
			if n, err := strconv.Atoi(f); err == nil {
				cfg.Scope = append(cfg.Scope, n)
			}
		}
	}
	// A blocked issue the line woke the role on: the state it came from,
	// where an unblock may send it besides refine (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, amended).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "input", inputname.RevisitFromInput)); err == nil {
		cfg.RevisitFrom = strings.TrimSpace(string(data))
	}
	// The issue the event names, and whether the line asked on its size:
	// where a split may say it too big (docs/adr/0064-size-is-a-target-not-a-wall.md, §2).
	if from.Target != nil && from.Target.Kind == "issue" {
		cfg.Sized = from.Target.ID
	}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "input", inputname.SizeInput)); err == nil {
		cfg.SizeAsked = strings.TrimSpace(string(data)) != ""
	}
	// What crossed on it, a count or a clock, the line asks it to weigh.
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "input", inputname.WeighInput)); err == nil {
		cfg.WeighAsked = strings.TrimSpace(string(data)) != ""
	}
	// A run again for the code its agent said it lacked (docs/adr/0063-every-open-issue-is-due-waiting-or-done.md, §6):
	// the files it named given this time (#1146).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "input", inputname.NeedsInput)); err == nil {
		cfg.RunAgain = strings.TrimSpace(string(data)) != ""
	}
	// What open issues were built on that changed, and those read again
	// for it (docs/adr/0032-a-changed-need-flags-the-issues-built-on-it.md).
	var changes []acts.Change
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "changes.yaml")); err == nil {
		if err := yaml.Unmarshal(data, &changes); err != nil {
			return nil, fmt.Errorf("in/changes.yaml: %v", err)
		}
	}
	// A person's comments pre read as "revise", on the issues waiting on
	// them (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md).
	revise := map[int]*acts.Answer{}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "answers.yaml")); err == nil && !from.Unasked {
		if err := yaml.Unmarshal(data, &revise); err != nil {
			return nil, fmt.Errorf("in/answers.yaml: %v", err)
		}
	}
	p, err := acts.Decide(b, from.Repo, role, cfg, closes, read, judged, changes, revise)
	if err != nil {
		return nil, err
	}
	data, _ := yaml.Marshal(p)
	return &planned{p: p}, os.WriteFile(file, data, 0o644)
}

// report writes back what the run leaves on each issue: its state, its
// label workline:proposed, a person's comments read (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md).
func report(f forge.Forge, role string, p *acts.Plan) error {
	return p.Persist(f, role)
}

// verification writes the tester's test plan, in.Value's {issue, text},
// into the issue it names, and keeps the product owner's state of it.
func verification(run contract.Applying, in intent.Intention) error {
	// The tester's test plan, written in the issue it names (docs/adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md):
	// added, or its own rewritten; another's kept as it reads.
	m, _ := in.Value.(map[string]any)
	n, _ := m["issue"].(int)
	text, _ := m["text"].(string)
	if n <= 0 || strings.TrimSpace(text) == "" {
		return errors.New("a verification needs {issue, text}")
	}
	f := run.Forge()
	if f == nil {
		return fmt.Errorf("a verification needs a forge; %s", forge.Missing)
	}
	b, ok := f.(forge.Backlog)
	if !ok {
		return errors.New("a verification is written in an issue, on a forge that keeps a backlog")
	}
	is, err := f.Issue(n)
	if err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: n}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	st, found, err := record.ReadState(comments, record.Keeper)
	if err != nil {
		st = nil // one that does not read tells no Verification of its own
	}
	body, changed := acts.WithVerification(is.Body, text, st)
	if !changed {
		return nil
	}
	if err := b.SetBody(n, body); err != nil {
		return err
	}
	// The tester's test plan is no person's change: the product
	// owner, which read the body as it was, keeps it as it is now,
	// and is not woken to read it again.
	if st == nil || !found || st.Body != record.BodyDigest(is.Body) {
		return nil // none, or one that does not read: left as it is
	}
	st.Written(is.Body, body)
	return f.Sticky(t, record.FormatState(*st), record.StateMarker(record.Keeper), false)
}

// act applies an act on the backlog of kind, intention a.index, as the
// run's plan decided it: d, nil when the plan holds none.
func (a *acting) act(kind string, d *acts.Decision) error {
	switch kind {
	case "close":
		if d == nil || d.Mode != record.Act {
			return nil // proposed on the issue, or dropped with a finding
		}
		is := forge.Target{Kind: "issue", ID: d.Act.Issue}
		switch {
		case d.Act.Announce:
			return a.announce(d.Act)
		case d.Act.Announced != "":
			// Closed after its announcement (docs/adr/0024-obsolete-is-announced-then-closed-on-silence-and-a-second-judge.md): the label goes, so a
			// reopening reads as the announcement kept open.
			if err := a.forge.Comment(is, record.Inert(acts.ClosingComment(d.Act, a.role)), a.run.Marker()); err != nil {
				return err
			}
			if err := a.forge.(forge.Backlog).Close(d.Act.Issue, 0); err != nil {
				return err
			}
			return a.forge.Label(is, nil, []string{acts.LabelObsolete})
		}
		if err := a.forge.Comment(is, record.Inert(acts.Comment(d.Act, a.role)), a.run.Marker()); err != nil {
			return err
		}
		if d.Act.Reason == record.NotPlanned {
			return a.forge.(forge.Backlog).Close(d.Act.Issue, forge.NotPlanned)
		}
		return a.forge.(forge.Backlog).Close(d.Act.Issue, d.Act.DuplicateOf)
	case "keep":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return keepOpen(a.forge, a.role, d.Act)
	case "open":
		// An issue opened from a file's text, quoted as the file has it, and
		// given its state: confirmed at this commit, no sources yet.
		if d == nil || d.Mode != record.Act {
			return nil
		}
		q := *d.Act.Quote
		body, where := strings.TrimSpace(q.Text), "`"+q.Path+"`"
		if from, to, original, ok := record.Locate(a.repo, q.Path, q.Text); ok {
			body, where = strings.TrimSpace(original), fmt.Sprintf("`%s`, lines %d to %d", q.Path, from, to)
		}
		o, err := a.openings()
		if err != nil {
			return err
		}
		head, err := a.run.Head()
		if err != nil {
			return err
		}
		// Through the one way: a text closed as an issue is not opened again.
		outcome, id, err := o.Open(record.Opening{Role: a.role, Key: record.ImportKey(q), Title: d.Act.Title, Body: body, From: " from " + where, Commit: head, Quiet: true})
		if err != nil {
			return err
		}
		if outcome == record.Settled {
			a.run.Find(verdict.Finding{Rule: "issue-closed", Level: "warn", Where: fmt.Sprintf("#%d", id),
				Message: fmt.Sprintf("%q: #%d, closed, holds this text; not opened again", d.Act.Title, id)})
		}
		// The import's map reads which issue holds it from here: a forge's
		// list may not show an issue opened a moment ago.
		return acts.RecordOpening(a.runDir, a.index, outcome, id)
	case "milestone":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.forge.(forge.Backlog).SetMilestone(d.Act.Issue, strings.TrimSpace(d.Act.Milestone))
	case "order", "effort":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.level(d.Act)
	case "sources":
		// The code the issue is about, named: its state gets them, and the
		// issue is read again, with them, at the next run.
		if d == nil || d.Mode != record.Act {
			return nil
		}
		is := forge.Target{Kind: "issue", ID: d.Act.Issue}
		comments, err := a.forge.(forge.Backlog).Comments(is)
		if err != nil {
			return err
		}
		st, _, err := record.ReadState(comments, a.role)
		if err != nil {
			return fmt.Errorf("#%d: its state comment: %w", is.ID, err)
		}
		st.Sources, st.Judged = d.Act.Sources, ""
		return a.forge.Sticky(is, record.FormatState(*st), record.StateMarker(a.role), false)
	case "refine", "ready", "ask":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.refining(d.Act)
	case "kind":
		if d != nil && d.Act.Full {
			if err := a.fullRead(d.Act.Issue); err != nil {
				return err
			}
		}
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.kind(d.Act)
	case "size":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.size(d.Act)
	case "rename":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		if err := rename(a.forge, a.role, d.Act); err != nil {
			return err
		}
		return a.assignPerson(d.Act.Issue, d.Act.Title)
	case "unready":
		// Back to refine, alone or a person having accepted it (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md,
		// amended): its labels moved, a developer's claim with them (one state
		// at a time); why, and how to undo it, the role's
		// one comment on the issue says (Persist).
		if d == nil || d.Mode != record.Act {
			return nil
		}
		t := forge.Target{Kind: "issue", ID: d.Act.Issue}
		return a.forge.Label(t, []string{record.LabelToRefine}, []string{record.LabelReady, record.LabelNeedsTests, record.LabelDoing})
	case "unblock":
		// Out of Blocked, alone (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, amended): to the state it came
		// from or to refine, every other state's label off; why, and how
		// to undo it, the role's one comment says.
		if d == nil || d.Mode != record.Act {
			return nil
		}
		line, err := routing.Load(a.repo)
		if err != nil {
			return err
		}
		add, remove, err := line.Move(d.Act.To)
		if err != nil {
			return err
		}
		return a.forge.Label(forge.Target{Kind: "issue", ID: d.Act.Issue}, add, remove)
	case "blocked":
		if d == nil || d.Mode != record.Act || d.Act.Guard == "" || !d.Act.Person {
			// Kept blocked, or at the line's guard naming no person, on
			// in its state: said in the role's one comment, nothing moved.
			return nil
		}
		// Weighed at the line's guard, for a person: to Blocked, every
		// other state's label off, why in the role's one comment.
		line, err := routing.Load(a.repo)
		if err != nil {
			return err
		}
		blocked, ok := line.StateOf([]string{record.LabelBlocked})
		if !ok {
			return fmt.Errorf("routing.states holds no state labelled %s", record.LabelBlocked)
		}
		add, remove, err := line.Move(blocked.Name)
		if err != nil {
			return err
		}
		return a.forge.Label(forge.Target{Kind: "issue", ID: d.Act.Issue}, add, remove)
	case "weigh":
		return nil // the line's question answered: said in the role's one comment, the line acts on it
	case "assume":
		// A question unanswered past the delay (docs/adr/0060-the-person-is-on-the-loop.md): the assumption
		// under the issue's Assumptions, said in the role's one comment
		// (Persist); the person's sections left as they are.
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.assume(d.Act)
	case "split":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.split(d.Act)
	case "depend":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.depend(d.Act.Issue, d.Act.BlockedBy, true)
	case "undepend":
		if d == nil || d.Mode != record.Act {
			return nil
		}
		return a.undepend(d.Act)
	}
	return fmt.Errorf("not implemented yet in this engine")
}
