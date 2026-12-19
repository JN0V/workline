package landing

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner"
)

// Follow, with gardening, run when gardening runs, tends the roles' merge
// requests, one a task (docs/adr/0006-gardening-opens-one-merge-request-per-task.md): each base moved under is rebuilt on
// base's new tip, by redoing the branch's change there, and force-pushed —
// the merge request stays the same —, or closed, one comment saying why,
// when nothing of it is left to merge — base holds its change already,
// base changed the lines it changed, or it only records when docs were
// read. A branch already on base's tip is left as it is; one a person
// committed to is left to them, and named only when it no longer merges
// (docs/adr/0034-the-release-fix-follows-its-base.md, amended).
//
// A person's merge request is never written to: its conflicts with base,
// a doc's `checked` among them, are its author's (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md, which removed
// docs/adr/0041-workline-settles-its-own-lines-when-the-base-moves.md's merges).
//
// With Merge, the project's merge policy, it turns the forge's auto-merge
// on for each merge request a person accepted, its head's verdict passed:
// each merges once its own head is green, none brought up to date first
// (docs/adr/0042-the-engine-merges-by-the-projects-policy.md, docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md; merge.go). Verdict, a head's verdict the line wrote, is kept
// first, in hand for this run and, where the forge keeps it, for the next.
// The local forge has no auto-merge: its merge is made here, of the head
// weighed, and settled in the same run (#1322).
func Follow(o FollowOptions) *runner.Result {
	repo, forgeSpec, base, gardening := o.Repo, o.Forge, o.Base, o.Gardening
	res := &runner.Result{Status: verdict.Pass, Applied: []string{}, Refused: []string{}}
	fail := func(err error) *runner.Result {
		res.Status = verdict.Block
		if errors.Is(err, forge.ErrUnreachable) {
			res.Status = verdict.BlockedExternal
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "follow-failed", Message: err.Error()})
		return res
	}
	f, err := forge.Open(forgeSpec, repo)
	if err != nil {
		return fail(err)
	}
	if f == nil {
		return fail(errors.New("follow needs a forge: " + forge.Missing))
	}
	if o.Group != "" {
		return queueGroup(f, o, res)
	}
	if base == "" {
		if base, err = runner.Git(repo, nil, "symbolic-ref", "-q", "--short", "HEAD"); err != nil {
			return fail(errors.New("on no branch: give the branch the merge requests go into with --base"))
		}
	}
	local := forge.KeepsBranches(f)
	hand := map[string]kept{}
	m, merges := f.(forge.Merger)
	switch {
	case o.Verdict != "" && o.Merge != "" && merges:
		finding, err := keepVerdict(m, o.Verdict, hand)
		if err != nil {
			return fail(err)
		}
		res.Findings = append(res.Findings, finding)
	case o.Verdict != "" && o.Merge != "":
		res.Findings = append(res.Findings, verdict.Finding{Rule: "verdict-not-kept", Level: "warn",
			Message: "this forge has no auto-merge workline can turn on: the line's verdict is not kept"})
	case o.Verdict != "":
		res.Findings = append(res.Findings, verdict.Finding{Rule: "verdict-not-kept",
			Message: "the project sets no merge policy (`merge:`): the line's verdict is not kept"})
	}
	if o.VerdictOnly {
		res.Summary = "the line's verdict kept, nothing else followed"
		return res
	}
	open, err := f.OpenMergeRequests("workline/")
	if err != nil {
		return fail(err)
	}
	n, rebuilt, closed, later, draftsRebuilt := 0, 0, 0, 0, 0
	mrs := &openRequests{f: f} // listed once, at the first word on one
	// say keeps gardening's word on the merge request from branch in its
	// state comment; with create false, only where it said one before.
	// A word due and not written is a warning, the run going on.
	say := func(branch, why string, create bool) {
		if err := gardeningSaid(f, mrs, branch, base, why, create); err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "not-said", Level: "warn", Where: branch,
				Message: "its merge request's state comment could not be written: " + err.Error()})
		}
	}
	for _, branch := range oldestDraftsFirst(repo, base, open, local) {
		role, _, ok := strings.Cut(strings.TrimPrefix(branch, "workline/"), "/")
		if !ok || !gardening {
			continue
		}
		n++
		// A tester's draft is rebuilt a few a run: each push starts the
		// project's full checks, and all at once they keep a merge a person
		// accepted waiting for a runner (#1723). The others wait for a later run.
		mayPush := role != "tester" || draftsRebuilt < maxDraftRebuilds
		finding, err := followMay(repo, base, branch, role, local, mayPush)
		if err != nil {
			return fail(err)
		}
		switch finding.Rule {
		case "":
			continue
		case "on-tip", "merges":
			// Left without a word in the run; a word gardening left on
			// its merge request before no longer holds: taken back.
			say(branch, finding.Message, false)
			continue
		case "no-longer-applies":
			res.Status = verdict.Human
		case "rebuilt":
			say(branch, onTip(base), false)
			rebuilt++
			if role == "tester" {
				draftsRebuilt++
			}
		case "due-later":
			later++
			continue
		case "not-rebuilt", "conflict-unread":
			say(branch, finding.Message, true)
		case "closed":
			// The forge's own close, its comment saying why; the branch
			// is deleted with it, when the line made it, and the next run of the task proposes again from main.
			if err := f.CloseMergeRequest(branch, "Closed by workline's "+role+": "+finding.Message+".", forge.Marker("closed")); err != nil {
				return fail(err)
			}
			closed++
		}
		res.Findings = append(res.Findings, finding)
	}
	if gardening {
		res.Summary = fmt.Sprintf("%d merge requests of the roles open, %d rebuilt on %s, %d closed", n, rebuilt, base, closed)
		if later > 0 {
			res.Summary += fmt.Sprintf(", %d tester drafts due for their rebuild later (at most %d a run, so their checks leave the runners to a merge)", later, maxDraftRebuilds)
		}
	} else {
		res.Summary = "the roles' merge requests left to gardening"
	}
	if s, ok := f.(forge.Settler); ok {
		res.Summary += "; " + settleMerges(s, res) // done.go
	}
	res.Summary += "; " + settleDone(f, open, o.States, res) // done.go
	o.Base = base
	if local && o.Merge == runner.MergeEnterprising {
		// No release candidate is cut here for a person to try: a feature
		// would merge with nobody's yes at all, but where `alone` lists it.
		res.Findings = append(res.Findings, verdict.Finding{Rule: "candidate-unsupported", Level: "warn",
			Message: "at `enterprising`, the local forge cuts no release candidate for a person to try: features and tasks merge with no person's yes only where `merge.alone` lists them"})
		o.Merge = runner.MergeNormal
	}
	if o.Merge == runner.MergeEnterprising {
		// The milestones' release candidates first: a refusal's demotion
		// is read by the merge policy below (candidate.go, docs/adr/0060-the-person-is-on-the-loop.md).
		sum, err := candidates(f, o, local, res)
		if err != nil {
			return fail(err)
		}
		res.Summary += "; " + sum
	}
	if o.Merge != "" {
		before := len(res.Findings)
		sum, err := mergePolicy(f, o, local, res, hand)
		if err != nil {
			return fail(err)
		}
		res.Summary += "; " + sum
		// Merged here, by the policy: what a forge does on its merge is
		// done in this run, its issues closed, their states taken off.
		s, ok := f.(forge.Settler)
		if ok && local && slices.ContainsFunc(res.Findings[before:], func(x verdict.Finding) bool { return x.Rule == "merged-at-once" }) {
			still, err := f.OpenMergeRequests("workline/")
			if err != nil {
				return fail(err)
			}
			res.Summary += "; then " + settleMerges(s, res) + "; " + settleDone(f, still, o.States, res)
		}
	}
	return res
}

