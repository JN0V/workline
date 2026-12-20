package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// TestCopiesIssues: every issue copies.yaml seeds is held by a replay
// case or read from its issue file, with its source, and none by a
// held-out case; so a round is never prepared with a case that is not
// there, nor with one held out.
func TestCopiesIssues(t *testing.T) {
	defs, replay, held := copies(t)
	for _, c := range defs {
		if n := len(c.Issues) + len(c.IssueFiles); n != 3 {
			t.Errorf("%s seeds %d issues; Round L asks 3 a copy", c.Name, n)
		}
		if _, err := seedsOf(c, ".", replay, held); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
	}
}

// TestSeedsAskNoLiveForge: no body a copy seeds asks for a check on a
// live forge, which a round's local forge cannot do: the go copy's
// #2077 and #2143 recorded "Run on a clone of DomoticsCore and
// TraceGlass" and "check on a sandbox", and their developers left the
// chains open on them. Their issue files drop those lines, the replay
// cases still read them as recorded, and still score the chains.
func TestSeedsAskNoLiveForge(t *testing.T) {
	asks := []string{"run on a clone of", "sandbox"}
	recorded := map[int]bool{}
	defs, replay, held := copies(t)
	for _, c := range defs {
		seeds, err := seedsOf(c, ".", replay, held)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		for _, is := range seeds {
			for _, a := range asks {
				if strings.Contains(strings.ToLower(is.Body), a) {
					t.Errorf("%s #%d asks %q, which a local forge cannot do", c.Name, is.ID, a)
				}
			}
			if c.Repo != "JN0V/workline" || is.ID != 2077 && is.ID != 2143 {
				continue
			}
			if len(is.Cases) == 0 {
				t.Errorf("%s #%d keeps no replay case: its chain would no longer be scored", c.Name, is.ID)
			}
			cs := replay[fmt.Sprintf("%s#%d", c.Repo, is.ID)]
			for _, a := range asks {
				recorded[is.ID] = recorded[is.ID] || len(cs) > 0 && strings.Contains(strings.ToLower(cs[0].Body), a)
			}
		}
	}
	for _, id := range []int{2077, 2143} {
		if !recorded[id] {
			t.Errorf("#%d: not seeded, or its replay case no longer reads the body as recorded", id)
		}
	}
}

// copies are copies.yaml's, with the issues the replay and held-out
// cases hold.
func copies(t *testing.T) (defs []copyDef, replay, held map[string][]caseIssue) {
	t.Helper()
	var f struct {
		Copies []copyDef `yaml:"copies"`
	}
	if err := yaml.Unmarshal(copiesYAML, &f); err != nil {
		t.Fatal(err)
	}
	replay, err := issuesOf(filepath.Join("..", "replay"))
	if err != nil {
		t.Fatal(err)
	}
	if held, err = issuesOf(filepath.Join("..", "heldout")); err != nil {
		t.Fatal(err)
	}
	if len(replay) == 0 || len(held) == 0 {
		t.Fatalf("%d replay issues, %d held out: the cases are not read", len(replay), len(held))
	}
	return f.Copies, replay, held
}

// TestLineConfigAskWait: the config prepare writes on a copy holds the
// product owner's acts.ask.wait at askWait, short enough for a drive,
// the project's own settings of the role kept beside it.
func TestLineConfigAskWait(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	own := "roles:\n  product-owner:\n    settings:\n      autonomy: normal\n      acts: {ask: {max: 2}}\nmerge: {autonomy: cautious}\n"
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := lineConfig(repo, t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Forge string `yaml:"forge"`
		Merge struct {
			Autonomy string `yaml:"autonomy"`
		} `yaml:"merge"`
		Roles struct {
			ProductOwner struct {
				Settings struct {
					Autonomy string `yaml:"autonomy"`
					Acts     struct {
						Ask struct {
							Max  int    `yaml:"max"`
							Wait string `yaml:"wait"`
						} `yaml:"ask"`
					} `yaml:"acts"`
				} `yaml:"settings"`
			} `yaml:"product-owner"`
		} `yaml:"roles"`
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	po := cfg.Roles.ProductOwner.Settings
	if po.Acts.Ask.Wait != askWait {
		t.Errorf("roles.product-owner.settings.acts.ask.wait is %q, want %q:\n%s", po.Acts.Ask.Wait, askWait, data)
	}
	if po.Acts.Ask.Max != 2 || po.Autonomy != "normal" {
		t.Errorf("the project's own product-owner settings are lost:\n%s", data)
	}
	if cfg.Forge != "local" || cfg.Merge.Autonomy != "normal" {
		t.Errorf("forge %q, merge autonomy %q: want local and normal:\n%s", cfg.Forge, cfg.Merge.Autonomy, data)
	}
}

// TestLineConfigKeepsOwnLines: Given a copy whose config holds a
// flow-style line and a comment, When prepare writes the round's
// settings into it, Then both are still there as written, and the
// round's settings are set: the go copy's own test reads its nightly
// line with a regexp.
func TestLineConfigKeepsOwnLines(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	own := "routing:\n  # The nightly at the time its cron had.\n  timed:\n    reconcile: {gap: 15}\n    nightly: {at: \"17 2 * * *\"}\n"
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := lineConfig(repo, t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), own) {
		t.Errorf("the project's own lines are not kept as written:\n%s", data)
	}
	var cfg struct {
		Forge string `yaml:"forge"`
		Roles struct {
			ProductOwner struct {
				Settings struct {
					Acts struct {
						Ask struct {
							Wait string `yaml:"wait"`
						} `yaml:"ask"`
					} `yaml:"acts"`
				} `yaml:"settings"`
			} `yaml:"product-owner"`
		} `yaml:"roles"`
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Forge != "local" || cfg.Roles.ProductOwner.Settings.Acts.Ask.Wait != askWait {
		t.Errorf("the round's settings are not set:\n%s", data)
	}
}

// TestLineConfigAutonomy: Given a copy whose config sets no autonomy,
// When prepare writes its line, Then its product owner readies an issue,
// a bug too, with no person's yes; Given a copy whose config sets its
// own product owner level, at the top or in the role, Then that level is
// kept.
func TestLineConfigAutonomy(t *testing.T) {
	po, err := role.Load(filepath.Join("..", "..", "..", "roles"), "product-owner")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, own string
		set       map[string]any
		level     string
	}{
		{name: "none", level: "normal"},
		{name: "copy's top level", set: map[string]any{"autonomy": "cautious"}, level: "cautious"},
		{name: "project's role setting", own: "roles:\n  product-owner:\n    settings: {autonomy: cautious}\n", level: "cautious"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			if tc.own != "" {
				if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(tc.own), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := lineConfig(repo, t.TempDir(), tc.set); err != nil {
				t.Fatal(err)
			}
			cfg, err := role.LoadProjectConfig(repo)
			if err != nil {
				t.Fatal(err)
			}
			s := po.MergedSettings(cfg)
			if level, _ := role.LevelOf(s, "autonomy"); level != tc.level {
				t.Errorf("the product owner's level is %q, want %q", level, tc.level)
			}
			acts, _ := s["acts"].(map[string]any)
			ready, _ := acts["ready"].(map[string]any)
			if proposes := ready["mode"] == "propose"; proposes != (tc.level == "cautious") {
				t.Errorf("acts.ready.mode is %v at %s", ready["mode"], tc.level)
			}
		})
	}
}

