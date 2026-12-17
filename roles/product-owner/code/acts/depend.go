package acts

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// maxBlockers is about how many blockers one act names: past it, the act
// is kept, said with the agent's reason.
const maxBlockers = 5

// WithBlockers is a body with the engine's line naming these blockers too:
// the line there rewritten with them added, or added after the text. A
// person's own "Blocked by" line is left as it is.
func WithBlockers(body string, add []int) string {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if strings.Contains(l, record.BlockedByMarker) {
			ids := record.BodyBlockers(l)
			for _, n := range add {
				if !slices.Contains(ids, n) {
					ids = append(ids, n)
				}
			}
			lines[i] = blockedByLine(ids)
			return strings.Join(lines, "\n")
		}
	}
	text := strings.TrimRight(body, "\n")
	if text != "" {
		text += "\n\n"
	}
	return text + blockedByLine(add)
}

func blockedByLine(ids []int) string {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	return "Blocked by " + record.IssueList(ids) + ". " + record.BlockedByMarker
}

// CycleText says a cycle: "#12 waits on #14, which waits on #12".
func CycleText(c []int) string {
	var parts []string
	for i := 0; i+1 < len(c); i++ {
		parts = append(parts, fmt.Sprintf("#%d waits on #%d", c[i], c[i+1]))
	}
	return strings.Join(parts, ", ")
}

// checkDepend checks a depend act against the backlog as it is (ADR-0028):
// the issue and each blocker open, not itself, one at least (past
// maxBlockers, said); only those not there already kept; none that would
// close a cycle.
func (p *Plan) checkDepend(c *record.Proposal) (rule, why string) {
	if c.Do != "depend" {
		return "", ""
	}
	is, ok := p.issues[c.Issue]
	if !ok || c.Issue == p.Report {
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	}
	if len(c.BlockedBy) == 0 {
		return "depend-issue", "an issue waits on one issue at least (blocked-by)"
	}
	if len(c.BlockedBy) > maxBlockers {
		p.past(c, "depend-issue", fmt.Sprintf("%d blockers, past about %d", len(c.BlockedBy), maxBlockers))
	}
	have := append(record.Blockers(is), p.added[c.Issue]...)
	closing := p.closedInRun()
	var add []int
	for _, b := range c.BlockedBy {
		switch {
		case b == c.Issue:
			return "depend-issue", "an issue does not wait on itself"
		case !p.open[b] || b == p.Report || closing[b]:
			return "depend-issue", fmt.Sprintf("#%d is not an open issue: a closed one holds nothing back", b)
		case !slices.Contains(have, b) && !slices.Contains(add, b):
			add = append(add, b)
		}
	}
	if len(add) == 0 {
		return "depend-same", fmt.Sprintf("it waits on %s already", record.IssueList(c.BlockedBy))
	}
	c.BlockedBy = add
	edges := map[int][]int{}
	for id, o := range p.issues {
		edges[id] = append(record.Blockers(o), p.added[id]...)
	}
	for _, b := range add {
		if reaches(edges, b, c.Issue) {
			return "depend-cycle", fmt.Sprintf("#%d waits on #%d already, directly or through others: a cycle, never written", b, c.Issue)
		}
	}
	return "", ""
}

// Backlog is what the order says of the open issues: those waiting on
// another open issue, the cycles. The report issue is left out.
type Backlog struct {
	Waiting map[int][]int // each issue waiting on an open one, and on which
	Blocked []int         // those issues, in the backlog's order
	Cycles  [][]int
}

// ReadBacklog orders the open issues and says what waits.
func ReadBacklog(open []forge.Issue, report int) Backlog {
	var list []forge.Issue
	isOpen := map[int]bool{}
	for _, is := range open {
		if is.ID != report {
			list = append(list, is)
			isOpen[is.ID] = true
		}
	}
	bl := Backlog{Waiting: map[int][]int{}}
	bl.Cycles = record.Order(list)
	for _, is := range list {
		if w := record.Waiting(is, isOpen); len(w) > 0 {
			bl.Waiting[is.ID] = w
			bl.Blocked = append(bl.Blocked, is.ID)
		}
	}
	return bl
}

// closedInRun are the issues this run closes, as decided so far: no longer
// open.
func (p *Plan) closedInRun() map[int]bool {
	closed := map[int]bool{}
	for _, d := range p.Decisions {
		if d.Mode == record.Act && d.Act.Do == "close" && !d.Act.Announce {
			closed[d.Act.Issue] = true
		}
	}
	return closed
}

// joinIDs writes issue numbers as a record keeps them: "12,13".
func joinIDs(ids []int) string {
	var out []string
	for _, n := range ids {
		out = append(out, strconv.Itoa(n))
	}
	return strings.Join(out, ",")
}

// MarkedBlockers are the issues the engine's own line in a body names: the
// role's, whoever set the forge's relation.
func MarkedBlockers(body string) []int {
	for _, l := range strings.Split(body, "\n") {
		if strings.Contains(l, record.BlockedByMarker) {
			return record.BodyBlockers(l)
		}
	}
	return nil
}

