package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRound is a prepared round folder with one copy, cpp, whose engine
// is a fake: it logs each call, lists the issues as `workline issues`
// does, and labels as it would. The copy holds a task and an
// enhancement at workline:proposed, a bug at workline:proposed, an issue
// already accepted, and one still to refine.
func fakeRound(t *testing.T) (dir, calls string) {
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
`
	fake := `#!/usr/bin/env bash
echo "$*" >> "` + calls + `"
case "$1" in
  route|follow) echo '{}' ;;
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

func drive(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"round-l.sh", "drive", dir, "--every", "0"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("drive: %v\n%s", err, out)
	}
	return string(out)
}

// TestRoundDriveAccepts: Given a drive started with --accept, When a
// task and an enhancement show workline:proposed, Then the drive labels
// each workline:accepted at that pass, its log says so and keeps it for
// the scorer; a bug's yes, and one already given, it never gives.
func TestRoundDriveAccepts(t *testing.T) {
	dir, calls := fakeRound(t)
	out := drive(t, dir, "--accept")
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
	dir, calls := fakeRound(t)
	out := drive(t, dir)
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
