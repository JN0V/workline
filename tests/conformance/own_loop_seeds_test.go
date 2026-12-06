package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// workline's own loop starts the seeds with the line off
// Given workline's own loop in a dry run (the line off on workline
// until V1: the course to V1's record, docs/adr/0078-*.md §6), and a
// tick listing the reconcile and the seeds,
// When the beat runs, then once more at once,
// Then the first beat dispatches the seeds alone, in test.yml, and logs
// the reconcile as `would dispatch`; the notice counts each; the second
// holds the seeds, dispatching nothing.
func TestOwnLoopDispatchesTheSeedsInADryRun(t *testing.T) {
	f := "../../.github/workflows/workline-loop.yml"
	beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
	for _, dispatch := range []string{"", "false"} {
		dir := t.TempDir()
		bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
		for _, d := range []string{bin, tmp} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		calls := filepath.Join(dir, "gh-calls")
		writeExec(t, filepath.Join(bin, "workline"), `#!/bin/bash
echo '[{"job":"reconcile","why":"every tick","key":"workline develop reconcile"},{"job":"seeds","why":"due","key":"workline test seeds"}]'
`)
		writeExec(t, filepath.Join(bin, "gh"), ghLogging(calls))
		out := runBeat(t, beat.Run, dir, bin, tmp, "DISPATCH="+dispatch, "HOLD_SECONDS=120")
		if b, _ := os.ReadFile(calls); strings.TrimSpace(string(b)) != ghCall("seeds") {
			t.Errorf("DISPATCH=%q: the dry run sent %q; want the seeds alone, %q:\n%s", dispatch, b, ghCall("seeds"), out)
		}
		if got := loggedItems(t, out, "would dispatch "); len(got) != 1 || got[0]["job"] != "reconcile" {
			t.Errorf("DISPATCH=%q: the dry run logs %v as would dispatch; want the reconcile alone:\n%s", dispatch, got, out)
		}
		if got := loggedItems(t, out, "dispatched "); len(got) != 1 || got[0]["job"] != "seeds" {
			t.Errorf("DISPATCH=%q: the dry run logs %v dispatched; want the seeds alone:\n%s", dispatch, got, out)
		}
		if !strings.Contains(out, "would have dispatched: workline develop reconcile ×1; dispatched: workline test seeds ×1") {
			t.Errorf("DISPATCH=%q: the notice does not count what was dispatched apart:\n%s", dispatch, out)
		}
		if err := os.Remove(calls); err != nil {
			t.Fatal(err)
		}
		again := runBeatKeeping(t, beat.Run, dir, bin, tmp, "DISPATCH="+dispatch, "HOLD_SECONDS=120")
		if b, _ := os.ReadFile(calls); len(b) > 0 {
			t.Errorf("DISPATCH=%q: the seeds dispatched a beat before are dispatched again: %s", dispatch, b)
		}
		if got := loggedItems(t, again, "held "); len(got) != 1 || got[0]["job"] != "seeds" {
			t.Errorf("DISPATCH=%q: the beat after holds %v; want the seeds:\n%s", dispatch, got, again)
		}
	}
}
