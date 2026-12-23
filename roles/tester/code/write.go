package tester

// The tests from the criteria (ADR-0055, step 2): pre reads a ready
// issue's Validation scenarios and asks the agent for one test each, in
// the project's own framework; post holds the tests to the test files,
// to the scenarios, and to the red-first check, before the engine commits
// them on the work branch and opens it as a Draft.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/reviewmark"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/runner/worktree"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/mask"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/checks/codepick"
	"github.com/JN0V/workline/internal/checks/gate"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/contract"
)

// The role joins the engine by name (internal/runner/contract).
func init() {
	contract.Join("tester", contract.Role{Pre: Pre, Post: Post, Tests: &contract.Tests{
		CommandRuns: commandRuns, Settings: settingsFor, OnChange: onChangeFor,
	}})
}

const (
	exitNothing  = 10 // pre: no question for the agent, its verdict final
	exitExternal = 3  // an outside service failed
	testFilesMax = 3  // test files beside the Scope's code given whole
	listedMax    = 40 // test files named, not given
	// closureDepth: the includes and imports followed from the test and
	// the code given, as declarations, the panel's two steps (#36 on the
	// C++ copy asked for a new set of headers at each of three runs).
	closureDepth = 2
)

// task is what pre leaves for post, in in/tests-task.json.
type task struct {
	Issue     int                 `json:"issue"`
	Title     string              `json:"title"`
	Base      string              `json:"base"`
	Scenarios []worktext.Scenario `json:"scenarios"`
	// Labels: the issue's, as pre read them; its state, which the tests'
	// result moves on (ADR-0059).
	Labels []string `json:"labels,omitempty"`
	// Body: the digest of the issue's body pre read, kept with a "no
	// test possible" (#815).
	Body string `json:"body,omitempty"`
	// Retried: the product owner sent it back unchanged after a "no test
	// possible" (#1053); another one is recorded as said once retried.
	Retried bool `json:"retried,omitempty"`
	// PriorRefusal, PriorTimes: the digest of the findings of the last
	// refusal on the issue, and the runs in a row that gave them (#1666).
	PriorRefusal string `json:"prior_refusal,omitempty"`
	PriorTimes   int    `json:"prior_times,omitempty"`
	// Author: who opened the issue, asked how to reproduce a bug its
	// tests do not show (ADR-0060).
	Author string `json:"author,omitempty"`
	// Verification: the issue's Verification as pre read it when another
	// wrote it, a person: kept, never erased (ADR-0066); "" when it has
	// none, or the tester's own.
	Verification string `json:"verification,omitempty"`
	// Text: the issue's title and body, as pre read them; a missing name
	// counts as red only when it names it (#1111).
	Text string `json:"text,omitempty"`
	// Named: its Validation in prose, its scenarios are those the agent
	// named, set by post from its covers entries.
	Named bool `json:"-"`
}

const taskFile = "tests-task.json"

// Scenarios reads the named scenarios of a Validation section, in the
// forms people write them (worktext.Scenarios): the one parser the product
// owner, the tester and the developer read them with.
func Scenarios(validation string) []worktext.Scenario { return worktext.Scenarios(validation) }

