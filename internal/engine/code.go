package engine

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/clock"
	"github.com/JN0V/workline/internal/contract"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/devmark"
	"github.com/JN0V/workline/internal/role"
)

// The developer's code at `normal` and `enterprising` (ADR-0054, step 7;
// ADR-0060): its pull request,
// workline's own as the forge says it, merges with no person's yes when
// the issue it closes is a fix, every gate passed, the reviewer's verdict
// on its head (ADR-0065, change 2), no finding of the reviewer's open and
// its bug reproduced, the tester's test red on the
// base (ADR-0060); a feature or a task waits for a person's yes, but at
// `enterprising`, where it goes into a milestone whose release candidate
// a person tries (candidate.go). The kind is the issue's labels', never
// the agent's say (roles/developer/docs/merge.md).

// codeRoles are the roles whose commits a developer's branch holds: the
// tester's acceptance tests, then the developer's code and fixes.
var codeRoles = []string{"tester", "developer"}

// weighCode weighs a developer's pull request no person said yes to, past
// who opened and pushed it: its commits, the pages it changes, the issue
// it closes and the reviewer's findings, then as any of workline's own.
func weighCode(f forge.Forge, m forge.Merger, o FollowOptions, w weighed, n *normal, hand map[string]kept, waits func(level, why string) (*inLine, error)) (*inLine, error) {
	who, err := notCoded(o.Repo, w.baseTip, w.tip, n.committer, n.local)
	if err != nil {
		return nil, err
	}
	if who != "" {
		why := "from the developer's branch, but " + who + " is not workline's own"
		if err := sayWait(f, w, "commit", "**Waiting**: this pull request is "+why+".\n\n- A person reads it and merges it, or has the developer's branch pushed again by workline."); err != nil {
			return nil, err
		}
		if err := callWait(f, o, w, 0, "commit", "this pull request waits for you: "+why+". Read it and merge it, or have the developer's branch pushed again by workline."); err != nil {
			return nil, err
		}
		return waits("", why)
	}
	page, err := steersAny(o.Repo, w.baseTip, w.tip, n.steers)
	if err != nil {
		return nil, err
	}
	if page != "" {
		why := "the developer's, but it changes " + page
		if err := sayWait(f, w, "pages", "**Waiting for a person**: this pull request is "+why+", which only a person merges."); err != nil {
			return nil, err
		}
		if err := callWait(f, o, w, 0, "pages", "this pull request waits for you: it is "+why+", which only a person merges. Read it, and merge it or close it."); err != nil {
			return nil, err
		}
		return waits("", why)
	}
	d, err := devmark.ReadMerge(f, w.mr)
	if err != nil {
		return nil, err
	}
	switch {
	case d.Why != "":
		if err := sayWait(f, w, "record", "**Waiting**: this pull request is from the developer's branch, but "+d.Why+"."); err != nil {
			return nil, err
		}
		return waits("", "from the developer's branch, but "+d.Why)
	case d.Kind == "":
		if err := sayWait(f, w, "kind", fmt.Sprintf("**Waiting**: %s: whether it is a feature, a label on #%d says (`bug`, `enhancement`, `task`).", d.Says(), d.Issue)); err != nil {
			return nil, err
		}
		if err := callWait(f, o, w, d.Issue, "kind", fmt.Sprintf("this pull request waits for a label on #%d: put `bug` if it fixes a bug, `enhancement` if it is a feature, `task` if it is neither.", d.Issue)); err != nil {
			return nil, err
		}
		return waits("", fmt.Sprintf("%s: whether it is a feature, a label on #%d says (`bug`, `enhancement`, `task`)", d.Says(), d.Issue))
	case d.WaitsForAYes() && o.Merge != MergeEnterprising && !taskAlone(o, n, d):
		// Said once on it, where a person reviewing looks, the decision's
		// record for the auditor (ADR-0046).
		t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
		body := fmt.Sprintf("**Waiting for a person's yes**: this is %s. The project's merge policy is `%s`: the developer's fix of a reproduced bug merges once every gate passes, a feature or a task waits for a person's yes.\n\n- To accept this one, put the label `%s`.\n- A bug? Change the label on #%d.",
			d.Says(), o.Merge, backlog.AcceptedLabel(f), d.Issue)
		body += freed(f, w, d) + headTrouble(o, m, hand, w)
		if err := f.Sticky(t, body, forge.Marker("merge-waits="+d.Kind), true); err != nil {
			return nil, err
		}
		if err := callWait(f, o, w, d.Issue, d.Kind, fmt.Sprintf("this pull request waits for your yes: it is %s. To accept it, put the label `%s`.", d.Says(), backlog.AcceptedLabel(f))); err != nil {
			return nil, err
		}
		return waits("", d.Says())
	case d.WaitsForAYes() && n.demoted[kindFeature] != "":
		// At `enterprising`, a candidate refused: features and tasks wait
		// for a person's yes again until a person lifts it (ADR-0060).
		t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
		body := fmt.Sprintf("**Waiting for a person's yes**: this is %s. The project's merge policy is `enterprising`, but a release candidate was refused: features and tasks wait for a person's yes on each pull request until a person closes %s.\n\n- To accept this one, put the label `%s`.",
			d.Says(), n.demoted[kindFeature], backlog.AcceptedLabel(f))
		body += freed(f, w, d) + headTrouble(o, m, hand, w)
		if err := f.Sticky(t, body, forge.Marker("merge-waits="+d.Kind), true); err != nil {
			return nil, err
		}
		if err := callWait(f, o, w, d.Issue, d.Kind, fmt.Sprintf("this pull request waits for your yes: it is %s, and features and tasks wait for one since a release candidate was refused. To accept it, put the label `%s`.", d.Says(), backlog.AcceptedLabel(f))); err != nil {
			return nil, err
		}
		return waits("warn", fmt.Sprintf("%s, but features and tasks wait for a person's yes since a release candidate was refused (%s)", d.Says(), n.demoted[kindFeature]))
	case len(d.Open) > 0:
		// Said once on it, edited in place, as the waits above are.
		t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
		body := fmt.Sprintf("**Waiting for a person's yes**: %s, but the reviewer's findings are open:\n\n- %s\n\n- To accept this one anyway, put the label `%s`.\n- Or fix the findings: the next push is read again.",
			d.Says(), strings.Join(d.Open, "\n- "), backlog.AcceptedLabel(f))
		body += headTrouble(o, m, hand, w)
		if err := f.Sticky(t, body, forge.Marker("merge-waits=findings"), true); err != nil {
			return nil, err
		}
		// Other findings are another thing asked: the call's wait holds
		// them, never the head they were read on.
		sum := sha256.Sum256([]byte(strings.Join(d.Open, "\n")))
		if err := callWaitAsking(f, o, w, d.Issue, "findings", fmt.Sprintf("findings/%x", sum[:6]), fmt.Sprintf("this pull request waits for your yes: the reviewer's findings are open:\n\n- %s\n\nTo accept it anyway, put the label `%s`; or have them fixed, the next push read again.", strings.Join(d.Open, "\n- "), backlog.AcceptedLabel(f))); err != nil {
			return nil, err
		}
		return waits("warn", fmt.Sprintf("%s, but the reviewer's findings are open: %s", d.Says(), strings.Join(d.Open, "; ")))
	}
	// A head the line blocks is said so, never "no review": its reviewer
	// may not have run, a role before it blocking (#1327).
	if v, err := verdictOf(m, hand, w.tip); err == nil && v.class == verdictRed {
		// Held by the yes not given on this head, auto-merge left as it
		// is for the next head the line passes, as admit holds it.
		if err := m.Accept(w.tip, false, v.why); err != nil {
			return nil, err
		}
		// Blocked on a setting main may have fixed since: main merged in,
		// the line runs again on the new head (#1513).
		if baseFixable(v) && w.e != nil && w.e.takeBase != nil {
			if acted, err := w.e.takeBase("its verdict blocks on " + v.why); acted || err != nil {
				return nil, err
			}
		}
		// A wait said at an earlier head asked for a person's yes: on a
		// head the line blocks that is no way to merge, so it is edited
		// in place, not left to say it (#1347).
		t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
		stale := fmt.Sprintf("**Waiting**: this is %s, but the line blocks its head: it merges once the line passes on a new head, a person's yes neither.", d.Says())
		for _, key := range []string{devmark.Unreviewed, devmark.Unreproduced, "findings", d.Kind} {
			if key == "" {
				continue
			}
			if err := f.Sticky(t, stale, forge.Marker("merge-waits="+key), false); err != nil {
				return nil, err
			}
		}
		w.say("verdict-red", "warn", fmt.Sprintf("%s, but %s: it merges once the line passes on a new head, a person's yes neither", d.Says(), v.why))
		return nil, nil
	}
	if why := unreviewed(o.Repo, w, d); why != "" {
		// A team asks its reviewer before it pages a person: with the
		// reviewer in the merge-request line, a head pushed within the
		// question's delay waits for it (ADR-0060, decision 1).
		if o.Reviewer {
			if at, ok := pushedAt(w.st, w.tip); ok && clock.Since(at) < backlog.DefaultWait.D {
				w.say("review-to-come", "", fmt.Sprintf("%s, but %s: it waits for the reviewer, which reads each push, until %s; then a person's yes", d.Says(), why, at.Add(backlog.DefaultWait.D).UTC().Format(time.RFC3339)))
				return nil, nil
			}
		}
		// Kept on it, edited at each head, as the other waits are said: a
		// human team merges no change nobody read (ADR-0065, change 2).
		t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
		how := "- To have the reviewer read each push: `workline init --review` adds it to the merge-request line."
		if o.Reviewer {
			// The delay is said past only when the forge says when the
			// head was pushed: the local forge keeps no push (#1327).
			how = "- The reviewer, in the merge-request line, gave no verdict on this head yet: the line run on it asks it (a new push, its job run again, or `workline route merge-request` on a local forge)."
			if _, ok := pushedAt(w.st, w.tip); ok {
				how = fmt.Sprintf("- The reviewer, in the merge-request line, gave no verdict on this head within %s of its push: a new push, or its job run again, asks it.", backlog.DefaultWait.Say())
			}
		}
		body := fmt.Sprintf("**Waiting for a person's yes**: this is %s, but %s. The project's merge policy is `%s`: the developer's code merges with no person's yes only once the reviewer's verdict is on its head, no finding open that blocks or is Important.\n\n- To accept this one, put the label `%s`.\n%s",
			d.Says(), why, o.Merge, backlog.AcceptedLabel(f), how)
		body += headTrouble(o, m, hand, w)
		if err := f.Sticky(t, body, forge.Marker("merge-waits="+devmark.Unreviewed), true); err != nil {
			return nil, err
		}
		if err := callWait(f, o, w, d.Issue, devmark.Unreviewed, fmt.Sprintf("this pull request waits for the reviewer's verdict on its head, or your yes: %s. To accept it, put the label `%s`; or ask the reviewer: %s", why, backlog.AcceptedLabel(f), strings.TrimPrefix(how, "- "))); err != nil {
			return nil, err
		}
		return waits("", d.Says()+", but "+why)
	}
	if d.Kind == devmark.KindTask && o.Merge != MergeEnterprising {
		// A task merges alone only on its proof of no behaviour changed
		// (behaviourChanged): else it waits, as any task does.
		why, err := behaviourChanged(o, w, d)
		if err != nil {
			return nil, err
		}
		if why != "" {
			t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
			body := fmt.Sprintf("**Waiting for a person's yes**: this is %s, but %s. The project's merge policy is `%s`, `merge.alone` listing `task`: a task merges with no person's yes only when it changes no behaviour, its tests as they were and the judge's yes on its head.\n\n- To accept this one, put the label `%s`.",
				d.Says(), why, o.Merge, backlog.AcceptedLabel(f))
			body += freed(f, w, d) + headTrouble(o, m, hand, w)
			if err := f.Sticky(t, body, forge.Marker("merge-waits="+d.Kind), true); err != nil {
				return nil, err
			}
			if err := callWait(f, o, w, d.Issue, d.Kind, fmt.Sprintf("this task waits for your yes: %s. To accept it, put the label `%s`.", why, backlog.AcceptedLabel(f))); err != nil {
				return nil, err
			}
			return waits("", d.Says()+", but "+why)
		}
	}
	if d.WaitsForAYes() && d.Milestone == "" && o.Merge == MergeEnterprising {
		// At `enterprising`, a feature or a task goes into a milestone,
		// whose release candidate a person tries (ADR-0060): the product
		// owner puts a feature there at ready; one readied before, here.
		title, err := featureMilestone(f, o.Repo, d.Issue)
		if err != nil {
			if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
				return nil, err
			}
			return waits("warn", fmt.Sprintf("%s, but #%d could not be put in a milestone, its release candidate's: %s", d.Says(), d.Issue, forge.Said(err)))
		}
		w.say("milestone-set", "", fmt.Sprintf("#%d, a %s, put in milestone %s: its release candidate is tried before the version ships", d.Issue, d.Kind, title))
	}
	if d.Kind == devmark.KindFix {
		why, err := unreproduced(o.Repo, w.baseTip, w.tip, d)
		if err != nil {
			return nil, err
		}
		if why != "" {
			// Kept on it, edited at each head, as the other waits are: a
			// fix with no test that failed before proves nothing, so a
			// person's yes accepts it (the person on the loop,
			// docs/adr/0060-the-person-is-on-the-loop.md), and a later
			// head is told what it needs now (#2123).
			t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
			body := fmt.Sprintf("**Waiting for a person's yes**: this is %s, but %s. The project's merge policy is `%s`: a bug's fix merges once a test that failed on the base proves the bug and every gate passes.\n\n- To accept this one, put the label `%s`.\n- Not a bug? Change the label on #%d.",
				d.Says(), why, o.Merge, backlog.AcceptedLabel(f), d.Issue)
			body += headTrouble(o, m, hand, w)
			if err := f.Sticky(t, body, forge.Marker("merge-waits="+devmark.Unreproduced), true); err != nil {
				return nil, err
			}
			if err := callWait(f, o, w, d.Issue, devmark.Unreproduced, fmt.Sprintf("this fix waits for your yes: %s. To accept it, put the label `%s`; not a bug, change the label on #%d.", why, backlog.AcceptedLabel(f), d.Issue)); err != nil {
				return nil, err
			}
			return waits("", d.Says()+", but "+why)
		}
	}
	return admit(f, m, o, w, n, hand, waits, kindCode, d.Says())
}

