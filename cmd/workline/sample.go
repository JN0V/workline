package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	wlreport "github.com/JN0V/workline/cmd/workline/report"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/role"
	auditor "github.com/JN0V/workline/roles/auditor/code"
)

// sampleCmd draws the week's sample of every role's acts (docs/adr/0046-the-auditor-re-checks-every-roles-acts.md) and
// has the docs of it read (docs/adr/0014-checked-is-earned-by-what-was-read.md, step 4), reading the forge and
// writing nothing; with --apply, it writes what a sample found to the
// forge, with no agent.
func sampleCmd(args []string) int {
	fs := newFlags("sample")
	repo := fs.String("repo", ".", "repository")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles")
	week := fs.String("week", "", "the ISO week sampled, 2026-W40 (default: the last whole week)")
	since := fs.String("since", "", "sample what was vouched for after this commit, up to HEAD, instead of a week")
	judgeSpec := fs.String("judge", "", "the agent reading the sample: claude:opus, cmd:… (default: WORKLINE_JUDGE, then the documentalist's `sample.judge` setting)")
	out := fs.String("out", "", "also write the result to this file, for --apply")
	apply := fs.String("apply", "", "write the result in this file to the forge: the tracking issue, and a merge request putting back a false `checked`")
	forgeSpec := fs.String("forge", "", "the forge the acts are drawn from, and --apply writes to: github, gitlab, local, fake:<file>, none (default: the project's `forge` setting)")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	tally := fs.String("tally", "", "only write to this file what the runs folder's runs spent on agent calls, a line each run that called one, for a CI artifact the weekly sample reads (no file when none did)")
	var summaryFiles multi
	fs.Var(&summaryFiles, "summary", "also add a Markdown summary of the sample to this file, for a CI job's page (repeatable; a file named .html gets HTML)")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	root, err := gitRoot(*repo)
	if err != nil {
		return notInRepo()
	}
	if *tally != "" {
		if *apply != "" || *out != "" || *week != "" || *since != "" {
			return misuse(fs, "--tally writes the runs' tally alone: no --apply, --out, --week nor --since with it")
		}
		n, err := runner.WriteTally(runner.RunsDir(root), *tally)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		runs := "runs"
		if n == 1 {
			runs = "run"
		}
		fmt.Printf("%d %s that called an agent, tallied\n", n, runs)
		return 0
	}
	var res *auditor.Result
	spec := *forgeSpec
	if spec == "" {
		if cfg, err := role.LoadProjectConfig(root); err == nil {
			spec = cfg.Forge
		}
	}
	f, err := forge.Open(spec, root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	if *apply != "" {
		res = auditor.Apply(*apply, root, f)
	} else {
		rolesDir, err := resolveRoles(*roles)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		res = auditor.Draw(auditor.Options{Repo: root, RolesDir: rolesDir, Week: *week, Since: *since, Judge: *judgeSpec, Now: time.Now(), Forge: f})
		if *out != "" {
			data, _ := json.MarshalIndent(res, "", "  ")
			if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "workline:", err)
				return 1
			}
		}
	}
	title := "sample"
	if *apply != "" {
		title = "sample --apply"
	}
	if err := wlreport.AppendSummary(summaryFiles, wlreport.SampleSummary(title, res)); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if *asJSON {
		data, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(data))
	} else {
		report(&runner.Result{Status: res.Status, Summary: res.Summary, Findings: res.Findings, AgentCalls: res.AgentCalls, Calls: res.Calls, Applied: res.Applied})
	}
	return exitFor(res.Status)
}
