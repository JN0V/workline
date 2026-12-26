// Package tester holds the tester's checks that need no agent (ADR-0055):
// the red-first check, which proves from the project's own test runner's
// JUnit XML report that each test a change adds fails on its base.
package tester

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/runner/worktree"

	"github.com/JN0V/workline/internal/base/mask"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/proc"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/checks/testdef"
	"github.com/JN0V/workline/internal/forge"
)

// Settings are the tester's project settings the check reads
// (roles/tester/role.yaml).
type Settings struct {
	// Command runs the project's tests and writes a JUnit XML report;
	// {report} in it is the report's path.
	Command string `json:"test-command"`
	// Report is where the command writes the report, from the
	// repository's root: a path, or a pattern, `**` spanning folders
	// (`**/build/test-results/**/*.xml`), each file it names read. The
	// files it names are removed before a run, but those git tracks, a
	// nested repository holds, or a folder linked outside the root leads
	// to: those are read, never removed.
	Report string `json:"test-report"`
	// Paths are the test files, as patterns (`**` spans folders); unset,
	// the generic ones (testdef, ADR-0065). Homes: where a test's code
	// lives (Tests).
	Paths []string       `json:"test-paths"`
	Homes []testdef.Home `json:"test-homes"`
	// ModuleFiles name the file marking a build module's folder
	// (`build.gradle.kts`, `pom.xml`): set, `{packages}` is the modules
	// a change touches, not the folders holding tests (#1176).
	ModuleFiles []string `json:"module-files"`
	// CodeLinesMax caps the lines of code and tests given to the agent
	// when it writes an issue's tests, all files together.
	CodeLinesMax int `json:"code-lines-max"`
	// MaxTurns caps the turns of an agent that reads the project itself
	// (ADR-0063 §8), told in its task; 0, none told.
	MaxTurns int `json:"ai-max-turns"`
	// Exchanges bounds an objection's thread: the tester's answers in it
	// before the product owner settles it; objected to again after,
	// the issue is blocked (ADR-0055, ADR-0059).
	Exchanges int `json:"objection-exchanges"`
	// BuildErrors tell, by ecosystem, a build a new test broke by a name
	// the code lacks from one broken otherwise.
	BuildErrors []BuildErrors `json:"build-errors"`
	// The judge of a broken build may read the base first (ADR-0045):
	// its rounds of reads, and the lines read, all rounds together.
	JudgeReadRounds int `json:"judge-read-rounds"`
	JudgeReadMax    int `json:"judge-read-lines-max"`
	// The curator's measures (`workline test measure`): the command run,
	// when not the test command (one writing a coverage report too); the
	// runs a measure; the slowest tests named; the window of measures a
	// test never red is counted over; the corpus's time budget; the
	// coverage report the command writes, Go's profile or LCOV.
	CuratorCommand  string `json:"curator-command"`
	CuratorRuns     int    `json:"curator-runs"`
	CuratorSlowest  int    `json:"curator-slowest"`
	CuratorWindow   int    `json:"curator-window"`
	SuiteMaxSeconds int    `json:"suite-max-seconds"`
	CoverageReport  string `json:"coverage-report"`
	// The curator's removals (`workline test curate`, step 7): the test
	// files it may change; files listing tests it never removes; the
	// tests a run removes, an indicator (past it, said, never refused);
	// the proof's command on the touched
	// folders ({packages}), and the mutation tool's on each ({package}),
	// writing MutationReport; the proof's time budget, in seconds.
	CuratorPaths    []string `json:"curator-paths"`
	CuratorKeep     []string `json:"curator-keep"`
	Removals        int      `json:"curator-removals"`
	ProofCommand    string   `json:"curator-proof-command"`
	MutationCommand string   `json:"curator-mutation-command"`
	MutationReport  string   `json:"curator-mutation-report"`
	ProofSeconds    int      `json:"curator-proof-seconds"`
	// DraftCommand proves a Draft's tests red on the base on the folders
	// that hold them alone ({packages}), base and tests, and green on its
	// pull request's head; unset, or naming no {packages}: test-command,
	// the whole suite (#979).
	DraftCommand string `json:"draft-command"`
	// Gates name the environment variables the tester's own tests are
	// gated behind (`WORKLINE_DOCS_TESTS`): a test that skips itself
	// unless one is set. Red-first, the green proof and the developer's
	// proof run with each set to 1 (gated), so a gated test is run and
	// judged, never skipped and red (#2600); any other skip stays red.
	Gates []string `json:"test-gates"`
	// gated, when set, runs the test command with each of Gates set.
	gated bool
	// deadline, when set, stops a test command past it (the proof's
	// budget); budget names the setting it comes of, when not
	// curator-proof-seconds.
	deadline time.Time
	budget   string
	// whole, when set, runs the test command past suite-max-seconds: the
	// curator's measure times the corpus, and warns over it.
	whole bool
	// tests, when set, are the change's test files: a run stopped at its
	// time says which of them no report written by then holds (#1425).
	tests []string
	// packages, when set, are the folders a run of Command takes in its
	// {packages}: those of them its tree holds.
	packages []string
	// issue, when set, is the text of the issue the tests are written
	// for: a missing name it names verbatim, the base lacking it, is red
	// at once; any other broken build is the judge's (ADR-0065).
	issue string
	// guards, when set, are the tests declared to guard a scenario kept
	// as today: green on the base, never refused for it.
	guards []string
	// frozen, when set, are the ids of the guards accepted when the tests
	// an answer rewrites were frozen: guards still, declared again or not.
	frozen []string
	// before, when set, is the output of the run on the base without the
	// change's tests, its folder taken off: what a run with them said
	// beside it is quoted (told).
	before string
}

// UnsetRemovals is curator-removals where the settings hold none, a
// project having set it to null: 1, as the curator always read it.
const UnsetRemovals = 1

// SettingsFrom reads the tester's merged settings.
func SettingsFrom(m map[string]any) (Settings, error) {
	s := Settings{Removals: UnsetRemovals} // kept where the settings hold none
	data, err := json.Marshal(m)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("the tester's settings: %w", err)
	}
	if testdef.Check(s.Homes) != nil {
		s.Homes = nil // ignored, as every role does: the generic homes; doctor says why
	}
	d := s.Tests()
	s.Paths, s.Homes = d.Paths, d.Homes
	return s, nil
}

