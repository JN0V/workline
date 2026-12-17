package record

import (
	"fmt"
	"html"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/worktext"
)

// What the role says on an issue, in its one comment there (ADR-0038):
// each act it proposes in plain words, a long part folded.

// Offer says, in plain words, what accepting a proposal does to the issue
// it sits on, and why; describe's line where there is nothing plainer.
func Offer(c Proposal) string {
	why := strings.TrimSpace(c.Why)
	say := func(what string) string {
		if why == "" {
			return what
		}
		return what + " Why: " + why
	}
	if c.Guard != "" && (c.Do == "unblock" || c.Do == "blocked") {
		return GuardSaid(c, false)
	}
	switch c.Do {
	case "milestone":
		if c.Milestone != "" {
			return say(fmt.Sprintf("Put it in the milestone %q (now: %s).", c.Milestone, c.Before))
		}
	case "order":
		return say(fmt.Sprintf("Set its priority to %s (now: %s).", scale.Value(c.Priority), c.Before))
	case "effort":
		return say(fmt.Sprintf("Set its effort to %s (now: %s).", scale.EffortValue(c.Effort), c.Before))
	case "kind":
		return say(fmt.Sprintf("Label it `%s`: it is a %s.", c.KindLabel, c.IssueKind))
	case "size":
		return say(fmt.Sprintf("Label it `%s`: every size target of its runs ×%d, its need one that no smaller part proves.", TierLabel(c.Tier), TierFactor(c.Tier)))
	case "rename":
		return say(fmt.Sprintf("Rename it to %q.", strings.TrimSpace(c.Title)))
	case "split":
		var titles []string
		for _, ch := range c.Into {
			titles = append(titles, fmt.Sprintf("%q", strings.TrimSpace(ch.Title)))
		}
		return say(fmt.Sprintf("Split it into %d issues, each linked to it: %s.", len(c.Into), strings.Join(titles, ", ")))
	case "refine":
		if c.ToReporter {
			return say(fmt.Sprintf("Propose to its reporter (an outsider), in a comment, the sections %s: nothing is written in the issue until they or a maintainer agree.", And(c.Added)))
		}
		if len(c.Correct) > 0 {
			var lines []string
			if rest := slices.DeleteFunc(slices.Clone(c.Added), func(n string) bool { return slices.Contains(c.Correct, n) }); len(rest) > 0 {
				lines = append(lines, addSections(rest))
			}
			lines = append(lines, corrected(c))
			return say(strings.Join(append(lines, NotWritten(c)...), " "))
		}
		return say(strings.Join(append([]string{addSections(c.Added)}, NotWritten(c)...), " "))
	case "ready":
		return say(fmt.Sprintf("Label it `%s`: offered to whoever builds next.", LabelReady))
	case "unready":
		return say(fmt.Sprintf("Move it back to refine: `%s` off, `%s` on.", LabelReady, LabelToRefine))
	case "unblock":
		return say(fmt.Sprintf("Move it out of Blocked, to %s: `%s` off, `%s` on.", c.To, LabelBlocked, StateLabel(c.To)))
	case "blocked":
		return say("Keep it blocked, its reason said again.")
	case "weigh":
		return say(map[string]string{"go": "Let it go on, past what the line counted.", "wait": "Let it wait, as it is.", "person": "Leave it to a person to decide."}[Weighed(c)])
	case "depend":
		return say(fmt.Sprintf("Mark it as waiting on %s: ordered after, never offered first.", IssueList(c.BlockedBy)))
	case "undepend":
		return say(fmt.Sprintf("Take off the link the role set to %s.", IssueList(c.BlockedBy)))
	case "ask":
		again := ""
		if c.Round > 1 {
			again = fmt.Sprintf(" again, after their answer (round %d)", c.Round)
		}
		return fmt.Sprintf("Ask its reporter%s, in a comment: %s", again, strings.TrimSpace(c.Questions))
	case "sources":
		if c.Quote == nil {
			return fmt.Sprintf("Name the code it is about: %s. %s", strings.Join(c.Sources, ", "), why)
		}
		return fmt.Sprintf("Name the code it is about: %s. %s %s", strings.Join(c.Sources, ", "), Cite(*c.Quote), why)
	case "close":
		if c.Parent {
			return say(fmt.Sprintf("Close it as completed: its parts are closed (`%s` closes it).", LabelAccepted))
		}
		if c.Quote == nil {
			break
		}
		if c.Advice {
			what := "what it asks looks done already"
			if c.Reason == "duplicate" {
				what = fmt.Sprintf("it looks like a duplicate of #%d", c.DuplicateOf)
			}
			line := fmt.Sprintf("Close it yourself if you agree: %s. %s %s The role does not close it (`close-%s` is off).", what, Cite(*c.Quote), why, c.Reason)
			switch {
			case c.Back:
				// Not ready while it looks done (#2479).
				line += fmt.Sprintf(" It moved it back to refine, so no developer run picks it: answer here if it is not done, or put `%s` back.", LabelReady)
			case c.Claimed:
				line += " A developer is on it: their claim is kept."
			}
			return line
		}
		if c.Announce {
			return fmt.Sprintf("Announce it obsolete, on the issue: closed at a later run if nobody writes on it and a second judge agrees. %s %s", Cite(*c.Quote), why)
		}
		return strings.Replace(Describe(c, "Close"), fmt.Sprintf("Close #%d", c.Issue), "Close it", 1)
	}
	return Describe(c, "Close")
}

