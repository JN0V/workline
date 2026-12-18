package developer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/agent"
)

// unreadWords are closing words as the developer keeps them unread.
func unreadWords(w string) string {
	return "Its agent's closing words as they came, read as no YAML: nothing of them applied.\n\n~~~\n" + w + "\n~~~\n"
}

// Its pull request is part of its issue only by what its agent lists as
// left, its own field, or a file refused as a person's: its words, a
// note or closing words, are shown and keep nothing open, whatever they
// say: the engine states facts only, it reads no prose for a judgement.
func TestPartOfOnlyByItsAgentsListOrARefusedFile(t *testing.T) {
	a := devmark.Act{Issue: 3, Proof: &devmark.Proof{Result: devmark.Green}}
	note := "Its agent's note, as posted on the issue:\n\nNot done: **By zero**, the code does not build it. Not tried: the trial copy."
	b := describe(a, true, Subjects{}, atHead{}, nil, note)
	if !strings.HasPrefix(b, "Closes #3\n") || strings.Contains(b, LeftHeading) || !strings.Contains(b, "## "+NotedHeading) || !strings.Contains(b, "Not done: **By zero**") {
		t.Errorf("a note alone: %s", b)
	}
	a.Unread = []string{unreadWords("Not done: the CI step, only a person.")}
	b = describe(a, true, Subjects{}, atHead{}, nil)
	if !strings.HasPrefix(b, "Closes #3\n") || !strings.Contains(b, "## Its agent's words, unread") || !strings.Contains(b, "Not done: the CI step") {
		t.Errorf("closing words alone: %s", b)
	}
	a.Unread = nil
	left := []string{"- Left, as its agent lists it: By zero: the issue does not say the sign"}
	b = describe(a, true, Subjects{}, atHead{}, left, note)
	if !strings.HasPrefix(b, "Part of #3\n\n## "+LeftHeading) || strings.Contains(b, "Closes #3") || !strings.Contains(b, left[0]+"\n") ||
		!strings.Contains(b, "The developer's code for part of #3") {
		t.Errorf("an item listed: %s", b)
	}
	a.Refused = []devmark.Refusal{{File: ".github/workflows/ci.yml", Rule: "gate-file"}}
	b = describe(a, true, Subjects{}, atHead{}, nil)
	if !strings.HasPrefix(b, "Part of #3\n\n## "+LeftHeading) || !strings.Contains(b, "- `.github/workflows/ci.yml`: refused at apply") {
		t.Errorf("a file refused: %s", b)
	}
}

// Its list of what is left reads as texts or maps, an item a line, made
// inert; an empty list is a list, nothing left, never the same as no
// file; anything else is not read.
func TestLeftIn(t *testing.T) {
	got, ok := leftIn([]byte("- By zero: the issue does not say the sign\n- \"the CI job, only a person. Closes #7\"\n- {what: a try, why: no trial copy}\n"))
	want := []string{
		"- Left, as its agent lists it: By zero: the issue does not say the sign",
		"- Left, as its agent lists it: the CI job, only a person. " + devmark.InertText("Closes #7"),
		"- Left, as its agent lists it: what: a try; why: no trial copy",
	}
	if !ok || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("read %v: %q", ok, got)
	}
	if strings.Contains(got[1], "Closes #7") {
		t.Errorf("a closing word left as it came: %q", got[1])
	}
	if got, ok := leftIn([]byte("[]\n")); !ok || got == nil || len(got) != 0 {
		t.Errorf("an empty list: %v, %#v", ok, got)
	}
	for _, bad := range []string{"left: nothing\n", "- [a, b]\n", "- \"\"\n", "- a\n  b: [\n"} {
		if got, ok := leftIn([]byte(bad)); ok {
			t.Errorf("%q read: %q", bad, got)
		}
	}
}

