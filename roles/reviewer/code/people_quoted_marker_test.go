package reviewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// quotedMarkerSaid is what peopleSaid gives for a merge request 7
// carrying the one comment given, on a simulated forge whose own
// account is workline-bot.
func quotedMarkerSaid(t *testing.T, comment string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"issues": [], "merge-requests": [{"id": 7, "branch": "change", "title": "z", "labels": [], "comments": [`+comment+`]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_APP_ID", "")
	t.Setenv("WORKLINE_FORGE", "fake:"+path)
	t.Setenv("WORKLINE_TARGET", "merge-request:7")
	got, _ := peopleSaid(t.TempDir(), nil, 160)
	return got
}

// Quoted marker heard: Given a person of the project who comments on
// the merge request quoting a marker name, When the verifier reads what
// the people said, Then that comment is among it.
func TestPeopleSaidKeepsAPersonsCommentQuotingAMarker(t *testing.T) {
	got := quotedMarkerSaid(t, `{"body": "Send it back: drop the `+"`<!-- workline:verdict -->`"+` line.", "author": "maintainer", "insider": true}`)
	if !strings.Contains(got, "maintainer (the latest):") || !strings.Contains(got, "Send it back: drop the") {
		t.Errorf("peopleSaid lacks the person's comment quoting a marker:\n%s", got)
	}
}

// Own comments still skipped: Given a comment workline's own account
// wrote, carrying a marker, When the verifier reads what the people
// said, Then it is left out.
func TestPeopleSaidLeavesOutAnOwnCommentCarryingAMarker(t *testing.T) {
	got := quotedMarkerSaid(t, `{"body": "the developer's state\n\n<!-- workline:developer -->", "author": "workline-bot", "insider": true}`)
	if got != "" {
		t.Errorf("peopleSaid holds workline's own comment:\n%s", got)
	}
}
