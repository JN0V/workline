package backlog

import (
	"fmt"
	"slices"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/forge"
)

// NotPlanned is the reason of a closing the role proposes as not worth
// doing: always proposed, a person's yes closing it, never
// done by the role whatever the project sets.
const NotPlanned = "not-planned"

var closeReasons = []string{"duplicate", "obsolete", NotPlanned}

// obsoleteOn reads where an issue's announcement as obsolete stands, from
// the forge as it is.
func (p *Plan) obsoleteOn(f forge.Backlog, repo, role string, st *State, id int) (Obsolete, error) {
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		return Obsolete{}, err
	}
	return ReadObsolete(repo, p.issues[id], notes, st, role, p.settings["close-obsolete"], clock.Now()), nil
}

// checkObsolete checks a closing as obsolete (ADR-0024): the agent's is an
// announcement, unless the issue is exempt, announced already, or kept
// open on that evidence; the engine's (Announced) closes only an
// announcement due, unanswered, that the second judge agreed to.
func (p *Plan) checkObsolete(f forge.Backlog, repo, role string, st *State, c *Proposal) (rule, why string) {
	o, err := p.obsoleteOn(f, repo, role, st, c.Issue)
	if err != nil {
		return "no-state", err.Error()
	}
	s := p.settings["close-obsolete"]
	if c.Ticked != "" {
		// A person of the project ticked it in the report: their yes is the
		// judge, it is closed now, not announced (ADR-0025).
		c.Announce, c.Until, c.Announced = false, "", ""
		return "", ""
	}
	if c.Announced == "" {
		switch {
		case ExemptLabel(p.issues[c.Issue], s) != "":
			return "exempt", fmt.Sprintf("it bears the label %s: never announced obsolete", ExemptLabel(p.issues[c.Issue], s))
		case o.Announcement != nil:
			return "announced", fmt.Sprintf("announced obsolete already, on %s: closed or kept open from there", o.Announcement.Announced)
		case slices.Contains(st.Kept, ObsoleteKey(*c.Quote)):
			return "obsolete-kept", "kept open after an announcement resting on this code: not announced again for it"
		}
		c.Announce, c.Until = true, clock.Now().AddDate(0, 0, s.Delay()).Format(dateLayout)
		return "", ""
	}
	a := o.Announcement
	switch {
	case a == nil || o.Keep != "":
		return "not-due", "no announcement waiting on it: it is not closed"
	case a.Announced != c.Announced || a.Key() != ObsoleteKey(*c.Quote):
		return "not-due", "not the evidence it was announced with: it is not closed"
	case !o.Due:
		return "not-due", fmt.Sprintf("announced on %s: closed at a run from %s", a.Announced, o.From)
	}
	j, ok := p.judged[c.Issue]
	if !ok || j.Yes == nil || !*j.Yes {
		return "not-judged", "no second judge agreed: it is not closed"
	}
	c.Judge = j.Says()
	return "", ""
}

// closeBeside says whether an act is the agent's close of an issue as
// done that the same run refines (#2646): the two disagree, the close is
// dropped. A person's yes, a parent's closing and a duplicate's are not.
func closeBeside(c Proposal, refining map[int]bool) bool {
	return c.Do == "close" && c.Ticked == "" && !c.Parent && c.Reason == "obsolete" && refining[c.Issue]
}

// closeBesideRefine says why a close as done is dropped beside a refine
// of the same issue in the same run (#2646).
const closeBesideRefine = "the same run refines it to what is left, so it is not done: a close beside it would contradict that refine"
