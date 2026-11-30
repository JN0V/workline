package github

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// runStep is a step of a workline template that runs shell.
type runStep struct {
	where string // file, job and step
	run   string
}

// shellSteps reads every `run:` step of the line's own templates
// (defaults/ci/github/workline-*.yml), each with where it is.
func shellSteps(t *testing.T) []runStep {
	t.Helper()
	files, _ := filepath.Glob("workline-*.yml")
	if len(files) == 0 {
		t.Fatal("no workline-*.yml template found")
	}
	var out []runStep
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Jobs map[string]struct {
				Steps []struct {
					Name string `yaml:"name"`
					ID   string `yaml:"id"`
					Run  string `yaml:"run"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &w); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for job, j := range w.Jobs {
			for i, s := range j.Steps {
				if s.Run == "" {
					continue
				}
				label := fmt.Sprintf("step %d", i+1)
				if s.Name != "" {
					label = fmt.Sprintf("step %d %q", i+1, s.Name)
				} else if s.ID != "" {
					label = fmt.Sprintf("step %d (%s)", i+1, s.ID)
				}
				out = append(out, runStep{where: file + " " + job + " " + label, run: s.Run})
			}
		}
	}
	return out
}

var quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'[^']*'`)

// oneCallOrWhy returns why a step's shell is not one `workline` command
// (comments and blank lines aside, a line continued by `\` being one
// line), and "" when it is exactly that.
func oneCallOrWhy(script string) string {
	var commands []string
	cur := ""
	for _, line := range strings.Split(script, "\n") {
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
	if len(commands) != 1 {
		return fmt.Sprintf("%d shell commands, not one", len(commands))
	}
	cmd := commands[0]
	if cmd != "workline" && !strings.HasPrefix(cmd, "workline ") {
		return fmt.Sprintf("it runs %q, not a workline command", cmd)
	}
	if strings.Contains(cmd, "$(") || strings.Contains(cmd, "`") {
		return "a command substitution is shell logic"
	}
	if strings.ContainsAny(quoted.ReplaceAllString(cmd, ""), ";&|<>") {
		return "a pipe, a redirect or a list of commands is shell logic"
	}
	return ""
}

// Logic in the engine
// Given a change to when or how a role step starts,
// When it is built,
// Then it changes engine code and its tests, and no workflow file: no
// run step of a template holds a decision (if, case, loop, test, list
// of commands, exit), which is what such a change would edit. It reads
// the templates the project ships (defaults/ci/github/workline-*.yml).
func TestRoleStepLogicIsNotInShell(t *testing.T) {
	decision := regexp.MustCompile(`(^|[\s;&|(])(if|then|elif|else|fi|case|esac|while|until|for|exit)\b|\[\[?\s|&&|\|\|`)
	for _, s := range shellSteps(t) {
		var code []string
		for _, line := range strings.Split(s.run, "\n") {
			if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "#") {
				code = append(code, quoted.ReplaceAllString(l, `""`))
			}
		}
		if m := decision.FindString(strings.Join(code, "\n")); m != "" {
			t.Errorf("%s: the shell decides (%q): that belongs in the engine", s.where, strings.TrimSpace(m))
		}
	}
}

// A workflow is a call
// Given any of workline's own workflows (the templates the project ships,
// defaults/ci/github/workline-*.yml),
// When I read a job,
// Then each step that runs shell is one `workline` command: the engine is
// set up by a step that uses an action, not by shell, and no decision,
// pipe, redirect or list of commands is written in shell.
func TestEveryRunStepIsOneWorklineCall(t *testing.T) {
	calls := 0
	for _, s := range shellSteps(t) {
		calls++
		if why := oneCallOrWhy(s.run); why != "" {
			t.Errorf("%s: %s", s.where, why)
		}
	}
	if calls == 0 {
		t.Error("no run step found in the templates")
	}
}
