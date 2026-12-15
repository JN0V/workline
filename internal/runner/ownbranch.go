package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"go.yaml.in/yaml/v3"
)

// ownPush is the commit message a role asks its patches pushed with, on
// the merge request it targets, out/merge-request.yaml's `push:`; "" for
// none: then they go in a comment.
func ownPush(runDir string) string {
	var mr struct{ Push string }
	if data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml")); err != nil || yaml.Unmarshal(data, &mr) != nil {
		return ""
	}
	return strings.TrimSpace(mr.Push)
}

// ownTitle is the title a role asks its pull request renamed to, out/
// merge-request.yaml's `title:` beside a `push:` (#2208); "" for none.
func ownTitle(runDir string) string {
	var mr struct{ Title string }
	if data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml")); err != nil || yaml.Unmarshal(data, &mr) != nil {
		return ""
	}
	return strings.TrimSpace(mr.Title)
}

// ownBody is the description a role asks its own merge request's
// rewritten to, out/merge-request.yaml's `body:` beside `describe: true`
// on a run that targets it (#2572); "" for none. A `body:` alone is a
// merge request's to open, never the target's.
func ownBody(runDir string) string {
	var mr struct {
		Body     string
		Describe bool
	}
	if data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml")); err != nil || yaml.Unmarshal(data, &mr) != nil || !mr.Describe {
		return ""
	}
	return mr.Body
}

// describeOwn rewrites the merge request's description: from the role's
// own branch only, never another's; the same description is left.
func describeOwn(f forge.Forge, st runState, body string) error {
	mr, err := f.MergeRequest(st.Target.ID)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(mr.Branch, branchPrefix(st.Role)) || !mr.Here {
		return fmt.Errorf("merge request %d comes from %s, not a branch of the %s's own: its description not rewritten", st.Target.ID, mr.Branch, st.Role)
	}
	if mr.Body == body {
		return nil
	}
	d, ok := f.(forge.Described)
	if !ok {
		return fmt.Errorf("this forge rewrites no description: merge request %d's says what its round before did", st.Target.ID)
	}
	return d.DescribeMergeRequest(st.Target.ID, body)
}

// baseMerge is a merge of the base the role asks committed on its own
// branch (docs/adr/0067-a-role-request-behind-main-merges-main-in.md): the base's commit merged in, and the tree the merge
// settled, its conflicts' markers gone.
// Bundle is the run's git bundle of the tree's objects, "" for none: the
// clone that applies may not be the one that merged (#1704).
type baseMerge struct{ Base, Tree, Bundle string }

// ownMerge is out/merge-request.yaml's `merge:` and `tree:`, nil none.
func ownMerge(runDir string) *baseMerge {
	var mr struct{ Merge, Tree string }
	if data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml")); err != nil || yaml.Unmarshal(data, &mr) != nil || mr.Merge == "" || mr.Tree == "" {
		return nil
	}
	m := &baseMerge{Base: mr.Merge, Tree: mr.Tree}
	if b := filepath.Join(runDir, "out", "merge.bundle"); fileIs(b) { // devmark.MergeBundle
		m.Bundle = b
	}
	return m
}

// ownReady says the role asks its own Draft, the merge request it
// targets, marked ready for review: out/merge-request.yaml's `ready:
// true` (the developer's, #969).
func ownReady(runDir string) bool {
	var mr struct{ Ready bool }
	if data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml")); err != nil || yaml.Unmarshal(data, &mr) != nil {
		return false
	}
	return mr.Ready
}

// markOwnReady marks the merge request ready for review: from the role's
// own branch only, never another's; one ready already is left, so a
// resumed apply marks nothing twice.
func markOwnReady(f forge.Forge, st runState) error {
	mr, err := f.MergeRequest(st.Target.ID)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(mr.Branch, branchPrefix(st.Role)) || !mr.Here {
		return fmt.Errorf("merge request %d comes from %s, not a branch of the %s's own: not marked ready", st.Target.ID, mr.Branch, st.Role)
	}
	if !mr.Draft {
		return nil
	}
	r, ok := f.(forge.Readied)
	if !ok {
		return fmt.Errorf("this forge marks no draft ready: a person marks merge request %d ready", st.Target.ID)
	}
	return r.MarkReady(st.Target.ID)
}

