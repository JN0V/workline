package states

// Blocked, read again (ADR-0059, amended): a blocked issue wakes no role
// by its state, but the reconciler, with no agent, tells whether there is
// news to judge on it since the line last read it — a comment written or
// edited by someone other than the engine, its body edited, an issue it
// waits on closed — or a week (routing.revisit) gone by with none. Then
// it wakes the product owner on it, which sends it back to a state or
// keeps it blocked with a fresh reason. With no news, no agent is called.
//
// What it costs: the issue's comments, one call a blocked issue, its
// record and its news read from them; each closed issue it waits on, one
// call, for its closing's date; the open issues, listed once a
// run, already by the reconciler, by an issue's own run otherwise.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// engineMark is in every comment the engine writes: a role's, the line's.
const engineMark = "<!-- workline:"

// talkHash is the hash of an issue's comments the engine did not write,
// in their order: a person's comment, written or edited, changes it; ""
// when there are none.
func talkHash(comments []string) string {
	var theirs []string
	for _, c := range comments {
		if !strings.Contains(c, engineMark) {
			theirs = append(theirs, strings.TrimSpace(c))
		}
	}
	if len(theirs) == 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(theirs, "\n\x00\n")))
	return hex.EncodeToString(sum[:6])
}

// whyLine reads the reason the line's own comment gave a block it wrote
// before it kept the reason in its record.
var whyLine = regexp.MustCompile(`(?m)^- \*\*Why\*\*: (.+?)\.?$`)

// oldWhy is the reason in the line's comment among comments, "" none.
func oldWhy(comments []string) string {
	sticky := forge.Marker("sticky=" + recordKey)
	for _, c := range slices.Backward(comments) {
		if strings.Contains(c, sticky) {
			if m := whyLine.FindStringSubmatch(c); m != nil {
				return m[1]
			}
			return ""
		}
	}
	return ""
}

// revisits says whether the project reads its blocked issues again: a
// number of days in routing.revisit, and the product owner routed on
// `issue`; why not, when not.
func revisits(cfg *routing.Config) (bool, string) {
	switch {
	case cfg.RevisitDays() == 0:
		return false, "routing.revisit is 0: a person moves it out"
	case !slices.Contains(cfg.Events[IssueEvent], record.Keeper):
		return false, "the project does not route the " + record.Keeper + " on issue, who would read it again: a person moves it out"
	}
	return true, ""
}

// closedBlockers are the issues is waits on that are not open: the
// forge's relation, read from the listing, and its body's "Blocked by"
// lines (ADR-0028). open is listed at first need.
func closedBlockers(b forge.Backlog, is *forge.Issue, open *[]forge.Issue) ([]int, error) {
	if *open == nil && (len(record.BodyBlockers(is.Body)) > 0 || is.BlockedBy == nil) {
		issues, err := b.Issues()
		if err != nil {
			return nil, err
		}
		*open = issues
	}
	listed := map[int]bool{}
	for _, o := range *open {
		listed[o.ID] = true
		if o.ID == is.ID && is.BlockedBy == nil {
			is.BlockedBy = o.BlockedBy // an issue read alone does not say what it waits on
		}
	}
	var out []int
	for _, n := range record.Blockers(*is) {
		if !listed[n] {
			out = append(out, n)
		}
	}
	return out, nil
}

// closings are the closings of the issues is waits on, by issue: each its
// date, which another closing of the same issue changes; "" when the
// forge gives none. One call a closed blocker: the listing of the open
// issues does not say when another was closed.
func closings(b forge.Backlog, is *forge.Issue, open *[]forge.Issue) (map[int]string, error) {
	closed, err := closedBlockers(b, is, open)
	if err != nil {
		return nil, err
	}
	at := map[int]string{}
	for _, n := range closed {
		o, err := b.(forge.Forge).Issue(n)
		switch {
		case forge.NotFound(err):
			at[n] = "" // none of the forge's issues: no date, told once
		case err != nil && !errors.Is(err, forge.ErrAuthorsUnknown):
			return nil, err
		case o.Closed:
			at[n] = o.ClosedAt
		}
	}
	return at, nil
}

