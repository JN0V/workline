package developer

// What the developer writes on an issue it does not take now (ADR-0059,
// decision 1): a wait, or a claim it lets go, in its one comment there,
// the claim's, edited in place (principle 14). Never a job's log alone.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// saidFile holds the verdict of a run that only says, on the issues,
// what waits and what it let go: post writes it, after the engine
// applied the comments pre left (in/fallback.yaml).
const saidFile = "said.json"

// who names the developer in what it writes on an issue.
const who = "The developer"

// sayOn is the developer's comment on issue n: the claim's, one an issue.
func sayOn(n int, body string) intent.Intention {
	return intent.Intention{Kind: "comment", Value: map[string]any{"issue": n, "sticky": "claim", "body": body}}
}

// waits are what the pick writes on the issues it passed over for its own
// reasons: why each waits, and what comes next.
func waits(passed []devmark.Passed) []intent.Intention {
	var out []intent.Intention
	for _, p := range passed {
		if p.Next != "" {
			body := record.Said(who, "waits on this issue", p.Why, p.Next)
			if p.Keep != "" {
				body += "\n" + p.Keep
			}
			out = append(out, sayOn(p.Issue, body))
		}
	}
	return out
}

// stale lets go each claim older than claim-hours that no open merge
// request closes: its label off, why written in its comment.
// A claim whose day the forge does not say is kept, and said in the
// verdict.
func stale(b forge.Backlog, issues []forge.Issue, mrs []forge.MergeRequest, s Settings, now time.Time) ([]intent.Intention, []verdict.Finding, error) {
	closed := map[int]bool{}
	for _, m := range mrs {
		for _, n := range forge.For(os.Getenv("WORKLINE_FORGE"), m.Title, m.Body) {
			closed[n] = true
		}
	}
	var out []intent.Intention
	var found []verdict.Finding
	for _, is := range issues {
		if !slices.Contains(is.Labels, record.LabelDoing) || closed[is.ID] {
			continue
		}
		where := fmt.Sprintf("#%d", is.ID)
		t, err := b.Trail(is.ID, record.LabelDoing)
		if errors.Is(err, forge.ErrUnreachable) {
			return nil, nil, err
		}
		at, ok := record.Moment(t.Labeled)
		if err != nil || !ok {
			found = append(found, verdict.Finding{Rule: "claim-age-unknown", Level: "warn", Where: where,
				Message: "the forge does not say when it got " + record.LabelDoing + ": its claim is kept"})
			continue
		}
		hours := now.Sub(at).Hours()
		why := fmt.Sprintf("it took this issue on %s, and no pull request closes it %d hours later (claim-hours: %d)",
			record.Day(t.Labeled), int(hours), s.ClaimHours)
		if hours < float64(s.ClaimHours) {
			// Its agent wrote no code, and the issue's body changed since
			// the claim read it: a new input, let go at once (#1084).
			changed, err := bodyChanged(b, is)
			if errors.Is(err, forge.ErrUnreachable) {
				return nil, nil, err
			}
			if err != nil {
				found = append(found, verdict.Finding{Rule: "claim-body-unknown", Level: "warn", Where: where,
					Message: "its claim's comment could not be read (" + forge.Said(err) + "): kept until claim-hours"})
				continue
			}
			if !changed {
				continue
			}
			why = fmt.Sprintf("its agent wrote no code on this issue when it took it on %s, and its body changed since", record.Day(t.Labeled))
		} else {
			// Its pull request merged part of it, or a person closed it,
			// on the body it still has: the line blocks it for a person
			// (claimwait.go, #1120), one place decides that. Its agent
			// wrote no code: let go here, never blocked, its record kept,
			// so that the pick does not take it again on that body: it
			// waits on a person, named.
			a, err := ClaimAct(b, is.ID)
			if errors.Is(err, forge.ErrUnreachable) {
				return nil, nil, err
			}
			if err != nil {
				found = append(found, verdict.Finding{Rule: "claim-body-unknown", Level: "warn", Where: where,
					Message: "its claim's comment could not be read (" + forge.Said(err) + "): kept, read again at the next run"})
				continue
			}
			if devmark.SpentOnSameBody(b, a, is.Body) && !a.NoCode {
				found = append(found, verdict.Finding{Rule: "claim-left-to-line", Level: "info", Where: where,
					Message: why + ", its pull request merged part of it or a person closed it, on the body it still has: kept, left to the line, which blocks it for a person"})
				continue
			}
			if devmark.SpentOnSameBody(b, a, is.Body) {
				whom := record.WaitsWho(is)
				out = append(out,
					intent.Intention{Kind: "label", Value: released(is, s)},
					sayOn(is.ID, record.Said(who, "lets this issue go and waits on "+whom,
						fmt.Sprintf("%s, and its agent wrote no code on the body it still has, nor said why", why), noCodeNext)+"\n"+a.Line()))
				found = append(found, verdict.Finding{Rule: "claim-released", Level: "warn", Where: where,
					Message: "its agent wrote no code on the body it still has: " + record.LabelDoing + " taken off, it waits on " + whom + "; " + why})
				continue
			}
		}
		out = append(out,
			intent.Intention{Kind: "label", Value: released(is, s)},
			sayOn(is.ID, record.Said(who, "lets this issue go", why,
				"it is free again: the developer may take it at a next run, or a person assigns themselves")))
		found = append(found, verdict.Finding{Rule: "claim-released", Level: "warn", Where: where,
			Message: why + ": " + record.LabelDoing + " taken off, said on the issue"})
	}
	return out, found, nil
}

