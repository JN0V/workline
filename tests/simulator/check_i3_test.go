package simulator

import (
	"fmt"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// TestI3CatchUpAsProgress: I3 lets a machine error's record catch up to a
// state further on the line with its count started again at 1 (#2671),
// and still fails one that moves the record backwards or adds more than
// one hop.
func TestI3CatchUpAsProgress(t *testing.T) {
	cfg, err := routing.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	item := func(state string, hops int, labels ...string) forge.FakeItem {
		body := fmt.Sprintf(`<!-- workline:line-record {"state":%q,"hops":%d} -->`, state, hops)
		return forge.FakeItem{ID: 19, Labels: labels, Comments: []forge.FakeComment{{Body: body}}}
	}
	ready := []string{"bug", "workline:ready"}
	claim := []string{"bug", "workline:developing"}
	refine := []string{"bug", "workline:to-refine"}
	for _, c := range []struct {
		name  string
		role  string
		b, a  forge.FakeItem
		moved bool
	}{
		{"claim, catch-up refine to ready, hops again 1", "developer", item("refine", 4, ready...), item("ready", 1, claim...), false},
		{"claim, catch-up refine to ready, one hop more", "developer", item("refine", 4, ready...), item("ready", 5, claim...), true},
		{"claim, catch-up refine to ready, two hops more", "developer", item("refine", 4, ready...), item("ready", 6, claim...), true},
		{"claim, catch-up ready to refine: backwards", "developer", item("ready", 4, ready...), item("refine", 1, claim...), true},
		{"catch-up refine to ready, hops again 1", "tester", item("refine", 4, ready...), item("ready", 1, ready...), false},
		{"catch-up refine to ready, hops 2", "tester", item("refine", 4, ready...), item("ready", 2, ready...), true},
		{"catch-up ready to refine: backwards, hops 1", "product-owner", item("ready", 3, refine...), item("refine", 1, refine...), true},
		{"same state, hops reset to 1", "developer", item("ready", 4, ready...), item("ready", 1, ready...), true},
		{"same state, two hops more", "developer", item("ready", 4, ready...), item("ready", 6, ready...), true},
		{"nothing moved", "developer", item("ready", 4, ready...), item("ready", 4, ready...), false},
	} {
		if got := machineMoved(cfg, c.role, c.b, c.a); got != c.moved {
			t.Errorf("%s: moved %v, want %v", c.name, got, c.moved)
		}
	}
}
