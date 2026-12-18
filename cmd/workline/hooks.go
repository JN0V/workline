package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/machine/hooks"
	"github.com/JN0V/workline/internal/runner"
)

func hooksCmd(args []string) int {
	fs := newFlags("hooks")
	if len(args) > 0 && isHelp(args[0]) {
		commandHelp(os.Stdout, fs)
		return 0
	}
	if len(args) != 2 || (args[0] != "install" && args[0] != "uninstall") || (args[1] != "--global" && args[1] != "--repo") {
		return misuse(fs, "install or uninstall, then --global or --repo")
	}
	bin, err := os.Executable()
	if err == nil {
		bin, err = filepath.EvalSymlinks(bin)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	var msg string
	switch args[0] + " " + args[1] {
	case "install --global":
		var p hooks.Paths
		if p, err = hooks.DefaultPaths(); err == nil {
			msg, err = hooks.InstallGlobal(p, bin)
		}
	case "uninstall --global":
		var p hooks.Paths
		if p, err = hooks.DefaultPaths(); err == nil {
			msg, err = hooks.UninstallGlobal(p)
		}
	case "install --repo":
		var root string
		if root, err = gitRoot("."); err != nil {
			return notInRepo()
		}
		msg, err = hooks.InstallRepo(root, bin)
	default:
		err = fmt.Errorf("uninstall --repo: delete .githooks/commit-msg")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	fmt.Println(msg)
	return 0
}

// hookCmd is what the installed hooks call: commit-msg and pre-push do work,
// the others hand over.
func hookCmd(args []string) int {
	if len(args) == 0 || isHelp(args[0]) {
		// git always names the hook: help, or a person's mistake.
		if code, done := positional(newFlags("hook"), args, 1); done {
			return code
		}
	}
	if args[0] == "pre-push" && len(args) >= 2 {
		return prePush(args[1])
	}
	if args[0] != "commit-msg" || len(args) < 2 {
		return 0
	}
	root, err := gitRoot(".")
	if err != nil {
		return 0 // not in a repository: nothing to check
	}
	if _, err := os.Stat(filepath.Join(root, ".workline", "off")); err == nil {
		return 0 // this repository opted out
	}
	rolesDir, err := resolveRoles(os.Getenv("WORKLINE_ROLES"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	msgFile, _ := filepath.Abs(args[1])
	data, err := os.ReadFile(msgFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	res := states.Run("commit-msg", runner.Options{
		Repo: root, RolesDir: rolesDir, AI: os.Getenv("WORKLINE_AI"), DefaultAI: userDefaultAI(),
		Inputs: map[string]string{"message": string(data)}, Targets: map[string]string{"message": msgFile},
	})
	// The agent's login refused (a 401) where the rules alone passed: the
	// commit goes on, as with no agent, the refusal said below.
	refused := loginRefusedOnly(res)
	quiet := res.Status == verdict.Pass && len(res.Findings) == 0
	for _, s := range res.Steps {
		if s.Result != nil && (len(s.Result.Applied) > 0 || len(s.Result.Findings) > 0) {
			quiet = false
		}
	}
	// A commit over its budget says so, quiet or not; its seconds go with
	// what the hook says, a rewrite's above all (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md).
	over := res.OverBudget()
	if quiet {
		if over != "" {
			fmt.Fprintln(os.Stderr, "workline: over its budget: "+over)
		}
		return 0
	}
	for _, s := range res.Steps {
		if s.Result != nil {
			fmt.Fprintf(os.Stderr, "workline %s: ", s.Name)
			report(s.Result)
		}
	}
	if t := res.Times(); t != "" {
		fmt.Fprintln(os.Stderr, "workline: "+t)
	}
	if over != "" {
		fmt.Fprintln(os.Stderr, "workline: over its budget: "+over)
	}
	if refused {
		fmt.Fprintln(os.Stderr, "workline: the agent's login was refused: the commit goes on with the rules' pass alone")
		return 0
	}
	if res.Status == verdict.Pass {
		// A rewrite replaced what the person wrote: show what is committed.
		if now, err := os.ReadFile(msgFile); err == nil && string(now) != string(data) {
			fmt.Fprintln(os.Stderr, "workline: the commit goes on with this message instead of yours:")
			for _, l := range strings.Split(strings.TrimRight(string(now), "\n"), "\n") {
				if !strings.HasPrefix(l, "#") {
					fmt.Fprintln(os.Stderr, "  │ "+l)
				}
			}
		}
		return 0
	}
	if len(res.Steps) == 0 || res.Steps[len(res.Steps)-1].Result == nil {
		fmt.Fprintln(os.Stderr, "workline:", res.Summary)
		for _, f := range res.Findings {
			fmt.Fprintf(os.Stderr, "  %s: %s\n", f.Rule, f.Message)
		}
	}
	// On any refusal, a rewrite cut at its cap included (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md), the
	// person's words are kept, and the command that takes them up again
	// is given.
	fmt.Fprintf(os.Stderr, "commit aborted; your message is kept in %s: to edit it and commit again, git commit -e -F %s\n", args[1], args[1])
	return 1
}

// loginRefusedOnly tells a line blocked-external only because its agent's
// login was refused: one step at least says so, and each step that did
// not pass passed on its rules alone.
func loginRefusedOnly(res *states.Result) bool {
	if res.Status != verdict.BlockedExternal {
		return false
	}
	refused := false
	for _, s := range res.Steps {
		if s.Result != nil && s.Result.LoginRefused {
			refused = true
		}
		if s.Status != verdict.Pass && (s.Result == nil || !s.Result.LoginRefused) {
			return false
		}
	}
	return refused
}

// prePushQuiet are the findings a push does not need to show: the sizes and
// links of the docs it touched, which the merge request says again. They
// are counted, and `workline route pre-push` shows them. Passages written
// twice are not looked for at a push (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md).
var prePushQuiet = map[string]bool{
	"doc-too-long": true, "section-too-long": true,
	"folder-too-long": true, "agent-file-too-long": true, "links-not-checked": true, "nothing-tracked": true,
	"pending":        true, // due at a later moment, the release, which says so
	"derived-behind": true, // regenerated on the default branch after the merge (docs/adr/0027-derived-blocks-are-regenerated-on-the-default-branch.md)
	"dead-link":      true, "cites-superseded": true,
}

// prePush runs the project's pre-push line on the commits being pushed, with
// no agent (docs/adr/0010-docs-judged-on-the-merge-request-and-by-gardening.md), then, if the person asked for it, has them approve
// the push (docs/adr/0011-the-review-is-on-the-merge-request-not-the-push.md: off unless their own config says `approve-push: true`).
// The line runs only when the project routes pre-push, since the global hook
// reaches every repository on the machine. A doc the line patched stops the
// push, so the person reviews it and pushes again.
func prePush(remote string) int {
	root, err := gitRoot(".")
	if err != nil {
		return 0
	}
	stdin, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	refs, err := hooks.PushedRefs(root, remote, bytes.NewReader(stdin))
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	code := prePushLine(root, refs)
	if code != 0 {
		return code
	}
	if !userConfig().approvePush() {
		return 0
	}
	push := hooks.Push{Repo: root, Remote: remote, Refs: refs, Via: userConfig().ApproveVia}
	if hooks.Approve(push, os.Stderr) {
		return 0
	}
	return 1
}

// prePushLine runs the project's pre-push line on each range pushed, with no
// agent: a push never waits on one (docs/adr/0007-docs-reviewed-after-the-code-before-the-push.md). It counts the docs the
// commits made suspect, never lists them: they are judged on the merge
// request, by gardening or with `workline docs` (docs/adr/0010-docs-judged-on-the-merge-request-and-by-gardening.md). The other docs
// are not read at a push: the merge request and gardening do (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md).
func prePushLine(root string, refs []hooks.Ref) int {
	if _, err := os.Stat(filepath.Join(root, ".workline", "off")); err == nil {
		return 0
	}
	cfg, err := routing.Load(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		fmt.Fprintln(os.Stderr, "push stopped; `git push --no-verify` skips workline")
		return 1
	}
	if _, routed := cfg.Events["pre-push"]; !routed {
		return 0
	}
	rolesDir, err := resolveRoles(os.Getenv("WORKLINE_ROLES"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "workline: checking the commits pushed (%s), no agent…\n", strings.Join(cfg.Events["pre-push"], ", "))
	// The push's seconds, every range's steps together, and its budget
	// (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md): said before what stops it, never a block.
	start := time.Now()
	var runs []*states.Result
	times := func() {
		if len(runs) == 0 {
			return
		}
		all := states.Join(runs)
		all.Seconds = states.Since(start)
		states.Measure(all, cfg, "push")
		fmt.Fprintln(os.Stderr, "workline: "+all.Times())
		if over := all.OverBudget(); over != "" {
			fmt.Fprintln(os.Stderr, "workline: over its budget: "+over)
		}
	}
	var suspect []string
	for _, ref := range refs {
		rng := ref.Range
		if rng == "" {
			continue
		}
		res := states.Run("pre-push", runner.Options{
			Repo: root, RolesDir: rolesDir, AI: "none",
			Inputs: map[string]string{"range": rng},
		})
		runs = append(runs, res)
		patched, advisory := false, 0
		for _, s := range res.Steps {
			if s.Result == nil {
				continue
			}
			for _, a := range s.Result.Applied {
				patched = patched || a == "patch"
			}
		}
		for _, f := range res.Findings {
			if f.Rule == "suspect" { // counted, never listed: the push only counts (docs/adr/0010-docs-judged-on-the-merge-request-and-by-gardening.md)
				if !slices.Contains(suspect, f.Where) {
					suspect = append(suspect, f.Where)
				}
				continue
			}
			if prePushQuiet[f.Rule] {
				advisory++
				continue
			}
			where := ""
			if f.Where != "" {
				where = " " + f.Where
			}
			fmt.Fprintf(os.Stderr, "workline: %s%s: %s\n", f.Rule, where, strings.ReplaceAll(f.Message, "\n", "\n    "))
		}
		if advisory > 0 {
			fmt.Fprintf(os.Stderr, "workline: %d more findings that do not stop the push: workline route pre-push --input range=%s\n", advisory, rng)
		}
		switch {
		case res.Status != verdict.Pass:
			times()
			fmt.Fprintf(os.Stderr, "workline: %s\npush stopped; `git push --no-verify` skips workline\n", res.Summary)
			return 1
		case patched:
			times()
			stat, _ := exec.Command("git", "-C", root, "-c", "core.quotePath=off", "diff", "--stat").Output()
			fmt.Fprintf(os.Stderr, "workline: the documentalist updated docs in your working tree:\n%s", stat)
			fmt.Fprintln(os.Stderr, "push stopped: review them (git diff), commit them, and push again")
			return 1
		}
	}
	times()
	if len(suspect) > 0 {
		fmt.Fprintf(os.Stderr, "workline: docs suspect: %d made so by these commits — `workline docs` judges them\n", len(suspect))
	}
	return 0
}
