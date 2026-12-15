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

	"github.com/JN0V/workline/internal/base/gitcmd"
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
// be merged now; failed: said behind, its developer's round failed at
// tip, a person's (ownQueue passes it over). due says why its merge is
// due, as the refused merge's comment says it.
func upToDate(f forge.Forge, o FollowOptions, local bool, mr forge.MergeRequest, baseTip, tip string, say func(rule, level, msg string), clean bool, due string) (acted, failed bool, err error) {
	if !mr.Here || !strings.HasPrefix(mr.Branch, devmark.Branch) || runner.IsAncestor(o.Repo, baseTip, tip) {
		return false, false, nil
	}
	_, files, err := worktree.MergeTree(o.Repo, tip, baseTip)
	if err != nil {
		say("merge-unread", "warn", fmt.Sprintf("whether it merges with %s could not be read: %v", o.Base, err))
		return false, false, nil
	}
	if len(files) > 0 {
		return true, false, sayConflict(f, o, mr, baseTip, tip, files, say, due)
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
			return false, false, nil
		}
		if len(both) == 0 {
			return false, false, nil
		}
		why = fmt.Sprintf("%s changed `%s` since its branch left it", o.Base, strings.Join(both, "`, `"))
	} else if !clean {
		return false, false, nil
	}
	failed, err = sayBehind(f, o, mr, baseTip, tip, why, say, due)
	return true, failed, err
}

// behindBase is a developer's request behind its base, merging clean:
// said on it as its merge refused, its record the developer's round reads
// (decision 12). Why: what holds it behind.
type behindBase struct {
	Base, BaseTip, Why, Lacks string
	// Failed: the developer's round could not bring it up to date at this
	// head: a person's.
	Failed bool
	// Held: its line blocks a head that is its developer's merge of the
	// base already: said only, no record for a round (#2697).
	Held bool
}

func (b *behindBase) Error() string {
	return fmt.Sprintf("its branch lacks %s of %s, at %s, and %s", b.Lacks, b.Base, runner.Short(b.BaseTip), b.Why)
}

// sayBehind says a request behind its base, merging clean, in the refused
// merge's one comment, its record the developer's next round reads; once
// that round failed at tip, a person's: failed.
func sayBehind(f forge.Forge, o FollowOptions, mr forge.MergeRequest, baseTip, tip, why string, say func(rule, level, msg string), due string) (bool, error) {
	failed, err := devmark.ConflictFailed(f, mr, tip)
	if err != nil {
		return false, err
	}
	b := &behindBase{Base: o.Base, BaseTip: baseTip, Why: why, Lacks: lacking(o.Repo, tip, baseTip), Failed: failed}
	sayRefused(f, mr, tip, due, b, say)
	next := "the developer's next round merges " + o.Base + " in, proves it on the tests and pushes it"
	if failed {
		next = "the developer's round could not bring it up to date at this head: a person does"
	}
	say("merge-refused", "info", fmt.Sprintf("behind %s, it merges clean, and %s: not merged; %s", o.Base, why, next))
	return failed, nil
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
// Merging clean, said behind the same way, its record for the developer's
// round, which merges the base in: a red the base fixes goes. Once only:
// a head that is that merge already, still blocked, is said behind with
// no record, not merged into again as the base moves (#2697's eleven
// merges). said is the sentence for the run's finding; "" when its head
// holds the base.
func saysBehind(f forge.Forge, o FollowOptions, mr forge.MergeRequest, baseTip, tip string, say func(rule, level, msg string), due string) (said string, acted bool, err error) {
	if !mr.Here || !strings.HasPrefix(mr.Branch, devmark.Branch) {
		return "", false, nil
	}
	if runner.IsAncestor(o.Repo, baseTip, tip) {
		return "", false, nil // said up to date by weigh (sayCurrent)
	}
	_, files, err := worktree.MergeTree(o.Repo, tip, baseTip)
	if err != nil {
		say("merge-unread", "warn", fmt.Sprintf("whether it merges with %s could not be read: %v", o.Base, err))
		return "", false, nil
	}
	if len(files) > 0 {
		return "", true, sayConflict(f, o, mr, baseTip, tip, files, say, due)
	}
	failed, err := devmark.ConflictFailed(f, mr, tip)
	if err != nil {
		return "", false, err
	}
	n := lacking(o.Repo, tip, baseTip)
	again := ownBaseMerge(o.Repo, tip, baseTip)
	sayRefused(f, mr, tip, due, &behindBase{Base: o.Base, BaseTip: baseTip, Why: "its line blocks it", Lacks: n, Held: again, Failed: failed}, say)
	next := "the developer's next round merges it in, proves it on the tests and pushes it"
	switch {
	case failed:
		next = "the developer's round could not bring it up to date at this head: a person does"
	case again:
		next = "its head is the developer's merge of " + o.Base + " already, still blocked: not merged in again"
	}
	return fmt.Sprintf("its branch lacks %s of %s, at %s: %s", n, o.Base, runner.Short(baseTip), next), false, nil
}

// ownBaseMerge says whether tip is its developer's merge of the base into
// its branch: two parents, the second baseTip, the base as fetched, or in
// its history — never a clone's own branch of it, maybe stale —, and the
// developer's trailer; its tree whatever the round pushed, git's clean
// merge, its red fixed or its conflict settled (mergePost). A trailer
// anyone can write is enough here: it only keeps base from being merged
// in again, said; it lets nothing merge. Or workline's own merge of them
// (OwnCommit).
func ownBaseMerge(repo, tip, baseTip string) bool {
	out, err := runner.Git(repo, nil, "log", "-1", "--format=%P%x1f%(trailers:key="+runner.OwnTrailer+",valueonly,separator=%x2c)", tip)
	if err != nil {
		return false
	}
	parents, roles, _ := strings.Cut(out, "\x1f")
	p := strings.Fields(parents)
	if len(p) != 2 || baseTip == "" || !runner.IsAncestor(repo, p[1], baseTip) {
		return false
	}
	for _, r := range strings.Split(roles, ",") {
		if strings.EqualFold(strings.TrimSpace(r), "developer") {
			return true
		}
	}
	return OwnCommit(repo, tip, baseTip) != ""
}

// changedByBoth are the files both tip and baseTip changed since they
// parted, sorted.
func changedByBoth(repo, tip, baseTip string) ([]string, error) {
	from, err := runner.Git(repo, nil, "merge-base", tip, baseTip)
	if err != nil {
		return nil, err
	}
	names := func(to string) ([]string, error) {
		return gitcmd.Paths(repo, "diff", "--name-only", "--no-renames", from, to)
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