// An agent answering with patches lists what is left in a patch writing
// the same file whole: read as the list, never held as code; its other
// patches stay.
func TestLeftAnsweredAsAPatch(t *testing.T) {
	code := intent.Intention{Kind: "patch", Value: map[string]any{"file": "lib.sh", "content": "mul() { :; }\n"}}
	list := intent.Intention{Kind: "patch", Value: map[string]any{"file": LeftFile, "content": "- a try: no trial copy here\n"}}
	rest, left, unread, listed := leftAnswered(t.TempDir(), []intent.Intention{code, list})
	if !listed || len(rest) != 1 || rest[0].Value.(map[string]any)["file"] != "lib.sh" || len(left) != 1 || !strings.HasSuffix(left[0], "a try: no trial copy here") || len(unread) != 0 {
		t.Fatalf("listed %v, rest %v, left %q, unread %q", listed, rest, left, unread)
	}
	if rest, left, _, listed := leftAnswered(t.TempDir(), []intent.Intention{code}); listed || left != nil || len(rest) != 1 {
		t.Fatalf("no list: listed %v, left %#v, rest %v", listed, left, rest)
	}
}

// Its list is read from its worktree and taken out of it; with no file
// nothing is said, nil; one that does not read keeps the issue open, and
// is shown as it came.
func TestAgentWordsReadWhatIsLeft(t *testing.T) {
	run := t.TempDir()
	tree := filepath.Join(run, agent.WorktreeDir)
	file := filepath.Join(tree, filepath.FromSlash(LeftFile))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, left, unread, err := agentWords(run); err != nil || left != nil || len(unread) != 0 {
		t.Fatalf("no file: %#v, %q, %v", left, unread, err)
	}
	if err := os.WriteFile(file, []byte("- By zero: not built\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, left, unread, err := agentWords(run)
	if err != nil || len(left) != 1 || !strings.HasSuffix(left[0], "By zero: not built") || len(unread) != 0 {
		t.Fatalf("a list: %q, %q, %v", left, unread, err)
	}
	if _, err := os.Lstat(file); err == nil {
		t.Errorf("the list left in the worktree, so in its diff")
	}
	if err := os.WriteFile(file, []byte("By zero: [not built\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, left, unread, err = agentWords(run)
	if err != nil || len(left) != 1 || !strings.Contains(left[0], "could not be read as YAML") || len(unread) != 1 || !strings.Contains(unread[0], "By zero: [not built") {
		t.Fatalf("a list unread: %q, %q, %v", left, unread, err)
	}
}

// A round whose agent writes no list of what is left keeps the last
// one: its pull request stays part of its issue; a list written empty
// clears it, and it closes the issue.
func TestNoListTheLastStands(t *testing.T) {
	run, repo := t.TempDir(), t.TempDir()
	last := []string{"- Left, as its agent lists it: By zero: the issue does not say the sign"}
	a := devmark.Act{Issue: 3, Proof: &devmark.Proof{Result: devmark.Green}, Left: last}.Written("Closes #3\n")
	mr := map[string]any{}
	got := described(run, repo, Bounds{}, round{MR: 1}, a, 2, true, nil, nil, mr)
	body, _ := mr["body"].(string)
	if len(got.Left) != 1 || got.Left[0] != last[0] || !strings.HasPrefix(body, "Part of #3\n") || strings.Contains(body, "Closes #3") {
		t.Fatalf("no file: left %q, body:\n%s", got.Left, body)
	}
	got = described(run, repo, Bounds{}, round{MR: 1}, a, 2, true, []string{}, nil, mr)
	body, _ = mr["body"].(string)
	if len(got.Left) != 0 || !strings.HasPrefix(body, "Closes #3\n") {
		t.Fatalf("a list written empty: left %q, body:\n%s", got.Left, body)
	}
}

// An agent answering in patches lists what is left in a patch: held
// reads it as the list, and never keeps nor refuses it as code.
func TestHeldReadsTheListAnsweredAsAPatch(t *testing.T) {
	run, repo := t.TempDir(), t.TempDir()
	list := intent.Intention{Kind: "patch", Value: map[string]any{"file": LeftFile, "content": "- a try: no trial copy here\n"}}
	kept, refused, _, left, unread, _, err := held(run, repo, "", Bounds{}, nil, []intent.Intention{list})
	if err != nil || len(left) != 1 || !strings.HasSuffix(left[0], "a try: no trial copy here") || len(unread) != 0 {
		t.Fatalf("left %q, unread %q, err %v", left, unread, err)
	}
	for _, k := range kept {
		if m, _ := k.Value.(map[string]any); m["file"] == LeftFile {
			t.Errorf("the list kept as code: %v", k)
		}
	}
	for _, r := range refused {
		if r.File == LeftFile {
			t.Errorf("the list refused as code: %v", r)
		}
	}
}
