package runner

// How the engine applies a role's acts on the backlog (docs/adr/0018-the-product-owner.md and after):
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

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// announce tells an issue it looks obsolete (docs/adr/0024-obsolete-is-announced-then-closed-on-silence-and-a-second-judge.md): the label first —
// a comment without it reads as kept open, never the other way round —,
// then the comment to its reporter, with the block read back at the next
// runs.
func (a *applier) announce(c record.Proposal) error {
	b := a.forge.(forge.Backlog)
	is, err := a.forge.Issue(c.Issue)
	if err != nil {
		return err
	}
	head, err := Git(a.repo, nil, "rev-parse", "--short", "HEAD")
	if err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	if err := b.EnsureLabel(backlog.LabelObsolete, "cfd3d7", "Announced obsolete: closed after a delay unless someone writes or takes this label off"); err != nil {
		return err
	}
	if err := a.forge.Label(t, []string{backlog.LabelObsolete}, nil); err != nil {
		return err
	}
	days := backlog.Settings(a.settings)["close-obsolete"].Delay()
	ann := backlog.Announcement{Quote: *c.Quote, Why: c.Why, Commit: head,
		Announced: clock.Now().Format("2006-01-02"), By: a.model}
	return a.forge.Comment(t, record.Inert(backlog.AnnouncementComment(is.Author, c, a.role, ann, days)), backlog.AnnounceMarker(a.role))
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
	key := backlog.ObsoleteKey(*c.Quote)
	if !slices.Contains(st.Kept, key) {
		st.Kept = append(st.Kept, key)
	}
	if err := f.Label(t, nil, []string{backlog.LabelObsolete}); err != nil {
		return err
	}
	if err := f.Sticky(t, record.FormatState(*st), record.StateMarker(role), false); err != nil {
		return err
	}
	if !c.Say {
		return nil
	}
	return f.Comment(t, record.Inert(backlog.KeptComment(c.Why)), backlog.KeptMarker(role))
}

// openings is the run's one way to open an issue (record.Openings), made
// on the first one; the role's issues-max caps its findings opened.
func (a *applier) openings() (*record.Openings, error) {
	if a.opens == nil {
		max := 3
		switch n := a.settings["issues-max"].(type) {
		case int:
			max = n
		case float64:
			max = int(n)
		}
		o, err := record.NewOpenings(a.forge, max)
		if err != nil {
			return nil, err
		}
		a.opens = o
	}
	return a.opens, nil
}

// openIssue opens an issue a role found outside its task, once, through
// the one way every role opens one (docs/adr/0018-the-product-owner.md). Its subject is keyed by the
// engine, never by the agent: the line of code it quotes (`at`), found
// again here, or else its title.
func (a *applier) openIssue(title, body string, m map[string]any) error {
	o, err := a.openings()
	if err != nil {
		return err
	}
	head, err := Git(a.repo, nil, "rev-parse", "--short", "HEAD")
	if err != nil {
		return err
	}
	found, _ := m["found"].(string) // where the role found it, said in the line the issue ends with
	op := record.Opening{Role: a.role, Title: title, Body: body, Key: backlog.TitleKey(title), Sources: strs(m["sources"]), Commit: head, Triage: true, Found: found}
	if at, ok := m["at"].(map[string]any); ok {
		path, _ := at["path"].(string)
		text, _ := at["text"].(string)
		if _, _, original, found := record.Locate(a.repo, path, text); found {
			line, _, _ := strings.Cut(original, "\n")
			op.Key = record.CodeKey(path, line)
			if !slices.Contains(op.Sources, path) {
				op.Sources = append(op.Sources, path)
			}
		} else {
			// Keyed by its title instead: another role finding the same
			// line would not meet it, so it is said.
			a.findings = append(a.findings, verdict.Finding{Rule: "issue-quote-not-found", Level: "warn", Where: path,
				Message: fmt.Sprintf("%q: the line it quotes is not found in %s; keyed by its title, a duplicate on that line not seen", title, path)})
		}
	}
	// The form a role's key had before every role shared one: its name first.
	op.Also = []string{"issue=" + a.role + "/" + strings.TrimPrefix(op.Key, "issue=")}
	outcome, id, err := o.Open(op)
	if err != nil {
		return err
	}
	switch outcome {
	case record.Capped:
		a.capped++
	case record.Settled, record.FoundAgain:
		a.findings = append(a.findings, verdict.Finding{Rule: "issue-closed", Level: "warn", Where: fmt.Sprintf("#%d", id),
			Message: fmt.Sprintf("%q: #%d, closed, holds this subject; not opened again (%s)", title, id, map[string]string{
				record.Settled: "closed as not planned or as a duplicate: nothing written", record.FoundAgain: "said once on it that it was found again"}[outcome])})
	}
	return nil
}