// taskAlone says whether a task may merge with no person's yes: at
// `normal`, `merge.alone` listing `task` (docs/adr/0073-a-task-that-changes-no-behaviour-may-merge-alone.md); its proof is weighed
// after the review (behaviourChanged).
func taskAlone(o FollowOptions, n *normal, d devmark.Merge) bool {
	return d.Kind == devmark.KindTask && o.Merge == MergeNormal && !n.asked(devmark.KindTask)
}

// behaviourChanged says why a task does not show it keeps the behaviour,
// "" when it does: it changes no test that was there, so the
// tests passing are the ones that passed before; and the judge the
// reviewer asked said on the head the reviewer read that it changes no
// public interface, toolchain, build platform, nor chosen limit or value.
func behaviourChanged(o FollowOptions, w weighed, d devmark.Merge) (string, error) {
	tests, err := role.TestDef(o.RolesDir, o.Repo)
	switch {
	case err != nil:
		return "the project's test files cannot be told: " + err.Error(), nil
	case !tests.PathsSet:
		return "the project's test files are the generic guess: the tester's `test-paths`, or a listed pack, say which they are", nil
	}
	from, err := git(o.Repo, nil, "merge-base", w.baseTip, w.tip)
	if err != nil {
		return "", err
	}
	out, err := git(o.Repo, nil, "diff", "--name-status", "--no-renames", "-z", from, w.tip)
	if err != nil {
		return "", err
	}
	f := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i+1 < len(f); i += 2 {
		if f[i] != "A" && tests.Test(f[i+1]) {
			return fmt.Sprintf("it changes `%s`, a test that was there: a change of no behaviour leaves the tests as they were", f[i+1]), nil
		}
	}
	// Bound to the head itself, past the engine's own merges of the
	// base: a head cut back since keeps the review, never the yes.
	if d.Kept == "" || d.Kept != d.ReviewedAt || d.Kept != reviewedTip(o.Repo, w.tip, w.baseTip) {
		return "no judge said on its head that it keeps the behaviour (no public interface, toolchain, build platform, nor chosen limit or value changed)", nil
	}
	return "", nil
}