// gardeningSaid says in the state comment of the merge request from
// branch, edited in place, what gardening did with it when base last
// moved: why it left it as it is, where a person waiting for it looks,
// never in a job's log alone; with create false, only where it said so
// before, so that word stays true once the branch is rebuilt or merges
// again. A merge request from a fork under the same branch name is not
// the role's. With create false and the merge requests unlisted, no
// word is known to be there: nothing is said, the next run tries again.
func gardeningSaid(f forge.Forge, mrs *openRequests, branch, base, why string, create bool) error {
	all, err := mrs.list()
	if err != nil {
		if !create {
			return nil
		}
		return err
	}
	i := slices.IndexFunc(all, func(m forge.MergeRequest) bool { return m.Here && m.Branch == branch })
	if i < 0 {
		return nil
	}
	body := fmt.Sprintf("**workline's gardening**, when %s last moved: %s.", base, why)
	return f.Sticky(forge.Target{Kind: "merge-request", ID: all[i].ID}, record.Inert(body), forge.Marker("sticky=line/state"), create)
}

// openRequests are the forge's open merge requests, listed at first need
// and at most once a run: a listing refused is not asked again for each
// branch, its error kept for each word that needs it.
type openRequests struct {
	f    forge.Forge
	read bool
	all  []forge.MergeRequest
	err  error
}

