package record

import "testing"

// A guard's judgement is said and read back the same: on in its state,
// another state, or Blocked for a person, a blocked naming none on;
// another issue's, or another act's line, reads as none.
func TestGuardSaidReadsBack(t *testing.T) {
	for _, c := range []struct {
		p    Proposal
		want string
	}{
		{Proposal{Do: "unblock", Issue: 3, To: "tests", Guard: "tests", Why: "the next run settles it"}, ""},
		{Proposal{Do: "unblock", Issue: 3, To: "refine", Guard: "tests", Why: "its Validation must say"}, "refine"},
		{Proposal{Do: "blocked", Issue: 3, Guard: "tests", Person: true, Why: "a product decision"}, "blocked"},
		{Proposal{Do: "blocked", Issue: 3, Guard: "tests", Why: "a role can settle it"}, ""}, // no person named: on
	} {
		said := Describe(c.p, "Closed")
		if to, ok := GuardRead(said, 3); !ok || to != c.want {
			t.Errorf("%q read as %q, %v; want %q", said, to, ok, c.want)
		}
		if _, ok := GuardRead(said, 4); ok {
			t.Errorf("%q read for #4", said)
		}
	}
	if _, ok := GuardRead(Describe(Proposal{Do: "unblock", Issue: 3, To: "refine", Why: "x"}, "Closed"), 3); ok {
		t.Error("a block read again read as a guard's judgement")
	}
}