// freed is what a pull request's wait for a person's yes adds when the
// developer's next pick takes the issues sharing its files: the same test
// as devmark.WaitsOnlyForAYes (#2589), less the comment it is said in. No
// reviewer's finding open — d.Open holds the reviewer comment's asked
// rows, and a comment unread or edited by another stops ReadMerge with a
// Why before any wait is said — and every check on its tip green
// (devmark.TipGreen). "" otherwise: its files are held.
func freed(f forge.Forge, w weighed, d devmark.Merge) string {
	if len(d.Open) > 0 || !devmark.TipGreen(f, w.mr.Branch) {
		return ""
	}
	return "\n\n" + devmark.FreedSaid
}

// headTrouble says, for the wait's comment, what a person's yes alone will
// not mend on the head: a verdict red, at which step, a conflict with the
// base. "" when neither.
func headTrouble(o FollowOptions, m forge.Merger, hand map[string]kept, w weighed) string {
	var out string
	if v, err := verdictOf(m, hand, w.tip); err == nil && v.class == verdictRed {
		out += fmt.Sprintf("\n\n**The verdict on this head is red**: %s. The label alone will not merge it: it merges once the line passes on a new head.", v.why)
	}
	if clash, err := conflicts(o.Repo, w.baseTip, w.tip); err == nil && clash {
		out += "\n\n**It conflicts with main**: the label alone will not merge it, it is to be brought up to date with its base."
	}
	return out
}