func (o *openRequests) list() ([]forge.MergeRequest, error) {
	if !o.read {
		o.all, o.err = o.f.ListMergeRequests()
		o.read = true
	}
	return o.all, o.err
}

// onTip is gardening's word on a merge request on base's tip, rebuilt
// there or brought there by its author: the same either way, so the next
// run, finding it there, edits nothing (it still reads the merge
// request's comments to see that).
func onTip(base string) string { return fmt.Sprintf("it is on %s's tip now", base) }

// maxDraftRebuilds is how many tester drafts one gardening run rebuilds.
const maxDraftRebuilds = 5

// oldestDraftsFirst orders the branches so the tester drafts come by the age
// of their tip, the oldest first: the few a run rebuilds are those left
// longest, and a rebuilt one (a new commit) goes to the back, so every draft
// gets its turn. The others keep the forge's order, ahead of the drafts.
func oldestDraftsFirst(repo, base string, open []string, local bool) []string {
	isDraft := func(b string) bool { return strings.HasPrefix(b, "workline/tester/") }
	age := map[string]int64{}
	for _, b := range open {
		if !isDraft(b) {
			continue
		}
		_, tip, err := runner.Tips(repo, base, b, local)
		if err != nil || tip == "" {
			continue
		}
		if out, err := runner.Git(repo, nil, "log", "-1", "--format=%ct", tip); err == nil {
			age[b], _ = strconv.ParseInt(strings.TrimSpace(out), 10, 64)
		}
	}
	sorted := slices.Clone(open)
	slices.SortStableFunc(sorted, func(a, b string) int {
		switch {
		case isDraft(a) != isDraft(b):
			if isDraft(a) {
				return 1
			}
			return -1
		case isDraft(a):
			return cmp.Compare(age[a], age[b])
		}
		return 0
	})
	return sorted
}

