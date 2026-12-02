package main_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Spec says the product owner first
//
// Given the size spec (docs/spec/backlog-acts/refine-size.md),
// When a person reads what happens at the backstop,
// Then it says the product owner is asked once to split the issue, and a
// person is called only if it cannot.
func TestSizeSpecSaysTheProductOwnerFirstAtTheBackstop(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(userRepo, refineDir, "refine-size.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, granting, ok := strings.Cut(string(data), "## Granting a size")
	if !ok {
		t.Fatal("refine-size.md has no `Granting a size` section")
	}
	if rest, _, cut := strings.Cut(granting, "\n## "); cut {
		granting = rest
	}
	text := strings.Join(strings.Fields(granting), " ")
	asked := regexp.MustCompile(`(?i)product owner[^.;]{0,80}\bonce\b[^.;]{0,80}\bsplit`)
	if !asked.MatchString(text) {
		t.Errorf("the backstop paragraph does not say the product owner is asked once to split the issue: %s", text)
	}
	only := regexp.MustCompile(`(?i)\bperson\b[^.;]{0,80}\bonly (?:if|when|after)\b[^.;]{0,60}\b(?:cannot|can't|can not|no split|unable|does not|doesn't|fails|declines)|\b(?:if|when) (?:it|the product owner|that) (?:cannot|can't|can not|does not|doesn't|is unable|fails)\b[^.;]{0,60}\bperson\b|\bperson\b[^.;]{0,80}\bunless\b[^.;]{0,60}\bsplit`)
	if !only.MatchString(text) {
		t.Errorf("the backstop paragraph does not say a person is called only if the product owner cannot split the issue: %s", text)
	}
	always := regexp.MustCompile(`(?i)\b(?:always|whatever|regardless)\b`)
	if m := always.FindString(text); m != "" {
		t.Errorf("the backstop paragraph calls a person whatever the product owner does (%q): %s", m, text)
	}
}
