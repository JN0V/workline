package landing

// A merge the policy says yes to, the forge refusing it, is said where a
// person reads (#1354): on the merge request, and on each issue it closes,
// one comment each, edited as it goes. A conflict with the base names its
// files and says the request waits to be brought up to date with it; who
// brings it is not said here. Once it merges, or its auto-merge is on,
// the same comments say so. Each is said as true at the head it names:
// a head pushed since is weighed again, as any head.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner"
)

// refusedMark is the data line the comment on an issue carries while its
// merge request's merge is refused, read back by the reconciler.
const refusedMark = "merge-refused "

// refusedSticky is the marker of the comment on a merge request; on an
// issue, of the comment about merge request mr (mr > 0), one for each
// merge request that closes it.
func refusedSticky(mr int) string {
	if mr > 0 {
		return forge.Marker(fmt.Sprintf("sticky=%s mr=%d", devmark.RefusedKey, mr))
	}
	return forge.Marker("sticky=" + devmark.RefusedKey)
}

// Refusal is what a refused merge's comment on an issue keeps for the
// reconciler: the merge request, its head, what the forge said, the
// conflict's base when it is one.
type Refusal struct {
	MR       int    `json:"mr"`
	Head     string `json:"head"`
	Said     string `json:"said"`
	Conflict string `json:"conflict,omitempty"`
}

// ReadRefusal is the refusal of merge request mr an issue's comments
// keep, false when none says one: merged since, or never refused.
func ReadRefusal(comments []string, mr int) (Refusal, bool) {
	sticky := refusedSticky(mr)
	for _, c := range comments {
		if !strings.Contains(c, sticky) {
			continue
		}
		_, after, ok := strings.Cut(c, "<!-- workline:"+refusedMark)
		if !ok {
			return Refusal{}, false
		}
		data, _, _ := strings.Cut(after, " -->")
		var r Refusal
		if json.Unmarshal([]byte(data), &r) == nil && r.MR == mr {
			return r, true
		}
	}
	return Refusal{}, false
}

