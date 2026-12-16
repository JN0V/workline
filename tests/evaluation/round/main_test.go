package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