// followMay rebuilds one role's branch on base's tip, and says what it did;
// `on-tip` when the branch is on base's tip already, `merges` for one a
// person committed to that still merges: neither is a finding of the run.
// A branch with nothing left to merge is said `closed`, for Follow to
// close. It pushes the rebuilt branch only with mayPush: else it says
// `due-later`, the branch left as it is.
func followMay(repo, base, branch, role string, local, mayPush bool) (verdict.Finding, error) {
	baseTip, tip, err := runner.Tips(repo, base, branch, local)
	if err != nil || tip == "" {
		return verdict.Finding{}, err
	}
	if _, err := runner.Git(repo, nil, "merge-base", "--is-ancestor", baseTip, tip); err == nil {
		return verdict.Finding{Rule: "on-tip", Where: branch, Message: onTip(base)}, nil
	}
	// The forge lists the branches, not where they go: a branch that did not
	// leave from base's history goes elsewhere, a maintenance branch, and is
	// never put on base.
	if first, _ := runner.Git(repo, nil, "rev-list", "--reverse", "--grep=^"+runner.OwnTrailer+": "+regexp.QuoteMeta(role)+"$", baseTip+".."+tip); first != "" {
		first, _, _ = strings.Cut(first, "\n")
		if _, err := runner.Git(repo, nil, "merge-base", "--is-ancestor", first+"^", baseTip); err != nil {
			return verdict.Finding{Rule: "not-rebuilt", Level: "warn", Where: branch,
				Message: fmt.Sprintf("it did not leave from %s, so its merge request goes into another branch: not rebuilt on %s", base, base)}, nil
		}
	}
	who, err := personsCommit(repo, baseTip, tip, role)
	if err != nil {
		// A read that failed is no person's commit: said, never skipped.
		return verdict.Finding{Rule: "not-rebuilt", Level: "warn", Where: branch,
			Message: fmt.Sprintf("its commits could not be read: %v: neither rebuilt nor closed", err)}, nil
	}
	if who != "" {
		// Theirs now: said only when it no longer merges, as the forge
		// shows it — git's own merge, in memory — or when that could not
		// be told, never as a conflict it may not be.
		clash, err := conflicts(repo, baseTip, tip)
		switch {
		case err != nil:
			return verdict.Finding{Rule: "conflict-unread", Level: "warn", Where: branch,
				Message: fmt.Sprintf("%s: left to them, neither rebuilt nor closed; whether it is in conflict with %s could not be told: %v", who, base, err)}, nil
		case clash:
			return verdict.Finding{Rule: "not-rebuilt", Level: "warn", Where: branch,
				Message: fmt.Sprintf("in conflict with %s, and %s: left to them, to rebase or close", base, who)}, nil
		}
		return verdict.Finding{Rule: "merges", Where: branch,
			Message: fmt.Sprintf("%s, and it merges with %s: left to them", who, base)}, nil
	}
	tree, clashes, err := redo(repo, baseTip, tip)
	if err != nil {
		return verdict.Finding{}, err
	}
	if len(clashes) > 0 {
		return verdict.Finding{Rule: "closed", Where: branch,
			Message: fmt.Sprintf("%s changed the same lines of %s since, so its change no longer applies; the next gardening judges the docs again on %s and proposes what is still needed", base, strings.Join(clashes, ", "), base)}, nil
	}
	same, _ := runner.Git(repo, nil, "rev-parse", baseTip+"^{tree}")
	if tree == same {
		return verdict.Finding{Rule: "closed", Where: branch,
			Message: fmt.Sprintf("%s holds its change already: nothing is left to merge", base)}, nil
	}
	// A record only: closed once base changed the docs it records —
	// read again or vouched for there, it says nothing more. Base
	// moving elsewhere leaves it true: rebuilt, so its docs are not
	// judged again, an agent asked for the same record (#303).
	docs, err := recordOnly(repo, baseTip, tree)
	if err != nil {
		return verdict.Finding{}, err
	}
	if len(docs) > 0 {
		from, err := runner.Git(repo, nil, "merge-base", baseTip, tip)
		if err != nil {
			return verdict.Finding{}, err
		}
		moved, err := gitcmd.Paths(repo, append([]string{"diff", "--name-only", from, baseTip, "--"}, docs...)...)
		if err != nil {
			return verdict.Finding{}, err
		}
		if len(moved) > 0 {
			return verdict.Finding{Rule: "closed", Where: branch,
				Message: fmt.Sprintf("it only records when docs were read (`judged`), and %s changed %s since; the next gardening judges again those still due", base, strings.Join(moved, ", "))}, nil
		}
	}
	if !mayPush {
		return verdict.Finding{Rule: "due-later", Where: branch}, nil
	}
	commit, err := recommit(repo, tip, tree, baseTip)
	if err != nil {
		return verdict.Finding{}, err
	}
	move := []string{"push", "-q", "--force-with-lease=refs/heads/" + branch + ":" + tip, "origin", commit + ":refs/heads/" + branch}
	if local {
		move = []string{"update-ref", "refs/heads/" + branch, commit, tip}
	}
	if _, err := runner.Git(repo, nil, move...); err != nil {
		if local {
			return verdict.Finding{}, err
		}
		return verdict.Finding{}, fmt.Errorf("%w: %v", forge.ErrUnreachable, err)
	}
	return verdict.Finding{Rule: "rebuilt", Where: branch,
		Message: fmt.Sprintf("rebuilt on %s (%s): the same change, its merge request kept", base, runner.Short(baseTip))}, nil
}

// conflicts says whether merging tip into baseTip meets a conflict, as the
// forge shows it: git's own merge, in memory (git merge-tree, 2.38). A
// variable, for a test to make git fail.
var conflicts = func(repo, baseTip, tip string) (bool, error) {
	out, err := exec.Command("git", "-C", repo, "merge-tree", "--write-tree", "--no-messages", baseTip, tip).CombinedOutput()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		return true, nil
	}
	return false, fmt.Errorf("git merge-tree: %v: %s", err, strings.TrimSpace(string(out)))
}

