package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	wlreport "github.com/JN0V/workline/internal/runner/report"
)

// sizeCmd measures the normal size of an issue (docs/adr/0064-size-is-a-target-not-a-wall.md, step 2), from
// the line's records on the forge, and keeps it there.
func sizeCmd(args []string) int {
	fs := newFlags("size")
	repo := fs.String("repo", ".", "repository")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles, whose ai-max-tokens seed a run's normal (default: the roles built into this binary)")
	forgeSpec := fs.String("forge", "", "github, gitlab, local, cmd:<command> (default: the project's `forge` setting)")
	noApply := fs.Bool("no-apply", false, "measure and say, write nothing to the forge")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	var summaryFiles multi
	fs.Var(&summaryFiles, "summary", "also add a Markdown summary to this file, for a CI job's page (repeatable; a file named .html gets HTML)")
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
		return 64
	}
	res, sizes := states.Size(states.SizeOptions{Repo: root, RolesDir: rolesDir, Forge: *forgeSpec, NoApply: *noApply})
	if err := wlreport.AppendSummary(summaryFiles, wlreport.RoleSummary("size", "", res)); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if *asJSON {
		out, _ := json.MarshalIndent(struct {
			*runner.Result
			Sizes *states.Sizes `json:"sizes,omitempty"`
		}{res, sizes}, "", "  ")
		fmt.Println(string(out))
	} else {
		report(res)
	}
	return exitFor(res.Status)
}