// noCodeNext is what an issue whose agent wrote no code on its body
// waits for: taken again on that body, it would get the same.
const noCodeNext = "taken again on this body, its agent would get the same: a change to its body frees it for the developer again, or a person takes it by assigning themselves"

// waitsOnAPerson is what a ready issue waits on when its last claim's
// agent wrote no code on the body it still has (its record kept under
// the developer's comment): never taken again on that body. ok false
// when it does not, or the record keeps no body to compare. comments:
// the issue's.
func waitsOnAPerson(comments []string, is forge.Issue) (devmark.Passed, bool) {
	a := devmark.ClaimActIn(comments)
	if !a.NoCode || a.Body == "" || devmark.BodyChanged(a.Body, is.Body) {
		return devmark.Passed{}, false
	}
	whom := record.WaitsWho(is)
	return devmark.Passed{Issue: is.ID, Why: "its agent wrote no code on the body it still has, at its last claim, nor said why: it waits on " + whom,
		Next: "it waits on " + whom + "; " + noCodeNext, Keep: a.Line()}, true
}

// bodyChanged says whether is's claim, its record in the developer's
// comment, wrote no code on a body other than the one it has now
// (#1084). A record from before Act.Body says nothing changed.
func bodyChanged(b forge.Backlog, is forge.Issue) (bool, error) {
	a, err := ClaimAct(b, is.ID)
	if err != nil {
		return false, err
	}
	return devmark.NoCodeOnOtherBody(a, is.Body), nil
}

// ClaimAct is the record the developer's claim comment on issue id
// holds, its last; the zero Act when none reads.
func ClaimAct(b forge.Backlog, id int) (devmark.Act, error) {
	comments, err := b.Comments(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		return devmark.Act{}, err
	}
	return devmark.ClaimActIn(comments), nil
}

// say ends pre with v: final when nothing is to be written on an issue;
// else the comments are left to the engine to apply, no agent asked, and
// post writes v.
func say(runDir string, v verdict.Verdict, said []intent.Intention) int {
	if len(said) == 0 {
		return final(runDir, v)
	}
	if err := intent.Write(filepath.Join(runDir, "in", "fallback.yaml"), said); err != nil {
		return fail(err)
	}
	if err := writeIn(runDir, saidFile, v); err != nil {
		return fail(err)
	}
	return 0
}

// saidPost writes the verdict pre left, the comments applied as they are.
func saidPost(runDir string) int {
	var v verdict.Verdict
	if err := readIn(runDir, saidFile, &v); err != nil {
		return fail(err)
	}
	return writeVerdict(runDir, v)
}

// hasSaid says whether pre left a verdict for post to write.
func hasSaid(runDir string) bool {
	_, err := os.Stat(filepath.Join(runDir, "in", saidFile))
	return err == nil
}

// unopenedBefore is the times its pull request did not open for an
// issue, as the record in the developer's comment there says (#856); 0
// for none. comments: the issue's.
func unopenedBefore(comments []string) int {
	n := 0
	for _, c := range comments {
		if a, ok := devmark.ReadAct(c); ok {
			n = max(n, a.Unopened)
		}
	}
	return n
}

// unopened is what the engine applies when its pull request does not
// open (#856): the claim given back, the reason on the issue in the
// claim's comment, edited in place, so the next run takes it again. Its
// second time on the issue, it is blocked instead: no run takes it again
// until a person moves it back, so a failure that repeats is no loop.
func unopened(a devmark.Act, s Settings, repo string) []map[string]any {
	rec := devmark.Act{Act: "unopened", At: a.At, Issue: a.Issue, From: a.From, Unopened: a.Unopened + 1}
	why := "its pull request did not open: " + intent.WhyMark
	if rec.Unopened > 1 {
		add, remove := []string{record.LabelBlocked}, []string{record.LabelReady}
		if line, err := routing.Load(repo); err == nil {
			if ad, rm, err := line.Move("blocked"); err == nil {
				add, remove = ad, rm
			}
		}
		if !slices.Contains(remove, record.LabelDoing) {
			remove = append(remove, record.LabelDoing)
		}
		return []map[string]any{
			{"label": map[string]any{"issue": a.Issue, "add": add, "remove": remove}},
			{"comment": map[string]any{"issue": a.Issue, "sticky": "claim", "body": record.Said(who, "blocks this issue",
				fmt.Sprintf("%s; it did not open the time before either (%d times)", why, rec.Unopened),
				"a person reads why, fixes the cause, and moves the issue back by its label") + "\n" + rec.Line()}},
		}
	}
	return []map[string]any{
		{"label": map[string]any{"issue": a.Issue, "add": []string{record.LabelReady}, "remove": []string{record.LabelDoing}}},
		{"comment": map[string]any{"issue": a.Issue, "sticky": "claim", "body": record.Said(who, "gives this issue back", why,
			"it is free again: the developer takes it again at a next run, once; should its pull request not open again, the issue is blocked") + "\n" + rec.Line()}},
	}
}

// released is the label a claim let go moves, back from Doing to Ready:
// the claim's off, the ready label on, which the claim took off
// (#1081).
func released(is forge.Issue, s Settings) map[string]any {
	return map[string]any{"issue": is.ID, "add": []string{record.LabelReady}, "remove": []string{record.LabelDoing}}
}
