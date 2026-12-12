package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

func TestNoteOfPicksTheCommentOnTheIssue(t *testing.T) {
	kept := []intent.Intention{
		{Kind: "comment", Value: map[string]any{"issue": 9, "body": "elsewhere"}},
		{Kind: "comment", Value: map[string]any{"issue": 5, "merge-request": 3, "body": "on a PR"}},
		{Kind: "comment", Value: map[string]any{"issue": 5, "body": "the gap"}},
	}
	if got := noteOf(kept, 5); got != "the gap" {
		t.Errorf("noteOf = %q", got)
	}
	if got := noteOf(kept[:2], 5); got != "" {
		t.Errorf("noteOf without a note = %q", got)
	}
}

// The note is inert on the issue too, and the pull request's Left for a
// person holds the same text: made inert twice, a text does not change.
func TestNoteInertOnTheIssueAndTheSameInLeftOut(t *testing.T) {
	raw := "## Need\n<b>x</b> ping @someone"
	kept, _, _ := bounded(t.TempDir(), Bounds{Issue: 7}, nil, []intent.Intention{{Kind: "note", Value: map[string]any{"issue": 7, "body": raw}}})
	note := noteOf(kept, 7)
	if note != devmark.InertText(raw) {
		t.Fatalf("issue comment = %q, want it inert: %q", note, devmark.InertText(raw))
	}
	if devmark.InertText(note) != note {
		t.Errorf("inert twice changes the text: %q -> %q", note, devmark.InertText(note))
	}
	if got := body(devmark.Act{Issue: 7}, true, note); !strings.Contains(got, note+"\n") || !strings.HasPrefix(got, "Part of #7\n") {
		t.Errorf("Left for a person does not hold the issue's text: %q", got)
	}
}

// A note naming an issue with a closing keyword closes nothing at the merge.
func TestInertTextBreaksClosingKeywords(t *testing.T) {
	got := devmark.InertText("Closes #12, fixes #13 and resolved #14; a fixture stays.")
	for _, w := range []string{"Closes #", "fixes #", "resolved #"} {
		if strings.Contains(got, w) {
			t.Errorf("%q left live: %q", w, got)
		}
	}
	if !strings.Contains(got, "a fixture stays") || devmark.InertText(got) != got {
		t.Errorf("InertText = %q", got)
	}
}

// A closing keyword breaks only before a reference the forges read: a
// number, a colon form, `issue`, another project's, a link, a tracker's
// key; a "fix" with none stays as written (the audit's B3).
func TestInertTextBreaksOnlyBeforeAReference(t *testing.T) {
	for _, live := range []string{"fixes #3", "Fixes: #3", "closes issue #3", "resolves org/repo#3", "fixes group/sub/proj#3",
		"closes https://github.com/o/r/issues/3", "fixes GH-3", "Resolves JIRA-12", "fixed  #3"} {
		if got := devmark.InertText(live); got == live || devmark.InertText(got) != got {
			t.Errorf("%q left live, or inert twice changes it: %q", live, got)
		}
	}
	for _, plain := range []string{"I fixed the parser.", "Closing the file handle first.", "it resolves names lazily", "implemented in two passes"} {
		if got := devmark.InertText(plain); got != plain {
			t.Errorf("%q broken with no reference after it: %q", plain, got)
		}
	}
}

// A note may hold a code block or a command's output, shown as written;
// outside a fence a heading, a forge's command and a tag stay inert, and
// a fence left open is closed (the audit's critique of B3).
func TestInertTextKeepsAFencedBlock(t *testing.T) {
	in := "Ran it:\n\n```sh\n$ go test ./...\n# a comment, <b> and --- in the output\n```\n\n/close\n# Heading"
	got := devmark.InertText(in)
	want := "Ran it:\n\n```sh\n$ go test ./...\n# a comment, <b> and --- in the output\n```\n\n\\/close\n\\# Heading"
	if got != want || devmark.InertText(got) != got {
		t.Errorf("InertText =\n%q\nwant\n%q", got, want)
	}
	open := devmark.InertText("output:\n```\nfixes #4 <!-- workline:record -->")
	if !strings.HasSuffix(open, "\n```") || strings.Contains(open, "<!--") || strings.Contains(open, "fixes #4") {
		t.Errorf("an open fence: %q", open)
	}
	// A run of ~ is no fence of the rule's (backlog.Fenced): escaped, so
	// that no forge reads one, and what follows is inert as any text.
	tilde := devmark.InertText("output:\n~~~~\nfixes #4 <!-- workline:record -->")
	if tilde != "output:\n\\~~~~\nf\u200bixes #4 \\<!-- workline:record -->" || devmark.InertText(tilde) != tilde {
		t.Errorf("a run of ~: %q", tilde)
	}
}

// An escaped backslash before < leaves the tag live: it is escaped again.
func TestInertTextEscapesATagAfterAnEscapedBackslash(t *testing.T) {
	for in, want := range map[string]string{`\<b>`: `\<b>`, `\\<b>`: `\\\<b>`, `<b>`: `\<b>`} {
		if got := devmark.InertText(in); got != want || devmark.InertText(got) != got {
			t.Errorf("InertText(%q) = %q, want %q, the same made inert twice", in, got, want)
		}
	}
}
