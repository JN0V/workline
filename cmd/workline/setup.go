package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/machine/doctor"
	"github.com/JN0V/workline/internal/machine/hooks"
	"github.com/JN0V/workline/internal/machine/setup"
	"github.com/JN0V/workline/internal/runner"
)

// setupCmd sets workline up on this machine, asking what to enable, then
// shows the doctor's report. Run again, it reconfigures.
func setupCmd(args []string) int {
	fs := newFlags("setup")
	hooksOn := fs.String("hooks", "", "yes or no: the global git hooks (default: ask)")
	ai := fs.String("ai", "", "your agent: none, claude, claude:<model>@<effort>, cmd:<command> (default: ask)")
	install := fs.String("install", "", "the tools to install, comma-separated, all, or none (default: ask)")
	issueHook := fs.String("issue-hook", "", "yes or no: on GitLab, the webhook and trigger token that start the line on an issue's label (default: ask)")
	forgeSpec := fs.String("forge", "", "the forge of the repository setup runs in, for its issue webhook (default: the project's `forge` setting; gitlab when its .gitlab-ci.yml runs workline)")
	yes := fs.Bool("yes", false, "take the default of every question not answered by a flag")
	asJSON := fs.Bool("json", false, "print the doctor's report, at the end, as JSON")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	var a setup.Answers
	a.Hooks, a.AI, a.Yes, a.IssueHook = *hooksOn, *ai, *yes, *issueHook
	if *install != "" {
		a.Install = []string{}
		if *install != "none" {
			a.Install = strings.Split(*install, ",")
		}
	}
	bin, err := os.Executable()
	if err == nil {
		bin, err = filepath.EvalSymlinks(bin)
	}
	var paths hooks.Paths
	if err == nil {
		paths, err = hooks.DefaultPaths()
	}
	rolesDir := ""
	if err == nil {
		rolesDir, err = resolveRoles(os.Getenv("WORKLINE_ROLES"))
	}
	cfgDir, _ := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	err = setup.Run(a, setup.Machine{
		In: os.Stdin, Out: os.Stderr, Interactive: terminal(os.Stdin),
		Bin: bin, Hooks: paths, UserConfig: filepath.Join(cfgDir, "workline", "config.yaml"),
		Tools: doctor.UsedTools(rolesDir), Install: setup.Shell(os.Stderr),
		IssueHook: issueHookHere(*forgeSpec), IssueNotes: issueNotesHere(),
	})
	if err != nil {
		if *asJSON {
			out, _ := json.MarshalIndent(&runner.Result{Status: verdict.Block, Summary: err.Error(), Applied: []string{}, Refused: []string{},
				Findings: []verdict.Finding{{Rule: "setup-stopped", Message: err.Error()}}}, "", "  ")
			fmt.Println(string(out))
		} else {
			fmt.Fprintln(os.Stderr, "workline:", err)
		}
		if strings.HasPrefix(err.Error(), "no terminal") {
			return 64
		}
		return 1
	}
	again := []string{}
	if *forgeSpec != "" {
		again = append(again, "--forge", *forgeSpec)
	}
	if *asJSON {
		return doctorCmd(append(again, "--json"))
	}
	fmt.Println()
	return doctorCmd(again)
}

// issueHookHere is the GitLab project of the clone setup runs in, whose
// issue webhook starts the line; nil outside one.
func issueHookHere(spec string) forge.IssueHook {
	root, err := gitRoot(".")
	if err != nil || root == "" {
		return nil
	}
	return doctor.IssueHookOf(root, spec)
}

// issueNotesHere says whether that webhook fires on note events too: the
// reviewer's comment on a spec wakes the product owner (#846).
func issueNotesHere() bool {
	root, err := gitRoot(".")
	return err == nil && root != "" && doctor.IssueNotes(root)
}
