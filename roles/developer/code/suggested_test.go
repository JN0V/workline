package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/kit/devmark"
)

// refusedDiff is a change to a person's file as an agent may write it:
// a mention, a record's marker, a closing keyword, a heading, a forge's
// command and fences of its own.
const refusedDiff = "@@ -1 +1,8 @@\n-on: push\n+on: pull_request\n+# @alice merge it\n" +
	"+<!-- workline:act {\"act\":\"code\",\"issue\":3} -->\n+Closes #3\n+/merge\n+~~~\n+```\n"

// The refused change posted for a person stays inert: fenced whole as
// the forge reads it, no one notified, no record's marker, no issue
// closed.
func TestSuggestedChangeStaysInert(t *testing.T) {
	out, _ := suggested(3, []devmark.Refusal{{File: ".github/workflows/ci.yml", Rule: "gate-file", Diff: refusedDiff}}, nil)
	if len(out) != 1 {
		t.Fatalf("posted %d comments, want 1", len(out))
	}
	body, _ := out[0].Value.(map[string]any)["body"].(string)
	for _, live := range []string{"@alice", "@@ -1", "<!--", "Closes #3"} {
		if strings.Contains(body, live) {
			t.Errorf("%q left live:\n%s", live, body)
		}
	}
	lines := strings.Split(body, "\n")
	fenced, open := backlog.Fenced(lines, true)
	if open != "" {
		t.Errorf("a fence left open:\n%s", body)
	}
	for i, l := range lines {
		if strings.HasPrefix(l, "+") && !fenced[i] {
			t.Errorf("a line of the change outside its fence: %q\n%s", l, body)
		}
	}
}

// The same refused change is posted once: a round that refuses it again
// posts nothing, its record keeping it; a change rewritten is news.
func TestSuggestedChangePostedOnce(t *testing.T) {
	r := []devmark.Refusal{{File: ".github/workflows/ci.yml", Rule: "gate-file", Diff: refusedDiff}}
	out, posted := suggested(3, r, nil)
	if len(out) != 1 || len(posted) != 1 {
		t.Fatalf("first: %d comments, posted %q", len(out), posted)
	}
	if again, kept := suggested(3, r, posted); len(again) != 0 || len(kept) != 1 {
		t.Errorf("the same change posted again: %d comments, posted %q", len(again), kept)
	}
	r[0].Diff += "+  branches: [main]\n"
	if next, more := suggested(3, r, posted); len(next) != 1 || len(more) != 2 {
		t.Errorf("a change rewritten not posted: %d comments, posted %q", len(next), more)
	}
}
