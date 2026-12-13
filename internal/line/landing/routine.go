package landing

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/role"
)

// The merge policy's `normal` level (docs/adr/0042-the-engine-merges-by-the-projects-policy.md, amended): workline's own
// routine merge requests — as the forge says it: opened and pushed by the
// App, its commits and pages workline's — merge with no person's yes, the
// line passed on the head; a kind of role.MergeAlone (`reader`) only once
// the project lets it. Each is recorded on it; a revert of one sends its
// kind back to a person's yes (demote.go).

// byPolicy says whether a merge level lets workline's own merge requests
// merge with no person's yes: `normal` and `enterprising`.
func byPolicy(level string) bool {
	return level == runner.MergeNormal || level == runner.MergeEnterprising
}

// The kinds of workline's routine merge requests, told by what their change
// is, never by their branch's name nor a trailer: the higher wins.
const (
	kindRecords = "records" // only the lines recording when docs were read
	kindDerived = "derived" // derived blocks as their commands give them, and records
	kindDocs    = "docs"    // doc pages a role wrote
	kindReader  = "reader"  // pages an agent read for their reader, recorded read (`reader:`), reworded
	kindAll     = "all"     // every kind: a revert that names nothing workline can find
	kindCode    = "code"    // the developer's code for an issue no feature (code.go)
)

// RoutineKinds are the kinds, from the narrowest.
var RoutineKinds = []string{kindRecords, kindDerived, kindDocs, kindReader}

// mergeKinds are the kinds recorded on a merge with no person's yes, a
// revert demoting each: the routine ones, the developer's code, and a
// contributor's pull request (contributor.go).
var mergeKinds = append(slices.Clone(RoutineKinds), kindCode, kindContributor)

// kindSays says what a kind's change is, for a person.
var kindSays = map[string]string{
	kindRecords: "it only records when docs were read",
	kindDerived: "it regenerates derived blocks, as their commands give them",
	kindDocs:    "it changes doc pages a role wrote",
	kindReader:  "it rewords pages an agent read for their reader",
}

// normal is what `normal` reads once a run: the App workline's token writes
// as and the name its jobs commit with ("" a person's token: nothing is
// workline's own), the pages agents are told to read, the kinds of
// role.MergeAlone the project lets merge alone, and the kinds waiting for
// a person's yes again, each with the issue that keeps it.
type normal struct {
	app, committer string
	// local: the local forge, which keeps no author and names no
	// committer: a role's branch is workline's (#1322).
	local bool
	// steers says why a path never merges by the policy alone, "" when
	// it may (internal/checks/steer).
	steers  func(path string) string
	alone   []string
	demoted map[string]string
}

// whose says where workline's own merge request comes from: its App on a
// forge; a role's branch of this clone on the local forge, which names no
// App (#1322).
func (n *normal) whose() string {
	if n.local {
		return "from a role's branch of this clone"
	}
	return "opened and pushed by its App"
}

// byApp says whether author is workline's App: on the local forge, which
// keeps no author, what it holds with none is workline's or the person's,
// both of the clone (forge.OwnAccount).
func byApp(author, app string, local bool) bool {
	return app != "" && (author == app || local && author == "")
}

// asked says whether a kind waits for a person's yes until the project
// lets it merge alone (`merge.alone`), and has not.
func (n *normal) asked(kind string) bool {
	return slices.Contains(role.MergeAlone, kind) && !slices.Contains(n.alone, kind)
}

// routineCandidate says whether a merge request may be workline's own
// routine one, at `normal`: from a role's branch of this repository
// (`workline/<role>/<task>`), opened by workline's App, not a release
// tool's. Who pushed, its commits, pages, kind and verdict are weighed
// after (weighRoutine).
func routineCandidate(o FollowOptions, n *normal, mr forge.MergeRequest) bool {
	role, task, ok := strings.Cut(strings.TrimPrefix(mr.Branch, "workline/"), "/")
	switch {
	case n == nil, n.app == "", !mr.Here, !strings.HasPrefix(mr.Branch, "workline/"), !ok, role == "", task == "":
		return false
	case o.Release != nil && o.Release(mr.Branch):
		return false
	}
	return mr.Author == n.app
}

