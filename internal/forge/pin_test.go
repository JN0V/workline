package forge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRepin(t *testing.T) {
	in := "env:\n  WORKLINE_VERSION: \"v0.9.0\" # pin\n  OTHER: v0.9.0\njobs:\n  x:\n    env:\n      WORKLINE_VERSION: v0.9.0\n"
	want := "env:\n  WORKLINE_VERSION: \"v0.10.0\" # pin\n  OTHER: v0.9.0\njobs:\n  x:\n    env:\n      WORKLINE_VERSION: v0.10.0\n"
	if got := string(Repin([]byte(in), "v0.10.0")); got != want {
		t.Errorf("Repin:\n%s\nwant:\n%s", got, want)
	}
}

// The simulated forge's pin conformance: the latest release read, a
// branch pushed and opened once, a branch ever opened said so.
func TestFakePinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	s := FakeState{Releases: []FakeRelease{{Tag: "v1.0.0", Published: "2026-12-01T00:00:00Z"}, {Tag: "v1.1.0", Published: "2026-12-02T00:00:00Z", Notes: "n"}}}
	data, _ := json.Marshal(s)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &Fake{Path: path}
	r, err := f.LatestRelease()
	if err != nil || r.Tag != "v1.1.0" || r.Notes != "n" {
		t.Fatalf("LatestRelease: %+v, %v", r, err)
	}
	if ever, _ := f.EverOpened("workline-pin/v1.1.0"); ever {
		t.Error("EverOpened before any")
	}
	base, err := f.PushFiles("workline-pin/v1.1.0", "m", map[string]string{"a.yml": "x"})
	if err != nil || base != "main" {
		t.Fatalf("PushFiles: %q, %v", base, err)
	}
	if _, err := f.OpenMergeRequest("workline-pin/v1.1.0", base, "t", "b", false); err != nil {
		t.Fatal(err)
	}
	if err := f.CloseMergeRequest("workline-pin/v1.1.0", "no", "m"); err != nil {
		t.Fatal(err)
	}
	if ever, _ := f.EverOpened("workline-pin/v1.1.0"); !ever {
		t.Error("EverOpened of a closed one: false")
	}
}
