package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The hold kept across a handover (#1798): the loop's template hands the
// dispatches still held to its successor, by the input held; the
// successor's beats hold them as its own. Only the template: this
// repository's own copy is CI a person ports.

// heldJob runs the template's beat as one job, once, dispatching on, a
// tick listing the merge job, HELD as the input the loop before handed
// over. It returns the `gh workflow run` calls, the beat's log and the
// step's outputs.
func heldJob(t *testing.T, held string) (calls, out, outputs string) {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	beat := loopStepNamed(t, readLoop(t, loopTemplate), loopTemplate, "The beat")
	dir := t.TempDir()
	bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
	for _, d := range []string{bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	callsFile := filepath.Join(dir, "gh-calls")
	writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho '[{\"job\":\"merge\",\"why\":\"due\",\"key\":\"workline merge\"}]'\n")
	writeExec(t, filepath.Join(bin, "gh"), ghLogging(callsFile))
	out = runBeat(t, beat.Run, dir, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=240", "HELD="+held)
	b, _ := os.ReadFile(callsFile)
	o, _ := os.ReadFile(filepath.Join(tmp, "output"))
	return strings.TrimSpace(string(b)), out, string(o)
}

// heldOutput is the beat's output held=, the holds it hands over.
func heldOutput(t *testing.T, outputs string) string {
	t.Helper()
	for _, l := range strings.Split(outputs, "\n") {
		if v, ok := strings.CutPrefix(l, "held="); ok {
			return v
		}
	}
	t.Fatalf("%s: the beat hands no held= to its successor:\n%s", loopTemplate, outputs)
	return ""
}

// A handover keeps the hold
// Given a loop job whose last beat dispatched the merge job,
// When its successor's first beat runs with what it handed over, tick
// listing the job again,
// Then the job is held, not dispatched again.
func TestLoopHandsItsHoldToItsSuccessor(t *testing.T) {
	calls, _, outputs := heldJob(t, "")
	if calls != ghCall("merge") {
		t.Fatalf("%s: the last loop's beat sent %q; want %q", loopTemplate, calls, ghCall("merge"))
	}
	held := heldOutput(t, outputs)
	if !strings.Contains(held, `"workline merge"`) {
		t.Errorf("%s: the beat hands over %q; want the merge job it dispatched", loopTemplate, held)
	}
	calls, out, _ := heldJob(t, held)
	if calls != "" {
		t.Errorf("%s: the successor's first beat dispatched again %q, handed %s", loopTemplate, calls, held)
	}
	if !strings.Contains(out, "held {") {
		t.Errorf("%s: the successor's first beat does not say the job held:\n%s", loopTemplate, out)
	}
}

// A handed-over hold ends
// Given a hold handed over for a dispatch older than the hold, or none,
// or an unreadable one,
// When the successor's beat finds the job due,
// Then it dispatches it; an unreadable one is said.
func TestLoopHandedHoldEnds(t *testing.T) {
	old := fmt.Sprintf(`[[%d,"workline merge"]]`, time.Now().Unix()-400)
	for _, held := range []string{old, "[]", "", "not json"} {
		calls, out, _ := heldJob(t, held)
		if calls != ghCall("merge") {
			t.Errorf("%s: handed %q, the beat sent %q; want %q:\n%s", loopTemplate, held, calls, ghCall("merge"), out)
		}
		if held == "not json" && !strings.Contains(out, "the holds handed over are unreadable") {
			t.Errorf("%s: an unreadable hold handed over is not said:\n%s", loopTemplate, out)
		}
	}
	// A dispatch held still is kept for the rest of its hold only.
	recent := fmt.Sprintf(`[[%d,"workline merge"]]`, time.Now().Unix()-200)
	if calls, out, _ := heldJob(t, recent); calls != "" {
		t.Errorf("%s: dispatched 200 s before, a hold of 240 s: sent %q:\n%s", loopTemplate, calls, out)
	}
}

// The handover passes the hold
// Given the loop's template,
// When it dispatches its successor,
// Then it passes the beat's held output as the input held, which the
// successor's beat reads.
func TestLoopHandoverPassesTheHold(t *testing.T) {
	wf := readLoop(t, loopTemplate)
	d, _ := wf.On["workflow_dispatch"].(map[string]any)
	inputs, _ := d["inputs"].(map[string]any)
	if _, ok := inputs["held"]; !ok {
		t.Errorf("%s: workflow_dispatch has no input held; the successor gets no hold", loopTemplate)
	}
	if beat := loopStepNamed(t, wf, loopTemplate, "The beat"); beat.Env["HELD"] != "${{ inputs.held }}" {
		t.Errorf("%s: the beat's HELD is %q; want the input held", loopTemplate, beat.Env["HELD"])
	}
	next := loopStepNamed(t, wf, loopTemplate, "The next loop")
	if next.Env["HELD"] != "${{ steps.beat.outputs.held }}" || !strings.Contains(next.Run, `-f held="${HELD:-[]}"`) {
		t.Errorf("%s: the next loop does not pass the beat's held: env %v, run %q", loopTemplate, next.Env, next.Run)
	}
}
