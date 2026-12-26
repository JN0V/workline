package developer

// The bounds on the pull request (ADR-0058, step 1): on the merge-request
// event, no agent, the developer's pull request is held to the issue's
// bounds on its diff against its base. A guarded file a person wrote waits
// on their label, not the bounds; the agent's is refused. The
// rules are read at the base's tip, never at the head: a pull request
// cannot loosen its own check. A file refused blocks, named with its
// rule; a file beyond the issue's Scope, a hint, is said, never refused
// (ADR-0065, change 2). The verdict is kept on the pull request, for the
// auditor (ADR-0046). A person's branch is not held: it is reviewed as
// theirs.

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/doclink"
	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// prBoundsFile keeps, between pre and post, the verdict pre reached.
const prBoundsFile = "pr-bounds.json"

// BoundsKey is the sticky key of the bounds' record on the pull request.
const BoundsKey = "bounds"

// prBounds is the record of one check, hidden in its comment.
type prBounds struct {
	Act     string            `json:"act"` // "bounds"
	Issue   int               `json:"issue"`
	Base    string            `json:"base"` // the base's tip the rules were read at
	Head    string            `json:"head"`
	Files   int               `json:"files"`
	Refused []devmark.Refusal `json:"refused"`
	// Beyond: the files changed beyond the issue's Scope, applied and
	// listed for the reviewer (ADR-0065, change 2).
	Beyond []string `json:"beyond,omitempty"`
	// Person: the guarded files a person's commits changed, which wait on
	// the person's label, not on the bounds (ADR-0058, ADR-0068 §4).
	Person []string `json:"person,omitempty"`
}

func (r prBounds) body() string {
	var b strings.Builder
	fmt.Fprintf(&b, "**The developer's bounds** on this pull request, read at the base's %s: %d file%s changed since it, ", devmark.ShortSHA(r.Base), r.Files, devmark.Plural(r.Files))
	if len(r.Refused) == 0 {
		b.WriteString("each within the bounds of #" + fmt.Sprint(r.Issue) + ".\n")
		if len(r.Person) > 0 {
			fmt.Fprintf(&b, "\n%d guarded file%s a person wrote, not held by the bounds: it merges on the person's `workline:accepted` only: `%s`.\n", len(r.Person), devmark.Plural(len(r.Person)), strings.Join(r.Person, "`, `"))
		}
		if len(r.Beyond) > 0 {
			fmt.Fprintf(&b, "\n%d beyond its %s, a hint, judged by the reviewer's intent lens: `%s`.\n", len(r.Beyond), worktext.Name(worktext.Scope), strings.Join(r.Beyond, "`, `"))
		}
	} else {
		fmt.Fprintf(&b, "%d refused: its next round or a person reverts them ([the bounds](%s)).\n\n| File | Rule |\n|---|---|\n", len(r.Refused), doclink.URL(doclink.Bounds))
		for _, x := range r.Refused {
			fmt.Fprintf(&b, "| `%s` | %s |\n", x.File, x.Rule)
		}
	}
	data, _ := json.Marshal(r)
	fmt.Fprintf(&b, "\n<!-- %s %s -->", devmark.ActMark, data)
	return b.String()
}

