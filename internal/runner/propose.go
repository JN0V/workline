package runner

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner/worktree"
)

// proposedTask is the task a run judged with NoApply proposes a merge
// request for — the key the role named in out/merge-request.yaml, as its
// branch says it — or "" when it names none.
func proposedTask(runDir string) string {
	mr, found := readMergeRequest(runDir)
	if !found || mr.unread("key") != nil {
		return ""
	}
	return slugify(mr.Key)
}

// proposedFrom is the commit the role's branch starts from, as it named
// it in out/merge-request.yaml: a branch opened from it as it is, with
// nothing written on it (#1434). "" when it names none.
func proposedFrom(runDir string) string {
	mr, found := readMergeRequest(runDir)
	if !found || mr.unread(proposalKeys...) != nil {
		return ""
	}
	return mr.From
}

// branchPrefix is where a role's merge requests come from (docs/adr/0006-gardening-opens-one-merge-request-per-task.md).
func branchPrefix(roleName string) string { return "workline/" + roleName + "/" }

// DefaultTitle is a role's merge request's title when it names none, or
// one too long for a squash's " (#N)".
func DefaultTitle(roleName string) string {
	return "chore(" + roleName + "): what the " + roleName + " proposes"
}

// openMergeRequest commits what the run's patches wrote on the role's branch
// for this task, force-pushes it, opens its merge request or updates the one
// open. It is built in tree, the worktree apart the patches were written
// in, the checkout never moved (#1372). The role names the task's key and
// the title in out/merge-request.yaml.
//
// A run whose push failed has its commits on the branch still: the tip
// is returned, kept (runState.Committed), and its resume pushes them as
// they are, nothing committed again (#739).
func openMergeRequest(f forge.Forge, st runState, runDir, tree string) (int, string, error) {
	mr, found := readMergeRequest(runDir)
	if err := mr.unread(append([]string{"key", "title", "body", "draft"}, proposalKeys...)...); found && err != nil {
		return 0, "", fmt.Errorf("out/merge-request.yaml: %w", err)
	}
	mr.Key = mergeRequestKey(st, runDir)
	mr.Title, mr.Body = fitTitle(mr.Title, mr.Body, st.Role, mr.Draft)
	return proposeBranch(f, st.Repo, tree, st.Role, mr.Key, mr.Title, mr.Body, mr.Draft, st.trailers(), st.Written, mr.Proposal, st.Committed)
}

// fitTitle is the title a merge request opens with, and its body: the
// role's own title for none, or for one past what a squash leaves within
// the committer's subject (a squash adds " (#N)",
// docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md), the
// one proposed then said in the body, never replaced in silence.
func fitTitle(title, body, role string, draft bool) (string, string) {
	limit := forge.TitleMax
	if draft {
		limit -= len("Draft: ") // GitLab's draft is a title prefix
	}
	if title != "" && len([]rune(title)) <= limit {
		return title, body
	}
	if title != "" {
		if body = strings.TrimRight(body, "\n"); body != "" {
			body += "\n\n"
		}
		body += fmt.Sprintf("The title proposed, %q, runs %d characters, past the %d a squash leaves within the committer's subject: replaced by the role's own; retitle it as you merge.\n",
			title, len([]rune(title)), limit)
	}
	return DefaultTitle(role), body
}

// Proposal is how a role's branch is built, beyond the files written
// (out/merge-request.yaml): the commit it starts from, and the files in
// commits apart.
type Proposal struct {
	// From is the commit the branch starts from, "" the base's tip: the
	// developer's on the tester's Draft (docs/adr/0054-the-developer-takes-a-ready-issue-to-a-pull-request.md). Its commits past the
	// base are not a person's.
	From string `yaml:"from,omitempty"`
	// Merged is a commit of the base merged into From first, which was
	// behind it: the branch starts from that merge, the engine's, git's
	// clean merge of the two (#1941). "" for none.
	Merged string `yaml:"merged,omitempty"`
	// Commits are the files written, each group its own commit, in order;
	// those no group names go in the last, Message its message (the
	// developer's code and tests apart, docs/adr/0054-the-developer-takes-a-ready-issue-to-a-pull-request.md).
	Commits []Commit `yaml:"commits,omitempty"`
	// Message is the last commit's message, "" the title: the developer's
	// subject, as the project's commit check reads it (#736).
	Message string `yaml:"message,omitempty"`
}

// Commit is one commit of a branch: its message, the files it holds.
type Commit struct {
	Message string   `yaml:"message"`
	Files   []string `yaml:"files"`
}