// unreviewed says why no review reads the head, "" when one does: the
// reviewer's verdict names it, or its record covers every commit of it,
// a head rebased with no new change, on which the reviewer writes no
// summary (contract.Review).
func unreviewed(repo string, w weighed, d devmark.Merge) string {
	tip, why := w.tip, d.Unreviewed(w.tip)
	if why != "" {
		if past := reviewedTip(repo, w.tip, w.baseTip); past != w.tip {
			tip, why = past, d.Unreviewed(past)
		}
	}
	if why == "" || d.Summary == "" || d.Owed {
		return why
	}
	all, err := contract.BuiltinReview().ReviewedAll(repo, w.baseTip, tip, d.Summary)
	switch {
	case err != nil:
		return why + " (what it read could not be compared with the head: " + err.Error() + ")"
	case all:
		return ""
	}
	return why
}

// reviewedTip is the commit of tip a review must read: tip, or, past the
// engine's own clean merges of the base into it (OwnMerge, ADR-0067),
// the head they merged into. Such a merge adds no line to read — its
// tree is git's merge of its parents —, as the line judges it (#1370).
func reviewedTip(repo, tip, baseTip string) string {
	for range 10 {
		if !OwnMerge(repo, tip, baseTip) {
			break
		}
		parent, err := git(repo, nil, "rev-parse", tip+"^1")
		if err != nil {
			break
		}
		tip = parent
	}
	return tip
}