// Tests is the project's one definition of a test file, every role's
// (ADR-0065, change 3): its test-paths and test-homes, each unset the
// generic one.
func (s Settings) Tests() testdef.Def { return testdef.From(s.Paths, s.Homes) }

// Check is the red-first check on the change from the merge base of base
// and HEAD to HEAD, as committed: the tests HEAD's report holds that the
// base's does not are the new ones; each must fail on the base with the
// change's test files laid on it, and, when the change touches more than
// tests, pass on HEAD. No report read is never a pass. A build broken
// past the fast path, with no agent to judge it, is red unproven: a
// person reads it (ADR-0065).
func Check(repo, base string, s Settings) *verdict.Verdict {
	s.gated = true
	p := prove(repo, base, s)
	if p.doubt != nil && p.doubt.built() && p.v.Status == verdict.Pass {
		return p.doubt.waiting(*p.v)
	}
	return p.v
}

// proof is what the red proof found: its verdict and the new tests. When
// the build broke on the base otherwise than the fast path passes, doubt
// holds the facts the judge reads, and the verdict is the one its yes
// gives.
type proven struct {
	v     *verdict.Verdict
	added []string
	// errored: the added ids the red run wrote with no class, failed, or
	// that may be a runner's record of their suite, alone in it
	errored []string
	doubt   *doubt
	errs    []buildError // the errors of the build with the tests on the base
}

