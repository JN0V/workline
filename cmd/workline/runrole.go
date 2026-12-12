package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
	wlreport "github.com/JN0V/workline/internal/runner/report"
	"github.com/JN0V/workline/internal/runner/role"
)

func runRole(args []string) int {
	fs := newFlags("run-role")
	event := fs.String("event", "", "event the role runs on")
	ai := fs.String("ai", "", "agent: none, claude, claude:<model>@<effort>, cmd:<command>, fake:<file>, unavailable:<reason> (default: the project's `ai` setting, else none)")
	repo := fs.String("repo", ".", "repository to work on")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles (default: the roles built into this binary)")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	tamper := fs.Bool("test-tamper-before-apply", false, "conformance tests only")
	forgeSpec := fs.String("forge", "", "forge: github, gitlab, none, fake:<file> (default: the project's `forge` setting)")
	target := fs.String("target", "", "issue:<n> or merge-request:<n>, where comments and labels go")
	branch := fs.String("branch", "", "the branch the merge request --target names comes from, when the forge is not to be asked (default: the forge says)")
	var scope multi
	fs.Var(&scope, "scope", "a path pattern the task is about (repeatable)")
	noApply := fs.Bool("no-apply", false, "stop after judging; apply later with `workline apply <run-dir>`")
	openMR := fs.Bool("open-merge-request", false, "put what the patches write on a branch of the role, and open a merge request for it (needs a forge)")
	sarifFile := fs.String("sarif", "", "also write the findings to this file as SARIF, for code scanning")
	cqFile := fs.String("code-quality", "", "also write the findings to this file as a GitLab Code Quality report")
	var summaryFiles multi
	fs.Var(&summaryFiles, "summary", "also add a Markdown summary of the run to this file, for a CI job's page (repeatable; a file named .html gets HTML)")
	inputs, inputFiles := pairs{}, pairs{}
	fs.Var(inputs, "input", "input name=value (repeatable)")
	fs.Var(inputFiles, "input-file", "input name=path, written back by intentions that target it (repeatable)")
	name, code, done := parseAfter(fs, args, "a role")
	if done {
		return code
	}

	targets := map[string]string{}
	for k, p := range inputFiles {
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		inputs[k] = string(data)
		targets[k] = p
	}
	absRepo, _ := filepath.Abs(*repo)
	rolesDir, err := resolveRoles(*roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	absRoles, _ := filepath.Abs(rolesDir)
	t, err := parseTarget(*target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	res := runner.Run(runner.Options{
		Repo: absRepo, RolesDir: absRoles, Role: name, Event: *event, AI: *ai,
		Inputs: inputs, Targets: targets, TamperBeforeApply: *tamper,
		Forge: *forgeSpec, Target: t, Branch: *branch, Scope: scope, NoApply: *noApply, OpenMergeRequest: *openMR,
	})
	if !*noApply {
		commentRefusal(name, *forgeSpec, absRepo, t, res)
	}
	if err := wlreport.Write(absRepo, *event, wlreport.FromRole(name, res), *sarifFile, *cqFile); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if err := wlreport.AppendSummary(summaryFiles, wlreport.RoleSummary("run-role "+name+" ("+*event+")", name, res)); err != nil {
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
	switch res.Status {
	case verdict.Pass:
		return 0
	case verdict.Human:
		return 2
	case verdict.BlockedExternal:
		return 3
	}
	return 1
}

// refusalMarker keys the one comment a role's refused run keeps on its item.
func refusalMarker(role string) string {
	return "<!-- workline:refused:" + role + " -->"
}

// commentRefusal says on the issue or merge request a run concerns why it
// was refused or blocked: one sticky comment a role, updated in place.
func commentRefusal(who, spec, repo string, t *forge.Target, r *runner.Result) {
	if t == nil || r == nil || (r.Status != verdict.Block && r.Status != verdict.BlockedExternal) {
		return
	}
	// A forge that is unreachable cannot be told: the run is resumed, and
	// its log says it.
	if r.Status == verdict.BlockedExternal && slices.ContainsFunc(r.Findings, func(f verdict.Finding) bool { return f.Rule == "forge-unreachable" }) {
		return
	}
	// A judging role says its own verdict on its item: the reviewer's
	// summary comment is its refusal, and the tester's blocked answer
	// writes its own reply (on-block); this says no second one. Only a run
	// the engine itself failed is said for it.
	engineFailed := slices.ContainsFunc(r.Findings, func(f verdict.Finding) bool {
		return f.Rule == "config-invalid" || f.Rule == "engine-error"
	})
	if !engineFailed && (who == "reviewer" || (who == "tester" && r.Status == verdict.Block)) {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "workline: the %s's run was refused (%s).\n", who, r.Status)
	if r.Summary != "" {
		b.WriteString("\n" + r.Summary + "\n")
	}
	for _, f := range r.Findings {
		if f.Level == "warn" || f.Level == "info" {
			continue
		}
		fmt.Fprintf(&b, "\n- %s: %s", f.Rule, f.Message)
	}
	if spec == "" {
		// As the engine does: the project's `forge` setting, when it can be
		// read; a config-invalid run cannot, and then says so.
		cfg, err := role.LoadProjectConfig(repo)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline: the refusal not said on its item: the project's forge cannot be read; pass --forge:", err)
			return
		}
		spec = cfg.Forge
	}
	f, err := forge.Open(spec, repo)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline: the refusal not said on its item:", err)
		return
	}
	if f == nil {
		return
	}
	if err := f.Sticky(*t, strings.TrimRight(b.String(), "\n"), refusalMarker(who), true); err != nil {
		fmt.Fprintln(os.Stderr, "workline: the refusal not said on its item:", err)
		return
	}
	// On a person's own pull request, a call names them: only a new
	// comment mails them; on the line's own, its state comment says it
	// alone (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
	if t.Kind != "merge-request" {
		return
	}
	open, err := f.ListMergeRequests() // who opened each: MergeRequest does not say
	if err != nil {
		return
	}
	i := slices.IndexFunc(open, func(mr forge.MergeRequest) bool { return mr.ID == t.ID })
	if i < 0 {
		return
	}
	if person := forge.PersonsOwn(f, open[i]); person != "" {
		said := sha256.Sum256([]byte(string(r.Status) + r.Summary)) // a refusal said again calls no one again
		call := fmt.Sprintf("the %s's run on this pull request was refused (%s): its reasons are in the comment it is said in. Fix what it names, or run it again.", who, r.Status)
		if err := forge.Call(f, *t, person, call, forge.CallMarker(fmt.Sprintf("refused:%s %x", who, said[:6])), refusalMarker(who)); err != nil {
			fmt.Fprintln(os.Stderr, "workline: the refusal not called on its item:", err)
		}
	}
}
