package backlog

import (
	"fmt"
	"testing"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// priorityLabel is the label the engine writes for a priority level.
func priorityLabel(l int) string {
	label, _ := scale.Used.Priority.Family.Label(l)
	return label.Name
}

// The backlog's order: an Urgent issue (priority 1) first, whatever its
// milestone; then the nearest milestone in version order, none last; then
// the priority, none after 4; then the lowest number.
func TestOrder(t *testing.T) {
	issues := []forge.Issue{
		{ID: 1},
		{ID: 2, Labels: []string{priorityLabel(1)}},
		{ID: 3, Milestone: "v1.10.0"},
		{ID: 4, Milestone: "v1.9.0", Labels: []string{priorityLabel(4)}},
		{ID: 5, Milestone: "v1.9.0", Labels: []string{priorityLabel(2)}},
		{ID: 6, Milestone: "v1.9.0"},
		{ID: 7, Milestone: "v1.9.0", Labels: []string{priorityLabel(2)}},
	}
	record.Order(issues)
	var got []int
	for _, is := range issues {
		got = append(got, is.ID)
	}
	if want := "[2 5 7 4 6 3 1]"; fmt.Sprint(got) != want {
		t.Fatalf("order = %v, want %s", got, want)
	}
}

// Milestones ranked by their due date, the earlier first, one with a date
// before one without; the title, as a version, when neither has one or
// both the same.
func TestOrderByDueDate(t *testing.T) {
	issues := []forge.Issue{
		{ID: 1, Milestone: "v1.9.0"},
		{ID: 2, Milestone: "v1.10.0"},
		{ID: 3, Milestone: "Autumn", MilestoneDue: "2026-11-30"},
		{ID: 4, Milestone: "v2.0.0", MilestoneDue: "2026-10-31"},
		{ID: 5, Milestone: "v1.8.0", MilestoneDue: "2026-11-30"},
		{ID: 6},
	}
	record.Order(issues)
	if got, want := ids(issues), "[4 3 5 1 2 6]"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
	ms := []forge.Milestone{{Title: "v1.9.0"}, {Title: "v3.0.0", Due: "2026-12-01"}, {Title: "v2.0.0", Due: "2026-11-01"}}
	if got := NextMilestone(t.TempDir(), ms); got != "v2.0.0" {
		t.Fatalf("next milestone = %q, want v2.0.0", got)
	}
}

func ids(issues []forge.Issue) string {
	var got []int
	for _, is := range issues {
		got = append(got, is.ID)
	}
	return fmt.Sprint(got)
}

// A blocked issue comes after its open blockers, whatever its labels; a
// blocker not among them — closed — holds nothing back (ADR-0028).
func TestOrderBlocked(t *testing.T) {
	issues := []forge.Issue{
		{ID: 1, Labels: []string{priorityLabel(1)}, BlockedBy: []int{3}},
		{ID: 2, Labels: []string{priorityLabel(2)}, Body: "Blocked by #9."},
		{ID: 3, Labels: []string{priorityLabel(4)}},
	}
	if cycles := record.Order(issues); len(cycles) > 0 || ids(issues) != "[2 3 1]" {
		t.Fatalf("order = %s, cycles %v; want [2 3 1], none", ids(issues), cycles)
	}
}

// A cycle is reported once and the order still ends, its first by Less
// placed first.
func TestOrderCycle(t *testing.T) {
	issues := []forge.Issue{
		{ID: 1, Body: "Blocked by #2."},
		{ID: 2, BlockedBy: []int{1}},
		{ID: 3, Body: "Blocked by #1"},
	}
	cycles := record.Order(issues)
	if fmt.Sprint(cycles) != "[[1 2 1]]" || ids(issues) != "[1 2 3]" {
		t.Fatalf("order = %s, cycles %v", ids(issues), cycles)
	}
	if CycleText(cycles[0]) != "#1 waits on #2, #2 waits on #1" {
		t.Fatal(CycleText(cycles[0]))
	}
	// An issue that only waits on a cycle is never placed to break it.
	issues = []forge.Issue{{ID: 1, BlockedBy: []int{2}}, {ID: 2, BlockedBy: []int{3}}, {ID: 3, BlockedBy: []int{2}}}
	if cycles := record.Order(issues); fmt.Sprint(cycles) != "[[2 3 2]]" || ids(issues) != "[2 1 3]" {
		t.Fatalf("order = %s, cycles %v", ids(issues), cycles)
	}
}

// The engine's line is rewritten with a blocker added; a person's is kept.
func TestWithBlockers(t *testing.T) {
	body := WithBlockers("Text.\n\nblocked by: #4", []int{7})
	body = WithBlockers(body, []int{5, 7})
	want := "Text.\n\nblocked by: #4\n\nBlocked by #5, #7. " + record.BlockedByMarker
	if body != want {
		t.Fatalf("body = %q, want %q", body, want)
	}
	if got := fmt.Sprint(record.Blockers(forge.Issue{ID: 9, Body: body, BlockedBy: []int{6}})); got != "[4 5 6 7]" {
		t.Fatal(got)
	}
}
