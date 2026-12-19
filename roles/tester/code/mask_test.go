package tester

import (
	"strings"
	"testing"
)

// A test command printing a token's value is quoted with *** in its
// place; a line holding no secret is quoted as it printed (#1215).
func TestCommandOutputMasked(t *testing.T) {
	t.Setenv("GH_TOKEN", "fake-value-for-test-1215")
	tree := reportTree(t, []string{"pom.xml"}, nil)
	s := Settings{Report: "junit.xml", Command: `echo "error: login refused for $GH_TOKEN"; echo "error: kapt failed"; exit 1`}
	r, f := runIn(tree, s, "here")
	if f == nil || f.Rule != "report-missing" {
		t.Fatalf("runIn: %+v, want report-missing", f)
	}
	for what, got := range map[string]string{"finding": f.Message, "output": r.output, "reason": told(r.output, "")} {
		if strings.Contains(got, "fake-value") || !strings.Contains(got, "error: login refused for ***") {
			t.Errorf("%s not masked: %q", what, got)
		}
		if !strings.Contains(got, "error: kapt failed") {
			t.Errorf("%s lost a line holding no secret: %q", what, got)
		}
	}
}

// A secret in a report's text, past where a line is cut, is masked
// before the cut: no part of it reaches the red-read, nor the judge's
// facts (#3165).
func TestReportTextMaskedBeforeTheCut(t *testing.T) {
	secret := "s3cr3tvalue-abcdefghijkl"
	t.Setenv("MY_TOKEN", secret)
	r := ran{faults: map[string]string{"a.b": strings.Repeat("x", 290) + secret}, erred: map[string]string{"a.b": ""}}
	got := failingLine(r, "a.b", "base\nnew\n", "base\n")
	if strings.Contains(got, "s3cr3t") || !strings.Contains(got, "new") {
		t.Errorf("red-read %q: a part of the secret shown, or the new line lost", got)
	}
	var b strings.Builder
	(&redFirst{before: "base\n"}).said(&b, "base\n"+strings.Repeat("y", 290)+secret+"\n")
	if strings.Contains(b.String(), "s3cr3t") {
		t.Errorf("facts show a part of the secret:\n%s", b.String())
	}
}