// Pre prepares the task: the issue the run targets, ready, its named
// scenarios, the Scope's code and the tests beside it.
func Pre(runDir, repo string) int {
	s, err := settingsIn(runDir)
	if err != nil {
		return fail(err)
	}
	switch os.Getenv("WORKLINE_EVENT") {
	case "merge-request": // the frozen guard, no agent
		return guardPre(runDir, repo, s)
	case "objection":
		return answerPre(runDir, repo, s)
	case "curate":
		return curatePre(runDir, repo, s)
	}
	if parts, ok := symptomInput(runDir); ok {
		// A bug's parent, its parts all closed (#1212): its reproduction
		// test over the default branch, no agent.
		return symptomPre(runDir, repo, s, parts)
	}
	kind, num, _ := strings.Cut(os.Getenv("WORKLINE_TARGET"), ":")
	id, _ := strconv.Atoi(num)
	if v := unset(s); v != nil { // no proof possible: the agent is not asked
		if kind == "issue" && id > 0 && os.Getenv("WORKLINE_EVENT") != "schedule" {
			// Said on the issue, which the line then blocks (#3253).
			return refuseIssue(runDir, id, *v, "the line blocks it with this reason; a person fixes that setting on the default branch, then puts "+
				record.LabelNeedsTests+" back: the tester writes its tests at the run after that")
		}
		return final(runDir, *v)
	}
	if os.Getenv("WORKLINE_EVENT") == "schedule" { // the moment: the run picks its issue
		var code int
		if id, code = scheduled(runDir, repo); id == 0 {
			return code
		}
		kind = "issue"
	}
	if kind != "issue" || id <= 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no issue to write tests for",
			Findings: []verdict.Finding{{Rule: "no-issue", Message: "the tester writes the tests of one issue: run `workline test write --issue <n>`"}}})
	}
	where := fmt.Sprintf("#%d", id)
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil {
		return fail(err)
	}
	if f == nil {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no forge to read the issue from",
			Findings: []verdict.Finding{{Rule: "no-forge", Where: where, Message: "the tester reads the issue and opens a Draft on a forge; " + forge.Missing}}})
	}
	is, err := f.Issue(id)
	if errors.Is(err, forge.ErrUnreachable) {
		fmt.Fprintln(os.Stderr, err)
		return exitExternal
	}
	if err != nil {
		return fail(err)
	}
	if !record.Readied(*is) {
		return refuseIssue(runDir, id, verdict.Verdict{Status: verdict.Block, Summary: "the issue is not ready",
			Findings: []verdict.Finding{{Rule: "issue-not-ready", Where: where,
				Message: "the tester takes an issue waiting for its tests only, labelled " + record.LabelNeedsTests + " (or " + record.LabelReady + "): its scenarios are a person's, accepted"}}},
			"the product owner, or a person, readies it; the tester writes its tests at a run after that")
	}
	sections := worktext.ByMeaning(is.Body)
	validation := strings.TrimSpace(record.Markup.ReplaceAllString(sections[worktext.Validation].Text, ""))
	scenarios := Scenarios(sections[worktext.Validation].Text)
	if validation == "" {
		// Nothing to test: a fact. A Validation in prose is the agent's to
		// read and name as scenarios (ADR-0078, decision 14).
		return refuseIssue(runDir, id, verdict.Verdict{Status: verdict.Block, Summary: "no Validation to test",
			Findings: []verdict.Finding{{Rule: "no-validation", Where: where,
				Message: "its " + worktext.Name(worktext.Validation) + " says nothing: the tests check what it says a person accepts"}}},
			"the product owner, or a person, writes its "+worktext.Name(worktext.Validation)+"; the tester writes its tests at a run after that")
	}
	// The issue's comments: the record of a "no test possible", and the
	// code the product owner named for it, its sources (#1047).
	var comments, sources []string
	var po *record.State // the product owner's, to tell its Verification from a person's
	if bl, ok := f.(forge.Backlog); ok {
		comments, err = bl.Comments(forge.Target{Kind: "issue", ID: id})
		if errors.Is(err, forge.ErrUnreachable) {
			fmt.Fprintln(os.Stderr, err)
			return exitExternal
		}
		if err != nil {
			return fail(err)
		}
		if st, found, err := record.ReadState(comments, "product-owner"); found && err == nil {
			sources, po = st.Sources, st
		}
	}
	// The files its agent said it lacked at its last run, given now,
	// first (ADR-0063, §6).
	needs := neededFiles(runDir)
	if code, done := sentBack(runDir, repo, *is, comments); done {
		return code
	}
	// Its tests go to a Draft of their own: a run that opens none would
	// throw away what its agent wrote (#1280). Refused before the agent.
	if n, ok := os.LookupEnv("WORKLINE_OPEN_MERGE_REQUESTS"); !ok || n == "" {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no Draft can be opened",
			Findings: []verdict.Finding{{Rule: "merge-request-not-opened", Where: where,
				Message: fmt.Sprintf("the tester proposes workline/tester/issue-%d; run again with --open-merge-request: the issue keeps its state, the working tree is left as it was", id)}}})
	}
	head, err := gitcmd.Output(repo, "rev-parse", "HEAD")
	if err != nil {
		return fail(err)
	}
	// The test command run on the base first, a minute at most: one that
	// cannot run there proves nothing after the agent either, its tokens
	// spent for nothing (#1333). The project's to mend, not the issue's.
	// A machine error on the line: said on the issue, run again after its
	// back-off, blocked once its tries are spent (#3030).
	if f := Runs(repo, strings.TrimSpace(head), s, RunsWithin); f != nil {
		const cannot = "the test command cannot run on the base"
		f.Message = cannot + ": " + f.Message + "; the agent is not asked: mend what the command needs (a tool, an SDK, a variable) or the test-command setting"
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: cannot, Findings: []verdict.Finding{*f}})
	}
	t := task{Issue: id, Title: is.Title, Base: strings.TrimSpace(head), Scenarios: scenarios, Labels: is.Labels, Body: record.BodyDigest(is.Body), Author: is.Author,
		Text: is.Title + "\n" + is.Body, Retried: record.Retested(comments, "product-owner")}
	t.PriorRefusal, t.PriorTimes = lastRefusal(comments)
	if v := strings.TrimSpace(sections[worktext.Verification].Text); v != "" && !record.TestersToWrite(is.Body, po) {
		t.Verification = v
	}
	if data, err := json.Marshal(t); err != nil {
		return fail(err)
	} else if err := os.WriteFile(filepath.Join(runDir, "in", taskFile), data, 0o644); err != nil {
		return fail(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Issue #%d: %s\n\n", id, is.Title)
	if need := sections[worktext.Need].Text; need != "" {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", worktext.Name(worktext.Need), strings.TrimSpace(need))
	}
	if len(scenarios) == 0 {
		// Prose: given whole, its scenarios named by the agent, each its
		// covers entry's name (ADR-0078, decision 14).
		fmt.Fprintf(&b, "## Its %s, in prose: no named scenario\n\n%s\n", worktext.Name(worktext.Validation), validation)
	} else {
		b.WriteString("## The scenarios, one test each\n\n")
		for _, sc := range scenarios {
			fmt.Fprintf(&b, "- **%s:** %s\n", sc.Name, sc.Text)
		}
	}
	for _, m := range []worktext.Meaning{worktext.Verification, worktext.Scope} {
		if text := strings.TrimSpace(sections[m].Text); text != "" && (m != worktext.Verification || t.Verification != "") {
			fmt.Fprintf(&b, "\n## %s\n\n%s\n", worktext.Name(m), text)
		}
	}
	if review, in := record.SpecForTester(comments); review != "" {
		// The reviewer's findings on the Verification are the tester's to
		// answer, in its tests (ADR-0066).
		fmt.Fprintf(&b, "\n## The reviewer's findings on its %s\n\nThey lie in %s, yours: answer them in your tests, so each scenario is proved; the engine writes the issue's %[1]s from your tests, a person's kept.\n\n> %[3]s\n",
			worktext.Name(worktext.Verification), strings.Join(in, ", "), strings.ReplaceAll(strings.TrimSpace(hidden.ReplaceAllString(review, "")), "\n", "\n> "))
	}
	fmt.Fprintf(&b, "\n## The project's tests\n\n- Run by: `%s`\n- Test files are those matching: %s\n",
		s.Command, strings.Join(s.Paths, ", "))
	// An agent that reads files itself reads the project at the base: the
	// engine gives it the issue, how the tests run and its bounds, and
	// picks no code for it. Any other gets the task alone,
	// its code picked and cut to code-lines-max.
	var text string
	if agent.ReadsFiles(os.Getenv("WORKLINE_AI")) {
		if err := worktree.RunTree(repo, t.Base, runDir, agent.ReadTreeDir); err != nil {
			return fail(err)
		}
		writeReading(&b, "the issue's base", s)
		text = b.String()
	} else {
		intro := b.String()
		var cuts []string
		var left string
		var lines int
		text, lines = fitTask(s, func(s Settings) string {
			var b strings.Builder
			b.WriteString(intro)
			cuts, left = writeCode(&b, repo, is.Title+"\n"+is.Body, sections[worktext.Scope].Text, sources, needs, s)
			return b.String()
		})
		if err := sayCuts(runDir, lines, cuts, left); err != nil {
			return fail(err)
		}
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "task.md"), []byte(text), 0o644); err != nil {
		return fail(err)
	}
	return 0
}

// hidden are the engine's records a comment hides, left out where an
// agent reads it.
var hidden = regexp.MustCompile(`(?s)<!--.*?-->`)

// readingHeading opens the part of the task telling its agent it reads
// the project itself.
const readingHeading = "## Reading the code yourself"

// writeReading tells an agent given a read tree what it is, at which
// commit, and its bound: facts alone, what to look for is its prompt's.
func writeReading(b *strings.Builder, at string, s Settings) {
	fmt.Fprintf(b, "\n%s\n\n"+
		"Your working directory is a copy of the project at %s, to read: Read, Glob and Grep, no shell, no network, nothing you write there kept. "+
		"No code is picked for you: the paths the issue names are where to start.\n\n"+
		"Your tests are your answer, as patches, never files written there.\n", readingHeading, at)
	if s.MaxTurns > 0 {
		fmt.Fprintf(b, "\n- %d turns at most: keep the last one for your answer.\n", s.MaxTurns)
	}
}

