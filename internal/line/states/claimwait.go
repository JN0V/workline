package states

// A claim with no pull request is never silent (#1084): Doing wakes no
// role, so the line wakes the developer on it past claim-hours, or once
// its body changed since a claim that wrote no code; the developer's run
// lets it go. Until then, the line says the day it is let go, once, in
// the issue's state comment. A claim whose agent wrote no code is let go
// too: the developer's run says it waits on a person, named, and its
// pick never takes it again on that body. One whose pull request merged part of it, or a person closed,
// is never run again: past claim-hours, the line blocks it for a person.

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/role"
)

// doingState names the state the developer's claim moves an issue to.
const doingState = "doing"

// claimSaid starts Record.Claim once the issue's state comment says what
// a claim with no pull request waits on: the hash of what it said follows
// it, so a claim whose word changes is said again — a new claim, its
// agent's no code, its pull request merged or closed, claim-hours.
const claimSaid = "said:"

// claimHours is the developer's claim-hours, as the project sets it,
// read once a run; its default when the role does not load.
func (t *tally) claimHours() int {
	if t.hours != 0 {
		return t.hours
	}
	m := map[string]any{}
	if t.rolesDir != "" {
		if r, err := role.Load(t.rolesDir, developerRole); err == nil {
			if pc, err := role.LoadProjectConfig(t.repo); err == nil {
				m = r.MergedSettings(pc)
			}
		}
	}
	t.hours = contract.BuiltinCode().ClaimHours(m)
	return t.hours
}

// claimed says whether is carries the label of the developer's claim:
// read, its pull request or none, never silent (#1084, #1271).
func claimed(cfg *routing.Config, is forge.Issue) bool {
	doing, ok := cfg.State(doingState)
	return ok && slices.Contains(is.Labels, doing.Label)
}

// closedByMR is the open merge request t read that closes issue id.
func closedByMR(t *tally, id int) (forge.MergeRequest, bool) {
	i := slices.IndexFunc(t.mrs, func(m forge.MergeRequest) bool { return slices.Contains(forge.For("", m.Title, m.Body), id) })
	if i < 0 {
		return forge.MergeRequest{}, false
	}
	return t.mrs[i], true
}

// mrWaits says what a claim waits on once its pull request mr is open
// (#1271), naming who acts next. A ready one: its review, its checks and
// its merge; when its head is blocked, the developer, or who its round
// there waits on (blockedWaits). A Draft: the developer's, a round on it
// at its checks' end or a red one; a person's only when its record says
// so (a cap reached, its agent failed, its rounds handed off, its proof
// not green with no project check to wake a round: devmark.DraftHolder). A
// change to the issue's body is the developer's review round's on mr
// (developer.RoundDue): said by the reconciler when due. held: what it
// says when a person holds its Draft, for the issue's state comment;
// "" else.
func mrWaits(res *Result, b forge.Backlog, repo string, doing routing.State, is forge.Issue, mr forge.MergeRequest) (held string) {
	msg := fmt.Sprintf("its claim, %s, waits on its pull request #%d: its review, its checks, then its merge", doing.Label, mr.ID)
	if r, ok := refusedOn(b, repo, is.ID, mr); ok {
		// Its merge was due and the forge refused it: said, never a
		// review it does not wait on (#1354).
		msg = fmt.Sprintf("its claim, %s, waits on its pull request #%d, its merge refused at its head %s: %s", doing.Label, mr.ID, wording.Short(r.Head), r.Said)
		if r.Conflict != "" {
			msg += fmt.Sprintf("; it waits to be brought up to date with %s", r.Conflict)
		}
	}
	if who, what, ok := blockedWaits(b, repo, mr); ok {
		// Its line blocks it: no review, check nor merge comes until the
		// developer mends it, or who its round there waits on (#3175).
		msg = fmt.Sprintf("its claim, %s, waits on %s: %s", doing.Label, who, what)
	}
	if why, _, ok := testerBlock(b, repo, mr); ok {
		// Its verdict is blocked at the tester's green proof: no role
		// reads that step, a person does (#1502).
		msg = fmt.Sprintf("its claim, %s, waits on a person: the line's verdict on its pull request #%d is blocked at the tester step, the green proof that could not run here (%s)", doing.Label, mr.ID, why)
	}
	person := false
	if mr.Draft {
		var who string
		who, person = draftHolder(b, mr)
		msg = fmt.Sprintf("its claim, %s, waits on its pull request #%d, a Draft: ", doing.Label, mr.ID) + who
	}
	msg += "; a change to its body is the developer's, at a review round on it"
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: fmt.Sprintf("#%d", is.ID), Message: msg})
	if person {
		return msg
	}
	return ""
}

