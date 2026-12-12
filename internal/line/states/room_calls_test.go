package states

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// Same work, fewer calls:
// Given the developer's apply job ending on a repository with 62 open
// issues, each in a state whose next state has room, none of them waiting
// for room,
// When it asks the room read (`route reconcile --input reconcile=list
// --input room=true`),
// Then the forge is sent at most a third of the calls a read of every
// open issue's comments and timeline sends (one or more calls an issue):
// 62 / 3, 20 at most.
func TestRoomReadSendsAThirdOfTheCalls(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	cfg := lineConfig(t, "routing: {events: {issue: [tester, developer]}, wip: {ready: 5}}\n")
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	const open = 62
	var issues []forge.FakeItem
	for id := 1; id <= open; id++ {
		issues = append(issues, forge.FakeItem{ID: id, Title: fmt.Sprintf("issue %d", id), Body: "## Need\n\nx\n", Labels: []string{"workline:needs-tests"}})
	}
	data, err := json.Marshal(forge.FakeState{Issues: issues})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "forge.json")
	ops := forge.ReadsLog(file)
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ops, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res := reconcile(&Result{}, cfg, runner.Options{Repo: repo, Forge: "fake:" + file,
		Inputs: map[string]string{ReconcileInput: "list", RoomInput: "true"}})
	logged, _ := os.ReadFile(ops)
	sent := string(logged) // one byte a read
	if len(sent) == 0 {
		t.Fatalf("the room read sent no call to the forge: %q", res.Summary)
	}
	if len(sent) > open/3 {
		t.Errorf("the room read sent %d calls to the forge on %d open issues, want %d at most (a third of one call an issue): %q",
			len(sent), open, open/3, res.Summary)
	}
}