// writeCode gives the code the issue names, found by the shared picker
// (ADR-0063 §8): the Scope's files, then those the product owner named
// for the issue, its sources, that the Scope does not (#1047: a Scope in
// words, nothing given, no test possible), and the code its title, Need
// and Scope name, up to code-lines-max lines in all, a share kept for the
// test files beside it; then those tests, and names the project's
// others. cuts are what code-lines-max left out, for the person (#1159);
// leftOut what the picker's own bounds left out (codepick's LeftOut).
func writeCode(b *strings.Builder, repo, text, scope string, sources, needs []string, s Settings) (cuts []string, leftOut string) {
	pk, err := codepick.New(repo, "")
	if err != nil {
		fmt.Fprintf(b, "\n## The code the %s names\n\nNot read: %v.\n", worktext.Name(worktext.Scope), err)
		return nil, ""
	}
	files := pk.Files()
	paths, owners := worktext.ScopeWords(scope), []string(nil)
	scoped := map[string]bool{}
	for _, w := range paths {
		for _, f := range worktext.Files(w, files) {
			scoped[f] = true
		}
	}
	for _, src := range sources {
		src = worktext.LineOff(strings.TrimSpace(src))
		if !slices.Contains(paths, src) {
			paths = append(paths, src)
			if f := worktext.InRepo(src, files); f != "" && !scoped[f] {
				owners = append(owners, f)
			}
		}
	}
	budget := s.CodeLinesMax
	if budget <= 0 {
		budget = 1500
	}
	pick := pk.Pick(codepick.Ask{Text: text + "\n" + scope, Paths: paths, Needs: needs, Tests: s.Tests(), TestRoom: true, Depth: closureDepth, Budget: budget, BudgetName: "code-lines-max"})
	if len(pick.Named()) > 0 {
		fmt.Fprintf(b, "\n## The code the %s names\n", worktext.Name(worktext.Scope))
		if len(owners) > 0 {
			fmt.Fprintf(b, "\nNamed by the product owner for this issue, not in the %s: `%s`.\n", worktext.Name(worktext.Scope), strings.Join(owners, "`, `"))
		}
		if len(needs) > 0 {
			fmt.Fprintf(b, "\nAsked for at your last run, given first: `%s`.\n", strings.Join(needs, "`, `"))
		}
		if pick.Kept > 0 {
			fmt.Fprintf(b, "\nThe code fills code-lines-max: %d of the %d lines of code-lines-max kept for the tests beside it.\n", pick.Kept, budget)
		}
		pick.Write(b, codepick.Style{NoTest: true})
		if c := pick.Cut(); c != "" {
			cuts = append(cuts, c)
		}
		leftOut = pick.LeftOut()
	}
	var tests []string
	for _, f := range files {
		if pathglob.Any(s.Paths, f) {
			tests = append(tests, f)
		}
	}
	beside := codepick.NearestTests(files, s.Paths, pick.Anchors())
	if t := pick.Test(); t != nil {
		beside = append([]string{t.Path}, slices.DeleteFunc(beside, func(f string) bool { return f == t.Path })...)
	}
	beside = beside[:min(len(beside), testFilesMax)]
	if len(beside) == 0 && len(tests) > 0 { // none beside: the project's first, its style
		beside = tests[:min(len(tests), testFilesMax)]
	}
	left := pick.Left
	if t := pick.Test(); t != nil {
		left += t.GivenLines() // given again below, with the tests beside
	}
	give := func(heading string, list []string) {
		if len(list) == 0 {
			return
		}
		fmt.Fprintf(b, "\n## %s\n", heading)
		var unread, short []string
		defer func() {
			if len(short) > 0 {
				cuts = append(cuts, "the tests beside it: "+strings.Join(short, ", "))
			}
		}()
		for _, p := range list {
			if t := pick.Test(); slices.Contains(pick.Paths(), p) && (t == nil || t.Path != p) {
				continue // given above, with the code: not twice
			}
			data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(p)))
			if err != nil {
				continue
			}
			lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
			if left <= 0 {
				// Named, never shown empty: a file given as 0 lines read
				// as an empty file to the agent (#801).
				unread = append(unread, fmt.Sprintf("- `%s` (%d lines)", p, len(lines)))
				short = append(short, fmt.Sprintf("`%s` 0 of %d lines", p, len(lines)))
				continue
			}
			cut := ""
			if len(lines) > left {
				short = append(short, fmt.Sprintf("`%s` %d of %d lines", p, left, len(lines)))
				lines, cut = lines[:left], fmt.Sprintf("\n(cut: the first %d lines given)", left)
			}
			left -= len(lines)
			fmt.Fprintf(b, "\n### `%s`\n\n````\n%s\n````%s\n", p, strings.Join(lines, "\n"), cut)
		}
		if len(unread) > 0 {
			fmt.Fprintf(b, "\nNot given, past code-lines-max (%d lines in all), not empty:\n\n%s\n", budget, strings.Join(unread, "\n"))
		}
	}
	give("Tests already there, to write alike", beside)
	if len(tests) > len(beside) {
		rest := slices.DeleteFunc(slices.Clone(tests), func(f string) bool { return slices.Contains(beside, f) })
		if len(rest) > listedMax {
			rest = append(rest[:listedMax], fmt.Sprintf("and %d more", len(rest)-listedMax))
		}
		fmt.Fprintf(b, "\n## The project's other test files\n\n%s\n", strings.Join(rest, "\n"))
	}
	return cuts, leftOut
}

