package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/agent"
)

// feedback is what the agent is told of a refusal: each finding, a line,
// where it is when its message does not say it.
func feedback(fs []verdict.Finding) string {
	// Findings of one rule and one message are said once, their places
	// listed: 132 tests green on the base, each its own line, made a
	// re-ask of 113,919 characters (the tester's 12-11 held-out run).
	type group struct {
		rule, message string
		where         []string
	}
	var groups []*group
	for _, f := range fs {
		where := f.Where
		if where != "" && strings.Contains(f.Message, where) {
			where = ""
		}
		i := slices.IndexFunc(groups, func(g *group) bool { return g.rule == f.Rule && g.message == f.Message })
		if i < 0 || where == "" || len(groups[i].where) == 0 {
			groups = append(groups, &group{rule: f.Rule, message: f.Message})
			i = len(groups) - 1
		}
		if where != "" {
			groups[i].where = append(groups[i].where, where)
		}
	}
	var fb strings.Builder
	for _, g := range groups {
		if len(g.where) > 0 {
			fmt.Fprintf(&fb, "- %s, %s: %s\n", g.rule, strings.Join(g.where, ", "), g.message)
		} else {
			fmt.Fprintf(&fb, "- %s: %s\n", g.rule, g.message)
		}
	}
	return fb.String()
}

// readyNextAsk readies the run for its agent's next answer, told feedback:
// its last one kept as name.yaml and name-answer.txt, post's verdict gone.
func readyNextAsk(runDir, feedback, name string) error {
	out := filepath.Join(runDir, "out")
	_ = os.Remove(filepath.Join(out, agent.DeltaFile)) // whole, unless the caller says delta
	if err := os.WriteFile(filepath.Join(out, "feedback.md"), []byte(feedback), 0o644); err != nil {
		return err
	}
	_ = os.Rename(filepath.Join(out, "intentions.yaml"), filepath.Join(out, name+".yaml"))
	_ = os.Rename(filepath.Join(out, "agent-answer.txt"), filepath.Join(out, name+"-answer.txt"))
	_ = os.Remove(filepath.Join(out, "verdict.yaml"))
	_ = os.Remove(filepath.Join(out, "judge.yaml"))
	return nil
}

// laidOver lays the agent's answer to a delta re-ask over the answer
// refused (role.ReAskDelta), in out/intentions.yaml, before anything reads
// it; an answer that does not read is left as it is, said as unread.
func laidOver(runDir string) error {
	name := agent.Delta(runDir)
	if name == "" {
		return nil
	}
	out := filepath.Join(runDir, "out")
	_ = os.Remove(filepath.Join(out, agent.DeltaFile))
	prev, err := intent.Read(filepath.Join(out, filepath.Base(name)))
	if err != nil {
		return nil // nothing to lay it over: read as it came
	}
	next, err := intent.Read(filepath.Join(out, "intentions.yaml"))
	if err != nil {
		return nil
	}
	return intent.Write(filepath.Join(out, "intentions.yaml"), overDelta(prev, next))
}

// overDelta is prev with next laid over it: a patch replaces those of
// prev that touch its files; a covers entry, the one of its scenario; any
// other proposal is added, unless prev holds it already.
func overDelta(prev, next []intent.Intention) []intent.Intention {
	out := slices.Clone(prev)
	scenario := func(in intent.Intention) string {
		m, _ := in.Value.(map[string]any)
		sc, _ := m["scenario"].(string)
		return strings.ToLower(strings.TrimSpace(sc))
	}
	for _, n := range next {
		switch n.Kind {
		case "patch":
			files := intent.PatchFiles(n.Value)
			out = slices.DeleteFunc(out, func(p intent.Intention) bool {
				return p.Kind == "patch" && slices.ContainsFunc(intent.PatchFiles(p.Value), func(f string) bool { return slices.Contains(files, f) })
			})
			if m, ok := n.Value.(map[string]any); ok && m["file"] != nil {
				content, has := m["content"]
				if text, _ := content.(string); has && strings.TrimSpace(text) == "" {
					continue // a file with no content: its patch dropped from the answer
				}
			}
		case "covers":
			out = slices.DeleteFunc(out, func(p intent.Intention) bool { return p.Kind == "covers" && scenario(p) == scenario(n) })
		default:
			if slices.ContainsFunc(out, func(p intent.Intention) bool { return p.Kind == n.Kind && reflect.DeepEqual(p.Value, n.Value) }) {
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

// unreadFeedback is what the agent is told when nothing of its answer read:
// why, of each of its answers that read not at all, the first first. A
// retry told only its last reason loses the first one, the cause (#2092).
func unreadFeedback(whys ...string) string {
	if len(whys) == 1 {
		return "- agent-invalid-output: " + whys[0] + "\n\nNothing of that answer could be read: send it again as valid YAML. " +
			agent.BlockScalars + "\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "None of your %d answers could be read, each for its reason, the first first:\n\n", len(whys))
	for i, why := range whys {
		fmt.Fprintf(&b, "- agent-invalid-output, answer %d: %s\n", i+1, why)
	}
	b.WriteString("\nMend each of them, the first one too: send your answer again as valid YAML. " + agent.BlockScalars + "\n")
	return b.String()
}
