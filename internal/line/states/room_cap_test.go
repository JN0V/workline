package states

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// The room read caps the steps that would start at reconcile-max, not the
// one more issue a state reads only to say it waits (#2378): with
// reconcile-max 2, Tests' two issues first in the backlog's order, Ready
// with room for one, the ready issue behind them, Doing with room, is
// still read and woken.
func TestRoomReadCapsOnlyTheStepsThatStart(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	cfg := lineConfig(t, "routing: {events: {issue: [tester, developer]}, wip: {ready: 2, doing: 1}, reconcile-max: 2}\n")
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	issues := []forge.Issue{
		{ID: 1, Title: "Add", Body: "## Need\n\nx\n", Labels: []string{"workline:needs-tests"}},
		{ID: 2, Title: "Subtract", Body: "## Need\n\nx\n", Labels: []string{"workline:needs-tests"}},
		{ID: 3, Title: "Multiply", Body: "## Need\n\nx\n", Labels: []string{"workline:ready"}},
	}
	data, err := json.Marshal(map[string]any{"issues": issues})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	issuesFile, bin := filepath.Join(dir, "issues.json"), filepath.Join(dir, "forge.sh")
	if err := os.WriteFile(issuesFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncase \"$WORKLINE_FORGE_OPERATION\" in\n" +
		"issues) cat '" + issuesFile + "' ;;\ncomments) echo '{\"comments\": []}' ;;\n*) echo '{}' ;;\nesac\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	res := reconcile(&Result{}, cfg, runner.Options{Repo: repo, Forge: "cmd:" + bin,
		Inputs: map[string]string{ReconcileInput: "list", RoomInput: "true"}})
	if !slices.Contains(res.Due, 3) {
		t.Errorf("#3, its next state Doing with room, not woken: due %v, %q", res.Due, res.Summary)
	}
	if len(res.Due) > cfg.ReconcileMax {
		t.Errorf("%d steps due, past reconcile-max %d: %v", len(res.Due), cfg.ReconcileMax, res.Due)
	}
}