// Post holds the agent's tests to what the tester may write and to the
// scenarios, then proves them red on the base; passed, it names the Draft
// the engine opens.
func Post(runDir, repo string) int {
	s, err := settingsIn(runDir)
	if err != nil {
		return fail(err)
	}
	switch os.Getenv("WORKLINE_EVENT") {
	case "objection":
		return answerPost(runDir, repo, s)
	case "curate":
		return curatePost(runDir, repo, s)
	}
	if code, ok := saidPost(runDir); ok {
		return code
	}
	var t task
	if data, err := os.ReadFile(filepath.Join(runDir, "in", taskFile)); err != nil {
		return fail(err)
	} else if err := json.Unmarshal(data, &t); err != nil {
		return fail(err)
	}
	where := fmt.Sprintf("#%d", t.Issue)
	intents, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		return fail(err)
	}
	if v := enginesOnly(intents); v != nil {
		return refusePost(runDir, t.Issue, *v)
	}
	var patches []intent.Intention
	var notes []string
	for _, in := range intents {
		switch in.Kind {
		case "patch":
			patches = append(patches, in)
		case "note":
			notes = append(notes, noteText(in.Value))
		}
	}
	if len(patches) == 0 {
		// No new test fits: the kind of proof the agent named instead,
		// recorded (ADR-0059, decision 4).
		if paths, why, ok := needsOf(notes); ok {
			return needed(runDir, repo, t, intents, paths, why)
		}
		if p, ok := proofOf(notes); ok {
			return proved(runDir, repo, t, intents, p)
		}
		if ai := os.Getenv("WORKLINE_AI"); ai == "" || ai == "none" {
			return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no agent: the issue waits for its tests",
				Findings: []verdict.Finding{{Rule: "no-agent", Level: "warn", Where: where,
					Message: "writing a scenario's test is judgement: with no agent, nothing is written; a person writes them, or the tester runs with one (`--ai`)"}}})
		}
		msg, rule := "no test file the tester may write was proposed for the issue's scenarios", "no-test-written"
		if why := os.Getenv("WORKLINE_AGENT_UNREAD"); why != "" {
			msg = "the agent's answer could not be read, asked again once with the error: " + why
		} else if why := os.Getenv("WORKLINE_AGENT_REFUSED"); why != "" {
			msg = "the agent's answer was refused whole: " + why
		} else if reason := strings.Join(append(notes, reasons(intents)...), " "); os.Getenv("WORKLINE_AGENT_ANSWERED") == "true" && strings.TrimSpace(reason) != "" {
			// Read, and no test written nor kind named: no test possible,
			// its notes the reason, the issue goes on to the developer (#1941). An
			// answer with no reason is no work: retried (#1194).
			return proved(runDir, repo, t, intents, record.Proof{Kind: record.KindNone, Reason: reason})
		}
		return refusePost(runDir, t.Issue, verdict.Verdict{Status: verdict.Block, Summary: "no test written",
			Findings: []verdict.Finding{{Rule: rule, Where: where, Message: msg}}})
	}
	// What the tests read: each patch's file and its lines, for the
	// scenarios they name.
	var findings []verdict.Finding
	written := map[string]string{}
	var order []string
	for _, p := range patches {
		// A file outside test-paths never comes here: the engine refuses
		// the proposal whole against duties.writes first.
		for _, file := range intent.PatchFiles(p.Value) {
			// Where a test lives is the tester's judgement; a test already
			// there is never changed: to a file the base holds, it only
			// adds lines (ADR-0055, guards, amended by #1259).
			if line, ok := baseLineChanged(repo, t.Base, file, p); !ok {
				findings = append(findings, verdict.Finding{Rule: "test-line-changed", Where: file,
					Message: "the patch changes or removes " + line + " of this file as the base holds it: the tester may add its tests to a test file already there, " +
						"never change nor remove a line of it; add the tests beside the others, or in a new file"})
				continue
			}
			if _, ok := written[file]; !ok {
				order = append(order, file)
			}
			written[file] += added(p.Value)
		}
	}
	// Which test covers which scenario: the agent's word, an entry each
	// (ADR-0065, change 4); nothing guessed from a test's name.
	covers, unread := coversOf(intents)
	if len(t.Scenarios) == 0 {
		// A Validation in prose: the agent's names are its scenarios.
		t.Scenarios, t.Named = namedScenarios(covers), true
		if len(t.Scenarios) == 0 && len(unread) == 0 {
			findings = append(findings, unnamed(t.Issue))
		}
	}
	tested, said, missing := held(covers, t.Scenarios)
	var guarded []string
	s.guards, guarded = guardsOf(covers)
	findings = append(append(findings, unread...), missing...)
	var undeclared map[string]string // scenarios no test proves, not by the tester's reason: the fact each
	var greens []string              // new tests green on the base, beside red ones, kept and listed
	var declWarns []verdict.Finding
	if len(findings) > 0 && len(t.Scenarios) > 0 && askedBefore(runDir) && !slices.ContainsFunc(findings, func(f verdict.Finding) bool { return !coversRules[f.Rule] }) {
		// Asked again once already, and still only the declaration's
		// findings: the agent's word, never a block (principle 15). The
		// Draft opens, each such scenario said not declared. A Validation
		// in prose with no scenario named has none to list: still asked.
		undeclared, declWarns = undeclaredOf(findings, t.Scenarios, tested)
		findings = nil
	}
	if len(findings) > 0 {
		// Entries missing or unread, and nothing else, are the answer's to
		// mend: asked again with the scenarios' names, before any
		// block (#1147).
		again := !slices.ContainsFunc(findings, func(f verdict.Finding) bool { return !answerMends[f.Rule] })
		return refusePost(runDir, t.Issue, verdict.Verdict{Status: verdict.Block, Summary: "the tests do not hold to the issue's scenarios", Findings: findings, Again: again})
	}
	s.issue = t.Text
	proof, newTests, blobs, asked, err := proveJudged(runDir, repo, t.Base, patches, s)
	if err != nil {
		return fail(err)
	}
	if asked { // the engine asks the judge, and runs post again with its answer
		return write(runDir, *proof)
	}
	proof.Findings = append(proof.Findings, declWarns...)
	if proof.Status == verdict.Pass && len(newTests) == 0 {
		// The files were written, and no test of them ran: the project's
		// runner skipped them. Said with the filter that may have: the
		// agent is asked again in the run with this reason (#1149).
		proof.Status = verdict.Block
		proof.Findings = append(proof.Findings, verdict.Finding{Rule: "no-new-test", Where: strings.Join(order, ", "),
			Message: notRun(repo, t.Base, order, s.Command)})
		proof.Again = true
	}
	if proof.Status != verdict.Pass {
		proof.Findings = slices.DeleteFunc(proof.Findings, func(f verdict.Finding) bool { return f.Rule == "no-new-test" && f.Level == "warn" })
		if notShown(t, *proof, len(newTests)) {
			return unreproduced(runDir, t, intents, *proof)
		}
		// Asked only in the tester's own words: with no note saying the
		// base already does it, the green tests block as before.
		if green, ok := alreadyHolds(runDir, t, *proof, s, newTests, order); ok && saysHeld(notes) {
			return askOwner(runDir, repo, t, intents, heldReason(notes, intents, green))
		}
		// A test that does not build but for what the issue adds is the
		// agent's to mend, as a lint finding is: asked once more with the
		// build's error (#1048: a wrong constructor call, blocked a week).
		// So is a run with its tests that wrote no report and no error a
		// row reads, its error lines said (#1192); one on the base alone is
		// final, nothing the tests mend. So is a test the judge found red
		// on the base by its setup, not its Then (#2482: a download's 404,
		// a fixture's dead link), its failing line said.
		if !proof.Final && slices.ContainsFunc(proof.Findings, func(f verdict.Finding) bool {
			return f.Rule == "build-broken" || f.Rule == "report-missing" || f.Rule == RedWrongReason
		}) {
			proof.Again = true
		}
		// Some tests red, the others green on the base, nothing else
		// blocking (#2872): the red ones are proven, kept; the green ones
		// listed unproven in the Draft, never asked again (a re-ask sent
		// a 1,000-line file whole again: wl-1911).
		if g := greenBeside(*proof, newTests, s.guards, order); len(g) > 0 && !proof.Final {
			greens = g
			proof.Status = verdict.Pass
			proof.Summary = fmt.Sprintf("%d new test%s, red on the base, and %d green there, listed unproven", len(newTests)-len(g), wording.Plural(len(newTests)-len(g), "", "s"), len(g))
			for i, f := range proof.Findings {
				if f.Rule == "test-green-on-base" && f.Level == "" {
					proof.Findings[i].Level = "warn"
					proof.Findings[i].Message += "; kept in the Draft beside the red tests, listed unproven, not asked again"
				}
			}
		}
	}
	if proof.Status != verdict.Pass {
		// A test green on the base, alone, for a feature: the answer's to
		// mend too, asked once more, told how (#1156). Sent again green,
		// it blocks. The hint is the agent's: the issue's comment and its
		// blocked reason say the finding alone.
		if told, ok := toMend(proof.Findings); ok && !proof.Final {
			proof.Again = true
			if code := sayBlock(runDir, t.Issue, proof); code != 0 {
				return code
			}
			proof.Findings = told
			return write(runDir, *proof)
		}
		return refusePost(runDir, t.Issue, *proof)
	}
	// Each declared id is one of the new tests, red on the base: a miss is
	// the agent's word, not a fact the proof gives (principle 15), never
	// asked again past the proof it cost: the Draft opens, the miss said,
	// a scenario left with no test listed as not declared.
	matched, misses := found(tested, t.Scenarios, newTests, order)
	tested = matched
	if len(greens) > 0 {
		// A scenario whose every test is green on the base is not proven;
		// a guard's must be green, its scenario kept as today.
		for _, sc := range t.Scenarios {
			ids, ok := tested[sc.Name]
			if !ok || slices.Contains(guarded, sc.Name) || slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(greens, id) }) {
				continue
			}
			delete(tested, sc.Name)
			if undeclared == nil {
				undeclared = map[string]string{}
			}
			undeclared[sc.Name] = "its tests pass on the base, proving nothing yet: " + codes(ids)
		}
	}
	if len(misses) > 0 {
		more, warned := undeclaredOf(misses, t.Scenarios, tested)
		if undeclared == nil {
			undeclared = map[string]string{}
		}
		for sc, why := range more {
			undeclared[sc] = why
		}
		proof.Findings = append(proof.Findings, warned...)
	}
	// A test named by its file alone proves only the file (#1293): said
	// in the plan, the Draft and the record.
	alone := slices.DeleteFunc(slices.Clone(newTests), func(id string) bool { return !slices.Contains(order, id) })
	// Each scenario has its row, the tests red on the base and linted: the
	// issue moves to the state its tests lead to, ready (ADR-0059,
	// decision 3), said on it; no agent decides it.
	intents = append(intents, intent.Intention{Kind: "verification", Value: map[string]any{"issue": t.Issue, "text": testPlan(t, tested, said, undeclared, alone)}})
	moved, undo, err := testsDone(runDir, repo, t, intents, len(said), len(undeclared), planSaid(t, tested))
	if err != nil {
		return fail(err)
	}
	mr := map[string]any{
		"key": fmt.Sprintf("issue-%d", t.Issue), "draft": true,
		"title": fmt.Sprintf("test: the acceptance tests of #%d", t.Issue),
		"body":  draftBody(t, tested, said, undeclared, alone, guarded, assumed(notes), proof),
		// The tests frozen to whoever builds (ADR-0055, guards): kept in
		// workline's own comment on the Draft once it is opened.
		"record": draftRecord{Issue: t.Issue, Base: t.Base, Files: blobs, Tests: newTests, Errored: erroredOf(runDir, newTests), Scenarios: t.Scenarios, Covers: tested, RedUnproven: unprovenOf(*proof), Unproven: unprovenScenarios(t, said, undeclared)}.intention()["comment"],
	}
	if len(undo) > 0 {
		mr["unopened"] = undo // its Draft not opened, the issue keeps its state (#1280)
	}
	data, err := yaml.Marshal(mr)
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "out", "merge-request.yaml"), data, 0o644); err != nil {
		return fail(err)
	}
	if moved != "" {
		proof.Findings = append(proof.Findings, verdict.Finding{Rule: "state-moved", Level: "info", Where: where,
			Message: "each scenario has its test or its reason in the Draft: the issue moves to " + moved})
	}
	return write(runDir, *proof)
}

