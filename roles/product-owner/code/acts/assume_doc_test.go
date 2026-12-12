package acts

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Given the refine spec, When I read how a late answer is marked, Then it
// shows the exact text assume.go writes: the login bare, never an @ mention.
func TestRefineSpecShowsTheLateAnswerMarkAsWritten(t *testing.T) {
	body := WithAssumption("## Need\n\nThe plain line.\n", AssumptionLine("2026-11-02", "the question unanswered", "CSV"))
	lines := Assumptions(WithAnswered(body, "@ann", "2026-11-04"))
	if len(lines) != 1 {
		t.Fatalf("assumptions = %q", lines)
	}
	const lead, tail = "Answered by ", ": their answer stands over it"
	line := lines[0]
	if !strings.Contains(line, lead+"ann on 2026-11-04"+tail) {
		t.Fatalf("the mark written is not the one expected: %q", line)
	}

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "spec", "backlog-acts", "refine-questions.md"))
	if err != nil {
		t.Fatal(err)
	}
	spec := string(raw)
	if strings.Contains(spec, lead+"@") {
		t.Errorf("the spec shows the mark with an @ (%q) that the code never writes", lead+"@")
	}
	shown := regexp.MustCompile(regexp.QuoteMeta(lead) + `[^@\s]\S* on \S+` + regexp.QuoteMeta(tail))
	if !shown.MatchString(spec) {
		t.Errorf("the spec does not show the mark as written: %q <login> on <day>%s", lead, tail)
	}
}
