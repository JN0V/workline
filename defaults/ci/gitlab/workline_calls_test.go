package gitlab

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var scriptKeys = map[string]bool{"script": true, "before_script": true, "after_script": true}

var quotedArg = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'[^']*'`)

// scriptsOf collects, from a parsed template, each command item of every
// script, before_script and after_script, with where it is (file and line).
// A `!reference` is a name for what another job already says: not read.
func scriptsOf(n *yaml.Node, file string, out map[string]string) {
	var items func(v *yaml.Node)
	items = func(v *yaml.Node) {
		if v.Kind == yaml.AliasNode {
			v = v.Alias
		}
		switch v.Kind {
		case yaml.ScalarNode:
			out[fmt.Sprintf("%s:%d", file, v.Line)] = v.Value
		case yaml.SequenceNode:
			if v.Tag == "!reference" {
				return
			}
			for _, c := range v.Content {
				items(c)
			}
		}
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if scriptKeys[n.Content[i].Value] {
				items(n.Content[i+1])
			}
			scriptsOf(n.Content[i+1], file, out)
		}
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, c := range n.Content {
			scriptsOf(c, file, out)
		}
	}
}

// Same on every forge
// Given the GitLab template (defaults/ci/gitlab/workline*.gitlab-ci.yml),
// When the same change to the line's mechanics is built,
// Then it needs no edit to the GitLab template either: every command of
// every job's script is one `workline` command (the image holds the
// engine, the runner the checkout), no test, export, git call, pipe,
// redirect or list of commands written in shell.
func TestGitLabScriptsAreWorklineCalls(t *testing.T) {
	files, _ := filepath.Glob("workline*.gitlab-ci.yml")
	if len(files) == 0 {
		t.Fatal("no GitLab template found")
	}
	found := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		items := map[string]string{}
		scriptsOf(&doc, file, items)
		for where, text := range items {
			found++
			var commands []string
			cur := ""
			for _, line := range strings.Split(text, "\n") {
				line = strings.TrimSpace(line)
				if cur == "" && (line == "" || strings.HasPrefix(line, "#")) {
					continue
				}
				if strings.HasSuffix(line, "\\") {
					cur += strings.TrimSuffix(line, "\\") + " "
					continue
				}
				commands = append(commands, strings.TrimSpace(cur+line))
				cur = ""
			}
			switch {
			case len(commands) != 1:
				t.Errorf("%s: %d shell commands in one script item, not one workline command", where, len(commands))
			case commands[0] != "workline" && !strings.HasPrefix(commands[0], "workline "):
				t.Errorf("%s: the script runs %q, not a workline command", where, commands[0])
			case strings.Contains(commands[0], "$(") || strings.Contains(commands[0], "`"):
				t.Errorf("%s: a command substitution is shell logic: %q", where, commands[0])
			case strings.ContainsAny(quotedArg.ReplaceAllString(commands[0], ""), ";&|<>"):
				t.Errorf("%s: a pipe, a redirect or a list of commands is shell logic: %q", where, commands[0])
			}
		}
	}
	if found == 0 {
		t.Error("no script found in the GitLab templates")
	}
}