// pushedAt is when the forge says head was pushed, its last push.
func pushedAt(st forge.MergeState, head string) (time.Time, bool) {
	for _, p := range slices.Backward(st.Pushes) {
		if p.Head == head {
			at, err := time.Parse(time.RFC3339, p.At)
			return at, err == nil
		}
	}
	return time.Time{}, false
}

// unreproduced says why a fix's bug is not shown reproduced: its code
// starts from no tester's Draft, or its branch holds no commit of the
// tester's past base; "" when it is.
func unreproduced(repo, baseTip, tip string, d devmark.Merge) (string, error) {
	if !d.Reproduced {
		return "its code starts from no tester's Draft: no test red on the base shows the bug", nil
	}
	out, err := git(repo, nil, "log", "--format=%H", baseTip+".."+tip)
	if err != nil {
		return "", err
	}
	for _, c := range strings.Fields(out) {
		if slices.ContainsFunc(strings.Split(ownTrailer(repo, c), ","), func(r string) bool { return strings.TrimSpace(r) == "tester" }) {
			return "", nil
		}
	}
	return "its branch holds no commit of the tester's: no test red on the base shows the bug", nil
}

// notCoded names the first commit of the branch, past base, that is not
// the developer's nor the tester's: not committed under the name
// workline's jobs commit with, or with no trailer naming one of them; ""
// when every one is. On the local forge, which names no committer, the
// trailer alone tells, every commit in the clone the person's.
func notCoded(repo, baseTip, tip, committer string, local bool) (string, error) {
	out, err := git(repo, nil, "log", "--reverse", "--format=%H%x1f%cn", baseTip+".."+tip)
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(out, "\n") {
		c, name, ok := strings.Cut(l, "\x1f")
		if !ok {
			continue
		}
		by := ownTrailer(repo, c)
		if !local && name != committer || by == "" || slices.ContainsFunc(strings.Split(by, ","), func(r string) bool { return !slices.Contains(codeRoles, strings.TrimSpace(r)) }) {
			return commitSaid(repo, c) + ", committed by " + name, nil
		}
	}
	return "", nil
}

