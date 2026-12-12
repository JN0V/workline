package backlog

import (
	"regexp"
	"slices"
	"sort"
	"strconv"

	"github.com/JN0V/workline/internal/forge"
)

// What an issue waits on (ADR-0028): the forge's own relation where it has
// one, a line in the body elsewhere — `Blocked by #12, #13.` — the engine's
// ending with BlockedByMarker. Both are read back, a person's line too.

// BlockedByMarker ends the line the engine keeps in a body on a forge
// without the relation.
var BlockedByMarker = forge.Marker("blocked-by")

// blockedLine is a body's line saying what the issue waits on: "Blocked
// by" (case aside, a colon allowed) then issue references.
var blockedLine = regexp.MustCompile(`(?im)^[ \t>*_-]*blocked by:?[ \t]+((?:#\d+[^#\n]*)+)$`)

var issueRef = regexp.MustCompile(`#(\d+)\b`)

// BodyBlockers are the issues a body's "Blocked by" lines name.
func BodyBlockers(body string) []int {
	var out []int
	for _, m := range blockedLine.FindAllStringSubmatch(body, -1) {
		for _, r := range issueRef.FindAllStringSubmatch(m[1], -1) {
			if n, err := strconv.Atoi(r[1]); err == nil && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// Blockers are the issues one waits on, open or closed: the forge's
// relation and its body's lines, by number.
func Blockers(is forge.Issue) []int {
	out := slices.Clone(is.BlockedBy)
	for _, n := range BodyBlockers(is.Body) {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	out = slices.DeleteFunc(out, func(n int) bool { return n == is.ID })
	slices.Sort(out)
	return out
}

// Waiting are the open issues one waits on: a blocker closed, or not an
// open issue, holds nothing back.
func Waiting(is forge.Issue, open map[int]bool) []int {
	var out []int
	for _, n := range Blockers(is) {
		if open[n] {
			out = append(out, n)
		}
	}
	return out
}

// Order sorts issues in the backlog's order (docs/spec/backlog-acts.md,
// "Ordering"): Kahn's, the next the first by Less whose blockers among
// them are all placed. When none can be, those left hold a cycle: it is
// returned, the cycle's first by Less placed, and the order goes on — a
// cycle is reported, never followed (ADR-0028).
func Order(issues []forge.Issue) (cycles [][]int) {
	sort.SliceStable(issues, func(i, j int) bool { return Less(issues[i], issues[j]) })
	in := map[int]bool{}
	for _, is := range issues {
		in[is.ID] = true
	}
	placed := map[int]bool{}
	left := slices.Clone(issues)
	out := make([]forge.Issue, 0, len(issues))
	free := func(is forge.Issue) bool {
		for _, b := range Blockers(is) {
			if in[b] && !placed[b] {
				return false
			}
		}
		return true
	}
	for len(left) > 0 {
		i := slices.IndexFunc(left, free)
		if i < 0 {
			// The first left may only wait on a cycle: the cycle's first
			// member by Less is placed, never an issue outside it.
			c := cycleFrom(left[0], left, placed)
			if len(c) > 0 && !slices.ContainsFunc(cycles, func(o []int) bool { return sameCycle(o, c) }) {
				cycles = append(cycles, c)
			}
			i = max(0, slices.IndexFunc(left, func(is forge.Issue) bool { return slices.Contains(c, is.ID) }))
		}
		placed[left[i].ID] = true
		out = append(out, left[i])
		left = slices.Delete(left, i, i+1)
	}
	copy(issues, out)
	return cycles
}

// cycleFrom follows, from an issue, the first blocker not placed, until an
// issue comes back: the cycle, from that issue.
func cycleFrom(start forge.Issue, left []forge.Issue, placed map[int]bool) []int {
	byID := map[int]forge.Issue{}
	for _, is := range left {
		byID[is.ID] = is
	}
	var path []int
	at := start
	for {
		if i := slices.Index(path, at.ID); i >= 0 {
			return append(slices.Clone(path[i:]), at.ID)
		}
		path = append(path, at.ID)
		next, found := forge.Issue{}, false
		for _, b := range Blockers(at) {
			if is, ok := byID[b]; ok && !placed[b] {
				next, found = is, true
				break
			}
		}
		if !found {
			return nil
		}
		at = next
	}
}

// sameCycle says whether two cycles hold the same issues.
func sameCycle(a, b []int) bool {
	x, y := slices.Clone(a[:len(a)-1]), slices.Clone(b[:len(b)-1])
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}
