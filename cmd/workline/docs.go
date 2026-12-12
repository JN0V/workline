package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/landing/release"
	"github.com/JN0V/workline/internal/machine/review"
	"github.com/JN0V/workline/internal/runner"
)

// docsCmd has the docs the commits not pushed yet made suspect judged, then
// each change reviewed on the terminal and those kept committed (docs/adr/0007-docs-reviewed-after-the-code-before-the-push.md).
// Without a terminal, the changes stay in the working tree for a person.
func docsCmd(args []string) int {
	fs := newFlags("docs")
	repo := fs.String("repo", ".", "repository")
	ai := fs.String("ai", "", "agent judging the docs (default: the project's, else yours, else none)")
	reviewOnly := fs.Bool("review", false, "no agent: review, doc by doc, the doc changes already in the working tree")
	since := fs.String("since", "", "judge the commits after this one (default: where the docs were last judged, else the last tag, else all)")
	asJSON := fs.Bool("json", false, "print the result as JSON on stdout; the reason of a refusal stays on stderr")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	fail := func(code int, rule, msg string) int {
		if *asJSON {
			data, _ := json.MarshalIndent(&runner.Result{Status: verdict.Block, Summary: msg, Applied: []string{}, Refused: []string{},
				Findings: []verdict.Finding{{Rule: rule, Message: msg}}}, "", "  ")
			fmt.Println(string(data))
		}
		return code
	}
	pass := func() int {
		if *asJSON {
			data, _ := json.MarshalIndent(&runner.Result{Status: verdict.Pass, Applied: []string{}, Refused: []string{}}, "", "  ")
			fmt.Println(string(data))
		}
		return 0
	}
	root, err := gitRoot(*repo)
	if err != nil {
		code := notInRepo()
		return fail(code, "not-in-repo", "not in a git repository")
	}
	if *reviewOnly {
		// What an agent left in the working tree, or gardening run by hand.
		docs, err := changedDocs(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return fail(1, "git-failed", err.Error())
		}
		tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		switch {
		case len(docs) == 0:
			fmt.Fprintln(os.Stderr, "workline: no doc changed in the working tree")
			return pass()
		case err != nil:
			fmt.Fprintln(os.Stderr, "workline: reviewing needs a person, on a terminal")
			return fail(64, "no-terminal", "reviewing needs a person, on a terminal")
		}
		defer func() { _ = tty.Close() }()
		if _, err := review.Docs(root, docs, bufio.NewReader(tty), tty, review.Open); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return fail(1, "review-failed", err.Error())
		}
		return pass()
	}
	if isSet(fs, "since") && revParse(root, *since) == "" {
		msg := fmt.Sprintf("--since %s names no commit in this repository", *since)
		fmt.Fprintln(os.Stderr, "workline: "+msg)
		return fail(1, "since-unknown", msg)
	}
	start, from := docsJudgedFrom(root, *since)
	rng := "HEAD"
	if start != "" {
		if head := revParse(root, "HEAD"); head == revParse(root, start) {
			fmt.Fprintf(os.Stderr, "workline: no commit since the docs were last judged (%s)\n", from)
			return pass()
		}
		rng = start + "..HEAD"
	}
	var in *bufio.Reader
	out := io.Writer(os.Stderr)
	if tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
		defer func() { _ = tty.Close() }()
		in, out = bufio.NewReader(tty), tty
	}
	_, _ = fmt.Fprintf(out, "workline: judging the docs made suspect by the commits since %s\n", from)
	judged, err := judgeDocs(root, rng, *ai, in, out)
	if err != nil {
		var gf *gitFailedError
		if errors.As(err, &gf) {
			return fail(1, "git-failed", err.Error())
		}
		var rf *reviewFailedError
		if errors.As(err, &rf) {
			return fail(1, "review-failed", err.Error())
		}
		return fail(1, "config-invalid", err.Error())
	}
	if judged {
		// Judged, and nothing left for a person: the next run starts here.
		head := revParse(root, "HEAD")
		if err := exec.Command("git", "-C", root, "update-ref", docsJudgedRef, head).Run(); err == nil {
			_, _ = fmt.Fprintf(out, "workline: docs judged up to %.7s (%s)\n", head, docsJudgedRef)
		}
	}
	return pass()
}

// docsJudgedRef is where `workline docs` records the commit the docs were
// last judged up to (docs/adr/0010-docs-judged-on-the-merge-request-and-by-gardening.md): a repository pushed to main with no merge
// request judges from there, pushed or not.
const docsJudgedRef = "refs/workline/docs-judged"

// docsJudgedFrom is the commit `workline docs` judges after, and how to say
// it: the one asked for; else where the docs were last judged — the point
// HEAD shares with it, after a rebase or on another branch; else the last
// release (internal/line/landing/release); else none, every commit.
func docsJudgedFrom(root, since string) (string, string) {
	if since != "" {
		return since, since
	}
	if ref := revParse(root, docsJudgedRef); ref != "" {
		if base, err := exec.Command("git", "-C", root, "merge-base", ref, "HEAD").Output(); err == nil {
			return strings.TrimSpace(string(base)), "they were last judged, " + docsJudgedRef
		}
	}
	if rs, err := release.Load(root); err == nil {
		if t, err := release.Last(root, rs.Tags); err == nil && t != "" {
			return t, "the last release, " + t
		}
	}
	return "", "the first commit"
}

