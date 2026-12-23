package tests

import (
	"os"
	"strings"
	"testing"
)

// The install says it (#3260)
// Given a person who follows the GitHub install page on a public
// repository,
// When they read its steps to set up,
// Then the loop's template is among the files they copy there, linked
// by its path: no later step turns it on.
func TestInstallCopiesTheLoop(t *testing.T) {
	docsTestsOnly(t)
	data, err := os.ReadFile("../docs/install/github.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(data), "\n## Set up\n")
	if !ok {
		t.Fatal("docs/install/github.md: no section ## Set up")
	}
	setUp, _, _ := strings.Cut(after, "\n## ")
	if !strings.Contains(setUp, "defaults/ci/github/workline-loop.yml") {
		t.Errorf("docs/install/github.md, ## Set up: the loop's template is not among the files copied:\n%s", setUp)
	}
}