// revisit reads a blocked issue: the step waking the product owner on
// it when there is news, or a week gone by; the line's record to write
// once when it first sees it blocked; nothing when nothing changed.
func revisit(res *Result, cfg *routing.Config, b forge.Backlog, is forge.Issue, open *[]forge.Issue) (*stateStep, *StateWrite, error) {
	where := fmt.Sprintf("#%d", is.ID)
	if ok, why := revisits(cfg); !ok {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-wakes-none", Level: "info", Where: where,
			Message: "its state, " + BlockedState + ", wakes no role: " + why})
		return nil, nil, nil
	}
	comments, err := b.Comments(forge.Target{Kind: "issue", ID: is.ID})
	if err != nil {
		return nil, nil, err
	}
	rec, had := recordIn(comments)
	oldRecordSaid(res, is.ID, comments)
	closed, err := closings(b, &is, open)
	if err != nil {
		return nil, nil, err
	}
	now := clock().UTC()
	days := cfg.RevisitDays()
	if !had || rec.State != BlockedState || rec.Since == "" {
		// First seen blocked: what it is now is the base news is told
		// against, written once, no agent; a comment the product owner has
		// not read, a closing since the line's last step on it stay news,
		// unless the line has no record of the issue.
		seen := carry(rec, onSeen, Record{State: BlockedState, Body: bodyHash(is.Body), Since: now.Format(time.RFC3339), Closings: closed})
		maps.DeleteFunc(seen.Closings, func(_ int, at string) bool { return later(at, rec.Ran) })
		if !had {
			seen.Talk = talkHash(comments)
		}
		if had && rec.State != BlockedState {
			seen.From = rec.State // a role blocked it: the line last acted on it there
		}
		if had && rec.State == BlockedState && seen.Why == "" {
			seen.Why = oldWhy(comments) // the line blocked it before it kept why in its record
		}
		if files := record.ScopeAsked(comments); len(files) > 0 {
			// The developer blocked it to ask for files outside its
			// Scope (#921): the product owner answers now, not on news.
			said := fmt.Sprintf("the developer asks to widen its %s with `%s`", worktext.Name(worktext.Scope), strings.Join(files, "`, `"))
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-revisit", Level: "info", Where: where,
				Message: fmt.Sprintf("blocked, read again by the %s: %s", record.Keeper, said)})
			seen.Revisited = seen.Since
			return &stateStep{role: record.Keeper, write: StateWrite{Issue: is.ID, Record: seen}, tier: record.SizeTier(is.Labels),
				inputs: map[string]string{inputname.RevisitInput: said, inputname.RevisitFromInput: seen.From}}, nil, nil
		}
		said := fmt.Sprintf("blocked: the %s reads it again when someone comments, its body changes, an issue it waits on closes, or in %d days",
			record.Keeper, days)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-blocked-seen", Level: "info", Where: where, Message: said})
		return nil, &StateWrite{Issue: is.ID, Record: seen, Seen: said}, nil
	}
	if rec.SizeOf != "" {
		// A run too big for its role asked it on the issue's size
		// (crossed.go): it answers now, not on news.
		asked := rec
		asked.Body, asked.Talk, asked.Closings = bodyHash(is.Body), talkHash(comments), closed
		failed, spent, wait := sizeRetry(res, asked, is.ID)
		if spent != nil || wait {
			return nil, spent, nil
		}
		st := sizeAsked(res, asked, is.ID)
		st.tier = record.SizeTier(is.Labels)
		maps.Copy(st.inputs, failed)
		return st, nil, nil
	}
	var news []string
	if bodyHash(is.Body) != rec.Body {
		news = append(news, "its body was edited")
	}
	if talkHash(comments) != rec.Talk {
		news = append(news, "a comment was written or edited on it")
	}
	var fresh []int
	for _, n := range slices.Sorted(maps.Keys(closed)) {
		if at, told := rec.Closings[n]; !told || at != closed[n] {
			fresh = append(fresh, n)
		}
	}
	if len(fresh) > 0 {
		news = append(news, fmt.Sprintf("%s, which it waits on, %s", refs(fresh), wording.Plural(len(fresh), "is closed", "are closed")))
	}
	last := rec.Since
	if rec.Revisited != "" {
		last = rec.Revisited
	}
	at, known := labeledAt(last)
	due := !known || now.Sub(at) >= time.Duration(days)*24*time.Hour
	if len(news) == 0 && !due {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-blocked-quiet", Level: "info", Where: where,
			Message: fmt.Sprintf("blocked, nothing new since %s: the %s reads it again from %s, or at the first news",
				at.UTC().Format("2006-01-02"), record.Keeper, at.Add(time.Duration(days)*24*time.Hour).UTC().Format("2006-01-02"))})
		return nil, nil, nil
	}
	if len(news) == 0 {
		news = append(news, fmt.Sprintf("nothing new since %s, %d days or more (routing.revisit)", at.UTC().Format("2006-01-02"), days))
	}
	said := strings.Join(news, "; ")
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-revisit", Level: "info", Where: where,
		Message: fmt.Sprintf("blocked, read again by the %s: %s", record.Keeper, said)})
	next := rec
	next.Body, next.Talk, next.Closings, next.Revisited = bodyHash(is.Body), talkHash(comments), closed, now.Format(time.RFC3339)
	inputs := map[string]string{inputname.RevisitInput: said, inputname.RevisitFromInput: rec.From}
	return &stateStep{role: record.Keeper, write: StateWrite{Issue: is.ID, Record: next}, tier: record.SizeTier(is.Labels),
		inputs: inputs}, nil, nil
}

