package doctor

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/role"
)

// The merge's line names its kinds: Given `merge: {alone: [fix]}` with
// no level written, the project's default `enterprising`, When the
// doctor says the levels, Then the merge's line names `fix` as merging
// with no person's yes, and no `cautious` the person never wrote; at
// `normal`, it names the level and its kinds.
func TestLevelsMergeNamesListedKinds(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	o := Options{Repo: t.TempDir(), RolesDir: filepath.Join(filepath.Dir(here), "..", "..", "..", "roles")}
	line := &routing.Config{Events: map[string][]string{"pre-commit": {"product-owner"}}}
	for _, tc := range []struct {
		merge     role.Merge
		want, not string
	}{
		{role.Merge{Autonomy: "cautious", Alone: []string{"fix"}}, "the merge runs by its own key, `merge`, whatever the project's default: with no person's yes, once their gates pass: fix", "cautious"},
		{role.Merge{Autonomy: "cautious"}, "nothing merges with no person's yes", "cautious"},
		{role.Merge{Autonomy: "normal", Alone: []string{"reader"}}, "the merge runs at normal by its own key, `merge`, whatever the project's default: with no person's yes, once their gates pass: records, derived, docs, reader, fix", ""},
	} {
		var r Report
		m := tc.merge
		levels(&r, o, &role.ProjectConfig{Autonomy: "enterprising", Merge: &m}, line)
		var got string
		for _, c := range r.Checks {
			if c.Where == "merge" {
				got = c.Message
			}
		}
		if !strings.Contains(got, tc.want) || (tc.not != "" && strings.Contains(got, tc.not)) {
			t.Errorf("merge %+v: the doctor says %q; want %q, never %q", tc.merge, got, tc.want, tc.not)
		}
	}
}
