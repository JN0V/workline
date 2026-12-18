package developer

// A Draft made green (#969): the developer's pull request opened as a
// Draft — its proof red, not run whole, or its agent failed — is marked
// ready for review once every project check at its branch's head is
// green, no cap reached, as one proven green at first opens ready. Its
// round asks no agent: nothing is left to fix. A cap reached keeps it a
// Draft for a person, said; a check red, pending or cancelled keeps it
// a Draft, the red one a round of its own.

import (
	"fmt"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// readyBody is what the round says on its pull request, marking it ready.
func readyBody(head string) string {
	return fmt.Sprintf("**The developer**: every project check green at `%s`, no cap reached: marked ready for review. "+
		"The reviewer reads it now; the merge policy decides the rest.\n", head[:min(7, len(head))])
}

// readyPost ends a round that marks its Draft ready: the engine marks it
// (out/merge-request.yaml's `ready`), then applies the comment pre left.
func readyPost(runDir string, r round) int {
	mr := map[string]any{"ready": true}
	if r.Rewrite != "" { // its description said ready, pre wrote it (#2572)
		mr["body"], mr["describe"] = r.Rewrite, true
	}
	if err := writeMergeRequest(runDir, mr); err != nil {
		return fail(err)
	}
	v := verdict.Verdict{Status: verdict.Pass,
		Summary: fmt.Sprintf("every project check green at its head, no cap reached: merge request %d marked ready for review", r.MR)}
	if r.Record.WroteMark == "" {
		v.Findings = append(v.Findings, oldRecord(fmt.Sprintf("merge request %d", r.MR)))
	}
	return writeVerdict(runDir, v)
}

// readySaid is the description a ready round writes and what it says:
// the ready comment, the record keeping that description. A description
// past what the record keeps whole (devmark.WroteMax), or kept by no
// record (one an engine before v0.103.0 wrote, oldRecord), is not
// rewritten: the ready comment says so.
func readySaid(a devmark.Act, live, head string) (rewrite string, said []intent.Intention) {
	if rewrite = readyDescription(a, live, head); rewrite != "" {
		return rewrite, append(readied(head), intent.Intention{Kind: "comment", Value: map[string]any{"sticky": devmark.RecordKey, "body": recordBody(a.Written(rewrite))}})
	}
	if a.WroteMark == "" {
		return "", []intent.Intention{{Kind: "comment", Value: map[string]any{"sticky": "ready", "body": readyBody(head) +
			"\nIts description is left as it is: its record is from an engine before v0.103.0, which kept none. Its top may still call it a Draft.\n"}}}
	}
	if a.Wrote == "" && a.WroteMark != "" {
		return "", []intent.Intention{{Kind: "comment", Value: map[string]any{"sticky": "ready", "body": readyBody(head) +
			fmt.Sprintf("\nIts description, past the %d bytes its record keeps whole, is not rewritten: its top may still call it a Draft.\n", devmark.WroteMax)}}}
	}
	return "", readied(head)
}

// readied is what pre leaves for the engine when its Draft is ready: the
// round's comment saying so.
func readied(head string) []intent.Intention {
	return []intent.Intention{{Kind: "comment", Value: map[string]any{"sticky": "ready", "body": readyBody(head)}}}
}