// sayRefused writes, on mr and on each issue it closes, that its merge,
// due (due says why), was refused at tip: err, the forge's refusal. A
// comment not written is said as a finding: the run goes on.
func sayRefused(f forge.Forge, mr forge.MergeRequest, tip, due string, err error, say func(rule, level, msg string)) {
	said, ref, at := forge.Said(err), forge.MergeRef(f, mr.ID), runner.Short(tip)
	c := forge.Conflicting(err)
	body := fmt.Sprintf("**Not merged**: its merge was due, %s, but the forge refused it at its head %s: %s.", due, at, said)
	issue := fmt.Sprintf("**Its pull request %s is not merged**: its merge was due, %s, but the forge refused it at its head %s: %s.", ref, due, at, said)
	if c != nil {
		where := ""
		if len(c.Files) > 0 {
			where = " in `" + strings.Join(c.Files, "`, `") + "`"
		}
		waits := fmt.Sprintf("A head that conflicts with %s is not merged: it waits to be brought up to date with %s, %s merged into `%s` or the branch rebased on it. A new head is weighed again, as any head: the line, then the merge policy.", c.Base, c.Base, c.Base, mr.Branch)
		switch {
		case c.Failed:
			// The developer's merge round failed at this head (docs/adr/0067-a-role-request-behind-main-merges-main-in.md).
			waits = fmt.Sprintf("The developer's round could not merge %[1]s in: its issue is blocked for a person, who merges %[1]s into `%[2]s`, settles the conflict and pushes, never a rebase. A new head is weighed again, as any head.", c.Base, mr.Branch)
		case c.Commit != "":
			waits = fmt.Sprintf("It waits to be brought up to date with %[1]s: the developer's next review round merges %[1]s in, settles the conflict keeping both changes, and pushes a merge commit, never a rebase; its checks and the reviewer read it, then it merges (ADR-0067).", c.Base)
		}
		body = fmt.Sprintf("**Not merged: it conflicts with %s**: its merge was due, %s, but at its head %s, %s and its branch change the same lines%s.\n\n%s\n\n**What a person can do**: bring `%s` up to date with %s, or close this pull request.",
			c.Base, due, at, c.Base, where, waits, mr.Branch, c.Base)
		issue = fmt.Sprintf("**Its pull request %s is not merged: it conflicts with %s**: its merge was due, %s, but at its head %s, %s and its branch change the same lines%s.\n\n%s\n\n**What a person can do**: bring `%s` up to date with %s, or close %s.",
			ref, c.Base, due, at, c.Base, where, waits, mr.Branch, c.Base, ref)
	}
	var behind *behindBase
	if errors.As(err, &behind) {
		waits := fmt.Sprintf("It waits to be brought up to date with %[1]s: the developer's next round merges %[1]s in, a merge commit, nothing rewritten, proves it on the tests and pushes it; a red there is its agent's to fix. Its checks and the reviewer read the new head, then the merge policy weighs it again "+
			"([ADR-0078, decision 12](https://github.com/JN0V/workline/blob/main/docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation)).", behind.Base)
		switch {
		case behind.Held:
			waits = fmt.Sprintf("Its head is its developer's merge of %[1]s already, and its line still blocks it: %[1]s is not merged in again as it moves; what blocks it is its developer's review round's "+
				"([ADR-0078, decision 12](https://github.com/JN0V/workline/blob/main/docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation)). "+
				"A new head is weighed again, as any head.", behind.Base)
		case behind.Failed:
			waits = fmt.Sprintf("The developer's round could not bring it up to date: its issue is blocked for a person, who merges %[1]s into `%[2]s`, fixes the tests and pushes, never a rebase. A new head is weighed again, as any head.", behind.Base, mr.Branch)
		}
		body = fmt.Sprintf("**Not merged: behind %[1]s**: at its head %[3]s, %[4]s (%[2]s).\n\n%[5]s\n\n**What a person can do**: merge %[1]s into `%[6]s`, or close this pull request.",
			behind.Base, due, at, behind.Error(), waits, mr.Branch)
		issue = fmt.Sprintf("**Its pull request %[1]s is not merged: behind %[2]s**: at its head %[4]s, %[5]s (%[3]s).\n\n%[6]s",
			ref, behind.Base, due, at, behind.Error(), waits)
	}
	unsaid := func(err error) {
		say("refusal-unsaid", "warn", "its refused merge could not be said on it or its issue: "+forge.Said(err))
	}
	body = record.Inert(body)
	if c != nil && c.Commit != "" && !c.Failed {
		body += "\n\n" + devmark.ConflictMark(tip, c.Commit) // the merge round's record
	}
	if behind != nil && !behind.Failed && !behind.Held {
		body += "\n\n" + devmark.ConflictMark(tip, behind.BaseTip) // the developer's round's record, as a conflict's
	}
	if err := f.Sticky(forge.Target{Kind: "merge-request", ID: mr.ID}, body, refusedSticky(0), true); err != nil {
		unsaid(err)
		return
	}
	if who := forge.PersonsOwn(f, mr); who != "" {
		// A person's own pull request: a call names them, once a head, for
		// only they bring it up to date; workline's own is the line's to
		// say, in its state comment alone (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
		call := fmt.Sprintf("the merge of this pull request was due, %s, but the forge refused it at its head %s: %s.", due, at, said)
		if _, can, ok := strings.Cut(body, "**What a person can do**: "); ok {
			call += " What you can do: " + strings.SplitN(can, "\n", 2)[0]
		}
		if err := forge.Call(f, forge.Target{Kind: "merge-request", ID: mr.ID}, who, record.Inert(call), forge.CallMarker("merge-refused "+tip), refusedSticky(0)); err != nil {
			unsaid(err)
			return
		}
	}
	r := Refusal{MR: mr.ID, Head: tip, Said: said}
	if c != nil {
		r.Conflict = c.Base
	}
	data, _ := json.Marshal(r)
	issue += "\n\n<!-- workline:" + refusedMark + string(data) + " -->"
	for _, id := range forge.For("", mr.Title, mr.Body) {
		if err := f.Sticky(forge.Target{Kind: "issue", ID: id}, record.Inert(issue), refusedSticky(mr.ID), true); err != nil {
			unsaid(err)
			return
		}
	}
}