// refusedOn is the refused merge of merge request mr that issue id's
// comments say, false when none does, they cannot be read, or mr's
// branch is at another head in repo since: the claim then reads as
// waiting on its review, its checks and its merge. A ready mr only: a
// Draft's comments are not read.
func refusedOn(b forge.Backlog, repo string, id int, mr forge.MergeRequest) (landing.Refusal, bool) {
	if mr.Draft {
		return landing.Refusal{}, false
	}
	comments, err := b.Comments(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		return landing.Refusal{}, false
	}
	r, ok := landing.ReadRefusal(comments, mr.ID)
	if !ok {
		return r, false
	}
	for _, ref := range []string{"refs/remotes/origin/" + mr.Branch, "refs/heads/" + mr.Branch} {
		out, err := exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", ref+"^{commit}").Output()
		if err == nil {
			return r, strings.TrimSpace(string(out)) == r.Head
		}
	}
	return r, true
}

// blockedWaits says who acts next on mr, ready, whose head is blocked,
// and what blocks it: ok false when its head is not, or not known. The
// block is the line's verdict kept on the head; on a forge that keeps
// none (GitLab), the gates' summary comment that says its gates blocked
// it. The developer acts while its round at that head is still to run
// (a round due says it, roundWakes); once its record says the round ran
// there, the tester when it objected to its frozen tests, else a person:
// no second round comes at the same head. A comment another account
// edited last is not read: a gates' comment so edited says no block, a
// record so edited no round.
func blockedWaits(b forge.Backlog, repo string, mr forge.MergeRequest) (who, what string, ok bool) {
	f, isForge := b.(forge.Forge)
	if !isForge || mr.Draft {
		return "", "", false
	}
	head := branchHead(f, repo, mr)
	if head == "" {
		return "", "", false
	}
	class := ""
	if m, ok := b.(forge.Merger); ok {
		if c, _, err := m.Verdict(head); err == nil {
			class = c
		}
	}
	at := forge.Target{Kind: "merge-request", ID: mr.ID}
	var kept *forge.Kept
	switch class {
	case "red":
		what = fmt.Sprintf("the line's verdict blocks its pull request #%d at its head %s", mr.ID, wording.Short(head))
	case "":
		k, err := forge.ReadKept(f, at)
		if err != nil {
			return "", "", false
		}
		if c, read := k.Last(forge.GatesMarker); !read || !sameCommit(forge.GatesBlockedAt(c), head) {
			return "", "", false
		}
		kept = &k
		what = fmt.Sprintf("its gates block its pull request #%d at its head %s", mr.ID, wording.Short(head))
	default:
		return "", "", false
	}
	if kept == nil {
		k, err := forge.ReadKept(f, at)
		if err != nil {
			return "the developer", what + "; what blocks it is said there", true
		}
		kept = &k
	}
	body, own := kept.Last(forge.Marker("sticky=developer/" + devmark.RecordKey))
	a, read := devmark.ReadAct(body)
	w := a.Widen
	switch {
	case !own || !read || !sameCommit(a.GatesAt, head) && (w == nil || !sameCommit(w.At, head)):
		return "the developer", what + "; what blocks it is said there", true
	case w != nil && sameCommit(w.At, head) && w.Objected && w.Draft != 0:
		return "the tester", fmt.Sprintf("%s, and the developer's round there objected to its frozen tests on its Draft !%d: the tester keeps or rewrites each", what, w.Draft), true
	}
	return "a person", what + ", and the developer's round there asked what blocks it and pushed no fix: no second round comes at this head; a person mends it or sends it back", true
}