// notOwn names the first commit of the branch, past base, that is not
// workline's own: not committed under the name workline's jobs commit
// with, or not workline's own by its tree (OwnCommit); "" when every one
// is. On the local forge, which names no committer, roles commit under
// the clone's own name: the tree alone tells.
func notOwn(repo, baseTip, tip, committer string, local bool) (string, error) {
	out, err := runner.Git(repo, nil, "log", "--reverse", "--format=%H%x1f%cn", baseTip+".."+tip)
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(out, "\n") {
		c, name, ok := strings.Cut(l, "\x1f")
		if !ok {
			continue
		}
		if !local && name != committer || OwnCommit(repo, c, baseTip) == "" {
			return commitSaid(repo, c) + ", committed by " + name, nil
		}
	}
	return "", nil
}

// notAllowed names the first file the branch changes since it left base
// that workline may not change with no person's yes: one that is no doc of
// the documentalist's (its `docs` setting), not a doc page, or one that
// never merges alone (steers); "" when there is none.
func notAllowed(repo, baseTip, tip string, isDoc func(string) bool, steers func(string) string) (string, error) {
	from, err := runner.Git(repo, nil, "merge-base", baseTip, tip)
	if err != nil {
		return "", err
	}
	files, err := runner.Git(repo, nil, "diff", "--name-only", "--no-renames", "-z", from, tip)
	if err != nil {
		return "", err
	}
	for _, p := range strings.Split(strings.TrimSuffix(files, "\x00"), "\x00") {
		switch {
		case p == "":
		case isDoc == nil || !isDoc(p) || !docPage(p):
			return p + ", no doc of the documentalist's", nil
		case steers(p) != "":
			return p + ", " + steers(p), nil
		}
	}
	return "", nil
}

// routineKind is the kind of the branch's change since it left base:
// reader when it records a page read for its reader — a `reader:` line of
// a doc's header written —, whatever else it changes; records when it
// changes only the lines recording when docs were read; derived when it
// changes derived blocks besides, and regenerated says each reads what its
// command gives on tip; docs else.
func routineKind(repo, baseTip, tip string, regenerated func(docs []string) bool) (string, error) {
	from, err := runner.Git(repo, nil, "merge-base", baseTip, tip)
	if err != nil {
		return "", err
	}
	changes, err := runner.Git(repo, nil, "diff", "--name-status", "--no-renames", "-z", from, tip)
	if err != nil {
		return "", err
	}
	var blocks []string
	parts := strings.Split(strings.TrimSuffix(changes, "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		if parts[i] == "D" {
			continue
		}
		was, _ := blob(repo, from, parts[i+1])
		if now, ok := blob(repo, tip, parts[i+1]); ok && readMark(now) != "" && readMark(now) != readMark(was) {
			return kindReader, nil
		}
	}
	for i := 0; i+1 < len(parts); i += 2 {
		if parts[i] != "M" {
			return kindDocs, nil
		}
		was, ok1 := blob(repo, from, parts[i+1])
		now, ok2 := blob(repo, tip, parts[i+1])
		if !ok1 || !ok2 {
			return "", fmt.Errorf("%s, changed on the branch, could not be read at %s and %s", parts[i+1], runner.Short(from), runner.Short(tip))
		}
		switch {
		case unrecorded(was) == unrecorded(now):
		case underived(unrecorded(was)) == underived(unrecorded(now)):
			blocks = append(blocks, parts[i+1])
		default:
			return kindDocs, nil
		}
	}
	switch {
	case len(blocks) == 0:
		return kindRecords, nil
	case regenerated != nil && regenerated(blocks):
		return kindDerived, nil
	}
	return kindDocs, nil // derived blocks not as their commands give them
}

// readerKey is the header line the documentalist's reader task writes on
// each page it had an agent read: the hash of the body read.
var readerKey = regexp.MustCompile(`^reader:\s*\S+\s*$`)