// steersAny names the first file the branch changes since it left base
// that never merges by the policy alone, and why; "" when there is none.
func steersAny(repo, baseTip, tip string, steers func(string) string) (string, error) {
	from, err := git(repo, nil, "merge-base", baseTip, tip)
	if err != nil {
		return "", err
	}
	files, err := git(repo, nil, "diff", "--name-only", "--no-renames", "-z", from, tip)
	if err != nil {
		return "", err
	}
	for _, p := range strings.Split(strings.TrimSuffix(files, "\x00"), "\x00") {
		if why := steers(p); p != "" && why != "" {
			return p + ", " + why, nil
		}
	}
	return "", nil
}

// featureMilestone puts a feature's issue in the next open milestone,
// opened when there is none (NextMilestone), and says which.
func featureMilestone(f forge.Forge, repo string, issue int) (string, error) {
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

// branchCaused are the rules whose block the request's own branch causes,
// whatever main holds: a doc's `checked` naming a commit of the branch,
// the documentalist's.
var branchCaused = []string{"checked-not-ancestor"}

// baseFixable says whether a blocked verdict may hold a cause main has
// fixed since: a red whose head is behind main. The head is a role's
// output, so a fix of a role on main may change it; the update is once per
// main tip (takeBase merges only a head behind it, and once the base is in
// the head the request is up to date). Never a red whose every rule is
// one its own branch causes (#2697): main cannot fix it, and each merge
// only ran its checks again. With no rule read, it may.
func baseFixable(v kept) bool {
	return v.class == verdictRed && (len(v.rules) == 0 ||
		slices.ContainsFunc(v.rules, func(r string) bool { return !slices.Contains(branchCaused, r) }))
}

// callWait calls the person a wait said on w's pull request waits on
// (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act): its issue's author when a person, else the project's
// settings' owner, named in a new comment, which a forge mails, linking
// the state comment (merge-waits=key) the wait is said in; once a wait,
// keyed by the wait itself (key), never by its text, which may hold the
// head's short SHA: a push mails nobody again (#2550). issue 0 is the
// first the pull request is for.
func callWait(f forge.Forge, o FollowOptions, w weighed, issue int, key, body string) error {
	return callWaitAsking(f, o, w, issue, key, key, body)
}

// callWaitAsking is callWait for a wait that asks something of its own,
// asks the key of what (the findings open): other findings call the
// person again, the same ones on another head do not.
func callWaitAsking(f forge.Forge, o FollowOptions, w weighed, issue int, key, asks, body string) error {
	if issue <= 0 {
		if ids := forge.For("", w.mr.Title, w.mr.Body); len(ids) > 0 {
			issue = ids[0]
		}
	}
	t := forge.Target{Kind: "merge-request", ID: w.mr.ID}
	marker, err := waitCallMarker(f, t, "merge-waits="+asks)
	if err != nil || marker == "" {
		return err
	}
	who := forge.Whom(f, o.Repo, issue)
	if who == "" {
		body = strings.ToUpper(body[:1]) + body[1:]
	}
	return forge.Call(f, t, who, body, marker, forge.Marker("merge-waits="+key))
}

// waitCallMarker is the marker of the call for the wait on t (wait, its
// key: `merge-waits=…`, `held-by-conversations`), "" when the last wait
// called on t is that one already: a wait calls once, however many
// pushes it lasts, and again when another wait came between (A, B, A
// calls A twice). Numbered by the waits called before it, so that a
// forge, which posts no second comment carrying a marker, posts it. A
// forge that lists no comments calls each wait once.
func waitCallMarker(f forge.Forge, t forge.Target, wait string) (string, error) {
	b, ok := f.(forge.Backlog)
	if !ok {
		return forge.CallMarker(wait), nil
	}
	comments, err := b.Comments(t)
	if err != nil {
		return "", err
	}
	last, n := "", 0
	for _, c := range comments {
		for _, k := range waitsCalled(c) {
			last = k
			n++
		}
	}
	if last == wait {
		return "", nil
	}
	return forge.CallMarker(fmt.Sprintf("%s %d", wait, n)), nil
}

// waitsCalled are the waits a comment calls a person for, by their
// markers: `call=merge-waits=<key> …`, `call=held-by-conversations …`, and
// the `held-by-conversations=<tip>/<count>` a call carried before #2550.
func waitsCalled(comment string) []string {
	const open = "<!-- workline:"
	var out []string
	for rest := comment; ; {
		i := strings.Index(rest, open)
		if i < 0 {
			return out
		}
		rest = rest[i+len(open):]
		j := strings.Index(rest, " -->")
		if j < 0 {
			return out
		}
		m := rest[:j]
		rest = rest[j:]
		if k, ok := strings.CutPrefix(m, "call="); ok {
			if k, _, _ = strings.Cut(k, " "); strings.HasPrefix(k, "merge-waits=") || k == "held-by-conversations" {
				out = append(out, k)
			}
		} else if strings.HasPrefix(m, "held-by-conversations=") {
			out = append(out, "held-by-conversations")
		}
	}
}

// sayWait says on the pull request why the merge job waits for it, in one
// comment kept in place, a wait said again replacing the one before (#1882).
func sayWait(f forge.Forge, w weighed, key, body string) error {
	return f.Sticky(forge.Target{Kind: "merge-request", ID: w.mr.ID}, body, forge.Marker("merge-waits="+key), true)
}
