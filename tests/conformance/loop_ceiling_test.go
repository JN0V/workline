package conformance

import (
	"os/exec"
	"path/filepath"
	"os"
	"strings"
	"testing"
)

// The ceiling seen
// Given the loop running, the job token's rate_limit saying a limit of
// 5000 and 1234 calls left,
// When a beat ends,
// Then its log prints the job token's limit and the calls left.
func TestLoopLogsTheJobTokensCeiling(t *testing.T) {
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
	// workline tick says the quota on stderr, read by its own gh api
	// rate_limit (#2611): the beat logs tick's stderr.
	writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\n"+
		"echo \"workline: tick: the job token's quota: $(gh api rate_limit --jq '.resources.core | \"\\(.remaining) of its \\(.limit) core calls left\"')\" >&2\n"+
		"echo '[]'\n")
	// gh api rate_limit answers GitHub's JSON, filtered by --jq when given.
	writeExec(t, filepath.Join(bin, "gh"), `#!/bin/bash
case "$*" in
*rate_limit*)
  json='{"resources":{"core":{"limit":5000,"remaining":1234,"reset":1793539440},"graphql":{"limit":5000,"remaining":5000,"reset":1793539440}},"rate":{"limit":5000,"remaining":1234,"reset":1793539440}}'
  filter=""
  while [ $# -gt 0 ]; do
    if [ "$1" = --jq ] || [ "$1" = -q ]; then filter="$2"; shift; fi
    shift
  done
  if [ -n "$filter" ]; then echo "$json" | jq -r "$filter"; else echo "$json"; fi ;;
esac
`)
	out := runBeat(t, beat.Run, dir, bin, tmp)
	for _, want := range []string{"5000", "1234"} {
		if !strings.Contains(out, want) {
			t.Errorf("the beat's log does not print %s of the job token's rate_limit:\n%s", want, out)
		}
	}
}
