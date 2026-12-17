package acts

// A blocked issue read again (ADR-0059, amended): the line wakes the role
// on it when there is news, and the role sends it back — to the state it
// came from, or to refine — or keeps it blocked, its reason said afresh.
// Both done alone: a label put back undoes the first, the second only
// says.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// UnblockTo is where an unblock may send an issue blocked from state
// from ("" unknown): refine, and the state it came from — Ready for one
// a developer had claimed, the claim gone with the block.
func UnblockTo(from string) []string {
	out := []string{"refine"}
	switch from {
	case "", "refine", "blocked":
	case "doing":
		out = append(out, "ready")
	default:
		out = append(out, from)
	}
	return out
}

// scopeKept is the developer's mark listing the new test files its code
// wrote beside the issue's Scope (ADR-0063, §9).
var scopeKept = regexp.MustCompile(`<!-- workline:scope-kept files=(\S+) -->`)

// ScopeKept are the new test files the developer kept beside the issue's
// Scope, every mark read: the product owner adds them to the Scope.
func ScopeKept(comments []string) []string {
	var out []string
	for _, c := range comments {
		for _, m := range scopeKept.FindAllStringSubmatch(c, -1) {
			for _, f := range strings.Split(m[1], ",") {
				if f != "" && !slices.Contains(out, f) {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

// scopeKeptOf folds into a refine's Scope the new test files the
// developer kept beside it (ScopeKept, ADR-0063 §9): each it does not
// name is added to it, and its why says so. All the files kept, for the
// check that a Scope's files are in the repository: they are on the pull
// request's branch only, until it merges.
func (p *Plan) scopeKeptOf(f forge.Backlog, is forge.Issue, c *record.Proposal) ([]string, error) {
	if f == nil {
		return nil, nil
	}
	comments, err := f.Comments(forge.Target{Kind: "issue", ID: is.ID})
	if err != nil {
		return nil, err
	}
	kept := ScopeKept(comments)
	var added []string
	for _, k := range kept {
		if !strings.Contains(c.Scope, "`"+k+"`") {
			c.Scope = strings.TrimSpace(c.Scope + "\n- `" + k + "`: a new test file the developer kept beside the " + worktext.Name(worktext.Scope) + ".")
			added = append(added, k)
		}
	}
	if len(added) > 0 {
		said := fmt.Sprintf("its %s names `%s` now: new test files the developer kept beside it", worktext.Name(worktext.Scope), strings.Join(added, "`, `"))
		c.Why = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(c.Why), ".") + "; " + said + ".")
		p.Findings = append(p.Findings, verdict.Finding{Rule: "scope-kept", Level: "info", Where: c.Where(), Message: said})
	}
	return kept, nil
}

// scopeAskOf reads, on a blocked issue or one in refine, the files the
// developer asks its Scope widened with (ScopeAsked); none for another,
// or with no forge.
func (p *Plan) scopeAskOf(f forge.Backlog, is forge.Issue) ([]string, error) {
	if f == nil || !slices.Contains(is.Labels, record.LabelBlocked) && !slices.Contains(is.Labels, record.LabelToRefine) {
		return nil, nil
	}
	comments, err := f.Comments(forge.Target{Kind: "issue", ID: is.ID})
	if err != nil {
		return nil, err
	}
	return record.ScopeAsked(comments), nil
}

// checkBlocked says why an act on a blocked issue, or an unblock or a
// blocked on one that is not, cannot be done; nothing when it can.
func (p *Plan) checkBlocked(c *record.Proposal) (rule, why string) {
	is, ok := p.issues[c.Issue]
	blocked := ok && slices.Contains(is.Labels, record.LabelBlocked)
	if c.Do == "unblock" || c.Do == "blocked" {
		c.Guard = ""
		if ok && !blocked && p.guarded(c.Issue) {
			c.Guard = p.config.RevisitFrom // weighed at the line's guard, on in its state, to refine, or a person's
		}
	}
	switch {
	case (c.Do == "unblock" || c.Do == "blocked") && !ok:
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	case (c.Do == "unblock" || c.Do == "blocked") && !blocked && c.Guard == "":
		return "not-blocked", fmt.Sprintf("#%d is not %s: nothing to unblock nor keep blocked", c.Issue, record.LabelBlocked)
	case c.Do == "unblock" && !slices.Contains(UnblockTo(p.config.RevisitFrom), c.To):
		return "unblock-to", fmt.Sprintf("#%d goes back to %s only, not %q", c.Issue, orList(UnblockTo(p.config.RevisitFrom)), c.To)
	case (c.Do == "unblock" || c.Do == "blocked") && p.revisited[c.Issue] != "":
		return "once-a-run", fmt.Sprintf("#%d: one decision on a blocked issue a run; the %s before it is kept", c.Issue, p.revisited[c.Issue])
	case c.Do == "weigh" && (!p.config.WeighAsked || p.config.Sized != c.Issue):
		return "weigh-without-question", fmt.Sprintf("#%d: the line asked no weighing on it in this run; a `weigh` answers only its question", c.Issue)
	case c.Do == "weigh" && p.revisited[c.Issue] != "":
		return "once-a-run", fmt.Sprintf("#%d: one answer to the line's question a run; the first is kept", c.Issue)
	case c.Do == "ready" && blocked:
		return "blocked-first", fmt.Sprintf("#%d is %s: `unblock` it, to the state it came from or to refine, rather than ready", c.Issue, record.LabelBlocked)
	case c.Do == "unblock" && p.narrowDropped[c.Issue]:
		return "scope-not-narrowed", fmt.Sprintf("not moved out of Blocked: its run crossed its size, and the narrowing of its %s beside this was not written: back on the same %[1]s, the run would cross the same", worktext.Name(worktext.Scope))
	case c.Do == "unblock" && len(p.widenDropped[c.Issue]) > 0:
		return "scope-not-widened", fmt.Sprintf("not moved out of Blocked: the developer asked to widen its %s with %s, and its %[1]s did not change", worktext.Name(worktext.Scope), strings.Join(p.widenDropped[c.Issue], ", "))
	}
	if c.Do == "unblock" || c.Do == "blocked" || c.Do == "weigh" {
		if p.revisited == nil {
			p.revisited = map[int]string{}
		}
		p.revisited[c.Issue] = c.Do
	}
	return "", ""
}

// guarded says whether the line woke the role on issue id, not blocked,
// at its guard (max-hops): the issue its event names, the state it is in
// given as RevisitFrom, which a blocked issue read again gives alone.
func (p *Plan) guarded(id int) bool {
	return p.config.RevisitFrom != "" && p.config.Sized == id
}

// orList says names as choices: refine or tests.
func orList(names []string) string {
	out := ""
	for i, n := range names {
		if i > 0 {
			out += " or "
		}
		out += n
	}
	return out
}

// sizeAsked says whether the line asked the role on issue id's size, the
// issue blocked for it (ADR-0064, step 3).
func (p *Plan) sizeAsked(id int) bool {
	is, ok := p.issues[id]
	return ok && p.config.SizeAsked && p.config.Sized == id && slices.Contains(is.Labels, record.LabelBlocked)
}