// recordKey is a header line recording when a doc was read, and by whom:
// never what the doc says (docs/adr/0013-what-was-judged-is-not-asked-again.md).
var recordKey = regexp.MustCompile(`^(judged|judged-in-parts|verified):`)

// recordOnly gives the docs, when going from baseTip to tree changes
// nothing but the header lines recording when they were read — what
// merging a merge request holding only `judged` would bring; none when it
// changes anything else.
func recordOnly(repo, baseTip, tree string) ([]string, error) {
	changes, err := runner.Git(repo, nil, "diff", "--name-status", "--no-renames", "-z", baseTip, tree)
	if err != nil {
		return nil, err
	}
	var docs []string
	parts := strings.Split(strings.TrimSuffix(changes, "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		if parts[i] != "M" {
			return nil, nil
		}
		was, _ := blob(repo, baseTip, parts[i+1])
		now, _ := blob(repo, tree, parts[i+1])
		if unrecorded(was) != unrecorded(now) {
			return nil, nil
		}
		docs = append(docs, parts[i+1])
	}
	return docs, nil
}

// unrecorded is a doc without the lines of its header that record when it
// was read: a front matter between `---` lines, or a header between
// `<!-- workline` and `-->` where a front matter would show.
func unrecorded(doc string) string { return unheaded(doc, recordKey.MatchString) }

// unworked is a doc without the lines of its header workline writes
// (workKeys, docs/adr/0041-workline-settles-its-own-lines-when-the-base-moves.md): those recording when it was read, and `checked`.
func unworked(doc string) string {
	return unheaded(doc, func(line string) bool {
		k := frontKey.FindStringSubmatch(line)
		return k != nil && workKeys[k[1]]
	})
}

// unheaded is a doc without the lines of its header drop names, the header
// read as unrecorded says; a doc with no header, or one never closed, as
// it is.
func unheaded(doc string, drop func(line string) bool) string {
	lines := strings.Split(doc, "\n")
	end := ""
	switch {
	case len(lines) > 0 && lines[0] == "---":
		end = "---"
	case len(lines) > 0 && strings.TrimSpace(lines[0]) == "<!-- workline":
		end = "-->"
	default:
		return doc
	}
	out := []string{lines[0]}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == end {
			return strings.Join(append(out, lines[i:]...), "\n")
		}
		if !drop(lines[i]) {
			out = append(out, lines[i])
		}
	}
	return doc
}

// personsCommit names the first commit of the branch, past base, the role
// did not make: one without its trailer, or a merge. "" when all are its.
func personsCommit(repo, baseTip, tip, role string) (string, error) {
	return runner.PersonsCommitPast(repo, []string{baseTip}, tip, role, false)
}