// prove is Check, with the new tests it found, sorted, and its doubt.
func prove(repo, base string, s Settings) proven {
	refused := func(v *verdict.Verdict) proven { return proven{v: v} }
	if v := unset(s); v != nil {
		return refused(v)
	}
	ch, err := changeOf(repo, base, s.Paths)
	if err != nil {
		return refused(refuse("the red-first check did not run", verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}))
	}
	s.tests = ch.tests
	// Said "without the new tests": a refusal of this run is the base's,
	// never read as the new tests not reporting (#2092).
	baseRun, f := run(repo, ch.base, nil, "", s, "on the base, without the new tests ("+wording.Short(ch.base)+")")
	// No report and exit 0 on the base: a module with no test yet, as
	// Gradle skips one (NO-SOURCE), is an empty run, none green (#2091).
	var empty *verdict.Finding
	if f != nil && f.Rule == "report-missing" && baseRun.failure == exitedZero {
		empty, f = f, nil
	}
	if f != nil {
		return refused(refuse("the red-first check did not run", *f))
	}
	s.before = unrooted(baseRun.output, baseRun.roots)
	// A run that wrote no report is read by its compiler's lines when it
	// is the one where the change's tests were laid on the base: a build
	// that stops at the tests' compiling writes none (Gradle's), and that
	// is no proof yet either way (#1192).
	onHead := len(ch.other) > 0
	headRun, f := run(repo, ch.head, nil, "", s, "on the head "+wording.Short(ch.head))
	var noReport *verdict.Finding
	switch {
	case f != nil && !onHead && f.Rule == "report-missing":
		noReport = f
	case f != nil:
		return refused(refuse("the red-first check did not run", *f))
	}
	// Tests alone changed: the head is the base with its tests, and red
	// there is all a change holding no code yet can prove.
	redRun := headRun
	if onHead {
		if redRun, f = run(repo, ch.base, ch.tests, ch.head, s, "on the base "+wording.Short(ch.base)+" with the change's tests"); f != nil {
			if f.Rule != "report-missing" {
				return refused(refuse("the red-first check did not run", *f))
			}
			noReport = f
		}
	}
	// The build where the change's tests were laid on the base: each error
	// a missing name the base lacks and the issue names is red, proven
	// (the fast path); any other error is the judge's to read, its facts
	// raw (ADR-0065, change 1).
	rules, _ := compileBuildErrors(s.BuildErrors) // unset said a bad one
	errs := buildErrorsIn(redRun.output, ch.tests, rules, redRun.roots...)
	// On the head, a test file of the change that does not build, but for
	// a name the code lacks, holds no test that ran: the build is said
	// broken, its lines quoted, no side blamed (the test, the code or the
	// command), never a red test read as the change's fault (#1283:
	// pytest that cannot import the project).
	if onHead {
		if broken := brokenTests(buildErrorsIn(headRun.output, ch.tests, rules, headRun.roots...)); len(broken) > 0 {
			var lines []string
			for _, e := range broken {
				lines = append(lines, e.line)
			}
			return refused(&verdict.Verdict{Status: verdict.Block, Summary: "the change's tests do not build on the head",
				Findings: []verdict.Finding{{Rule: "build-broken", Where: broken[0].file,
					Message: fmt.Sprintf("the build broke on the head in the change's tests (%s): no test there ran, so none is proven green; "+
						"the tests, the change's code or the test command is to mend, as the lines tell",
						clipRunes(mask.Mask(sample(lines)), quoteMax))}}})
		}
	}
	if noReport != nil && len(errs) == 0 {
		if empty != nil {
			// None with the tests either, and no build error read: the
			// command writes no report at all, the base's finding.
			return refused(refuse("the red-first check did not run", *empty))
		}
		// No report and no error a row reads: the tests' own to mend,
		// asked again with what the command said, never final.
		return refused(&verdict.Verdict{Status: verdict.Block, Summary: "the test command wrote no report with the change's tests, and no error a build-errors row reads",
			Findings: []verdict.Finding{*noReport}})
	}
	reader := &redFirst{repo: repo, base: ch.base, issue: s.issue,
		code: sync.OnceValue(func() string {
			if !onHead {
				return ""
			}
			// The code's diff alone: a name the tests write is not one
			// the change's code touches.
			out, _ := gitcmd.Output(repo, append([]string{"--literal-pathspecs", "diff", "--no-color", "-U0", ch.base, ch.head, "--"}, ch.other...)...)
			return changedLines(out)
		}),
		test: testFiles(repo, ch.head), at: ch.head, tests: ch.tests, before: s.before}
	var dbt *doubt
	if len(errs) > 0 && !reader.fast(errs) {
		dbt = &doubt{Facts: reader.facts(errs, unrooted(redRun.output, redRun.roots)), Base: ch.base}
		for _, e := range errs {
			dbt.Lines = append(dbt.Lines, e.line)
			if dbt.Where == "" && e.inTest {
				dbt.Where = e.file
			}
		}
		dbt.Where = cmp.Or(dbt.Where, errs[0].file)
	}
	byName := len(errs) > 0
	// A base test the red run lacks was not built there. Beside code, the
	// red run holds every base test file (deleted ones are not laid on
	// it), so each one it lacks is unbuilt; one the red run alone names is
	// the runner's own record of the build that failed (gotestsum's
	// TestMain), never in the head's report. Tests alone, the red run is
	// the head, which lacks the tests deleted too: unbuilt are the tests
	// of a suite (a Go package) none of whose base tests ran where a new
	// red id is the build's record, not a test proven red — only when it
	// has the record's shape: the suite's one case in the head's report,
	// with no classname (a collection error) or named TestMain
	// (gotestsum's). A suite whose old tests were all deleted, and new ones
	// added, keeps its new tests counted; a new suite's record is one when
	// the build broke by a missing name.
	var added, unbuilt, records []string
	lost := map[string]bool{} // suites none of whose base tests ran
	if !onHead {
		for id := range baseRun.results {
			lost[baseRun.suite[id]] = true
		}
		for id := range redRun.results {
			if _, ok := baseRun.results[id]; ok {
				delete(lost, redRun.suite[id])
			}
		}
	}
	for id := range headRun.results {
		if _, ok := baseRun.results[id]; ok {
			continue
		}
		if !onHead && headRun.results[id] == failed && (lost[headRun.suite[id]] || byName) && headRun.buildRecord(id) {
			records = append(records, id)
			continue
		}
		added = append(added, id)
	}
	broke := map[string]bool{} // tests alone: a lost suite with no build record lost its tests to a deletion
	for _, id := range records {
		broke[headRun.suite[id]] = true
	}
	for id := range baseRun.results {
		if !onHead && !broke[baseRun.suite[id]] {
			continue
		}
		if _, ok := redRun.results[id]; !ok {
			unbuilt = append(unbuilt, id)
		}
	}
	// Tests alone: a runner's record of a suite, beside what names the
	// suite's tests, is no test (#1325).
	var suiteRecords []string
	held := heldBy(ch.tests, reader.test)
	if !onHead {
		added, suiteRecords = headRun.suiteRecords(added, byName, held)
	}
	// Tests alone, broken by a missing name: no report names the tests
	// that did not build, so their files do, as file:name.
	if !onHead && byName {
		names, err := unbuiltTests(repo, ch, headRun, errs, rules)
		if err != nil {
			return refused(refuse("the red-first check did not run", verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}))
		}
		added = append(added, names...)
	}
	slices.Sort(added)
	slices.Sort(unbuilt)
	slices.Sort(records)
	slices.Sort(suiteRecords)
	v := &verdict.Verdict{Status: verdict.Pass}
	if len(suiteRecords) > 0 {
		v.Findings = append(v.Findings, verdict.Finding{Rule: "suite-record", Level: "info", Where: s.Report,
			Message: fmt.Sprintf("%s: red by an error, its name in none of the change's test files, beside its suite's tests: "+
				"the runner's record of the suite, not a test; not frozen", sample(suiteRecords))})
	}
	if len(unbuilt) > 0 && !byName {
		msg := fmt.Sprintf("%d of the base's tests are not in the report on the base with the change's tests (%s): their build broke there, "+
			"so a new test is red by a missing name, not by its own assertion", len(unbuilt), sample(unbuilt))
		if len(records) > 0 {
			msg += fmt.Sprintf("; %s, the runner's record of that build, is not counted as a new test", sample(records))
		}
		v.Findings = append(v.Findings, verdict.Finding{Rule: "tests-not-built", Level: "warn", Where: s.Report, Message: msg})
	}
	if len(added) == 0 {
		v.Summary = "no new test in the test report: nothing to prove red"
		if len(ch.tests) > 0 {
			v.Findings = append(v.Findings, verdict.Finding{Rule: "no-new-test", Level: "warn", Where: s.Report,
				Message: fmt.Sprintf("the change touches %d test file(s) (%s) but its report names no test the base's does not: a build that fails names none", len(ch.tests), sample(ch.tests))})
		}
		return proven{v: v, doubt: dbt, errs: errs}
	}
	missing, red, guards := 0, 0, []string{}
	for _, id := range added {
		switch r, ok := redRun.results[id]; {
		case !ok:
			missing++ // not built on the base: a missing name, red
		case r == failed:
			red++
		case r == passed && (slices.Contains(s.frozen, id) || slices.ContainsFunc(s.guards, func(g string) bool { ids, _ := declaredIn(g, added, ch.tests); return slices.Contains(ids, id) })):
			guards = append(guards, id) // a guard of a scenario kept as today: green there, as it must be
		case r == passed:
			v.Findings = append(v.Findings, verdict.Finding{Rule: "test-green-on-base", Where: id,
				Message: greenOnBase})
		case r == skipped:
			v.Findings = append(v.Findings, verdict.Finding{Rule: "test-green-on-base", Where: id,
				Message: skippedOnBase})
		}
		if slices.Contains(s.frozen, id) {
			f := verdict.Finding{Rule: "guard-frozen", Level: "info", Where: id, Message: "a guard when frozen, still passes on the base, as it must"}
			if r, ok := redRun.results[id]; !ok || r != passed {
				f.Level, f.Message = "warn", "a guard when frozen, no longer passes on the base with the rewrite: it guards nothing kept as today"
			}
			v.Findings = append(v.Findings, f)
		}
		if !onHead {
			continue
		}
		switch r, ok := headRun.results[id]; {
		case !ok:
			v.Findings = append(v.Findings, verdict.Finding{Rule: "test-red-on-head", Where: id, Message: "is not in the head's report: it did not run there"})
		case r == failed:
			v.Findings = append(v.Findings, verdict.Finding{Rule: "test-red-on-head", Where: id, Message: "fails on the head: the change does not do what it checks"})
		case r == skipped:
			v.Findings = append(v.Findings, verdict.Finding{Rule: "test-red-on-head", Where: id, Message: "is skipped on the head: a skipped test is not green"})
		}
	}
	if missing+red == 0 { // guards with no red test show nothing the base lacks: a bug not shown; those frozen stand beside red ones
		guards = slices.DeleteFunc(guards, func(id string) bool {
			if slices.Contains(s.frozen, id) {
				return false
			}
			v.Findings = append(v.Findings, verdict.Finding{Rule: "test-green-on-base", Where: id, Message: greenOnBase})
			return true
		})
	}
	v.Summary = fmt.Sprintf("%d new test%s, red on the base", len(added), wording.Plural(len(added), "", "s"))
	if onHead {
		v.Summary += ", green on the head"
	}
	if len(guards) > 0 {
		v.Summary += fmt.Sprintf(" but %s, a guard of a scenario kept as today, green there", codes(guards))
	}
	if missing > 0 {
		// Said: the fast path passed it, without the judge (ADR-0065).
		why := "a missing name the issue names"
		switch {
		case dbt != nil:
			why = "a broken build"
		case s.issue == "":
			why = "a missing name the change's code adds"
		}
		v.Summary += fmt.Sprintf(" (%d not built there, %s)", missing, why)
	}
	// The tests alone skip none of the base's: a test that ran on the
	// base and is skipped with them was changed by them, whatever lines
	// they kept (#1259: a skip inserted in a test of a file shared with
	// the base). An inserted line that leaves it running is the
	// reviewer's to judge.
	if !onHead {
		var skippedNow []string
		for id, r := range baseRun.results {
			if now, ok := redRun.results[id]; ok && r != skipped && now == skipped {
				skippedNow = append(skippedNow, id)
			}
		}
		slices.Sort(skippedNow)
		for _, id := range skippedNow {
			v.Findings = append(v.Findings, verdict.Finding{Rule: "base-test-skipped", Where: id,
				Message: "ran on the base, and is skipped with the change's tests: a test already there is never skipped nor weakened; add the new tests beside it"})
		}
	}
	for _, f := range v.Findings {
		if f.Level == "" {
			v.Status = verdict.Block
			v.Summary = fmt.Sprintf("%d new test%s, not each red on the base then green on the head", len(added), wording.Plural(len(added), "", "s"))
			break
		}
	}
	// Each new test red when it ran on the base, the line it failed on
	// read and said, per test, on the Draft, and put to the judge: is
	// each its Then, or its setup (#2482)? No word list decides it.
	if v.Status == verdict.Pass {
		output := unrooted(redRun.output, redRun.roots)
		var reds, failures []string
		for _, id := range added {
			if redRun.results[id] != failed {
				continue
			}
			line := failingLine(redRun, id, output, s.before)
			reds = append(reds, id+": "+line)
			failures = append(failures, failure(redRun, id, output, s.before))
			v.Findings = append(v.Findings, verdict.Finding{Rule: "red-read", Level: "info", Where: id,
				Message: fmt.Sprintf("%s fails on the base on: %s", id, line)})
		}
		if len(reds) > 0 {
			if dbt == nil {
				dbt = &doubt{Base: ch.base, Where: cmp.Or(first(ch.tests), s.Report)}
				dbt.Facts = reader.ranFacts(failures, nil, output)
			} else {
				dbt.Facts = reader.ranFacts(failures, errs, output)
			}
			dbt.Ran = reds
		}
	}
	// A new id the red run wrote with no class, failed, may be the
	// runner's record of a file it could not collect, not a test case: the
	// green proof hands it to the judge when it is gone (renamed.go). So
	// is a suite record (suiteRecord) kept, alone in its suite.
	var errored []string
	for _, id := range added {
		if redRun.results[id] == failed && (redRun.classless[id] || !onHead && headRun.suiteRecord(id, held)) {
			errored = append(errored, id)
		}
	}
	return proven{v: v, added: added, errored: errored, doubt: dbt, errs: errs}
}

