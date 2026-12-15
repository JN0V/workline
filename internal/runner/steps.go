package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/role"
)

// Self is the engine's binary a role's scripts run (WORKLINE_BIN): this
// one, or the one a test built when the line runs in its process (the
// line simulator, docs/adr/0063-every-open-issue-is-due-waiting-or-done.md).
var Self = func() string { self, _ := os.Executable(); return self }

func scriptEnv(runDir, roleName string, o Options) []string {
	ai := o.AI
	if ai == "" {
		ai = "none"
	}
	self := Self()
	env := append(os.Environ(),
		"WORKLINE_RUN_DIR="+runDir,
		"WORKLINE_EVENT="+o.Event,
		"WORKLINE_AI="+ai,
		"WORKLINE_ROLE="+roleName,
		"WORKLINE_BIN="+self,
		"WORKLINE_ROLES_DIR="+o.RolesDir,
	)
	if n := record.TierFactor(o.Inputs[inputname.SizeTierInput]); n > 1 { // its issue's size tier (docs/adr/0064-size-is-a-target-not-a-wall.md)
		env = append(env, fmt.Sprintf("%s=%d", role.SizeFactorEnv, n))
	}
	if o.aiWaits != "" { // the agent set aside, a draft (DraftInput)
		env = append(env, "WORKLINE_AI_WAITS="+o.aiWaits)
	}
	if o.Forge != "" && o.Forge != "none" {
		env = append(env, "WORKLINE_FORGE="+o.Forge) // what the role may write to
	}
	env = append(env, "WORKLINE_REPO="+o.Repo)
	if rng := o.Inputs["range"]; rng != "" {
		env = append(env, "WORKLINE_RANGE="+rng)
	}
	if o.Target != nil && o.Forge != "" && o.Forge != "none" { // where a comment would go
		env = append(env, fmt.Sprintf("WORKLINE_TARGET=%s:%d", o.Target.Kind, o.Target.ID))
	}
	return env
}

// phase says in CI's job log which step of a role's run starts: a run
// that hangs says where it was (#1197). Outside CI, nothing.
func phase(role, step string) {
	if forge.InCI() != "" {
		fmt.Fprintf(os.Stderr, "workline: %s: %s (%s UTC)\n", role, step, time.Now().UTC().Format("15:04:05"))
	}
}

// script runs roles/<name>/<step> in the repository and returns its exit code.
//
// Each step on its own, the role's built-in code runs first, else its
// file, else the shared one (docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md, §1): a file beside built-in code is
// not run.
func script(r *role.Role, step, repo string, env []string) (int, error) {
	if s, ok := contract.Builtins().Step(r.Name, step); ok {
		phase(r.Name, step)
		// Apart, as `workline builtin <role> pre|post`: its own
		// process, environment and folder, a crash its own. In this
		// process only where the engine is a test binary, which has no
		// such command.
		self := Self()
		if self == "" {
			return 0, fmt.Errorf("%s of role %q: the engine's own path is unknown, its built-in code cannot run apart", step, r.Name)
		}
		if !strings.HasSuffix(self, ".test") {
			cmd := exec.Command(self, "builtin", r.Name, step)
			cmd.Dir, cmd.Env = repo, env
			cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
			err := cmd.Run()
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				return exitErr.ExitCode(), nil
			}
			if err != nil {
				return 0, fmt.Errorf("%s: %w", step, err)
			}
			return 0, nil
		}
		return inProcess(s, repo, env), nil
	}
	path := filepath.Join(r.Dir, step)
	if _, err := os.Stat(path); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return 0, fmt.Errorf("%s of role %q cannot be read: %w", step, r.Name, err)
		}
		switch step {
		case "pre":
			return 0, sharedPre(r, env)
		case "post":
			return sharedPost(env)
		}
		return 0, fmt.Errorf("role %q has no %s script", r.Name, step)
	}
	phase(r.Name, step)
	cmd := exec.Command(path)
	cmd.Dir, cmd.Env = repo, env
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	if err != nil {
		return 0, fmt.Errorf("%s: %w", step, err)
	}
	return 0, nil
}

var inProcessMu sync.Mutex

// inProcess runs a built-in step as `workline builtin <role> pre|post`
// would: in repo, with env as the process's environment, both put back
// after.
func inProcess(s contract.Step, repo string, env []string) int {
	inProcessMu.Lock()
	defer inProcessMu.Unlock()
	was := os.Environ()
	defer func() {
		os.Clearenv()
		for _, kv := range was {
			if k, v, ok := strings.Cut(kv, "="); ok {
				_ = os.Setenv(k, v) // best effort: the process's own environment
			}
		}
	}()
	os.Clearenv()
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			if err := os.Setenv(k, v); err != nil {
				return 1
			}
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "built-in step: cannot read the working folder: %v\n", err)
		return 1
	}
	if err := os.Chdir(repo); err != nil {
		fmt.Fprintf(os.Stderr, "built-in step: cannot enter %s: %v\n", repo, err)
		return 1
	}
	defer func() { _ = os.Chdir(wd) }()
	return s(os.Getenv("WORKLINE_RUN_DIR"), repo)
}

// envValue is the value of name in env, the last one set.
func envValue(env []string, name string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], name+"="); ok {
			return v
		}
	}
	return ""
}