// The reasons the line gave a block it made of a tester's run: its tests
// refused (#794), its "no test possible" unsettled (#1053).
const (
	refusedWhy   = "the tester wrote no tests for it in its state "
	unsettledWhy = "the tester found no test possible, and the product owner's run picked no proof nor rewrote its text"
)

// refs names issues: #3, #4 and #5.
func refs(ids []int) string {
	words := make([]string, len(ids))
	for i, n := range ids {
		words[i] = fmt.Sprintf("#%d", n)
	}
	if len(words) == 1 {
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// blockedBody is the line's comment on a blocked issue: why, and when it
// is read again, then the record.
func blockedBody(cfg *routing.Config, r Record) string {
	why, next := blockedSaid(cfg, r)
	return record.Said("workline's line", "blocks this issue", why, next) + "\n" + recordBody(r, "")
}

// blockedSaid is why the line blocks an issue whose record is r, and what
// comes next: who reads it again, what a person does to lift it.
func blockedSaid(cfg *routing.Config, r Record) (why, next string) {
	why = r.Why
	if why == "" {
		why = record.BlockedElsewhere + "; their comment on this issue says why"
	}
	if r.From != "" && !strings.Contains(why, "its state was") {
		why += "; its state was " + r.From
	}
	next = "a person reads why here, and moves it back to a state by its label"
	if ok, _ := revisits(cfg); ok {
		next = fmt.Sprintf("the %s reads it again when someone comments, its body changes or an issue it waits on closes, else in %d days, and sends it back or says why it stays; a person may move it back by its label at any time",
			strings.ReplaceAll(record.Keeper, "-", " "), cfg.RevisitDays())
	}
	if r.SizeOf != "" {
		// Asked on its size (crossed.go): read at once, not on news.
		next = fmt.Sprintf("the line asks the %s on its size at once: it narrows the issue's %s or grants it `workline:size/large`, and sends it back, or leaves it blocked for a person, who may split it, give it `workline:size/x-large` or raise the setting named; a person may move it back by its label at any time",
			roleSaid(record.Keeper), worktext.Name(worktext.Scope))
	}
	if r.Backstop > 0 {
		// At its backstop (backstop.go): a person's, never read again.
		return why, backstopNext(r)
	}
	if r.Revisited != "" {
		next += fmt.Sprintf(" (last read again on %s; the %s's comment says what it decided)", r.Revisited[:min(len(r.Revisited), 10)], strings.ReplaceAll(record.Keeper, "-", " "))
	}
	return why, next
}
