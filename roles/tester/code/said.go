package tester

// What the tester writes on an issue it refuses (ADR-0059, decision 1):
// why, and what comes next, in its one comment there, edited in place
// (principle 14). Never a job's log alone.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// saidFile holds the verdict of a run that refused its issue, said there:
// post writes it, after the engine applied the comment pre left.
const saidFile = "said.json"

// refuseIssue ends pre with v, a refusal of issue n, written on the issue: the
// comment is applied though the run blocks (`on-block`), no agent asked.
func refuseIssue(runDir string, n int, v verdict.Verdict, next string) int {
	why := v.Summary
	if len(v.Findings) > 0 {
		why = v.Findings[0].Message
	}
	said := []intent.Intention{{Kind: "comment", Value: map[string]any{"issue": n, "sticky": "issue", "on-block": true,
		"body": record.Said("The tester", testmark.RefusedPre, why, next)}}}
	if err := intent.Write(filepath.Join(runDir, "in", "fallback.yaml"), said); err != nil {
		return fail(err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", saidFile), data, 0o644); err != nil {
		return fail(err)
	}
	return 0
}

// refusePost ends post with v; blocked, the refusal is written on issue n,
// in the tester's one comment there, applied though the run blocks: post's
// out/on-block.yaml (ADR-0059, decision 1).
func refusePost(runDir string, n int, v verdict.Verdict) int {
	if code := sayBlock(runDir, n, &v); code != 0 {
		return code
	}
	return write(runDir, v)
}

// sayBlock writes, for a blocking verdict, the tester's comment on the
// issue (out/on-block.yaml); its exit, 0 when written or not needed.
// A refusal the answer mends that came back as the one before is final:
// asked again, the agent would loop (#1666).
func sayBlock(runDir string, n int, v *verdict.Verdict) int {
	if v.Status == verdict.Block {
		why := v.Summary
		if len(v.Findings) > 0 {
			why = v.Findings[0].Message
		}
		var mark string
		if v.Again && !v.Final && len(v.Findings) > 0 {
			var t task
			if data, err := os.ReadFile(filepath.Join(runDir, "in", taskFile)); err == nil && json.Unmarshal(data, &t) == nil {
				var times int
				times, mark = repeatedRefusal(t, *v)
				if times > 1 {
					v.Final, v.Again = true, false
					why = unchangedWhy(times, why)
					v.Summary = "a refusal came back unchanged: " + v.Summary
				}
			}
		}
		next := "waiting for its tests, the line blocks it with this reason; a person writes them, or puts " + record.LabelNeedsTests + " back for another run"
		if out := verdict.OutcomeOf(v.Status, v.Findings); out.Crossed() {
			// Its token cap reached (#1160): no run again mends it; the
			// product owner is asked first (ADR-0064, step 3).
			next = "the line asks the product owner on its size at once, no run again on the same input fitting better: it narrows the issue's " + worktext.Name(worktext.Scope) + " or grants it a larger size, and sends it back, or leaves it to a person, who may raise the tester's token cap (ai-max-tokens in its role.yaml)"
		} else if out.Machine() {
			// A machine error is no refusal of the issue (ADR-0063, I3):
			// the line keeps its labels, and runs it again.
			next = "the line keeps its labels and runs the tester again, its comment saying when; past its tries, a person reads it"
		}
		said := []intent.Intention{{Kind: "comment", Value: map[string]any{"issue": n, "sticky": "issue",
			"body": record.Said("The tester", testmark.RefusedRun, why, next) + mark}}}
		if err := intent.Write(filepath.Join(runDir, "out", "on-block.yaml"), said); err != nil {
			return fail(err)
		}
	}
	return 0
}

// saidPost writes the verdict pre left; its exit says it.
func saidPost(runDir string) (int, bool) {
	data, err := os.ReadFile(filepath.Join(runDir, "in", saidFile))
	if os.IsNotExist(err) {
		return 0, false
	}
	var v verdict.Verdict
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	if err != nil {
		return fail(err), true
	}
	return write(runDir, v), true
}

// A refusal that comes back unchanged (#1666): the tester's comment on an
// issue keeps a hidden record of the findings of its last refusal and how
// many runs in a row gave them. A run refused for the same findings is a
// loop an agent asked again does not leave: it blocks at once, said so.

// refusalMark marks, in the tester's comment, the findings of its last
// refusal (a digest) and the runs in a row that gave them.
const refusalMark = "tester-refusal"

var refusalRecord = regexp.MustCompile(`<!-- workline:` + refusalMark + ` key=([0-9a-f]+) n=([0-9]+) -->`)

// refusalKey is a digest of what a refusal names: each finding's rule,
// place and message, in order.
func refusalKey(fs []verdict.Finding) string {
	h := sha256.New()
	for _, f := range fs {
		// A hash's Write never returns an error.
		_, _ = h.Write([]byte(f.Rule + "\x00" + f.Where + "\x00" + f.Message + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// lastRefusal reads, in the issue's comments, the newest record of a
// refusal: its key and the runs that gave it; "", 0 when there is none.
func lastRefusal(comments []string) (string, int) {
	for i := len(comments) - 1; i >= 0; i-- {
		if m := refusalRecord.FindStringSubmatch(comments[i]); m != nil {
			n, _ := strconv.Atoi(m[2])
			return m[1], n
		}
	}
	return "", 0
}

// repeatedRefusal says how many runs in a row, this one included, gave v's
// findings, and whether this is a repeat; the record to write in the
// comment. A refusal that mends (`again`) is the one that loops.
func repeatedRefusal(t task, v verdict.Verdict) (times int, mark string) {
	key := refusalKey(v.Findings)
	times = 1
	if t.PriorRefusal != "" && t.PriorRefusal == key {
		times = t.PriorTimes + 1
	}
	return times, fmt.Sprintf("\n<!-- workline:%s key=%s n=%d -->", refusalMark, key, times)
}

// unchangedWhy is what the comment says of a finding that came back as it
// was.
func unchangedWhy(times int, why string) string {
	return fmt.Sprintf("the same finding came back unchanged, %d runs in a row, so the issue is blocked: %s", times, strings.TrimSpace(why))
}
