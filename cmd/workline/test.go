package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	wlreport "github.com/JN0V/workline/internal/runner/report"
	"github.com/JN0V/workline/internal/runner/role"
	tester "github.com/JN0V/workline/roles/tester/code"
)

// testCmd runs the tester's checks that need no agent (docs/adr/0055-the-tester-writes-the-acceptance-tests-before-the-code.md): check,
// the red-first proof on the change since --base; measure, the curator's
// measures of the corpus on HEAD; and the runs with an agent: write,
// answer, curate (step 7: a few redundant tests removed, proven).
func testCmd(args []string) int {
	fs := newFlags("test")
	repo := fs.String("repo", ".", "repository to check")
	base := fs.String("base", "", "check: the revision the change is proven red on: its merge base with HEAD, as on a merge request")
	issue := fs.Int("issue", 0, "write: the ready issue whose scenarios the tests check")
	mr := fs.Int("merge-request", 0, "answer: the tester's Draft whose objections it answers, the first waiting")
	stateOnly := fs.Bool("state", false, "answer: run nothing, print the Draft's state, `due <state>`, `tried <state>` (its answer ran on it already) or `none` (no objection waits)")
	tried := fs.String("tried", "", "answer: run nothing, write on the Draft that its answer ran on this state, as --state printed it: the reconciler starts none again on it")
	ai := fs.String("ai", "", "write, answer, curate: agent: none, claude, cmd:<command> (default: the project's `ai` setting, else none)")
	forgeSpec := fs.String("forge", "", "write, answer, curate: forge: github, gitlab, local, fake:<file> (default: the project's `forge` setting)")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	noApply := fs.Bool("no-apply", false, "write, answer, curate: judge, apply nothing; a job apart applies it with `workline apply <run>`, holding the write token and no agent's key")
	history := fs.String("history", "", "measure, curate: the curator's history file, read before and written after (curate: the folder it weighed); CI passes it from one run to the next as an artifact (missing: the first measure)")
	var summaryFiles multi
	fs.Var(&summaryFiles, "summary", "measure: also add the measures to this file, for a CI job's page (repeatable; a file named .html gets HTML)")
	sub, code, done := parseAfter(fs, args, "check, measure, curate, write or answer")
	if done {
		return code
	}
	switch {
	case sub == "write":
		if *issue <= 0 {
			return misuse(fs, "write needs --issue <n>, the ready issue to write the tests of")
		}
		return testRun(*repo, *roles, *ai, *forgeSpec, "issue", &forge.Target{Kind: "issue", ID: *issue}, *noApply, *asJSON)
	case sub == "answer":
		if *mr <= 0 {
			return misuse(fs, "answer needs --merge-request <n>, the tester's Draft whose objections it answers")
		}
		if *stateOnly || *tried != "" {
			return answerStateCmd(*repo, *forgeSpec, *mr, *tried, *asJSON)
		}
		return testRun(*repo, *roles, *ai, *forgeSpec, "objection", &forge.Target{Kind: "merge-request", ID: *mr}, *noApply, *asJSON)
	case sub == "curate":
		// The measures it weighs, and where it keeps the folder it weighed.
		if *history != "" {
			h, _ := filepath.Abs(*history)
			_ = os.Setenv(tester.HistoryEnv, h)
		}
		return testRun(*repo, *roles, *ai, *forgeSpec, "curate", nil, *noApply, *asJSON)
	case sub == "measure":
		if *noApply {
			return misuse(fs, "measure applies nothing: --no-apply goes with write, answer or curate")
		}
	case sub != "check":
		return misuse(fs, fmt.Sprintf("unknown command %q: check, measure, curate, write or answer", sub))
	case *noApply:
		return misuse(fs, "check proves and applies nothing: --no-apply goes with write, answer or curate")
	case strings.TrimSpace(*base) == "":
		// An unset variable in a CI job: never read as no base at all.
		return misuse(fs, "--base names no revision (an unset variable?): give the base the change is proven red on")
	}
	abs, _ := filepath.Abs(*repo)
	rolesDir, err := resolveRoles(*roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	r, err := role.Load(rolesDir, "tester")
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	cfg, err := role.LoadProjectConfig(abs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	s, err := tester.SettingsFrom(r.MergedSettings(cfg))
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if sub == "measure" {
		m := tester.Measure(abs, *history, s)
		res := &runner.Result{Status: m.Status, Summary: m.Summary, Findings: m.Findings, Applied: []string{}, Refused: []string{}}
		sum := wlreport.RoleSummary("test measure", "", res)
		sum.Lines = m.Lines
		if err := wlreport.AppendSummary(summaryFiles, sum); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		if *asJSON {
			out, _ := json.MarshalIndent(res, "", "  ")
			fmt.Println(string(out))
			sayReasons(res)
		} else {
			report(res)
			for _, l := range m.Lines {
				fmt.Println(l)
			}
		}
		return exitFor(m.Status)
	}
	v := tester.Check(abs, *base, s)
	res := &runner.Result{Status: v.Status, Summary: v.Summary, Findings: v.Findings, Applied: []string{}, Refused: []string{}}
	if *asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return exitFor(v.Status)
}

// testRun runs the tester on one target (docs/adr/0055-the-tester-writes-the-acceptance-tests-before-the-code.md). On an issue, write
// (step 2): the agent writes a test a scenario, post proves them red on
// the base, and the engine commits them on workline/tester/issue-<n>,
// opened as a Draft. On its Draft, answer (step 3): the first objection
// waiting, kept or rewritten, its own commit pushed on the branch. With no
// target, curate (step 7): a folder's redundant tests removed, proven with
// no agent, on workline/tester/curate-<folder>.
// answerStateCmd prints a tester's Draft's state as its answer run reads
// it, or writes that its answer ran on tried (#1701): no agent, no run.
func answerStateCmd(repo, spec string, id int, tried string, asJSON bool) int {
	abs, _ := filepath.Abs(repo)
	f, err := forge.Open(spec, abs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 2
	}
	if f == nil {
		fmt.Fprintln(os.Stderr, "workline: "+forge.Missing)
		return 2
	}
	var said string
	if tried != "" {
		if err := states.MarkAnswerTried(f, id, tried); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 3
		}
		said = "tried " + tried
	} else {
		state, waiting, done, err := states.AnswerState(abs, f, id)
		switch {
		case err != nil:
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 3
		case !waiting:
			said = "none"
		case done:
			said = "tried " + state
		default:
			said = "due " + state
		}
	}
	if asJSON {
		out, _ := json.MarshalIndent(&runner.Result{Status: verdict.Pass, Summary: said, Applied: []string{}, Refused: []string{}}, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Println(said)
	}
	return 0
}

func testRun(repo, roles, ai, forgeSpec, event string, target *forge.Target, noApply, asJSON bool) int {
	abs, _ := filepath.Abs(repo)
	rolesDir, err := resolveRoles(roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	absRoles, _ := filepath.Abs(rolesDir)
	res := runner.Run(runner.Options{Repo: abs, RolesDir: absRoles, Role: "tester", Event: event, AI: ai,
		Forge: forgeSpec, Target: target, NoApply: noApply, OpenMergeRequest: event == "issue" || event == "curate",
		Command: "workline test " + map[bool]string{true: "write", false: event}[event == "issue"]})
	if !noApply && res.Status == verdict.Pass {
		res.Findings = append(res.Findings, states.CountRuns(nil, 0, []string{res.RunDir})...) // an answer's tokens, on its issue (docs/adr/0064-size-is-a-target-not-a-wall.md)
	}
	if asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return exitFor(res.Status)
}
