package states

// A verdict blocked at the tester's green proof (#1502): no role reads
// the verdict's tester step, so the block lived only in the propose job's
// log. The line says it on the pull request, in its state comment, and
// calls a person when a second head in a row blocks there for the same
// reason: the proof could not run here.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// testerStep is how the verdict names the tester's step.
const testerStep = "(tester block)"

// testerBlock reads the line's verdict on mr's head: why, and the head,
// when it is blocked at the tester's step; ok false when it is not, or
// is not read.
func testerBlock(b forge.Backlog, repo string, mr forge.MergeRequest) (why, head string, ok bool) {
	m, isMerger := b.(forge.Merger)
	if !isMerger || mr.Draft {
		return "", "", false
	}
	head = TipOf(repo, mr.Branch)
	if head == "" {
		return "", "", false
	}
	class, said, err := m.Verdict(head)
	if err != nil || class != "red" || !strings.Contains(said, testerStep) {
		return "", "", false
	}
	return said, head, true
}

// testerBlockMarker keys the state comment saying the tester block, on
// a pull request; testerBlockAt, the head it was said on, in it.
var (
	testerBlockMarker = forge.Marker("sticky=line/tester-blocked")
	testerBlockAt     = regexp.MustCompile(`<!-- workline:tester-blocked-at ([0-9a-f]+) -->`)
	testerBlockOld    = regexp.MustCompile(`<!-- workline:tester-block=([0-9a-f]+) -->`) // the comment once a head it was
	testerBlockReason = regexp.MustCompile(`\(tester block\)[^\n]*`)
)

// testerBlockSaid says on mr that its verdict is blocked at the tester's
// step, in its state comment, edited: what it says changes nobody's mail
// (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act). The same block, for the same reason, said on the head
// before is a person's to decide: a call names them, once a head.
func testerBlockSaid(b forge.Backlog, repo string, mr forge.MergeRequest) error {
	f, ok := b.(forge.Forge)
	if !ok {
		return nil
	}
	why, head, ok := testerBlock(b, repo, mr)
	if !ok {
		return nil
	}
	t := forge.Target{Kind: "merge-request", ID: mr.ID}
	comments, err := b.Comments(t)
	if err != nil {
		return err
	}
	before, reason := lastTesterBlock(comments)
	body := fmt.Sprintf("**workline's line** — the verdict on %s is blocked at the tester step, the green proof of the change: %s\n\n"+
		"No role reads this step: a person decides whether the proof can run here, or the developer changes the code.\n\n"+
		"<!-- workline:tester-blocked-at %s -->",
		wording.Short(head), oneLine(why), head)
	// The call is posted before the state comment is edited to this head:
	// a call that fails leaves the head before said, and the next run
	// calls again.
	if before != "" && before != head && reason != "" && reason == testerBlockReason.FindString(oneLine(why)) {
		issue := 0
		if ids := forge.For("", mr.Title, mr.Body); len(ids) > 0 {
			issue = ids[0]
		}
		who := forge.Whom(f, repo, issue)
		call := fmt.Sprintf("the verdict is blocked at the tester step again, on %s as on %s before it, for the same reason: %s. No role reads this step: please decide whether the proof can run here, or have the developer change the code.",
			wording.Short(head), wording.Short(before), reason)
		if who == "" {
			call = "The" + strings.TrimPrefix(call, "the")
		}
		if err := forge.Call(f, t, who, record.Inert(call), forge.CallMarker("tester-blocked "+head), testerBlockMarker); err != nil {
			return err
		}
	}
	return f.Sticky(t, record.Inert(body), testerBlockMarker, true)
}

// lastTesterBlock is the head the tester block was last said on mr's
// comments for, and its reason; "" when none was.
func lastTesterBlock(comments []string) (head, reason string) {
	for i := len(comments) - 1; i >= 0; i-- {
		c := comments[i]
		m := testerBlockAt.FindStringSubmatch(c)
		if m == nil {
			m = testerBlockOld.FindStringSubmatch(c)
		}
		if m == nil {
			continue
		}
		return m[1], testerBlockReason.FindString(c)
	}
	return "", ""
}

// testerBlocksSaid says the tester block of every open pull request the
// forge lists, whatever its issue's state: a pull request whose issue
// holds no claim label, or whose closing reference is not found, is not
// left silent. A forge that lists none says nothing.
func testerBlocksSaid(res *Result, b forge.Backlog, t *tally) {
	if _, ok := b.(forge.Merger); !ok {
		return
	}
	if err := t.mergeRequests(b, "the tester block of a pull request"); err != nil {
		return
	}
	for _, mr := range t.mrs {
		if err := testerBlockSaid(b, t.repo, mr); err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unsaid", Level: "warn", Where: fmt.Sprintf("!%d", mr.ID),
				Message: "the tester block on its pull request was not said: " + forge.Said(err)})
		}
	}
}
