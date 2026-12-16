package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestCopiesIssues: every issue copies.yaml seeds is held by a replay
// case and by no held-out case, and every issue file reads, with its
// source; so a round is never prepared with a case that is not there,
// nor with one held out.
func TestCopiesIssues(t *testing.T) {
	var defs struct {
		Copies []copyDef `yaml:"copies"`
	}
	if err := yaml.Unmarshal(copiesYAML, &defs); err != nil {
		t.Fatal(err)
	}
	replay, err := issuesOf(filepath.Join("..", "replay"))
	if err != nil {
		t.Fatal(err)
	}
	held, err := issuesOf(filepath.Join("..", "heldout"))
	if err != nil {
		t.Fatal(err)
	}
	if len(replay) == 0 || len(held) == 0 {
		t.Fatalf("%d replay issues, %d held out: the cases are not read", len(replay), len(held))
	}
	for _, c := range defs.Copies {
		if n := len(c.Issues) + len(c.IssueFiles); n != 3 {
			t.Errorf("%s seeds %d issues; Round L asks 3 a copy", c.Name, n)
		}
		for _, id := range c.Issues {
			key := fmt.Sprintf("%s#%d", c.Repo, id)
			if len(replay[key]) == 0 {
				t.Errorf("%s: no replay case holds %s", c.Name, key)
			}
			if len(held[key]) > 0 {
				t.Errorf("%s: %s is held out (%s)", c.Name, key, held[key][0].Case)
			}
		}
		for _, f := range c.IssueFiles {
			if _, err := issueFile(f); err != nil {
				t.Errorf("%s: %v", c.Name, err)
			}
		}
	}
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