// redo puts the branch's change, since it left base, on base's tip, file by
// file, and returns the tree: a doc's front matter merged key by key, main's
// value kept where both changed one, so a `checked` moved on main beside a
// `judged` the branch wrote is no conflict; the rest merged as git does.
// clashes are the files where the change no longer applies.
func redo(repo, baseTip, tip string) (tree string, clashes []string, err error) {
	from, err := runner.Git(repo, nil, "merge-base", baseTip, tip)
	if err != nil {
		return "", nil, err
	}
	changes, err := runner.Git(repo, nil, "diff", "--name-status", "--no-renames", "-z", from, tip)
	if err != nil {
		return "", nil, err
	}
	tmp, err := os.MkdirTemp("", "workline-follow-")
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	index := filepath.Join(tmp, "index")
	idx := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := idx("read-tree", baseTip); err != nil {
		return "", nil, err
	}
	parts := strings.Split(strings.TrimSuffix(changes, "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		status, path := parts[i], parts[i+1]
		old, hadOld := blob(repo, from, path)
		ours, hasOurs := blob(repo, baseTip, path)
		theirs, hasTheirs := blob(repo, tip, path)
		switch {
		case status == "D":
			if hasOurs && ours != old {
				clashes = append(clashes, path)
				continue
			}
			if _, err := idx("update-index", "--force-remove", "--", path); err != nil {
				return "", nil, err
			}
			continue
		case !hadOld && hasOurs && ours != theirs, // added on both sides, differently
			hadOld && !hasOurs: // changed on the branch, gone from base
			clashes = append(clashes, path)
			continue
		}
		merged, ok := theirs, true
		if hasOurs && hadOld {
			merged, ok = mergeDoc(tmp, old, ours, theirs)
		}
		if !ok || !hasTheirs {
			clashes = append(clashes, path)
			continue
		}
		id, err := runner.Git(repo, strings.NewReader(merged), "hash-object", "-w", "--stdin")
		if err != nil {
			return "", nil, err
		}
		mode, _ := runner.Git(repo, nil, "ls-tree", "--format=%(objectmode)", tip, "--", path)
		if mode == "" {
			mode = "100644"
		}
		if _, err := idx("update-index", "--add", "--cacheinfo", mode+","+id+","+path); err != nil {
			return "", nil, err
		}
	}
	if len(clashes) > 0 {
		return "", clashes, nil
	}
	tree, err = idx("write-tree")
	return tree, nil, err
}

// blob is a file's content at a commit, and whether it is there.
func blob(repo, commit, path string) (string, bool) {
	out, err := exec.Command("git", "-C", repo, "cat-file", "blob", commit+":"+path).Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

// frontKey is a front matter line that sets a key on one line.
var frontKey = regexp.MustCompile(`^([A-Za-z0-9_-]+):`)

// mergeDoc merges a file's three versions — old, where the branch left
// base; ours, base's tip; theirs, the branch's — and says whether it could.
// A doc's front matter is merged key by key, each key set on its own line;
// the body, and a file with no such front matter, as `git merge-file`.
func mergeDoc(tmp, old, ours, theirs string) (string, bool) {
	o, u, t := front(old), front(ours), front(theirs)
	if !o.ok || !u.ok || !t.ok || !o.same(u) || !o.same(t) {
		return mergeFile(tmp, old, ours, theirs)
	}
	head, ok, _ := mergeFront(o.head, u.head, t.head, nil)
	if !ok {
		return mergeFile(tmp, old, ours, theirs)
	}
	body, ok := mergeFile(tmp, o.body, u.body, t.body)
	if !ok {
		return "", false
	}
	return u.open + head + u.close + body, true
}

// header is a doc's header, split: its first line and its last, the lines
// between, and the body after it.
type header struct {
	open, close string
	head        []string
	body        string
	ok          bool // false when the doc has none
}

// same says whether two headers open and close alike.
func (h header) same(o header) bool { return h.open == o.open && h.close == o.close }

// front splits a doc into its header and its body: a front matter between
// `---` lines, or, where a front matter would show (a README), a header
// between `<!-- workline` and `-->`, as the documentalist reads it.
func front(s string) header {
	lines := strings.SplitAfter(s, "\n")
	end := ""
	switch first := strings.TrimSuffix(lines[0], "\n"); {
	case first == "---":
		end = "---"
	case strings.TrimSpace(first) == "<!-- workline":
		end = "-->"
	default:
		return header{body: s}
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == end && strings.HasSuffix(lines[i], "\n") {
			return header{open: lines[0], close: lines[i], head: lines[1:i], body: strings.Join(lines[i+1:], ""), ok: true}
		}
	}
	return header{body: s}
}

// mergeFront merges headers whose every line sets one key: a key the
// branch changed takes the branch's line, one only base changed base's, one
// both changed base's — the later judgement; a key the branch added goes
// after the key it followed. read is false for a header it cannot read
// line by line. With settles, base's is taken only for the keys it names
// when both changed one: another both changed is a clash, ok false.
func mergeFront(old, ours, theirs []string, settles func(key string) bool) (head string, ok, read bool) {
	keyed := func(lines []string) (map[string]string, []string, bool) {
		m, order := map[string]string{}, []string{}
		for _, l := range lines {
			if !strings.HasSuffix(l, "\n") {
				l += "\n"
			}
			k := frontKey.FindStringSubmatch(l)
			if k == nil {
				return nil, nil, false
			}
			if _, dup := m[k[1]]; dup {
				return nil, nil, false
			}
			m[k[1]], order = l, append(order, k[1])
		}
		return m, order, true
	}
	o, oOrder, ok1 := keyed(old)
	u, uOrder, ok2 := keyed(ours)
	t, tOrder, ok3 := keyed(theirs)
	if !ok1 || !ok2 || !ok3 {
		return "", false, false
	}
	for _, k := range slices.Concat(oOrder, uOrder, tOrder) {
		ov, inOld := o[k]
		uv, inOurs := u[k]
		tv, inTheirs := t[k]
		baseMoved := inOld != inOurs || uv != ov
		branchMoved := inOld != inTheirs || tv != ov
		if settles != nil && baseMoved && branchMoved && (inOurs != inTheirs || uv != tv) && !settles(k) {
			return "", false, true
		}
	}
	line := map[string]string{} // each key's merged line
	var keys []string
	for _, k := range uOrder {
		ov, inOld := o[k]
		tv, inTheirs := t[k]
		switch {
		case inOld && !inTheirs && u[k] == ov:
			continue // the branch took it out, base left it
		case inOld && inTheirs && tv != ov && u[k] == ov:
			line[k] = tv
		default:
			line[k] = u[k]
		}
		keys = append(keys, k)
	}
	for i, k := range tOrder {
		_, inOurs := u[k]
		if _, inOld := o[k]; inOurs || inOld {
			continue // base's, or base took it out
		}
		at := 0 // after the key it follows on the branch, else first
		for j := i - 1; j >= 0 && at == 0; j-- {
			if p := slices.Index(keys, tOrder[j]); p >= 0 {
				at = p + 1
			}
		}
		keys, line[k] = slices.Insert(keys, at, k), t[k]
	}
	var out strings.Builder
	for _, k := range keys {
		out.WriteString(line[k])
	}
	return out.String(), true, true
}

// mergeFile merges three texts as git does, and says whether it could.
func mergeFile(tmp, old, ours, theirs string) (string, bool) {
	paths := []string{filepath.Join(tmp, "ours"), filepath.Join(tmp, "old"), filepath.Join(tmp, "theirs")}
	for i, s := range []string{ours, old, theirs} {
		if err := os.WriteFile(paths[i], []byte(s), 0o644); err != nil {
			return "", false
		}
	}
	out, err := exec.Command("git", append([]string{"merge-file", "-p"}, paths...)...).Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

// recommit commits tree on parent with the message and author of the
// branch's tip: the same change, by the same hand, on base's new tip.
func recommit(repo, tip, tree, parent string) (string, error) {
	who, err := runner.Git(repo, nil, "log", "-1", "--format=%an%x1f%ae%x1f%aI", tip)
	if err != nil {
		return "", err
	}
	msg, err := runner.Git(repo, nil, "log", "-1", "--format=%B", tip)
	if err != nil {
		return "", err
	}
	a := strings.Split(who, "\x1f")
	sign, err := signing(repo)
	if err != nil {
		return "", err
	}
	cmd := exec.Command("git", slices.Concat([]string{"-C", repo, "commit-tree"}, sign, []string{tree, "-p", parent, "-F", "-"})...)
	cmd.Stdin = strings.NewReader(msg + "\n")
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME="+a[0], "GIT_AUTHOR_EMAIL="+a[1], "GIT_AUTHOR_DATE="+a[2])
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("git commit-tree%s: %s", signed(sign), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// signing is how commit-tree signs a commit workline pushes: `-S` when git
// is set to sign commits (`commit.gpgsign`), with the key and format git
// is given (`user.signingkey`, `gpg.format`), as `git commit` signs; none
// when it is not. commit-tree reads none of it itself, and a forge that
// refuses unsigned commits refused its push (#549). A setting git cannot
// read fails, as it fails `git commit`.
func signing(repo string) ([]string, error) {
	out, err := exec.Command("git", "-C", repo, "config", "--bool", "--get", "commit.gpgsign").Output()
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		return nil, nil // not set
	case errors.As(err, &ee):
		return nil, fmt.Errorf("git config commit.gpgsign: %s", strings.TrimSpace(string(ee.Stderr)))
	case err != nil:
		return nil, err
	case strings.TrimSpace(string(out)) == "true":
		return []string{"-S"}, nil
	}
	return nil, nil
}

// signed says, in a failed commit's error, that it was signing as git is
// set to: a key missing, unreadable or refused is told apart from the rest.
func signed(sign []string) string {
	if len(sign) == 0 {
		return ""
	}
	return " (signing, as commit.gpgsign asks)"
}
