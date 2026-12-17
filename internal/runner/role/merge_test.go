package role

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/count"
)

func settings(t *testing.T, src string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(src), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMergeSettings(t *testing.T) {
	defaults := `
issues-per-run: 8
acts:
  refine: {mode: act, max: 5}
  ask: {mode: act, max: 3, rounds: 3}
  close-obsolete: {mode: act, max: 3, exempt: [pinned, security]}
budgets: {doc-lines: 200, card-words: {min: 80, max: 400}}
types: [feat, fix]
`
	for _, tc := range []struct{ name, over, want string }{
		{"nothing set", ``, defaults},
		{"one act kind keeps the others",
			`acts: {refine: {mode: propose}}`,
			`
issues-per-run: 8
acts:
  refine: {mode: propose, max: 5}
  ask: {mode: act, max: 3, rounds: 3}
  close-obsolete: {mode: act, max: 3, exempt: [pinned, security]}
budgets: {doc-lines: 200, card-words: {min: 80, max: 400}}
types: [feat, fix]
`},
		{"a list replaced whole, a scalar replaced",
			`{types: [docs], issues-per-run: 2, acts: {close-obsolete: {exempt: [wontfix]}}}`,
			`
issues-per-run: 2
acts:
  refine: {mode: act, max: 5}
  ask: {mode: act, max: 3, rounds: 3}
  close-obsolete: {mode: act, max: 3, exempt: [wontfix]}
budgets: {doc-lines: 200, card-words: {min: 80, max: 400}}
types: [docs]
`},
		{"three levels deep",
			`budgets: {card-words: {max: 600}}`,
			`
issues-per-run: 8
acts:
  refine: {mode: act, max: 5}
  ask: {mode: act, max: 3, rounds: 3}
  close-obsolete: {mode: act, max: 3, exempt: [pinned, security]}
budgets: {doc-lines: 200, card-words: {min: 80, max: 600}}
types: [feat, fix]
`},
		{"a null removes the key, a new key is added",
			`{acts: {ask: null, split: {mode: off}}, budgets: {card-words: null}, history: [x]}`,
			`
issues-per-run: 8
acts:
  refine: {mode: act, max: 5}
  close-obsolete: {mode: act, max: 3, exempt: [pinned, security]}
  split: {mode: off}
budgets: {doc-lines: 200}
types: [feat, fix]
history: [x]
`},
		{"a map over a scalar replaces it, a scalar over a map too",
			`{issues-per-run: {a: 1}, budgets: 3}`,
			`
issues-per-run: {a: 1}
acts:
  refine: {mode: act, max: 5}
  ask: {mode: act, max: 3, rounds: 3}
  close-obsolete: {mode: act, max: 3, exempt: [pinned, security]}
budgets: 3
types: [feat, fix]
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := settings(t, defaults)
			got := MergeSettings(d, settings(t, tc.over))
			if want := settings(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("got  %v\nwant %v", got, want)
			}
			if !reflect.DeepEqual(d, settings(t, defaults)) {
				t.Errorf("the defaults were changed: %v", d)
			}
		})
	}
}

func TestMergeSettingsNullInANewMap(t *testing.T) {
	d := settings(t, `{acts: {refine: {mode: act}}, budgets: 3}`)
	got := MergeSettings(d, settings(t, `{acts: {split: {mode: off, max: null}}, budgets: {doc-lines: 9, x: null}}`))
	want := settings(t, `{acts: {refine: {mode: act}, split: {mode: off}}, budgets: {doc-lines: 9}}`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestMergeSettingsSharesNothing(t *testing.T) {
	d := settings(t, `{acts: {refine: {mode: act}}, types: [feat], budgets: {card-words: {min: 1}}}`)
	o := settings(t, `{history: [x], derive: {a: b}}`)
	got := MergeSettings(d, o)
	got["acts"].(map[string]any)["refine"].(map[string]any)["mode"] = "off"
	got["types"].([]any)[0] = "fix"
	got["budgets"].(map[string]any)["card-words"].(map[string]any)["min"] = 2
	got["history"].([]any)[0] = "y"
	got["derive"].(map[string]any)["a"] = "c"
	if !reflect.DeepEqual(d, settings(t, `{acts: {refine: {mode: act}}, types: [feat], budgets: {card-words: {min: 1}}}`)) {
		t.Errorf("the defaults were changed: %v", d)
	}
	if !reflect.DeepEqual(o, settings(t, `{history: [x], derive: {a: b}}`)) {
		t.Errorf("the project's settings were changed: %v", o)
	}
}

func TestMergedSettingsWithoutProjectSettings(t *testing.T) {
	r := &Role{Name: "committer", Settings: map[string]any{"subject-chars": 72}}
	got := r.MergedSettings(&ProjectConfig{})
	if !reflect.DeepEqual(got, map[string]any{"subject-chars": 72}) {
		t.Errorf("got %v", got)
	}
}

func TestMergedSettingsLevel(t *testing.T) {
	r := &Role{Name: "po", Settings: settings(t, `
autonomy: normal
acts:
  rename: {mode: act, max: 5}
  split: {mode: act, max: 2}
`), Levels: map[string]map[string]map[string]any{"autonomy": {
		"cautious":     settings(t, `acts: {rename: {mode: propose}, split: {mode: propose}}`),
		"enterprising": settings(t, `acts: {rename: {max: 10}}`),
	}}}
	project := func(src string) *ProjectConfig {
		var c ProjectConfig
		if err := yaml.Unmarshal([]byte("roles: {po: {settings: "+src+"}}"), &c); err != nil {
			t.Fatal(err)
		}
		return &c
	}
	for _, tc := range []struct{ name, over, want, level string }{
		{"the default level lays nothing", `{}`,
			`{autonomy: normal, acts: {rename: {mode: act, max: 5}, split: {mode: act, max: 2}}}`,
			`{autonomy: normal, acts: {rename: {mode: act, max: 5}, split: {mode: act, max: 2}}}`},
		{"a level is laid over the defaults", `{autonomy: cautious}`,
			`{autonomy: cautious, acts: {rename: {mode: propose, max: 5}, split: {mode: propose, max: 2}}}`,
			`{autonomy: normal, acts: {rename: {mode: propose, max: 5}, split: {mode: propose, max: 2}}}`},
		{"the project's own setting over the level", `{autonomy: cautious, acts: {rename: {mode: act}}}`,
			`{autonomy: cautious, acts: {rename: {mode: act, max: 5}, split: {mode: propose, max: 2}}}`,
			`{autonomy: normal, acts: {rename: {mode: propose, max: 5}, split: {mode: propose, max: 2}}}`},
		{"enterprising", `{autonomy: enterprising}`,
			`{autonomy: enterprising, acts: {rename: {mode: act, max: 10}, split: {mode: act, max: 2}}}`,
			`{autonomy: normal, acts: {rename: {mode: act, max: 10}, split: {mode: act, max: 2}}}`},
		{"a level the role does not have lays nothing", `{autonomy: bold}`,
			`{autonomy: bold, acts: {rename: {mode: act, max: 5}, split: {mode: act, max: 2}}}`,
			`{autonomy: normal, acts: {rename: {mode: act, max: 5}, split: {mode: act, max: 2}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := r.MergedSettings(project(tc.over))
			level := got[ByLevel]
			delete(got, ByLevel)
			delete(got, LevelFrom)
			if own, want := got[ProjectSet], settings(t, tc.over); !reflect.DeepEqual(own, want) && len(want) > 0 {
				t.Errorf("project-set: got %v, want %v", own, want)
			}
			delete(got, ProjectSet)
			if want := settings(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
			if want := settings(t, tc.level); !reflect.DeepEqual(level, want) {
				t.Errorf("by level: got %v, want %v", level, want)
			}
		})
	}
}

// The level's precedence (ADR-0060, §3): the role's own setting, then the
// project's default when the role has that level, then the role's own
// default; each said where it comes from. A role with no levels takes
// nothing from the project's default.
func TestMergedSettingsProjectDefault(t *testing.T) {
	r := &Role{Name: "po", Settings: settings(t, `{autonomy: normal, max: 1}`),
		Levels: map[string]map[string]map[string]any{"autonomy": {
			"cautious": settings(t, `{max: 0}`), "normal": {}, "enterprising": settings(t, `{max: 5}`)}}}
	for _, tc := range []struct {
		name, config, level, from string
		max                       int
	}{
		{"nothing set", `{}`, "normal", FromRoleDefault, 1},
		{"the project's default", `{autonomy: enterprising}`, "enterprising", FromProjectDefault, 5},
		{"the role's own over the default", `{autonomy: enterprising, roles: {po: {settings: {autonomy: cautious}}}}`, "cautious", FromRoleSetting, 0},
		{"a default the role lacks", `{autonomy: bold}`, "normal", FromRoleDefault, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var c ProjectConfig
			if err := yaml.Unmarshal([]byte(tc.config), &c); err != nil {
				t.Fatal(err)
			}
			got := r.MergedSettings(&c)
			level, from := LevelOf(got, "autonomy")
			if level != tc.level || from != tc.from || got["max"] != tc.max {
				t.Errorf("got %s (%s), max %v; want %s (%s), max %d", level, from, got["max"], tc.level, tc.from, tc.max)
			}
		})
	}
	plain := &Role{Name: "committer", Settings: map[string]any{"subject-chars": 72}}
	if got := plain.MergedSettings(&ProjectConfig{Autonomy: "enterprising"}); !reflect.DeepEqual(got, map[string]any{"subject-chars": 72}) {
		t.Errorf("a role with no levels took the project's default: %v", got)
	}
}

// Two settings picking levels that set the same field: laid in the order
// of the settings' names, the same on every run.
func TestMergedSettingsTwoLevelsInOrder(t *testing.T) {
	r := &Role{Name: "po", Settings: settings(t, `{autonomy: normal, pace: slow, max: 1}`),
		Levels: map[string]map[string]map[string]any{
			"autonomy": {"enterprising": settings(t, `{max: 5}`)},
			"pace":     {"fast": settings(t, `{max: 9}`)},
		}}
	var c ProjectConfig
	if err := yaml.Unmarshal([]byte("roles: {po: {settings: {autonomy: enterprising, pace: fast}}}"), &c); err != nil {
		t.Fatal(err)
	}
	for range 20 { // a map's order changes from run to run: the result does not
		if got := r.MergedSettings(&c)["max"]; got != 9 {
			t.Fatalf("max %v, want 9: pace laid after autonomy", got)
		}
	}
}

// A listed pack's test paths are the tester's under the project's own,
// over the role's defaults (ADR-0065).
func TestPackDefaultsUnderProject(t *testing.T) {
	r := &Role{Name: "tester", Settings: map[string]any{"test-paths": []any{}, "test-command": ""}}
	c := &ProjectConfig{PackDefaults: map[string]map[string]any{"tester": {"test-paths": []any{"**/*_test.go"}}}}
	if got := r.MergedSettings(c)["test-paths"]; fmt.Sprint(got) != "[**/*_test.go]" {
		t.Errorf("the pack's: %v", got)
	}
	c.Roles = map[string]struct {
		Settings map[string]any    `yaml:"settings"`
		Enforce  map[string]string `yaml:"enforce"`
	}{"tester": {Settings: map[string]any{"test-paths": []any{"spec/**"}}}}
	if got := r.MergedSettings(c)["test-paths"]; fmt.Sprint(got) != "[spec/**]" {
		t.Errorf("the project's wins: %v", got)
	}
}

// Given the reviewer's role.yaml declaring specs-per-run, kind pace,
// unit specs, range 1 to 20, 5 in its settings, When the engine loads
// the role, Then the count is read with its kind, unit and range; and
// When a project sets specs-per-run, Then its value is read, the same
// key it overrides. A count of kind `size` refuses the role, the count
// and the kinds allowed named.
func TestLoadReadsCountsAndTheProjectsValue(t *testing.T) {
	dir := t.TempDir()
	write := func(kind string) {
		t.Helper()
		body := "contract: 1\nname: r\nintentions: [note]\nsettings: {specs-per-run: 5}\n" +
			"counts:\n  specs-per-run: {kind: " + kind + ", unit: specs, range: [1, 20], past: the rest waits a run}\n"
		if err := os.MkdirAll(filepath.Join(dir, "r"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "r", "role.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pace")
	r, err := Load(dir, "r")
	if err != nil {
		t.Fatal(err)
	}
	d := r.Counts["specs-per-run"]
	if d.Kind != count.Pace || d.Unit != "specs" || !reflect.DeepEqual(d.Range, []int{1, 20}) {
		t.Errorf("declared as %+v", d)
	}
	var c ProjectConfig
	if err := yaml.Unmarshal([]byte("roles: {r: {settings: {specs-per-run: 12}}}"), &c); err != nil {
		t.Fatal(err)
	}
	s, err := count.Load(r.Counts, r.MergedSettings(&c), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Int("specs-per-run"); v != 12 {
		t.Errorf("the project's value read as %d, want 12", v)
	}
	write("size")
	_, err = Load(dir, "r")
	if err == nil || !strings.Contains(err.Error(), "specs-per-run") || !strings.Contains(err.Error(), "reading, pace, indicator, guard") {
		t.Errorf("a count of kind size: %v", err)
	}
}

// Given a role.yaml whose own specs-per-run is 30, out of its range 1 to
// 20, When the engine loads it, Then the role is refused, the count and
// its range named: a project's value out of its range is run with, the
// role's own is a defect of the role.
func TestLoadRefusesItsOwnCountOutOfRange(t *testing.T) {
	dir := t.TempDir()
	body := "contract: 1\nname: r\nintentions: [note]\nsettings: {specs-per-run: 30}\n" +
		"counts:\n  specs-per-run: {kind: pace, unit: specs, range: [1, 20], past: the rest waits a run}\n"
	if err := os.MkdirAll(filepath.Join(dir, "r"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "r", "role.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir, "r")
	if err == nil || !strings.Contains(err.Error(), "its own specs-per-run: 30 is out of its range, 1 to 20 specs") {
		t.Errorf("its own count out of its range: %v", err)
	}
}