// WithoutBlockers is a body with these blockers taken off the engine's
// line: the line rewritten with those left, or taken out, with the blank
// line before it, when none is. A person's own "Blocked by" line is left
// as it is.
func WithoutBlockers(body string, drop []int) string {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if !strings.Contains(l, record.BlockedByMarker) {
			continue
		}
		ids := slices.DeleteFunc(record.BodyBlockers(l), func(n int) bool { return slices.Contains(drop, n) })
		if len(ids) > 0 {
			lines[i] = blockedByLine(ids)
			return strings.Join(lines, "\n")
		}
		before := strings.TrimRight(strings.Join(lines[:i], "\n"), "\n")
		after := strings.Join(lines[i+1:], "\n")
		switch {
		case strings.TrimSpace(after) == "":
			return before
		case before == "":
			return strings.TrimLeft(after, "\n")
		}
		return before + "\n" + after
	}
	return body
}

// OwnBlockers are the blockers of an issue the role set, still among its
// blockers: those its record keeps (a depend, a split's after) and those
// the engine's line in its body names. A person's link, or line, is never
// among them (ADR-0028).
func (h *Ledger) OwnBlockers(is forge.Issue) []int {
	set := append(slices.Clone(h.Own[is.ID]), MarkedBlockers(is.Body)...)
	var out []int
	for _, b := range record.Blockers(is) {
		if slices.Contains(set, b) {
			out = append(out, b)
		}
	}
	return out
}

// Stale are the links the role set whose reason is gone: each open issue
// with its own blockers that are no longer open — closed, or gone from the
// forge. A closed blocker holds nothing back; the engine takes the link
// off, with no agent (ADR-0028).
func (h *Ledger) Stale(open []forge.Issue) map[int][]int {
	isOpen := map[int]bool{}
	for _, is := range open {
		isOpen[is.ID] = true
	}
	out := map[int][]int{}
	for _, is := range open {
		for _, b := range h.OwnBlockers(is) {
			if !isOpen[b] {
				out[is.ID] = append(out[is.ID], b)
			}
		}
	}
	return out
}

// checkUndepend checks an undepend act (ADR-0028): the issue open, one
// blocker at least, each still one of its blockers — one gone already is
// left out — and each set by the role: a person's link is never taken
// off. Native says which are in the forge's own relation, the rest in the
// engine's line.
func (p *Plan) checkUndepend(c *record.Proposal) (rule, why string) {
	if c.Do != "undepend" {
		return "", ""
	}
	is, ok := p.issues[c.Issue]
	if !ok || c.Issue == p.Report {
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	}
	if len(c.BlockedBy) == 0 {
		return "undepend-issue", "a link is taken off one blocker at least (blocked-by)"
	}
	if len(c.BlockedBy) > maxBlockers {
		p.past(c, "undepend-issue", fmt.Sprintf("%d blockers, past about %d", len(c.BlockedBy), maxBlockers))
	}
	have, own := record.Blockers(is), p.ledger.OwnBlockers(is)
	var left []int
	for _, b := range c.BlockedBy {
		switch {
		case !slices.Contains(have, b):
		case !slices.Contains(own, b):
			return "undepend-theirs", fmt.Sprintf("#%d's link to #%d was not set by the role: a person's link is never taken off", c.Issue, b)
		case !slices.Contains(left, b):
			left = append(left, b)
		}
	}
	if len(left) == 0 {
		return "undepend-gone", fmt.Sprintf("#%d no longer waits on %s", c.Issue, record.IssueList(c.BlockedBy))
	}
	c.BlockedBy, c.Native = left, nil
	for _, b := range left {
		if slices.Contains(is.BlockedBy, b) {
			c.Native = append(c.Native, b)
		}
	}
	return "", ""
}

// allClosed says whether every blocker an act names is closed, or closes
// in this run: the link's reason is gone, and taking it off is the
// engine's, not a person's.
func (p *Plan) allClosed(ids []int) bool {
	closing := p.closedInRun()
	for _, b := range ids {
		if p.open[b] && !closing[b] {
			return false
		}
	}
	return true
}

// recordUndepend takes the blockers an undepend took off out of the depend
// the record keeps on that issue: a link the role took off is not one a
// person did, should its blocker open again.
func (p *Plan) recordUndepend(c record.Proposal) {
	for i := range p.Record.Done {
		d := &p.Record.Done[i]
		if d.Issue != c.Issue || d.Act != "depend" {
			continue
		}
		var keep []string
		for _, f := range strings.Split(d.Set, ",") {
			if n, err := strconv.Atoi(f); err != nil || !slices.Contains(c.BlockedBy, n) {
				keep = append(keep, f)
			}
		}
		d.Set = strings.Join(keep, ",")
	}
	p.Record.Done = slices.DeleteFunc(p.Record.Done, func(d record.Done) bool { return d.Act == "depend" && d.Set == "" })
}

// reaches says whether from waits, through the relations given, on to.
func reaches(edges map[int][]int, from, to int) bool {
	seen := map[int]bool{}
	stack := []int{from}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == to {
			return true
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		stack = append(stack, edges[n]...)
	}
	return false
}
