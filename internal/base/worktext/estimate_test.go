package worktext

import "testing"

// An estimate re-planned is no change of the text
// Given a Scope's estimate "about 2 lines" rewritten "about 6 lines",
// and one whose target is rewritten too,
// When both are read without their estimates,
// Then the first reads as the text it was, the second does not.
func TestWithoutEstimates(t *testing.T) {
	was := "## Scope\n\n- `lib.sh`: a `mul` function beside `add`, about 2 lines.\n"
	replanned := "## Scope\n\n- `lib.sh`: a `mul` function beside `add`, about 6 lines.\n"
	narrowed := "## Scope\n\n- `lib.sh`: a `mul` function alone, about 1 lines.\n"
	if WithoutEstimates(was) != WithoutEstimates(replanned) {
		t.Errorf("an estimate re-planned reads as a change: %q, %q", WithoutEstimates(was), WithoutEstimates(replanned))
	}
	if WithoutEstimates(was) == WithoutEstimates(narrowed) {
		t.Errorf("a target narrowed reads as no change: %q", WithoutEstimates(narrowed))
	}
	if got := WithoutEstimates("About 1,200 new lines, in `core/`."); got != "About N new lines, in `core/`." {
		t.Errorf("got %q", got)
	}
}

// The estimate is read as the product owner writes a size
// Given Scopes saying a size "about N lines", a few words between, one a
// file, one of tests, a total with its parts, or none,
// When the developer reads the estimate,
// Then it reads N, commas aside, the sizes of code summed, tests left
// out, a total alone; none is 0, nothing measured.
func TestEstimate(t *testing.T) {
	for scope, want := range map[string]int{
		"- `lib.sh`: about 200 lines of non-test Go.":                                                            200,
		"About 1,200 new lines, in `core/`.":                                                                     1200,
		"- `a.go`, about 50 lines; `b.go`, about 9 lines":                                                        59,
		"- `a.go`: about 50 lines.\n- `a_test.go`: about 80 lines of tests, about 30 test lines in `b_test.go`.": 50,
		"About 20 lines in tests/, about 12 new lines in `cli.go`":                                               12,
		"About 200 lines: about 150 lines in `a.go`, about 50 lines in `b.go`.":                                  200,
		"- `lib.sh`: a `mul` function.":                                                                          0,
		"about two hundred lines":                                                                                0,
	} {
		if got := Estimate(scope); got != want {
			t.Errorf("Estimate(%q) = %d, want %d", scope, got, want)
		}
	}
}
