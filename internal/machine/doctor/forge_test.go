package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A command forge left in the configuration: Given `forge: cmd:./forge.sh`,
// a forge workline no longer speaks (ADR-0078 §10), When I run
// `workline doctor`, Then it is an error that names the forges to set
// instead, never a forge quietly taken for none.
func TestRunRefusesARemovedCommandForge(t *testing.T) {
	isolate(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte("forge: cmd:./forge.sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []Check
	for _, c := range Run(Options{Repo: repo, RolesDir: rolesDir}).Checks {
		if c.Rule == "forge-unknown" {
			got = append(got, c)
		}
	}
	if len(got) != 1 || got[0].Level != Error {
		t.Fatalf("want one forge-unknown error, got %+v", got)
	}
	for _, w := range []string{"cmd:./forge.sh", "removed", "github", "gitlab", "local"} {
		if !strings.Contains(got[0].Message, w) {
			t.Fatalf("the error should name %q: %s", w, got[0].Message)
		}
	}
}