// boundsPre is the check, the developer on a merge request.
func boundsPre(runDir, repo string, id int) int {
	where := fmt.Sprintf("merge request %d", id)
	if id <= 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no merge request to hold to the bounds",
			Findings: []verdict.Finding{{Rule: "no-merge-request", Message: "the bounds check runs on a pull request: --target merge-request:<n>"}}})
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil {
		return fail(err)
	}
	if f == nil {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no forge: the bounds were not checked",
			Findings: []verdict.Finding{{Rule: "no-forge", Where: where, Message: "the bounds check reads the pull request's branch and its issue on a forge; " + forge.Missing}}})
	}
	bl, ok := f.(forge.Backlog)
	if !ok {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "the forge lists no comments: the bounds were not checked",
			Findings: []verdict.Finding{{Rule: "no-backlog", Where: where, Message: "the issue's " + worktext.Name(worktext.Scope) + " and the tester's record are read on the forge, which this one does not give"}}})
	}
	mr, err := f.MergeRequest(id)
	if err != nil {
		return external(err)
	}
	n := devmark.BranchIssue(mr.Branch)
	if n == 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "not a developer's pull request: no bounds to hold",
			Findings: []verdict.Finding{{Rule: "not-a-developers-branch", Level: "info", Where: where,
				Message: "it comes from " + mr.Branch + ": a person's pull request, reviewed as one; the bounds hold the developer's own, " + devmark.Branch + "<n>"}}})
	}
	base, head, err := prRange(runDir, repo, mr)
	if err != nil {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "the pull request's commits cannot be read: the bounds were not checked",
			Findings: []verdict.Finding{{Rule: "bounds-unread", Where: where, Message: err.Error()}}})
	}
	is, err := f.Issue(n)
	if err != nil {
		return external(err)
	}
	b, err := readBounds(f, bl, repo, *is)
	if err != nil {
		return external(err)
	}
	// The tests its own record names, frozen at the commit it started
	// from, when the tester's Draft is closed.
	// Frozen tests it cannot read block, never a pass (principle 12).
	var unknown []verdict.Finding
	for _, d := range b.Unread {
		unknown = append(unknown, verdict.Finding{Rule: "frozen-tests-unknown", Where: fmt.Sprintf("merge request %d", d),
			Message: "the tester's Draft for this issue holds no record it can read: which tests are frozen cannot be told, so the bounds cannot pass"})
	}
	if a, ok, err := devmark.ReadRecord(f, id); err != nil {
		return external(err)
	} else if ok {
		for _, t := range a.Acceptance {
			if _, frozen := b.Frozen[t]; frozen {
				continue
			}
			blob, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", a.From+":"+t)
			if a.From == "" || err != nil || blob == "" {
				unknown = append(unknown, verdict.Finding{Rule: "frozen-tests-unknown", Where: t,
					Message: fmt.Sprintf("an acceptance test its record names, frozen at its start commit %q, which cannot be read in this clone (fetch it): what the tester wrote cannot be told, so the bounds cannot pass", devmark.ShortSHA(a.From))})
				continue
			}
			b.Frozen[t], b.Blobs[t] = n, blob
		}
	}
	if len(unknown) > 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "frozen tests unknown: the bounds were not checked", Findings: unknown})
	}
	files, refused, beyond, person, err := prRefusals(repo, b, base, head)
	if err != nil {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "the pull request's diff cannot be read: the bounds were not checked",
			Findings: []verdict.Finding{{Rule: "bounds-unread", Where: where, Message: err.Error()}}})
	}
	rec := prBounds{Act: "bounds", Issue: n, Base: base, Head: head, Files: files, Refused: refused, Beyond: beyond, Person: person}
	if rec.Refused == nil {
		rec.Refused = []devmark.Refusal{}
	}
	v := verdict.Verdict{Status: verdict.Pass, Final: true,
		Summary: fmt.Sprintf("the bounds of #%d hold: %d file%s changed, none refused", n, files, devmark.Plural(files))}
	if len(refused) > 0 {
		v.Status = verdict.Block
		v.Summary = fmt.Sprintf("the bounds of #%d refuse %d of %d file%s changed", n, len(refused), files, devmark.Plural(files))
	}
	for i, w := range reasons(refused) {
		v.Findings = append(v.Findings, verdict.Finding{Rule: refused[i].Rule, Where: refused[i].File,
			Message: "changed on the developer's branch, which its bounds refuse, the agent's commit: " + w})
	}
	for _, f := range person {
		v.Findings = append(v.Findings, verdict.Finding{Rule: "person-guarded-file", Level: "info", Where: f,
			Message: "a guarded file a person wrote: the bounds do not refuse it, it merges on the person's label"})
	}
	for _, f := range beyond {
		v.Findings = append(v.Findings, verdict.Finding{Rule: "beyond-scope", Level: "info", Where: f,
			Message: "changed beyond the issue's " + worktext.Name(worktext.Scope) + ", a hint: never refused, the reviewer's intent lens judges it"})
	}
	if b.HomesIgnored != "" { // never silent (principle 12): every role ignores them alike
		v.Findings = append(v.Findings, verdict.Finding{Rule: "test-homes-ignored", Level: "warn", Where: ".workline/config.yaml",
			Message: "the tester's " + b.HomesIgnored + ": the bounds read the generic homes in their place"})
	}
	if code := writeIntents(runDir, "fallback.yaml", []intent.Intention{{Kind: "comment",
		Value: map[string]any{"sticky": BoundsKey, "body": rec.body()}}}); code != 0 {
		return code
	}
	if err := writeIn(runDir, prBoundsFile, v); err != nil {
		return fail(err)
	}
	return 0 // no question: post gives the verdict, the engine keeps the record
}

