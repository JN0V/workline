package steer

// The guard: the files a change to which is never trusted to its own
// run — the CI's workflows, `.workline/`, a gate's definition, what
// CODEOWNERS lists, the agent files —, the rule the developer is held
// to whatever the issue's Scope (docs/adr/0054-the-developer-takes-a-
// ready-issue-to-a-pull-request.md, "Never, whatever the Scope") and
// the engine applies at merge. Read here, by every role that needs it:
// the developer's bounds, the tester's task and proof (#2483).

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/pathglob"
)

// CIFiles are the files and folders a CI runs from: GitHub's workflows
// and actions, GitLab's pipeline, workline's own settings and gates.
var CIFiles = []string{".workline", ".github/workflows", ".github/actions", ".gitlab-ci.yml", ".gitlab/ci"}

// The rules of the guard, as a refusal names them.
const (
	GateFile     = "gate-file"     // the CI's, workline's config, a gate's script or config
	SteeringFile = "steering-file" // what CODEOWNERS lists, an agent file
	GuardUnread  = "bounds-unread" // the guard could not be read: every file held
)

// Guard is the guard read at a commit.
type Guard struct {
	// Gates are the gates' files (GateFiles).
	Gates []string
	// Steer says whether a path never merges alone (Files); nil, none.
	Steer func(string) bool
	// Unread is why the gates or the steering files could not be read:
	// every file is held then, rather than one let past.
	Unread error
	repo   string
	at     string
}

// ReadGuard reads the guard at the commit at: the gates' files, the files
// that never merge alone; "" reads the gates in the checkout, the
// steering files at HEAD.
func ReadGuard(repo, at string) Guard {
	g := Guard{repo: repo, at: at}
	g.Gates, g.Unread = GateFiles(repo, at)
	tip := at
	if tip == "" {
		tip = "HEAD"
	}
	if s, err := Files(repo, tip); err != nil {
		g.Unread = errors.Join(g.Unread, fmt.Errorf("the files that steer agents: %w", err))
	} else {
		g.Steer = func(p string) bool { return s(p) != "" }
	}
	return g
}

// Rule is the guard's rule holding p, a path in the repository: GateFile,
// GuardUnread when the guard could not be read, SteeringFile; "" for any
// other file, and for a path out of the repository.
func (g Guard) Rule(p string) string {
	p = path.Clean(filepath.ToSlash(p))
	switch {
	case p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p):
		return "" // no file of the repository: the caller's to refuse
	case under(p, CIFiles) || under(p, g.Gates):
		return GateFile
	case g.Unread != nil:
		return GuardUnread
	case g.Steer != nil && g.Steer(p) || Agent(p):
		return SteeringFile
	}
	return ""
}

// Listed are the files the guard holds, written for a person or an agent
// to read, a folder with its trailing `/`: the CI's, the gates', what
// CODEOWNERS lists or, with none, the pages agents are told to read,
// then the agent files. Nil, with the error, when the
// guard could not be read.
func (g Guard) Listed() ([]string, error) {
	if g.Unread != nil {
		return nil, g.Unread
	}
	var out []string
	for _, f := range append(append([]string(nil), CIFiles...), g.Gates...) {
		if g.kind(f) == "dir" || g.kind(f) == "" && path.Ext(f) == "" {
			f += "/"
		}
		out = append(out, f)
	}
	tip := g.at
	if tip == "" {
		tip = "HEAD"
	}
	listed, err := Listed(g.repo, tip)
	if err != nil {
		return nil, err
	}
	return append(append(out, listed...), agentFiles), nil
}

// agentFiles says the agent files, held by their name wherever they are.
const agentFiles = "AGENTS.md, CLAUDE.md, GEMINI.md, copilot-instructions.md, in any folder"

func (g Guard) kind(p string) string { return kindAt(g.repo, g.at, p) }

// under says whether p is one of roots or in one of them, or matches one
// that is a pattern.
func under(p string, roots []string) bool {
	for _, r := range roots {
		r = path.Clean(r)
		if strings.ContainsAny(r, "*?[") && pathglob.Match(r, p) {
			return true
		}
		if r != "." && (p == r || strings.HasPrefix(p, r+"/")) {
			return true
		}
	}
	return false
}

// GateFiles are the files a gate's checks run or read their config from,
// as .workline/config.yaml declares them: a word of a check's command
// that is a file of the repository, and its `config`. A config that
// cannot be read is an error: no gate's file is known then. At rev, a
// commit, they are read there, never in the checkout; "" reads the
// checkout.
func GateFiles(repo, rev string) ([]string, error) {
	var cfg struct {
		Gates map[string]struct {
			Checks []struct {
				Run    string   `yaml:"run"`
				Config []string `yaml:"config"`
			} `yaml:"checks"`
		} `yaml:"gates"`
	}
	data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml"))
	if rev != "" {
		data, err = readAt(repo, rev, ".workline/config.yaml")
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf(".workline/config.yaml: %w", err)
	}
	var out []string
	for _, g := range cfg.Gates {
		for _, c := range g.Checks {
			for _, f := range c.Config {
				if f, ok := repoPath(f); ok {
					out = append(out, f)
				}
			}
			for _, w := range strings.Fields(c.Run) {
				w = strings.Trim(w, `"'`)
				if kindAt(repo, rev, w) == "file" {
					if f, ok := repoPath(w); ok {
						out = append(out, f)
					}
				}
			}
		}
	}
	return out, nil
}

// repoPath is p cleaned, its slashes forward, when it names a file or a
// folder inside the repository other than its root.
func repoPath(p string) (string, bool) {
	p = path.Clean(strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"))
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p) || filepath.IsAbs(p) {
		return "", false
	}
	return p, true
}

// kindAt says what p is at rev, a commit, or in the checkout when rev is
// "": "file", "dir", or "" when it is not there.
func kindAt(repo, rev, p string) string {
	if rev == "" {
		st, err := os.Stat(filepath.Join(repo, filepath.FromSlash(p)))
		switch {
		case err != nil:
			return ""
		case st.IsDir():
			return "dir"
		}
		return "file"
	}
	switch t, _ := git(repo, "cat-file", "-t", rev+":"+path.Clean(filepath.ToSlash(p))); strings.TrimSpace(t) {
	case "tree":
		return "dir"
	case "blob":
		return "file"
	}
	return ""
}

// readAt reads p at rev, os.ErrNotExist when it is not there.
func readAt(repo, rev, p string) ([]byte, error) {
	if kindAt(repo, rev, p) != "file" {
		return nil, os.ErrNotExist
	}
	return exec.Command("git", "-C", repo, "show", rev+":"+p).Output()
}
