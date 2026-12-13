package landing

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner"
)

// A contributor's pull request at `normal` and `enterprising`, where the
// project lets it (`merge: {alone: [contributor]}`): one a person's
// account opened and pushed on a branch of this repository — a session
// working under it, or the person's own hand — merges with no person's
// yes once an independent review judged its head ready: the line's
// verdict passed on it, every agent's review whole, the reviewer's
// summary naming it with no finding open that blocks or is Important.
// What stays the person's never merges so: a file CODEOWNERS lists, CI,
// workline's config, a gate's file, a release. A revert of one sends the
// kind back to a person's yes (demote.go), the person's veto
// (docs/adr/0079-a-contributors-pull-request-merges-on-an-independent-review.md).

// kindContributor is the kind of a contributor's pull request.
const kindContributor = "contributor"

// runOf reads the run the reviewer's summary names beside its head: the
// trace of the review a merge with no person's yes stands on.
var runOf = regexp.MustCompile(`<!-- workline:at head=[0-9a-f]+ run=(\S+) -->`)

// contributorCandidate says whether a merge request may merge as a
// contributor's, the project letting it: from a branch of this
// repository, opened by a person's account — not workline's App, nor
// another bot —, not from a role's branch, nor the release tool's. Who
// pushed, what it changes, its verdict and review are weighed after
// (weighContributor). The local forge names no author: never.
func contributorCandidate(o FollowOptions, n *normal, mr forge.MergeRequest) bool {
	switch {
	case n == nil, n.app == "", n.local, n.asked(kindContributor):
		return false
	case !mr.Here, mr.Bot, mr.Author == "", mr.Author == n.app, strings.HasPrefix(mr.Branch, "workline/"):
		return false
	case o.Release != nil && o.Release(mr.Branch):
		return false
	}
	return true
}

// weighContributor weighs a contributor's merge request no person said
// yes to, past who opened and pushed it: what it changes, then the
// verdict and the reviewer's summary on its head, then as any merge
// with no person's yes (admit).
func weighContributor(f forge.Forge, m forge.Merger, o FollowOptions, w weighed, n *normal, hand map[string]kept, waits func(level, why string) (*inLine, error)) (*inLine, error) {
	wait := func(level, why string) (*inLine, error) {
		body := fmt.Sprintf("**Waiting for a person's yes**: this is a contributor's pull request, but %s. The project's merge policy lets a contributor's pull request merge with no person's yes only once an independent review judged its head ready, and never one that changes what stays a person's.\n\n- To accept this one, put the label `%s`.", why, record.AcceptedLabel(f))
		if err := sayWait(f, w, kindContributor, body); err != nil {
			return nil, err
		}
		return waits(level, "a contributor's, but "+why)
	}
	page, err := steersAny(o.Repo, w.baseTip, w.tip, n.steers)
	if err != nil {
		return nil, err
	}
	if page != "" {
		return wait("", "it changes "+page)
	}
	if files := forkGuarded(o.Repo, w.baseTip, w.tip); files != "" {
		return wait("", "it changes "+files+": CI, workline's config, a gate's file or what steers agents")
	}
	// A verdict not passed is said as admit says it: red, short, to come.
	// Read once, kept in hand: admit reads the same, never a verdict that
	// passed since, past a review this run did not read.
	v, err := verdictOf(m, hand, w.tip)
	if err == nil && hand != nil {
		hand[w.tip] = v
	}
	if err != nil || v.class != verdictPass {
		return admit(f, m, o, w, n, hand, waits, kindContributor, "")
	}
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: w.mr.ID})
	if err != nil {
		return nil, err
	}
	r := devmark.ReadReview(kept)
	switch {
	case r.Why != "":
		return wait("warn", r.Why)
	case len(r.Open) > 0:
		return wait("warn", "the reviewer's findings are open: "+strings.Join(r.Open, "; "))
	}
	if why := unreviewed(o.Repo, w, r); why != "" {
		return wait("", why)
	}
	run := ""
	if at := runOf.FindStringSubmatch(r.Summary); at != nil {
		run = " (run " + at[1] + ")"
	}
	says := fmt.Sprintf("opened and pushed by %s, the reviewer's summary on its head %s%s naming no finding open that blocks or is Important", w.mr.Author, runner.Short(r.ReviewedAt), run)
	return admit(f, m, o, w, n, hand, waits, kindContributor, says)
}

// takenBackByApp says whether workline's own App turned auto-merge off
// last, as the forge names who did: no veto, the pull request weighed
// again. Anyone else, or no one the forge names, is a person's veto.
func takenBackByApp(st forge.MergeState, n *normal) bool {
	return n != nil && n.app != "" && st.AutoMergeOffBy == n.app
}
