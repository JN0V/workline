package wake

import (
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// counted is a forge that lists changes and no open issue; any other call
// panics on the nil Forge.
type counted struct {
	forge.Forge
	changes []forge.Change
}

func (c counted) Changes(time.Time) ([]forge.Change, error) { return c.changes, nil }
func (c counted) Issues() ([]forge.Issue, error)            { return nil, nil }

// pull is a pull request of the branch, by the line's bot unless bot is
// false, opened and closed at those times ("" for none).
func pull(id int, branch string, bot bool, body, created, closed string, comments []forge.Note, pushes ...string) forge.Change {
	ch := forge.Change{MergeRequest: forge.MergeRequest{ID: id, Branch: branch, Bot: bot, Body: body}, Created: created, Closed: closed, Merged: closed != "", Comments: comments}
	for _, p := range pushes {
		ch.Pushes = append(ch.Pushes, forge.Push{At: p})
	}
	return ch
}

// The counts leave out the line's own comments, a person's pull request
// on the line's branches, and what was opened or closed out of the window;
// a merge saying Part of links an issue.
func TestReadCounts(t *testing.T) {
	from, to := time.Date(2025, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	person := []forge.Note{{Author: "alice", Created: "2026-01-01T10:00:00Z"}}
	own := []forge.Note{{Author: "workline[bot]", Bot: true, Created: "2026-01-01T10:00:00Z"}}
	heads := []string{"2026-01-01T09:00:00Z", "2026-01-01T14:30:00Z"}
	f := counted{changes: []forge.Change{
		pull(1, "workline/developer/1", true, "Closes #9", "2026-01-01T08:00:00Z", "2026-01-02T12:00:00Z", person, heads...),
		pull(2, "workline/developer/2", true, "Part of #9", "2026-01-01T08:00:00Z", "2026-01-02T12:00:00Z", own, heads...),
		pull(3, "workline/developer/3", false, "Part of #9", "2026-01-01T08:00:00Z", "2026-01-02T12:00:00Z", person, heads...),
		pull(4, "workline/developer/4", true, "Part of #9", "2025-12-01T08:00:00Z", "2026-01-02T12:00:00Z", nil),
		pull(5, "workline/developer/5", true, "Part of #9", "2025-11-01T08:00:00Z", "2025-12-01T12:00:00Z", person, heads...),
		pull(6, "workline/tester/6", true, "", "2026-01-01T08:00:00Z", "2026-01-04T12:00:00Z", person, heads...),
	}}
	merged := []forge.MergeRequest{{ID: 1, Branch: "workline/developer/1", Bot: true}, {ID: 2, Branch: "workline/developer/2", Bot: true}}
	c := readCounts(f, "workline/developer/", from, to, merged, map[int][]forge.Issue{1: {{ID: 9}}}, func(what string, err error) { t.Errorf("unread %s: %v", what, err) })
	if len(c.Roles) != 1 || c.Roles[0] != (RoleCount{Role: "developer", Closed: 3, SentBack: 1}) {
		t.Errorf("roles = %+v, want developer sent back 1 of 3", c.Roles)
	}
	if c.Opened != 2 || c.PartOf != 1 {
		t.Errorf("Part of = %d of %d, want 1 of 2", c.PartOf, c.Opened)
	}
	if len(c.Hours) != 1 || c.Hours[0] != 4.5 {
		t.Errorf("hours = %v, want [4.5]", c.Hours)
	}
	if c.Merges != 2 || c.ByRoles != 2 || c.Linked != 2 {
		t.Errorf("merges %d, by roles %d, linked %d; want 2, 2, 2", c.Merges, c.ByRoles, c.Linked)
	}
}

// A round is a person's comment between two heads, counted from the first
// such comment; one before the first head, or the line's, is none.
func TestRounds(t *testing.T) {
	ch := forge.Change{
		Comments: []forge.Note{
			{Author: "alice", Created: "2026-01-01T08:00:00Z"},
			{Author: "workline[bot]", Bot: true, Created: "2026-01-01T09:30:00Z"},
			{Author: "alice", Created: "2026-01-01T10:00:00Z"},
			{Author: "bob", Created: "2026-01-01T11:00:00Z"},
			{Author: "app", App: "123", Created: "2026-01-01T15:00:00Z"},
		},
		Pushes: []forge.Push{{At: "2026-01-01T16:00:00Z"}, {At: "2026-01-01T09:00:00Z"}, {At: "2026-01-01T12:00:00Z"}},
	}
	got := rounds(ch)
	if len(got) != 1 || got[0] != 2 {
		t.Errorf("rounds = %v, want [2]", got)
	}
}

func TestMedian(t *testing.T) {
	for _, c := range []struct {
		in   []float64
		want float64
	}{{nil, 0}, {[]float64{4}, 4}, {[]float64{9, 1, 3}, 3}, {[]float64{5, 2}, 3.5}, {[]float64{8, 1, 4, 2}, 3}} {
		if got := median(c.in); got != c.want {
			t.Errorf("median(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
