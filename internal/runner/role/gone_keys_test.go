package role

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A role.yaml written before duties.reads, without-ai and
// model.capability left still loads: the engine never read them, and a
// key it does not know is passed over, never refused.
func TestLoadPassesOverGoneKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "r"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "contract: 1\nname: r\nintentions: [patch]\nmodel: {capability: writing, tier: standard}\nduties:\n  reads: [\"**\"]\n  writes: [docs/**]\nwithout-ai: block\n"
	if err := os.WriteFile(filepath.Join(dir, "r", "role.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Load(dir, "r")
	if err != nil {
		t.Fatalf("an old role.yaml is refused: %v", err)
	}
	if r.Model.Tier != "standard" || !slices.Equal(r.Duties.Writes, []string{"docs/**"}) {
		t.Errorf("the keys still read are lost: %+v, %v", r.Model, r.Duties.Writes)
	}
}
