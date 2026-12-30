package conformance

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Given a run judged and kept in the runs folder, When it is applied by its
// folder's name, as the job applying the curator's removal does, Then it is
// applied as by its path; a name no run has writes nothing, and says the
// folder looked in (#3340).
func TestApplyFindsARunByItsName(t *testing.T) {
	roles, err := filepath.Abs("fixtures/roles")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	repo, runs, forgeFile := filepath.Join(dir, "repo"), filepath.Join(dir, "runs"), filepath.Join(dir, "forge.json")
	if err := os.WriteFile(forgeFile, []byte(`{"issues": [], "merge-requests": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", repo}, {"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "chore: start"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	// What the engine prints, then what it says on the error output.
	engine := func(args ...string) (string, error) {
		cmd := exec.Command(engineBin, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "WORKLINE_RUNS_DIR="+runs)
		var said strings.Builder
		cmd.Stderr = &said
		out, err := cmd.Output()
		return string(out) + said.String(), err
	}
	issues := func() string {
		data, err := os.ReadFile(forgeFile)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	out, err := engine("run-role", "proposes-issues", "--roles", roles, "--event", "schedule", "--forge", "fake:"+forgeFile,
		"--no-apply", "--json", "--ai", `cmd:printf '%s\n' '- issue: {title: "Export users", body: "A proposal."}'`)
	var judged struct {
		RunDir string `json:"run-dir"`
	}
	if jerr := json.NewDecoder(strings.NewReader(out)).Decode(&judged); err != nil || jerr != nil || judged.RunDir == "" {
		t.Fatalf("not judged: %v, %v: %s", err, jerr, out)
	}

	out, err = engine("apply", "20260101T000000.000000000-proposes-issues")
	if err == nil || !strings.Contains(out, runs) || strings.Contains(issues(), "Export users") {
		t.Errorf("a name no run has: %v, said %s, the forge %s", err, out, issues())
	}
	if out, err = engine("apply", filepath.Base(judged.RunDir)); err != nil || !strings.Contains(issues(), "Export users") {
		t.Errorf("not applied by its name: %v: %s", err, out)
	}
}
