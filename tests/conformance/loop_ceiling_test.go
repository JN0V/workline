package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The beat relays tick's stderr
// Given the loop running, workline tick ending its stderr on the job
// token's quota line (#2611),
// When a beat ends,
// Then the beat's log holds that line as tick printed it.
//
// The quota line itself, its words and its reading, is guarded by
// cmd/workline's tick tests and the engine's conformance cases: this
// stub prints a fixed line, so this test guards only that the loop
// relays it.
func TestLoopRelaysTicksStderr(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	f := "../../defaults/ci/github/workline-loop.yml"
	beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
	dir := t.TempDir()
	bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
	for _, d := range []string{bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const line = "workline: tick: the job token's quota: 1234 of its 5000 core calls left (24%); the quota resets at 2026-11-01 14:04 UTC"
	writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\n"+
		"echo \""+line+"\" >&2\n"+
		"echo '[]'\n")
	// The loop reads no rate_limit of its own any more: a gh asked for
	// it says so in the log, which this test refuses.
	writeExec(t, filepath.Join(bin, "gh"), `#!/bin/bash
case "$*" in
*rate_limit*) echo "the loop read rate_limit itself" ;;
esac
`)
	out := runBeat(t, beat.Run, dir, bin, tmp)
	if !strings.Contains(out, line) {
		t.Errorf("the beat's log does not relay tick's stderr line %q:\n%s", line, out)
	}
	if strings.Contains(out, "the loop read rate_limit itself") {
		t.Errorf("the loop still reads the job token's rate_limit itself, beside tick's line:\n%s", out)
	}
}
