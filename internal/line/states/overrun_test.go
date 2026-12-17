package states

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// A count's question is asked once, whatever the issue's edits
// Given a record holding a count far past, the product owner asked on it
// and no answer yet, and another holding a count it answered,
// When the issue's body changes and its record is due again,
// Then the question asked, and the key answered, are kept: neither is
// asked again; another weighing is not carried.
func TestDueKeepsACountAsked(t *testing.T) {
	refine := routing.State{Name: "refine", Label: "workline:to-refine"}
	a := &count.Asked{Name: "context.budget", Unit: "tokens", Count: 100000, Value: 250000, Far: 2, SetBy: "the reviewer's role.yaml"}
	asked := Record{State: "refine", Body: "0", Hops: 1, Count: a, Weigh: &Weigh{Key: a.Key(), Asked: "2026-12-01T09:00:00Z"}}
	now, ok := due(nil, refine, forge.Issue{Body: "edited"}, "-", "", asked, true)
	if !ok || now.Count == nil || now.Weigh == nil || now.Weigh.Key != a.Key() {
		t.Errorf("asked, no answer yet: %+v, %v; want its count and its question kept", now, ok)
	}
	done := Record{State: "refine", Body: "0", Hops: 1, CountsAnswered: []string{a.Key()}, Weigh: &Weigh{Key: a.Key(), Answer: WeighGo}}
	now, ok = due(nil, refine, forge.Issue{Body: "edited"}, "-", "", done, true)
	if !ok || !slices.Equal(now.CountsAnswered, []string{a.Key()}) {
		t.Errorf("answered: %+v, %v; want its key kept", now, ok)
	}
	other := Record{State: "refine", Body: "0", Hops: 1, Count: a, Weigh: &Weigh{Key: "wip:refine"}}
	if now, _ = due(nil, refine, forge.Issue{Body: "edited"}, "-", "", other, true); now.Weigh != nil {
		t.Errorf("another weighing carried: %+v", now.Weigh)
	}
}
