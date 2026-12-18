package landing

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner"
)

// A gardening branch a person committed to, main moved under it: named
// when git finds a conflict; when git cannot tell, said as such
// (`conflict-unread`), never as a conflict it may not be; left without a
// word when it merges.
func TestFollowAPersonsBranch(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	write := func(p, s string) {
		if err := os.WriteFile(filepath.Join(repo, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("doc.md", "---\nchecked: 111\n---\nOne hour.\n")
	run("add", "doc.md")
	run("commit", "-q", "-m", "docs: one hour")
	run("checkout", "-q", "-b", "workline/documentalist/suspect")
	write("doc.md", "---\nchecked: 111\n---\nTwo hours.\n")
	run("commit", "-q", "-am", "docs: two hours", "-m", runner.OwnTrailer+": documentalist")
	write("note.md", "A person's note.\n")
	run("add", "note.md")
	run("commit", "-q", "-m", "docs: a person's note")
	run("checkout", "-q", "main")
	write("other.md", "Elsewhere.\n")
	run("add", "other.md")
	run("commit", "-q", "-m", "docs: elsewhere")

	branch := "workline/documentalist/suspect"
	if f, err := followMay(repo, "main", branch, "documentalist", true, true); err != nil || f.Rule != "merges" {
		t.Errorf("merging still: %+v, %v; want merges, no finding of the run", f, err)
	}
	was := conflicts
	defer func() { conflicts = was }()
	conflicts = func(string, string, string) (bool, error) { return false, errors.New("git merge-tree: unknown option") }
	if f, err := followMay(repo, "main", branch, "documentalist", true, true); err != nil || f.Rule != "conflict-unread" || f.Level != "warn" {
		t.Errorf("git failing: %+v, %v; want conflict-unread, a warning", f, err)
	}
	conflicts = was
	write("doc.md", "---\nchecked: 111\n---\nNinety minutes.\n")
	run("commit", "-q", "-am", "docs: ninety minutes")
	if f, err := followMay(repo, "main", branch, "documentalist", true, true); err != nil || f.Rule != "not-rebuilt" {
		t.Errorf("in conflict: %+v, %v; want not-rebuilt", f, err)
	}
}

// A doc's header lines recording when it was read are left out, in a
// front matter or a README's header; the same words in its body, or in a
// doc with no header, are kept: they say what the doc says.
func TestUnrecorded(t *testing.T) {
	cases := []struct{ doc, want string }{
		{"---\nsources: [a.go]\nchecked: 111\njudged: 222\njudged-in-parts: 333\nverified: agent:x\n---\n# T\n\njudged: kept\n",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\njudged: kept\n"},
		{"<!-- workline\nsources: [a.go]\njudged: 222\n-->\n# T\n", "<!-- workline\nsources: [a.go]\n-->\n# T\n"},
		{"# T\n\njudged: 222\n", "# T\n\njudged: 222\n"},
		{"---\njudged: 222\nno end\n", "---\njudged: 222\nno end\n"},
	}
	for _, c := range cases {
		if got := unrecorded(c.doc); got != c.want {
			t.Errorf("unrecorded(%q) = %q, want %q", c.doc, got, c.want)
		}
	}
}

func TestMergeDocFrontMatterByKey(t *testing.T) {
	old := "---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n"
	cases := []struct {
		name, ours, theirs, want string
		ok                       bool
	}{
		{"base moved checked, the branch added judged beside it",
			"---\nsources: [a.go]\nchecked: 222\n---\n# T\n\nOne hour.\n",
			"---\nsources: [a.go]\nchecked: 111\njudged: 333\n---\n# T\n\nTwo hours.\n",
			"---\nsources: [a.go]\nchecked: 222\njudged: 333\n---\n# T\n\nTwo hours.\n", true},
		{"both moved checked: base's, the later judgement",
			"---\nsources: [a.go]\nchecked: 222\n---\n# T\n\nOne hour.\n",
			"---\nsources: [a.go]\nchecked: 333\n---\n# T\n\nOne hour.\n",
			"---\nsources: [a.go]\nchecked: 222\n---\n# T\n\nOne hour.\n", true},
		{"the branch added a key first",
			"---\nsources: [a.go]\nchecked: 222\n---\n# T\n\nOne hour.\n",
			"---\ntype: reference\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n",
			"---\ntype: reference\nsources: [a.go]\nchecked: 222\n---\n# T\n\nOne hour.\n", true},
		{"both changed the same sentence",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nNinety minutes.\n",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nTwo hours.\n",
			"", false},
		{"README's header, merged as a front matter",
			"<!-- workline\nsources: [a.go]\nchecked: 222\n-->\n# T\n\nOne hour.\n",
			"<!-- workline\nsources: [a.go]\nchecked: 111\njudged: 333\n-->\n# T\n\nTwo hours.\n",
			"<!-- workline\nsources: [a.go]\nchecked: 222\njudged: 333\n-->\n# T\n\nTwo hours.\n", true},
	}
	for _, c := range cases {
		from := old
		if strings.HasPrefix(c.ours, "<!--") {
			from = "<!-- workline\nsources: [a.go]\nchecked: 111\n-->\n# T\n\nOne hour.\n"
		}
		got, ok := mergeDoc(t.TempDir(), from, c.ours, c.theirs)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: got %v %q, want %v %q", c.name, ok, got, c.ok, c.want)
		}
	}
}

// On a person's branch (docs/adr/0041-workline-settles-its-own-lines-when-the-base-moves.md), a doc is settled only where every
// conflict is in a line workline writes: a header key of its own both
// changed takes base's, another is a clash; a derived block is base's; the
// rest is git's own merge, a conflict there the person's.
func TestSettleDoc(t *testing.T) {
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s", out)
	}
	old := "---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n"
	cases := []struct {
		name, branch, base, want string
		ok                       bool
	}{
		{"checked both moved: base's; the branch's text kept",
			"---\nsources: [a.go]\nchecked: 222\n---\n# T\n\nTwo hours.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n",
			"---\nsources: [a.go]\nchecked: 333\nverified: agent:x\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n",
			"---\nsources: [a.go]\nchecked: 333\nverified: agent:x\n---\n# T\n\nTwo hours.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n", true},
		{"a derived block both changed: base's",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->4<!-- workline:end --> cases.\n",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->5<!-- workline:end --> cases.\n",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->5<!-- workline:end --> cases.\n", true},
		{"sources both changed: the person's",
			"---\nsources: [a.go, b.go]\nchecked: 222\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n",
			"---\nsources: [a.go, c.go]\nchecked: 333\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n",
			"", false},
		{"a sentence both changed: the person's",
			"---\nsources: [a.go]\nchecked: 222\n---\n# T\n\nTwo hours.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n",
			"---\nsources: [a.go]\nchecked: 333\n---\n# T\n\nNinety minutes.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n",
			"", false},
		{"the words beside a derived block both changed: the person's",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->4<!-- workline:end --> cases pass.\n",
			"---\nsources: [a.go]\nchecked: 111\n---\n# T\n\nOne hour.\n\n<!-- workline:derive n -->5<!-- workline:end --> cases run.\n",
			"", false},
	}
	for _, c := range cases {
		got, ok, err := settleDoc(repo, "docs/t.md", old, c.branch, c.base)
		if err != nil || ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: got %v %q (%v), want %v %q", c.name, ok, got, err, c.ok, c.want)
		}
	}
	// A derive marker with no end of its own is no block: the person's
	// text after it, up to another block's end, is never taken for base's.
	unclosed := "# T\n\n<!-- workline:derive a --> stray\n\nMy words.\n\n<!-- workline:derive n -->3<!-- workline:end --> cases.\n"
	onBase := "# T\n\n<!-- workline:derive a --> stray\n\nTheir words.\n\n<!-- workline:derive n -->5<!-- workline:end --> cases.\n"
	if got := asBase(unclosed, onBase); got != "# T\n\n<!-- workline:derive a --> stray\n\nMy words.\n\n<!-- workline:derive n -->5<!-- workline:end --> cases.\n" {
		t.Errorf("an unclosed marker: %q", got)
	}
	// A header not set one key a line is merged as text: both moving
	// `checked` beside a list of sources is left to the person.
	listed := "---\nsources:\n  - a.go\nchecked: 111\n---\n# T\n"
	if _, ok, err := settleDoc(repo, "docs/t.md", listed, strings.Replace(listed, "111", "222", 1), strings.Replace(listed, "111", "333", 1)); ok || err != nil {
		t.Errorf("a header of several lines a key: settled (%v), want it left", err)
	}
}

// Only doc pages make a commit workline's own on its trailer's word: a
// role's prompt, a tool's folder, a file steering agents never do; a
// role's pages for people, its README and docs/, do (#476).
func TestDocPage(t *testing.T) {
	for path, want := range map[string]bool{
		"docs/tech/auth.md": true, "README.md": true, "roles/reviewer/README.md": true,
		"roles/documentalist/docs/push.md": true, "roles/reviewer/docs/lenses/x.md": true,
		"roles/reviewer/instruction.md": false, "roles/reviewer/lenses/correctness.md": false,
		"roles/reviewer/persona.md": false, "roles/documentalist/knowledge/doc-model.md": false,
		"roles/auditor/criteria/product-owner/split.md": false, "roles/x/skills/s/SKILL.md": false, "roles/notes.md": false,
		"roles/x/docs/roles/y/persona.md": false, "roles/x/docs/AGENTS.md": false,
		".workline/roles/committer/policy.md": false, ".github/copilot-instructions.md": false,
		"AGENTS.md": false, "sub/CLAUDE.md": false, "docs/x.go": false,
	} {
		if got := docPage(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

// The commits workline pushes are signed as `git commit` signs them: with
// git set to sign (commit.gpgsign), its key and format, a signature git
// verifies; not set, none, as before; set, but no key to sign with, an
// error that says it was signing, never an unsigned commit. A temporary
// commit, never pushed, is never signed (#549).
func TestRecommitSigns(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Fatal("ssh-keygen, which signs with an SSH key, is needed: install openssh-client")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_COMMITTER_NAME", "bot")
	t.Setenv("GIT_COMMITTER_EMAIL", "bot@example.invalid")
	home := t.TempDir()
	key := filepath.Join(home, "signing")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "bot", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %s", out)
	}
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(home, "allowed-signers")
	if err := os.WriteFile(allowed, []byte("bot@example.invalid "+string(pub)), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "-b", "main")
	run("-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "feat: one")
	tree := run("rev-parse", "HEAD^{tree}")

	plain, err := recommit(repo, "HEAD", tree, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if got := run("log", "-1", "--format=%G?", plain); got != "N" {
		t.Errorf("git not set to sign: signature %q, want none (N)", got)
	}

	run("config", "commit.gpgsign", "true")
	run("config", "gpg.format", "ssh")
	run("config", "user.signingkey", key)
	run("config", "gpg.ssh.allowedSignersFile", allowed)
	commit, err := recommit(repo, "HEAD", tree, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", repo, "verify-commit", commit).CombinedOutput(); err != nil {
		t.Errorf("git set to sign: the commit is not signed with its key: %s", out)
	}
	if got := run("log", "-1", "--format=%an %B", commit); !strings.HasPrefix(got, "T feat: one") {
		t.Errorf("signed, the tip's author and message changed: %q", got)
	}

	// The temporary commits of a doc's merge: git set to sign with a
	// program that always fails, the merge still reads.
	run("config", "gpg.ssh.program", "false")
	if got, ok, err := mergeBlobs(repo, "doc.md", "a\nb\nc\n", "A\nb\nc\n", "a\nb\nC\n"); err != nil || !ok || got != "A\nb\nC\n" {
		t.Errorf("a temporary commit was signed: %q %v %v", got, ok, err)
	}
	run("config", "--unset", "gpg.ssh.program")

	run("config", "--unset", "user.signingkey")
	if _, err := recommit(repo, "HEAD", tree, "HEAD"); err == nil || !strings.Contains(err.Error(), "commit.gpgsign") {
		t.Errorf("git set to sign, no key: %v, want an error that says it was signing", err)
	}
	run("config", "commit.gpgsign", "maybe")
	if _, err := recommit(repo, "HEAD", tree, "HEAD"); err == nil || !strings.Contains(err.Error(), "commit.gpgsign") {
		t.Errorf("commit.gpgsign unreadable: %v, want git's error", err)
	}
}

// The developer's branch, built on the tester's Draft: once the tester
// rewrote its Draft, its old commit on the developer's branch is still no
// person's; a person's commit there still is.
func TestPersonsCommitPastARewrittenDraft(t *testing.T) {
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
	run("init", "-q", "-b", "main")
	run("commit", "-q", "--allow-empty", "-m", "chore: start")
	run("checkout", "-q", "-b", "workline/tester/1")
	run("commit", "-q", "--allow-empty", "-m", "test: one", "-m", runner.OwnTrailer+": tester")
	run("checkout", "-q", "-b", "workline/developer/1")
	run("commit", "-q", "--allow-empty", "-m", "feat: one", "-m", runner.OwnTrailer+": developer")
	dev := run("rev-parse", "HEAD")
	run("checkout", "-q", "workline/tester/1")
	run("commit", "-q", "--amend", "--allow-empty", "-m", "test: one, again", "-m", runner.OwnTrailer+": tester")
	from := run("rev-parse", "HEAD")

	if who, err := runner.PersonsCommitPast(repo, []string{"main", from}, dev, "developer", true); who != "" || err != nil {
		t.Errorf("the tester's old commit read as a person's: %s, %v", who, err)
	}
	if who, _ := runner.PersonsCommitPast(repo, []string{"main", from}, dev, "developer", false); who == "" {
		t.Error("without anyRole, the tester's old commit is not the developer's; want it named")
	}
	run("checkout", "-q", "workline/developer/1")
	run("commit", "-q", "--allow-empty", "-m", "fix: a person's")
	dev = run("rev-parse", "HEAD")
	if who, _ := runner.PersonsCommitPast(repo, []string{"main", from}, dev, "developer", true); !strings.Contains(who, "a person's") {
		t.Errorf("a person's commit: %q; want it named", who)
	}
	// A commit gone from the clone is no person's: the read fails, said.
	if who, err := runner.PersonsCommitPast(repo, []string{"main", strings.Repeat("1", 40)}, dev, "developer", true); who != "" || err == nil {
		t.Errorf("an unread commit: %q, %v; want no person's commit and an error", who, err)
	}
}
