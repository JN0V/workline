// Command workline runs the roles of the line.
//
// Every command and option is described in docs/usage.md.
//
//	workline run-role <role> --event <event> [--ai none|claude|cmd:<command>|fake:<file>|unavailable:<reason>]
//	                  [--repo <dir>] [--roles <dir>] [--forge ...] [--target ...] [--scope ...]
//	                  [--input name=value]... [--input-file name=path]... [--no-apply] [--json]
//	                  [--sarif <file>] [--code-quality <file>] [--summary <file>]
//	workline route <event> [same options as run-role, but --input-file]
//	workline review [--base <ref> | --spec <file> | --issue <n>] [--lenses <spec lens,...>] [--repo <dir>] [--ai ...] [--json]
//	workline item ready <id> [--repo <dir>] [--forge ...] [--json]
//	workline issues [list] [--repo <dir>] | show <n>|!<n> [--repo <dir>]   (the local forge)
//	workline apply <run-dir>... | --line <route result> [--json] [--summary <file>]
//	workline gate <name> [--repo <dir>] [--json]
//	workline hooks install|uninstall --global | --repo
//	workline setup [--hooks yes|no] [--ai none|claude|...] [--install <tool,...>|none] [--yes]
//	workline doctor [--repo <dir>] [--json]
//	workline docs [--repo <dir>] [--ai ...]
//	workline init [--repo <dir>] [--ai ...] [--roles <dir>] [--review] [--human-po yes|no] [--autonomy <level>] [--json]
//	workline hook <git-hook-name> [args]  (called by the installed hooks)
//	workline builtin <role> pre|post      (the engine runs it for a role with built-in code)
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/JN0V/workline/internal/base/doclink"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/judge"
	"github.com/JN0V/workline/internal/runner/role"
	"github.com/JN0V/workline/internal/runner/rolefs"
	"go.yaml.in/yaml/v3"
)

// main runs the command the arguments name (cli.go: the commands, their
// help, and misuse, which exits 64).
func main() {
	// A review round reads its issue's backstop as the line keeps it
	// (docs/adr/0064-size-is-a-target-not-a-wall.md, §5).
	contract.Backstop = states.BackstopSaid
	// The product owner asked on an issue's size reads its normal, its
	// spend and its backstop as the line keeps them (the same ADR, §2-§5).
	contract.BackstopAsked = states.BackstopAsked
	contract.IssueNormal = states.IssueNormal
	contract.SpentSaid = states.SpentSaid
	// The reconciler shows the gates on a forge kept in this clone as a
	// CI job does: their summary comment wakes the developer's round.
	states.ShowGates = gatesShown
	// A review round reads the head a review stands for as the merge does.
	contract.ReviewedTip = landing.ReviewedTip
	// The auditor's panel asks the engine's judge.
	contract.AskJudge = judge.Ask
	// Every link printed reads the docs of this release.
	doclink.Version = engineVersion()
	os.Exit(dispatch(os.Args[1:]))
}

// version is the release, set when one is built (-X main.version=v0.1.0).
var version = ""

// engineVersion is the release this engine is, else what Go recorded when it
// was installed: a module version, or "(devel)" for a build from a checkout.
func engineVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

type pairs map[string]string

func (p pairs) String() string { return fmt.Sprint(map[string]string(p)) }
func (p pairs) Set(s string) error {
	k, v, ok := strings.Cut(s, "=")
	if !ok || k == "" {
		return fmt.Errorf("expected name=value, got %q", s)
	}
	p[k] = v
	return nil
}