// readMark is a doc's `reader:` line, its header read as unrecorded reads
// it; "" when it holds none, or has no header closed.
func readMark(doc string) string {
	lines := strings.Split(doc, "\n")
	end := ""
	switch {
	case len(lines) > 0 && lines[0] == "---":
		end = "---"
	case len(lines) > 0 && strings.TrimSpace(lines[0]) == "<!-- workline":
		end = "-->"
	default:
		return ""
	}
	mark := ""
	for _, l := range lines[1:] {
		l = strings.TrimSpace(l)
		switch {
		case l == end:
			return mark
		case readerKey.MatchString(l):
			mark = l
		}
	}
	return ""
}

// underived is a doc with its derived blocks emptied, as the documentalist
// reads them: a marker with no end of its own is no block, and the text
// after it stays the doc's.
func underived(doc string) string {
	var b strings.Builder
	last := 0
	for _, blk := range derivedBlocks(doc) {
		b.WriteString(doc[last:blk.start])
		fmt.Fprintf(&b, "<!-- workline:derive %s --><!-- workline:end -->", blk.name)
		last = blk.end
	}
	b.WriteString(doc[last:])
	return b.String()
}

// regenerates says whether docs' derived blocks, at tip, read what their
// commands give on tip's tree (o.Derive, the documentalist's `derive`
// settings, run in a worktree of tip); false when it cannot be told.
func regenerates(o FollowOptions, tip string, docs []string) bool {
	if o.Derive == nil {
		return false
	}
	tmp, err := os.MkdirTemp("", "workline-derive-")
	if err != nil {
		return false
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	dir := filepath.Join(tmp, "tree")
	if _, err := runner.Git(o.Repo, nil, "worktree", "add", "-q", "--detach", dir, tip); err != nil {
		return false
	}
	defer func() { _, _ = runner.Git(o.Repo, nil, "worktree", "remove", "--force", dir) }()
	contents := map[string]string{}
	for _, d := range docs {
		text, ok := blob(o.Repo, tip, d)
		if !ok {
			return false
		}
		contents[d] = text
	}
	return o.Derive(dir, contents)
}

// weighed is a merge request as weigh read it, and how it acts on it.
type weighed struct {
	mr           forge.MergeRequest
	st           forge.MergeState
	baseTip, tip string
	e            *inLine
	say          func(rule, level, msg string)
	takeBack     func(why string) error
}

// weighRoutine weighs one of workline's own merge requests no person said
// yes to, at `normal`, and does what the policy says of it: auto-merge on
// and the yes held on its head with no person's yes, the merge recorded on
// it; or why it waits for a person's. It returns it when it is accepted.
func weighRoutine(f forge.Forge, m forge.Merger, o FollowOptions, w weighed, n *normal, hand map[string]kept) (*inLine, error) {
	mr, st, tip := w.mr, w.st, w.tip
	ours := st.AutoMerge && st.AutoMergeBot
	// A contributor's, where the project lets it: a person's account
	// opened it, and pushed every head (contributor.go).
	contributor := contributorCandidate(o, n, mr)
	own, opened, pusher := "workline's own", "opened by workline", n.app
	if contributor {
		own, opened, pusher = "a contributor's", "a contributor's, opened by "+mr.Author, mr.Author
	}
	waits := func(level, why string) (*inLine, error) {
		if ours {
			if err := w.takeBack(why + ": put the label to accept it"); err != nil {
				return nil, err
			}
		}
		w.say("waits-for-a-yes", level, why+": it waits for a person's yes, the label `workline:accepted`")
		return nil, nil
	}
	if st.Draft {
		if ours {
			if err := w.takeBack("marked a draft"); err != nil {
				return nil, err
			}
			w.say("draft", "", own+", marked a draft: auto-merge turned off, until a person labels it `workline:accepted`")
			return nil, nil
		}
		w.say("draft", "", own+", but a draft: nothing turned on")
		return nil, nil
	}
	// Who pushed, as the forge says: a commit says anything of itself. None
	// named is not known: never taken for the App's.
	if len(st.Pushers) == 0 {
		return waits("", opened+", but who pushed to its branch the forge does not say")
	}
	for _, p := range st.Pushers {
		if p != pusher {
			who := "a hand the forge does not name"
			if p != "" {
				who = "" + p
			}
			return waits("", fmt.Sprintf("%s, but %s pushed to its branch", opened, who))
		}
	}
	if contributor {
		return weighContributor(f, m, o, w, n, hand, waits)
	}
	if strings.HasPrefix(mr.Branch, devmark.Branch) {
		return weighCode(f, m, o, w, n, hand, waits)
	}
	who, err := notOwn(o.Repo, w.baseTip, tip, n.committer, n.local)
	if err != nil {
		return nil, err
	}
	if who != "" {
		return waits("", fmt.Sprintf("from workline's branch, but %s is not workline's own", who))
	}
	page, err := notAllowed(o.Repo, w.baseTip, tip, o.IsDoc, n.steers)
	if err != nil {
		return nil, err
	}
	if page != "" {
		return waits("", "workline's own, but it changes "+page)
	}
	kind, err := routineKind(o.Repo, w.baseTip, tip, func(docs []string) bool { return regenerates(o, tip, docs) })
	if err != nil {
		return nil, err
	}
	if n.asked(kind) {
		// Said once on it, where a person reviewing looks: how to accept
		// it, and how to let its kind merge alone.
		t := forge.Target{Kind: "merge-request", ID: mr.ID}
		body := fmt.Sprintf("**Waiting for a person's yes**: this is workline's own %s merge request — %s. The project's merge policy is `%s`, but this kind merges with no person's yes only once the project lets it.\n\n- To accept this one, put the label `%s`.\n- To let workline's %s merge requests merge alone, add the kind to the policy in `.workline/config.yaml`: `merge: {autonomy: %s, alone: [%s]}`.",
			kind, kindSays[kind], o.Merge, record.AcceptedLabel(f), kind, o.Merge, kind)
		// A call, naming the project's settings' owner: a person gives the yes, and only a new comment mails them (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
		if err := forge.Call(f, t, forge.Whom(f, o.Repo, 0), body, forge.Marker("merge-waits="+kind), ""); err != nil {
			return nil, err
		}
		return waits("", fmt.Sprintf("workline's own %s (%s), which merges with no person's yes only once the project lets it, `merge: {autonomy: %s, alone: [%s]}`", kind, kindSays[kind], o.Merge, kind))
	}
	return admit(f, m, o, w, n, hand, waits, kind, kindSays[kind])
}

// admit weighs workline's own merge request of kind, says what its change
// is, past what tells its kind: held since a revert of its kind, vetoed,
// red, or its yes set on its head with no person's, recorded on it, and
// auto-merge on.
func admit(f forge.Forge, m forge.Merger, o FollowOptions, w weighed, n *normal, hand map[string]kept, waits func(level, why string) (*inLine, error), kind, says string) (*inLine, error) {
	mr, st, tip, e := w.mr, w.st, w.tip, w.e
	// Whose it is, as said: workline's own kind, or a contributor's.
	own, tail := "workline's own "+kind, ", "+n.whose()+", every commit its own"
	if kind == kindContributor {
		own, tail = "a contributor's pull request", ""
	}
	ownSays := own
	if says != "" {
		ownSays += " (" + says + ")"
	}
	issue, held := n.demoted[kind]
	if all, ok := n.demoted[kindAll]; ok && !held {
		issue, held = all, true
	}
	if held {
		return waits("warn", fmt.Sprintf("%s, but its %s merge requests wait for a person's yes since a revert (%s)", ownSays, kind, issue))
	}
	if !st.AutoMerge && st.AutoMergeAt != "" && !takenBackByApp(st, n) {
		// The veto by turning auto-merge off: it stays off until a person's
		// yes, as at `cautious`. workline's own take-back (a new head not
		// read yet, a red verdict) is no one's veto: weighed again here
		// (docs/adr/0079-a-contributors-pull-request-merges-on-an-independent-review.md).
		if err := m.Accept(tip, false, "auto-merge turned off since it was turned on: put the label to accept it"); err != nil {
			return nil, err
		}
		w.say("vetoed", "", fmt.Sprintf("%s, its auto-merge turned off since it was turned on: left off until a person labels it `workline:accepted`", own))
		return nil, nil
	}
	if st.ChecksUnread != "" {
		w.say("checks-unread", "warn", "its head's checks could not be read, only the line's verdict counts: "+st.ChecksUnread)
	}
	if st.Checks == "failure" {
		w.say("checks-red", "warn", fmt.Sprintf("%s, but a check failed on its head (%s): auto-merge left as it is", own, runner.Short(tip)))
		return nil, nil
	}
	v, err := verdictOf(m, hand, tip)
	if err != nil {
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return nil, err
		}
		w.say("verdict-unread", "warn", fmt.Sprintf("%s; its head's verdict could not be read: %s", own, forge.Said(err)))
		return nil, nil
	}
	switch v.class {
	case "":
		w.say("verdict-missing", "", fmt.Sprintf("%s; no verdict of the line on its head (%s) yet: it waits for it", own, runner.Short(tip)))
		return e, nil
	case verdictWaits: // marked ready, the run on ready not done yet
		w.say("review-to-come", "", fmt.Sprintf("%s; its head's (%s) verdict is the draft's, %s: it waits for the run on ready", own, runner.Short(tip), v.why))
		return e, nil
	case verdictRed, verdictShort:
		// Held by the yes not given on this head (the status Accepted;
		// GitLab, the head's pipeline red): auto-merge left as it is, for
		// the next head the line passes.
		rule := map[string]string{verdictRed: "verdict-red", verdictShort: "review-short"}[v.class]
		if err := m.Accept(tip, false, v.why); err != nil {
			return nil, err
		}
		w.say(rule, "warn", fmt.Sprintf("%s, but %s: no yes on its head", own, v.why))
		return nil, nil
	}
	if kind == kindContributor && says == "" {
		// Weighed past a verdict that had not passed: no review was read
		// on this head (weighContributor). Never accepted so; the next
		// run reads it.
		return waits("", "a contributor's, its head's verdict read as passed only past its review: the next run reads the review")
	}
	why := fmt.Sprintf("%s — %s —%s; its head's verdict passed, every agent's review whole", own, says, tail)
	if err := m.Accept(tip, true, "with no person's yes: "+why); err != nil {
		return nil, err
	}
	if st.AutoMerge {
		return stalled(f, m, o.Repo, mr, tip, st, e, w.say, "with no person's yes, "+why)
	}
	if acted, err := e.upToDate(false, "with no person's yes, the project's merge policy `"+o.Merge+"`"); acted || err != nil {
		return nil, err // in conflict with the base: a merge round, not a merge (docs/adr/0067-a-role-request-behind-main-merges-main-in.md)
	}
	// The record, where a person sees it and the engine finds it again
	// when a revert names this merge request.
	t := forge.Target{Kind: "merge-request", ID: mr.ID}
	// Its head's checks still running, it is not merging yet: the forge
	// merges it once they pass, and one that fails holds it (#987).
	head, when := "**Merging with no person's yes**", ""
	if st.Checks == "pending" {
		head, when = "**To merge with no person's yes, once its checks pass**", " Its head's checks still run: the forge merges it once they pass, and one that fails holds it."
	}
	hold := "To hold it, mark it a draft or turn auto-merge off."
	if n.local {
		// Said before the clone merges it: a merge it refuses is said in
		// a comment of its own (#1354).
		hold = "It goes into " + mr.Base + " in this clone, nothing pushed; a merge refused is said on it."
	}
	whose := n.whose()
	body := fmt.Sprintf("%s: the project's merge policy is `%s`, and this is workline's own %s: %s. %s, every commit its own, and the line passed on its head (%s), every agent's review whole.%s %s Reverted, workline's %s merge requests wait for a person's yes again.",
		head, o.Merge, kind, says, strings.ToUpper(whose[:1])+whose[1:], runner.Short(tip), when, hold, kind)
	if kind == kindContributor {
		// Traced: whose it is, the review it stands on, what it left a person.
		body = fmt.Sprintf("%s: the project's merge policy is `%s`, `merge.alone` listing `contributor`, and this is a contributor's pull request: %s. The line passed on its head (%s), every agent's review whole; it changes no file CODEOWNERS lists, no CI nor workline's config, and it is no release.%s %s Reverted, contributors' pull requests wait for a person's yes again.",
			head, o.Merge, says, runner.Short(tip), when, hold)
	}
	// Its state comment, edited: nobody needs to act (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act). One
	// said before as a comment of its own stays the record, said once.
	said := false
	if b, ok := f.(forge.Backlog); ok {
		comments, err := b.Comments(t)
		if err != nil {
			return nil, err
		}
		said = slices.ContainsFunc(comments, func(c string) bool { return strings.Contains(c, forge.Marker(mergeAloneOld+kind)) })
	}
	if !said {
		if err := f.Sticky(t, body, forge.Marker(aloneKey+kind), true); err != nil {
			return nil, err
		}
	}
	merged, err := m.AutoMerge(mr, tip, true)
	switch {
	case errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err):
		return nil, err
	case err != nil:
		w.say("auto-merge-refused", "warn", fmt.Sprintf("%s, its head's verdict passed, but the forge refused to turn auto-merge on: %s", own, forge.Said(err)))
		sayRefused(f, mr, tip, "with no person's yes, the project's merge policy `"+o.Merge+"`", err, w.say)
		return nil, nil
	case merged:
		w.say("merged-at-once", "", fmt.Sprintf("with no person's yes, %s: merged at once, the forge's rules met already", why))
		sayUnrefused(f, mr, tip, true, w.say)
		return nil, nil
	}
	w.say("auto-merge-on", "", fmt.Sprintf("with no person's yes, %s: auto-merge turned on, the forge merges it once its checks pass", why))
	sayUnrefused(f, mr, tip, false, w.say)
	return e, heldByConversations(m, o.Repo, mr, tip, st, w.say, "with no person's yes, "+why) // said now, as a yes's (#1417)
}