// TestDoctorSays: Given a copy whose test command does not run on HEAD,
// or is not set, When prepare reads its doctor, Then its line says so,
// naming doctor.txt, not "ok"; Given one whose doctor warns only on a
// lint tool it lacks, Then it stays "ok"; Given a doctor that blocks or
// whose report is unread, Then that is said, the test command's too.
func TestDoctorSays(t *testing.T) {
	report := func(checks string) []byte {
		return []byte(`{"status": "pass", "summary": "2 warnings: some checks do not run", "checks": [` +
			`{"area": "machine", "rule": "tool-missing", "where": "ktlint", "level": "warn", "message": "ktlint is not on your PATH"},` + checks + `]}`)
	}
	exit1 := &exec.ExitError{}
	for _, tc := range []struct {
		name   string
		report []byte
		err    error
		want   string // "ok", or what the line holds
	}{
		{"test command does not run", report(`{"area": "repository", "rule": "test-command-fails", "where": "tester", "level": "warn",
			"message": "the test command ` + "`./gradlew --console=plain testDebugUnitTest`" + ` does not run on HEAD: … [JAVA_COMPILER]"}`), nil, "test-command-fails"},
		{"test command not set", report(`{"area": "repository", "rule": "test-command-missing", "where": "tester", "level": "warn", "message": "no test-command is set"}`), nil, "test-command-missing"},
		{"lint tool only", report(`{"area": "repository", "rule": "test-command-runs", "where": "tester", "level": "ok", "message": "the test command runs on HEAD"}`), nil, "ok"},
		{"blocks", []byte(`{"status": "block", "summary": "1 problem, 0 warnings", "checks": []}`), exit1, "1 problem, 0 warnings"},
		{"blocks, test command does not run", []byte(`{"status": "block", "summary": "1 problem, 1 warning", "checks": [` +
			`{"area": "repository", "rule": "test-command-fails", "where": "tester", "level": "warn", "message": "does not run on HEAD"}]}`), exit1, "test-command-fails"},
		{"unread", nil, errors.New("exit status 2"), "exit status 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := doctorSays(tc.report, tc.err)
			if tc.want == "ok" {
				if got != "ok" {
					t.Errorf("doctor: %s, want ok", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) || !strings.Contains(got, "doctor.txt") {
				t.Errorf("doctor: %s, want it naming %s and doctor.txt", got, tc.want)
			}
		})
	}
}

// TestKotlinNeedsCompiler: Given the kotlin copy on a machine with no
// Java compiler, When prepare reads its needs, Then javac is missing on
// this machine.
func TestKotlinNeedsCompiler(t *testing.T) {
	var defs struct {
		Copies []copyDef `yaml:"copies"`
	}
	if err := yaml.Unmarshal(copiesYAML, &defs); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(defs.Copies, func(c copyDef) bool { return c.Name == "kotlin" })
	if i < 0 {
		t.Fatal("copies.yaml holds no kotlin copy")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ANDROID_HOME", t.TempDir())
	if got := missing(defs.Copies[i].Needs); !slices.Contains(got, "javac") {
		t.Errorf("missing on a machine with no Java compiler: %v, want javac", got)
	}
}
