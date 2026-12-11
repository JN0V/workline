// The landing's facts the runner reads too: a commit's short name, the
// tips and ancestry of branches, the person's commits, the line's own
// merge, and the release milestones.
package engine

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/forge"
)

// minor is a milestone's version, its major and minor: the candidate's
// branch and versions are told from it.
type minor struct{ major, minor int }

func (v minor) title() string   { return fmt.Sprintf("v%d.%d", v.major, v.minor) }
func (v minor) branch() string  { return fmt.Sprintf("release/v%d.%d", v.major, v.minor) }
func (v minor) version() string { return fmt.Sprintf("%d.%d.0", v.major, v.minor) }
func (v minor) rc(n int) string { return fmt.Sprintf("%s-rc.%d", v.version(), n) }
func (v minor) less(w minor) bool {
	return v.major < w.major || v.major == w.major && v.minor < w.minor
}

var (
	versionTitle = regexp.MustCompile(`^v?(\d+)\.(\d+)(?:\.0)?$`)
	versionTag   = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$`)
	branchName   = regexp.MustCompile(`^release/v(\d+)\.(\d+)$`)
	releaseAsRC  = regexp.MustCompile(`(?m)^Release-As: \d+\.\d+\.\d+-rc\.(\d+)\s*$`)
)

// minorOf reads a version's major and minor from a regexp's first two
// groups.
func minorOf(m []string) minor {
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	return minor{a, b}
}

// milestoneVersion reads a milestone's title as a version, `v1.4`, `1.4`
// or `v1.4.0`; ok false for a title that names none.
func milestoneVersion(title string) (minor, bool) {
	m := versionTitle.FindStringSubmatch(strings.TrimSpace(title))
	if m == nil {
		return minor{}, false
	}
	return minorOf(m), true
}

// remote is what origin holds of the releases: each version tag and each
// candidate's branch, with its commit.
type remote struct {
	tags     map[string]string
	branches map[string]string
}

// remoteReleases lists origin's version tags and candidates' branches.
func remoteReleases(repo string) (remote, error) {
	r := remote{tags: map[string]string{}, branches: map[string]string{}}
	out, err := Git(repo, nil, "ls-remote", "origin", "refs/tags/v*", "refs/heads/release/v*")
	if err != nil {
		return r, fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
	}
	for _, l := range strings.Split(out, "\n") {
		sha, ref, ok := strings.Cut(l, "\t")
		if !ok {
			continue
		}
		if tag, ok := strings.CutPrefix(ref, "refs/tags/"); ok {
			if name, peeled := strings.CutSuffix(tag, "^{}"); peeled {
				r.tags[name] = sha // the commit an annotated tag names
			} else if _, seen := r.tags[tag]; !seen {
				r.tags[tag] = sha
			}
			continue
		}
		r.branches[strings.TrimPrefix(ref, "refs/heads/")] = sha
	}
	return r, nil
}

// lastRC is the highest `-rc.N` tagged for a version, and its tag; 0
// when none is.
func (r remote) lastRC(v minor) (int, string) {
	n, tag := 0, ""
	for t := range r.tags {
		m := versionTag.FindStringSubmatch(t)
		if m == nil || m[4] == "" || minorOf(m) != v || m[3] != "0" {
			continue
		}
		if k, _ := strconv.Atoi(m[4]); k > n {
			n, tag = k, t
		}
	}
	return n, tag
}

// released is the highest version origin's tags name, prereleases left
// out: a milestone at or below it is out already.
func (r remote) released() minor {
	var top minor
	for t := range r.tags {
		if m := versionTag.FindStringSubmatch(t); m != nil && m[4] == "" && top.less(minorOf(m)) {
			top = minorOf(m)
		}
	}
	return top
}

// highest is the highest version origin's tags, its candidates' branches
// and the open milestones name.
func (r remote) highest(ms []forge.Milestone) minor {
	var top minor
	for t := range r.tags {
		if m := versionTag.FindStringSubmatch(t); m != nil && top.less(minorOf(m)) {
			top = minorOf(m)
		}
	}
	for b := range r.branches {
		if m := branchName.FindStringSubmatch(b); m != nil && top.less(minorOf(m)) {
			top = minorOf(m)
		}
	}
	for _, m := range ms {
		if v, ok := milestoneVersion(m.Title); ok && top.less(v) {
			top = v
		}
	}
	return top
}

// NextMilestone is the milestone a feature goes into (docs/adr/0060-the-person-is-on-the-loop.md, for the
// maintainer, point 2): the open milestone of the lowest version whose
// candidate is not cut yet, past the last version released; none, the
// next minor version past every one
// origin and the milestones name, opened by SetMilestone. Its title, and
// whether it is opened.
func NextMilestone(b forge.Backlog, repo string) (string, bool, error) {
	ms, err := b.Milestones()
	if err != nil {
		return "", false, err
	}
	r, err := remoteReleases(repo)
	if err != nil {
		return "", false, err
	}
	best, title, released := minor{}, "", r.released()
	for _, m := range ms {
		v, ok := milestoneVersion(m.Title)
		if _, cut := r.branches[v.branch()]; !ok || cut || !released.less(v) {
			continue // cut already, or out: an old milestone left open
		}
		if title == "" || v.less(best) {
			best, title = v, m.Title
		}
	}
	if title != "" {
		return title, false, nil
	}
	top := r.highest(ms)
	return minor{top.major, top.minor + 1}.title(), true, nil
}

// featureMilestone puts a feature's issue in the next open milestone,
// opened when there is none (NextMilestone), and says which.
func FeatureMilestone(f forge.Forge, repo string, issue int) (string, error) {
	b, ok := f.(forge.Backlog)
	if !ok {
		return "", errors.New("this forge keeps no milestones")
	}
	title, _, err := NextMilestone(b, repo)
	if err != nil {
		return "", err
	}
	return title, b.SetMilestone(issue, title)
}

// tips are base's and branch's commits, from origin, or from the clone for
// a forge kept there; tip is "" when the branch is gone.
func Tips(repo, base, branch string, local bool) (baseTip, tip string, err error) {
	if local {
		if baseTip, err = Git(repo, nil, "rev-parse", "--verify", "refs/heads/"+base); err != nil {
			return "", "", fmt.Errorf("the base %s is not in this clone", base)
		}
		tip, _ = Git(repo, nil, "rev-parse", "--verify", "-q", "refs/heads/"+branch)
		return baseTip, tip, nil
	}
	ref := func(b string) (string, error) {
		if _, err := Git(repo, nil, "fetch", "-q", "origin", "refs/heads/"+b); err != nil {
			return "", err
		}
		return Git(repo, nil, "rev-parse", "FETCH_HEAD")
	}
	if baseTip, err = ref(base); err != nil {
		return "", "", fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
	}
	if out, err := Git(repo, nil, "ls-remote", "origin", "refs/heads/"+branch); err != nil {
		return "", "", fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
	} else if out == "" {
		return baseTip, "", nil
	}
	if tip, err = ref(branch); err != nil {
		return "", "", fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
	}
	return baseTip, tip, nil
}

// personsCommitPast is personsCommit past each of from; with anyRole, a
// commit any workline role made is not a person's: a branch built on
// another role's, whose old commits that role has since rewritten.
func PersonsCommitPast(repo string, from []string, tip, role string, anyRole bool) string {
	args := []string{"log", "--format=%h%x1f%p%x1f%s%x1f%(trailers:key=" + OwnTrailer + ",valueonly,separator=%x2c)%x1e", tip}
	for _, f := range from {
		args = append(args, "^"+f)
	}
	out, err := Git(repo, nil, args...)
	if err != nil {
		return "its commits could not be read: " + err.Error()
	}
	for _, rec := range strings.Split(out, "\x1e") {
		fields := strings.Split(strings.TrimSpace(rec), "\x1f")
		if len(fields) < 4 {
			continue
		}
		by := MadeBy(fields[3])
		if strings.Contains(fields[1], " ") || by != role && (!anyRole || by == "") {
			return fmt.Sprintf("a person committed to it (%s %q)", fields[0], fields[2])
		}
	}
	return ""
}

func Short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// isAncestor says whether commit a is in b's history.
func IsAncestor(repo, a, b string) bool {
	_, err := Git(repo, nil, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// MergeNormal is the merge policy's level where workline's own routine
// merge requests need no person's yes (role.MergeLevels); at
// MergeEnterprising, the developer's features too, the person's yes moved
// to the milestone's release candidate (docs/adr/0060-the-person-is-on-the-loop.md, candidate.go).
const (
	MergeNormal       = "normal"
	MergeEnterprising = "enterprising"
)

// ownMergeCommit is the engine's merge of base, at baseTip, into branch,
// at tip, with tree, git's clean merge of the two: two parents, the
// branch's head first, signed when the clone signs.
func OwnMergeCommit(repo, tree, tip, baseTip, base, branch string) (string, error) {
	msg := fmt.Sprintf("Merge branch '%s' into %s\n\n%s: developer\n", base, branch, OwnTrailer)
	args := []string{"commit-tree", tree, "-p", tip, "-p", baseTip, "-F", "-"}
	if signed, _ := Git(repo, nil, "config", "--bool", "--get", "commit.gpgsign"); strings.TrimSpace(signed) == "true" {
		args = append(args, "-S")
	}
	return Git(repo, strings.NewReader(msg), args...)
}
