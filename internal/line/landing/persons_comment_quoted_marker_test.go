package landing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// quotedMarkerOpen is what personsCommentOpen says on a merge request
// 2 carrying the given conversation comments and review threads, on a
// simulated forge whose own account is workline-bot.
func quotedMarkerOpen(t *testing.T, comments []forge.FakeComment, threads []forge.FakeThread) string {
	t.Helper()
	t.Setenv("WORKLINE_APP_ID", "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	if comments == nil {
		comments = []forge.FakeComment{}
	}
	data, err := json.Marshal(forge.FakeState{
		MergeRequests: []forge.FakeItem{{
			ID: 2, Branch: "workline/developer/1", Base: "main", Title: "feat: multiply", Labels: []string{},
			Comments: comments, Threads: threads,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	open, err := personsCommentOpen(&forge.Fake{Path: path}, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	return open
}

// Merge holds on it: Given a person's comment quoting a marker name,
// with no answer yet, When the merge runs, Then it holds the pull
// request and says a person's comment has no answer yet: the comment,
// in the conversation or opening a review thread, is the open one the
// hold quotes.
func TestPersonsCommentQuotingAMarkerHoldsTheMerge(t *testing.T) {
	quote := "Send it back: drop the `<!-- workline:verdict -->` line from the output."
	t.Run("in the conversation", func(t *testing.T) {
		open := quotedMarkerOpen(t, []forge.FakeComment{
			{Body: quote, Author: "dana", Insider: true, ID: "11"},
		}, nil)
		if !strings.Contains(open, "Send it back") {
			t.Errorf("personsCommentOpen = %q; want the person's comment quoting a marker, open", open)
		}
	})
	t.Run("opening a review thread", func(t *testing.T) {
		open := quotedMarkerOpen(t, nil, []forge.FakeThread{
			{ID: "21", Path: "lib.sh", Line: 2, Author: "dana", Insider: true, Body: quote},
		})
		if !strings.Contains(open, "Send it back") {
			t.Errorf("personsCommentOpen = %q; want the person's thread quoting a marker, open", open)
		}
	})
}

// Own comments still skipped: Given a comment workline's own account
// wrote, carrying a marker, in the conversation or opening a review
// thread, When the merge runs, Then it is no person's comment waiting
// for an answer, as today.
func TestPersonsCommentOwnWithAMarkerIsNoOpenComment(t *testing.T) {
	own := "Fixed.\n\n<!-- workline:verdict -->"
	if open := quotedMarkerOpen(t, []forge.FakeComment{
		{Body: own, Author: "workline-bot", Insider: true, ID: "12"},
	}, nil); open != "" {
		t.Errorf("personsCommentOpen = %q; want none for workline's own comment", open)
	}
	if open := quotedMarkerOpen(t, nil, []forge.FakeThread{
		{ID: "22", Path: "lib.sh", Line: 2, Author: "workline-bot", Insider: true, Body: own},
	}); open != "" {
		t.Errorf("personsCommentOpen = %q; want none for workline's own thread", open)
	}
}