// ownNote finds, among a merge request's comments, the one the App wrote
// whose marker starts with key: the marker's value after key, and whether
// there is one. Anyone else's comment ending with a marker is theirs.
func ownNote(notes []forge.Note, key, app string, local bool) (string, bool) {
	keys := []string{key}
	if key == mergeAloneOld {
		keys = append(keys, aloneKey) // its state comment now, the comment of its own it was
	}
	for _, n := range notes {
		last, engine := record.EngineMarker(n.Body)
		if !engine || !byApp(n.Author, app, local) {
			continue
		}
		for _, k := range keys {
			if v, ok := strings.CutPrefix(last, "<!-- workline:"+k); ok {
				return strings.TrimSpace(strings.TrimSuffix(v, "-->")), true
			}
		}
	}
	return "", false
}

// aloneKey keys the state comment saying workline's own merge request
// merges with no person's yes, its kind after it; mergeAloneOld, the
// comment of its own it was, read still on those merged before.
const (
	aloneKey      = "merged-alone="
	mergeAloneOld = "merge-alone="
)

// alone sums up, for the run's summary, what merges with no person's yes
// at `normal`, what waits again since a revert, and what waits until the
// project lets it merge alone.
func alone(n *normal) string {
	if n.app == "" {
		return "with no person's yes: none, the token is no App's"
	}
	var free, held, asked []string
	others := ""
	for _, kind := range mergeKinds {
		if kind == kindContributor {
			// A person's pull request, not workline's: said only once let.
			if !n.asked(kind) && n.demoted[kind] == "" && n.demoted[kindAll] == "" {
				others = "; contributors' pull requests, once reviewed on their head"
			}
			if n.asked(kind) {
				continue
			}
		}
		if n.asked(kind) {
			asked = append(asked, kind)
			continue
		}
		issue, ok := n.demoted[kind]
		if all, every := n.demoted[kindAll]; every && !ok {
			issue, ok = all, true
		}
		if ok {
			held = append(held, kind+" ("+issue+")")
		} else if kind != kindContributor {
			free = append(free, kind)
		}
	}
	s := "with no person's yes: workline's own merge requests, "
	if len(free) == 0 {
		s += "none"
	} else {
		s += strings.Join(free, ", ")
	}
	s += others
	if len(held) > 0 {
		s += "; waiting for a person's yes again since a revert: " + strings.Join(held, ", ")
	}
	if len(asked) > 0 {
		s += "; only with a person's yes, until `merge.alone` lists them: " + strings.Join(asked, ", ")
	}
	return s
}
