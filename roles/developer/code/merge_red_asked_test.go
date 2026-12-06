package developer

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/devmark"
)

// The merge's red asked (#2556)
// Given a settled merge round whose proof read its own reds,
// When the next round reads what it asks,
// Then those reds are asked, still while each round since pushed red,
// and no more once a round pushed nothing, pushed green, or the merge
// failed.
func TestMergeRedsAskedUntilFixed(t *testing.T) {
	merge := devmark.Round{N: 1, Asked: []string{"merge main in: it conflicts with main in lib.sh"}, Result: devmark.Red, Merge: "settled", Own: []string{"tests.test_sub"}}
	keys := func(a devmark.Act) []string {
		var out []string
		for _, x := range mergeReds(a) {
			out = append(out, x.Key)
		}
		return out
	}
	for _, c := range []struct {
		name   string
		rounds []devmark.Round
		want   []string
	}{
		{"the merge round red", []devmark.Round{merge}, []string{"merge-red|tests.test_sub"}},
		{"a round since still red", []devmark.Round{merge, {N: 2, Result: devmark.Red, Own: []string{"tests.test_sub", "T.new"}}}, []string{"merge-red|tests.test_sub", "merge-red|T.new"}},
		{"fixed", []devmark.Round{merge, {N: 2, Result: devmark.Green}}, nil},
		{"no fix pushed", []devmark.Round{merge, {N: 2, Result: "no-code"}}, nil},
		{"the merge green", []devmark.Round{{N: 1, Result: devmark.Green, Merge: "settled"}}, nil},
		{"the merge failed", []devmark.Round{{N: 1, Result: "no-code", Merge: "failed"}}, nil},
		{"a review round red, no merge", []devmark.Round{{N: 1, Result: devmark.Red, Own: []string{"T.x"}}}, nil},
	} {
		if got := keys(devmark.Act{Rounds: c.rounds}); !slices.Equal(got, c.want) {
			t.Errorf("%s: asked %v, want %v", c.name, got, c.want)
		}
	}
}

// A merge's red, asked, is named in the round's lines and the record.
func TestMergeRedNamed(t *testing.T) {
	a := devmark.Act{Rounds: []devmark.Round{{N: 1, Asked: []string{"merge main in: it conflicts with main in lib.sh"}, Result: devmark.Red, Merge: "settled", Own: []string{"tests.test_sub"}}}}
	asked := mergeReds(a)
	if got := texts(asked); len(got) != 1 || !strings.Contains(got[0], "`tests.test_sub`") {
		t.Errorf("texts = %v, want the test named", got)
	}
	if got := mergeRedTests(asked); !slices.Equal(got, []string{"tests.test_sub"}) {
		t.Errorf("mergeRedTests = %v", got)
	}
	if got := recordBody(a); !strings.Contains(got, "main merged in, its conflicts settled, the tests red on `tests.test_sub`") {
		t.Errorf("the record does not say the merge and its red:\n%s", got)
	}
}