// boundsPost gives the verdict pre reached.
func boundsPost(runDir string) int {
	var v verdict.Verdict
	if err := readIn(runDir, prBoundsFile, &v); err != nil {
		return fail(err)
	}
	if code := writeVerdict(runDir, v); code != 0 || v.Status == verdict.Pass {
		return code
	}
	return 1 // a block, as post's exit says it (docs/spec/role-contract.md)
}

// prRange is the commit the rules are read at, the base's tip, and the
// pull request's head: the range given (--input range=base..head), else
// the branches as fetched. Neither read is an error, never a pass.
func prRange(runDir, repo string, mr forge.MergeRequest) (base, head string, err error) {
	commit := func(refs ...string) string {
		for _, r := range refs {
			if r == "" || r == "refs/heads/" || r == "refs/remotes/origin/" {
				continue
			}
			if h, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", r+"^{commit}"); err == nil && h != "" {
				return h
			}
		}
		return ""
	}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "input", "range")); err == nil {
		if a, z, ok := strings.Cut(strings.TrimSpace(string(data)), ".."); ok {
			base, head = commit(a), commit(strings.TrimPrefix(z, "."))
		}
	}
	if head == "" {
		head = commit("refs/remotes/origin/"+mr.Branch, "refs/heads/"+mr.Branch, mr.Head)
	}
	if base == "" && mr.Base != "" {
		base = commit("refs/remotes/origin/"+mr.Base, "refs/heads/"+mr.Base)
	}
	switch {
	case head == "":
		return "", "", fmt.Errorf("the head of %s is not in this clone: fetch it, or give --input range=<base>..<head>", mr.Branch)
	case base == "":
		return "", "", fmt.Errorf("the base %q of the pull request is not in this clone: fetch it, or give --input range=<base>..<head>", mr.Base)
	}
	return base, head, nil
}

