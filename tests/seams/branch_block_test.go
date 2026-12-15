package seams

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/cmd/workline/report"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	developer "github.com/JN0V/workline/roles/developer/code"
)

// Seam 2 is the documentalist's word handed on from a pull request:
// since decision 13 of ADR-0078 it informs and never blocks there, but
// on a docs check that could not run. Its real run on the pull request
// passes, the engine shows its findings on the head as the check
// `workline findings`, warnings, and the developer's round, asked as the
// reconciler asks it, is due on none: nothing is red to hand on. A docs
// check that could not run is a red verdict, kept and said.

// developerRequest is a project whose developer's branch for issue #7 is
// pushed, its pull request open on the fake forge with the developer's
// record; change makes the branch's commits.
func developerRequest(t *testing.T, config string, base, change func(w *world)) (w *world, f *forge.Fake, spec, head string) {
	t.Helper()
	w = newWorld(t, config)
	base(w)
	const branch = "workline/developer/7"
	w.git("checkout", "-q", "-b", branch)
	change(w)
	head = w.git("rev-parse", "HEAD")
	w.git("push", "-q", "origin", "main", branch)
	w.git("fetch", "-q", "origin")
	f, spec = w.fake(forge.FakeState{
		Issues: []forge.FakeItem{{ID: 7, Title: "Keep users signed in for two hours", Labels: []string{"workline:developing"}, Author: "JN0V", Insider: true,
			Body: "## Need\n\nI want to stay signed in for two hours.\n\n## Scope\n\n- `src/auth/token.go`: the token's lifetime.\n"}},
		MergeRequests: []forge.FakeItem{{ID: 1, Branch: branch, Base: "main", Title: "Keep users signed in for two hours", Body: "Closes #7",
			Comments: []forge.FakeComment{{Body: "**The developer**'s record of this pull request, for its next runs and the auditor.\n\n" +
				`<!-- workline:developer-act {"act":"code","issue":7,"code":["src/auth/token.go"],"proof":{"result":"green","passed":1}} -->` + "\n<!-- workline:sticky=developer/code -->"}}}},
	})
	return w, f, spec, head
}

// roundAfterTheDocumentalist runs the pull request's line, the
// documentalist on it with no agent, checks it passes and says rule,
// a warning, never a block; has the engine show its findings on the
// head; and asks the developer's round whether it is due. It gives the
// warning's words and the round's answer.
func roundAfterTheDocumentalist(t *testing.T, w *world, f *forge.Fake, spec, head, rule string) (said string, due bool) {
	t.Helper()
	res := states.Run("merge-request", runner.Options{Repo: w.repo, RolesDir: rolesDir, AI: "none",
		Inputs: map[string]string{"range": "main..HEAD"}, NoApply: true})
	if res.Status != verdict.Pass || slices.ContainsFunc(res.Findings, func(x verdict.Finding) bool { return x.Level == "block" }) {
		t.Fatalf("the documentalist blocks a pull request: %s (%s), %+v", res.Status, res.Summary, res.Findings)
	}
	for _, x := range res.Findings {
		if x.Rule == rule && x.Level == "warn" {
			said = x.Message
		}
	}
	if said == "" {
		t.Fatalf("the documentalist did not say %s as a warning: %s (%s), %+v", rule, res.Status, res.Summary, res.Findings)
	}
	shown := landing.Annotate(runner.FromMergeRequest{Repo: w.repo, RolesDir: rolesDir, Forge: spec, ID: 1, Head: head},
		func(read func(string) ([]byte, error)) ([]forge.Annotation, int) {
			return report.Annotations(read, documentalist(report.FromLine(res)))
		})
	notes, err := findingsOn(f, head)
	if err != nil || !strings.Contains(strings.Join(texts(notes), "\n"), said) {
		t.Fatalf("the warning is not on the head's check `%s`: %v, %+v (%+v)", forge.FindingsCheck, err, notes, shown)
	}
	mr, err := f.MergeRequest(1)
	if err != nil {
		t.Fatal(err)
	}
	if due, err = developer.RoundDue(f, w.repo, mr); err != nil {
		t.Fatal(err)
	}
	return said, due
}

// The normal hand-off (#2248, then decision 13): the developer's change
// takes a user page over its budget, within it on the base; the
// documentalist warns of it on the head, never blocks, and no round is
// due on a warning.
func TestSeam2_NormalBudgetIsWarnedNoRound(t *testing.T) {
	const config = "routing: {events: {merge-request: [documentalist]}}\nroles: {documentalist: {settings: {budgets: {doc-lines: 4}}}}\n"
	w, f, spec, head := developerRequest(t, config,
		func(w *world) {
			w.write("README.md", "# Project\n\nA small project.\n")
			w.git("add", ".")
			w.git("commit", "-q", "-m", "docs: the project's page")
		},
		func(w *world) {
			w.write("README.md", "# Project\n\nA small project.\n\nIt signs users in.\n\nTokens last two hours.\n")
			w.git("commit", "-q", "-am", "docs: say what it does")
		})
	said, due := roundAfterTheDocumentalist(t, w, f, spec, head, "doc-too-long")
	if due {
		t.Errorf("a round is due on the documentalist's warning of a page taken over its budget (%q)", said)
	}
}

