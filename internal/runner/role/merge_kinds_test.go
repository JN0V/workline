package role

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Given a project's merge policy, When its config is read, Then the kinds
// that merge with no person's yes are its level's and those `merge.alone`
// lists, every one of the eight kinds accepted, none level read as
// `cautious`.
func TestMergeKinds(t *testing.T) {
	for _, tc := range []struct {
		name, merge string
		want        []string
	}{
		{"a list alone", `{alone: [fix]}`, []string{"fix"}},
		{"every kind", `{alone: [contributor, task, feature, fix, reader, docs, derived, records]}`, MergeAlone},
		{"cautious adds to none", `{autonomy: cautious, alone: [docs]}`, []string{"docs"}},
		{"normal as today", `{autonomy: normal}`, []string{"records", "derived", "docs", "fix"}},
		{"normal and reader", `{autonomy: normal, alone: [reader, fix]}`, []string{"records", "derived", "docs", "reader", "fix"}},
		{"enterprising as today", `{autonomy: enterprising}`, []string{"records", "derived", "docs", "fix", "feature", "task"}},
		{"nothing listed", `{autonomy: cautious}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte("merge: "+tc.merge+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			c, err := LoadProjectConfig(repo)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Merge.Kinds(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("kinds %v, want %v", got, tc.want)
			}
			if c.Merge.Autonomy == "" {
				t.Error("no level left empty, not read as cautious")
			}
		})
	}
}
