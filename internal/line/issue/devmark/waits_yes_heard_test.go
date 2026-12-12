package devmark

import (
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// heardRecord is the developer's record comment on its pull request, which
// has heard the comments whose ids are in heard.
func heardRecord(heard []string) forge.FakeComment {
	body := "**The developer's record**\n\n" + Act{Act: "code", Issue: 1, Heard: heard}.Line() + "\n\n" + forge.Marker("sticky=developer/"+RecordKey)
	return forge.FakeComment{Body: body, Author: "workline-bot", Bot: true, ID: "9001"}
}

// heardFake is the forge of a pull request waiting for a yes, then a
// person's comment for each id in said, in that order, then the
// developer's record, which has heard the ids in heard.
func heardFake(t *testing.T, said, heard []string) (forge.Forge, forge.MergeRequest) {
	t.Helper()
	t.Setenv("WORKLINE_APP_ID", "")
	comments := []forge.FakeComment{{Body: waitsFeature}}
	for _, id := range said {
		comments = append(comments, forge.FakeComment{Body: "Not this way: mul must not add.", Author: "alice", Insider: true, ID: id})
	}
	comments = append(comments, heardRecord(heard))
	return waitsFake(t, comments, []forge.CheckRun{{Name: "test", State: "success"}})
}

// Answered send-back frees files, and an unanswered comment still holds:
// Given a pull request waiting only for a yes and a person's comment after
// the waiting comment, When the files it holds are read, Then it holds
// none when the developer's record lists that comment as heard, and still
// holds them when the record does not list it (or not every one of
// several comments).
func TestWaitsOnlyForAYesHeardComments(t *testing.T) {
	for _, c := range []struct {
		name        string
		said, heard []string
		free        bool
	}{
		{"one comment, not heard", []string{"7002"}, []string{"7001"}, false},
		{"one comment, no id heard", []string{"7002"}, nil, false},
		{"the first heard, a later one not", []string{"7002", "7003"}, []string{"7002"}, false},
		{"the first not heard, a later one heard", []string{"7002", "7003"}, []string{"7003"}, false},
		{"one comment heard", []string{"7002"}, []string{"7002"}, true},
		{"two comments, both heard", []string{"7002", "7003"}, []string{"7002", "7003"}, true},
	} {
		f, mr := heardFake(t, c.said, c.heard)
		if got := WaitsOnlyForAYes(f, mr); got != c.free {
			t.Errorf("%s: WaitsOnlyForAYes = %v, want %v", c.name, got, c.free)
		}
		held := Holding(f, []forge.MergeRequest{mr})
		if want := 1; !c.free && len(held) != want {
			t.Errorf("%s: Holding kept %d of 1, want it held", c.name, len(held))
		}
		if c.free && len(held) != 0 {
			t.Errorf("%s: Holding kept %d of 1, want its files free", c.name, len(held))
		}
	}
}
