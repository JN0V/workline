package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	wlreport "github.com/JN0V/workline/cmd/workline/report"
	"github.com/JN0V/workline/internal/runner"
	reviewer "github.com/JN0V/workline/roles/reviewer/code"
)

// reviewCmd has the reviewer review a branch on this machine, at the end of
// development, before it is pushed: base..HEAD, every lens (docs/adr/0020-the-reviewer-finds-the-engine-verifies-the-person-merges.md). The
// findings are printed for the person; out/review.json in the run folder,
// or --json, gives them to the author's agent, to fix before pushing.
func reviewCmd(args []string) int {
	fs := newFlags("review")
	repo := fs.String("repo", ".", "repository to review")
	base := fs.String("base", "", "where the change starts: the branch it goes into (default: the reviewer's `base` setting, main)")
	lenses := fs.String("lenses", "", "with --spec or --issue: the spec lenses to ask, separated by commas (default: all); a change is read whole by one reader, no lens")
	spec := fs.String("spec", "", "review this spec file before it is built, through the spec lenses, not the code (#128)")
	issue := fs.String("issue", "", "review this issue, by its number, as a spec before it is built (#128)")
	ai := fs.String("ai", "", "agent: none, claude, claude:<model>@<effort>, cmd:<command>, fake:<file> (default: the project's `ai` setting, else yours)")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles (default: the roles built into this binary)")
	forgeSpec := fs.String("forge", "", "the forge the issues the change closes, or --issue, are read from (default: the project's `forge` setting)")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	sarifFile := fs.String("sarif", "", "also write the findings to this file as SARIF")
	cqFile := fs.String("code-quality", "", "also write the findings to this file as a GitLab Code Quality report")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	root, err := gitRoot(*repo)
	if err != nil {
		return notInRepo()
	}
	rolesDir, err := resolveRoles(*roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	absRoles, _ := filepath.Abs(rolesDir)
	inputs := map[string]string{}
	if *base != "" {
		inputs["range"] = *base + "..HEAD"
	}
	if *lenses != "" {
		inputs["lenses"] = *lenses
	}
	// A spec, not code: the reviewer's spec event, its input the file,
	// relative to the repository, or the issue's number (#128).
	event := "review"
	if *spec != "" || *issue != "" {
		if *spec != "" && *issue != "" || *base != "" {
			fmt.Fprintln(os.Stderr, "workline: --spec, --issue and --base each name what is reviewed: give one")
			return 64
		}
		event = "spec"
		if *issue != "" {
			inputs["issue"] = strings.TrimPrefix(*issue, "#")
		} else {
			rel, err := specPath(root, *spec)
			if err != nil {
				fmt.Fprintln(os.Stderr, "workline:", err)
				return 64
			}
			inputs["spec"] = rel
		}
	}
	res := runner.Run(runner.Options{Repo: root, RolesDir: absRoles, Role: "reviewer", Event: event, AI: *ai, DefaultAI: userDefaultAI(),
		Inputs: inputs, Forge: *forgeSpec})
	if err := wlreport.Write(root, event, wlreport.FromRole("reviewer", res), *sarifFile, *cqFile); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if *asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
		reviewTokens(filepath.Join(res.RunDir, "out", "review.json"))
		if _, err := os.Stat(filepath.Join(res.RunDir, "out", "review.json")); err == nil {
			fmt.Fprintf(os.Stderr, "For the author's agent: %s\n", filepath.Join(res.RunDir, "out", "review.json"))
		}
	}
	return exitFor(res.Status)
}

// specPath is a spec file given on the command line, from the current
// folder, as a path in the repository: the reviewer reads it there.
func specPath(root, file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil {
		return "", fmt.Errorf("the spec: %v", err)
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	if a, err := filepath.EvalSymlinks(abs); err == nil {
		abs = a
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("the spec %s lies outside the repository %s: the reviewer reads it against the code there", file, root)
	}
	return filepath.ToSlash(rel), nil
}

// reviewTokens prints what each call of a review used: the lenses' and
// each judge's, the total being in the summary (#147).
func reviewTokens(file string) {
	var v struct{ Calls []reviewer.Spent }
	if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &v) != nil {
		return
	}
	for _, c := range v.Calls {
		of := c.Lenses
		if c.Where != "" {
			of += ", " + c.Where
		}
		fmt.Fprintf(os.Stderr, "  tokens, %s (%s): %d in, %d out\n", c.For, of, c.TokensIn, c.TokensOut)
	}
}
