package role

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/count"
)

// A size tier multiplies the size targets alone, int or float64 as YAML
// and JSON read them; 0, no cap, stays 0; the rest is left as it is.
func TestTiered(t *testing.T) {
	in := map[string]any{"ai-max-tokens": 300000, "code-lines-max": float64(1500), "size-indicator-lines": 0, "ai-max-seconds": 600, "ai-max-turns": 40}
	got := Tiered(in, 2)
	want := map[string]any{"ai-max-tokens": 600000, "code-lines-max": float64(3000), "size-indicator-lines": 0, "ai-max-seconds": 600, "ai-max-turns": 40}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v (%T), want %v (%T)", k, got[k], got[k], v, v)
		}
	}
	if _, ok := got["code-bytes-max"]; ok {
		t.Error("a setting not set was added")
	}
	if in["ai-max-tokens"] != 300000 {
		t.Error("the settings given were changed")
	}
	if same := Tiered(in, 1); same["ai-max-tokens"] != 300000 {
		t.Error("factor 1 changed a setting")
	}
}

// Given a role whose size-indicator-lines says `tier`, range 1 to 5000,
// 1500 in its settings, and a size tier of 4, When its process reads
// in/settings.json as the engine writes it, the factor applied, Then the
// count is 6000, as when the factor is applied at load; and a count whose
// `tier` disagrees with what a tier multiplies refuses the role.
func TestCountsReadTheTieredSettings(t *testing.T) {
	dir := t.TempDir()
	write := func(counts string) {
		t.Helper()
		body := "contract: 1\nname: r\nintentions: [note]\nsettings: {size-indicator-lines: 1500, specs-per-run: 5}\ncounts:\n" + counts
		if err := os.MkdirAll(filepath.Join(dir, "r"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "r", "role.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("  size-indicator-lines: {kind: reading, unit: lines, range: [1, 5000], tier: true, past: the rest named}\n")
	r, err := Load(dir, "r")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(Tiered(r.MergedSettings(&ProjectConfig{}), 4))
	if err != nil {
		t.Fatal(err)
	}
	var inSettings map[string]any
	if err := json.Unmarshal(data, &inSettings); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name           string
		settings       map[string]any
		apply, applied int
	}{{"in/settings.json", inSettings, 1, 4}, {"at load", r.MergedSettings(&ProjectConfig{}), 4, 1}} {
		s, err := count.Load(r.Counts, c.settings, c.apply, c.applied)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if v, _ := s.Int("size-indicator-lines"); v != 6000 {
			t.Errorf("%s: read %d, want 6000", c.name, v)
		}
	}
	for counts, want := range map[string]string{
		"  specs-per-run: {kind: pace, unit: specs, tier: true, past: the rest waits a run}\n": "count specs-per-run: tier, but a size tier multiplies only ai-max-tokens",
		"  size-indicator-lines: {kind: reading, unit: lines, past: the rest named}\n":         "count size-indicator-lines: a size tier multiplies it, say tier: true",
	} {
		write(counts)
		if _, err := Load(dir, "r"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", strings.TrimSpace(counts), err, want)
		}
	}
}
