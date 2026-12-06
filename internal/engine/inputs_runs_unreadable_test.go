package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/role"
)

// With no forge, run records that cannot be read are an error, never said
// to be no run in the last 7 days.
func TestInputsRunsUnreadableRecordsNoForge(t *testing.T) {
	env, _ := lineInputsEnv(t, forge.FakeState{})
	env = env[:1] // no forge
	// A runs folder that is a file: its records cannot be read.
	base := filepath.Join(t.TempDir(), "runs")
	if err := os.WriteFile(base, []byte("not a folder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(forge.RunsDirEnv, base)
	out, _, err := readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err == nil {
		t.Fatalf("unreadable run records read with no error: %q", out)
	}
	if !strings.Contains(err.Error(), "not reachable") {
		t.Errorf("the error does not say the records are not reachable: %v", err)
	}
	if strings.Contains(out, "No run in the last 7 days") {
		t.Errorf("unreadable run records said to be no run: %q", out)
	}
}