// commits are the commits the written files go in: the groups named, each
// holding the files written it names, then the rest under the title.
func (p Proposal) commits(title string, written []string) []Commit {
	var out []Commit
	left := slices.Clone(written)
	for _, c := range p.Commits {
		var files []string
		for _, f := range c.Files {
			if i := slices.Index(left, f); i >= 0 {
				files = append(files, f)
				left = slices.Delete(left, i, i+1)
			}
		}
		if len(files) > 0 && strings.TrimSpace(c.Message) != "" {
			out = append(out, Commit{Message: c.Message, Files: files})
		}
	}
	if len(left) > 0 || len(out) == 0 {
		msg := title
		if strings.TrimSpace(p.Message) != "" {
			msg = p.Message
		}
		out = append(out, Commit{Message: msg, Files: left})
	}
	return out
}

// mergeRequestKey is the task's key the role named in
// out/merge-request.yaml, its branch's name; the role's name without one.
func mergeRequestKey(st runState, runDir string) string {
	mr, _ := readMergeRequest(runDir) // a key unread is none
	if mr.Key == "" {
		return st.Role
	}
	return mr.Key
}

// ErrLeftToAPerson says a role's branch holds a commit a person added:
// nothing is pushed over it, the branch and its merge request are theirs
// (docs/adr/0034-the-release-fix-follows-its-base.md, amended).
var ErrLeftToAPerson = errors.New("left to a person")

// ProposeBranchIn commits the files written in tree, a worktree of repo's
// HEAD, detached, on the role's branch for a task (workline/<role>/<key>),
// and pushes it and opens its merge request as proposeBranch does; repo's
// checkout never moved nor changed (#1405).
func ProposeBranchIn(f forge.Forge, repo, tree, roleName, key, title, body string, draft bool, trailers string, written []string) (int, error) {
	id, _, err := proposeBranch(f, repo, tree, roleName, key, title, body, draft, trailers, written, Proposal{}, "")
	return id, err
}

// proposeBranch commits the files written on the role's branch for a task
// (workline/<role>/<key>), built as p says, force-pushes it — unless the
// forge keeps its branches in the clone — opens its merge request or
// updates the one open (a draft when draft is true), and puts the working
// tree back; a branch a person committed to is never pushed over:
// ErrLeftToAPerson. It returns the branch's tip once committed. committed, when the branch's tip still, is a failed push's
// commits: pushed as they are, nothing committed again (#739). tree, when
// not "", is a worktree of repo's HEAD, detached, holding the files
// written: the branch is built there, repo's checkout never moved (#1372).
func proposeBranch(f forge.Forge, repo, tree, roleName, key, title, body string, draft bool, trailers string, written []string, p Proposal, committed string) (int, string, error) {
	base, err := Git(repo, nil, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return 0, "", errors.New("a merge request is opened from a branch; this run is on a detached HEAD")
	}
	// at: where the branch is built; home: the checkout that puts it back.
	at, home := repo, []string{base}
	if tree != "" {
		head, err := Git(tree, nil, "rev-parse", "HEAD")
		if err != nil {
			return 0, "", err
		}
		at, home = tree, []string{"--detach", head}
	}
	branch := branchPrefix(roleName) + slugify(key)
	baseTip, was, err := Tips(repo, base, branch, forge.KeepsBranches(f))
	if err != nil {
		return 0, "", err
	}
	if was != "" {
		// The commits it started from are not a person's; on another role's
		// commit, nor that role's older ones, rewritten since.
		since := []string{baseTip}
		if p.From != "" {
			since = append(since, p.From)
		}
		who, err := PersonsCommitPast(repo, since, was, roleName, p.From != "")
		if err != nil {
			return 0, "", fmt.Errorf("the commits of %s could not be read: %w", branch, err)
		}
		if who != "" {
			return 0, "", fmt.Errorf("%w: %s", ErrLeftToAPerson, who)
		}
	}
	var steps [][]string
	tip := ""
	if now, _ := Git(repo, nil, "rev-parse", "--verify", "-q", "refs/heads/"+branch); committed == "" || now != committed {
		start := []string{"checkout", "-q", "-B", branch}
		if p.From != "" {
			// The files written carried over onto p.From, merged: the
			// working tree is at the base's tip, which may have changed
			// them since p.From left it, and a plain checkout refuses
			// then (#856). Their change from the base's tip lands on
			// p.From, the base's own changes to them not carried in;
			// with p.Merged, onto the base merged into p.From first.
			from := p.From
			if p.Merged != "" {
				if from, err = MergedFrom(repo, p.From, p.Merged, base); err != nil {
					return 0, "", err
				}
			}
			start = []string{"checkout", "-q", "-m", "-B", branch, from}
		}
		steps = append(steps, start)
		if len(written) > 0 { // none: the branch is p.From as it is (#1434)
			for _, c := range p.commits(title, written) {
				steps = append(steps, append([]string{"add", "--"}, c.Files...), []string{"commit", "-q", "-m", c.Message, "-m", trailers})
			}
		}
	} else {
		tip = committed // on the branch already: nothing new to commit
	}
	if !forge.KeepsBranches(f) {
		steps = append(steps, []string{"push", "-q", "--force", "origin", branch})
	}
	// What the files written change from the base's tip, kept to put
	// them back should their merge onto p.From conflict.
	var saved string
	if p.From != "" && len(written) > 0 && len(steps) > 0 && steps[0][0] == "checkout" {
		if saved, err = gitRaw(at, append([]string{"diff", "--binary", "HEAD", "--"}, written...)...); err != nil {
			return 0, "", err
		}
	}
	for i, s := range steps {
		if s[0] == "push" && tip == "" {
			tip, _ = Git(repo, nil, "rev-parse", "refs/heads/"+branch)
		}
		if i == 0 && saved != "" {
			if err := mergeOnto(at, home, s, saved, p.From); err != nil {
				return 0, "", err
			}
			continue
		}
		dir := at
		if s[0] == "push" {
			dir = repo // a remote's relative path reads from the clone, never the worktree
		}
		if _, err := Git(dir, nil, s...); err != nil {
			// Back where it was: the patches in the working tree, unstaged.
			_, _ = Git(at, nil, append([]string{"reset", "-q", "--"}, written...)...)
			_, _ = Git(at, nil, append([]string{"checkout", "-q"}, home...)...)
			if s[0] == "push" {
				// Committed, kept on the branch: a resume pushes it.
				return 0, tip, fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
			}
			return 0, "", err
		}
	}
	if len(steps) > 0 && steps[0][0] == "checkout" { // else never moved
		if _, err := Git(at, nil, append([]string{"checkout", "-q"}, home...)...); err != nil {
			return 0, tip, err
		}
	}
	id, err := f.OpenMergeRequest(branch, base, title, body, draft)
	return id, tip, err
}