// branchHead is the head of mr's branch in repo; "" when it is not there.
func branchHead(f forge.Forge, repo string, mr forge.MergeRequest) string {
	refs := []string{"refs/remotes/origin/" + mr.Branch, "refs/heads/" + mr.Branch}
	if forge.KeepsBranches(f) {
		refs = refs[1:]
	}
	for _, ref := range refs {
		if out, err := exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", ref+"^{commit}").Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

// sameCommit says two ids name one commit, one maybe abbreviated, as a
// record keeps it.
func sameCommit(a, b string) bool {
	if len(a) < 7 || len(b) < 7 {
		return false
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// draftHolder says who acts next on mr, the developer's Draft, and
// whether a person does.
func draftHolder(b forge.Backlog, mr forge.MergeRequest) (string, bool) {
	f, ok := b.(forge.Forge)
	if !ok {
		return "the developer's, a round on it once its checks end or one is red", false
	}
	why, err := devmark.DraftHolder(f, mr)
	switch {
	case err != nil:
		return "who holds it not read (" + forge.Said(err) + ")", false
	case why != "":
		return why, true
	}
	return "the developer's, a round on it once its checks end or one is red", false
}

// claimStep reads an issue the developer claimed: done false when it
// holds no claim; what it waits on when an open merge request closes it
// (its round, read elsewhere: roundsDue), said in the issue's state
// comment, once, when a person holds its Draft (#3186). Else the developer's step when its claim is to be let go,
// claim-hours passed or its body changed since the claim, once for
// that; none, the day it is let go said, while it waits. A claim whose
// pull request merged part of it, or a person closed, on the body it has
// now, is not let go past claim-hours by the developer, which would take
// it again on the same input: the product owner weighs what is left of
// it (weigh.go) — back to refine, its claim kept, or blocked for a
// person, its claim's label off with every state's. One whose agent
// wrote no code is let go by the developer, which then waits on a person
// for it (developer.stale). s: the state the issue's labels say.
func claimStep(res *Result, cfg *routing.Config, b forge.Backlog, t *tally, s routing.State, is forge.Issue) (*stateStep, *StateWrite, bool, error) {
	doing, ok := cfg.State(doingState)
	if !ok || !slices.Contains(is.Labels, doing.Label) {
		return nil, nil, false, nil
	}
	if err := t.mergeRequests(b, "whether a claim has its pull request"); err != nil {
		return nil, nil, false, err
	}
	held := ""
	if mr, ok := closedByMR(t, is.ID); ok {
		if held = mrWaits(res, b, t.repo, doing, is, mr); held == "" {
			return nil, nil, true, nil
		}
	}
	rec, had, _, _, notes, err := readRecordAll(b, is.ID)
	if err != nil {
		return nil, nil, false, err
	}
	now := rec
	if !had {
		now = Record{State: s.Name, Body: bodyHash(is.Body), V: recordV}
	}
	if held != "" {
		// A person holds its Draft: said where they look, once (#3186).
		return claimSaidOnce(rec, now, is.ID, held)
	}
	trail, err := b.Trail(is.ID, doing.Label)
	if err != nil {
		return nil, nil, false, err
	}
	where, h := fmt.Sprintf("#%d", is.ID), t.claimHours()
	at, dated := record.Moment(trail.Labeled)
	free := at.Add(time.Duration(h) * time.Hour)
	act := devmark.ClaimActIn(forge.Bodies(notes))
	same := devmark.SpentOnSameBody(b, act, is.Body)
	key, why := "", ""
	switch {
	case dated && !clock().Before(free) && same && !act.NoCode:
		// Its pull request merged part of it, or a person closed it, on
		// this input: run again, it would get the same one (ADR-0063,
		// I2). The hours are a sign, not the verdict: the product owner
		// weighs what is left of it — back to refine, rewritten; its
		// claim kept; or a person's. A claim with no code is let go by
		// the developer, which waits on a person for it, never blocked.
		crossed := fmt.Sprintf("the developer's pull request for this issue merged part of it or a person closed it, and its claim, %s put on %s, passed claim-hours (%d) with its body unchanged: the developer run again would get the same input",
			doing.Label, record.Day(trail.Labeled), h)
		w, ask := weighOn(res, cfg, rec, had, s, is.ID, is.Body, weighFacts{key: "claim:" + trail.Labeled, crossed: crossed,
			question: fmt.Sprintf("The line asks you on #%d: %s. Read what was merged or closed against its need. ", is.ID, crossed) +
				weighAsk("what is left of it is yours to rewrite: it goes back to refine, its claim let go, where you rewrite its sections to what is left", "its claim stays as it is, the developer's pull request or a person's word still to come")})
		switch {
		case ask != nil:
			return ask, nil, true, nil
		case w == nil:
			return nil, nil, true, nil // said: it stays as it is
		case w.Answer == WeighGo:
			why := judgedWhy(crossed, w)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "claim-weighed", Level: "info", Where: where, Message: why + ": back to refine"})
			back := now
			back.Stale = s.Name // out of the claim as the line's move: a person putting the label back is theirs
			return nil, &StateWrite{Issue: is.ID, Record: back, Stale: why}, true, nil
		case w.Answer == WeighPerson:
			why := personWhy(crossed, w)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "no-code-spent", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
			return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, forge.Bodies(notes), clock()), Blocked: why}, true, nil
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where, Message: judgedWhy(crossed, w) + ": its claim kept"})
		return nil, nil, true, nil
	case dated && !clock().Before(free):
		key = "hours:" + trail.Labeled
		why = fmt.Sprintf("its claim, %s put on %s, has no pull request past claim-hours (%d): wakes the developer to let it go",
			doing.Label, record.Day(trail.Labeled), h)
	case devmark.NoCodeOnOtherBody(act, is.Body):
		key = "body:" + bodyHash(is.Body)
		why = "its claim wrote no code, and its body changed since: wakes the developer to let it go"
	}
	if key == "" || rec.Claim == key {
		msg := fmt.Sprintf("its claim, %s, has no pull request", doing.Label)
		if key == "" && dated {
			res.Waiting = append(res.Waiting, is.ID) // claim-hours pending: the heartbeat goes on
		}
		switch {
		case key != "":
			msg += ": the developer was woken to let it go already"
		case dated && same && act.NoCode:
			msg += fmt.Sprintf(": its agent wrote no code on this body; let go on %s (claim-hours: %d) to wait on a person, or at once on a change to its body", free.UTC().Format("2006-01-02 15:04 UTC"), h)
		case dated && same:
			msg += fmt.Sprintf(": its agent ran on this body; the product owner weighs what is left of it from %s (claim-hours: %d), or let go at once on a change to its body", free.UTC().Format("2006-01-02 15:04 UTC"), h)
		case dated:
			msg += fmt.Sprintf(": let go on %s (claim-hours: %d), or at once on a change to its body", free.UTC().Format("2006-01-02 15:04 UTC"), h)
		default:
			msg += ": the forge does not say when it began; let go on a change to its body"
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where, Message: msg})
		if key != "" {
			return nil, nil, true, nil // woken already
		}
		return claimSaidOnce(rec, now, is.ID, msg)
	}
	now.Claim, now.Ran = key, clock().UTC().Format(time.RFC3339)
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-wakes", Level: "info", Where: where, Message: why})
	return &stateStep{role: developerRole, write: StateWrite{Issue: is.ID, Record: now}, from: s, since: at, rec: rec, tier: record.SizeTier(is.Labels)}, nil, true, nil
}

// claimSaidOnce says msg, what a claim waits on, in the issue's state
// comment: now, its record, written with it; nothing when rec says it
// already.
func claimSaidOnce(rec, now Record, id int, msg string) (*stateStep, *StateWrite, bool, error) {
	said := claimSaid + bodyHash(msg)
	if rec.Claim == said {
		return nil, nil, true, nil // said: once is enough
	}
	now.Claim = said
	return nil, &StateWrite{Issue: id, Record: now, Claim: msg}, true, nil
}

// noCodeWaits is the line's word on an issue its developer's claim let
// go, its agent having written no code on the body it still has, nor
// said why: it waits on its reporter, named, never called; "" when its
// last claim's record does not say so (no body kept to compare).
func noCodeWaits(is forge.Issue, comments []string) string {
	a := devmark.ClaimActIn(comments)
	if !a.NoCode || a.Body == "" || devmark.BodyChanged(a.Body, is.Body) {
		return ""
	}
	return "waits on " + waitsWho(is) + ": the developer's agent wrote no code on its body as it is, nor said why; a change to its body frees it for the developer again"
}
