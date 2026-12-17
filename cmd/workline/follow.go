package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	wlreport "github.com/JN0V/workline/cmd/workline/report"
	"github.com/JN0V/workline/internal/base/release"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/role"
	documentalist "github.com/JN0V/workline/roles/documentalist/code"
)

// followCmd rebuilds the roles' release merge requests on their base's new
// tip, run when it moves (docs/adr/0034-the-release-fix-follows-its-base.md); with --gardening, run when gardening
// runs, their gardening merge requests too, or closes them when nothing is
// left to merge. It calls no agent.
func followCmd(args []string) int {
	fs := newFlags("follow")
	repo := fs.String("repo", ".", "repository")
	base := fs.String("base", "", "the branch the merge requests go into (default: the branch checked out)")
	forgeSpec := fs.String("forge", "", "github, gitlab, local (default: the project's `forge` setting)")
	gardening := fs.Bool("gardening", false, "also the roles' gardening merge requests: rebuilt, or closed when nothing is left to merge (run when gardening runs)")
	verdictFile := fs.String("verdict", "", "with the project's `merge:` policy, keep first the line's verdict on a merge request's head, the file `workline route --verdict` wrote")
	verdictOnly := fs.Bool("verdict-only", false, "with --verdict: keep the verdict, and follow nothing else (a job no newer run cancels)")
	group := fs.String("merge-group", "", "a merge queue's group, its branch (gh-readonly-queue/<base>/pr-<n>-<head>): with the project's `merge:` policy, set on its commit (--head) the yes the head queued holds, and follow nothing else")
	groupHead := fs.String("head", "", "with --merge-group: the group's commit")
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
	cfg, err := role.LoadProjectConfig(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	if *forgeSpec == "" {
		*forgeSpec = cfg.Forge
	}
	o := landing.FollowOptions{Repo: root, Forge: *forgeSpec, Base: *base, Gardening: *gardening, Verdict: *verdictFile, VerdictOnly: *verdictOnly,
		Group: *group, GroupHead: *groupHead}
	switch {
	case o.VerdictOnly && o.Verdict == "":
		fmt.Fprintln(os.Stderr, "workline: --verdict-only needs --verdict <file>")
		return 64
	case (o.Group == "") != (o.GroupHead == ""):
		fmt.Fprintln(os.Stderr, "workline: --merge-group and --head go together: the group's branch and its commit")
		return 64
	case o.Group != "" && (o.Verdict != "" || o.Gardening || o.Base != ""):
		fmt.Fprintln(os.Stderr, "workline: --merge-group follows nothing else: no --verdict, --gardening nor --base")
		return 64
	}
	if cfg.Merge != nil {
		o.Merge, o.Alone = cfg.Merge.Autonomy, cfg.Merge.Alone
	}
	if o.Verdict != "" {
		if o.Verdict, err = filepath.Abs(o.Verdict); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 64
		}
	}
	if err := followSettings(&o); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	res := landing.Follow(o)
	if err := wlreport.AppendSummary(summaryFiles, wlreport.RoleSummary("follow", "", res)); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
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

// followSettings reads what `workline follow` takes of the documentalist's
// settings: which files are docs; and the release tool's branches, a
// bot's.
func followSettings(o *landing.FollowOptions) error {
	rolesDir, err := resolveRoles(os.Getenv("WORKLINE_ROLES"))
	if err != nil {
		return err
	}
	r, err := role.Load(rolesDir, "documentalist")
	if err != nil {
		return err
	}
	cfg, err := role.LoadProjectConfig(o.Repo)
	if err != nil {
		return err
	}
	s, err := documentalist.SettingsFrom(r.MergedSettings(cfg))
	if err != nil {
		return fmt.Errorf(".workline/config.yaml: the documentalist's settings: %w", err)
	}
	rs, err := release.Load(o.Repo)
	if err != nil {
		return err
	}
	o.IsDoc, o.Release = s.IsDoc, rs.IsBranch
	line, err := routing.Load(o.Repo)
	if err != nil {
		return err
	}
	for _, st := range line.States {
		o.States = append(o.States, st.Label)
	}
	o.Reviewer = slices.Contains(line.Events["merge-request"], "reviewer")
	o.Derive = func(dir string, docs map[string]string) bool {
		findings, stale := documentalist.Derive(dir, docs, s.Derive, false)
		for _, f := range findings {
			if f.Level != "" { // a command unknown or failing, a block unclosed
				return false
			}
		}
		return len(stale) == 0
	}
	return nil
}
