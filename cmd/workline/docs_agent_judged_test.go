package main_test

import (
	"regexp"
	"strings"
	"testing"
)

// twelveDocs are the user docs whose sources were too wide for the
// documentalist's agent to judge them on their own.
var twelveDocs = []string{
	"README.md",
	"docs/main-after-merge.md",
	"docs/local-line-review.md",
	"docs/local-line-steps.md",
	"docs/github/propose-job.md",
	"roles/developer/README.md",
	"roles/tester/README.md",
	"roles/documentalist/docs/push-local.md",
	"roles/product-owner/docs/outputs.md",
	"roles/product-owner/docs/run.md",
	"roles/product-owner/docs/tracking.md",
	"roles/product-owner/docs/writing.md",
}

// Judged by the agent
//
// Given each of the 12 docs,
// When `workline docs --ai none --since <root commit>` runs,
// Then none is reported "sources too wide", "could not vouch" nor
// "judged in parts".
func TestTwelveDocsAreJudgedByTheAgent(t *testing.T) {
	out := userPageDocsRun(t, false)
	line := regexp.MustCompile(`(?m)^\s+[a-z-]+ (\S+?): (.*)$`)
	for _, m := range line.FindAllStringSubmatch(out, -1) {
		doc := m[1]
		known := false
		for _, d := range twelveDocs {
			if d == doc {
				known = true
			}
		}
		if !known {
			continue
		}
		for _, phrase := range []string{"sources too wide", "could not vouch", "in parts"} {
			if strings.Contains(m[2], phrase) {
				t.Errorf("%s is reported %q:\n%s", doc, phrase, m[0])
			}
		}
	}
}
