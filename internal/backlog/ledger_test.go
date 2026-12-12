package backlog

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// A line of the role's own text that GitLab would run as a quick action
// is escaped; one in a fenced block, or mid-line, is left (ADR-0038).
func TestInert(t *testing.T) {
	in := "/close\nText with /label inside.\n  /label ~bug\n```\n/assign @me\n```\n/unlabel ~x"
	want := "\\/close\nText with /label inside.\n  \\/label ~bug\n```\n/assign @me\n```\n\\/unlabel ~x"
	if got := record.Inert(in); got != want {
		t.Errorf("Inert:\n%q\nwant\n%q", got, want)
	}
	for _, c := range []struct{ in, want string }{
		// Inline code at a line's start opens no block.
		{"```x```\n/close", "```x```\n\\/close"},
		// A fence indented four spaces, or by a tab, is no fence.
		{"    ```\n/close", "    ```\n\\/close"},
		{"\t```\n/close", "\t```\n\\/close"},
		// Indented three spaces, a fence for some readers only: a `/`
		// in it is escaped, in doubt; and one after it, whatever the
		// fence at the line's start opens.
		{"   ```\n/close\n```", "   ```\n\\/close\n```"},
		{"   ```\nx\n```\n/merge", "   ```\nx\n```\n\\/merge"},
		// A fence in a list item ends with it; one after a no-break
		// space or a form feed is no fence.
		{"- x\n  ```\n/merge\n```", "- x\n  ```\n\\/merge\n```"},
		{"\u00a0```\n/merge", "\u00a0```\n\\/merge"},
		{"\f```\n/merge", "\f```\n\\/merge"},
		// A CRLF text: its fences close as the forge's, so the line after
		// a closed block is escaped.
		{"```\r\ncode\r\n```\r\n/merge", "```\r\ncode\r\n```\r\n\\/merge"},
		// A fence with an info string opens a block; one whose info
		// string holds a backtick does not.
		{"```go\n/close\n```\n/close", "```go\n/close\n```\n\\/close"},
		{"```go`\n/close", "```go`\n\\/close"},
		// A shorter fence, or an indented one, inside a block closes
		// nothing.
		{"````\n```\n/close\n````\n/close", "````\n```\n/close\n````\n\\/close"},
		{"```\n    ```\n/close\n```\n/close", "```\n    ```\n/close\n```\n\\/close"},
	} {
		if got := record.Inert(c.in); got != c.want {
			t.Errorf("Inert(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Only the reporter's and the project's people's comments count; a bot's,
// a stranger's, an unnamed author's, the engine's, a bare "+1" do not. An
// unnamed author the forge says is of the project counts: the local
// forge's person (#1331).
func TestCounted(t *testing.T) {
	is := forge.Issue{Author: "zed"}
	notes := []forge.Note{
		{Body: "state\n\n<!-- workline:sticky=product-owner/state -->", Author: "bot", Bot: true},
		{Body: "Mine.", Author: "zed"},
		{Body: "Ours.", Author: "ann", Insider: true},
		{Body: "Theirs.", Author: "kim"},
		{Body: "Deployed.", Author: "ci[bot]", Insider: true, Bot: true},
		{Body: "+1", Author: "ann", Insider: true},
		{Body: " 👍 ", Author: "zed"},
		{Body: "Who?"},
		{Body: "Here, in the clone.", Insider: true},
	}
	var got []string
	for _, n := range record.Counted(notes, is) {
		got = append(got, n.Body)
	}
	if !slices.Equal(got, []string{"Mine.", "Ours.", "Here, in the clone."}) {
		t.Errorf("counted %q", got)
	}
}

// A state that counted every comment (before `heard`) has read those it
// held, never more than count now.
func TestHeard(t *testing.T) {
	two := 2
	for _, c := range []struct {
		st      *record.State
		counted int
		want    int
	}{
		{nil, 3, 3},
		{&record.State{Comments: 5}, 3, 3},
		{&record.State{Comments: 1}, 3, 1},
		{&record.State{Heard: &two, Comments: 9}, 3, 2},
	} {
		if got := record.Heard(c.st, c.counted); got != c.want {
			t.Errorf("Heard(%+v, %d) = %d, want %d", c.st, c.counted, got, c.want)
		}
	}
}

// A kind undone max times across the issues is proposed everywhere; a
// closing reopened counts as one of its kind.
func TestDemoted(t *testing.T) {
	undone := []record.Undo{{Issue: 1, Act: "ready"}, {Issue: 2, Act: "ready"}, {Issue: 3, Act: "rename"}}
	wrong := []Closing{{Issue: 4, Act: "ready"}, {Issue: 5, Act: "close-duplicate"}}
	if got := demoted(undone, wrong, 3); !slices.Equal(got, []string{"ready"}) {
		t.Errorf("demoted at 3: %v", got)
	}
	if got := demoted(undone, wrong, 1); !slices.Equal(got, []string{"close-duplicate", "ready", "rename"}) {
		t.Errorf("demoted at 1: %v", got)
	}
}

// A text the agent wrote with a code fence is kept whole in the state: the
// block's fence is longer, so nothing in it ends the block, and a draft
// accepted later writes the text as proposed.
func TestStateKeepsAFence(t *testing.T) {
	// What would end the HTML comment the record sits in, and its escape,
	// read back as written.
	v := "Run:\n\n```sh\ngo test ./...\n```\n\n````md\nfour\n````\n/close\nA --> B --!> C, R&D, --&gt; &amp;"
	s := record.State{Confirmed: "abc", Label: record.LabelProposed, Proposed: []record.Pending{{Act: "refine", Line: "Refine.", Proposal: &record.Proposal{Do: "refine", Issue: 9, Verification: v}}}}
	got := record.FormatState(s)
	st, found, err := record.ReadState([]string{got + "\n\n" + record.StateMarker("product-owner")}, "product-owner")
	if !found || err != nil || st.Proposed[0].Proposal.Verification != v {
		t.Fatalf("read back: %v %v %+v\n%s", found, err, st, got)
	}
	// Escaped again as a comment written by the engine: the block, fenced,
	// is left as it is.
	if st, _, err := record.ReadState([]string{record.Inert(got) + "\n\n" + record.StateMarker("product-owner")}, "product-owner"); err != nil || st.Proposed[0].Proposal.Verification != v {
		t.Errorf("a line inside the block escaped: %v\n%s", err, record.Inert(got))
	}
	// An older engine's block, three backticks, still reads.
	old := "What workline knows.\n\n```yaml\nsources: []\nconfirmed: abc\n```\n\n" + record.StateMarker("product-owner")
	if st, found, err := record.ReadState([]string{old}, "product-owner"); !found || err != nil || st.Confirmed != "abc" {
		t.Errorf("an older block: %v %v %+v", found, err, st)
	}
}

// A label's description fits GitHub's limit, 100 characters, in either
// spelling.
func TestProposedSaysFits(t *testing.T) {
	for _, l := range record.AcceptedLabels {
		if n := len([]rune(proposedSays(l))); n > 100 {
			t.Errorf("%s: %d characters", l, n)
		}
	}
}

// The role's comment says nothing until it did or proposes something;
// then it says it above its state, folded, and what it wants from a
// person while its label is on.
func TestStateSays(t *testing.T) {
	plain := record.FormatState(record.State{Confirmed: "abc"})
	if !strings.HasPrefix(plain, "What workline knows of this issue is kept in this comment, out of sight") {
		t.Errorf("plain state: %q", plain)
	}
	s := record.State{Confirmed: "abc", Label: record.ScopedProposed, Did: []record.Did{{Act: "refine", Day: "2026-10-08", Line: "Refined #9: Need (draft)."}},
		Proposed: []record.Pending{{Act: "rename", Line: "Rename #9.", Proposal: &record.Proposal{Do: "rename", Issue: 9, Title: "A title", Why: "```x```"}}}}
	got := record.FormatState(s)
	for _, want := range []string{"**The product owner**, on 2026-10-08:\n\n- Refined #9: Need (draft).", "**Proposes**: Rename it to \"A title\". Why: '''x'''",
		"label `workline::accepted`: yes", "take `workline::proposed` off: not now", "<!-- What workline knows of this issue, edited by the engine, not by hand.\n````yaml\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("state says %q, want it to hold %q", got, want)
		}
	}
	// The record is out of sight, in an HTML comment: nothing shown after
	// what the role tells a person, so a forge mails none of it (#548).
	if at := strings.Index(got, "<!--"); at < 0 || !strings.HasSuffix(got, "\n-->") || strings.Contains(got[at+4:len(got)-3], "-->") {
		t.Errorf("record not one HTML comment, last: %q", got)
	}
	if st, found, err := record.ReadState([]string{got + "\n\n" + record.StateMarker("product-owner")}, "product-owner"); !found || err != nil || st.Proposed[0].Proposal.Title != "A title" {
		t.Errorf("read back: %+v %v %v", st, found, err)
	}
}

// An answer to the text last proposed holds it back until the role reads
// it: the reporter's or a person of the project's, written after the last
// round and not read yet; never a bot's nor a stranger's (#390).
func TestAnswerUnheard(t *testing.T) {
	is := forge.Issue{ID: 9, Author: "zed"}
	round := forge.Note{Body: "Proposed.\n\n" + record.ProposalMarker(role, 1)}
	heard := func(n int) *record.State { return &record.State{Heard: &n} }
	for _, c := range []struct {
		name  string
		st    *record.State
		notes []forge.Note
		want  bool
	}{
		{"the reporter, not read", heard(0), []forge.Note{round, {Author: "zed", Body: "Not quite."}}, true},
		{"a person of the project, not read", heard(0), []forge.Note{round, {Author: "dev", Insider: true, Body: "Only JSON."}}, true},
		{"the reporter, read", heard(1), []forge.Note{round, {Author: "zed", Body: "Not quite."}}, false},
		{"a bot", heard(0), []forge.Note{round, {Author: "stale", Bot: true, Body: "No activity."}}, false},
		{"a stranger", heard(0), []forge.Note{round, {Author: "yan", Body: "Same here."}}, false},
		{"before the round, not read", heard(0), []forge.Note{{Author: "zed", Body: "Rows lost."}, round}, false},
		{"no round", heard(0), []forge.Note{{Author: "zed", Body: "Rows lost."}}, false},
	} {
		if got := AnswerUnheard(c.st, c.notes, is, role); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
