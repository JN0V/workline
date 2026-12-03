package backlog

import "testing"

// A `For a person:` retitle is done on an issue whose whole Scope is a
// person's, and never again on one titled so already: a rerun adds no
// second prefix (#2186).
func TestForAPersonRetitleOnceAndOnlyPersonsScope(t *testing.T) {
	cfg := Config{Level: Normal, Wait: DefaultWait, MovedPercent: 100, Acts: map[string]Setting{"rename": {Mode: Act}}, Scope: []int{7}}
	body := "## Need\n\nCI runs the tests.\n\n---\n\n## Scope\n\nChange `.github/workflows/ci.yml` to run the tests.\n"
	for _, c := range []struct {
		name, title string
		want        bool
	}{
		{"a person-only Scope", "For a person: run the tests in the CI workflow", true},
		{"a second prefix", "For a person: For a person: run the tests", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, repo := personPartFixture(t, body)
			if !c.want {
				if err := f.SetTitle(7, "For a person: run the tests"); err != nil {
					t.Fatal(err)
				}
			}
			rename := Proposal{Do: "rename", Issue: 7, Title: c.title, Why: "only a person changes a workflow"}
			plan, err := Decide(f, repo, role, cfg, map[int]Proposal{0: rename}, []int{7}, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			done := false
			for _, d := range plan.Decisions {
				done = done || d.Act.Do == "rename" && d.Mode == Act
			}
			if done != c.want {
				t.Errorf("rename to %q done = %v, want %v: %+v %+v", c.title, done, c.want, plan.Decisions, plan.Findings)
			}
		})
	}
}