// where is where the project keeps each axis, detected once, at the first
// act that writes one, as the plan was decided (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
func (a *applier) where() (scale.Scheme, error) {
	if a.scheme != nil {
		return *a.scheme, nil
	}
	cfg, err := backlog.ReadConfig(a.settings)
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

// splitEffort splits an order carrying an effort in two acts, each with
// its own mode, cap and undo (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md): the order, if it sets a priority,
// and an effort. The agent proposes one intention, `order: {issue,
// priority, effort, why}`; an effort said by name reads as its level.
func splitEffort(in []intent.Intention) []intent.Intention {
	var out []intent.Intention
	for _, i := range in {
		m, ok := i.Value.(map[string]any)
		e, has := m["effort"]
		if i.Kind != "order" || !ok || !has || e == nil {
			out = append(out, i)
			continue
		}
		level := 0 // none read: refused as no level (effort-level)
		switch v := e.(type) {
		case int:
			level = v
		case float64:
			if v == float64(int(v)) {
				level = int(v) // 1.9 is no level, never cut to 1
			}
		case string:
			if l, ok := scale.Effort.Word(v); ok {
				level = l
			} else {
				level, _ = strconv.Atoi(v)
			}
		}
		eff := map[string]any{"issue": m["issue"], "effort": level, "why": m["why"]}
		for _, k := range []string{"ticked", "own", "reason"} {
			if v, ok := m[k]; ok {
				eff[k] = v
			}
		}
		if m["priority"] != nil {
			order := map[string]any{}
			for k, v := range m {
				if k != "effort" {
					order[k] = v
				}
			}
			out = append(out, intent.Intention{Kind: "order", Value: order})
		}
		out = append(out, intent.Intention{Kind: "effort", Value: eff})
	}
	return out
}

// level sets an issue's priority (order) or effort (effort) where the
// project keeps it, one label of the family, its others taken off, and
// records it in the issue's state (docs/spec/backlog-acts/order.md):
// workline's own label created when missing, the forge's words all at
// once and ranked, a project's labels used as they are. Read again
// first: a value changed since the plan, or no longer placeable, gets
// nothing written, said (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
func (a *applier) level(c record.Proposal) error {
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
	rule, why := backlog.Placeable(src, *is, l)
	if now := src.Read(record.On(*is)); rule == "" && (len(now) != 0 || c.Had != 0) && (len(now) != 1 || now[0] != c.Had) {
		rule, why = axis+"-changed", fmt.Sprintf("its %s changed since the run read it: a person's, kept", axis)
	}
	if rule != "" {
		a.findings = append(a.findings, verdict.Finding{Rule: rule, Level: "warn", Where: fmt.Sprintf("#%d", c.Issue),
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
		l = backlog.HiddenLevel // set by the role, its value never shown on a public issue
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
func (a *applier) kind(c record.Proposal) error {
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
		a.findings = append(a.findings, verdict.Finding{Rule: "kind-kept", Level: "warn", Where: fmt.Sprintf("#%d", c.Issue),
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
func (a *applier) fullRead(id int) error {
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
func (a *applier) size(c record.Proposal) error {
	f := a.forge
	is, err := f.Issue(c.Issue)
	if err != nil {
		return err
	}
	if tier := record.SizeTier(is.Labels); tier != "" {
		a.findings = append(a.findings, verdict.Finding{Rule: "size-kept", Level: "warn", Where: fmt.Sprintf("#%d", c.Issue),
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

// split opens a need's children through the one way, each with its four
// sections, links them to it — a sub-issue where the forge has them, a task
// list in its body elsewhere — and records them in its state, last: a run
// stopped half-way, resumed, finds the children it opened (docs/adr/0022-a-split-keeps-the-need-a-rename-keeps-a-persons-title.md).
func (a *applier) split(c record.Proposal) error {
	b := a.forge.(forge.Backlog)
	o, err := a.openings()
	if err != nil {
		return err
	}
	head, err := Git(a.repo, nil, "rev-parse", "--short", "HEAD")
	if err != nil {
		return err
	}
	if err := b.EnsureLabel(record.AcceptedLabel(a.forge), "0e8a16", record.AcceptedSays); err != nil {
		return err
	}
	var ids, listed []int
	closed := map[int]bool{} // children closed already: left as they are
	for _, ch := range c.Into {
		body, wrote := backlog.ChildBody(c.Issue, ch, a.role)
		outcome, id, err := o.Open(record.Opening{Role: a.role, Key: backlog.SplitKey(c.Issue, ch.Title), Title: strings.TrimSpace(ch.Title),
			Body: body, From: fmt.Sprintf(" from #%d", c.Issue), Sources: ch.Sources, Commit: head, Wrote: wrote})
		if err != nil {
			return err
		}
		if outcome == record.Settled {
			a.findings = append(a.findings, verdict.Finding{Rule: "issue-closed", Level: "warn", Where: fmt.Sprintf("#%d", id),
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
		if body = backlog.ListChildren(is.Body, listed); body != is.Body {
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
func (a *applier) undepend(c record.Proposal) error {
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
	body := backlog.WithoutBlockers(is.Body, c.BlockedBy)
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
func (a *applier) depend(id int, blockers []int, digest bool) error {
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
	body := backlog.WithBlockers(is.Body, inBody)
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
func (a *applier) assume(c record.Proposal) error {
	b := a.forge.(forge.Backlog)
	is, err := a.forge.Issue(c.Issue)
	if err != nil {
		return err
	}
	body := is.Body
	if c.Answered != "" {
		body = backlog.WithAnswered(body, c.Answered, clock.Now().UTC().Format("2006-01-02"))
	} else if c.Written != "" {
		body = backlog.WithAssumption(body, c.Written)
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
func (a *applier) refining(c record.Proposal) error {
	f, role := a.forge, a.role
	b := f.(forge.Backlog)
	is, err := f.Issue(c.Issue)
	if err != nil {
		return err
	}
	t := forge.Target{Kind: "issue", ID: c.Issue}
	switch c.Do {
	case "ask":
		return f.Comment(t, record.Inert(backlog.Ask(is.Author, c.Questions, c.Round)), record.AskMarker(role, c.Round))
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
		return f.Comment(t, record.Inert(backlog.ProposalComment(is.Author, c, role)), record.ProposalMarker(role, c.Round))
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
		a.featureMilestone(*is)
		if assumed {
			body := backlog.WithAssumption(backlog.StripDrafts(is.Body), c.Written)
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
			if slices.Contains(is.Labels, record.LabelNeedsTests) || !testsFirst(a.repo, *is) {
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
			body := backlog.StripDrafts(is.Body)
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
		add, remove := []string{record.LabelReady}, backlog.ReadyRemoves(*is)
		// Where the project routes the tester, an issue with named
		// scenarios goes to its tests first: the tester's result makes it
		// ready (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, decision 3); with a kind picked, to ready.
		if c.Proof == nil && testsFirst(a.repo, *is) {
			add = []string{record.LabelNeedsTests}
			remove = append(remove, record.LabelReady)
		}
		return f.Label(t, add, remove)
	}
	body, added, _ := backlog.Refine(is.Body, c, role)
	if len(added) > 0 {
		if err := b.SetBody(c.Issue, body); err != nil {
			return err
		}
	}
	labels := []string{record.LabelToRefine}
	if slices.ContainsFunc(is.Labels, func(l string) bool {
		return l == record.LabelBlocked || l == record.LabelReady || l == record.LabelNeedsTests || l == "workline:developing"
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
func (a *applier) recordProof(t forge.Target, p *record.Proof) error {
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
func (a *applier) recordRetest(t forge.Target, digest string) error {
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

// testsFirst says whether the product owner's ready sends an issue to
// its tests (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md): the project routes the tester, and its
// Validation names scenarios, each one a test.
func testsFirst(repo string, is forge.Issue) bool {
	line, err := routing.Load(repo)
	return err == nil && line.Runs("tester") &&
		len(worktext.Scenarios(worktext.ByMeaning(is.Body)[worktext.Validation].Text)) > 0
}

// featureMilestone puts a feature made ready in the next open milestone
// when the project's merge is `enterprising` (docs/adr/0060-the-person-is-on-the-loop.md): its release
// candidate is what a person tries. One in a milestone already stays
// there; a milestone that cannot be set is said, the ready kept.
func (a *applier) featureMilestone(is forge.Issue) {
	if kind, _ := record.KindOf(is.Labels); kind != record.KindFeature || is.Milestone != "" {
		return
	}
	pc, err := role.LoadProjectConfig(a.repo)
	if err != nil || pc.Merge == nil || pc.Merge.Autonomy != MergeEnterprising {
		return
	}
	where := fmt.Sprintf("#%d", is.ID)
	title, err := FeatureMilestone(a.forge, a.repo, is.ID)
	if err != nil {
		a.findings = append(a.findings, verdict.Finding{Rule: "milestone-not-set", Level: "warn", Where: where,
			Message: "a feature, at `merge: {autonomy: enterprising}`, but it could not be put in a milestone, its release candidate's: " + forge.Said(err)})
		return
	}
	a.findings = append(a.findings, verdict.Finding{Rule: "milestone-set", Where: where,
		Message: fmt.Sprintf("a feature, put in milestone %s: its release candidate is tried before the version ships", title)})
}

// isBacklogAct says whether an intention of kind is an act on the
// backlog, which the run's plan decides (planActs).
func isBacklogAct(kind string) bool { return slices.Contains(backlog.Kinds, kind) }

// keepsBacklog says whether role r keeps a backlog: it proposes acts on it.
func keepsBacklog(r *role.Role) bool { return slices.ContainsFunc(r.Intentions, isBacklogAct) }

// planned is a run's plan of its acts on the backlog, as the runner
// reads it (actsPlan).
type planned struct{ p *backlog.Plan }

func (p planned) Acts(i int) bool { return p.p.Acts(i) }

func (p planned) apply(a *applier, kind string) error { return a.act(kind, p.p.Decision(a.index)) }

func (p planned) writeBack(a *applier, f forge.Forge, role string) error {
	a.recordBacklogActs(p.p)
	return report(f, role, p.p)
}

func (p planned) findings() []verdict.Finding { return p.p.Findings }

// recordBacklogActs sets the record of each act on an issue this run
// applied from the backlog's plan, which Persist writes in the state the
// role keeps there, its one comment: a comment of its own for each act
// would crowd the issue.
func (a *applier) recordBacklogActs(p *backlog.Plan) {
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
		p.Records[d.Act.Issue] = append(p.Records[d.Act.Issue], a.record(d.Act.Do, forge.Target{Kind: "issue", ID: d.Act.Issue}))
	}
}

// planActs decides what becomes of the run's acts on the backlog, once: a
// resumed run reads the plan the first attempt wrote, as the forge it reads
// has changed since. Nil when the run proposes none.
func planActs(f forge.Forge, r *role.Role, settings map[string]any, st runState, runDir string, intents []intent.Intention) (actsPlan, error) {
	role := r.Name
	closes := map[int]record.Proposal{}
	for i, in := range intents {
		if !isBacklogAct(in.Kind) {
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
			c.IfRefined = false
		}
		closes[i] = c
	}
	// A role keeping a backlog reads its record on every run, acts or not:
	// a closing a person undid is found at the next run, whatever it does.
	if len(closes) == 0 && !keepsBacklog(r) {
		return nil, nil
	}
	if len(closes) == 0 && f == nil {
		return nil, nil
	}
	file := filepath.Join(runDir, "out", "acts.yaml")
	if data, err := os.ReadFile(file); err == nil {
		var p backlog.Plan
		return planned{&p}, yaml.Unmarshal(data, &p)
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
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "issues-read")); err == nil && !st.Unasked {
		for _, f := range strings.Fields(string(data)) {
			if n, err := strconv.Atoi(f); err == nil {
				read = append(read, n)
			}
		}
	}
	// The second judge's answers on the issues announced obsolete, as the
	// engine wrote them beside pre's questions (docs/adr/0024-obsolete-is-announced-then-closed-on-silence-and-a-second-judge.md).
	judged := map[int]backlog.Judged{}
	answers, _ := filepath.Glob(filepath.Join(runDir, "in", "judge", backlog.JudgeKeyPrefix+"*", "answer.yaml"))
	for _, file := range answers {
		id, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(filepath.Dir(file)), backlog.JudgeKeyPrefix))
		if err != nil {
			continue
		}
		var j backlog.Judged
		if data, err := os.ReadFile(file); err == nil && yaml.Unmarshal(data, &j) == nil {
			judged[id] = j
		}
	}
	cfg, err := backlog.ReadConfig(settings)
	if err != nil {
		return nil, err
	}
	// The reviewer after the role in a line: ready waits on its spec
	// review (#128).
	line, err := routing.Load(st.Repo)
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
			return s.Since(strings.TrimSpace(string(after))), found, err
		}
	}
	// What the run read — the commit, each issue's body — and the agents
	// and models it asked, kept with each act (docs/adr/0046-the-auditor-re-checks-every-roles-acts.md).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", backlog.ReadFile)); err == nil {
		if err := yaml.Unmarshal(data, &cfg.Read); err != nil {
			return nil, fmt.Errorf("in/%s: %v", backlog.ReadFile, err)
		}
	}
	cfg.Read.Model = strings.Join(st.Models, ", ")
	// The issues whose code pre gave the agent: an effort is estimated on
	// them only (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", backlog.CodeReadFile)); err == nil && !st.Unasked {
		for _, f := range strings.Fields(string(data)) {
			if n, err := strconv.Atoi(f); err == nil {
				cfg.CodeRead = append(cfg.CodeRead, n)
			}
		}
	}
	// The files whose code it gave, by issue: sources naming only those
	// leave nothing to read again (#1089).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", backlog.CodeGivenFile)); err == nil && !st.Unasked {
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
	for _, in := range intents {
		if in.Kind == "note" {
			cfg.Notes = append(cfg.Notes, noteText(in.Value))
		}
	}
	// The issues an event woke the run for (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md): their records
	// alone read and written (#804).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", backlog.ScopeFile)); err == nil {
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
	if st.Target != nil && st.Target.Kind == "issue" {
		cfg.Sized = st.Target.ID
	}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "input", inputname.SizeInput)); err == nil {
		cfg.SizeAsked = strings.TrimSpace(string(data)) != ""
	}
	// A run again for the code its agent said it lacked (docs/adr/0063-every-open-issue-is-due-waiting-or-done.md, §6):
	// the files it named given this time (#1146).
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "input", inputname.NeedsInput)); err == nil {
		cfg.RunAgain = strings.TrimSpace(string(data)) != ""
	}
	// What open issues were built on that changed, and those read again
	// for it (docs/adr/0032-a-changed-need-flags-the-issues-built-on-it.md).
	var changes []backlog.Change
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "changes.yaml")); err == nil {
		if err := yaml.Unmarshal(data, &changes); err != nil {
			return nil, fmt.Errorf("in/changes.yaml: %v", err)
		}
	}
	// A person's comments pre read as "revise", on the issues waiting on
	// them (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md).
	revise := map[int]*backlog.Answer{}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "answers.yaml")); err == nil && !st.Unasked {
		if err := yaml.Unmarshal(data, &revise); err != nil {
			return nil, fmt.Errorf("in/answers.yaml: %v", err)
		}
	}
	p, err := backlog.Decide(b, st.Repo, role, cfg, closes, read, judged, changes, revise)
	if err != nil {
		return nil, err
	}
	data, _ := yaml.Marshal(p)
	return planned{p}, os.WriteFile(file, data, 0o644)
}

// planAhead decides a run's acts on the backlog when it is judged and not
// applied (NoApply), reading the forge only: the plan is kept in the run
// folder, so the job that applies does what the judge's summary says. A
// forge that cannot be read is said; the apply decides then.
func planAhead(r *role.Role, settings map[string]any, st runState, runDir string, intents []intent.Intention, res *Result) error {
	f, err := forge.Open(st.Forge, st.Repo)
	if err != nil {
		return err
	}
	plan, err := planActs(f, r, settings, st, runDir, intents)
	if errors.Is(err, forge.ErrUnreachable) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "plan-unread", Level: "warn",
			Message: "the backlog could not be read to say what will be done and proposed (" + err.Error() + "): the job that applies decides it"})
		return nil
	}
	if err != nil || plan == nil {
		return err
	}
	res.Findings = append(res.Findings, plan.findings()...)
	return nil
}

// onIssues says what a backlog role's run leaves for people on the issues,
// counted by issue as the summary groups them (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md): done alone,
// done as a person accepted, proposed, set aside — never the writes it
// takes, its state comments among them. A run whose agent was not asked
// says so first, never "nothing to do" (#427).
func onIssues(fs []verdict.Finding, ahead, unasked bool) string {
	if slices.ContainsFunc(fs, func(f verdict.Finding) bool { return f.Rule == "plan-unread" }) {
		return "what it does on the issues is decided when applied"
	}
	count := func(rule string) int {
		seen := map[string]bool{}
		for _, f := range fs {
			if f.Rule == rule && f.Where != "" {
				seen[f.Where] = true
			}
		}
		return len(seen)
	}
	says := []struct{ rule, done, ahead string }{
		{"done", "done alone", "to do alone"},
		{"done-as-accepted", "done as a person accepted", "to do as a person accepted"},
		{"proposed", "proposed to a person", "to propose to a person"},
		{"set-aside", "set aside by a person", "set aside by a person"},
	}
	var parts []string
	for _, s := range says {
		if n := count(s.rule); n > 0 {
			what := s.done
			if ahead {
				what = s.ahead
			}
			parts = append(parts, fmt.Sprintf("%d %s", n, what))
		}
	}
	switch {
	case unasked && len(parts) == 0:
		return "the agent was not asked: no issue read"
	case unasked:
		return "the agent was not asked, no issue read; issues: " + strings.Join(parts, ", ")
	case len(parts) == 0 && ahead:
		return "nothing to do on the issues"
	case len(parts) == 0:
		return "nothing done on the issues"
	}
	return "issues: " + strings.Join(parts, ", ")
}

// links gives the job's summary the forge's addresses: each issue's page,
// the saved filter of what waits on a person (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md).
func links(f forge.Forge, res *Result) {
	if f == nil || res.Issues != "" {
		return
	}
	res.Issues = forge.IssuePages(f)
	res.Waiting = forge.LabelFilter(f, record.ProposedLabel(f))
}

// report writes back what the run leaves on each issue: its state, its
// label workline:proposed, a person's comments read; and closes an old
// report issue whose record moved to the issues (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md).
func report(f forge.Forge, role string, p *backlog.Plan) error {
	return p.Persist(f, role)
}

// verification writes the tester's test plan, in.Value's {issue, text},
// into the issue it names, and keeps the product owner's state of it.
func (a *applier) verification(in intent.Intention) error {
	// The tester's test plan, written in the issue it names (docs/adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md):
	// added, or its own rewritten; another's kept as it reads.
	m, _ := in.Value.(map[string]any)
	n, _ := m["issue"].(int)
	text, _ := m["text"].(string)
	if n <= 0 || strings.TrimSpace(text) == "" {
		return errors.New("a verification needs {issue, text}")
	}
	if err := a.needForge("verification"); err != nil {
		return err
	}
	b, ok := a.forge.(forge.Backlog)
	if !ok {
		return errors.New("a verification is written in an issue, on a forge that keeps a backlog")
	}
	is, err := a.forge.Issue(n)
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
	body, changed := backlog.WithVerification(is.Body, text, st)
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
	return a.forge.Sticky(t, record.FormatState(*st), record.StateMarker(record.Keeper), false)
}

// act applies an act on the backlog of kind, intention a.index, as the
// run's plan decided it: d, nil when the plan holds none.
func (a *applier) act(kind string, d *backlog.Decision) error {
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
			if err := a.forge.Comment(is, record.Inert(backlog.ClosingComment(d.Act, a.role)), a.marker()); err != nil {
				return err
			}
			if err := a.forge.(forge.Backlog).Close(d.Act.Issue, 0); err != nil {
				return err
			}
			return a.forge.Label(is, nil, []string{backlog.LabelObsolete})
		}
		if err := a.forge.Comment(is, record.Inert(backlog.Comment(d.Act, a.role)), a.marker()); err != nil {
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
		head, err := Git(a.repo, nil, "rev-parse", "--short", "HEAD")
		if err != nil {
			return err
		}
		// Through the one way: a text closed as an issue is not opened again.
		outcome, id, err := o.Open(record.Opening{Role: a.role, Key: record.ImportKey(q), Title: d.Act.Title, Body: body, From: " from " + where, Commit: head, Quiet: true})
		if err != nil {
			return err
		}
		if outcome == record.Settled {
			a.findings = append(a.findings, verdict.Finding{Rule: "issue-closed", Level: "warn", Where: fmt.Sprintf("#%d", id),
				Message: fmt.Sprintf("%q: #%d, closed, holds this text; not opened again", d.Act.Title, id)})
		}
		// The import's map reads which issue holds it from here: a forge's
		// list may not show an issue opened a moment ago.
		return backlog.RecordOpening(a.runDir, a.index, outcome, id)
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
		return rename(a.forge, a.role, d.Act)
	case "unready":
		// Back to refine, alone or a person having accepted it (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md,
		// amended): its labels moved, a developer's claim with them (one state
		// at a time); why, and how to undo it, the role's
		// one comment on the issue says (Persist).
		if d == nil || d.Mode != record.Act {
			return nil
		}
		t := forge.Target{Kind: "issue", ID: d.Act.Issue}
		return a.forge.Label(t, []string{record.LabelToRefine}, []string{record.LabelReady, record.LabelNeedsTests, "workline:developing"})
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
		return nil // kept blocked: said in the role's one comment, nothing moved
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
