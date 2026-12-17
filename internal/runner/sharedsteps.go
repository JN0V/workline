package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/role"
	"github.com/JN0V/workline/internal/runner/worktree"
	"go.yaml.in/yaml/v3"
)

// runsSharedPre tells whether the role's pre is the shared one: no built-in
// code and no file of its own, as script chooses it.
func runsSharedPre(r *role.Role) bool {
	if _, ok := contract.Builtins().Step(r.Name, "pre"); ok {
		return false
	}
	_, err := os.Stat(filepath.Join(r.Dir, "pre"))
	return errors.Is(err, fs.ErrNotExist)
}

// sharedPre is the pre of a role that has none: the role's instruction
// is its system prompt (the task only points at it), its cuts are
// listed and its declared skills are loaded. A prompt missing is an
// error naming the file; nothing here judges.
func sharedPre(r *role.Role, env []string) error {
	runDir := envValue(env, "WORKLINE_RUN_DIR")
	if runDir == "" {
		return fmt.Errorf("WORKLINE_RUN_DIR is not set")
	}
	// A role with a prompts/ folder is read under it only, as the other
	// prompts are; one without it, at its root.
	path := filepath.Join(r.Dir, "instruction.md")
	if st, err := os.Stat(filepath.Join(r.Dir, "prompts")); err == nil && st.IsDir() {
		path = filepath.Join(r.Dir, "prompts", "instruction.md")
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("role %q has no instruction.md (looked for %s)", r.Name, path)
	}
	if err := os.MkdirAll(filepath.Join(runDir, "in"), 0o755); err != nil {
		return err
	}
	if len(strings.TrimSpace(string(text))) == 0 {
		return fmt.Errorf("role %q has an empty instruction.md", r.Name)
	}
	// The instruction is said once, in the system prompt: the task only
	// points at it.
	task := "Do what your instruction says.\n"
	given, cuts, err := readInputs(r, env)
	if err != nil {
		return err
	}
	ai := envValue(env, "WORKLINE_AI")
	task += given + leftOut(cuts, ai)
	// The files a cut left out, read where they stand by an agent that
	// reads files: a checkout of the range's head.
	for _, c := range cuts {
		if readsRest(c, ai) {
			if err := worktree.RunTree(envValue(env, "WORKLINE_REPO"), c.head, runDir, agent.ReadTreeDir); err != nil {
				return fmt.Errorf("the files left out of the diff not checked out: %w", err)
			}
			break
		}
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "task.md"), []byte(task), 0o644); err != nil {
		return err
	}
	if len(r.Cuts) > 0 {
		list := strings.Join(r.Cuts, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(runDir, "in", "cuts"), []byte(list), 0o644); err != nil {
			return err
		}
	}
	if err := sayInputCuts(runDir, cuts, ai); err != nil {
		return err
	}
	if len(r.Context.Skills) > 0 {
		list := strings.Join(r.Context.Skills, "\n") + "\n"
		return os.WriteFile(filepath.Join(runDir, "in", "skills"), []byte(list), 0o644)
	}
	return nil
}

// sharedPost is the post of a role that has none: it blocks on nothing
// and applies nothing. What the agent proposed is held to the role's
// intentions and duties.writes by the apply step: invalid (intention
// kinds the role does not declare) and outOfBounds (writes outside
// duties.writes), which refuse and apply nothing.
func sharedPost(env []string) (int, error) {
	runDir := envValue(env, "WORKLINE_RUN_DIR")
	if runDir == "" {
		return 0, fmt.Errorf("WORKLINE_RUN_DIR is not set")
	}
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		return 0, err
	}
	// An answer the engine refused whole is a block, so the answer is
	// asked for again as a role's own post blocks it (`promote-after`).
	if why := envValue(env, "WORKLINE_AGENT_REFUSED"); why != "" {
		data, _ := yaml.Marshal(map[string]string{"status": "block", "summary": "the agent's proposal was refused: " + why})
		return 1, os.WriteFile(filepath.Join(runDir, "out", "verdict.yaml"), data, 0o644)
	}
	return 0, os.WriteFile(filepath.Join(runDir, "out", "verdict.yaml"), []byte("status: pass\n"), 0o644)
}
