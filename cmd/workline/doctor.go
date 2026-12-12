package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/machine/doctor"
)

// doctorCmd says what is set up on this machine and in the repository, and
// the command that sets up what is missing. It exits 1 only on an error:
// something missing that workline was set up to use.
func doctorCmd(args []string) int {
	fs := newFlags("doctor")
	repo := fs.String("repo", ".", "repository to look at; outside one, the machine only")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	forgeSpec := fs.String("forge", "", "the forge whose rules are read: whether the default branch requires every conversation resolved, who may bypass its rulesets (default: the project's `forge` setting; github when the repository's GitHub workflows run workline)")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	rolesDir, err := resolveRoles(os.Getenv("WORKLINE_ROLES"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	root, _ := gitRoot(*repo)
	// A folder that does not exist was mistyped: the repository was never looked at.
	missing := false
	problem := "does not exist"
	if fi, serr := os.Stat(*repo); serr != nil {
		missing = true
		if !errors.Is(serr, os.ErrNotExist) {
			problem = "cannot be read"
		}
	} else if !fi.IsDir() {
		missing = true
		problem = "is not a folder"
	}
	if missing {
		root = ""
	}
	r := doctor.Run(doctor.Options{Repo: root, RolesDir: rolesDir, AI: os.Getenv("WORKLINE_AI"), UserAI: userDefaultAI(),
		NoPushApproval: !userConfig().approvePush(), Forge: *forgeSpec, Engine: engineVersion()})
	if missing {
		msg := "the folder " + *repo + " " + problem + ": the repository was not checked"
		r.Checks = append(r.Checks, doctor.Check{Area: "repository", Rule: "repo-missing", Where: *repo, Level: doctor.Error, Message: msg})
		r.Findings = append(r.Findings, r.Checks[len(r.Checks)-1])
		r.Status = verdict.Block
		r.Summary = msg
		if !*asJSON {
			fmt.Fprintln(os.Stderr, "workline: "+msg)
			return 64
		}
	}
	code := doctorPrint(r, root, *asJSON)
	if missing {
		return 64
	}
	return code
}

func doctorPrint(r *doctor.Report, root string, asJSON bool) int {
	if asJSON {
		out, _ := json.MarshalIndent(r, "", "  ")
		fmt.Println(string(out))
	} else {
		mark := map[string]string{doctor.OK: "✓", doctor.Note: "·", doctor.Warn: "!", doctor.Error: "✗"}
		area := ""
		for _, c := range r.Checks {
			if c.Area != area {
				area = c.Area
				title := "This machine"
				if area == "repository" {
					title = "This repository (" + root + ")"
				}
				fmt.Printf("%s\n", title)
			}
			fmt.Printf("  %s %s\n", mark[c.Level], c.Message)
			if c.Fix != "" {
				fmt.Printf("      %s\n", c.Fix)
			}
		}
		fmt.Printf("\n%s\n", r.Summary)
	}
	if r.Status != verdict.Pass {
		return 1
	}
	return 0
}
