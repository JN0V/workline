package devmark

import "testing"

// An estimate re-planned is no change of the issue's body
// Given a body whose Scope estimates "about 2 lines", its mark kept,
// When the product owner rewrites the estimate alone, or narrows its
// target, or a record from before kept the body's digest with its
// estimate,
// Then only the target narrowed is a change; the old record's mark
// still reads its own body as the same.
func TestBodyChangedLeavesTheEstimateOut(t *testing.T) {
	was := "## Need\n\nI want to multiply.\n\n## Scope\n\n- `lib.sh`: a `mul` function beside `add`, about 2 lines.\n"
	replanned := "## Need\n\nI want to multiply.\n\n## Scope\n\n- `lib.sh`: a `mul` function beside `add`, about 6 lines.\n"
	narrowed := "## Need\n\nI want to multiply.\n\n## Scope\n\n- `lib.sh`: a `mul` function alone, about 1 lines.\n"
	mark := BodyMark(was)
	if BodyChanged(mark, replanned) {
		t.Error("an estimate re-planned reads as a change")
	}
	if !BodyChanged(mark, narrowed) {
		t.Error("a target narrowed reads as no change")
	}
	if BodyChanged(Digest(was), was) {
		t.Error("a record from before, its estimate in its digest, reads its own body as changed")
	}
}
