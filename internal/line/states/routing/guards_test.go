package routing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A guard written 0 is said: Given a project writing max-hops: 0, When
// the line is loaded, Then it is refused, the key and the shipped number
// said, never read as none nor passed over for the shipped one.
func TestGuardWrittenZeroIsSaid(t *testing.T) {
	for _, key := range []string{"max-hops", "max-handoffs", "reconcile-max"} {
		repo := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte("routing:\n  "+key+": 0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(repo); err == nil || !strings.Contains(err.Error(), "routing."+key+": 0 is not taken") {
			t.Errorf("%s: 0 loaded, err %v", key, err)
		}
	}
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte("routing:\n  max-hops: 12\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, err := Load(repo); err != nil || c.MaxHops != 12 {
		t.Errorf("max-hops 12: %+v, %v", c, err)
	}
}
