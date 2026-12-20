package scripts

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// fakeEngine is a round's engine for the drive: `route reconcile` says
// `nothing due` but on the passes moves names for its copy (a pass a
// reconcile call, counted in the copy's folder), its summary followed on
// a pass by what the copy's extra holds for it (`<pass>|<text>` a line),
// `follow` says nothing, `issues` prints list as the engine does.
const fakeEngine = `#!/usr/bin/env bash
for a; do [ "$prev" = --repo ] && copy=$(dirname "$a"); prev=$a; done
case "$1 $2" in
  "route reconcile")
    n=$(( $(cat "$copy/n" 2>/dev/null || echo 0) + 1 )); echo "$n" > "$copy/n"
    if [[ " $(cat "$copy/moves") " == *" $n "* ]]; then said="reconcile: 1 issue due, its step run (pass)"
    else said="reconcile: nothing due (3 issues on the line acted on already)"; fi
    said=$said$(sed -n "s/^$n|//p" "$copy/extra" 2>/dev/null)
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
	return driveIn(t, dir, nil, append([]string{"--every", "0"}, args...)...)
}

// driveIn drives the round with env added to the drive's environment.
func driveIn(t *testing.T, dir string, env []string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"round-l.sh", "drive", dir}, args...)...)
	cmd.Env = append(append(os.Environ(), gitEnv()...), env...)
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
	said := "3 passes in a row over 0 s, every copy's reconcile said nothing due"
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
	if !strings.Contains(out, "pass 3: 2 passes in a row over 0 s, every copy's reconcile said nothing due") ||
		!strings.Contains(out, "--stop-idle: the drive stops, 6 passes not run") {
		t.Errorf("the drive does not say it stops at pass 3:\n%s", out)
	}
	if strings.Contains(out, "pass 4, cpp") {
		t.Errorf("the drive ran on past its idle passes:\n%s", out)
	}
}

// Given idle passes 300 s apart, When the drive says them, Then it says
// the time from the first to the last, five waits for six passes, and one
// pass, or one left, in the singular. A sleep that returns at once stands
// for the waits.
func TestRoundDriveSaysTheIdlePassesSpan(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "sleep"), "#!/bin/sh\nexit 0\n")
	env := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--passes", "8", "--idle", "6"}, "pass 6: 6 passes in a row over 25 min, every copy's reconcile said nothing due"},
		{[]string{"--passes", "2", "--idle", "1", "--stop-idle"}, "pass 1: 1 pass, every copy's reconcile said nothing due: the labels above say what each issue waits on; --stop-idle: the drive stops, 1 pass not run"},
	} {
		dir := round(t, map[string]string{"cpp": ""}, item("#", 1, "open", "t", "bug", ""))
		out, code := driveIn(t, dir, env, append([]string{"--every", "300"}, tc.args...)...)
		if code != 0 || !strings.Contains(out, tc.want) {
			t.Errorf("%v: exit %d, want 0 and %q:\n%s", tc.args, code, tc.want, out)
		}
	}
}

// Given counts written with a leading 0, When the drive reads them, Then
// it takes them in base 10, as a person means them, never as octal.
func TestRoundDriveReadsALeadingZeroInBaseTen(t *testing.T) {
	dir := round(t, map[string]string{"cpp": ""}, item("#", 1, "open", "t", "bug", ""))
	out, code := drive(t, dir, "--passes", "09", "--idle", "08")
	if code != 0 || !strings.Contains(out, "pass 8: 8 passes in a row") || !strings.Contains(out, "pass 9, cpp: ") {
		t.Errorf("--passes 09 --idle 08: exit %d, want 0, said at pass 8, 9 passes run:\n%s", code, out)
	}
}

// Given a copy whose issues cannot be read, or that has none, When a
// pass ends, Then its line says so, never an empty line.
func TestRoundDriveSaysAListNotReadOrEmpty(t *testing.T) {
	dir := round(t, map[string]string{"cpp": "", "go": ""}, "")
	engine := filepath.Join(dir, "bin", "workline")
	b, err := os.ReadFile(engine)
	if err != nil {
		t.Fatal(err)
	}
	failing := `"issues --repo") [ "$(basename "$copy")" = go ] && { echo "workline: the forge is broken" >&2; exit 1; }; cat "$copy/list" ;;`
	write(t, engine, strings.Replace(string(b), `"issues --repo") cat "$copy/list" ;;`, failing, 1))
	out, code := drive(t, dir)
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "pass 1, cpp: no issue nor merge request\n") {
		t.Errorf("an empty list is not said:\n%s", out)
	}
	read := "pass 1, go: its issues not read, exit 1 (read " + filepath.Join(dir, "go", "log")
	if !strings.Contains(out, read) {
		t.Fatalf("a list not read is not said, with its error's file:\n%s", out)
	}
	errs, _ := filepath.Glob(filepath.Join(dir, "go", "log", "*-issues.err"))
	if len(errs) != 1 {
		t.Fatalf("the error kept in %d files, want 1: %v", len(errs), errs)
	}
	if e, err := os.ReadFile(errs[0]); err != nil || !strings.Contains(string(e), "the forge is broken") {
		t.Errorf("the error's file holds %q (%v), want the engine's error", e, err)
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "cpp", "log", "*-issues.err")); len(kept) != 0 {
		t.Errorf("a list read kept its error's file: %v", kept)
	}
}

// Given a reconcile that says nothing due and, after it, moved a stale
// issue back to refine or brought a head up to date, When the drive
// counts its idle passes, Then that pass moved; a late notice alone, which
// moves nothing, leaves it idle.
func TestRoundDriveCountsAnActAfterNothingDueAsAMove(t *testing.T) {
	for _, tc := range []struct {
		extra string
		stop  int
	}{
		{"; 1 stale issue back to refine", 4},
		{"; 2 stale issues back to refine", 4},
		{"; 1 merge-request head with no checks brought up to date with its base", 4},
		{"; late: 5 h 00 min since the last reconcile (2026-12-16T08:00:00Z), over 2 h: a step an event missed waited that long", 2},
	} {
		dir := round(t, map[string]string{"cpp": ""}, item("#", 1, "open", "t", "bug", ""))
		write(t, filepath.Join(dir, "cpp", "extra"), "2|"+tc.extra+"\n")
		out, code := drive(t, dir, "--passes", "5", "--idle", "2", "--stop-idle")
		if code != 0 {
			t.Fatalf("%q: exit %d, want 0:\n%s", tc.extra, code, out)
		}
		if want := fmt.Sprintf("pass %d: 2 passes in a row", tc.stop); !strings.Contains(out, want) {
			t.Errorf("%q at pass 2: no %q in the drive's log:\n%s", tc.extra, want, out)
		}
	}
}

// Given a step that fails each pass, its reconcile or its follow, When
// the drive counts its idle passes, Then none is: what it did is not
// known, so nothing is read as idle that was not said to be.
func TestRoundDriveCountsAFailedStepAsNoIdlePass(t *testing.T) {
	for _, tc := range []struct{ step, was, failing string }{
		{"reconcile", `"route reconcile")`, `"route reconcile") exit 1 ;; "never")`},
		{"follow", `"follow --repo") echo '{}' ;;`, `"follow --repo") exit 1 ;;`},
	} {
		dir := round(t, map[string]string{"cpp": ""}, item("#", 1, "open", "t", "bug", ""))
		engine := filepath.Join(dir, "bin", "workline")
		b, err := os.ReadFile(engine)
		if err != nil {
			t.Fatal(err)
		}
		write(t, engine, strings.Replace(string(b), tc.was, tc.failing, 1))
		out, code := drive(t, dir, "--passes", "4", "--idle", "1", "--stop-idle")
		if code != 1 {
			t.Fatalf("%s fails: exit %d, want 1 (its steps failed):\n%s", tc.step, code, out)
		}
		if strings.Contains(out, "nothing due") || !strings.Contains(out, "4 steps failed") || !strings.Contains(out, "pass 4, cpp: ") {
			t.Errorf("a %s that failed is read as an idle pass:\n%s", tc.step, out)
		}
	}
}

// proposedRound is a prepared round folder with one copy, cpp, whose engine
// is a fake: it logs each call, lists the issues as `workline issues`
// does, and labels as it would. The copy holds a task and an
// enhancement at workline:proposed, a bug at workline:proposed, an issue
// already accepted, and one still to refine; a merge request of the
// bug's and one of the task's. follow prints follow, its JSON.
func proposedRound(t *testing.T, follow string) (dir, calls string) {
	t.Helper()
	dir = t.TempDir()
	calls = filepath.Join(dir, "calls.log")
	repo := filepath.Join(dir, "cpp", "repo")
	if out, err := exec.Command("git", "init", "-q", "-b", "main", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if out, err := exec.Command("git", "-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid",
		"commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	list := `#167  open    Add a sensor  [task, workline:to-refine, workline:draft, workline:proposed]
