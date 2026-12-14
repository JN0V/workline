package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	developer "github.com/JN0V/workline/roles/developer/code"
)

func developCmd(args []string) int {
	fs := newFlags("develop")
	repo := fs.String("repo", ".", "repository to work on")
	issue := fs.Int("issue", 0, "the ready issue to take, rather than the first in the backlog's order")
	mr := fs.Int("merge-request", 0, "a review round on its own pull request: the findings of the reviewer's last verdict and a person's comments, fixed and pushed on its branch")
	bounds := fs.Bool("bounds", false, "with --merge-request: no round, its bounds checked on the pull request, no agent: each file changed since its base held to its issue's bounds, read at the base's tip; one refused blocks")
	ai := fs.String("ai", "", "agent: none, claude, cmd:<command> (default: the project's `ai` setting, else none); with none, the issue is named, nothing claimed")
	forgeSpec := fs.String("forge", "", "forge: github, gitlab, local, fake:<file> (default: the project's `forge` setting)")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	noApply := fs.Bool("no-apply", false, "judge, apply nothing; a job apart applies the claim with `workline apply <run>`, holding the write token and no agent's key")
	inputs := pairs{}
	fs.Var(inputs, "input", "input name=value (repeatable); with --bounds, range=<base>..<head>: the commits CI checked out, else the branches as fetched")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	var target *forge.Target
	event := "issue"
	switch {
	case *issue > 0 && *mr > 0:
		return misuse(fs, "--issue or --merge-request: a ready issue to take, or its pull request to fix the review of")
	case *bounds && *mr <= 0:
		return misuse(fs, "--bounds checks a pull request: --merge-request <n>")
	case *bounds:
		target, event = &forge.Target{Kind: "merge-request", ID: *mr}, "merge-request"
	case *issue > 0:
		target = &forge.Target{Kind: "issue", ID: *issue}
	case *mr > 0:
		target, event = &forge.Target{Kind: "merge-request", ID: *mr}, "review"
	}
	abs, _ := filepath.Abs(*repo)
	rolesDir, err := resolveRoles(*roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	absRoles, _ := filepath.Abs(rolesDir)
	runIn := abs
	if event == "review" && !*noApply && forge.InCI() == "" {
		// A round commits on its branch: on another checkout, it runs in a
		// worktree of its head, or is refused before its agent (#1328).
		tree, done, why := developer.RoundTree(abs, projectForge(abs, *forgeSpec), *mr)
		if why != "" {
			return misuse(fs, fmt.Sprintf("merge-request #%d: %s; nothing run", *mr, why))
		}
		if tree != "" {
			defer done()
			runIn = tree
		}
	}
	res := runner.Run(runner.Options{Repo: runIn, RolesDir: absRoles, Role: "developer", Event: event, AI: *ai,
		Forge: *forgeSpec, Target: target, NoApply: *noApply, OpenMergeRequest: event == "issue", Command: "workline develop", Inputs: inputs})
	if !*noApply && res.Status == verdict.Pass {
		res.Findings = append(res.Findings, states.CountRuns(nil, 0, []string{res.RunDir})...) // a review round's tokens, on its issue (docs/adr/0064-size-is-a-target-not-a-wall.md)
	}
	if *asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return exitFor(res.Status)
}
