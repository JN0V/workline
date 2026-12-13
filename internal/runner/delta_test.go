package runner

import (
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
)

// An answer to a delta re-ask is laid over the one refused: a patch
// replaces the patch of its file, a covers entry the one of its scenario,
// anything else is added once; what it leaves out is kept.
func TestOverDelta(t *testing.T) {
	patch := func(file, content string) intent.Intention {
		return intent.Intention{Kind: "patch", Value: map[string]any{"file": file, "content": content}}
	}
	covers := func(sc, id string) intent.Intention {
		return intent.Intention{Kind: "covers", Value: map[string]any{"scenario": sc, "tests": []any{id}}}
	}
	note := intent.Intention{Kind: "note", Value: "assumes: mul takes two numbers"}
	prev := []intent.Intention{patch("t/a.sh", "a1"), patch("t/b.sh", "b1"), covers("A", "a"), covers("B", "b"), note}
	next := []intent.Intention{patch("t/b.sh", "b2"), covers("b", "b_fixed"), note, {Kind: "note", Value: "assumes: more"}}
	got := overDelta(prev, next)
	want := []intent.Intention{patch("t/a.sh", "a1"), covers("A", "a"), note, patch("t/b.sh", "b2"), covers("b", "b_fixed"), {Kind: "note", Value: "assumes: more"}}
	if len(got) != len(want) {
		t.Fatalf("laid over: %v\nwant %v", got, want)
	}
	for i := range want {
		if got[i].Kind != want[i].Kind || intent.PatchFiles(got[i].Value) == nil && got[i].Kind == "patch" {
			t.Fatalf("item %d: %v, want %v", i, got[i], want[i])
		}
	}
	if m := got[3].Value.(map[string]any); m["content"] != "b2" {
		t.Errorf("the changed file is not the delta's: %v", m)
	}
	if m := got[4].Value.(map[string]any); m["scenario"] != "b" {
		t.Errorf("a covers entry of the same scenario, its case aside, not replaced: %v", got)
	}
}

// A delta's patch with an empty content, or none (`content:`), drops that
// file's patch from the answer: a test withdrawn, its scenario kept as
// today (#1156). A file named in no patch of the delta is kept.
func TestOverDeltaDropsAFileSentEmpty(t *testing.T) {
	patch := func(file string, content any) intent.Intention {
		return intent.Intention{Kind: "patch", Value: map[string]any{"file": file, "content": content}}
	}
	prev := []intent.Intention{patch("t/a.sh", "a1"), patch("t/b.sh", "b1"), patch("t/c.sh", "c1")}
	got := overDelta(prev, []intent.Intention{patch("t/a.sh", ""), patch("t/b.sh", nil)})
	if len(got) != 1 || intent.PatchFiles(got[0].Value)[0] != "t/c.sh" {
		t.Fatalf("t/a.sh and t/b.sh sent empty not dropped, or t/c.sh not kept: %v", got)
	}
}