// The incident (#2696): the developer's branch sets a doc's `checked` to
// a commit of its own; on 2026-12-02 the documentalist blocked on it,
// and no round was due: four pull requests red, no round, nobody told.
// Since decision 13 it is said on the head, the pull request not red.
func TestSeam2_IncidentBranchCheckedIsSaidNotRed(t *testing.T) {
	doc := func(checked, hours string) string {
		return "---\ntype: reference\nsources: [src/auth/token.go]\nchecked: " + checked + "\n---\n# Authentication\n\nAccess tokens last " + hours + ".\n"
	}
	w, f, spec, head := developerRequest(t, "routing: {events: {merge-request: [documentalist]}}\n",
		func(w *world) {
			w.write("src/auth/token.go", "package auth\n\n// Tokens last one hour.\nconst TokenTTL = 3600\n")
			w.write("docs/tech/auth.md", doc("HEAD", "one hour"))
			w.git("add", ".")
			w.git("commit", "-q", "-m", "feat(auth): sign users in with one-hour tokens")
			w.write("docs/tech/auth.md", doc(w.git("rev-parse", "--short", "HEAD"), "one hour"))
			w.git("commit", "-q", "-am", "docs: confirm the auth doc against the code")
		},
		func(w *world) {
			w.write("src/auth/token.go", "package auth\n\n// Tokens last two hours.\nconst TokenTTL = 7200\n")
			w.git("commit", "-q", "-am", "feat(auth): keep users signed in for two hours")
			w.write("docs/tech/auth.md", doc(w.git("rev-parse", "--short", "HEAD"), "two hours"))
			w.git("commit", "-q", "-am", "docs: follow tokens lasting two hours")
		})
	roundAfterTheDocumentalist(t, w, f, spec, head, "checked-not-ancestor")
}

// documentalist keeps the documentalist's findings of a line's run, the
// ones `workline apply --line` shows on the head.
func documentalist(items []report.Item) []report.Item {
	var out []report.Item
	for _, i := range items {
		if i.Role == "documentalist" {
			out = append(out, i)
		}
	}
	return out
}

// texts is each annotation's level, title and message.
func texts(notes []forge.Annotation) []string {
	var out []string
	for _, n := range notes {
		out = append(out, n.Level+" "+n.Title+": "+n.Message)
	}
	return out
}

// A docs check that could not run on a pull request blocks it (ADR-0078,
// decision 13): the change adds a derived fact whose command is not
// declared. The run's verdict is a final block naming the check, kept red
// for the head on the forge, as a block is, and said on the pull request,
// never taken for an outage run again at each reconcile.
func TestSeam2_CheckNotRunIsARedVerdictKept(t *testing.T) {
	const config = "routing: {events: {merge-request: [documentalist]}}\n"
	doc := func(checked, more string) string {
		return "---\ntype: reference\nsources: [src/auth/token.go]\nchecked: " + checked + "\n---\n# Authentication\n\nAccess tokens last one hour.\n" + more
	}
	var checked string
	w, f, _, head := developerRequest(t, config,
		func(w *world) {
			checked = w.git("rev-parse", "--short", "HEAD")
			w.write("docs/tech/auth.md", doc(checked, ""))
			w.git("add", "docs")
			w.git("commit", "-q", "-m", "docs: say how long tokens last")
		},
		func(w *world) {
			w.write("docs/tech/auth.md", doc(checked, "\nThe code holds <!-- workline:derive auth-files -->3<!-- workline:end --> files.\n"))
			w.git("commit", "-q", "-am", "docs(auth): count the files of the auth package")
		})
	res := states.Run("merge-request", runner.Options{Repo: w.repo, RolesDir: rolesDir, AI: "none",
		Inputs: map[string]string{"range": "main..HEAD"}, NoApply: true})
	said := ""
	for _, s := range res.Steps {
		if s.Name == "documentalist" && s.Result != nil {
			said = s.Result.Summary
		}
	}
	if res.Status != verdict.Block || !strings.Contains(said, "derive-unknown") {
		t.Fatalf("a docs check that did not run does not block the pull request, named: %s (%s; the documentalist's: %q), %+v", res.Status, res.Summary, said, res.Findings)
	}
	if _, err := landing.KeepVerdict(f, res.HeadVerdict(head)); err != nil {
		t.Fatal(err)
	}
	if class, why, err := f.Verdict(head); err != nil || class != "red" {
		t.Errorf("the head's verdict is not kept red: %q (%s), %v", class, why, err)
	}
	if err := landing.SayVerdict(f, 1, res.HeadVerdict(head)); err != nil {
		t.Fatal(err)
	}
	comments, err := f.Comments(forge.Target{Kind: "merge-request", ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if said := strings.Join(comments, "\n"); !strings.Contains(said, "derive-unknown") {
		t.Errorf("the pull request is not told which docs check did not run:\n%s", said)
	}
}

// findingsOn are the annotations of the last check `workline findings`
// the fake forge keeps on head, none when it keeps none.
func findingsOn(f *forge.Fake, head string) ([]forge.Annotation, error) {
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	for _, c := range slices.Backward(s.Checks) {
		if c.Name == forge.FindingsCheck && c.Commit == head {
			return c.Annotations, nil
		}
	}
	return nil, nil
}
