package seams

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/runner"
	developer "github.com/JN0V/workline/roles/developer/code"
)

// Seam 1 is a person's comment against the merge hold and the round
// due: one comment on a pull request waiting for a person's yes is read
// by three units. The developer's round is due on it, the merge holds
// the request until a role answers it, and the request holds its files
// until the developer's record lists it as heard. All three must take
// it for a person's, and all three must let it go once answered. The
// round's answer is its comment and its record as the round writes
// them: the round itself takes an agent, which a seam test runs none of.

const holdBranch = "workline/developer/7"

// waitsForAYes is the developer's "Waiting for a person's yes" comment,
// workline's own, on a feature.
var waitsForAYes = forge.FakeComment{Author: "workline-bot", Bot: true, ID: "100",
	Body: devmark.WaitsSaid + ": this is the developer's code for #7, a feature.\n\n" + forge.Marker("merge-waits="+devmark.KindFeature)}

// record is the developer's record on its pull request, workline's own,
// which has heard the person's comments whose ids are in heard.
func record(heard ...string) forge.FakeComment {
	return forge.FakeComment{Author: "workline-bot", Bot: true, ID: "101",
		Body: "**The developer**'s record of this pull request, for its next runs and the auditor.\n\n" +
			devmark.Act{Act: "code", Issue: 7, Code: []string{"src/auth/token.go"}, Heard: heard}.Line() + "\n" +
			forge.Marker("sticky=developer/"+devmark.RecordKey)}
}

// roundReply is the developer's round's comment, posted by a run of the
// line: its answer, naming the test that guards the case.
var roundReply = forge.FakeComment{Author: "workline-bot", ID: "103", Created: "2026-12-02T08:10:00Z",
	Body: "**The developer**, review 2: its fix pushed, the project's tests green.\n\nAnswered: `TestTokenLastsTwoHours` guards it.\n\n" +
		forge.Marker("run=r2/0") + "\n" + forge.Marker("sticky=developer/round")}

// waitingRequest is a project whose developer's branch for issue #7 is
// pushed, green, its pull request open on the fake forge with comments.
// A person gave it their yes at 07:00 UTC, before any comment below: the
// merge weighs it, and a person's comment after the yes, unanswered,
// holds it.
func waitingRequest(t *testing.T, comments ...forge.FakeComment) (w *world, f *forge.Fake, spec string, mr forge.MergeRequest) {
	t.Helper()
	w = newWorld(t, "merge: {autonomy: normal}\n")
	w.git("checkout", "-q", "-b", holdBranch)
	w.write("src/auth/token.go", "package auth\n\n// Tokens last two hours.\nconst TokenTTL = 7200\n")
	w.git("add", ".")
	// Pushed before the yes, which covers this head.
	t.Setenv("GIT_AUTHOR_DATE", "2026-12-02T06:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-02T06:00:00Z")
	w.git("commit", "-q", "-m", "feat(auth): keep users signed in for two hours")
	w.git("checkout", "-q", "main")
	w.git("push", "-q", "origin", "main", holdBranch)
	w.git("fetch", "-q", "origin")
	f, spec = w.fake(forge.FakeState{
		Issues: []forge.FakeItem{{ID: 7, Title: "Keep users signed in for two hours", Labels: []string{"workline:developing"}, Author: "JN0V", Insider: true,
			Body: "## Need\n\nI want to stay signed in for two hours.\n\n## Scope\n\n- `src/auth/token.go`: the token's lifetime.\n"}},
		MergeRequests: []forge.FakeItem{{ID: 1, Branch: holdBranch, Base: "main", Title: "Keep users signed in for two hours", Body: "Closes #7",
			Labels: []string{forge.AcceptedLabels[0]}, Comments: comments, Clean: true,
			LabelEvents: []forge.LabelEvent{{Label: forge.AcceptedLabels[0], Added: true, Writer: true,
				Note: forge.Note{Author: "JN0V", Insider: true, Created: "2026-12-02T07:00:00Z"}}}}},
		Tips: map[string][]forge.CheckRun{holdBranch: {{Name: "test", State: "success"}}},
	})
	// The line passed this head: the yes alone is wanting.
	if _, err := landing.KeepVerdict(f, landing.HeadVerdict{Head: w.git("rev-parse", holdBranch), Status: verdict.Pass}); err != nil {
		t.Fatal(err)
	}
	mr, err := f.MergeRequest(1)
	if err != nil {
		t.Fatal(err)
	}
	return w, f, spec, mr
}