#168  open    It breaks  [bug, workline:to-refine, workline:proposed]
#189  open    It breaks too  [bug, workline:to-refine]
#3418 open    Add a mode  [enhancement, workline:to-refine, workline:proposed]
#3419 open    Add a flag  [enhancement, workline:proposed, workline:accepted]
!1    open    fix: it breaks  [workline:proposed]  (workline/developer/168 into main)
!2    open    feat: add a sensor  (workline/developer/167 into main)
`
	fake := `#!/usr/bin/env bash
echo "$*" >> "` + calls + `"
case "$1" in
  route) echo '{}' ;;
  follow) printf '%s\n' '` + follow + `' ;;
  issues) if [ "$2" = label ]; then echo "#$3 labelled"; else printf '%s' '` + list + `'; fi ;;
  *) exit 1 ;;
esac
`
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"bin/workline": fake,
		"round.yaml":   "candidate: 0123456789\ncopies:\n  - name: cpp\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir, calls
}

// TestRoundDriveAccepts: Given a drive started with --accept, When a
// task and an enhancement show workline:proposed, Then the drive labels
// each workline:accepted at that pass, its log says so and keeps it for
// the scorer; a bug's yes, and one already given, it never gives.
func TestRoundDriveAccepts(t *testing.T) {
	dir, calls := proposedRound(t, "{}")
	out, code := drive(t, dir, "--accept")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	repo := filepath.Join(dir, "cpp", "repo")
	for _, want := range []string{
		"pass 1, cpp: #167 labelled workline:accepted, the drive's yes (--accept), not a person's",
		"pass 1, cpp: #3418 labelled workline:accepted",
		"pass 1, cpp: #168 waits on a person's yes (workline:proposed, a bug)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the drive's log lacks %q:\n%s", want, out)
		}
	}
	log, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	labelled := []string{}
	for _, l := range strings.Split(string(log), "\n") {
		if strings.HasPrefix(l, "issues label") {
			labelled = append(labelled, l)
		}
	}
	want := []string{
		"issues label 167 --add workline:accepted --repo " + repo,
		"issues label 3418 --add workline:accepted --repo " + repo,
	}
	if strings.Join(labelled, "\n") != strings.Join(want, "\n") {
		t.Errorf("labelled:\n%s\nwant:\n%s", strings.Join(labelled, "\n"), strings.Join(want, "\n"))
	}
	kept, err := os.ReadFile(filepath.Join(dir, "cpp", "log", "accepted.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(kept)), "\n")
	if len(rows) != 2 || !strings.HasSuffix(rows[0], "\t167\t1") || !strings.HasSuffix(rows[1], "\t3418\t1") {
		t.Errorf("accepted.tsv:\n%s\nwant #167 and #3418 at pass 1", kept)
	}
}

// TestRoundDriveWaits: Given a drive started without --accept, When a
// task or an enhancement shows workline:proposed, Then nothing is
// labelled and its pass line says the issue waits on a person's yes.
func TestRoundDriveWaits(t *testing.T) {
	dir, calls := proposedRound(t, "{}")
	out, code := drive(t, dir)
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	for _, want := range []string{
		"pass 1, cpp: #167 waits on a person's yes (workline:proposed)",
		"pass 1, cpp: #3418 waits on a person's yes (workline:proposed)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the drive's log lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "#3419 waits") || strings.Contains(out, "#189 waits") {
		t.Errorf("an issue accepted or not proposed said to wait:\n%s", out)
	}
	log, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "issues label") {
		t.Errorf("labelled with no --accept:\n%s", log)
	}
	if _, err := os.Stat(filepath.Join(dir, "cpp", "log", "accepted.tsv")); err == nil {
		t.Error("accepted.tsv written with no --accept")
	}
}

// waitsAtMerge is follow's JSON, as the engine prints it, saying the
// bug's merge request !1 and the task's !2 wait for a person's yes.
const waitsAtMerge = `{
  "status": "pass",
  "summary": "merge policy (normal)",
  "findings": [
    {
      "rule": "waits-for-a-yes",
      "where": "!1",
      "message": "from the developer branch, but it changes docs: it waits for a yes, the label ` + "`workline:accepted`" + `"
    },
    {
      "rule": "waits-for-a-yes",
      "where": "!2",
      "message": "a task: it waits for a yes, the label ` + "`workline:accepted`" + `"
    }
  ],
  "agent-calls": 0
}`

// TestRoundDriveAcceptsAtMerge: Given a drive started with --accept,
// When follow says a task's merge request waits for a person's yes, Then
// the drive labels it workline:accepted at that pass, its log says so
// and keeps it for the scorer; a bug's merge request it never labels.
func TestRoundDriveAcceptsAtMerge(t *testing.T) {
	dir, calls := proposedRound(t, waitsAtMerge)
	out, code := drive(t, dir, "--accept")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	for _, want := range []string{
		"pass 1, cpp: !2 labelled workline:accepted, the drive's yes (--accept), not a person's",
		"pass 1, cpp: !1 waits on a person's yes (the merge of #168, a bug)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the drive's log lacks %q:\n%s", want, out)
		}
	}
	log, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "issues label !2 --add workline:accepted --repo ") || strings.Contains(string(log), "issues label !1") {
		t.Errorf("want !2 labelled, never !1:\n%s", log)
	}
	kept, err := os.ReadFile(filepath.Join(dir, "cpp", "log", "accepted.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(kept), "\t!2\t1\n") || strings.Contains(string(kept), "!1") {
		t.Errorf("accepted.tsv:\n%s\nwant !2 at pass 1, never !1", kept)
	}
}

// answeredRound is a prepared round folder with one copy, cpp, its
// round.yaml as prepare writes it (yaml.v3): #168 holds its reporter's
// recorded answer, #170 too but closed, #189 none but a wait planned,
// its why reading as a key. Its engine is a fake that lists them, then,
// a moment later, as the engine does in a write of its own, the merge
// requests; shows an issue as <copy>/show-<n> holds it, a later comment
// written after; and keeps each comment's text in <copy>/comments, a
// line each.
func answeredRound(t *testing.T, answer string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	repo := filepath.Join(dir, "cpp", "repo")
	if out, err := exec.Command("git", "init", "-q", "-b", "main", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if out, err := exec.Command("git", "-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid",
		"commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	type wait struct {
		On  string `yaml:"on"`
		Why string `yaml:"why"`
	}
	type seeded struct {
		ID     int      `yaml:"id"`
		Kind   string   `yaml:"kind"`
		Title  string   `yaml:"title"`
		Cases  []string `yaml:"cases,omitempty"`
		Waits  *wait    `yaml:"waits,omitempty"`
		Answer string   `yaml:"answer,omitempty"`
	}
	type copyOf struct {
		Name   string   `yaml:"name"`
		Issues []seeded `yaml:"issues"`
	}
	round, err := yaml.Marshal(struct {
		Candidate string   `yaml:"candidate"`
		Copies    []copyOf `yaml:"copies"`
	}{"0123456789", []copyOf{{"cpp", []seeded{
		{ID: 168, Kind: "bug", Title: "answer: a title that reads as a key", Cases: []string{"developer/dc-240"}, Answer: answer},
		{ID: 170, Kind: "bug", Title: "Closed", Answer: "Not this one."},
		{ID: 189, Kind: "bug", Title: "It breaks too", Waits: &wait{"merge-request", "answer: its recorded merge took a yes"}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	list := "#168  open    It breaks  [bug, workline:to-refine]\n#170  closed  Closed  [bug]\n#189  open    It breaks too  [bug, workline:to-refine]\n"
	requests := "!5  open  fix: it breaks  [workline:developing]  (workline/developer/168 into main)\n!6  open  fix: it breaks too  (workline/developer/189 into main)\n"
	fake := `#!/usr/bin/env bash