// addSections says what a refine adds: the sections, the drafts among
// them; a role's text on top taken into the Need draft (ADR-0039,
// amended).
func addSections(added []string) string {
	var drafts, sections []string
	rewrite := slices.Contains(added, DescriptionName)
	for _, n := range added {
		switch {
		case n == DescriptionName, rewrite && worktext.MeaningOf(n) == worktext.Need:
			continue
		case Drafted(n):
			drafts = append(drafts, n)
		}
		sections = append(sections, n)
	}
	var what []string
	if rewrite {
		what = append(what, fmt.Sprintf("Take its text on top into the %s, rewritten in plain words as a draft for you to correct", worktext.Name(worktext.Need)))
	}
	if len(sections) > 0 || !rewrite {
		add := fmt.Sprintf("add %s to it", And(sections))
		if len(drafts) > 0 {
			add += fmt.Sprintf(" (%s as drafts for you to correct)", And(drafts))
		}
		what = append(what, add)
	}
	s := strings.Join(what, ", and ")
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// And joins names as a sentence says them: "Need", "Need and Scope",
// "Need, Scope and Validation".
func And(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func IssueList(ids []int) string {
	var out []string
	for _, id := range ids {
		out = append(out, fmt.Sprintf("#%d", id))
	}
	return strings.Join(out, ", ")
}

// Plural says a count of a thing: "1 day", "14 days".
func Plural(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// fold is a long part folded: its summary in one line, its body shown on
// a click.
func fold(summary, body string) string {
	return "<details><summary>" + html.EscapeString(summary) + "</summary>\n\n" + body + "\n\n</details>"
}

// Proposes is what the role proposes on an issue, as its comment says
// each, read from its state among comments: what a person's yes does
// (#1195). None when nothing is proposed, or the state does not read.
func Proposes(comments []string, role string) []string {
	st, found, err := ReadState(comments, role)
	if !found || err != nil {
		return nil
	}
	var out []string
	for _, q := range ForPerson(st.Proposed) {
		line := q.Line
		if q.Proposal != nil {
			line = Offer(*q.Proposal)
		}
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Said is what a role writes on an issue when it waits on it, refuses it
// or lets it go (ADR-0059, decision 1): what it did, why, what comes
// next, in its one comment there, edited in place (principle 14).
func Said(who, did, why, next string) string {
	return fmt.Sprintf("**%s** %s.\n\n- **Why**: %s.\n- **Next**: %s.\n", who, did,
		strings.TrimSuffix(strings.TrimSpace(why), "."), strings.TrimSuffix(strings.TrimSpace(next), "."))
}