// MergedFrom is the commit a role's branch starts from when the commit
// it names, from, is behind the base: base's commit merged into it, git's
// clean merge, committed as the engine's own merges are (#1941).
func MergedFrom(repo, from, merged, base string) (string, error) {
	tree, files, err := worktree.MergeTree(repo, from, merged)
	if err != nil {
		return "", fmt.Errorf("%s merged into %s: %w", Short(merged), Short(from), err)
	}
	if len(files) > 0 {
		return "", fmt.Errorf("%s does not merge into %s: they conflict in %s", Short(merged), Short(from), strings.Join(files, ", "))
	}
	return OwnMergeCommit(repo, tree, from, merged, base, "the tester's Draft")
}

// mergeOnto runs start, the checkout that carries the files written onto
// from, merged. A conflict puts the working tree back by the checkout of
// home, the files written as they were (saved, their diff from base's
// tip), and names the files it conflicts on.
func mergeOnto(repo string, home, start []string, saved, from string) error {
	if _, err := Git(repo, nil, start...); err != nil {
		return err // refused: nothing moved
	}
	files, err := gitcmd.Paths(repo, "diff", "--name-only", "--diff-filter=U")
	if err != nil || len(files) == 0 {
		return err
	}
	unmerged := strings.Join(files, ", ")
	back := [][]string{{"reset", "-q"}, append([]string{"checkout", "-q", "-f"}, home...)}
	for _, s := range back {
		if _, err := Git(repo, nil, s...); err != nil {
			return fmt.Errorf("the code conflicts with %s on %s, and the working tree is not put back: %w", Short(from), unmerged, err)
		}
	}
	if _, err := Git(repo, strings.NewReader(saved), "apply", "--binary", "-"); err != nil {
		return fmt.Errorf("the code conflicts with %s on %s, and its change is not put back in the working tree: %w", Short(from), unmerged, err)
	}
	return fmt.Errorf("the code, written on %s, conflicts with what the base changed since in %s: nothing committed, the working tree as it was", Short(from), unmerged)
}

// slugify keeps a branch name to lowercase letters, digits and dashes.
func slugify(s string) string { return intent.Slug(s) }