// commitOnOwnBranch commits what the patches wrote on the merge request's
// branch, the role's own (workline/<role>/…, in this repository), on top
// of what others pushed, and pushes it without force: the working tree
// must be at that branch's tip, else nothing is committed. Another's
// branch is never written to (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md). A merge of the base (docs/adr/0067-a-role-request-behind-main-merges-main-in.md)
// is committed whole, its tree the role's, its parents the tip and the
// base's commit, never a rewrite; the working tree moved to it.
func commitOnOwnBranch(f forge.Forge, st runState, message string, merge *baseMerge) error {
	mr, err := f.MergeRequest(st.Target.ID)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(mr.Branch, branchPrefix(st.Role)) || !mr.Here {
		return fmt.Errorf("merge request %d comes from %s, not a branch of the %s's own: nothing is pushed there", st.Target.ID, mr.Branch, st.Role)
	}
	head, err := Git(st.Repo, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	tipRef := mr.Branch // the clone keeps it; else its tip on origin, fetched
	if !forge.KeepsBranches(f) {
		if _, err := Git(st.Repo, nil, "fetch", "-q", "origin", mr.Branch); err != nil {
			return fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
		}
		tipRef = "FETCH_HEAD"
	}
	tip, err := Git(st.Repo, nil, "rev-parse", tipRef)
	if err != nil {
		return err
	}
	if strings.TrimSpace(tip) != strings.TrimSpace(head) {
		return fmt.Errorf("the working tree is at %s, not at %s's tip %s: check the branch out first; nothing is committed", Short(head), mr.Branch, Short(tip))
	}
	if merge != nil {
		if err := commitMerge(f, st, mr, message, *merge); err != nil {
			return err
		}
	} else if err := commitWritten(st, message); err != nil {
		return err
	}
	if forge.KeepsBranches(f) {
		if on, _ := Git(st.Repo, nil, "symbolic-ref", "-q", "--short", "HEAD"); strings.TrimSpace(on) == mr.Branch {
			return nil
		}
		_, err := Git(st.Repo, nil, "branch", "-f", mr.Branch, "HEAD")
		return err
	}
	if _, err := Git(st.Repo, nil, "push", "-q", "origin", "HEAD:refs/heads/"+mr.Branch); err != nil {
		return fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
	}
	return nil
}

// commitMerge commits the role's merge of the base on HEAD: the base's
// commit in its base branch's history, never another branch's, nothing
// written by a patch beside it. The working tree moves to it as a
// fast-forward would: git refuses it whole, or makes it whole.
func commitMerge(f forge.Forge, st runState, mr forge.MergeRequest, message string, m baseMerge) error {
	if len(st.Written) > 0 {
		return errors.New("a merge of the base is committed alone: patches beside it are not")
	}
	baseRef := "refs/heads/" + mr.Base
	if !forge.KeepsBranches(f) {
		if _, err := Git(st.Repo, nil, "fetch", "-q", "origin", mr.Base); err != nil {
			return fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
		}
		baseRef = "FETCH_HEAD"
	}
	if !IsAncestor(st.Repo, m.Base, baseRef) {
		return fmt.Errorf("%s is not in %s's history: only the base is merged in", Short(m.Base), mr.Base)
	}
	if !isTree(st.Repo, m.Tree) && m.Bundle != "" {
		if _, err := Git(st.Repo, nil, "bundle", "unbundle", m.Bundle); err != nil {
			return fmt.Errorf("the merge's tree %s is not in this clone, nor read from the run's bundle: %v", Short(m.Tree), err)
		}
	}
	if !isTree(st.Repo, m.Tree) {
		return fmt.Errorf("the merge's tree %s is not in this clone", Short(m.Tree))
	}
	args := []string{"commit-tree", m.Tree, "-p", "HEAD", "-p", m.Base, "-F", "-"}
	if signed, _ := Git(st.Repo, nil, "config", "--bool", "--get", "commit.gpgsign"); strings.TrimSpace(signed) == "true" {
		args = append(args, "-S") // as `git commit` signs
	}
	commit, err := Git(st.Repo, strings.NewReader(message+"\n\n"+st.trailers()+"\n"), args...)
	if err != nil {
		return err
	}
	// The checkout's config, laid there uncommitted for the run, gives way to
	// the one the merge brings: the base's setting that was fixed (#1513). It
	// is set aside, and put back if the merge fails.
	const cfg = ".workline/config.yaml"
	cfgPath := filepath.Join(st.Repo, cfg)
	var aside []byte
	moved := false
	if tracked, err := Git(st.Repo, nil, "ls-files", "--", cfg); err == nil && strings.TrimSpace(tracked) == "" {
		if _, err := Git(st.Repo, nil, "cat-file", "-e", m.Tree+":"+cfg); err == nil {
			if b, err := os.ReadFile(cfgPath); err == nil {
				aside, moved = b, true
				_ = os.Remove(cfgPath)
			}
		}
	}
	_, err = Git(st.Repo, nil, "merge", "--ff-only", "-q", strings.TrimSpace(commit))
	if err != nil && moved {
		_ = os.WriteFile(cfgPath, aside, 0o644)
	}
	return err
}

// fileIs tells whether a file is there.
func fileIs(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// isTree tells whether the clone holds the tree.
func isTree(repo, tree string) bool {
	kind, err := Git(repo, nil, "cat-file", "-t", tree)
	return err == nil && strings.TrimSpace(kind) == "tree"
}

// commitWritten commits what the patches wrote on HEAD.
func commitWritten(st runState, message string) error {
	steps := [][]string{
		append([]string{"add", "--"}, st.Written...),
		{"commit", "-q", "-m", message, "-m", st.trailers()},
	}
	for _, s := range steps {
		if _, err := Git(st.Repo, nil, s...); err != nil {
			_, _ = Git(st.Repo, nil, append([]string{"reset", "-q", "--"}, st.Written...)...)
			return err
		}
	}
	return nil
}

// pushToMergeRequest puts the diff of what the run's patches wrote in one
// comment on the merge request it targets, for its author to apply: workline
// pushes nothing to a merge request's branch (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md), not even a move of
// `checked`.
func pushToMergeRequest(f forge.Forge, st runState, runDir string) (verdict.Finding, error) {
	diff, err := writtenDiff(st)
	if err != nil {
		return verdict.Finding{}, err
	}
	body := fmt.Sprintf("**Proposed by workline's %s**, not pushed: workline pushes nothing to a merge request's branch. Apply it with `git apply`:\n\n%s", st.Role, diffBlock(diff))
	if err := f.Sticky(*st.Target, body, forge.Marker("sticky="+st.Role+"/patch"), true); err != nil {
		return verdict.Finding{}, err
	}
	return verdict.Finding{Rule: "patch-as-comment", Level: "warn", Message: "the patches went in a comment: workline pushes nothing to a merge request's branch"}, nil
}

// writtenDiff is the diff of the files the run wrote, as git prints it:
// never trimmed, since a hunk's last line may be a blank line of context,
// and without it the diff no longer applies. A file the run created — a
// split's or a condense's new doc — is not tracked yet, so `git diff`
// leaves it out: it is diffed against nothing, a new file, the index left
// as it was.
func writtenDiff(st runState) (string, error) {
	if len(st.Written) == 0 {
		return "", nil // no path: git would diff, and list, the whole tree
	}
	diff, err := gitRaw(st.Repo, append([]string{"diff", "--"}, st.Written...)...)
	if err != nil {
		return "", err
	}
	created, err := gitRaw(st.Repo, append([]string{"ls-files", "-z", "--others", "--"}, st.Written...)...)
	if err != nil {
		return "", err
	}
	for _, p := range strings.Split(created, "\x00") {
		if p == "" {
			continue
		}
		d, err := gitRaw(st.Repo, "diff", "--no-index", "--", os.DevNull, p)
		if err != nil {
			return "", err
		}
		diff += d
	}
	return diff, nil
}

// diffBlock is a diff as a comment shows it, for a person to copy whole and
// apply with `git apply`: its fence longer than any run of backticks in it,
// so a code block of a doc it changes does not end the block early (#145).
func diffBlock(diff string) string {
	if !strings.HasSuffix(diff, "\n") {
		diff += "\n"
	}
	fence := record.FenceFor(diff)
	return fence + "diff\n" + diff + fence
}