func report(r *runner.Result) {
	fmt.Fprintf(os.Stderr, "%s", r.Status)
	if r.Summary != "" {
		fmt.Fprintf(os.Stderr, " — %s", r.Summary)
	}
	fmt.Fprintln(os.Stderr)
	for _, h := range r.Handoffs {
		fmt.Fprintf(os.Stderr, "  handoff: %v\n", h)
	}
	for _, f := range r.Findings {
		level, where := "", ""
		if f.Level != "" {
			level = " (" + f.Level + ")"
		}
		if f.Where != "" {
			where = " " + f.Where
		}
		fmt.Fprintf(os.Stderr, "  %s%s%s: %s\n", f.Rule, where, level, f.Message)
	}
	for _, n := range r.Notes {
		fmt.Fprintf(os.Stderr, "  note from the agent: %s\n", strings.ReplaceAll(n, "\n", "\n    "))
	}
}

// sayReasons prints, on stderr, why a run that did not pass did not: its
// summary and each `rule: message`. With --json stdout keeps the result
// alone, so the log says the reason here (#1669).
func sayReasons(r *runner.Result) {
	if r == nil || r.Status == verdict.Pass {
		return
	}
	if r.Summary != "" {
		fmt.Fprintln(os.Stderr, r.Summary)
	}
	for _, f := range r.Findings {
		fmt.Fprintf(os.Stderr, "  %s: %s\n", f.Rule, f.Message)
	}
}

// resolveRoles returns the given folder, or the built-in roles extracted to the cache.
func resolveRoles(dir string) (string, error) {
	if dir != "" {
		return dir, nil
	}
	return rolefs.Dir()
}

func gitRoot(dir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// personal is the person's own config (~/.config/workline/config.yaml): what
// they want wherever they work, which no project can change.
type personal struct {
	AI          string `yaml:"ai"`           // the agent, when a project does not say
	ApprovePush *bool  `yaml:"approve-push"` // a person approves every push; off unless true (docs/adr/0011-the-review-is-on-the-merge-request-not-the-push.md)
	// ApproveVia: where a push may be approved, among terminal, editor and
	// dialog (docs/adr/0008-push-approval-asks-where-the-person-is.md); all of them unless said.
	ApproveVia []string `yaml:"approve-push-via"`
}

func (p personal) approvePush() bool { return p.ApprovePush != nil && *p.ApprovePush }

// userConfigInvalid says a personal config that does not parse once a run,
// however often it is read.
var userConfigInvalid sync.Once

func userConfig() personal {
	var c personal
	dir, err := os.UserConfigDir()
	if err != nil {
		return c
	}
	path := filepath.Join(dir, "workline", "config.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return c
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		// What parsed is kept, as before; what did not is said, not lost.
		userConfigInvalid.Do(func() {
			fmt.Fprintf(os.Stderr, "workline: %s: %v; the settings it could not read are not applied\n", path, err)
		})
	}
	return c
}

// userDefaultAI is the agent a person wants by default when a project does
// not say.
func userDefaultAI() string { return userConfig().AI }

// projectForge is the forge given, else the project's `forge:`; "" none.
func projectForge(repo, given string) string {
	if given != "" {
		return given
	}
	if cfg, err := role.LoadProjectConfig(repo); err == nil {
		return cfg.Forge
	}
	return ""
}

func exitFor(status string) int {
	switch status {
	case verdict.Pass:
		return 0
	case verdict.Human:
		return 2
	case verdict.BlockedExternal:
		return 3
	}
	return 1
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func parseTarget(s string) (*forge.Target, error) {
	if s == "" {
		return nil, nil
	}
	kind, num, ok := strings.Cut(s, ":")
	var id int
	if _, err := fmt.Sscan(num, &id); !ok || err != nil || (kind != "issue" && kind != "merge-request") {
		return nil, fmt.Errorf("--target must be issue:<n> or merge-request:<n>, not %q", s)
	}
	return &forge.Target{Kind: kind, ID: id}, nil
}

// terminal says whether f is a terminal a person types in: a character
// device, but not /dev/null, which is one too.
func terminal(f *os.File) bool {
	st, err := f.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(st, null)
}

// notInRepo says the folder is not a git repository: the one text and code
// every command that needs a repository gives.
func notInRepo() int {
	fmt.Fprintln(os.Stderr, "workline: not in a git repository")
	return 64
}
