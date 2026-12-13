package landing

// A developer's request behind its base (docs/adr/0067-a-role-request-behind-main-merges-main-in.md, #1353): the policy
// would merge it, the forge does not. Lazy: acted on only then, never at
// each push to the base. git's merge of the base, in memory, says which:
// in conflict, said on the request, its record the developer's next round
// reads: that round settles the markers. Merging clean, said behind on it,
// its record the same round reads: the developer merges the base in,
// proves it on the tests and pushes it (docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md,
// decision 12). The engine merges nothing in. On the local forge, which
// holds no branch behind, a request the base changed none of the files of
// merges as it is. One its line blocks is said behind, never merged into
// (saysBehind, #2697).

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/worktree"
)

// upToDate acts on mr, at tip, behind baseTip: in conflict, said on it,
// for the developer's merge round; merging clean, said behind on it, for
// the developer's round too, when clean is asked — the forge holding it,
// not only its merge to come — or, on the local forge, when the base
// changed one of its files (localBehind). acted: the request is not to
// be merged now. due says why its merge is due, as the refused merge's
// comment says it.
func upToDate(f forge.Forge, o FollowOptions, local bool, mr forge.MergeRequest, baseTip, tip string, say func(rule, level, msg string), clean bool, due string) (bool, error) {
	if !mr.Here || !strings.HasPrefix(mr.Branch, devmark.Branch) || runner.IsAncestor(o.Repo, baseTip, tip) {
		return false, nil
	}
	_, files, err := worktree.MergeTree(o.Repo, tip, baseTip)
	if err != nil {
		say("merge-unread", "warn", fmt.Sprintf("whether it merges with %s could not be read: %v", o.Base, err))
		return false, nil
	}
	if len(files) > 0 {
		return true, sayConflict(f, o, mr, baseTip, tip, files, say, due)
	}
	why := "the forge holds it behind"
	if local {
		// No forge's checks run on a push here, and no rule holds a branch
		// behind: a merge as it is would land a tree no test ran on (#1370).
		// When the base changed none of its files since they parted, it
		// merges as it is.
		both, err := changedByBoth(o.Repo, tip, baseTip)
		if err != nil {
			say("merge-unread", "warn", fmt.Sprintf("which files %s changed since its branch left it could not be read: %v; merged as it is", o.Base, err))
			return false, nil
		}
		if len(both) == 0 {
			return false, nil
		}
		why = fmt.Sprintf("%s changed `%s` since its branch left it", o.Base, strings.Join(both, "`, `"))
	} else if !clean {
		return false, nil
	}
	return true, sayBehind(f, o, mr, baseTip, tip, why, say, due)
}

// behindBase is a developer's request behind its base, merging clean:
// said on it as its merge refused, its record the developer's round reads
// (decision 12). Why: what holds it behind.
type behindBase struct {
	Base, BaseTip, Why, Lacks string
	// Failed: the developer's round could not bring it up to date at this
	// head: a person's.
	Failed bool
}

func (b *behindBase) Error() string {
	return fmt.Sprintf("its branch lacks %s of %s, at %s, and %s", b.Lacks, b.Base, runner.Short(b.BaseTip), b.Why)
}

// sayBehind says a request behind its base, merging clean, in the refused
// merge's one comment, its record the developer's next round reads; once
// that round failed at tip, a person's.
func sayBehind(f forge.Forge, o FollowOptions, mr forge.MergeRequest, baseTip, tip, why string, say func(rule, level, msg string), due string) error {
	failed, err := devmark.ConflictFailed(f, mr, tip)
	if err != nil {
		return err
	}
	b := &behindBase{Base: o.Base, BaseTip: baseTip, Why: why, Lacks: lacking(o.Repo, tip, baseTip), Failed: failed}
	sayRefused(f, mr, tip, due, b, say)
	next := "the developer's next round merges " + o.Base + " in, proves it on the tests and pushes it"
	if failed {
		next = "the developer's round could not bring it up to date at this head: a person does"
	}
	say("merge-behind", "info", fmt.Sprintf("behind %s, it merges clean, and %s: not merged; %s", o.Base, why, next))
	return nil
}

