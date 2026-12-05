package seams

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/engine"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line"
	"github.com/JN0V/workline/internal/report"
	developer "github.com/JN0V/workline/roles/developer/code"
)

// Seam 2, the documentalist against the developer's round (#2696): the
// developer's branch sets a doc's `checked` to a commit of its own; the
// documentalist's real run blocks on it (checked-not-ancestor), the
// engine shows its findings on the head as the check `workline
// findings`, and the developer's round, asked as the reconciler asks it,
// is due on that block. As four pull requests stood on 2026-12-02: red,
// no round, nobody told.
func TestBranchBlockReachesTheDevelopersRound(t *testing.T) {
	t.Skip("red: #2696")
	w := newWorld(t, "routing: {events: {merge-request: [documentalist]}}\n")
	w.write("src/auth/token.go", "package auth\n\n// Tokens last one hour.\nconst TokenTTL = 3600\n")
	w.write("docs/tech/auth.md", "---\ntype: reference\nsources: [src/auth/token.go]\nchecked: HEAD\n---\n# Authentication\n\nAccess tokens last one hour.\n")
	w.git("add", ".")
	w.git("commit", "-q", "-m", "feat(auth): sign users in with one-hour tokens")
	w.write("docs/tech/auth.md", "---\ntype: reference\nsources: [src/auth/token.go]\nchecked: "+w.git("rev-parse", "--short", "HEAD")+"\n---\n# Authentication\n\nAccess tokens last one hour.\n")
	w.git("commit", "-q", "-am", "docs: confirm the auth doc against the code")

	const branch = "workline/developer/7"
	w.git("checkout", "-q", "-b", branch)
	w.write("src/auth/token.go", "package auth\n\n// Tokens last two hours.\nconst TokenTTL = 7200\n")
	w.git("commit", "-q", "-am", "feat(auth): keep users signed in for two hours")
	w.write("docs/tech/auth.md", "---\ntype: reference\nsources: [src/auth/token.go]\nchecked: "+w.git("rev-parse", "--short", "HEAD")+"\n---\n# Authentication\n\nAccess tokens last two hours.\n")
	w.git("commit", "-q", "-am", "docs: follow tokens lasting two hours")
	head := w.git("rev-parse", "HEAD")
	w.git("push", "-q", "origin", "main", branch)
	w.git("fetch", "-q", "origin")

	f, spec := w.fake(forge.FakeState{
		Issues: []forge.FakeItem{{ID: 7, Title: "Keep users signed in for two hours", Labels: []string{"workline:developing"}, Author: "JN0V", Insider: true,
			Body: "## Need\n\nI want to stay signed in for two hours.\n\n## Scope\n\n- `src/auth/token.go`: the token's lifetime.\n"}},
		MergeRequests: []forge.FakeItem{{ID: 1, Branch: branch, Base: "main", Title: "Keep users signed in for two hours", Body: "Closes #7",
			Comments: []forge.FakeComment{{Body: "**The developer**'s record of this pull request, for its next runs and the auditor.\n\n" +
				`<!-- workline:developer-act {"act":"code","issue":7,"code":["src/auth/token.go"],"proof":{"result":"green","passed":1}} -->` + "\n<!-- workline:sticky=developer/code -->"}}}},
	})

	// The pull request's line, the documentalist on it, no agent.
	res := line.Run("merge-request", engine.Options{Repo: w.repo, RolesDir: rolesDir, AI: "none",
		Inputs: map[string]string{"range": "main..HEAD"}, NoApply: true})
	var block string
	for _, x := range res.Findings {
		if x.Rule == "checked-not-ancestor" && x.Where == "docs/tech/auth.md" {
			block = x.Message
		}
	}
	if block == "" {
		t.Fatalf("the documentalist did not block on the branch's `checked`: %s (%s), %+v", res.Status, res.Summary, res.Findings)
	}

	// The engine shows its findings on the head it judged.
	shown := engine.Annotate(engine.FromMergeRequest{Repo: w.repo, RolesDir: rolesDir, Forge: spec, ID: 1, Head: head},
		func(read func(string) ([]byte, error)) ([]forge.Annotation, int) {
			return report.Annotations(read, documentalist(report.FromLine(res)))
		})
	notes, err := f.Findings(head)
	if err != nil || !strings.Contains(strings.Join(texts(notes), "\n"), "a commit the base") {
		t.Fatalf("the block is not on the head's check `%s`: %v, %+v (%+v)", forge.FindingsCheck, err, notes, shown)
	}

	// The developer's round, as the reconciler asks whether one is due.
	mr, err := f.MergeRequest(1)
	if err != nil {
		t.Fatal(err)
	}
	due, err := developer.RoundDue(f, w.repo, mr)
	if err != nil {
		t.Fatal(err)
	}
	if !due {
		t.Errorf("no round is due on the documentalist's block the branch causes (%q): the pull request stays red, nobody told", block)
	}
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

// texts is each annotation's message.
func texts(notes []forge.Annotation) []string {
	var out []string
	for _, n := range notes {
		out = append(out, n.Level+" "+n.Title+": "+n.Message)
	}
	return out
}