// testsDone moves the issue whose tests are written to the state next
// after its own in the routing's table, its other states' labels off,
// and says so on it, beside the agent's intentions; "" when its state is
// not the tester's (an issue labelled ready by hand keeps its state).
func testsDone(runDir, repo string, t task, intents []intent.Intention, noTest, unproven int, plan string) (string, []map[string]any, error) {
	line, err := routing.Load(repo)
	if err != nil {
		return "", nil, err
	}
	s, ok := line.StateOf(t.Labels)
	if !ok || s.Role != "tester" || s.Next == "" {
		// Its state not the tester's: its Verification written, said.
		intents = append(intents, intent.Intention{Kind: "comment", Value: map[string]any{"issue": t.Issue, "sticky": "issue",
			"body": record.Said("The tester", "wrote the acceptance tests of this issue, as a Draft", plan,
				"whoever builds it starts from the Draft, workline/tester/"+taskKey(t.Issue))}})
		return "", nil, intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents)
	}
	add, remove, err := line.Move(s.Next)
	if err != nil {
		return "", nil, err
	}
	// Only the labels it bears come off: one call less each on GitHub.
	remove = slices.DeleteFunc(remove, func(l string) bool { return !slices.Contains(t.Labels, l) })
	if slices.Contains(t.Labels, record.LabelNeedsRepro) {
		remove = append(remove, record.LabelNeedsRepro) // reproduced now: the mark goes as it moves (ADR-0039)
	}
	why := fmt.Sprintf("each of its %d scenarios has its test in the Draft's Tests table, red on the base, and the tests pass the project's lint", len(t.Scenarios))
	// Each scenario without a test is said under the Draft's own heading:
	// No new test, the tester's reason; Not proven, the proof's fact.
	var under []string
	if noTest > 0 {
		under = append(under, fmt.Sprintf("what the tester says of it under No new test (%d)", noTest))
	}
	if unproven > 0 {
		under = append(under, fmt.Sprintf("its line under Not proven (%d)", unproven))
	}
	if len(under) > 0 {
		why = fmt.Sprintf("each of its %d scenarios has its test in the Draft's Tests table, or %s, "+
			"the tests red on the base and passing the project's lint", len(t.Scenarios), strings.Join(under, ", or "))
	}
	intents = append(intents,
		intent.Intention{Kind: "label", Value: map[string]any{"issue": t.Issue, "add": add, "remove": remove}},
		intent.Intention{Kind: "comment", Value: map[string]any{"issue": t.Issue, "sticky": "issue",
			"body": record.Said("The tester", "wrote the acceptance tests of this issue, as a Draft", why+"; "+plan,
				"it is "+s.Next+": whoever builds it starts from the Draft, workline/tester/"+taskKey(t.Issue))}})
	// Its Draft not opened, the move is undone, said: no issue says ready
	// with no Draft to start from (#1280).
	undo := []map[string]any{
		{"label": map[string]any{"issue": t.Issue, "add": remove, "remove": add}},
		{"comment": map[string]any{"issue": t.Issue, "sticky": "issue", "body": record.Said("The tester", "keeps this issue in "+s.Name,
			"its Draft did not open: "+intent.WhyMark, "the tester writes its tests again at a next run")}},
	}
	return s.Next, undo, intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents)
}

// proveOnBase commits the patches on base in a checkout apart and runs the
// red-first check on that commit: the tests alone, red on the base.
func proveOnBase(repo, base string, patches []intent.Intention, s Settings) (proven, map[string]string, error) {
	tree, err := os.MkdirTemp("", "workline-tests-")
	if err != nil {
		return proven{}, nil, err
	}
	defer func() {
		if _, err := gitcmd.Output(repo, "worktree", "remove", "--force", tree); err != nil {
			_ = os.RemoveAll(tree)
			_, _ = gitcmd.Output(repo, "worktree", "prune")
		}
	}()
	if _, err := gitcmd.Output(repo, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", "--quiet", tree, base); err != nil {
		return proven{}, nil, err
	}
	if v, err := layPatches(tree, patches); v != nil || err != nil {
		return proven{v: v}, nil, err
	}
	if _, err := gitcmd.Output(tree, "add", "-A"); err != nil {
		return proven{}, nil, err
	}
	if _, err := gitcmd.Output(tree, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=workline", "-c", "user.email=workline@invalid",
		"commit", "-q", "--no-verify", "-m", "test: the tests proven red"); err != nil {
		return proven{}, nil, err
	}
	var files []string
	for _, p := range patches {
		files = append(files, intent.PatchFiles(p.Value)...)
	}
	blobs, err := blobsOf(tree, "HEAD", files)
	if err != nil {
		return proven{}, nil, err
	}
	// The tests alone change: their new tests are in the folders that hold
	// them, so a draft-command naming {packages} runs those alone, on the
	// base and with the tests, rather than the whole suite twice (#979).
	var pkgs []string
	if strings.Contains(s.DraftCommand, "{packages}") {
		if pkgs = Packages(tree, files, s.Paths, s.ModuleFiles); len(pkgs) > 0 {
			s.Command, s.packages = s.DraftCommand, pkgs
		}
	}
	// The proof's runs, base, head and the tests on the base, stopped
	// together past a suite's time each: a test command that hangs ends
	// the run, said, rather than its job's own timeout (#1197).
	if s.SuiteMaxSeconds > 0 && s.deadline.IsZero() {
		s.deadline, s.budget = time.Now().Add(3*time.Duration(s.SuiteMaxSeconds)*time.Second), "suite-max-seconds"
	}
	p := prove(tree, base, s)
	if len(pkgs) > 0 && p.v.Status == verdict.Pass {
		p.v.Findings = append(p.v.Findings, verdict.Finding{Rule: "proof-scope", Level: "info", Where: "draft-command",
			Message: "run on the folders holding the tests alone, " + strings.Join(pkgs, " ") + ": the pull request's own checks run the whole suite"})
	}
	if p.v.Status == verdict.Pass || len(greenBeside(*p.v, p.added, s.guards, files)) > 0 {
		// The lint, past the build's own errors in the tests: a missing
		// name, or an error the judge is to read; a judge's no makes the
		// lint moot. Tests green beside red ones are linted too: post
		// keeps them in the Draft (#3177).
		rules, _ := compileBuildErrors(s.BuildErrors) // prove said a bad one
		if lint := lintTests(repo, tree, base, missingNamed(files, rules, p.errs, rootsOf(tree)...)); lint != nil {
			p.v = lint
		}
	}
	return p, blobs, nil
}