// prRefusals holds each file the head changed since its merge base with
// base to the bounds, the rules read at base: how many changed, the ones
// refused, and the ones beyond the Scope. A frozen test as the tester
// wrote it is not the developer's change.
func prRefusals(repo string, b Bounds, base, head string) (files int, refused []devmark.Refusal, beyond, person []string, err error) {
	from, err := gitcmd.Trimmed(repo, "merge-base", base, head)
	if err != nil {
		return 0, nil, nil, nil, fmt.Errorf("no merge base between %s and %s", devmark.ShortSHA(base), devmark.ShortSHA(head))
	}
	raw, err := gitcmd.Output(repo, "diff", "--raw", "--no-abbrev", "--no-renames", "--no-ext-diff", "-z", from, head)
	if err != nil {
		return 0, nil, nil, nil, fmt.Errorf("git diff %s..%s: %w", devmark.ShortSHA(from), devmark.ShortSHA(head), err)
	}
	// Or as git merges the base's own change into it, exactly (withHeld);
	// that merge not made, the tester's blob alone passes.
	own := maps.Clone(b.Blobs)
	maps.DeleteFunc(own, func(t, _ string) bool { return b.Frozen[t] != b.Issue })
	merged, _, _ := withHeld(repo, b.Head, from, own)
	asFrozen := func(t, blob string) bool { return blob == b.Blobs[t] || blob != "" && blob == merged[t] }
	c := newCheckerAt(repo, b, base)
	fields := strings.Split(raw, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		meta, name := strings.Fields(strings.TrimPrefix(fields[i], ":")), fields[i+1]
		if len(meta) < 5 || name == "" {
			return files, refused, beyond, person, errors.New("git diff --raw: a line it cannot read")
		}
		files++
		mode, blob := meta[1], meta[3]
		if b.Frozen[name] > 0 && asFrozen(name, blob) {
			continue // the tester's, as it froze it
		}
		rule := c.rule(name)
		if mode == "120000" {
			if to, err := gitcmd.Trimmed(repo, "cat-file", "blob", blob); err != nil || linkOut(name, to) {
				rule = "symlink-out"
			}
		}
		if (rule == "steering-file" || rule == "gate-file") && byPerson(repo, from, head, name) {
			person = append(person, name) // a guarded file a person wrote waits on their label
		} else if rule != "" {
			refused = append(refused, c.refusal(name, rule))
		} else if c.beyond(name) {
			beyond = append(beyond, name)
		}
	}
	// A test frozen for its issue that the head lacks or changed, though
	// the diff does not show it: added by the tester's Draft, then
	// deleted on the branch, it is in neither end of the range.
	for _, t := range slices.Sorted(maps.Keys(b.Frozen)) {
		if b.Frozen[t] != b.Issue || slices.ContainsFunc(refused, func(r devmark.Refusal) bool { return r.File == t }) {
			continue
		}
		if blob, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", head+":"+t); !asFrozen(t, blob) {
			refused = append(refused, devmark.Refusal{File: t, Rule: "acceptance-test-edit"})
		}
	}
	return files, refused, beyond, person, nil
}

// linkOut says a link at name pointing to to leads out of the tree.
func linkOut(name, to string) bool {
	if path.IsAbs(filepath.ToSlash(to)) || filepath.IsAbs(to) {
		return true
	}
	p := path.Join(path.Dir(name), filepath.ToSlash(to))
	return p == ".." || strings.HasPrefix(p, "../")
}

// byPerson says every commit since from that changed name is a person's:
// it carries no Workline-Role trailer and neither its author nor its
// committer is a bot (the engine commits the agent's work as workline's
// App, an identity the agent does not set). A file the agent touched too
// is still the agent's.
func byPerson(repo, from, head, name string) bool {
	out, err := gitcmd.Trimmed(repo, "log", "--no-merges", "--format=C%ae%x1f%ce%x1f%(trailers:key=Workline-Role,separator=%x2C)", from+".."+head, "--", name)
	if err != nil || strings.TrimSpace(out) == "" {
		return false
	}
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		f := strings.Split(strings.TrimPrefix(l, "C"), "\x1f")
		// The trailer is read with its key, so an empty value still
		// marks the commit; the engine's own commit identities
		// (workline@localhost, workline@invalid) are the agent's too.
		if len(f) != 3 || strings.TrimSpace(f[2]) != "" || agentEmail(f[0]) || agentEmail(f[1]) {
			return false
		}
	}
	return true
}

// agentEmail says an address is one the engine commits with: workline's
// App ("[bot]") or its local identities ("workline@…").
func agentEmail(e string) bool {
	e = strings.ToLower(strings.TrimSpace(e))
	return strings.Contains(e, "[bot]") || strings.HasPrefix(e, "workline@")
}
