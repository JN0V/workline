package steer

import (
	"slices"
	"testing"
)

// The guard lists what its rule holds: the CI's files, a gate's, what
// CODEOWNERS lists; with no CODEOWNERS, the agent files and the pages
// they link to (#2483).
func TestGuardListed(t *testing.T) {
	repo, tip := commit(t, map[string]string{
		"CODEOWNERS":               ".github/ @owner\ndocs/policy/ @owner\n/unowned.md\n",
		".github/workflows/ci.yml": "name: ci\n",
		".workline/config.yaml":    "gates:\n  lint:\n    checks:\n      - run: sh lint.sh\n",
		"lint.sh":                  "true\n",
		"docs/policy/rules.md":     "# Rules\n",
	})
	g := ReadGuard(repo, tip)
	got, err := g.Listed()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{".github/workflows/", ".workline/", ".gitlab-ci.yml", "lint.sh", ".github/", "docs/policy/", "CODEOWNERS"} {
		if !slices.Contains(got, want) {
			t.Errorf("Listed() = %q, lacks %q", got, want)
		}
	}
	if slices.Contains(got, "/unowned.md") {
		t.Errorf("Listed() = %q, holds a rule naming no owner", got)
	}
	for p, want := range map[string]string{".github/workflows/ci.yml": GateFile, "lint.sh": GateFile, "docs/policy/rules.md": SteeringFile, "src/a.go": ""} {
		if r := g.Rule(p); r != want {
			t.Errorf("Rule(%s) = %q, want %q", p, r, want)
		}
	}

	repo, tip = commit(t, map[string]string{"AGENTS.md": "Read [the rules](docs/rules.md).\n", "docs/rules.md": "# Rules\n"})
	got, err = ReadGuard(repo, tip).Listed()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "docs/rules.md") || slices.Contains(got, "AGENTS.md") {
		t.Errorf("Listed() with no CODEOWNERS = %q, want the linked page, the agent files by name", got)
	}
}