// revParse is the commit rev names, or "" when it names none.
func revParse(root, rev string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "-q", "--verify", rev+"^{commit}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// judgeDocs runs the documentalist on the range, with the agent, then has
// the person review each doc it changed; in is nil without a terminal. It
// says whether the docs are judged: the run passed, and every change it
// made was reviewed, or there was none.
// A non-nil error means the run could not start, as a config that is not
// valid: it is said, and the command exits 1.
func judgeDocs(root, rng, ai string, in *bufio.Reader, out io.Writer) (bool, error) {
	statusCmd := exec.Command("git", "-C", root, "-c", "core.quotePath=off", "status", "--porcelain", "--", "*.md")
	var statusErr bytes.Buffer
	statusCmd.Stderr = &statusErr
	dirty, err := statusCmd.Output()
	if err != nil {
		msg := strings.TrimSpace(statusErr.String())
		if msg == "" {
			msg = err.Error()
		}
		err = fmt.Errorf("git status failed: %s", msg)
		_, _ = fmt.Fprintln(out, "workline:", err)
		return false, &gitFailedError{err}
	}
	if len(dirty) > 0 {
		_, _ = fmt.Fprintf(out, "workline: docs have changes not committed:\n%scommit or stash them first, so what the documentalist proposes is reviewed alone\n", dirty)
		return false, nil
	}
	rolesDir, err := resolveRoles(os.Getenv("WORKLINE_ROLES"))
	if err != nil {
		_, _ = fmt.Fprintln(out, "workline:", err)
		return false, nil
	}
	_, _ = fmt.Fprintln(out, "workline: the documentalist judges the docs these commits made suspect…")
	res := runner.Run(runner.Options{Repo: root, RolesDir: rolesDir, Role: "documentalist", Event: "pre-push",
		AI: ai, DefaultAI: userDefaultAI(), Inputs: map[string]string{"range": rng}})
	for _, f := range res.Findings {
		if f.Rule == "config-invalid" {
			_, _ = fmt.Fprintf(out, "  %s: %s\n", f.Rule, f.Message)
			return false, errors.New(f.Message)
		}
	}
	for _, f := range res.Findings {
		// A suspect doc of the range, and what stopped the run: a fix the
		// judge refused, however often the agent was asked.
		if f.Rule == "suspect" && !strings.Contains(f.Message, "left for gardening") || f.Level == "block" || f.Where == "patch" || f.Rule == "left-out" {
			lines := strings.Split(strings.TrimSpace(f.Message), "\n")
			msg := lines[0]
			if last := lines[len(lines)-1]; len(lines) > 1 && strings.HasPrefix(last, "(") {
				msg += " " + last // what became of it: a person judges it, a later round
			}
			_, _ = fmt.Fprintf(out, "  %s %s: %s\n", f.Rule, f.Where, msg)
		}
	}
	for _, n := range res.Notes {
		_, _ = fmt.Fprintf(out, "  note from the agent: %s\n", strings.ReplaceAll(n, "\n", "\n    "))
	}
	// A doc of the range no agent judged yet — none was asked, or it waits
	// for a later round — keeps the ref where it is; one a person must read
	// (too large, judged without being vouched for) does not: it is said.
	waiting := 0
	for _, f := range res.Findings {
		if (f.Rule == "suspect" || f.Rule == "stale") && !strings.Contains(f.Message, "left for gardening") && !strings.Contains(f.Message, "a person") {
			waiting++
		}
	}
	if res.Status != verdict.Pass {
		// The run stopped at the round it was in: the docs of that round,
		// and those left for later rounds, were not judged.
		_, _ = fmt.Fprintf(out, "workline: %s — %s; the docs it was judging, and those after them, are not judged yet: run `workline docs` again\n", res.Status, res.Summary)
	}
	docs, err := changedDocs(root)
	if err != nil {
		_, _ = fmt.Fprintln(out, "workline:", err)
		return false, &gitFailedError{err}
	}
	if len(docs) == 0 {
		_, _ = fmt.Fprintf(out, "workline: %s — no doc changed\n", res.Status)
		return res.Status == verdict.Pass && waiting == 0, nil
	}
	if in == nil {
		_, _ = fmt.Fprintf(out, "workline: %d doc(s) changed in your working tree, for a person to review (git diff), commit what is right, restore the rest\n", len(docs))
		return false, nil
	}
	if _, err := review.Docs(root, docs, in, out, review.Open); err != nil {
		_, _ = fmt.Fprintln(out, "workline:", err)
		return false, &reviewFailedError{err}
	}
	left, err := changedDocs(root)
	if err != nil {
		_, _ = fmt.Fprintln(out, "workline:", err)
		return false, &gitFailedError{err}
	}
	return res.Status == verdict.Pass && waiting == 0 && len(left) == 0, nil
}

// reviewFailedError is a failed review of the docs: they were not judged.
type reviewFailedError struct{ err error }

func (e *reviewFailedError) Error() string { return "review of the docs failed: " + e.err.Error() }
func (e *reviewFailedError) Unwrap() error { return e.err }

// gitFailedError is a failed git listing: the docs were not checked.
type gitFailedError struct{ err error }

func (e *gitFailedError) Error() string { return e.err.Error() }
func (e *gitFailedError) Unwrap() error { return e.err }

// changedDocs lists the docs changed in the working tree. A failure of git
// is an error holding git's stderr, or the error's own text when git said
// nothing: never an empty list.
func changedDocs(root string) ([]string, error) {
	cmd := exec.Command("git", "-C", root, "-c", "core.quotePath=off", "diff", "--name-only", "--", "*.md")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git diff failed: %s", msg)
	}
	return strings.Fields(string(out)), nil
}
