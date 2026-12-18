package record

import (
	"strings"
	"testing"
)

// A parent a person's part was split off (#2186): its comment keeps the
// note that leaves it to a person, pointing to that part.
func TestPersonsPartSaidOnItsParent(t *testing.T) {
	said := FormatState(State{Confirmed: "abc1234", Split: []int{8, 9}, Persons: []int{9}})
	for _, want := range []string{"**The product owner** leaves this issue to a person, in #9.", "#9, split off it, changes files only a person changes", "a person does #9"} {
		if !strings.Contains(said, want) {
			t.Errorf("the parent's comment does not say %q:\n%s", want, said)
		}
	}
	st, _, err := ReadState([]string{said + "\n\n" + StateMarker("product-owner")}, "product-owner")
	if err != nil || st == nil || len(st.Persons) != 1 || st.Persons[0] != 9 {
		t.Errorf("the person's part is not read back: %+v %v", st, err)
	}
	if said := FormatState(State{Confirmed: "abc1234", Split: []int{8, 9}}); strings.Contains(said, "leaves this issue to a person") {
		t.Errorf("a split with no person's part says it is left to a person:\n%s", said)
	}
}