for a; do [ "$prev" = --repo ] && copy=$(dirname "$a"); prev=$a; done
case "$1 $2" in
  "route reconcile"|"follow --repo") echo '{}' ;;
  "issues show") cat "$copy/show-$3" 2>/dev/null || echo "It breaks — open"; sleep 0.2; printf '%s\n' '' '---' '' 'A later comment.' ;;
  "issues comment") [ "$4" = --body ] || exit 64; printf '#%s %s\n' "$3" "$5" | tr '\n' ' ' >> "$copy/comments"; echo >> "$copy/comments"; echo "#$3 commented" ;;
  "issues --repo") printf '%s' '` + list + `'; sleep 0.2; printf '%s' '` + requests + `' ;;
  *) exit 64 ;;
esac
`
	write(t, filepath.Join(dir, "bin", "workline"), fake)
	if err := os.Chmod(filepath.Join(dir, "bin", "workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "round.yaml"), string(round))
	return dir
}

// askedShow is `workline issues show` on an issue whose product owner
// asked its reporter a question: its comment ends with the role's mark.
const askedShow = "It breaks — open  [bug, workline:to-refine]\n\nIt breaks.\n\n---\n\n" +
	"Which fix do you want: re-implement the CPU load, or remove it?\n\n<!-- workline:product-owner/ask -->\n"

// TestRoundDriveAnswersAsRecorded: Given a bug whose recorded history
// holds its reporter's answer, its engine writing the list and the issue
// in more than one write, merge requests after the issues as the real
// one does (the drive runs under pipefail), When the drive passes before its product
// owner asked, Then it posts nothing; When the question is open, Then
// the drive posts the answer once, as round.yaml holds it, said on the
// issue to be the drive's, kept in the copy's log; never on a closed
// issue, nor on one with no answer recorded.
func TestRoundDriveAnswersAsRecorded(t *testing.T) {
	answer := "Remove it: nothing replaces it, the reporter's choice."
	dir := answeredRound(t, answer)
	cp := filepath.Join(dir, "cpp")
	if out, code := drive(t, dir); code != 0 || strings.Contains(out, "answered") {
		t.Fatalf("no question asked: exit %d, want 0 and no answer:\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(cp, "comments")); err == nil {
		t.Fatal("an answer posted before the product owner asked")
	}
	for _, n := range []string{"168", "170", "189"} {
		write(t, filepath.Join(cp, "show-"+n), askedShow)
	}
	out, code := drive(t, dir, "--passes", "3")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if want := "pass 1, cpp: #168 answered as its recorded history holds it: the drive's answer, not a person's"; !strings.Contains(out, want) {
		t.Errorf("the drive's log lacks %q:\n%s", want, out)
	}
	comments, err := os.ReadFile(filepath.Join(cp, "comments"))
	if err != nil {
		t.Fatal(err)
	}
	if rows := strings.Split(strings.TrimSpace(string(comments)), "\n"); len(rows) != 1 ||
		!strings.HasPrefix(rows[0], "#168 "+answer+" ") || !strings.Contains(rows[0], "Round L's drive") || strings.Contains(rows[0], "<!--") {
		t.Errorf("the comments posted:\n%s\nwant one, on #168, the answer as recorded, said the drive's in words", comments)
	}
	kept, err := os.ReadFile(filepath.Join(cp, "log", "answered.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if rows := strings.Split(strings.TrimSpace(string(kept)), "\n"); len(rows) != 1 || !strings.HasSuffix(rows[0], "\t168\t1") {
		t.Errorf("answered.tsv:\n%s\nwant #168 at pass 1, once", kept)
	}
}

// judgeForm is the judge's form the meaning scorer reads
// (tests/evaluation/meaning, askerOf), as round-l.sh says it.
const judgeForm = "claude:<model>@<effort> or cmd:<command>"

// fakeRound is a prepared round's folder and a go on the PATH that logs
// each call with the judge it was given, and, for the chain scorer's
// test, writes the summary and one finding, as a round with a reviewer's
// findings would.
func fakeRound(t *testing.T) (round, path, log string) {
	t.Helper()
	round, path = t.TempDir(), t.TempDir()
	log = filepath.Join(path, "go.log")
	if err := os.WriteFile(filepath.Join(round, "round.yaml"), []byte("copies: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	// The judge's check is the meaning scorer's own: run, not logged.
	script := `#!/usr/bin/env bash
