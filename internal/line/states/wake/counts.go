package wake

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Counts are the window's raw counts (#2679): read with no agent, they
// say how many, never how good; the process engineer judges them against
// each role's criteria, in its status page: the engine counts, an agent
// judges (docs/adr/0019-the-line-evaluates-itself.md).
type Counts struct {
	// Roles: per role, its pull requests closed or merged in the window,
	// and those a person sent back: a person's comment before their last
	// head. A role is a branch under the line's (workline/<role>/...).
	Roles []RoleCount `json:"roles,omitempty"`
	// PartOf: of the developer's pull requests opened in the window,
	// those whose description opens on `Part of #n`.
	Opened int `json:"opened"`
	PartOf int `json:"part-of"`
	// Hours: from a person's comment to the next push on that pull
	// request, each push after one counted once, from the first comment.
	Hours []float64 `json:"hours,omitempty"`
	// Merges in the window, by author: the line's roles (a bot, from a
	// branch of the line's), a person, another app; Linked, those closing
	// an issue or saying `Part of #n`, -1 when the closings are unread.
	Merges   int `json:"merges"`
	ByRoles  int `json:"by-roles"`
	ByPeople int `json:"by-people"`
	ByApps   int `json:"by-apps"`
	Linked   int `json:"linked"`
	// Blocked: the open issues blocked, by the reason the line recorded
	// ("" for none: a role or a person blocked it).
	Blocked []Reason `json:"blocked,omitempty"`
	// Changes says whether the forge listed the merge requests the first
	// three counts read.
	Changes bool `json:"changes"`
	// developer is the developer's role, its branches' name.
	developer string
}

// RoleCount is one role's pull requests closed and sent back.
type RoleCount struct {
	Role     string `json:"role"`
	Closed   int    `json:"closed"`
	SentBack int    `json:"sent-back"`
}

// Reason is a recorded reason and the open issues blocked with it.
type Reason struct {
	Why string `json:"why"`
	N   int    `json:"n"`
}

// roleOf is the role whose branch it is, under the line's root
// (`workline/` for `workline/developer/`); "" for another branch.
func roleOf(branch, root string) string {
	rest, ok := strings.CutPrefix(branch, root)
	if !ok || root == "" {
		return ""
	}
	role, _, ok := strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	return role
}

// lineRoot is the line's branches' root and the developer's role, from
// the developer's branch prefix (workline/developer/).
func lineRoot(developer string) (root, role string) {
	parts := strings.Split(strings.Trim(developer, "/"), "/")
	if len(parts) < 2 {
		return "", ""
	}
	return strings.Join(parts[:len(parts)-1], "/") + "/", parts[len(parts)-1]
}

// readCounts reads the counts of [from, to]: the changes the forge
// lists, the merges of the window and the issues they close (nil when
// unread), and the open issues blocked.
func readCounts(f forge.Forge, branch string, from, to time.Time, merged []forge.MergeRequest, closes map[int][]forge.Issue, unread func(string, error)) *Counts {
	root, developer := lineRoot(branch)
	c := &Counts{Linked: -1, developer: developer}
	in := func(s string) bool {
		t, err := time.Parse(time.RFC3339, s)
		return err == nil && !t.Before(from) && !t.After(to)
	}
	bodies := map[int]string{}
	if cf, ok := f.(forge.Counted); ok {
		changes, err := cf.Changes(from)
		if err != nil {
			unread("the merge requests the counts read", err)
		} else {
			c.Changes = true
		}
		roles := map[string]*RoleCount{}
		for _, ch := range changes {
			bodies[ch.ID] = ch.Body
			role := roleOf(ch.Branch, root)
			if role == "" || !ch.Bot {
				continue
			}
			if role == developer && in(ch.Created) {
				c.Opened++
				if forge.PartOf(ch.Body) {
					c.PartOf++
				}
			}
			if !in(ch.Closed) {
				continue
			}
			r := roles[role]
			if r == nil {
				r = &RoleCount{Role: role}
				roles[role] = r
			}
			r.Closed++
			hours := rounds(ch)
			if len(hours) > 0 {
				r.SentBack++
			}
			c.Hours = append(c.Hours, hours...)
		}
		for _, k := range slices.Sorted(maps.Keys(roles)) {
			c.Roles = append(c.Roles, *roles[k])
		}
	}
	for _, mr := range merged {
		c.Merges++
		switch {
		case !mr.Bot:
			c.ByPeople++
		case roleOf(mr.Branch, root) != "":
			c.ByRoles++
		default:
			c.ByApps++
		}
	}
	if closes != nil {
		c.Linked = 0
		for _, mr := range merged {
			if len(closes[mr.ID]) > 0 || forge.PartOf(bodies[mr.ID]) {
				c.Linked++
			}
		}
	}
	c.Blocked = blockedReasons(f, unread)
	return c
}

