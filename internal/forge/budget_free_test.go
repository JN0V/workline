package forge

import "testing"

// The rate_limit read costs no quota and is not counted in Calls (#2460).
func TestBudgetReadIsNotCounted(t *testing.T) {
	fakeGH(t, `echo '{"resource":"core","remaining":250,"limit":1000,"reset":1793539440}'
`)
	sent0, _ := Calls()
	b, err := (&github{repo: t.TempDir()}).Budget()
	if err != nil || b.Remaining != 250 || b.Limit != 1000 {
		t.Fatalf("budget %+v, %v: want 250 of 1000", b, err)
	}
	if sent, _ := Calls(); sent != sent0 {
		t.Errorf("%d calls counted for rate_limit, want none", sent-sent0)
	}
}