// lintTests runs the project's lint on the tests, as their merge request
// will: each gate the project routes on merge-request, only what the
// tests add counted (ADR-0059, decision 3: a Draft that does not lint is
// not ready). Nil when each passes, or none is routed. A finding the
// proof reads as a missing name (missing) is not counted: the tests are
// red by it on purpose, and a lint that type-checks says it too (#988).
func lintTests(repo, tree, base string, missing func(path, message string) bool) *verdict.Verdict {
	line, err := routing.Load(repo)
	if err != nil {
		return &verdict.Verdict{Status: verdict.Block, Summary: "the project's lint could not be read",
			Findings: []verdict.Finding{{Rule: "check-error", Where: "routing", Message: err.Error()}}}
	}
	// The gates as this run reads them: the checkout's config, laid in
	// the tests' tree, uncommitted, never part of what they add.
	if data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml")); err == nil {
		if err := os.MkdirAll(filepath.Join(tree, ".workline"), 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(tree, ".workline", "config.yaml"), data, 0o644)
		}
	}
	var found []verdict.Finding
	var names []string
	mendable := true // each block a finding in the tests, none a gate that did not run
	for _, step := range line.Events["merge-request"] {
		name, ok := strings.CutPrefix(step, "gate:")
		if !ok {
			continue
		}
		v, add := gate.RunNew(tree, name, base)
		if v.Status == verdict.Pass {
			continue
		}
		g, _ := gate.Load(tree, name)
		var blocks []verdict.Finding
		lifted := false // a check over its limit only by missing names
		for _, f := range v.Findings {
			if f.Level != "" && f.Level != verdict.Block && f.Level != "error" {
				continue
			}
			if f.Rule == "over-threshold" && withinLeftOut(f.Where, g, add, missing) {
				lifted = true
				continue
			}
			blocks = append(blocks, f)
		}
		if lifted && len(blocks) == 0 {
			continue // each blocking finding a missing name: the gate passes on the tests
		}
		names = append(names, name)
		said := false
		for _, f := range blocks {
			said = true
			switch f.Rule {
			case "over-threshold":
				// The findings themselves, where a person finds them in
				// the tests, rather than the count and the gate's folder
				// on the machine that ran it, gone with the tests' tree.
				if named := lintFound(name, f.Where, g, add, missing); len(named) > 0 {
					found = append(found, named...)
					continue
				}
			case "check-failed":
			default: // the gate did not run: nothing the agent's tests can mend
				mendable = false
			}
			f.Rule, f.Message = "tests-lint", fmt.Sprintf("the gate %s: %s (%s)", name, ranOn(f.Message), f.Rule)
			found = append(found, f)
		}
		if !said { // a gate that blocks is always said, its own summary when no finding of it blocks
			mendable = false
			found = append(found, verdict.Finding{Rule: "tests-lint", Where: name, Message: fmt.Sprintf("the gate %s: %s", name, v.Summary)})
		}
	}
	// The reviewer's rules, as its review of the developer's pull request
	// will run them: a finding in a frozen test is the tester's to mend,
	// before its Draft opens (#1040).
	if slices.Contains(line.Events["merge-request"], reviewmark.Name) {
		rules, err := contract.BuiltinReview().RulesOn(tree, base, "HEAD")
		if err != nil {
			mendable = false
			rules = []verdict.Finding{{Rule: "check-error", Where: reviewmark.Name, Message: err.Error()}}
		}
		for _, f := range rules {
			f.Rule, f.Message = "tests-lint", fmt.Sprintf("the %s's rule: %s (%s)", reviewmark.Name, f.Message, f.Rule)
			found = append(found, f)
		}
		if len(rules) > 0 {
			names = append(names, reviewmark.Name+"'s rules")
		}
	}
	if len(names) == 0 {
		return nil
	}
	if !mendable {
		// A gate that did not run: no new run of the tester mends it, so
		// the line blocks the issue at once (#1738), not retries it.
		for i := range found {
			found[i].Rule = "tests-lint-gate-not-run"
		}
	}
	return &verdict.Verdict{Status: verdict.Block, Summary: "the tests do not pass the project's lint (" + strings.Join(names, ", ") + "): no Draft opened",
		Findings: found, Again: mendable}
}

// lintFound are the findings the tests add to a check of a gate, at a
// level it limits, each where it is from the repository's root: the
// file, its line, what the tool says and its rule.
func lintFound(name, check string, g *gate.Gate, add *gate.Added, missing func(path, message string) bool) []verdict.Finding {
	if g == nil || add == nil {
		return nil
	}
	limits := map[string]bool{}
	for _, c := range g.Checks {
		if c.ID == check {
			for level := range c.Max {
				limits[level] = true
			}
		}
	}
	var out []verdict.Finding
	for _, a := range add.Findings {
		if a.Check != check || !limits[a.Level] || missing(a.Path, a.Message) {
			continue
		}
		at := a.Path
		if a.Line > 0 {
			at = fmt.Sprintf("%s:%d", a.Path, a.Line)
		}
		out = append(out, verdict.Finding{Rule: "tests-lint", Where: at,
			Message: strings.TrimSpace(fmt.Sprintf("the gate %s, %s: %s (%s)", name, at, a.Message, a.Rule))})
	}
	return out
}

// withinLeftOut reports whether a check over its limit is within it once
// the findings naming missing names are left out; false when none is, or
// what the check added is not known.
func withinLeftOut(check string, g *gate.Gate, add *gate.Added, missing func(path, message string) bool) bool {
	if g == nil || add == nil {
		return false
	}
	counts, left := map[string]int{}, 0
	for _, a := range add.Findings {
		switch {
		case a.Check != check:
		case missing(a.Path, a.Message):
			left++
		default:
			counts[a.Level]++
		}
	}
	if left == 0 {
		return false
	}
	for _, c := range g.Checks {
		if c.ID != check {
			continue
		}
		for level, most := range c.Max {
			if counts[level] > most {
				return false
			}
		}
		return true
	}
	return false
}