// sayCurrent edits the comments sayRefused wrote of mr behind its base,
// once its head tip holds base at baseTip: up to date, nothing waits on
// it (the engine lot's review, finding 5). Only a comment that says it
// behind is edited; a merge request never said behind costs one read of
// its comments. A comment not edited is said as a finding.
func sayCurrent(f forge.Forge, mr forge.MergeRequest, base, tip, baseTip string, say func(rule, level, msg string)) {
	b, ok := f.(forge.Backlog)
	if !ok {
		return
	}
	t := forge.Target{Kind: "merge-request", ID: mr.ID}
	comments, err := b.Comments(t)
	if err != nil {
		say("refusal-unsaid", "warn", "whether it was said behind "+base+" could not be read: "+forge.Said(err))
		return
	}
	if !slices.ContainsFunc(comments, func(c string) bool {
		return strings.Contains(c, refusedSticky(0)) && strings.HasPrefix(strings.TrimSpace(c), "**Not merged: behind ")
	}) {
		return
	}
	body := fmt.Sprintf("**Up to date with %s**: its head %s holds %s at %s: no longer behind. The line and the merge policy weigh this head as any.", base, runner.Short(tip), base, runner.Short(baseTip))
	issue := fmt.Sprintf("**Its pull request %s is up to date with %s**: its head %s holds %s at %s: no longer behind.", forge.MergeRef(f, mr.ID), base, runner.Short(tip), base, runner.Short(baseTip))
	if err := f.Sticky(t, body, refusedSticky(0), false); err != nil {
		say("refusal-unsaid", "warn", "that it is up to date with "+base+" could not be said on it: "+forge.Said(err))
		return
	}
	for _, id := range forge.For("", mr.Title, mr.Body) {
		if err := f.Sticky(forge.Target{Kind: "issue", ID: id}, issue, refusedSticky(mr.ID), false); err != nil {
			say("refusal-unsaid", "warn", "that it is up to date with "+base+" could not be said on its issue: "+forge.Said(err))
			return
		}
	}
}

// sayUnrefused edits the comments sayRefused wrote, when mr holds one:
// at tip, merged, or its auto-merge on. A merge request never refused
// costs one read of its comments. A comment not edited is said as a
// finding: the run goes on.
func sayUnrefused(f forge.Forge, mr forge.MergeRequest, tip string, merged bool, say func(rule, level, msg string)) {
	unsaid := func(err error) {
		say("refusal-unsaid", "warn", "the merge refused before could not be said through on it or its issue: "+forge.Said(err))
	}
	t := forge.Target{Kind: "merge-request", ID: mr.ID}
	if b, ok := f.(forge.Backlog); ok {
		comments, err := b.Comments(t)
		if err != nil {
			unsaid(err)
			return
		}
		if !strings.Contains(strings.Join(comments, "\n"), refusedSticky(0)) {
			return
		}
	}
	ref, at := forge.MergeRef(f, mr.ID), runner.Short(tip)
	body := fmt.Sprintf("**Merged**: at its head %s, the merge refused before went through.", at)
	issue := fmt.Sprintf("**Its pull request %s is merged**: at its head %s, the merge refused before went through.", ref, at)
	if !merged {
		body = fmt.Sprintf("**No longer refused**: at its head %s, auto-merge is on: the forge merges it once its rules are met.", at)
		issue = fmt.Sprintf("**Its pull request %s is no longer refused**: at its head %s, auto-merge is on: the forge merges it once its rules are met.", ref, at)
	}
	if err := f.Sticky(t, body, refusedSticky(0), false); err != nil {
		unsaid(err)
		return
	}
	for _, id := range forge.For("", mr.Title, mr.Body) {
		if err := f.Sticky(forge.Target{Kind: "issue", ID: id}, issue, refusedSticky(mr.ID), false); err != nil {
			unsaid(err)
			return
		}
	}
}
