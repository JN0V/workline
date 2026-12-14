// Package reviewmark is what the reviewer's words are, as other roles
// write and read them: its name as a project routes it, and the tester's
// answer to a test finding of a review (ADR-0070 §6 e).
package reviewmark

import (
	"fmt"
	"strings"
)

// Name is the reviewer's role, as a project routes it.
const Name = "reviewer"

// TesterAnswer is the tester's answer to a test finding of this review,
// found on found and titled title, its thread at url: what it did, text —
// a test added, or **None needed** and why. The title names the finding
// the answer is for, its line moved or another finding on the same line.
func TesterAnswer(found, title, url, text string) string {
	on := ""
	if found != "" {
		on = " on `" + found + "`"
		if t := strings.ReplaceAll(FindingTitle(title), "”", "\""); t != "" {
			on += ", “" + t + "”"
		}
	}
	return fmt.Sprintf("**The tester** answers a test finding of this review%s, sent to its Draft ([the thread](%s)): %s", on, url, text)
}

// FindingTitle is a finding's title as a row, its line or the record
// says it: its severity, its why, what it was grouped with and where it
// was found left out.
func FindingTitle(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "Important:")
	for _, sep := range []string{" — ", "; also ", " (found "} {
		s, _, _ = strings.Cut(s, sep)
	}
	return strings.TrimSpace(s)
}
