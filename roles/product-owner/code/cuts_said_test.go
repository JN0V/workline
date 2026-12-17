package productowner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Ids past the share's bound are named: Given a share naming more ids
// than are looked for elsewhere in the file, When its mentions are
// written, Then the ids not looked for are named and counted.
func TestMentionsNameTheIdsPastTheBound(t *testing.T) {
	var lines []string
	for i := 1; i <= mentionsIDs+2; i++ {
		lines = append(lines, fmt.Sprintf("- AB-%d: an item", i))
	}
	lines = append(lines, "| AB-1 | done |")
	said, past := mentions(lines, 1, mentionsIDs+2, 1, mentionsIDs+2)
	if past != 2 || !strings.Contains(said, "2 more ids of these lines not looked for here") || !strings.Contains(said, "AB-42") {
		t.Errorf("past %d, said %q", past, said)
	}
}

// Kinds past the weigh-at are left, to say: Given more issues with no
// kind than the kind act's weigh-at, When the light read is planned, Then those
// past it are returned apart.
func TestLightKindsLeavesThePastApart(t *testing.T) {
	var cands []forge.Issue
	for i := 1; i <= 4; i++ {
		cands = append(cands, forge.Issue{ID: i, Title: "t"})
	}
	light, left := lightKinds(cands, nil, record.Act, 3)
	if len(light) != 3 || len(left) != 1 {
		t.Errorf("light %d, left %d: want 3 and 1", len(light), len(left))
	}
}

// Ids of an imported item past the bound are said to the person: Given
// an issue imported from lines naming more ids than are looked for, When
// its lines are given, Then the cut names how many, the lines and the
// file.
func TestWrittenAtSaysTheIdsPastTheBound(t *testing.T) {
	repo := t.TempDir()
	var lines []string
	for i := 1; i <= mentionsIDs+2; i++ {
		lines = append(lines, fmt.Sprintf("- AB-%d: an item", i))
	}
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "docs", "BACKLOG.md"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "backlog"}} {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	is := forge.Issue{ID: 7, Body: fmt.Sprintf("Opened from `docs/BACKLOG.md`, lines 1 to %d by the product-owner role.\n\n<!-- workline:import=docs/BACKLOG.md:0123456789ab -->", mentionsIDs+2)}
	_, _, cut := writtenAt(repo, is, &record.State{}, map[string]bool{"docs/BACKLOG.md": true}, nil)
	if want := fmt.Sprintf("2 ids of lines 1 to %d of `docs/BACKLOG.md`, the item it was imported from, not looked for", mentionsIDs+2); !strings.HasPrefix(cut, want) {
		t.Errorf("cut %q, want it to open %q", cut, want)
	}
	if _, _, cut := writtenAt(repo, forge.Issue{ID: 8, Body: "Opened from `docs/BACKLOG.md`, lines 1 to 3 by the product-owner role.\n\n<!-- workline:import=docs/BACKLOG.md:0123456789ab -->"}, &record.State{}, map[string]bool{"docs/BACKLOG.md": true}, nil); cut != "" {
		t.Errorf("3 ids, said cut: %q", cut)
	}
}