if [ "$1 $2 $3" = "run ./tests/evaluation/meaning -check" ]; then exec "` + real + `" "$@"; fi
echo "$* WORKLINE_JUDGE=$WORKLINE_JUDGE" >> "` + log + `"
if [ "$1" = test ]; then
  echo '# Round L' > "$WORKLINE_ROUND/score/summary.md"
  echo '{"arm":"round-l"}' > "$WORKLINE_EVAL_FINDINGS"
fi
`
	if err := os.WriteFile(filepath.Join(path, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return round, path, log
}

func roundL(t *testing.T, path string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"round-l.sh"}, args...)...)
	cmd.Env = append(os.Environ(), "PATH="+path+string(os.PathListSeparator)+os.Getenv("PATH"))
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

// Given round-l.sh with no argument, When it prints its usage, Then the
// judge's form is shown.
func TestRoundLUsageShowsTheJudgesForm(t *testing.T) {
	out, code := roundL(t, "")
	if code != 3 {
		t.Fatalf("exit %d, want 3:\n%s", code, out)
	}
	if !strings.Contains(out, "--judge claude:<model>@<effort> | cmd:<command>") || !strings.Contains(out, judgeForm) {
		t.Errorf("the usage does not show the judge's form %q:\n%s", judgeForm, out)
	}
}

// Given a judge in another form, an unknown effort or a blank command,
// When round-l.sh score starts, Then it refuses at once, naming the form
// and what is allowed, before any test runs.
func TestRoundLRefusesAWrongJudgeEarly(t *testing.T) {
	round, path, log := fakeRound(t)
	for judge, why := range map[string]string{
		"claude:opus": "", "claude": "", "opus": "", "claude:@high": "", "claude:opus@": "", "cmd:": "", "": "",
		"claude:opus@hgih": "(known: none, low, medium, high, xhigh, max)", // an unknown effort
		"cmd: ":            "name the command to run",                      // a blank command
	} {
		out, code := roundL(t, path, "score", round, "--judge", judge)
		if code != 3 || !strings.Contains(out, "refused: --judge "+judge+": "+judgeForm) || !strings.Contains(out, why) || strings.Contains(out, "exit status") {
			t.Errorf("--judge %q: exit %d, want 3 naming the form and %q:\n%s", judge, code, why, out)
		}
	}
	if c := calls(t, log); c != "" {
		t.Errorf("a refused judge ran a scorer:\n%s", c)
	}
	if _, err := os.Stat(filepath.Join(round, "score")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused judge made %s/score: %v", round, err)
	}
}

// Given a judge with two at signs, When round-l.sh score starts, Then
// the script and the meaning scorer give the same answer.
func TestRoundLAnswersAsTheScorer(t *testing.T) {
	round, path, _ := fakeRound(t)
	for _, judge := range []string{"claude:@high@x", "claude:opus@high@x"} {
		out, code := roundL(t, path, "score", round, "--judge", judge)
		check := exec.Command("go", "run", "./tests/evaluation/meaning", "-check", "-judge", judge)
		check.Dir = ".."
		var said strings.Builder
		check.Stderr = &said
		err := check.Run()
		if err == nil || code != 3 || out != "refused: --judge "+judge+": "+strings.TrimSuffix(said.String(), "exit status 1\n") {
			t.Errorf("--judge %q: the script, exit %d:\n%s\nthe scorer, %v:\n%s", judge, code, out, err, said.String())
		}
	}
}

// Given a judge in the form, When round-l.sh score runs, Then the chain
// scorer and the meaning scorer are each given it, and the score ends 0.
func TestRoundLGivesItsJudgeToBothScorers(t *testing.T) {
	for _, judge := range []string{"claude:opus@medium", "cmd:cat"} {
		round, path, log := fakeRound(t)
		out, code := roundL(t, path, "score", round, "--judge", judge)
		if code != 0 {
			t.Fatalf("--judge %q: exit %d, want 0:\n%s", judge, code, out)
		}
		c := calls(t, log)
		if !strings.Contains(c, "-run ^TestRoundChains$ -v ./tests/evaluation/ WORKLINE_JUDGE="+judge+"\n") ||
			!strings.Contains(c, "run ./tests/evaluation/meaning -findings "+round+"/score/findings.jsonl -judge "+judge+" ") {
			t.Errorf("--judge %q: not given to both scorers:\n%s", judge, c)
		}
	}
}

// Given the command the tooling doc shows, When it is run on a prepared
// round, Then the score ends 0: the doc writes the judge as the script
// reads it. Reads the doc as it stands, so it runs where the docs'
// tests do (WORKLINE_DOCS_TESTS=1).
func TestRoundLDocsScoreCommandRuns(t *testing.T) {
	if os.Getenv("WORKLINE_DOCS_TESTS") == "" {
		t.Skip("reads the docs as they stand: run with WORKLINE_DOCS_TESTS=1")
	}
	doc, err := os.ReadFile("../docs/research/rounds-v1-tooling.md")
	if err != nil {
		t.Fatal(err)
	}
	var shown int
	for line := range strings.Lines(string(doc)) {
		args, ok := strings.CutPrefix(strings.TrimSpace(line), "scripts/round-l.sh score ")
		if !ok {
			continue
		}
		shown++
		round, path, _ := fakeRound(t)
		fields := strings.Fields(args)
		fields[0] = round // the doc's folder, a prepared one here
		if out, code := roundL(t, path, append([]string{"score"}, fields...)...); code != 0 {
			t.Errorf("the doc's %q: exit %d, want 0:\n%s", strings.TrimSpace(line), code, out)
		}
	}
	if shown == 0 {
		t.Error("the doc shows no `scripts/round-l.sh score` command")
	}
}