// rounds are the hours from a person's comment to the push that followed
// it, one per push after a person's: the pull request sent back that
// many times, each counted from its first comment.
func rounds(ch forge.Change) []float64 {
	var pushes []time.Time
	for _, p := range ch.Pushes {
		if t, err := time.Parse(time.RFC3339, p.At); err == nil {
			pushes = append(pushes, t)
		}
	}
	slices.SortFunc(pushes, func(a, b time.Time) int { return a.Compare(b) })
	var said []time.Time
	for _, n := range ch.Comments {
		if t, err := time.Parse(time.RFC3339, forgeStamp(n.Created)); err == nil && n.Person() {
			said = append(said, t)
		}
	}
	slices.SortFunc(said, func(a, b time.Time) int { return a.Compare(b) })
	var out []float64
	for i := 1; i < len(pushes); i++ {
		for _, s := range said {
			if s.After(pushes[i-1]) && !s.After(pushes[i]) {
				out = append(out, pushes[i].Sub(s).Hours())
				break
			}
		}
	}
	return out
}

// forgeStamp reads a comment's time, RFC 3339 or YYYY-MM-DD, as RFC 3339.
func forgeStamp(s string) string {
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t.Format(time.RFC3339)
	}
	return s
}

// blockedReasons groups the open issues blocked by the reason the line
// recorded on each, the most first.
func blockedReasons(f forge.Forge, unread func(string, error)) []Reason {
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil
	}
	open, err := b.Issues()
	if err != nil {
		unread("the open issues blocked", err)
		return nil
	}
	n := map[string]int{}
	for _, is := range open {
		if !slices.Contains(is.Labels, record.LabelBlocked) {
			continue
		}
		comments, err := b.Comments(forge.Target{Kind: "issue", ID: is.ID})
		if err != nil {
			unread(fmt.Sprintf("the reason #%d is blocked", is.ID), err)
			continue
		}
		n[record.BlockedWhy(comments)]++
	}
	var out []Reason
	for why, k := range n {
		out = append(out, Reason{Why: why, N: k})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].Why < out[j].Why
	})
	return out
}

// median of hours; 0 for none.
func median(hours []float64) float64 {
	if len(hours) == 0 {
		return 0
	}
	s := slices.Clone(hours)
	slices.Sort(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

// table is the counts as the issue shows them: one table, then what
// each row counts.
func (c *Counts) table(day string) string {
	developer := c.developer
	var b strings.Builder
	fmt.Fprintf(&b, "### Counts\n\nRaw counts of the %d days to %s, read from the forge with no agent: how many, never how good.\n\n| Count | Value |\n|---|---|\n", int(Window.Hours()/24), day)
	row := func(name, value string) { fmt.Fprintf(&b, "| %s | %s |\n", name, value) }
	if c.Changes {
		roles := c.Roles
		if !slices.ContainsFunc(roles, func(r RoleCount) bool { return r.Role == developer }) && developer != "" {
			roles = append([]RoleCount{{Role: developer}}, roles...)
		}
		for _, r := range roles {
			row("send-backs, "+r.Role, fmt.Sprintf("%d of %d", r.SentBack, r.Closed))
		}
		if developer != "" {
			row("Part of, "+developer, fmt.Sprintf("%d of %d", c.PartOf, c.Opened))
		}
		if len(c.Hours) == 0 {
			row("hours from a send-back to the next push", "none, count 0")
		} else {
			row("hours from a send-back to the next push", fmt.Sprintf("median %.1f h, count %d", median(c.Hours), len(c.Hours)))
		}
	}
	row("merges by author", fmt.Sprintf("roles %d, person %d, app %d", c.ByRoles, c.ByPeople, c.ByApps))
	if c.Linked >= 0 {
		row("merges linking an issue", fmt.Sprintf("%d of %d", c.Linked, c.Merges))
	}
	for _, r := range c.Blocked {
		why := r.Why
		if why == "" {
			why = "no reason recorded"
		}
		row("blocked: "+cell(why), fmt.Sprintf("%d", r.N))
	}
	b.WriteString("\n- **send-backs**: a role's pull requests closed or merged in the window; sent back, a person's comment before a later head.\n")
	b.WriteString("- **Part of**: the developer's pull requests opened in the window; those whose description opens on `Part of #n`.\n")
	b.WriteString("- **merges**: by the line's roles (a bot, from the line's branches), a person, another app; linking, closing an issue or saying `Part of #n`.\n")
	b.WriteString("- **blocked**: the open issues blocked, by the reason the line recorded.\n\n")
	return b.String()
}

// cell is a text one table cell holds: one line, no column bar.
func cell(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "|", `\|`)
}
