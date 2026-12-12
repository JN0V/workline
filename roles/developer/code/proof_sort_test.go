package developer

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/contract"
)

// A pending case is not counted by pending.txt alone, the base not run:
// the other reds stay, unsorted, a Draft (#2487).
func TestPendingCaseNotCountedTheBaseNotRun(t *testing.T) {
	const pendingCase = "github.com/JN0V/workline/tests/conformance.TestConformance/routing/ready-overlap-gone-wait-said"
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{pendingCase, "T.other"}, Exit: "exit status 1"},
		contract.TestOutcome{}, &verdict.Finding{Rule: "report-missing", Where: "base", Message: "no report"})
	repo := gitRepo(t, map[string]string{
		"src/lib.go":                    "package lib\n",
		"tests/conformance/pending.txt": "# pending\nrouting/ready-overlap-gone-wait-said\n",
	})
	p, _ := Prove(repo, "HEAD", []intent.Intention{{Kind: "patch", Value: libDiff}}, nil, nil, Settings{PendingFile: "tests/conformance/pending.txt"})
	if p.Result != devmark.Red || !slices.Equal(p.Red, []string{"T.other"}) || !slices.Equal(p.Pending, []string{pendingCase}) || p.Unsorted == "" {
		t.Fatalf("got %+v, want T.other red unsorted, the pending case apart", p)
	}
	// Only the pending case red: green, the base not needed.
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{pendingCase}, Exit: "exit status 1"},
		contract.TestOutcome{}, &verdict.Finding{Rule: "report-missing", Where: "base", Message: "no report"})
	if p, _ := Prove(repo, "HEAD", []intent.Intention{{Kind: "patch", Value: libDiff}}, nil, nil, Settings{PendingFile: "tests/conformance/pending.txt"}); p.Result != devmark.Green {
		t.Fatalf("got %+v, want green: its only red is a pending case", p)
	}
}

// A proof with no code of its own (a merge the engine proves) is not
// sorted: the base it would run is the same tree.
func TestNoPatchesNotSorted(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"}, nil)
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	p, _ := Prove(repo, "HEAD", nil, nil, nil, Settings{})
	if p.Result != devmark.Red || !slices.Equal(p.Red, []string{"T.base"}) || len(p.OnBase) > 0 {
		t.Fatalf("got %+v, want red, unsorted by the base", p)
	}
}

// A project that sets no pending-file has no pending test: workline's
// own path is never read for it (D2 of the audit).
func TestNoPendingFileNoPendingCase(t *testing.T) {
	const pendingCase = "github.com/JN0V/workline/tests/conformance.TestConformance/routing/ready-overlap-gone-wait-said"
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{pendingCase}, Exit: "exit status 1"},
		contract.TestOutcome{}, &verdict.Finding{Rule: "report-missing", Where: "base", Message: "no report"})
	repo := gitRepo(t, map[string]string{
		"src/lib.go":                    "package lib\n",
		"tests/conformance/pending.txt": "# pending\nrouting/ready-overlap-gone-wait-said\n",
	})
	p, _ := Prove(repo, "HEAD", []intent.Intention{{Kind: "patch", Value: libDiff}}, nil, nil, Settings{})
	if p.Result != devmark.Red || len(p.Pending) > 0 {
		t.Fatalf("got %+v, want its red counted: no pending-file set", p)
	}
}

// A line its branch adds to the pending-file, main's tip not listing
// it, does not count: its agent never makes its own red test pending.
func TestPendingLineOnlyOnItsBranchCounted(t *testing.T) {
	const pendingCase = "github.com/JN0V/workline/tests/conformance.TestConformance/routing/ready-overlap-gone-wait-said"
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{pendingCase}, Exit: "exit status 1"},
		contract.TestOutcome{}, &verdict.Finding{Rule: "report-missing", Where: "base", Message: "no report"})
	repo := gitRepo(t, map[string]string{
		"src/lib.go":                    "package lib\n",
		"tests/conformance/pending.txt": "# pending\n",
	})
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("switch", "-q", "-c", "workline/developer/3")
	if err := os.WriteFile(filepath.Join(repo, "tests/conformance/pending.txt"), []byte("# pending\nrouting/ready-overlap-gone-wait-said\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-q", "-am", "test: its own red listed pending")
	p, _ := Prove(repo, "HEAD", []intent.Intention{{Kind: "patch", Value: libDiff}}, nil, nil, Settings{PendingFile: "tests/conformance/pending.txt"})
	if p.Result == devmark.Green || len(p.Pending) > 0 {
		t.Fatalf("got %+v, want its red counted: only its branch lists it pending", p)
	}
}
