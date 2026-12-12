package contract

import (
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
)

// Acts: one role offers them, every function set; none offered, the
// shipped registry's lookup says nil: no intention is an act.
func TestActsAreOfferedOnceAndWhole(t *testing.T) {
	plan := func(PlanFrom) (ActsPlan, error) { return nil, nil }
	verify := func(Applying, intent.Intention) error { return nil }
	acts := func() *Acts { return &Acts{Kinds: []string{"close"}, Plan: plan, Verification: verify} }
	r := NewRegistry()
	r.Join("keeps", Role{Acts: acts()})
	if a, n := r.Acts(); a == nil || n != "keeps" {
		t.Errorf("Acts = %v, %q", a, n)
	}
	for what, join := range map[string]func(){
		"a second acts":             func() { r.Join("two", Role{Acts: acts()}) },
		"acts missing Plan":         func() { NewRegistry().Join("x", Role{Acts: &Acts{Verification: verify}}) },
		"acts missing Verification": func() { NewRegistry().Join("x", Role{Acts: &Acts{Plan: plan}}) },
	} {
		if !refused(join) {
			t.Errorf("%s is taken", what)
		}
	}
	restore := UseForTest(NewRegistry())
	defer restore()
	if a := BuiltinActs(); a != nil {
		t.Errorf("none offered: BuiltinActs = %v, want nil", a)
	}
}