// askTheReaders asks the three readers of a person's comment on the request:
// whether the developer's round is due, what the merge holds on ("" for
// nothing), and whether the request holds its files. merged: the merge,
// asked last, merged it.
func askTheReaders(t *testing.T, w *world, f *forge.Fake, spec string, mr forge.MergeRequest) (due bool, held string, files, merged bool) {
	t.Helper()
	due, err := developer.RoundDue(f, w.repo, mr)
	if err != nil {
		t.Fatal(err)
	}
	files = len(devmark.Holding(f, []forge.MergeRequest{mr})) == 1
	// The merge last: with the yes, the line's pass and nothing open, it
	// merges, the forge taking it at once (Clean).
	res := landing.Follow(landing.FollowOptions{Repo: w.repo, Forge: spec, Base: "main", RolesDir: rolesDir, Merge: runner.MergeNormal})
	if res.Status != verdict.Pass {
		t.Fatalf("follow: %s (%s), %+v", res.Status, res.Summary, res.Findings)
	}
	for _, x := range res.Findings {
		if x.Rule == "persons-comment-open" {
			held = x.Message
		}
	}
	// A hold is said on the request, for the person (#2669: never said).
	notes, err := f.Notes(forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		t.Fatal(err)
	}
	said := slices.ContainsFunc(notes, func(n forge.Note) bool { return strings.HasPrefix(n.Body, "**Held**: a person's comment") })
	if said != (held != "") {
		t.Errorf("the merge held on %q, its hold said on the request: %v", held, said)
	}
	st, err := f.MergeState(mr)
	if err != nil {
		t.Fatal(err)
	}
	if st.Closed == (held != "") {
		t.Errorf("the merge held on %q, the request merged: %v", held, st.Closed)
	}
	return due, held, files, st.Closed
}

// The normal hand-off (#1358, #2589): a person sends the request back
// with a plain comment. The round is due on it, the merge holds, the
// files stay held. The round answers it, naming the test, and lists it
// as heard: no round is due, the merge holds no more and merges it on
// the yes, the files are free.
func TestSeam1_NormalSendBackHoldsUntilTheRoundAnswers(t *testing.T) {
	sendBack := forge.FakeComment{Author: "JN0V", Insider: true, ID: "102", Created: "2026-12-02T07:31:00Z", Body: "Not this way: a token must not outlive its session."}

	w, f, spec, mr := waitingRequest(t, waitsForAYes, record(), sendBack)
	due, held, files, _ := askTheReaders(t, w, f, spec, mr)
	if !due || !strings.Contains(held, "Not this way") || !files {
		t.Errorf("a person's send-back: round due %v, merge held on %q, files held %v; want a round, the hold on it, the files held", due, held, files)
	}

	w, f, spec, mr = waitingRequest(t, waitsForAYes, record("102"), sendBack, roundReply)
	if due, held, files, merged := askTheReaders(t, w, f, spec, mr); due || held != "" || files || !merged {
		t.Errorf("the send-back answered: round due %v, merge held on %q, files held %v, merged %v; want no round, no hold, the files free, merged", due, held, files, merged)
	}
}

// The incident (#2669): on 2026-12-02 at 17:25 UTC the owner sent pull
// request #2620 back, quoting two marker names in backticks. It was
// taken for workline's own: no round for 15 hours, and the merge never
// said the comment had no answer.
func TestSeam1_IncidentSendBackQuotingAMarkerIsHeard(t *testing.T) {
	sendBack := forge.FakeComment{Author: "JN0V", Insider: true, ID: "7353293712", Created: "2026-12-02T17:25:42Z",
		Body: "Sent back on the owner's instruction, after an independent review:\n\n" +
			"1. **The real stalls are missed.** Every open thread ends with the tester's \"The answer is refused\" (`<!-- workline:tester-answer -->`).\n" +
			"2. **A new hidden marker** `<!-- workline:objection-silent-since=… -->`, while the issue's Scope says \"no new marker\"."}
	w, f, spec, mr := waitingRequest(t, waitsForAYes, record(), sendBack)
	due, held, files, _ := askTheReaders(t, w, f, spec, mr)
	if !due {
		t.Errorf("no round is due on a person's send-back quoting a marker name: taken for workline's own")
	}
	if !strings.Contains(held, "Sent back") {
		t.Errorf("the merge does not hold on a person's send-back quoting a marker name (held on %q)", held)
	}
	if !files {
		t.Errorf("a request with a person's send-back unanswered frees its files")
	}
}

// The incident (#2670): pull request #2576 waited for a yes, its files
// free; the owner sent it back on 2026-12-02 at 07:31 UTC, the developer
// answered and listed the comment as heard. Its files stayed held for
// good, ready issues beside it held all night.
func TestSeam1_IncidentAnsweredSendBackFreesTheFiles(t *testing.T) {
	sendBack := forge.FakeComment{Author: "JN0V", Insider: true, ID: "7338287710", Created: "2026-12-02T07:31:00Z",
		Body: "Not this way: a token must not outlive its session."}
	w, f, spec, mr := waitingRequest(t, waitsForAYes, record("7338287710"), sendBack, roundReply)
	due, held, files, _ := askTheReaders(t, w, f, spec, mr)
	if due || held != "" {
		t.Errorf("the send-back answered: round due %v, merge held on %q; want neither", due, held)
	}
	if files {
		t.Errorf("a request waiting only for a yes, its person's comment heard, holds its files")
	}
}
