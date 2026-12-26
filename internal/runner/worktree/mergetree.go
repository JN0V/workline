package worktree

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
)

// MergeTree merges base into head as git does, in memory (`git
// merge-tree`, 2.38): the tree, its conflicts' markers left in it, and
// the files in conflict; none when it merges clean.
func MergeTree(repo, head, base string) (tree string, files []string, err error) {
	cmd := exec.Command("git", "-C", repo, "merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", head, base)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.ExitCode() != 1) {
		return "", nil, fmt.Errorf("git merge-tree (2.38 or later): %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	parts := strings.Split(string(out), "\x00")
	tree = strings.TrimSpace(parts[0])
	for _, p := range parts[1:] {
		if p != "" && !slices.Contains(files, p) {
			files = append(files, p)
		}
	}
	if err != nil && len(files) == 0 {
		return "", nil, errors.New("git merge-tree met a conflict it named no file of")
	}
	return tree, files, nil
}

// MergeCommit is the merge of base into head with tree, made apart for
// the proof: the engine makes the one pushed, with its message. It needs
// no identity of the checkout's: a review job's runner has none (#1439).
func MergeCommit(repo, tree, head, base, msg string, env ...string) (string, error) {
	cmd := exec.Command("git", "-C", repo, "commit-tree", tree, "-p", head, "-p", base, "-m", msg)
	cmd.Env = append(append(os.Environ(),
		"GIT_AUTHOR_NAME=workline", "GIT_AUTHOR_EMAIL=workline@localhost",
		"GIT_COMMITTER_NAME=workline", "GIT_COMMITTER_EMAIL=workline@localhost"), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git commit-tree: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// markerLine is a line git's merge opens or closes a conflict with: a
// bare ======= alone is no conflict (a Markdown heading's underline).
var markerLine = regexp.MustCompile(`(?m)^(<<<<<<<|>>>>>>>)( |$)`)

// MarkersLeft are the files of files whose content in tree still holds a
// conflict's marker; one that cannot be read counts.
func MarkersLeft(repo, tree string, files []string) []string {
	var out []string
	for _, f := range files {
		data, err := exec.Command("git", "-C", repo, "show", tree+":"+f).Output()
		if err != nil {
			if _, gone := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", tree+":"+f); gone != nil {
				continue // removed: settled as a deletion
			}
			out = append(out, f)
			continue
		}
		if markerLine.Match(data) {
			out = append(out, f)
		}
	}
	return out
}

// Settled lays patches on start's tree, in an index of its own, and
// writes the tree they leave.
func Settled(repo, start string, patches []intent.Intention) (string, error) {
	tmp, err := os.MkdirTemp("", "workline-merge-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	env := append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
	run := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		var stderr bytes.Buffer
		cmd.Env, cmd.Stdin, cmd.Stderr = env, strings.NewReader(stdin), &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(stderr.String()))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := run("", "read-tree", start+"^{tree}"); err != nil {
		return "", err
	}
	for _, p := range patches {
		if m, ok := p.Value.(map[string]any); ok {
			file, _ := m["file"].(string)
			content, _ := m["content"].(string)
			blob, err := run(content, "hash-object", "-w", "--stdin")
			if err != nil {
				return "", err
			}
			mode := "100644" // its mode kept: an executable test stays one
			if was, _ := run("", "ls-files", "-s", "--", file); strings.HasPrefix(was, "100755 ") {
				mode = "100755"
			}
			if _, err := run("", "update-index", "--add", "--cacheinfo", mode+","+blob+","+file); err != nil {
				return "", err
			}
			continue
		}
		diff, _ := p.Value.(string)
		if _, err := run(intent.NormalizeDiff(diff), "apply", "--cached", "--recount", "--unidiff-zero", "-"); err != nil {
			return "", err
		}
	}
	return run("", "write-tree")
}

// BundleMerge writes the settled tree's objects in the git bundle file, as
// a merge commit on head and base: the clone that applies holds both.
func BundleMerge(file, repo, tree, head, base string) error {
	at, err := MergeCommit(repo, tree, head, base, "workline: the merge carried to the apply")
	if err != nil {
		return err
	}
	const ref = "refs/workline/merge-bundle" // a bundle carries refs only
	if out, err := exec.Command("git", "-C", repo, "update-ref", ref, at).CombinedOutput(); err != nil {
		return fmt.Errorf("git update-ref: %v: %s", err, strings.TrimSpace(string(out)))
	}
	out, err := exec.Command("git", "-C", repo, "bundle", "create", "-q", file, ref, "^"+head, "^"+base).CombinedOutput()
	if _, delErr := gitcmd.Trimmed(repo, "update-ref", "-d", ref); err == nil && delErr != nil {
		return fmt.Errorf("git update-ref -d %s: %w", ref, delErr)
	}
	if err != nil {
		return fmt.Errorf("git bundle create: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
