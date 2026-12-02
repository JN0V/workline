package tester

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Said in the docs
// Given a person reads the tester's page on objections,
// When they look for a stalled objection,
// Then it says the 24 hours an objection with no word waits, and who is
// asked: the issue's author.
func TestObjectionsPageSaysTheStalledObjection(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "docs", "objections.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for name, re := range map[string]string{
		"the 24 hours":           `24\s?(h|hours)\b`,
		"who is asked, an author": `(?i)\bauthor\b`,
		"the silence":            `(?i)(silen|stall|no word)`,
	} {
		if !regexp.MustCompile(re).MatchString(page) {
			t.Errorf("the page on objections does not say %s (/%s/)", name, re)
		}
	}
}
