// Package seams holds the seam tests, one per handover between two roles
// or units of the line: each one plays the real sequence across them,
// through the interfaces they expose, on the fake or the local forge,
// with no agent (docs/spec/seams.md).
package seams

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"

	// The real roles join the engine's registry in their init(), as the
	// binary links them (roles/builtin.go).
	_ "github.com/JN0V/workline/roles"
)

// rolesDir is this tree's roles, the ones the engine runs here.
var rolesDir string

func TestMain(m *testing.M) {
	// No machine's git config, no shell's repository, no CI's variables:
	// every git call here and in the engine finds its own repository.
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "WORKLINE_") || strings.HasPrefix(name, "GIT_") || name == "CI" || name == "GITHUB_ACTIONS" || name == "GITLAB_CI" {
			_ = os.Unsetenv(name)
		}
	}
	dir, err := os.MkdirTemp("", "workline-seams-")
	if err != nil {
		panic(err)
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CEILING_DIRECTORIES": os.TempDir(),
		"GIT_AUTHOR_NAME": "Fixture", "GIT_AUTHOR_EMAIL": "fixture@example.invalid",
		"GIT_COMMITTER_NAME": "Fixture", "GIT_COMMITTER_EMAIL": "fixture@example.invalid",
		"XDG_CONFIG_HOME": filepath.Join(dir, "config"), "WORKLINE_MODELS_SEEN": filepath.Join(dir, "models-seen.yaml"),
	} {
		_ = os.Setenv(k, v)
	}
	rolesDir, _ = filepath.Abs(filepath.Join("..", "..", "roles"))
	// The engine runs a role's built-in steps with its own binary: one
	// built from this tree, not this test's.
	bin := filepath.Join(dir, "workline")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/workline").CombinedOutput(); err != nil {
		panic(fmt.Sprintf("the engine: %v\n%s", err, out))
	}
	runner.Self = func() string { return bin }
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// world is one seam's project: its clone, with its remote beside it.
type world struct {
	t    *testing.T
	repo string
}

// newWorld is a project with one commit on main, its config given, and
// origin, a bare remote the roles' branches are pushed to.
func newWorld(t *testing.T, config string) *world {
	t.Helper()
	work := t.TempDir()
	w := &world{t: t, repo: filepath.Join(work, "repo")}
	if err := os.MkdirAll(w.repo, 0o755); err != nil {
		t.Fatal(err)
	}
	w.git("init", "-q", "-b", "main")
	w.write(".workline/config.yaml", config)
	w.git("add", ".")
	w.git("commit", "-q", "-m", "chore: the project")
	w.git("init", "-q", "--bare", filepath.Join(work, "origin.git"))
	w.git("remote", "add", "origin", filepath.Join(work, "origin.git"))
	return w
}

// git runs git in the world's clone, and gives what it printed.
func (w *world) git(args ...string) string {
	w.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", w.repo, "-c", "core.hooksPath=" + os.DevNull}, args...)...).CombinedOutput()
	if err != nil {
		w.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// write writes a file of the clone, its folders made.
func (w *world) write(path, content string) {
	w.t.Helper()
	p := filepath.Join(w.repo, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// fake is a fake forge holding s, on the world's clone, and its spec.
func (w *world) fake(s forge.FakeState) (*forge.Fake, string) {
	w.t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		w.t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(w.repo), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		w.t.Fatal(err)
	}
	return &forge.Fake{Path: path, Repo: w.repo}, "fake:" + path
}