// missingNamed tells a lint's finding that names what the code lacks in
// one of the tests' files, read as the proof reads a build's error (the
// rules' missing-name): the tests red by it on purpose. golangci-lint
// gives the compiler's lines in its message, at the package's first
// file: each line it holds must be one; else the finding itself, in a
// test file, is read. A file under one of roots is read from there.
func missingNamed(tests []string, rules []buildRules, built []buildError, roots ...string) func(path, message string) bool {
	in := map[string]bool{}
	for _, t := range tests {
		in[path.Clean(t)] = true
	}
	broke := map[string]bool{} // the build's own errors in the tests, the proof's to read
	for _, e := range built {
		if e.inTest {
			broke[e.file+"\x00"+e.msg] = true
		}
	}
	return func(p, message string) bool {
		if errs := buildErrorsIn(message, tests, rules, roots...); len(errs) > 0 {
			for _, e := range errs {
				if !e.missing && !broke[e.file+"\x00"+e.msg] {
					return false
				}
			}
			return true
		}
		if !in[path.Clean(strings.TrimPrefix(filepath.ToSlash(p), "./"))] {
			return false
		}
		for _, r := range rules {
			for _, re := range r.missing {
				if re.MatchString(strings.TrimSpace(message)) {
					return true
				}
			}
		}
		return false
	}
}

// seeLog is where a check's message names its log, on the machine that ran it.
var seeLog = regexp.MustCompile(`; see (/\S+\.log)`)

// ranOn is a gate's message without the folders of the machine that ran
// it, gone with the tests' tree: a failed check's log given by its last
// lines instead, its secrets masked, where the findings were marked left
// out.
func ranOn(msg string) string {
	msg = markedIn.ReplaceAllString(msg, "")
	return seeLog.ReplaceAllStringFunc(msg, func(m string) string {
		data, err := os.ReadFile(seeLog.FindStringSubmatch(m)[1])
		if err != nil || strings.TrimSpace(string(data)) == "" {
			return ""
		}
		lines := strings.Split(strings.TrimRight(mask.Mask(string(data)), "\n"), "\n")
		if len(lines) > logTail {
			lines = lines[len(lines)-logTail:]
		}
		return "; its output ends:\n" + strings.Join(lines, "\n") + "\n"
	})
}

// markedIn is where a gate marked the findings it compared.
var markedIn = regexp.MustCompile(`; each marked in /[^)]*`)

// logTail is the lines of a failed check's output told.
const logTail = 20

// layPatches writes the patches in tree: a whole file, or a diff applied;
// a diff that does not apply is a blocking verdict.
func layPatches(tree string, patches []intent.Intention) (*verdict.Verdict, error) {
	for _, p := range patches {
		if m, ok := p.Value.(map[string]any); ok {
			file, _ := m["file"].(string)
			content, _ := m["content"].(string)
			full := filepath.Join(tree, filepath.FromSlash(path.Clean(file)))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				return nil, err
			}
			continue
		}
		diff, _ := p.Value.(string)
		cmd := exec.Command("git", "-C", tree, "apply", "--recount", "--unidiff-zero", "-")
		cmd.Env = freshEnv() // the tree's own git, not the machine's config
		cmd.Stdin = strings.NewReader(intent.NormalizeDiff(diff))
		if out, err := cmd.CombinedOutput(); err != nil {
			return &verdict.Verdict{Status: verdict.Block, Summary: "a test's patch does not apply", Again: true,
				Findings: []verdict.Finding{{Rule: "patch-unreadable", Where: strings.Join(intent.PatchFiles(diff), ", "), Message: strings.TrimSpace(string(out))}}}, nil
		}
	}
	return nil, nil
}

// assumesWord opens a note naming what a test assumes of the code that
// its agent could not confirm (a helper, a signature): said on the Draft,
// for whoever builds on it.
const assumesWord = "assumes:"

// assumed are the notes saying what the tests assume, each without its
// word.
func assumed(notes []string) []string {
	var out []string
	for _, n := range notes {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(n), assumesWord); ok && strings.TrimSpace(rest) != "" {
			out = append(out, strings.TrimSpace(rest))
		}
	}
	return out
}

// aloneSaid marks ids, when one of them is a test file alone.
func aloneSaid(ids, alone []string) string {
	if slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(alone, id) }) {
		return " (by its file alone)"
	}
	return ""
}

// codes are ids, each in a code span.
func codes(ids []string) string { return "`" + strings.Join(ids, "`, `") + "`" }

// testPlan is the issue's Verification the tester writes from its tests
// (ADR-0066), as a human tester writes the test plan: each scenario and
// the tests its agent declared prove it, or the tester's reason for no
// new test, as it gave it; a test file
// alone, the file is all it proves.
func testPlan(t task, tested map[string][]string, said, undeclared map[string]string, alone []string) string {
	var b strings.Builder
	for _, sc := range t.Scenarios {
		if ids, ok := tested[sc.Name]; ok {
			fmt.Fprintf(&b, "- **%s:** %s%s.\n", sc.Name, codes(ids), aloneSaid(ids, alone))
		} else if n, ok := said[sc.Name]; ok {
			fmt.Fprintf(&b, "- **%s:** no new test, the tester says: %s\n", sc.Name, strings.ReplaceAll(strings.TrimSpace(n), "\n", " "))
		} else if n, ok := undeclared[sc.Name]; ok {
			fmt.Fprintf(&b, "- **%s:** not proven: %s\n", sc.Name, strings.ReplaceAll(strings.TrimSpace(n), "\n", " "))
		}
	}
	if t.Named {
		fmt.Fprintf(&b, "\nThe issue's %s is prose: the tester named these scenarios from it.\n", worktext.Name(worktext.Validation))
	}
	fmt.Fprintf(&b, "\nEach test fails on the code before the change, but a guard of a scenario kept as today, and passes once it is built; they are on `workline/tester/%s`. Written by the tester from its tests.", taskKey(t.Issue))
	return b.String()
}

// planSaid is what the tester says on the issue of its Verification: it
// wrote it; or a person's, kept word for word — and, when their text
// names not every test, that the tests prove it another way (ADR-0066).
func planSaid(t task, tested map[string][]string) string {
	if t.Verification == "" {
		return "the tester wrote its " + worktext.Name(worktext.Verification) + " from them: which test proves which scenario"
	}
	var other []string
	for _, sc := range t.Scenarios {
		for _, id := range tested[sc.Name] {
			if !strings.Contains(t.Verification, id[strings.LastIndexAny(id, "./:")+1:]) {
				other = append(other, "`"+id+"` ("+sc.Name+")")
			}
		}
	}
	if len(other) == 0 {
		return "its " + worktext.Name(worktext.Verification) + ", a person's, names each test: kept as written"
	}
	return "its " + worktext.Name(worktext.Verification) + ", a person's, is kept as written; the tests prove it another way: " + strings.Join(other, ", ")
}

