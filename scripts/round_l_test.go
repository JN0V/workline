package scripts

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeEngine is a round's engine for the drive: `route reconcile` says
// `nothing due` but on the passes moves names for its copy (a pass a
// reconcile call, counted in the copy's folder), `follow` says nothing,
// `issues` prints list as the engine does.
const fakeEngine = `#!/usr/bin/env bash
for a; do [ "$prev" = --repo ] && copy=$(dirname "$a"); prev=$a; done
case "$1 $2" in
  "route reconcile")
    n=$(( $(cat "$copy/n" 2>/dev/null || echo 0) + 1 )); echo "$n" > "$copy/n"
    if [[ " $(cat "$copy/moves") " == *" $n "* ]]; then said="reconcile: 1 issue due, its step run (pass)"
    else said="reconcile: nothing due (3 issues on the line acted on already)"; fi
    printf '{\n  "event": "reconcile",\n  "status": "pass",\n  "summary": "%s"\n}\n' "$said" ;;
  "follow --repo") echo '{}' ;;
  "issues --repo") cat "$copy/list" ;;
  *) exit 64 ;;
esac
`

// round makes a round's folder, prepared as `round-l.sh prepare` leaves
// it, for the copies named, each with its passes that move.
func round(t *testing.T, moves map[string]string, list string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "bin", "workline"), fakeEngine)
	yaml := "candidate: 0123456789\ncopies:\n"
	for _, c := range []string{"cpp", "go"} {
		m, ok := moves[c]
		if !ok {
			continue
		}
		yaml += "  - name: " + c + "\n"
		work := filepath.Join(dir, c, "repo")
		write(t, filepath.Join(work, "README"), c)
		git(t, work, "init", "-q", "-b", "main")
		git(t, work, "add", "-A")
		git(t, work, "commit", "-q", "-m", "c")
		write(t, filepath.Join(dir, c, "moves"), m)
		write(t, filepath.Join(dir, c, "list"), list)
	}
	write(t, filepath.Join(dir, "round.yaml"), yaml)
	return dir
}

func drive(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"round-l.sh", "drive", dir, "--every", "0"}, args...)...)
	cmd.Env = append(os.Environ(), gitEnv()...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(out), exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

// item is a line of `workline issues`, in the engine's own format.
func item(sign string, id int, state, title, labels, more string) string {
	if labels != "" {
		labels = "  [" + labels + "]"
	}
	return fmt.Sprintf("%s%-4d %-7s %s%s%s\n", sign, id, state, title, labels, more)
}

func TestRoundDriveShowsEveryIssueWhateverItsTitle(t *testing.T) {
	long := strings.Repeat("HA: three copies of a long title [x] ", 8)
	list := item("#", 168, "open", long, "workline:to-refine, bug", "") +
		item("#", 167, "open", long, "workline:needs-tests, task", "") +
		item("#", 189, "open", long, "workline:waiting, bug", "") +
		item("!", 3, "open", long, "workline:review", "  (workline/189-ha into main)")
	dir := round(t, map[string]string{"cpp": "1"}, list)
	out, code := drive(t, dir, "--passes", "2")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	want := "#168 open [workline:to-refine, bug]; #167 open [workline:needs-tests, task]; #189 open [workline:waiting, bug]; !3 open [workline:review] (workline/189-ha into main)"
	for _, p := range []string{"pass 1, cpp: " + want + "\n", "pass 2, cpp: " + want + "\n"} {
		if !strings.Contains(out, p) {
			t.Errorf("no line %q in the drive's log:\n%s", p, out)
		}
	}
	if strings.Contains(out, "HA: three") {
		t.Errorf("the titles are printed, a long one hiding the next:\n%s", out)
	}
}

func TestRoundDriveSaysIdlePassesOnce(t *testing.T) {
	// go moves at pass 2: passes 3 to 5 are the first three idle in a row.
	dir := round(t, map[string]string{"cpp": "1", "go": "2"}, item("#", 1, "open", "t", "bug", ""))
	out, code := drive(t, dir, "--passes", "9", "--idle", "3")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	said := "3 passes in a row, 0 s, every copy's reconcile said nothing due"
	if n := strings.Count(out, said); n != 1 {
		t.Fatalf("the idle passes said %d times, want once:\n%s", n, out)
	}
	if !strings.Contains(out, "pass 5: "+said) || !strings.Contains(out, "the drive goes on (--stop-idle would end it here)") {
		t.Errorf("the idle passes not said at pass 5, the drive going on:\n%s", out)
	}
	if !strings.Contains(out, "pass 9, go: ") {
		t.Errorf("the drive did not run its 9 passes:\n%s", out)
	}
}

func TestRoundDriveStopsIdleWithStopIdle(t *testing.T) {
	dir := round(t, map[string]string{"cpp": "1 5"}, item("#", 1, "open", "t", "bug", ""))
	out, code := drive(t, dir, "--passes", "9", "--idle", "2", "--stop-idle")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "pass 3: 2 passes in a row, 0 s, every copy's reconcile said nothing due") ||
		!strings.Contains(out, "--stop-idle: the drive stops, 6 passes not run") {
		t.Errorf("the drive does not say it stops at pass 3:\n%s", out)
	}
	if strings.Contains(out, "pass 4, cpp") {
		t.Errorf("the drive ran on past its idle passes:\n%s", out)
	}
}

func TestRoundDriveCountsAFailedReconcileAsNoIdlePass(t *testing.T) {
	dir := round(t, map[string]string{"cpp": ""}, item("#", 1, "open", "t", "bug", ""))
	engine := filepath.Join(dir, "bin", "workline")
	b, err := os.ReadFile(engine)
	if err != nil {
		t.Fatal(err)
	}
	// Its reconcile fails, each pass: nothing said of it is read as idle.
	write(t, engine, strings.Replace(string(b), `"route reconcile")`, `"route reconcile") exit 1 ;; "never")`, 1))
	out, code := drive(t, dir, "--passes", "4", "--idle", "1", "--stop-idle")
	if code != 1 {
		t.Fatalf("exit %d, want 1 (its steps failed):\n%s", code, out)
	}
	if strings.Contains(out, "nothing due") || !strings.Contains(out, "4 steps failed") {
		t.Errorf("a reconcile that failed is read as an idle pass:\n%s", out)
	}
}