// first is l's first item, "" when it holds none.
func first(l []string) string {
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

// brokenTests is the errors in the change's test files that are no name
// the code lacks.
func brokenTests(errs []buildError) []buildError {
	return slices.DeleteFunc(errs, func(e buildError) bool { return !e.inTest || e.missing })
}

// unbuiltTests is the tests the change's test files declare, by the
// test-name of the ecosystems whose errors broke the build, that the
// head's report does not name: they did not build, as file:name. A test
// the base's own file declares is the base's, in a file the change adds
// to, never a new one (#1259): told by its file, never by a name another
// file's test may share. An ecosystem with no test-name (the generic
// pack's) names no test: each test file the change adds that holds one
// of that ecosystem's errors, no row naming a test of it nor the head's
// report, is one test, named by the file alone, which proves only that
// the file is there (#1293). A file the build did not break on (a
// helper, a fixture) is no test.
func unbuiltTests(repo string, ch *change, head ran, errs []buildError, rules []buildRules) ([]string, error) {
	used := map[int]bool{}
	broken := map[string]bool{} // the files holding an error of a row with no test-name
	for _, e := range errs {
		used[e.rules] = true
		if e.rules < len(rules) && rules[e.rules].testName == nil {
			broken[e.file] = true
		}
	}
	ran := func(name, file string) bool {
		for id := range head.results {
			if id == name || namedAs(id, name, file) {
				return true
			}
		}
		return false
	}
	var out []string
	for _, file := range ch.tests {
		content, err := gitcmd.Output(repo, "show", ch.head+":"+file)
		if err != nil {
			return nil, err
		}
		old, err := gitcmd.Output(repo, "show", ch.base+":"+file) // an error: a new file
		isNew := err != nil
		declares := false // a used row names a test of the file
		for i, r := range rules {
			if !used[i] || r.testName == nil {
				continue
			}
			base := testNames(old, r)
			for _, name := range testNames(content, r) {
				declares = true
				if !ran(name, file) && !slices.Contains(base, name) {
					out = append(out, file+":"+name)
				}
			}
		}
		if broken[file] && !declares && isNew && len(head.ofFile(file)) == 0 {
			out = append(out, file)
		}
	}
	return out, nil
}

// unset is the check's refusal when test-command or test-report is not
// set, never a pass; nil when both are.
func unset(s Settings) *verdict.Verdict {
	switch {
	case strings.TrimSpace(s.Command) == "":
		return refuse("the red-first check did not run", verdict.Finding{Rule: "setting-missing", Where: "test-command",
			Message: "no test command: set roles.tester.settings.test-command in .workline/config.yaml, the command running the project's tests " +
				"and writing a JUnit XML report to {report}, as `pytest --junitxml={report}` or `gotestsum --junitfile {report} ./...`"})
	case strings.TrimSpace(s.Report) == "":
		return refuse("the red-first check did not run", verdict.Finding{Rule: "setting-missing", Where: "test-report",
			Message: "no test report: set roles.tester.settings.test-report, where the test command writes its JUnit XML report"})
	}
	if why := reportInTree(s.Report); why != "" {
		return refuse("the red-first check did not run", verdict.Finding{Rule: "setting-invalid", Where: "test-report", Message: why})
	}
	for _, m := range s.ModuleFiles {
		if strings.ContainsAny(m, `/\`) {
			return refuse("the red-first check did not run", verdict.Finding{Rule: "setting-invalid", Where: "module-files",
				Message: fmt.Sprintf("module-files %q holds a folder: give a file's name alone, as `build.gradle.kts` or `*.csproj`, matched in each folder", m)})
		}
	}
	if _, err := compileBuildErrors(s.BuildErrors); err != nil {
		return refuse("the red-first check did not run", verdict.Finding{Rule: "setting-invalid", Where: "build-errors", Message: err.Error()})
	}
	for _, g := range s.Gates {
		if !envName.MatchString(g) {
			return refuse("the red-first check did not run", verdict.Finding{Rule: "setting-invalid", Where: "test-gates",
				Message: fmt.Sprintf("test-gates %q is no environment variable's name: letters, digits and `_`, not starting with a digit", g)})
		}
	}
	return nil
}

// envName is an environment variable's name, as test-gates holds them.
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// gateEnv is each of the tester's gates set to 1, when s runs gated;
// none else.
func (s Settings) gateEnv() []string {
	if !s.gated {
		return nil
	}
	var env []string
	for _, g := range s.Gates {
		env = append(env, g+"=1")
	}
	return env
}

// keyed is command as the kept ids know it (runcache.go): its gates set
// before it, a run with them naming other skips than one without.
func (s Settings) keyed(command string) string {
	if env := s.gateEnv(); len(env) > 0 {
		return strings.Join(env, " ") + " " + command
	}
	return command
}

func refuse(summary string, f verdict.Finding) *verdict.Verdict {
	return &verdict.Verdict{Status: verdict.Block, Summary: summary, Findings: []verdict.Finding{f}, Final: true}
}

// change is the commits from the merge base to HEAD: the test files they
// add or change (a deleted one is the base's, never laid on it), and the
// other files they touch.
type change struct {
	base, head string
	tests      []string
	other      []string
}

func changeOf(repo, base string, paths []string) (*change, error) {
	if _, err := gitcmd.Output(repo, "rev-parse", "--verify", "--quiet", base+"^{commit}"); err != nil {
		return nil, fmt.Errorf("%s is not a commit here (misspelled, or not fetched): the tests the change adds cannot be told", base)
	}
	head, err := gitcmd.Output(repo, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	mb, err := gitcmd.Output(repo, "merge-base", base, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("the merge base of %s and HEAD is not known (a shallow clone?): %v", base, err)
	}
	c := &change{base: strings.TrimSpace(mb), head: strings.TrimSpace(head)}
	out, err := gitcmd.Output(repo, "-c", "core.quotePath=false", "diff", "--no-renames", "--name-status", "-z", "--no-relative", c.base, c.head, "--")
	if err != nil {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		status, name := fields[i], fields[i+1]
		switch {
		case !pathglob.Any(paths, name):
			c.other = append(c.other, name)
		case status != "D":
			c.tests = append(c.tests, name)
		}
	}
	return c, nil
}

// ran is a run's tests: each one's result, and its suite, by id; the ids
// written with no classname.
type ran struct {
	output    string // the command's, stdout and stderr
	failure   string // why the command exited non-zero, "" when it exited 0
	results   map[string]result
	suite     map[string]string
	classless map[string]bool
	erred     map[string]string // the name of each case red by an error alone (readJUnit)
	faults    map[string]string // what the report says of each red case, when it says any (readJUnit)
	roots     []string          // the folder it ran in, its links resolved too: an error's absolute path below it is from the root
	reports   []string          // the report files read, this run's
}

// buildRecord says whether id has the shape of a runner's record of a
// build that failed: its suite's only case, with no classname or named
// TestMain (gotestsum's).
func (r ran) buildRecord(id string) bool {
	for other, s := range r.suite {
		if other != id && s == r.suite[id] {
			return false
		}
	}
	return r.classless[id] || id == "TestMain" || strings.HasSuffix(id, ".TestMain")
}

// suiteRecord says whether id may be a runner's record of its suite, not
// a test: red by an error alone, its name, past a parameter's mark, in
// none of the change's test files (PlatformIO's `native:<suite>`, a
// collection error's module).
func (r ran) suiteRecord(id string, held func(string) bool) bool {
	name, ok := r.erred[id]
	return ok && r.results[id] == failed && !held(name)
}

// suiteRecords splits added, the new ids of the tests alone, into tests
// and a runner's records of a suite: a suiteRecord beside what names that
// suite's tests (another new case of its suite that is none, or, the
// build broken by a missing name, the tests named from their files).
// Alone, it is the only word of its tests: kept, marked errored.
func (r ran) suiteRecords(added []string, byName bool, held func(string) bool) (tests, records []string) {
	named := map[string]bool{} // suites a new case that is no record names
	for _, id := range added {
		if !r.suiteRecord(id, held) {
			named[r.suite[id]] = true
		}
	}
	for _, id := range added {
		if r.suiteRecord(id, held) && (byName || named[r.suite[id]]) {
			records = append(records, id)
			continue
		}
		tests = append(tests, id)
	}
	return tests, records
}

// heldBy says whether a test's name, cut at a parameter's mark, is in one
// of files, read by read.
func heldBy(files []string, read func(string) string) func(string) bool {
	return func(name string) bool {
		if i := strings.IndexAny(name, "[("); i > 0 {
			name = name[:i]
		}
		name = strings.TrimSpace(name)
		for _, f := range files {
			if strings.Contains(read(f), name) {
				return true
			}
		}
		return name == ""
	}
}

// run checks rev out apart, the files given laid on it as from holds them,
// runs the test command there and reads its report.
func run(repo, rev string, files []string, from string, s Settings, where string) (ran, *verdict.Finding) {
	tree, done, f := checkout(repo, rev)
	if f != nil {
		return ran{}, f
	}
	defer done()
	for _, file := range files {
		if _, err := gitcmd.Output(tree, "-c", "core.hooksPath=/dev/null", "--literal-pathspecs", "checkout", from, "--", file); err != nil {
			return ran{}, &verdict.Finding{Rule: "check-error", Where: file, Message: fmt.Sprintf("%s could not be laid on %s: %v", file, wording.Short(rev), err)}
		}
	}
	if len(s.packages) > 0 {
		// The folders this tree holds: one the base lacks holds none of
		// its tests, and a runner named a folder that is not there fails.
		var here []string
		for _, p := range s.packages {
			if fi, err := os.Stat(filepath.Join(tree, filepath.FromSlash(p))); err == nil && fi.IsDir() {
				here = append(here, p)
			}
		}
		if len(here) == 0 {
			return ran{results: map[string]result{}, suite: map[string]string{}, classless: map[string]bool{}}, nil
		}
		s.Command = strings.ReplaceAll(s.Command, "{packages}", strings.Join(here, " "))
	}
	r, f := runIn(tree, s, where)
	r.roots = rootsOf(tree)
	if f == nil && len(files) == 0 {
		keepIDs(repo, rev, s.keyed(s.Command), s.Report, r)
	}
	return r, f
}

// checkout checks rev out apart; done removes the checkout.
func checkout(repo, rev string) (tree string, done func(), f *verdict.Finding) {
	tree, err := os.MkdirTemp("", "workline-test-")
	if err != nil {
		return "", nil, &verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}
	}
	if err := worktree.Worktree(repo, rev, tree); err != nil {
		return "", nil, &verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}
	}
	return tree, func() { worktree.RemoveWorktree(repo, tree) }, nil
}

// exitedZero is a run's failure when it wrote no report and exited 0.
const exitedZero = "it exited 0"

// runIn runs the test command in tree and reads its report.
func runIn(tree string, s Settings, where string) (ran, *verdict.Finding) {
	if why := reportInTree(s.Report); why != "" {
		return ran{}, &verdict.Finding{Rule: "setting-invalid", Where: "test-report", Message: why}
	}
	report := filepath.Join(tree, filepath.FromSlash(s.Report))
	kept, err := clearReports(tree, s.Report) // a past run's report is not this run's
	if err != nil {
		return ran{}, &verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}
	}
	// One run on one tree stops at suite-max-seconds, whatever the
	// proof's other budgets: a test that hangs costs one suite's time,
	// not the whole proof's (#1425).
	deadline, budget := s.deadline, s.budget
	if s.SuiteMaxSeconds > 0 && !s.whole {
		if stop := time.Now().Add(time.Duration(s.SuiteMaxSeconds) * time.Second); deadline.IsZero() || stop.Before(deadline) {
			deadline, budget = stop, "suite-max-seconds"
		}
	}
	if forge.InCI() != "" {
		// A phase line in the job's log: a run that hangs says where (#1197).
		stops := ""
		if !deadline.IsZero() {
			stops = ", stopped at " + deadline.UTC().Format("15:04:05") + " UTC"
		}
		fmt.Fprintf(os.Stderr, "workline: tester: running the tests %s (%s UTC%s)\n", where, time.Now().UTC().Format("15:04:05"), stops)
	}
	began := time.Now()
	out, late, runErr := shell(tree, strings.ReplaceAll(s.Command, "{report}", report), deadline, s.gateEnv()...)
	if late {
		f := overTime(where, budget)
		if budget == "suite-max-seconds" {
			// The cap, the time it took, the setting to raise (#1503).
			f.Message = fmt.Sprintf("the run %s stopped at the cap suite-max-seconds (%d s) after %d s: the suite takes longer; raise suite-max-seconds in the tester's settings (roles.tester.settings)",
				where, s.SuiteMaxSeconds, int(time.Since(began).Seconds()))
		}
		f.Message += stoppedAt(tree, s, kept, out.String())
		return ran{}, f
	}
	found := freshReports(tree, s.Report, kept)
	if len(found) == 0 {
		said := exitedZero
		if runErr != nil {
			said = runErr.Error()
		}
		// Its output kept: the compiler's lines may say why (#1192).
		return ran{output: out.String(), failure: said, results: map[string]result{}, suite: map[string]string{}, classless: map[string]bool{}},
			&verdict.Finding{Rule: "report-missing", Where: s.Report,
				Message: fmt.Sprintf("the test command wrote no report %s (%s); %s", where, said, told(unrooted(out.String(), rootsOf(tree)), s.before))}
	}
	rep := ran{output: out.String(), results: map[string]result{}, suite: map[string]string{}, classless: map[string]bool{}, erred: map[string]string{}, faults: map[string]string{}, reports: found}
	if runErr != nil {
		rep.failure = runErr.Error()
	}
	for _, f := range found {
		if err := readReport(f, rep.results, rep.suite, rep.classless, rep.erred, rep.faults); err != nil {
			rel, _ := filepath.Rel(tree, f)
			return ran{}, &verdict.Finding{Rule: "report-missing", Where: s.Report,
				Message: fmt.Sprintf("the report %s %s is not JUnit XML: %v", rel, where, err)}
		}
	}
	return rep, nil
}

// shell runs a command line in dir, Go's result cache off, stopped past
// deadline when one is set: late says it was. Its output comes back
// masked (mask.Mask).
func shell(dir, line string, deadline time.Time, env ...string) (out bytes.Buffer, late bool, err error) {
	ctx := context.Background()
	if !deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", line)
	proc.InGroup(cmd) // stopped with what it started; a detached daemon lives on (#1197)
	cmd.Dir = dir
	cmd.Env = append(uncached(forge.ProjectEnv(os.Environ())), env...) // the last of a name wins
	// The output goes through a pipe of ours, an *os.File: Wait then returns
	// when the leader exits, not when a daemon holding the pipe lets go.
	pr, pw, perr := os.Pipe()
	if perr != nil {
		return out, false, perr
	}
	cmd.Stdout, cmd.Stderr = pw, pw
	copied := make(chan struct{})
	if err = cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return out, false, err
	}
	_ = pw.Close() // only the command and what it forked hold the write end
	go func() {
		defer close(copied)
		_, _ = io.Copy(&out, pr)
	}()
	err = cmd.Wait()        // a test that fails exits non-zero: the report says which
	late = ctx.Err() != nil // judged when the leader ended, not after the output wait
	proc.KillGroup(cmd)     // what it forked and left running ends with it (#1335), the pipe closes
	select {
	case <-copied:
	case <-time.After(2 * time.Second): // a daemon out of the group still holds it
		_ = pr.Close()
		<-copied
	}
	_ = pr.Close()
	// Its secrets masked before a reason quotes or cuts it (#1215).
	masked := bytes.NewBufferString(mask.Mask(out.String()))
	return *masked, late, err
}

// overTime is the finding of a command stopped past the proof's budget.
func overTime(where, budget string) *verdict.Finding {
	if budget == "" {
		budget = "curator-proof-seconds"
	}
	return &verdict.Finding{Rule: "proof-over-time", Where: budget,
		Message: "the proof ran past its time budget " + where + ": stopped; no proof, nothing proposed"}
}

// stoppedAt says where a run stopped at its time was, for the agent run
// again to mend its own test (#1425): the change's test files no report
// written by then holds, when the runner had written some (one per class,
// as Gradle's and Maven's), and the command's last lines.
func stoppedAt(tree string, s Settings, kept map[string]keptFile, out string) string {
	said := ""
	if found := freshReports(tree, s.Report, kept); len(found) > 0 && len(s.tests) > 0 {
		var ids []string
		for _, f := range found {
			results, suites := map[string]result{}, map[string]string{}
			_ = readJUnit(f, results, suites, nil, nil) // one the stop cut holds nothing
			for id := range results {
				ids = append(ids, id, suites[id])
			}
		}
		var open []string
		for _, file := range s.tests {
			stem := strings.TrimSuffix(path.Base(file), path.Ext(file))
			if !slices.ContainsFunc(ids, func(id string) bool { return strings.Contains(id, stem) }) {
				open = append(open, "`"+file+"`")
			}
		}
		if len(open) > 0 {
			said = fmt.Sprintf("; of the change's tests, no report written by then holds %s: a test there did not end", strings.Join(open, ", "))
		}
	}
	last := []rune(tail(out, 15))
	if len(last) > quoteMax { // its end kept: the last line names where it hung
		last = append([]rune("…"), last[len(last)-quoteMax+1:]...)
	}
	return said + "; its last lines: " + string(last)
}

// uncached is env with Go told to run each test, never to replay a
// cached result (-count=1): a run after another in one checkout would
// pass on the first one's word. Other commands ignore GOFLAGS, and go
// commands not taking -count too; a -count the project set is kept.
func uncached(env []string) []string {
	flags := ""
	out := slices.DeleteFunc(slices.Clone(env), func(e string) bool {
		v, ok := strings.CutPrefix(e, "GOFLAGS=")
		if ok {
			flags = v
		}
		return ok
	})
	if !strings.Contains(flags, "-count") {
		flags = strings.TrimSpace(flags + " -count=1")
	}
	return append(out, "GOFLAGS="+flags)
}

func sample(l []string) string {
	if len(l) <= 3 {
		return strings.Join(l, ", ")
	}
	return strings.Join(l[:3], ", ") + fmt.Sprintf(", and %d more", len(l)-3)
}

// told is what a run's output says, as a reason quotes it, whatever the
// tool: the lines it holds that before, the base's run's output, does
// not (newLines), the first; before not known, or the output saying
// nothing new, its lines as telling picks them. As many as fit in
// quoteMax, each cut at quoteLine runes, the lines left out counted: no
// count of lines, so a compiler's line above a build tool's long
// summary, or above many lines alike, still shows.
func told(out, before string) string {
	if l := newLines(out, before); len(l) > 0 {
		return quoted("beside the base's run, it said: ", l, len(l))
	}
	l := outLines(out)
	if len(l) == 0 {
		return "its output ends: (nothing)"
	}
	cut, room := cutLines(l), quoteMax-len("its output ends (99999999 lines above): ")
	keep := telling(l, cut, room)
	first := slices.Index(keep, true)
	var parts []string
	if first < 0 || !slices.Contains(keep[first:], false) { // its end alone: as many as fit
		parts, first = ending(l, len(l), room)
	} else {
		gap := 0
		for i := first; i < len(cut); i++ {
			if !keep[i] {
				gap++
				continue
			}
			if gap > 0 {
				parts, gap = append(parts, fmt.Sprintf("(%d lines left out)", gap)), 0
			}
			parts = append(parts, cut[i])
		}
		if gap > 0 {
			parts = append(parts, fmt.Sprintf("(%d lines left out)", gap))
		}
	}
	if first == 0 {
		return "its output ends: " + strings.Join(parts, " / ")
	}
	return fmt.Sprintf("its output ends (%d lines above): %s", first, strings.Join(parts, " / "))
}

// telling is which of lines, cut their cut, to quote in room runes,
// joined by " / ", a count in the place of each run of lines left out:
// all when they fit; else the latest, but that a line of a run of lines
// of one kind taking over half the room gives way to the others, unless
// it opens that run below a line of another kind (a stack's top frame).
// So a long run of lines alike (a module's ok each, a stack's frames, a
// build's steps) never pushes out a line above it, whatever the tool;
// lines whose kinds take turns, or a short run, end as a plain end.
func telling(lines, cut []string, room int) []bool {
	keep := make([]bool, len(lines))
	if fitting(cut, room) == len(cut) {
		for i := range keep {
			keep[i] = true
		}
		return keep
	}
	kinds := make([]string, len(lines))
	for i, l := range lines {
		kinds[i] = kind(l)
	}
	// yields is whether a line gives way: in a run of lines of one kind
	// whose cut lines, joined, take over half the room, not its opener.
	yields := make([]bool, len(lines))
	for i := 0; i < len(lines); {
		j, size := i, 0
		for ; j < len(lines) && kinds[j] == kinds[i]; j++ {
			size += utf8.RuneCountInString(cut[j]) + len(" / ")
		}
		for k := i; k < j; k++ {
			yields[k] = size > room/2 && (k > i || i == 0)
		}
		i = j
	}
	order := make([]int, len(lines))
	for i := range order {
		order[i] = len(lines) - 1 - i // the latest first
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case yields[a] && !yields[b]:
			return 1
		case yields[b] && !yields[a]:
			return -1
		}
		return 0
	})
	for _, i := range order {
		// Each line kept holds room for its separators and a count of
		// the lines left out after it.
		if n := utf8.RuneCountInString(cut[i]) + len(" / (99999999 lines left out) / "); n <= room {
			keep[i], room = true, room-n
		}
	}
	return keep
}

// kind is what a line opens with, whatever the tool: whether it is
// indented, and its first word holding no digit.
func kind(l string) string {
	k := strings.TrimLeft(l, " \t")
	w := word.FindString(withDigit.ReplaceAllString(k, " "))
	if len(k) < len(l) {
		return " " + w
	}
	return w
}

var word = regexp.MustCompile(`\pL+`)

// newLines is the lines of out, not blank, that before, the base's run's
// output, does not hold: what the change's tests made the command say,
// whatever the tool. Their shapes alone are compared: a line its base's
// says with another time, count, padding, hash or temporary name is the
// base's. None when before is not known.
func newLines(out, before string) []string {
	if strings.TrimSpace(before) == "" {
		return nil
	}
	held := map[string]bool{}
	for _, l := range outLines(before) {
		held[shape(l)] = true
	}
	var said []string
	for _, l := range outLines(out) {
		if !held[shape(l)] {
			said = append(said, l)
		}
	}
	return said
}

// shape is a line's letters alone, but those of a word that holds a
// digit: a hash, a temporary name, a time, which a run says anew each
// time, whatever the tool.
func shape(l string) string {
	return notLetter.ReplaceAllString(withDigit.ReplaceAllString(l, ""), "")
}

var (
	notLetter = regexp.MustCompile(`\PL+`)
	withDigit = regexp.MustCompile(`[\pL\pN]*\pN[\pL\pN]*`)
)

// outLines is s's lines that are not blank, their ends trimmed.
func outLines(s string) []string {
	var l []string
	for _, x := range strings.Split(s, "\n") {
		if x = strings.TrimRight(x, " \t\r"); strings.TrimSpace(x) != "" {
			l = append(l, x)
		}
	}
	return l
}

// quoted is lines on one line after head, the first n at most, each
// trimmed and cut at quoteLine runes, as many as fit in quoteMax, how
// many it left out said.
func quoted(head string, lines []string, n int) string {
	cut := cutLines(lines)
	k := fitting(cut[:min(n, len(cut))], quoteMax-utf8.RuneCountInString(head)-len(" / (and 99999999 more lines)"))
	s := head + strings.Join(cut[:k], " / ")
	if k < len(cut) {
		s += fmt.Sprintf(" / (and %d more lines)", len(cut)-k)
	}
	return s
}

// ending is the last of lines, n at most, each trimmed and cut at
// quoteLine runes, as many as fit in room runes joined by " / ", and how
// many above them it left out.
func ending(lines []string, n, room int) ([]string, int) {
	cut := cutLines(lines)
	last := cut[len(cut)-min(n, len(cut)):]
	slices.Reverse(last)
	k := fitting(last, room)
	slices.Reverse(last)
	return last[len(last)-k:], len(cut) - k
}

// cutLines is lines, each trimmed and cut at quoteLine runes.
func cutLines(lines []string) []string {
	cut := make([]string, len(lines))
	for i, x := range lines {
		cut[i] = clipRunes(strings.TrimSpace(x), quoteLine)
	}
	return cut
}

// fitting is how many of lines, from the first, fit in room runes joined
// by " / "; one at least, when there is one, cut at quoteLine.
func fitting(lines []string, room int) int {
	used := 0
	for k, l := range lines {
		if used += utf8.RuneCountInString(l) + len(" / "); k > 0 && used > room {
			return k
		}
	}
	return len(lines)
}

// The most runes a reason quotes of one line of output, and in all.
const (
	quoteLine = 300
	quoteMax  = 2000
)

// clipRest is clipRunes for a judge's material, an indicator: a cut
// says read, the command that gives the text whole, and that the judge
// cannot run it.
func clipRest(s string, max int, read string) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return clipRunes(s, max) + fmt.Sprintf("\n(cut: `%s` reads it whole; you cannot read it here: if your judgement needs the rest, say so in your answer)", read)
}

// clipRunes is s cut at max runes, an ellipsis saying so.
func clipRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max-1]) + "…"
}

// changedLines is the lines a diff adds or removes, never its headers
// (`diff --git a/x b/x`, `@@ … @@ context`): the words its code touches.
func changedLines(diff string) string {
	var out []string
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "+++") || strings.HasPrefix(l, "---") {
			continue
		}
		if strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-") {
			out = append(out, l[1:])
		}
	}
	return strings.Join(out, "\n")
}

// testFiles reads a test file of the change as head holds it, each once.
func testFiles(repo, head string) func(string) string {
	read := map[string]string{}
	return func(file string) string {
		if c, ok := read[file]; ok {
			return c
		}
		c, _ := gitcmd.Output(repo, "show", head+":"+file)
		read[file] = c
		return c
	}
}

// tail is the last n lines of s, on one line.
func tail(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if t := strings.Join(lines, " / "); t != "" {
		return t
	}
	return "(nothing)"
}