// draftBody is the Draft's description: the issue it refers to, each
// scenario and the tests declared for it, what the tests assume, what the
// proof said; a test file alone, that the file is all it proves.
func draftBody(t task, tested map[string][]string, said, undeclared map[string]string, alone, guarded, assumes []string, proof *verdict.Verdict) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Refs #%d\n\nThe acceptance tests of #%d, written before the code: %s. "+
		"Whoever builds it pushes the code on this branch, and makes this pull request close the issue.\n\n",
		t.Issue, t.Issue, proof.Summary)
	if why := unprovenOf(*proof); why != "" {
		fmt.Fprintf(&b, "**Red unproven**: %s.\n\n", why)
	}
	b.WriteString("## Tests\n\nWhich test covers which scenario, as the tester declared it, each test red on the base, a guard of a scenario kept as today green there.\n\n")
	if t.Named {
		fmt.Fprintf(&b, "The issue's %s is prose: the tester named these scenarios from it; a builder may object to one.\n\n", worktext.Name(worktext.Validation))
	}
	b.WriteString("| Scenario | Test |\n|---|---|\n")
	for _, sc := range t.Scenarios {
		if ids, ok := tested[sc.Name]; ok {
			fmt.Fprintf(&b, "| %s | %s%s |\n", sc.Name, codes(ids), aloneSaid(ids, alone))
		}
	}
	if len(guarded) > 0 {
		fmt.Fprintf(&b, "\n**Guards**, kept as today, their tests green on the base as they must be: %s.\n", devmark.InertText(strings.Join(guarded, ", ")))
	}
	if len(alone) > 0 {
		fmt.Fprintf(&b, "\n**By its file alone**: %s. Its build broke on the base and its build-errors row names no test (no `test-name`), "+
			"so only the file is proven; the code's change must run a test of it, green.\n", codes(alone))
	}
	if len(said) > 0 {
		// The tester's words, never the engine's judgement of them: a
		// reason may name a test already there, or a reader's check.
		b.WriteString("\n**No new test**, as the tester says, unproven by any test of this Draft; a builder may object:\n\n")
		for _, sc := range t.Scenarios {
			if n, ok := said[sc.Name]; ok {
				fmt.Fprintf(&b, "- %s: the tester says: %s\n", devmark.InertText(sc.Name), strings.ReplaceAll(n, "\n", " "))
			}
		}
		b.WriteString("\nThe pull request that builds it lists these scenarios with these reasons: the person who accepts that pull request weighs each.\n")
	}
	if len(undeclared) > 0 {
		// The engine's fact: no test the proof found red is declared for
		// it, never a block (principle 15).
		b.WriteString("\n**Not proven**: no test of this Draft red on the base is declared for these scenarios, as the proof found; a builder may object:\n\n")
		for _, sc := range t.Scenarios {
			if n, ok := undeclared[sc.Name]; ok {
				fmt.Fprintf(&b, "- %s: %s\n", devmark.InertText(sc.Name), strings.ReplaceAll(n, "\n", " "))
			}
		}
		b.WriteString("\nThe pull request that builds it lists them: the person who accepts that pull request weighs each.\n")
	}
	if len(assumes) > 0 {
		b.WriteString("\n**Assumed**, not confirmed in the code by the tester:\n\n")
		for _, a := range assumes {
			fmt.Fprintf(&b, "- %s\n", strings.ReplaceAll(a, "\n", " "))
		}
	}
	for _, f := range proof.Findings {
		fmt.Fprintf(&b, "\n> %s (%s): %s\n", f.Rule, f.Level, f.Message)
	}
	return b.String()
}

// greenBeside are the new tests green (or skipped) on the base when the
// proof blocks for them alone, beside at least one new test red there, a
// guard aside; nil otherwise (#2872).
func greenBeside(proof verdict.Verdict, newTests, guards, written []string) []string {
	var greens []string
	for _, f := range proof.Findings {
		switch {
		case f.Level != "":
		case f.Rule == "test-green-on-base":
			greens = append(greens, f.Where)
		default:
			return nil // another block: not the green tests' alone
		}
	}
	guard := func(id string) bool {
		return slices.ContainsFunc(guards, func(g string) bool { ids, _ := declaredIn(g, newTests, written); return slices.Contains(ids, id) })
	}
	if len(greens) == 0 || !slices.ContainsFunc(newTests, func(id string) bool { return !slices.Contains(greens, id) && !guard(id) }) {
		return nil
	}
	return greens
}

// unprovenOf is why a proof is red unproven, "" when it is not.
func unprovenOf(v verdict.Verdict) string {
	for _, f := range v.Findings {
		if f.Rule == RedUnproven {
			return f.Message
		}
	}
	return ""
}

// enginesOnly refuses an agent's comment, label or verification: the
// tester's are the engine's own, its record, its replies and the
// Verification it writes from the tests, never the agent's.
func enginesOnly(intents []intent.Intention) *verdict.Verdict {
	for _, in := range intents {
		if in.Kind == "comment" || in.Kind == "label" || in.Kind == "verification" {
			return &verdict.Verdict{Status: verdict.Block, Summary: "the agent may propose only tests and notes",
				Findings: []verdict.Finding{{Rule: "not-the-agents", Where: in.Kind,
					Message: "a " + in.Kind + " is the engine's to write, from the tester's verdict: the agent answers with `patch` and `note` only"}}}
		}
	}
	return nil
}

// added is the text a patch adds: a file's content, or a diff's + lines.
func added(v any) string {
	if m, ok := v.(map[string]any); ok {
		c, _ := m["content"].(string)
		return c
	}
	diff, _ := v.(string)
	var b strings.Builder
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++") {
			b.WriteString(l[1:] + "\n")
		}
	}
	return b.String()
}

func noteText(v any) string {
	if m, ok := v.(map[string]any); ok {
		t, _ := m["text"].(string)
		return t
	}
	t, _ := v.(string)
	return t
}

// norm keeps a text's letters and digits, lowercased: a scenario's name
// read the same in a comment, `TestTwoByThree` or `test_two_by_three`.
func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func settingsIn(runDir string) (Settings, error) {
	m := map[string]any{}
	data, err := os.ReadFile(filepath.Join(runDir, "in", "settings.json"))
	if err != nil {
		return Settings{}, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return Settings{}, err
	}
	return SettingsFrom(m)
}

func final(runDir string, v verdict.Verdict) int {
	v.Final = true
	if err := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &v); err != nil {
		return fail(err)
	}
	return exitNothing
}

func write(runDir string, v verdict.Verdict) int {
	if err := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &v); err != nil {
		return fail(err)
	}
	switch v.Status { // the exit post's verdict says (role contract, "Exit codes")
	case verdict.Pass:
		return 0
	case verdict.Human:
		return 2
	case verdict.BlockedExternal:
		return exitExternal
	}
	return 1
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "tester:", err)
	return 1
}

// What a new test's run on the base says when it is not red there.
const (
	greenOnBase   = "passes on the base: it proves nothing the base does not already do; a new test must fail there first"
	skippedOnBase = "is skipped on the base: a skipped test is not red; a new test must fail there first"
)

// toMend says whether a refused proof holds a test not red on the base,
// and returns a copy of its findings telling the agent how to mend each:
// a test that passes there checks what the base already does, or checks
// it wrong; a skipped one does not run.
func toMend(findings []verdict.Finding) ([]verdict.Finding, bool) {
	told := slices.Clone(findings)
	found := false
	for i, f := range told {
		if f.Rule != "test-green-on-base" || f.Level != "" {
			continue
		}
		found = true
		switch f.Message {
		case greenOnBase:
			told[i].Message += "; make it check what the issue asks, so that it fails on the base; " +
				"or, if its scenario keeps what the base already does, the test is its guard: " +
				"its covers entry gives the reason \"kept as today\" beside its tests; " +
				"or, if the base already does what the scenarios say, send your tests again and say why in a `note`: " +
				"with no test red, the product owner is asked whether the issue is already true today, your words with it"
		case skippedOnBase:
			told[i].Message += "; make it run on the base, and fail there: a test that skips itself when what the issue adds is missing checks nothing yet"
		}
	}
	return told, found
}