// lacking is how many commits of baseTip tip lacks, said: "1 commit",
// "3 commits"; "commits" when git does not say.
func lacking(repo, tip, baseTip string) string {
	out, err := runner.Git(repo, nil, "rev-list", "--count", tip+".."+baseTip)
	if err != nil {
		return "commits"
	}
	if n := strings.TrimSpace(out); n != "1" {
		return n + " commits"
	}
	return "1 commit"
}

// sayConflict says a request in conflict with its base, in the refused
// merge's one comment (#1354), its record the developer's merge round
// reads; once that round failed at tip, a person's.
func sayConflict(f forge.Forge, o FollowOptions, mr forge.MergeRequest, baseTip, tip string, files []string, say func(rule, level, msg string), due string) error {
	failed, err := devmark.ConflictFailed(f, mr, tip)
	if err != nil {
		return err
	}
	c := &forge.Conflict{Base: o.Base, Files: files, Commit: baseTip, Failed: failed}
	sayRefused(f, mr, tip, due, c, say)
	next := "the developer's next round merges " + o.Base + " in and settles it"
	if failed {
		next = "the developer's round failed at this head: a person settles it"
	}
	say("merge-conflict", "warn", fmt.Sprintf("it conflicts with %s in %s: not merged; %s", o.Base, strings.Join(files, ", "), next))
	return nil
}

// saysBehind is a developer's request whose verdict blocks, its head
// behind its base (docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md,
// decision 12): keeping its branch current is its developer's, so the
// engine merges nothing into it, whatever blocks it (#2697). In conflict,
// said as a refused merge is, for the developer's merge round: acted.
// Merging clean, said on it once, edited as the base moves: said is the
// sentence for the run's finding; "" when its head holds the base.
func saysBehind(f forge.Forge, o FollowOptions, mr forge.MergeRequest, baseTip, tip string, say func(rule, level, msg string), due string) (said string, acted bool, err error) {
	if !mr.Here || !strings.HasPrefix(mr.Branch, devmark.Branch) || runner.IsAncestor(o.Repo, baseTip, tip) {
		return "", false, nil
	}
	_, files, err := worktree.MergeTree(o.Repo, tip, baseTip)
	if err != nil {
		say("merge-unread", "warn", fmt.Sprintf("whether it merges with %s could not be read: %v", o.Base, err))
		return "", false, nil
	}
	if len(files) > 0 {
		return "", true, sayConflict(f, o, mr, baseTip, tip, files, say, due)
	}
	n := lacking(o.Repo, tip, baseTip)
	body := fmt.Sprintf("**Behind %[1]s, not brought up to date**: its line blocks its head %[2]s, and its branch lacks %[3]s of %[1]s, at %[4]s. "+
		"The engine merges nothing into it: keeping the branch current is its author's "+
		"([ADR-0078, decision 12](https://github.com/JN0V/workline/blob/main/docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation)). "+
		"A new head is weighed again, as any head.", o.Base, runner.Short(tip), n, runner.Short(baseTip))
	if err := f.Sticky(forge.Target{Kind: "merge-request", ID: mr.ID}, body, forge.Marker("merge-waits=behind"), true); err != nil {
		say("refusal-unsaid", "warn", "that it is behind "+o.Base+" could not be said on it: "+forge.Said(err))
	}
	return fmt.Sprintf("its branch lacks %s of %s, at %s: not merged in, keeping it current is its developer's", n, o.Base, runner.Short(baseTip)), false, nil
}

// changedByBoth are the files both tip and baseTip changed since they
// parted, sorted.
func changedByBoth(repo, tip, baseTip string) ([]string, error) {
	from, err := runner.Git(repo, nil, "merge-base", tip, baseTip)
	if err != nil {
		return nil, err
	}
	names := func(to string) ([]string, error) {
		out, err := runner.Git(repo, nil, "diff", "--name-only", "--no-renames", from, to)
		return strings.Fields(out), err
	}
	ours, err := names(tip)
	if err != nil {
		return nil, err
	}
	theirs, err := names(baseTip)
	if err != nil {
		return nil, err
	}
	var both []string
	for _, p := range ours {
		if slices.Contains(theirs, p) {
			both = append(both, p)
		}
	}
	return both, nil
}
