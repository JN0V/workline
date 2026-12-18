package landing

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/checks/steer"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// gitRepo is a repository for a test, and a way to run git in it.
func gitRepo(t *testing.T) (string, func(args ...string) string, func(p, s string)) {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	return repo, run, write
}

// A routine merge request's kind is told by what its change is: a page's
// `reader:` record written, reader, whatever else changed; only the lines
// recording when docs were read, records; derived blocks besides, derived
// only when they read what their commands give; any other line of a doc —
// text after a marker with no end of its own too, `reader:` outside a
// header —, or a doc added, docs.
func TestRoutineKind(t *testing.T) {
	repo, run, write := gitRepo(t)
	doc := "---\nsources: [a.go]\nchecked: 111\n---\n# A\n\n<!-- workline:derive cases -->3<!-- workline:end -->\n\nOne hour.\n"
	unclosed := "---\nchecked: 111\n---\n# B\n\n<!-- workline:derive cases -->3\n\nOne hour.\n\n<!-- workline:derive more -->1<!-- workline:end -->\n"
	plain := "# C\n\nOne hour.\n"
	read := strings.Replace(doc, "checked: 111\n", "checked: 111\nreader: 0a1b2c3d4e5f\n", 1)
	write("doc.md", doc)
	write("unclosed.md", unclosed)
	write("plain.md", plain)
	write("read.md", read)
	run("add", "doc.md", "unclosed.md", "plain.md", "read.md")
	run("commit", "-q", "-m", "docs: one hour")
	base := run("rev-parse", "HEAD")
	asGiven := func([]string) bool { return true }
	notAsGiven := func([]string) bool { return false }
	for _, c := range []struct {
		name, file, doc, add string
		regenerated          func([]string) bool
		want                 string
	}{
		{"a record", "doc.md", strings.Replace(doc, "checked: 111\n", "checked: 111\njudged: 222\n", 1), "", asGiven, kindRecords},
		{"a derived block as given", "doc.md", strings.Replace(strings.Replace(doc, ">3<", ">4<", 1), "checked: 111\n", "checked: 111\njudged: 222\n", 1), "", asGiven, kindDerived},
		{"a derived block not as given", "doc.md", strings.Replace(doc, ">3<", ">4<", 1), "", notAsGiven, kindDocs},
		{"a derived block, no command to tell", "doc.md", strings.Replace(doc, ">3<", ">4<", 1), "", nil, kindDocs},
		{"text after an unclosed marker", "unclosed.md", strings.Replace(unclosed, "One hour.", "Every change approved.", 1), "", asGiven, kindDocs},
		{"its text", "doc.md", strings.Replace(doc, "One hour.", "Two hours.", 1), "", asGiven, kindDocs},
		{"its checked", "doc.md", strings.Replace(doc, "checked: 111", "checked: 333", 1), "", asGiven, kindDocs},
		{"a doc added", "doc.md", doc, "new.md", asGiven, kindDocs},
		{"a page read for its reader, reworded", "doc.md", strings.Replace(strings.Replace(doc, "One hour.", "An hour.", 1), "checked: 111\n", "checked: 111\nreader: 0a1b2c3d4e5f\n", 1), "", asGiven, kindReader},
		{"a page read for its reader, its record alone", "doc.md", strings.Replace(doc, "checked: 111\n", "checked: 111\nreader: 0a1b2c3d4e5f\n", 1), "", asGiven, kindReader},
		{"a page read again", "read.md", strings.Replace(read, "0a1b2c3d4e5f", "6a7b8c9d0e1f", 1), "", asGiven, kindReader},
		{"a page with no header read", "plain.md", "<!-- workline\nreader: 0a1b2c3d4e5f\n-->\n# C\n\nAn hour.\n", "", asGiven, kindReader},
		{"a page read before, its text", "read.md", strings.Replace(read, "One hour.", "Two hours.", 1), "", asGiven, kindDocs},
		{"reader: in a page's text", "doc.md", strings.Replace(doc, "One hour.", "reader: 0a1b2c3d4e5f", 1), "", asGiven, kindDocs},
		{"reader: in a header never closed", "plain.md", "---\nreader: 0a1b2c3d4e5f\n# C\n\nOne hour.\n", "", asGiven, kindDocs},
	} {
		run("checkout", "-q", "-B", "work", base)
		write(c.file, c.doc)
		if c.add != "" {
			write(c.add, "New.\n")
		}
		run("add", ".")
		run("commit", "-q", "--allow-empty", "-m", "docs: "+c.name)
		got, err := routineKind(repo, base, run("rev-parse", "HEAD"), c.regenerated)
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

// With no CODEOWNERS, the pages agents are told to read are never
// workline's to change alone: an agent file, a page it links to, a folder
// it links to whole, a file it imports and what that one links to; a file
// named a prompt no longer (ADR-0068 §4).
func TestSteering(t *testing.T) {
	repo, run, write := gitRepo(t)
	for p, s := range map[string]string{
		"AGENTS.md":             "Read [the principles](docs/PRINCIPLES.md) first, then [the decisions](docs/adr/).\n\n[ref]: docs/spec/contract.md\n",
		"CLAUDE.md":             "@team/RULES.md\n",
		"team/RULES.md":         "See [style](style.md#words).\n",
		"docs/guide.md":         "A guide.\n",
		"docs/PRINCIPLES.md":    "1. People at both ends.\n",
		"docs/adr/0001-x.md":    "An ADR.\n",
		"docs/spec/other.md":    "Other.\n",
		"docs/review-prompt.md": "A prompt.\n",
	} {
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		write(p, s)
	}
	run("add", ".")
	run("commit", "-q", "-m", "docs: agents read these")
	steers, err := steer.Files(repo, run("rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		"AGENTS.md": true, "docs/PRINCIPLES.md": true, "docs/adr/0001-x.md": true, "docs/spec/contract.md": true,
		"team/RULES.md": true, "team/style.md": true, "sub/claude.md": true,
		"docs/guide.md": false, "docs/spec/other.md": false, "docs/adr-notes.md": false, "docs/review-prompt.md": false,
	} {
		if got := steers(p) != ""; got != want {
			t.Errorf("%s steers agents: %v, want %v", p, got, want)
		}
	}
}

// A revert names what it reverts in git's words, GitLab's or GitHub's; the
// merge request is the one the reverted merge names, else the one the
// revert's subject quotes; GitHub's own revert, `Revert "<title>"` alone,
// the merge of that title it undoes exactly, else the newest of that title.
func TestRevertOf(t *testing.T) {
	repo, run, write := gitRepo(t)
	write("doc.md", "One.\n")
	run("add", "doc.md")
	run("commit", "-q", "-m", "docs: record the docs judged (#9)")
	squash := run("rev-parse", "HEAD")
	write("doc.md", "Two.\n")
	run("commit", "-q", "-am", "Merge pull request #12 from acme/workline/documentalist/derived")
	merge := run("rev-parse", "HEAD")
	// Two merges of the same title, by merge commits; the older reverted.
	same := func(n, line string) string {
		run("checkout", "-q", "-b", "b"+n)
		write("doc"+n+".md", line)
		run("add", "doc"+n+".md")
		run("commit", "-q", "-m", "docs: bring the docs in line")
		run("checkout", "-q", "main")
		run("merge", "-q", "--no-ff", "b"+n, "-m", "Merge pull request #"+n+" from acme/workline/documentalist/release", "-m", "docs: bring the docs in line")
		return run("rev-parse", "HEAD")
	}
	same("20", "Three.\n")
	older := run("rev-parse", "HEAD")
	same("21", "Four.\n")
	run("revert", "--no-edit", "-m", "1", older)
	reverted := run("rev-parse", "HEAD")
	run("commit", "-q", "--amend", "-m", "Revert \"docs: bring the docs in line\"") // GitHub's: no body
	githubs := run("rev-parse", "HEAD")
	if githubs == reverted {
		t.Fatal("the revert's message was not rewritten")
	}
	history, err := commits(repo, "HEAD", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	none := func() []logged { return nil }
	for _, c := range []struct {
		msg    string
		want   int
		revert bool
	}{
		{"Revert \"docs: record the docs judged (#9)\"\n\nThis reverts commit " + squash + ".\n", 9, true},
		{"Revert \"docs: x\" (#14)\n\n* Revert \"docs: x\"\n\nThis reverts commit " + squash + ".\n", 9, true},
		{"Revert \"Merge pull request #12\"\n\nThis reverts commit " + merge + ".\n", 12, true},
		{"Revert \"docs: regenerate the derived blocks\"\n\nThis reverts merge request !21\n", 21, true},
		{"Revert \"docs: condense a page\" (#30)\n\nReverts acme/workline#27\n", 27, true},
		{"Revert \"docs: condense a page (#27)\" (#30)\n\nThis reverts commit 0123456789abcdef.\n", 27, true},
		{"Revert \"feat: a commit pushed straight to main\"\n", 0, true},
		{"docs: the word Revert in a subject (#5)\n", 0, false},
		{"feat: a feature (#6)\n", 0, false},
	} {
		if got, revert := revertOf(repo, logged{"", c.msg}, none); got != c.want || revert != c.revert {
			t.Errorf("%q: %d, %v; want %d, %v", c.msg, got, revert, c.want, c.revert)
		}
	}
	if got, _ := revertOf(repo, history[0], func() []logged { return history[1:] }); got != 20 {
		t.Errorf("GitHub's revert of the older of two merges of one title: %d, want 20, the one it undoes", got)
	}
	if n, title := requestOf("Merge branch 'derived' into 'main'\n\ndocs: regenerate the derived blocks\n\nSee merge request acme/workline!21"); n != 21 || title != "docs: regenerate the derived blocks" {
		t.Errorf("GitLab's merge: %d %q", n, title)
	}
}

// The engine's own record on a merge request is a comment of its App's
// ending with its marker; anyone else's — a person's, another bot's, no
// one named — is never read as one, nor a marker inside a sentence.
func TestOwnNote(t *testing.T) {
	notes := []forge.Note{
		{Body: "Merging, I say.\n\n<!-- workline:merged-alone=records -->", Author: "dana"},
		{Body: "Me too.\n\n<!-- workline:merged-alone=records -->", Author: "claude[bot]", Bot: true},
		{Body: "Nobody.\n\n<!-- workline:merged-alone=records -->"},
		{Body: "Quoting <!-- workline:merged-alone=derived --> in a sentence.", Author: "workline-app[bot]", Bot: true},
		{Body: "**Merging with no person's yes**\n\n<!-- workline:merged-alone=docs -->", Author: "workline-app[bot]", Bot: true},
	}
	if kind, ok := ownNote(notes, "merged-alone=", "workline-app[bot]", false); !ok || kind != "docs" {
		t.Errorf("merge-alone: %q, %v; want docs, the App's", kind, ok)
	}
	if _, ok := ownNote(notes, "merged-alone=", "", false); ok {
		t.Errorf("read with no App")
	}
	// A note with no author is the App's on the local forge alone, not on
	// a forge whose App is named as the local one's (#1322).
	if kind, ok := ownNote(notes, "merged-alone=", forge.LocalApp, true); !ok || kind != "records" {
		t.Errorf("local: %q, %v; want records, the clone's", kind, ok)
	}
	if _, ok := ownNote(notes, "merged-alone=", forge.LocalApp, false); ok {
		t.Errorf("another forge's App named %s took a note with no author", forge.LocalApp)
	}
}

// A commit a person committed, with a role's trailer, is workline's own on
// the local forge alone: a forge that names no committer fails closed
// (#1322).
func TestNotCodedCommitter(t *testing.T) {
	repo, run, write := gitRepo(t)
	write("a", "a\n")
	run("add", "a")
	run("commit", "-q", "-m", "base")
	base := run("rev-parse", "HEAD")
	write("a", "b\n")
	run("commit", "-q", "-am", "fix: b\n\n"+runner.OwnTrailer+": developer")
	tip := run("rev-parse", "HEAD")
	if who, err := notCoded(repo, base, tip, "", true); err != nil || who != "" {
		t.Errorf("local: %q, %v; want every commit the developer's", who, err)
	}
	if who, err := notCoded(repo, base, tip, "", false); err != nil || who == "" {
		t.Errorf("a forge naming no committer: %q, %v; want the commit named", who, err)
	}
	if who, err := notOwn(repo, base, tip, "", false); err != nil || who == "" {
		t.Errorf("notOwn, a forge naming no committer: %q, %v; want the commit named", who, err)
	}
}

// A demotion's issue names the kind it holds, `reader` too: a revert of a
// reader merge request merged alone sends that kind back to a person's
// yes, as the others; a kind the engine does not know holds nothing.
func TestDemotedKind(t *testing.T) {
	for _, kind := range append(slices.Clone(RoutineKinds), kindAll) {
		if got, ok := demotedKind(demotedTitle(kind, "1a2b3c4d")); !ok || got != kind {
			t.Errorf("%s: %q, %v", kind, got, ok)
		}
	}
	if !slices.Contains(RoutineKinds, kindReader) {
		t.Errorf("reader is no routine kind: a revert of one merged alone would demote nothing")
	}
	if _, ok := demotedKind("workline: its everything merge requests wait for a person's yes again (revert 1a2b3c4)"); ok {
		t.Errorf("a kind the engine does not know read as a demotion")
	}
}

// Where reverts were read up to is the App's mark on a base commit, and what
// holds a demotion is an open issue the App opened: a mark someone else set
// is never read; a revert past the App's mark is read once; with no mark of
// the App's on the base's last 100 commits, every kind waits for a person.
func TestMarkAndIssuesHoldDemotions(t *testing.T) {
	repo, run, write := gitRepo(t)
	write("doc.md", "---\nchecked: 111\n---\nOne hour.\n")
	run("add", "doc.md")
	run("commit", "-q", "-m", "docs: one hour")
	marked := run("rev-parse", "HEAD")
	write("doc.md", "---\nchecked: 111\njudged: 222\n---\nOne hour.\n")
	run("commit", "-q", "-am", "docs: record the docs judged (#9)")
	run("revert", "--no-edit", "HEAD")
	for i := 0; i < 90; i++ {
		run("commit", "-q", "--allow-empty", "-m", "chore: and then")
	}
	tip := run("rev-parse", "HEAD")
	state := filepath.Join(t.TempDir(), "forge.json")
	forgeWith := func(statuses string) *forge.Fake {
		t.Helper()
		if err := os.WriteFile(state, []byte(`{"statuses": [`+statuses+`], "issues": [], "merge-requests": [{"id": 9, "branch": "workline/documentalist/suspect", "base": "main", "closed": true, "labels": [],
			"comments": [{"body": "Merging.\n\n<!-- workline:merged-alone=records -->", "author": "workline-bot", "bot": true}]}]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		return &forge.Fake{Path: state, Repo: repo}
	}
	own := `{"commit": "` + marked + `", "name": "workline/merge-read", "state": "success", "description": "reverts read; held:", "by": "workline-bot"}`
	forged := `{"commit": "` + tip + `", "name": "workline/merge-read", "state": "success", "description": "reverts read; held:", "by": "mallory"}`

	// The App's mark 92 commits down, someone else's on the tip: the revert
	// past the App's is read, the tip's ignored.
	f := forgeWith(own + ", " + forged)
	res := &runner.Result{}
	demoted, err := demotions(f, FollowOptions{Repo: repo}, tip, "workline-bot", false, res)
	if err != nil || demoted[kindRecords] != "#1" || demoted[kindAll] != "" {
		t.Fatalf("past the App's mark: %v, %v, %+v; want records held by #1", demoted, err, res.Findings)
	}
	if text, ok, err := forge.Marked(f, tip); err != nil || !ok || text != "reverts read; held: #1" {
		t.Fatalf("the tip marked: %q, %v, %v", text, ok, err)
	}
	// Read again: nothing past the mark; #1, open and the App's, holds —
	// whatever a mark says, as one the App set on a later tip leaving it out.
	res = &runner.Result{}
	if demoted, err = demotions(f, FollowOptions{Repo: repo}, tip, "workline-bot", false, res); err != nil || demoted[kindRecords] != "#1" || len(res.Findings) != 0 {
		t.Errorf("read again: %v, %v, %+v; want #1 still held, nothing said, no second issue", demoted, err, res.Findings)
	}
	if err := forge.Mark(f, tip, "reverts read; held:"); err != nil {
		t.Fatal(err)
	}
	if demoted, err = demotions(f, FollowOptions{Repo: repo}, tip, "workline-bot", false, &runner.Result{}); err != nil || demoted[kindRecords] != "#1" {
		t.Errorf("a mark leaving #1 out: %v, %v; want #1 held, open and the App's", demoted, err)
	}

	// No mark of the App's on the last 100: every kind waits, an issue says it.
	f = forgeWith(forged)
	res = &runner.Result{}
	demoted, err = demotions(f, FollowOptions{Repo: repo}, tip, "workline-bot", false, res)
	if err != nil || demoted[kindAll] != "#1" || !slices.ContainsFunc(res.Findings, func(x verdict.Finding) bool { return x.Rule == "merge-record-lost" }) {
		t.Errorf("no mark of the App's: %v, %v, %+v; want every kind held by #1, said", demoted, err, res.Findings)
	}

	// No mark, and #9 merged with no record of the App's (a first install,
	// #1018): no issue, nothing held, the tip marked read.
	if err := os.WriteFile(state, []byte(`{"statuses": [`+forged+`], "issues": [], "merge-requests": [{"id": 9, "branch": "workline/documentalist/suspect", "base": "main", "closed": true, "labels": [],
		"comments": [{"body": "Merging.\n\n<!-- workline:merged-alone=records -->", "author": "mallory"}]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f = &forge.Fake{Path: state, Repo: repo}
	res = &runner.Result{}
	demoted, err = demotions(f, FollowOptions{Repo: repo}, tip, "workline-bot", false, res)
	if err != nil || len(demoted) != 0 || !slices.ContainsFunc(res.Findings, func(x verdict.Finding) bool { return x.Rule == "merge-read-first" }) {
		t.Errorf("a first install: %v, %v, %+v; want nothing held, said", demoted, err, res.Findings)
	}
	if text, ok, err := forge.Marked(f, tip); err != nil || !ok || text != "reverts read; held:" {
		t.Errorf("a first install, the tip marked: %q, %v, %v", text, ok, err)
	}
	if open, _ := f.Issues(); len(open) != 0 {
		t.Errorf("a first install: %d issues opened, want none", len(open))
	}

	// No mark, and #9's comments refused: it may be a merge of its own,
	// unread: every kind waits, as for a mark lost.
	if err := os.WriteFile(state, []byte(`{"statuses": [`+forged+`], "issues": [], "notes-refused": [9], "merge-requests": [{"id": 9, "branch": "workline/documentalist/suspect", "base": "main", "closed": true, "labels": [], "comments": []}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res = &runner.Result{}
	if demoted, err = demotions(f, FollowOptions{Repo: repo}, tip, "workline-bot", false, res); err != nil || demoted[kindAll] != "#1" {
		t.Errorf("a merge request unread: %v, %v, %+v; want every kind held by #1", demoted, err, res.Findings)
	}
}
