package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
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
		tree, done, why := roundTree(abs, projectForge(abs, *forgeSpec), *mr)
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

// roundTree is where a review round on merge request id runs, from repo:
// "" here, its branch checked out, or where the forge or the request
// cannot be read (the round says it); a worktree of its head, done
// removing it, when the forge keeps its branches in this clone and
// another branch is checked out. why refuses it before its agent: its
// branch checked out in another worktree, or, on a forge elsewhere, the
// checkout not at its branch's tip.
func roundTree(repo, spec string, id int) (tree string, done func(), why string) {
	f, err := forge.Open(spec, repo)
	if err != nil || f == nil {
		return "", nil, ""
	}
	mr, err := f.MergeRequest(id)
	if err != nil || !mr.Here || !strings.HasPrefix(mr.Branch, devmark.Branch) {
		return "", nil, ""
	}
	head, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", nil, ""
	}
	if !forge.KeepsBranches(f) {
		if exec.Command("git", "-C", repo, "fetch", "-q", "origin", mr.Branch).Run() != nil {
			return "", nil, "" // out of reach: its push says so
		}
		tip, err := exec.Command("git", "-C", repo, "rev-parse", "FETCH_HEAD").Output()
		if err == nil && strings.TrimSpace(string(tip)) != strings.TrimSpace(string(head)) {
			return "", nil, fmt.Sprintf("the working tree is at %.7s, not at %s's tip %.7s: run `git switch %s` first", head, mr.Branch, tip, mr.Branch)
		}
		return "", nil, ""
	}
	tip := states.TipOf(repo, mr.Branch)
	if tip == "" {
		return "", nil, ""
	}
	if on, _ := exec.Command("git", "-C", repo, "symbolic-ref", "-q", "--short", "HEAD").Output(); strings.TrimSpace(string(on)) == mr.Branch {
		return "", nil, ""
	}
	if at := states.CheckedOut(repo, mr.Branch); at != "" {
		return "", nil, fmt.Sprintf("its branch %s is checked out in %s: run it there", mr.Branch, at)
	}
	tree, done, err = states.HeadTree(repo, tip)
	if err != nil {
		return "", nil, err.Error()
	}
	return tree, done, ""
}
