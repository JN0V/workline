package tester

// The objection (ADR-0055, a test that does not fit): the builder comments
// on a test's line, opened by `workline:objection`, and says why in its
// own words; it may name the test, its scenario and a kind, one a line
// (`test:`, `scenario:`, `kind:`, `why:`), and none is required: the
// tester's agent reads it. A fresh tester run answers
// in the thread: kept, with its reason, or rewritten, its own commit
// referring to the thread, still red on the base. Whatever kind the
// builder declares, the agent reads the why first: one that questions
// what the scenario asks, even in part, it answers `need:`, and the issue
// goes back to the product owner; with no agent, a declared `kind: need`
// goes there on the builder's word. Three answers a thread; still open
// after the second, the third run is offered the shared five whys skill,
// its analysis posted when given; past the third, the product owner
// settles it, then the issue is blocked.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/reviewmark"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/whys"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/checks/commitmsg"
	"github.com/JN0V/workline/internal/checks/testdef"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
	"github.com/JN0V/workline/internal/runner/worktree"
)

// The kinds an objection names, as the ADR words them: read whole, its
// key or its name, never by a word inside it ("not needed" is no need).
var kinds = []struct{ key, name string }{
	{"interface", "wrong interface"},
	{"over-specified", "over-specified"},
	{"contradicts", "contradicts another scenario"},
	{"untestable", "untestable as written"},
	{"need", "the need itself"},
	// A test the review finds missing, its cause a line of code: the
	// tester adds it or says why none is needed (#1265). No scenario
	// named: the tester reads them all.
	{"missing", "a test missing"},
	// The base changed its file too, and the two conflict: the engine
	// asks it (the developer's merge round), the base merged in for it.
	{"conflict", "in conflict with the base"},
}

// What an answer run does, decided before any agent.
const (
	modeAgent     = "agent"     // the tester's judgement: kept or rewritten
	modeNeed      = "need"      // with no agent, a declared need: the issue back to refine
	modeSettle    = "settle"    // past the tester's answers: the product owner settles (ADR-0059)
	modeBlocked   = "blocked"   // the builder objects still, past the product owner: Blocked
	modeMalformed = "malformed" // not an objection the tester can answer: said why
)

// objection is an objection's fields, from its first comment.
type objection struct {
	Test, Scenario, Kind, Why string
}

var fieldLine = regexp.MustCompile(`(?i)^\s*(?:[-*+]\s+)?(\**)\s*(test|scenario|kind|why)\s*\**\s*:\s*(.*)$`)

// parseObjection reads `test:`, `scenario:`, `kind:`, `why:` lines; why
// runs to the end. The kind is one of kinds, by its word. None is
// required: the first comment's whole text is the why of an objection
// with no `why:` line (freeForm).
func parseObjection(body string) (objection, []string) {
	var o objection
	text := strings.TrimSpace(body)
	text = strings.TrimSpace(strings.TrimPrefix(text, testmark.ObjectionWord))
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		m := fieldLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		label, v := m[2], strings.TrimSpace(m[3])
		if m[1] != "" { // a bold label, `**test:** value`: its closing marker
			v = strings.TrimSpace(strings.TrimPrefix(v, m[1]))
		}
		if !strings.EqualFold(label, "why") {
			v = unwrap(v)
		}
		switch strings.ToLower(label) {
		case "test":
			o.Test = v
		case "scenario":
			o.Scenario = v
		case "kind":
			o.Kind = v
		case "why":
			o.Why = strings.TrimSpace(v + "\n" + strings.Join(lines[i+1:], "\n"))
		}
		if strings.EqualFold(label, "why") {
			break
		}
	}
	return o, o.missing()
}

// freeForm is the objection the thread's first comment opens: its fields
// as parseObjection reads them, its whole text, the marker aside, its
// why when it gives no `why:` line. A free-form objection is read by the
// agent, never refused for its form.
func freeForm(body string) objection {
	o, _ := parseObjection(body)
	if strings.TrimSpace(o.Why) == "" {
		o.Why = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), testmark.ObjectionWord))
	}
	return o
}

// with is o, each field r gives replacing its own.
func (o objection) with(r objection) objection {
	for _, f := range []struct {
		to *string
		v  string
	}{{&o.Test, r.Test}, {&o.Scenario, r.Scenario}, {&o.Kind, r.Kind}, {&o.Why, r.Why}} {
		if f.v != "" {
			*f.to = f.v
		}
	}
	return o
}

// missing names what o lacks to be answered: words, nothing else. The
// test is the thread's line, the scenario and the kind the agent's to
// read when not named.
func (o objection) missing() []string {
	if strings.TrimSpace(o.Why) == "" {
		return []string{"why"}
	}
	return nil
}

// kindOf is the kind an objection declares, its key or its name whole,
// case and backticks aside; "" for any other words: the agent reads them.
func kindOf(s string) string {
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "`*"))
	for _, k := range kinds {
		if s == k.key || s == k.name {
			return k.key
		}
	}
	return ""
}

func kindName(key string) string {
	for _, k := range kinds {
		if k.key == key {
			return k.name
		}
	}
	return key
}

func kindNames() string {
	var n []string
	for _, k := range kinds {
		n = append(n, k.name)
	}
	return strings.Join(n, ", ")
}

// answer is what the answer run's pre leaves for post, in in/answer.json.
type answer struct {
	Mode      string            `json:"mode"`
	Why       string            `json:"why,omitempty"` // a malformed objection's reason
	MR        int               `json:"merge-request"`
	Issue     int               `json:"issue"`
	Thread    string            `json:"thread"`
	URL       string            `json:"url"`
	File      string            `json:"file"`
	Kind      string            `json:"kind,omitempty"`
	Scenario  worktext.Scenario `json:"scenario"`
	Answers   int               `json:"answers"`   // the tester's answers in the thread already
	FiveWhys  bool              `json:"five-whys"` // this answer is the one the five whys are due on
	Decided   string            `json:"decided"`   // a person's decision, past the bound
	Record    draftRecord       `json:"record"`
	Waiting   int               `json:"waiting"` // the objections left for the next runs
	Objection objection         `json:"objection"`
	// Line: the routing's states, as pre read them: where the issue goes
	// to settle or to block (ADR-0059).
	Line []routing.State `json:"line,omitempty"`
	// Text: the issue's title and body; a rewrite's missing name counts
	// as red only when it names it (#1111).
	Text   string `json:"text,omitempty"`
	Author string `json:"author,omitempty"` // the issue's, named in a call
	// Called: Decided is a person's word after the line's call on a
	// silent objection (#2590), not after a block.
	Called bool `json:"called,omitempty"`
	// whysPast: what its five whys have past the skill's indicators,
	// read as written and said.
	whysPast string
	// Scenarios, a test missing's: the issue's, the test may be any's;
	// From, the pull request whose review found it, where the answer is
	// said too (#1265).
	Scenarios []worktext.Scenario `json:"scenarios,omitempty"`
	From      int                 `json:"from,omitempty"`
	// Found: the line the review found it on, as its why names it: the
	// developer reads the answer by it. Title: the finding's, after it,
	// which the reviewer reads the answer by, its line moved or not.
	Found string `json:"found,omitempty"`
	Title string `json:"title,omitempty"`
	// Code: the file Found is in, as the pull request From has it,
	// often its branch's alone (#1416); CodeUnread, why it is not.
	Code       string `json:"code,omitempty"`
	CodeUnread string `json:"code-unread,omitempty"`
	// Main, on a conflict: the base's commit, of the branch Base, that the
	// answer merges into the Draft; Merged, that merge in this clone only,
	// git's markers in Conflicts.
	Base      string   `json:"base,omitempty"`
	Main      string   `json:"main,omitempty"`
	Merged    string   `json:"merged,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
}

// withMain merges the base's tip into the Draft's head, in this clone
// only, for an answer on a conflict: the agent reads both sides. Nothing
// when the Draft holds it already: an objection as any.
func (a *answer) withMain(f forge.Forge, repo, base string) error {
	refs := []string{"refs/remotes/origin/" + base, "refs/heads/" + base}
	if forge.KeepsBranches(f) {
		refs = refs[1:]
	}
	tip := ""
	for _, ref := range refs {
		if tip, _ = gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", ref+"^{commit}"); tip != "" {
			break
		}
	}
	if tip == "" {
		return fmt.Errorf("the base %q the test conflicts with is not in this clone: fetch it", base)
	}
	if exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", tip, "HEAD").Run() == nil {
		return nil
	}
	tree, files, err := worktree.MergeTree(repo, "HEAD", tip)
	if err != nil {
		return err
	}
	a.Merged, err = worktree.MergeCommit(repo, tree, "HEAD", tip, "workline: "+base+" merged into the Draft, its conflicts' markers left")
	a.Base, a.Main, a.Conflicts = base, tip, files
	return err
}

// reviewedOnWords finds, in a test missing's why, the pull request whose
// review found it, the line and the finding, as the developer writes them.
var reviewedOnWords = regexp.MustCompile("\\bon pull request (\\d+)\\b(?:, `([^`]+)`(?:: ([^\\n]*))?)?")

// reviewedOn is the pull request a test missing's why names, 0 for none,
// the line the review found it on and the finding's title, "" for none.
func reviewedOn(why string) (n int, found, title string) {
	m := reviewedOnWords.FindStringSubmatch(why)
	if m == nil {
		return 0, "", ""
	}
	n, _ = strconv.Atoi(m[1])
	return n, m[2], reviewmark.FindingTitle(m[3])
}

const answerFile = "answer.json"

// foundCode is the file a test missing's finding is on, as the pull
// request whose review found it has it (#1416): the builder's branch,
// fetched with the checkout, holds it when the tester's Draft does not.
// Cut past code-lines-max, said to the agent in it and to the person in
// cut; why when it cannot be read.
func foundCode(f forge.Forge, repo string, mr int, file string, s Settings) (code, unread, cut string) {
	m, err := f.MergeRequest(mr)
	if err != nil {
		return "", fmt.Sprintf("pull request %d could not be read: %v", mr, err), ""
	}
	var refs []string
	if m.Branch != "" {
		refs = append(refs, "origin/"+m.Branch, m.Branch)
	}
	if m.Head != "" {
		refs = append(refs, m.Head)
	}
	for _, ref := range refs {
		text, err := gitcmd.Output(repo, "show", ref+":"+file)
		if err != nil {
			continue
		}
		// Below 1, code-lines-max reads as the tester's default, as the
		// reviewer reads its own: said where it cuts.
		limit, read := s.CodeLinesMax, ""
		if limit <= 0 {
			limit, read = 1500, fmt.Sprintf(", %d set read as the tester's default", s.CodeLinesMax)
		}
		if lines := strings.Split(strings.TrimRight(text, "\n"), "\n"); len(lines) > limit {
			text = strings.Join(lines[:limit], "\n") + fmt.Sprintf("\n… cut: %d lines past code-lines-max (%d%s)", len(lines)-limit, limit, read)
			cut = fmt.Sprintf("the code the finding is on, `%s`, given to the tester's agent is cut from %d to %d lines, past code-lines-max: the whole is on pull request %d's branch; raise %s",
				file, len(lines), limit, mr, verdict.Setting("tester", "code-lines-max"))
		}
		return strings.TrimRight(text, "\n"), "", cut
	}
	return "", fmt.Sprintf("`%s` is not on pull request %d's branch, %s, as this checkout has it", file, mr, m.Branch), ""
}

// answerPre finds the first objection waiting for the tester's answer and
// decides who answers it.
func answerPre(runDir, repo string, s Settings) int {
	kind, num, _ := strings.Cut(os.Getenv("WORKLINE_TARGET"), ":")
	id, _ := strconv.Atoi(num)
	if kind != "merge-request" || id <= 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no merge request to answer on",
			Findings: []verdict.Finding{{Rule: "no-merge-request", Message: "the tester answers the objections of one merge request: run `workline test answer --merge-request <n>`"}}})
	}
	where := fmt.Sprintf("merge request %d", id)
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil {
		return fail(err)
	}
	if f == nil {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "no forge to read the objections from",
			Findings: []verdict.Finding{{Rule: "no-forge", Where: where, Message: "an objection is a comment on a line of the merge request, on a forge; " + forge.Missing}}})
	}
	external := func(err error) int { fmt.Fprintln(os.Stderr, err); return exitExternal }
	mr, err := f.MergeRequest(id)
	if errors.Is(err, forge.ErrUnreachable) {
		return external(err)
	} else if err != nil {
		return fail(err)
	}
	issue := testmark.BranchIssue(mr.Branch)
	if issue == 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "not a tester's branch",
			Findings: []verdict.Finding{{Rule: "not-a-testers-branch", Where: where,
				Message: "it comes from " + mr.Branch + ": the tester answers objections to its own tests, on " + testmark.TestsBranch + "<n>"}}})
	}
	th, ok := f.(forge.Threaded)
	if !ok {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "this forge lists no conversation on a line",
			Findings: []verdict.Finding{{Rule: "no-threads", Where: where, Message: "the objections are read from the merge request's comments on lines, which this forge does not list"}}})
	}
	// own: who wrote the record, its replies too (a GitHub reply in a
	// thread names no App: its login is learnt from the record).
	r, missing, own, err := readRecordKept(f, id)
	if errors.Is(err, forge.ErrUnreachable) {
		return external(err)
	} else if err != nil {
		return fail(err)
	}
	if missing != nil {
		return final(runDir, verdict.Verdict{Status: verdict.Block, Summary: "the tester's tests cannot be told", Findings: []verdict.Finding{*missing}})
	}
	threads, err := th.Threads(id)
	if errors.Is(err, forge.ErrUnreachable) {
		return external(err)
	} else if err != nil {
		return fail(err)
	}
	mine := func(n forge.Note, mark string) bool { return own.Wrote(n) && strings.Contains(n.Body, mark) }
	// read counts the tester's answers in a thread; once the product owner
	// was asked to settle it, a person's decision there, else whether the
	// builder objected again.
	read := func(t forge.Thread) (answers int, decided string, settled, again bool) {
		for _, c := range t.Comments {
			switch {
			case mine(c, testmark.SettleMark):
				settled = true
			case mine(c, testmark.AnswerMark):
				answers++
			case settled && c.Insider && !c.Bot:
				decided = c.Body // a person of the project, on the loop, after it
			case settled && !mine(c, testmark.BlockedMark):
				again = true // the builder still objects, past the product owner
			}
		}
		return answers, decided, settled, again
	}
	var waiting []forge.Thread
	for _, t := range threads {
		if t.Resolved || len(t.Comments) == 0 || (!strings.HasPrefix(strings.TrimSpace(t.Comments[0].Body), testmark.ObjectionWord) && !testmark.PersonsThread(t, testmark.AnyWriter)) {
			continue
		}
		if last := t.Comments[len(t.Comments)-1]; len(neededFiles(runDir)) > 0 && lacked(last.Body) {
			// Run again given the files it lacked (#1443): its turn again.
		} else if mine(last, testmark.AnswerMark) || mine(last, testmark.UnreadMark) || mine(last, testmark.SettleMark) ||
			mine(last, testmark.BlockedMark) {
			continue // answered, settled or blocked: the builder's turn, or the product owner's
		}
		waiting = append(waiting, t)
	}
	if len(waiting) == 0 {
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no objection waits for the tester's answer"})
	}
	t := waiting[0]
	a := answer{MR: id, Issue: issue, Thread: t.ID, URL: t.URL, File: t.Path, Record: r, Waiting: len(waiting) - 1}
	var settled, again bool
	a.Answers, a.Decided, settled, again = read(t)
	exchanges := s.Exchanges
	if exchanges <= 0 {
		exchanges = 3
	}
	// The first comment's fields, then those the builder gave in a reply,
	// the latest kept: an unreadable objection is completed in the thread.
	o := freeForm(t.Comments[0].Body)
	byPerson := testmark.PersonsThread(t, testmark.AnyWriter)
	if byPerson {
		// A person's review comment: a test missing, on the line it is on.
		o = objection{Test: t.Path, Kind: "missing", Why: strings.TrimSpace(t.Comments[0].Body)}
	}
	for _, c := range t.Comments[1:] {
		if own.Wrote(c) || byPerson {
			continue
		}
		if r, _ := parseObjection(c.Body); r != (objection{}) {
			o = o.with(r)
		}
	}
	unread := o.missing()
	a.Objection, a.Kind = o, kindOf(o.Kind)
	is, err := f.Issue(issue)
	if errors.Is(err, forge.ErrUnreachable) {
		return external(err)
	} else if err != nil {
		return fail(err)
	}
	if last := t.Comments[len(t.Comments)-1]; a.Decided == "" && !settled && last.Insider && !last.Bot && !own.Wrote(last) {
		// The line asked a person on a silent objection (#2590): their
		// word in the thread, last and after that call, is the decision,
		// as after a block. A word before the call is none: the call
		// asked past it.
		if b, ok := f.(forge.Backlog); ok {
			notes, err := b.Notes(forge.Target{Kind: "issue", ID: issue})
			if errors.Is(err, forge.ErrUnreachable) {
				return external(err)
			} else if err != nil && !errors.Is(err, forge.ErrAuthorsUnknown) {
				return fail(err)
			}
			if call, ok := testmark.LastCall(notes, t.ID); ok && after(last, call) {
				a.Decided, a.Called = last.Body, true
			}
		}
	}
	a.Text, a.Author = is.Title+"\n"+is.Body, is.Author
	scenarios := Scenarios(worktext.ByMeaning(is.Body)[worktext.Validation].Text)
	if len(scenarios) == 0 {
		scenarios = r.Scenarios // a Validation in prose: those its tester named
	}
	for _, sc := range scenarios {
		if o.Scenario != "" && norm(sc.Name) == norm(o.Scenario) {
			a.Scenario = sc
		}
	}
	switch {
	case a.Decided != "":
		a.Mode = modeAgent
	case settled && again && slices.Contains(is.Labels, record.LabelToRefine):
		// The product owner has not settled it yet: a reply meanwhile is
		// no objection past it.
		return final(runDir, verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("the product owner settles the objection: #%d waits in refine", issue),
			Findings: []verdict.Finding{{Rule: "objection-at-the-product-owner", Level: "info", Where: t.URL,
				Message: "the builder replied before the product owner settled it: nothing for the tester till it does"}}})
	case settled && again:
		a.Mode = modeBlocked
	case a.Answers >= exchanges:
		a.Mode = modeSettle
	case len(unread) > 0:
		a.Mode, a.Why = modeMalformed, "it says nothing past its marker"
	case r.Files[t.Path] == "":
		a.Mode, a.Why = modeMalformed, "its line is in `"+t.Path+"`, not one of the tester's tests ("+strings.Join(r.files(), ", ")+")"
	case a.Kind == "need" && a.Scenario.Name != "" && noAgent():
		// No agent to read it: the builder's own word routes it. With
		// one, the agent reads the why first (answered `need:`).
		a.Mode = modeNeed
	default:
		a.Mode = modeAgent
	}
	if a.Mode == modeAgent && a.Kind == "conflict" {
		if err := a.withMain(f, repo, mr.Base); err != nil {
			return fail(err)
		}
	}
	a.FiveWhys = a.Mode == modeAgent && a.Decided == "" && a.Answers == 2
	if a.Scenario.Name == "" {
		// No scenario named, or one the issue lacks: the agent reads them
		// all, and tells which the test is about.
		a.Scenarios = scenarios
	}
	if a.Kind == "missing" {
		a.From, a.Found, a.Title = reviewedOn(o.Why)
		if a.From > 0 && a.Found != "" {
			var cut string
			a.Code, a.CodeUnread, cut = foundCode(f, repo, a.From, worktext.LineOff(a.Found), s)
			if a.Mode != modeAgent {
				cut = "" // no agent is given it
			}
			if err := verdict.SayCut(runDir, cut); err != nil {
				return fail(err)
			}
		}
	}
	if line, err := routing.Load(repo); err == nil {
		a.Line = line.States
	}
	if data, err := json.Marshal(a); err != nil {
		return fail(err)
	} else if err := os.WriteFile(filepath.Join(runDir, "in", answerFile), data, 0o644); err != nil {
		return fail(err)
	}
	if a.Mode != modeAgent {
		// No task: the engine's own acts, applied with no agent asked.
		acts, _ := plainAnswer(a, s)
		if err := intent.Write(filepath.Join(runDir, "in", "fallback.yaml"), acts); err != nil {
			return fail(err)
		}
		return 0
	}
	if a.FiveWhys {
		if err := os.WriteFile(filepath.Join(runDir, "in", agent.SkillsFile), []byte(whys.Skill+"\n"), 0o644); err != nil {
			return fail(err)
		}
	}
	return writeAnswerTask(runDir, repo, a, t, is, s)
}

// writeAnswerTask gives the agent the scenario first, then the objection
// and the thread, the test as it stands, and the Scope's code only for
// an interface claim.
func writeAnswerTask(runDir, repo string, a answer, t forge.Thread, is *forge.Issue, s Settings) int {
	var b strings.Builder
	if a.Kind == "missing" {
		fmt.Fprintf(&b, "# A test the review finds missing, for #%d: %s\n\n", a.Issue, is.Title)
		b.WriteString("## The scenarios, a person's\n\n")
		for _, sc := range a.Scenarios {
			fmt.Fprintf(&b, "- **%s:** %s\n", sc.Name, sc.Text)
		}
		b.WriteString("\n")
	} else if a.Scenario.Name == "" {
		fmt.Fprintf(&b, "# An objection to a test of #%d: %s\n\n", a.Issue, is.Title)
		b.WriteString("## The scenarios, a person's\n\nThe objection names none of them: read which the test is about.\n\n")
		for _, sc := range a.Scenarios {
			fmt.Fprintf(&b, "- **%s:** %s\n", sc.Name, sc.Text)
		}
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, "# An objection to a test of #%d: %s\n\n", a.Issue, is.Title)
		fmt.Fprintf(&b, "## The scenario, a person's\n\n- **%s:** %s\n\n", a.Scenario.Name, a.Scenario.Text)
	}
	if a.Kind != "" {
		fmt.Fprintf(&b, "## The objection: %s\n\n", kindName(a.Kind))
	} else {
		b.WriteString("## The objection, in the builder's words\n\n")
	}
	for i, c := range t.Comments {
		who := "the builder"
		if i == 0 && a.Kind == "missing" && testmark.PersonsThread(t, testmark.AnyWriter) {
			who = "a person of the project"
		}
		switch {
		case strings.Contains(c.Body, testmark.AnswerMark), strings.Contains(c.Body, testmark.UnreadMark):
			who = "you, the tester"
		case strings.Contains(c.Body, testmark.SettleMark):
			who = "the engine, asking the product owner to settle it"
		case strings.Contains(c.Body, testmark.BlockedMark):
			who = "the engine, blocking the issue"
		case c.Insider && !c.Bot && a.Decided == c.Body:
			who = "a person of the project, deciding"
		}
		body := strings.TrimSpace(strings.NewReplacer(testmark.AnswerMark, "", testmark.SettleMark, "", testmark.BlockedMark, "", testmark.UnreadMark, "").Replace(c.Body))
		fmt.Fprintf(&b, "### %d. From %s\n\n%s\n\n", i+1, who, body)
	}
	switch {
	case a.Called:
		b.WriteString("A person of the project answered last, after the line asked one to decide on this silent objection: do what they decided. " +
			"A word of theirs that decides nothing, a question or \"looking at it\", is no decision: answer the objection as you would, and say in your reason that it waits for their decision.\n\n")
	case a.Decided != "":
		b.WriteString("A person of the project decided, last: do what they decided.\n\n")
	}
	if a.Main != "" {
		fmt.Fprintf(&b, "Since you wrote your tests, `%[1]s` changed the same place. Below, each file in conflict with `%[1]s`, at %[2]s, merged into your Draft: "+
			"the side after `<<<<<<<` is yours, the side before `>>>>>>>` is `%[1]s`'s.\n\n", a.Base, wording.Short(a.Main))
		for _, file := range a.Conflicts {
			data, err := gitcmd.Output(repo, "show", a.Merged+":"+file)
			if err != nil {
				data = "(deleted on one side)"
			}
			fmt.Fprintf(&b, "## `%s`, both sides\n\n````\n%s\n````\n\n", file, strings.TrimRight(data, "\n"))
		}
	} else {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(a.File)))
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(&b, "## The test, `%s`, as it stands\n\n````\n%s\n````\n", a.File, strings.TrimRight(string(data), "\n"))
	}
	if a.Kind == "missing" {
		fmt.Fprintf(&b, "Your other tests of #%d: %s.\n", a.Issue, strings.Join(otherFiles(a.Record, a.File), ", "))
		switch file := worktext.LineOff(a.Found); {
		case a.Code != "":
			fmt.Fprintf(&b, "\n## The code the finding is on, `%s`, as pull request %d has it\n\n````\n%s\n````\n", file, a.From, a.Code)
		case a.CodeUnread != "":
			fmt.Fprintf(&b, "\n## The code the finding is on\n\nNot given: %s.\n", a.CodeUnread)
		}
	}
	for _, p := range neededFiles(runDir) {
		if data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(p))); err == nil {
			fmt.Fprintf(&b, "\n## The code you said you lacked, `%s`\n\n````\n%s\n````\n", p, strings.TrimRight(string(data), "\n"))
		}
	}
	// An agent that reads files itself answers on the project as this
	// checkout has it, the Draft's head: the test objected to, the code
	// pushed under it, the helpers both call. It never
	// lacks code; any other agent is given what it asks for (`needs:`).
	reads := agent.ReadsFiles(os.Getenv("WORKLINE_AI"))
	if reads {
		at, what := "HEAD", "the head of your Draft, the tests and the code as they stand"
		if a.Main != "" {
			at, what = a.Merged, "the head of your Draft with `"+a.Base+"` merged in, git's markers left in the files in conflict"
		}
		if err := worktree.RunTree(repo, at, runDir, agent.ReadTreeDir); err != nil {
			return fail(err)
		}
		writeReading(&b, what, s)
	}
	head := b.String()
	b.Reset()
	lacks := "- **Lacks code**: a `note` opening `needs:`, the files you lack and why, when the code given does not let you write it.\n"
	if reads {
		lacks = ""
	}
	switch {
	case a.Main != "":
		own := "your own tests stay as you froze them: one changed or removed is refused"
		if a.Decided != "" {
			own = "your own tests change only as the person decided"
		}
		b.WriteString("\n## Your answer\n\n" +
			"- **Both sides kept**: each file in conflict as a `patch`, whole with `file` and `content`, no marker left, and a `note`, how you put them together. " +
			"Every line of `" + a.Base + "`'s stays as it has it, one changed or removed is refused, and " + own + ".\n" +
			"- **They contradict**: when not both can hold, one asking what the other forbids, no `patch`: a `note`, what each side asks and what a person must decide. The issue goes to a person.\n")
	case a.Kind == "missing":
		b.WriteString("\n## Your answer\n\n" +
			"The reviewer found a behaviour of the change with no test, its cause in the code: you are the one who writes the acceptance tests.\n\n" +
			"- **Added**: the test, as a `patch` of an existing file, the file whole with `file` and `content`, and a `note`, why. " +
			"It goes in `" + a.File + "`, or in another of your tests of #" + fmt.Sprint(a.Issue) + " listed above, if any, never a new file: a patch of any other file is refused. " +
			"It checks a scenario's Then, and fails on the code before the change.\n" +
			"- **None needed**: a `note`, why no acceptance test is needed (a scenario's test covers it already, naming it; or it is no behaviour a scenario asks).\n" +
			lacks)
	default:
		b.WriteString("\n## Your answer\n\n" +
			"- **Kept**: a `note`, the reason the test holds for the scenario.\n" +
			"- **Rewritten**: each file you change as a `patch`, whole with `file` and `content`, and a `note`, why: " +
			"the test objected to, another of your tests of #" + fmt.Sprint(a.Issue) + " (" + strings.Join(a.Record.files(), ", ") + "), a helper or fixture of theirs, " +
			"or a new file beside them; never a file already there that is not yours. " +
			"The tests still check the scenarios' Then, and fail on the code before the change.\n" +
			"- **The scenario questioned**: one `note` opening `need:`, when the objection questions what the scenario asks, even in part, whatever kind it declares: " +
			"what is in question, and the test's weakness it names too. The issue goes back to the product owner.\n")
	}
	if covers := declaredAt(a.Record); covers != "" {
		b.WriteString("- **Its tests, as declared**: a rewrite keeps these ids, or gives a `covers` entry, " +
			"`- covers: {scenario: <its name>, tests: [<test id>, …]}`, for each scenario whose tests it renames or removes, " +
			"one entry naming every test that covers it now:\n" + covers)
	}
	if a.FiveWhys {
		b.WriteString("- **The five whys**, if they help: two answers did not settle this thread. The five whys skill below may find its root cause; " +
			"give the analysis as its own `note` opening with `Five whys`, posted with your answer, and answer as the cause says.\n")
	}
	tail := b.String()
	text := head + tail
	if a.Kind == "interface" && !reads {
		var cuts []string
		var left string
		var lines int
		text, lines = fitTask(s, func(s Settings) string {
			var code strings.Builder
			cuts, left = writeCode(&code, repo, is.Title+"\n"+is.Body, worktext.ByMeaning(is.Body)[worktext.Scope].Text, nil, nil, s)
			return head + code.String() + tail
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

// declaredAt lists each scenario of the record and the tests it is
// declared covered by, a line each; "" for a record with none.
func declaredAt(r draftRecord) string {
	var b strings.Builder
	for _, sc := range slices.Sorted(maps.Keys(r.Covers)) {
		if len(r.Covers[sc]) > 0 {
			fmt.Fprintf(&b, "  - **%s:** %s\n", sc, codes(r.Covers[sc]))
		}
	}
	return b.String()
}

// answerPost holds the agent's answer to an objection; another's answer,
// written by pre, it only says.
func answerPost(runDir, repo string, s Settings) int {
	var a answer
	if data, err := os.ReadFile(filepath.Join(runDir, "in", answerFile)); err != nil {
		return fail(err)
	} else if err := json.Unmarshal(data, &a); err != nil {
		return fail(err)
	}
	if a.Mode != modeAgent {
		_, v := plainAnswer(a, s)
		return write(runDir, v)
	}
	code := judgeAnswer(runDir, repo, a, s)
	if code == 1 {
		sayRefusal(runDir, a)
	}
	return code
}

// sayRefusal says, in the objection's thread, that the answer was refused
// and why: the verdict's summary and each finding, `rule: message`; written
// to out/on-block.yaml, applied though the run blocks (#1668).
func sayRefusal(runDir string, a answer) {
	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil || v.Status != verdict.Block {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s.", testmark.RefusedWord, strings.TrimSuffix(v.Summary, "."))
	for _, f := range v.Findings {
		fmt.Fprintf(&b, "\n- `%s`: %s", f.Rule, f.Message)
	}
	for _, c := range verdict.Cuts(runDir) { // what its agent was given cut, said where the builder reads
		fmt.Fprintf(&b, "\n\nNot given whole: %s.", c)
	}
	said := []intent.Intention{a.reply(b.String() + "\n\nThe objection goes on: reply in this thread.")}
	if a.Main != "" { // the engine's objection: no builder replies
		said = a.toPerson(b.String())
	}
	if err := intent.Write(filepath.Join(runDir, "out", "on-block.yaml"), said); err != nil {
		fmt.Fprintln(os.Stderr, "tester:", err)
	}
}

// about names what the objection is about: its scenario, or, none named,
// the test's file.
func (a answer) about() string {
	if a.Scenario.Name != "" {
		return "scenario **" + a.Scenario.Name + "**"
	}
	return "`" + a.File + "`"
}

// reply is the tester's reply in the objection's thread.
func (a answer) reply(text string) intent.Intention {
	return intent.Intention{Kind: "comment", Value: map[string]any{"thread": a.Thread, "body": text + "\n\n" + testmark.AnswerMark}}
}

// left says the objections left for the next runs.
func (a answer) left() string {
	if a.Waiting == 0 {
		return ""
	}
	return fmt.Sprintf("; %d more objection%s for the next runs", a.Waiting, wording.Plural(a.Waiting, "", "s"))
}

// plainAnswer is an answer no agent gives, the engine's acts, which pre
// leaves in in/fallback.yaml, and its verdict: the form asked again, a
// person asked, the need sent to the product owner.
func plainAnswer(a answer, s Settings) ([]intent.Intention, verdict.Verdict) {
	switch a.Mode {
	case modeMalformed:
		return []intent.Intention{{Kind: "comment", Value: map[string]any{"thread": a.Thread, "body": fmt.Sprintf("**Not answered**: %s. An objection opens with `%s`, then says why the test does not fit, in your words, on a line of one of the tester's tests of #%d; it may name its `scenario:` and its `kind:` (%s). Reply in this thread.\n\n%s",
				a.Why, testmark.ObjectionWord, a.Issue, kindNames(), testmark.UnreadMark)}}},
			verdict.Verdict{Status: verdict.Pass, Summary: "an objection the tester cannot read, said in its thread" + a.left(),
				Findings: []verdict.Finding{{Rule: "objection-unreadable", Level: "warn", Where: a.URL, Message: a.Why}}}
	case modeSettle:
		quoted := strings.ReplaceAll(a.Objection.Why, "\n", "\n> ")
		return append([]intent.Intention{
				{Kind: "comment", Value: map[string]any{"issue": a.Issue, "sticky": "objection-" + a.Thread, "body": record.Said("The tester",
					fmt.Sprintf("asks the product owner to settle an objection to its test, %s, merge request %d ([the thread](%s))", a.about(), a.MR, a.URL),
					fmt.Sprintf("%d answers, and the builder still objects: \"%s\"", a.Answers, quoted),
					"the product owner amends the scenario, or keeps it and says why; the tester then keeps or adapts its test. Objected to again after that, the issue is blocked")}},
				a.reply(fmt.Sprintf("**The product owner settles it**: %d answers, and the objection still stands. #%d goes back to the product owner, which amends the scenario or keeps it; objected to again after that, #%d is blocked.\n\n%s",
					a.Answers, a.Issue, a.Issue, testmark.SettleMark))}, a.move(a.refineState())...),
			verdict.Verdict{Status: verdict.Pass, Summary: "an objection past the tester's answers: the product owner settles it" + a.left(),
				Findings: []verdict.Finding{{Rule: "objection-to-the-product-owner", Level: "warn", Where: a.URL,
					Message: fmt.Sprintf("%d answers did not settle it: #%d back to the product owner", a.Answers, a.Issue)}}}
	case modeBlocked:
		who, said := a.person(), record.Said("The tester",
			fmt.Sprintf("blocks this issue: an objection to its test, %s, merge request %d ([the thread](%s)), still stands", a.about(), a.MR, a.URL),
			"the builder objects again after the product owner settled it",
			"a person on the loop reads the thread, decides in it, and moves the issue back by its label")
		return append([]intent.Intention{ // its section edited, a call posted: a person decides, and only a new comment mails them
				{Kind: "comment", Value: map[string]any{"issue": a.Issue, "sticky": "objection-" + a.Thread, "update-only": true, "body": said}},
				{Kind: "comment", Value: map[string]any{"issue": a.Issue, "sticky": testmark.CallKey(a.Thread), "body": who + ", " + testmark.DecideAsk + ".\n\n" + said}},
				a.reply(fmt.Sprintf("**Blocked**: objected to again after the product owner settled it. #%d is blocked, its reason on it; a person of the project decides in this thread.\n\n%s", a.Issue, testmark.BlockedMark))},
				a.move(BlockedState)...),
			verdict.Verdict{Status: verdict.Pass, Summary: "an objection past the product owner: the issue blocked" + a.left(),
				Findings: []verdict.Finding{{Rule: "objection-blocked", Level: "warn", Where: a.URL, Message: fmt.Sprintf("objected to again after the product owner settled it: #%d blocked", a.Issue)}}}
	}
	return []intent.Intention{
			{Kind: "comment", Value: map[string]any{"issue": a.Issue, "sticky": "objection-" + a.Thread, "body": fmt.Sprintf(
				"**The builder's objection declares `kind: need`**, scenario **%s**, on its test in merge request %d ([the thread](%s)):\n\n> %s\n\n"+
					"Back to refine: the product owner amends the scenario, a person accepts it; the tester then adapts its test.",
				a.Scenario.Name, a.MR, a.URL, strings.ReplaceAll(a.Objection.Why, "\n", "\n> "))}},
			a.move(a.refineState())[0],
			a.reply(fmt.Sprintf("**Moved to refine**: this objection declares `kind: need`, the kind the product owner answers; the tester runs with no agent, so no agent read it. #%d is back to refine, the objection quoted on it; the tester adapts this test once the scenario is amended and ready again.", a.Issue))},
		verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("an objection declaring `kind: need`: #%d back to the product owner", a.Issue) + a.left()}
}

// person is who a call on the issue names: its author, unless a bot.
func (a answer) person() string {
	if a.Author != "" && !record.Bot(a.Author) {
		return "@" + a.Author
	}
	return "A person"
}

// toPerson blocks the issue for a person, at once: its conflict with the
// base is not settled, why says it, the tester's words or the engine's
// refusal of its answer. What it asks can be done: the answer that follows
// the decision may change the tester's own tests, never the base's.
func (a answer) toPerson(why string) []intent.Intention {
	said := record.Said("The tester",
		fmt.Sprintf("blocks this issue: its tests and `%s`'s, in conflict in %s, are not put together, merge request %d ([the thread](%s))", a.Base, codes(a.Conflicts), a.MR, a.URL),
		"its answer, below, says what stands in the way",
		fmt.Sprintf("a person on the loop decides in the thread what the tester's own test becomes, or does what the answer asks, then moves the issue back by its label; the tester's answer follows the decision. `%s`'s test stays as merged: where it is the wrong one, an issue of its own changes it", a.Base)) +
		"\nThe tester's answer:\n\n> " + strings.ReplaceAll(strings.TrimSpace(why), "\n", "\n> ") + "\n"
	return append([]intent.Intention{ // a call, a new comment: a person decides, and only a new comment mails them
		{Kind: "comment", Value: map[string]any{"issue": a.Issue, "sticky": testmark.CallKey(a.Thread), "body": a.person() + ", " + testmark.DecideAsk + ".\n\n" + said}},
		a.reply(fmt.Sprintf("**Blocked**, the two sides are not put together: %s\n\n#%d is blocked, its reason on it; a person of the project decides in this thread.\n\n%s", why, a.Issue, testmark.BlockedMark))},
		a.move(BlockedState)...)
}

// ownKept is the first run of lines the tester froze in file that content
// does not hold whole, "" when it holds each: both sides kept, its own
// tests are as they were proven.
func (a answer) ownKept(repo, file, content string) (string, error) {
	recorded, err := frozenText(repo, a.Record, file)
	if err != nil {
		return "", err
	}
	was, _ := gitcmd.Output(repo, "show", a.Record.Base+":"+file) // none: a file its Draft added
	if run, kept := missingRun(frozenRuns(lines(was), lines(recorded)), lines(content)); !kept {
		return run.name(), nil
	}
	return "", nil
}

// mergedClean are the tester's files, apart from those in conflict, that
// the merge of the base changed: whole, for the proof and the record to
// read them as the merge holds them.
func (a answer) mergedClean(repo string) ([]intent.Intention, error) {
	var out []intent.Intention
	for _, f := range a.Record.files() {
		blob, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", a.Merged+":"+f)
		if blob == "" || blob == a.Record.Files[f] || slices.Contains(a.Conflicts, f) {
			continue
		}
		text, err := gitcmd.Output(repo, "cat-file", "blob", blob)
		if err != nil {
			return nil, err
		}
		out = append(out, intent.Intention{Kind: "patch", Value: map[string]any{"file": f, "content": text}})
	}
	return out, nil
}

// needWord opens the agent's note saying an objection questions what the
// scenario asks: the product owner's to settle.
const needWord = "need:"

// needOf is the words of the agent's `need:` note, false for none.
func needOf(notes []string) (string, bool) {
	for _, n := range notes {
		n = strings.TrimSpace(n)
		if len(n) > len(needWord) && strings.EqualFold(n[:len(needWord)], needWord) {
			if rest := strings.TrimSpace(n[len(needWord):]); rest != "" {
				return rest, true
			}
		}
	}
	return "", false
}

// noAgent says the tester runs with no agent.
func noAgent() bool {
	ai := os.Getenv("WORKLINE_AI")
	return ai == "" || ai == "none"
}

// needRead sends the objection the agent read as questioning the scenario
// to the product owner: the issue back to refine, the builder's words and
// the agent's on it, the weakness it names carried to the refine and the
// next tests; a rewrite given beside it is not pushed.
func (a answer) needRead(words, why string, rewrote bool) ([]intent.Intention, verdict.Verdict) {
	quote := func(s string) string { return "> " + strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n> ") }
	out := []intent.Intention{
		{Kind: "comment", Value: map[string]any{"issue": a.Issue, "sticky": "objection-" + a.Thread, "body": fmt.Sprintf(
			"**The tester read an objection to its test, %s, as questioning what the scenario asks**, in merge request %d ([the thread](%s)). The builder's words:\n\n%s\n\nThe tester's:\n\n%s\n\n"+
				"Back to refine: the product owner amends the scenario, or keeps it and says why; the tester then adapts its test, the weakness named above with it.",
			a.about(), a.MR, a.URL, quote(a.Objection.Why), quote(words))}},
		a.move(a.refineState())[0],
		a.reply(fmt.Sprintf("**Moved to refine**: I read it as questioning what the scenario asks: %s%s\n\n#%d is back to refine, the objection and these words on it; this test is adapted once the scenario is amended and ready again.", words, why, a.Issue)),
	}
	v := verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("an objection read as questioning the scenario: #%d back to the product owner", a.Issue) + whysSaid(a) + a.left(),
		Findings: []verdict.Finding{{Rule: "objection-need-read", Level: "info", Where: a.URL, Message: words}}}
	if rewrote {
		v.Findings = append(v.Findings, verdict.Finding{Rule: "rewrite-not-pushed", Level: "warn", Where: a.File,
			Message: "the answer rewrote the test and read the objection as questioning the scenario: the scenario goes back first, the rewrite is not pushed"})
	}
	return out, v
}

// judgeAnswer holds the agent's answer: a reason always; a rewrite of the
// objected test only, whole, naming its scenario, red on the base.
func judgeAnswer(runDir, repo string, a answer, s Settings) int {
	reply, left := a.reply, a.left()
	intents, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		return fail(err)
	}
	if v := enginesOnly(intents); v != nil {
		return write(runDir, *v)
	}
	var patches []intent.Intention
	var notes, analyses []string
	for _, in := range intents {
		switch in.Kind {
		case "patch":
			patches = append(patches, in)
		case "note":
			if text := noteText(in.Value); a.FiveWhys && whys.Is(text) {
				analyses = append(analyses, text)
			} else {
				notes = append(notes, text)
			}
		}
	}
	block := func(rule, msg string) int {
		// Said in the thread too, where the builder looks (#1669): the
		// engine posts on-block.yaml when the run is blocked.
		// One sticky comment, whatever the reason: a second refusal updates
		// it, it adds no reply (#1882).
		said := intent.Intention{Kind: "comment", Value: map[string]any{"sticky": "refused",
			"body": "**The tester's answer is refused** (`" + rule + "`): " + msg + "\n\n" + testmark.AnswerMark}}
		if err := intent.Write(filepath.Join(runDir, "out", "on-block.yaml"), []intent.Intention{said}); err != nil {
			return fail(err)
		}
		// Both sides to keep, the agent mends it: asked again, told what it lost.
		return write(runDir, verdict.Verdict{Status: verdict.Block, Again: a.Main != "", Summary: "the tester's answer is refused",
			Findings: []verdict.Finding{{Rule: rule, Where: a.File, Message: msg}}})
	}
	if len(intents) == 0 {
		if ai := os.Getenv("WORKLINE_AI"); ai == "" || ai == "none" {
			return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no agent: the objection waits for the tester's answer" + left,
				Findings: []verdict.Finding{{Rule: "no-agent", Level: "warn", Where: a.URL,
					Message: "keeping or rewriting a test against its scenario is judgement: with no agent, nothing is answered; the tester runs with one (`--ai`), or a person answers"}}})
		}
	}
	reason := strings.TrimSpace(strings.Join(notes, "\n\n"))
	if reason == "" && len(analyses) > 0 { // the analysis alone: its words are the reason
		reason, analyses = strings.TrimSpace(strings.Join(analyses, "\n\n")), nil
	}
	if reason == "" {
		if why := os.Getenv("WORKLINE_AGENT_OVER_BUDGET"); why != "" && len(intents) == 0 {
			// Not asked: no word of the agent's to fault, the budget's.
			return block("prompt-over-budget", "the agent was not asked, its prompt over the tester's context budget ("+why+
				"): a person answers in this thread, or context.budget in the tester's role.yaml is raised")
		}
		return block("no-reason", "the answer gives no reason, a `note`: kept or rewritten, the builder is told why")
	}
	// What its agent was given cut is said where the answer is read,
	// never in the run alone.
	for _, c := range verdict.Cuts(runDir) {
		reason += "\n\nNot given whole: " + c + "."
	}
	// The five whys are offered, never required: given in the skill's
	// form, posted as it lays them out; else in the tester's words.
	why := ""
	for _, n := range analyses {
		if w, err := whys.Parse(n); err == nil && why == "" {
			why = "\n\n" + w.Markdown()
			a.whysPast = w.PastSaid() // read as written, said in the summary too
		} else {
			why += "\n\n" + strings.TrimSpace(n)
		}
	}
	a.FiveWhys = len(analyses) > 0
	missing := a.Kind == "missing"
	if a.Main != "" {
		for _, f := range a.Record.files() {
			if _, gone := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", a.Merged+":"+f); gone != nil {
				return write(runDir, verdict.Verdict{Status: verdict.Block, Summary: "the tester's answer is refused", Findings: []verdict.Finding{{Rule: "frozen-test-moved", Where: f,
					Message: fmt.Sprintf("`%s` renamed `%s`, one of the tester's frozen tests, since it was asked: no answer here puts the two together. A person merges `%[1]s` into the developer's branch and pushes; the line goes on from there", a.Base, f)}}})
			}
		}
		if words, need := needOf(notes); need || len(patches) == 0 && len(a.Conflicts) > 0 {
			why := cmp.Or(words, reason)
			if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), a.toPerson(why)); err != nil {
				return fail(err)
			}
			return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: fmt.Sprintf("its tests and %s's are not put together: #%d blocked for a person", a.Base, a.Issue) + left,
				Findings: []verdict.Finding{{Rule: "conflict-to-a-person", Level: "warn", Where: a.URL, Message: why}}})
		}
		for _, p := range patches {
			if pf := intent.PatchFiles(p.Value); len(pf) == 1 && !slices.Contains(a.Conflicts, pf[0]) {
				return block("rewrite-other-file", "`"+pf[0]+"` is not in conflict: only "+codes(a.Conflicts)+" is settled here")
			}
		}
		clean, err := a.mergedClean(repo)
		if err != nil {
			return fail(err)
		}
		patches = append(patches, clean...)
	}
	if words, ok := needOf(notes); ok && !missing {
		// The agent read the why as questioning what the scenario asks,
		// even in part: the product owner's, whatever kind it declares.
		out, v := a.needRead(words, why, len(patches) > 0)
		if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), out); err != nil {
			return fail(err)
		}
		return write(runDir, v)
	}
	// A declared need the agent read as about the test: said, the kind
	// it read, its reason after it.
	read := ""
	if a.Kind == "need" {
		read = "Read as an objection to its test, not to what the scenario asks, though it declares `kind: need`.\n\n"
	}
	at, _ := gitcmd.Output(repo, "rev-parse", "HEAD")
	act := testmark.Answered{Act: "kept", At: strings.TrimSpace(at), Model: asked(runDir), Scenario: a.Scenario, Test: a.File, Whys: a.FiveWhys, Missing: missing}
	if len(patches) == 0 {
		word := "**Kept**: "
		if missing {
			word = "**None needed**: "
		}
		// A note naming the code it lacks is no answer that the test
		// holds, nor that none is needed (#1416): said as lacking.
		_, _, lacks := needsOf(notes)
		if lacks {
			word, act.Act = "**Lacks code**: ", testmark.LacksCode
		}
		out := []intent.Intention{reply(read + word + reason + why + "\n" + act.Line())}
		out = append(out, a.toReview(word+reason)...)
		if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), out); err != nil {
			return fail(err)
		}
		if lacks {
			fs := []verdict.Finding{{Rule: "lacks-code", Level: "warn", Where: a.URL, Message: reason}}
			// The files it names, of the repository: the line gives them (#1443).
			if paths, _, _ := needsOf(notes); len(paths) > 0 {
				var known []string
				for _, p := range paths {
					clean := path.Clean(strings.TrimPrefix(p, "./"))
					if clean == "." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || slices.Contains(known, clean) {
						continue
					}
					if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(clean))); err == nil {
						known = append(known, clean)
					}
				}
				if len(known) > 0 {
					fs = append(fs, verdict.Finding{Rule: verdict.NeedsCode, Level: "info", Where: a.URL, Message: strings.Join(known, ", ")})
				}
			}
			return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no test written: it lacks code, said in the thread" + whysSaid(a) + left, Findings: fs})
		}
		if missing {
			return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "no test needed, the reason in the thread" + whysSaid(a) + left})
		}
		return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "the test is kept, the reason in the thread" + whysSaid(a) + left})
	}
	// Each file written whole, the last patch of a file standing: the
	// tester's own tests of the issue, their helpers and fixtures, or a
	// new file beside them; never a file already there that is not its
	// own (a rewrite may touch more than one file).
	var files []string
	byFile := map[string]intent.Intention{}
	base, on := a.Record.Base, "HEAD" // where it is proven red; where a diff is laid
	if a.Main != "" {
		base, on = a.Main, a.Merged
	}
	for _, p := range patches {
		pf := intent.PatchFiles(p.Value)
		if len(pf) != 1 {
			return block("rewrite-other-file", "a patch writes one file: not "+strings.Join(pf, ", "))
		}
		f := pf[0]
		if diff, ok := p.Value.(string); ok && a.Record.Files[f] != "" {
			// A diff of one of its tests: laid on the file, whole.
			content, err := laidWhole(repo, on, f, diff)
			if err != nil {
				return block("patch-unreadable", "the patch does not apply to `"+f+"`: "+err.Error())
			}
			p = intent.Intention{Kind: "patch", Value: map[string]any{"file": f, "content": content}}
		}
		m, ok := p.Value.(map[string]any)
		if !ok {
			return block("rewrite-not-whole", "a patch of `"+f+"`, a new file, gives it whole, `file` and `content`, never a diff")
		}
		if content, ok := m["content"].(string); ok {
			was, _ := gitcmd.Output(repo, "show", on+":"+f) // none: a new file
			m["content"] = inEndsOf(was, content)
		}
		if a.Record.Files[f] == "" {
			if !inTestFolder(a.Record, f) {
				return block("rewrite-other-file", "`"+f+"` is none of the tester's tests of #"+fmt.Sprint(a.Issue)+" ("+strings.Join(a.Record.files(), ", ")+"), nor a new file in a folder holding one")
			}
			// A new file is new: a file already on the branch, not the
			// tester's, is never overwritten by the whole-content patch.
			if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(f))); err == nil {
				return block("rewrite-other-file", "`"+f+"` exists already and is not one of the tester's tests: it is never overwritten; write a new file")
			}
		}
		if _, ok := byFile[f]; !ok {
			files = append(files, f)
		}
		byFile[f] = p
	}
	patches = patches[:0]
	for _, f := range files {
		patches = append(patches, byFile[f])
	}
	if missing || !slices.Contains(files, a.File) {
		a.File = files[0] // the test said written: the objected one, else the first
		act.Test = a.File
	}
	for _, f := range files {
		if line, ok := baseLineChanged(repo, base, f, byFile[f]); !ok {
			// A file the tests share with the base's: its lines stay (#1259).
			return block("test-line-changed", "the rewrite changes or removes "+line+" of `"+f+"` as the base holds it: a rewrite changes the tester's own lines alone")
		}
	}
	tree := "" // the merge's, on a conflict
	if a.Main != "" {
		for _, f := range files {
			if a.Decided != "" {
				break // its own tests change as a person decided; each scenario keeps one still
			}
			content, _ := byFile[f].Value.(map[string]any)["content"].(string)
			if lost, err := a.ownKept(repo, f, content); err != nil {
				return fail(err)
			} else if lost != "" {
				return block("test-line-changed", "putting both sides together changes or removes your own frozen lines from "+lost+", in `"+f+"`: keep both sides' tests whole")
			}
		}
		if tree, err = worktree.Settled(repo, a.Merged, patches); err != nil {
			return fail(err)
		}
		if left := worktree.MarkersLeft(repo, tree, a.Conflicts); len(left) > 0 {
			return block("conflict-not-settled", "conflict markers are left in "+codes(left)+": send each file in conflict whole, both sides in it")
		}
	}
	s.issue = a.Text
	entries, _ := coversOf(intents)
	s.guards, _ = guardsOf(entries) // a guard rewritten, its entry saying so, is green on the base
	var reds []string               // on a conflict: what was no guard before the base's merge, which may turn it green
	if a.Main != "" {
		s.guards = append(s.guards, a.Record.Tests...) // proven before, as they stand: green or not on the base merged in
		kept := a.Record.guardsFrozen(repo, entries, s)
		reds = slices.DeleteFunc(slices.Clone(a.Record.Tests), func(id string) bool { return slices.Contains(kept, id) })
	} else if os.Getenv("WORKLINE_JUDGED") != "answered" { // answered: the proof is made, its guards read
		s.frozen = a.Record.guardsFrozen(repo, entries, s)
	}
	proved, readers := slices.Clone(patches), []string(nil)
	var fixtures []string
	for _, f := range files {
		if !s.Tests().Test(f) {
			fixtures = append(fixtures, f)
		}
	}
	if len(fixtures) > 0 {
		// A fixture holds no test: it is proven red through the frozen
		// tests that read it, laid on the base beside it (#2484).
		// Each fixture its own readers: every file of the rewrite proven.
		for _, f := range fixtures {
			read := fixtureReaders(repo, a.Record, f, s.Tests())
			if len(read) == 0 {
				return block("no-test-reads", "no test reads "+f+": none of the frozen tests, in its folder or above, names it, so the rewrite is not proven red")
			}
			for _, t := range read {
				if !slices.Contains(readers, t) && !slices.Contains(files, t) {
					readers = append(readers, t)
				}
			}
		}
		var err error
		if proved, err = withReaders(repo, a.Record, proved, readers); err != nil {
			return fail(err)
		}
		// The fixtures count with the tests: the proof is of tests alone.
		s.Paths = append(slices.Clone(s.Paths), fixtures...)
	}
	proof, newTests, blobs, asked, err := proveJudged(runDir, repo, base, proved, s)
	if err != nil {
		return fail(err)
	}
	if asked { // the engine asks the judge, and runs post again with its answer
		return write(runDir, *proof)
	}
	if proof.Status == verdict.Pass && len(newTests) == 0 {
		proof.Status = verdict.Block
		proof.Findings = append(proof.Findings, verdict.Finding{Rule: "no-new-test", Where: s.Report, Message: "the report names no test of the rewrite: it is not proven red"})
	}
	if proof.Status != verdict.Pass {
		proof.Summary = "the rewrite is not red on the base: " + proof.Summary
		return write(runDir, *proof)
	}
	if len(readers) > 0 {
		proof.Findings = append(proof.Findings, verdict.Finding{Rule: "fixture-read", Level: "info", Where: a.File,
			Message: "proven through the frozen tests that read it, " + codes(readers) + ": " + codes(newTests) + " red on the base with the rewrite"})
	}
	act.Act, act.Blob = "rewritten", blobs[a.File]
	r := a.Record
	for _, f := range files {
		r = r.rewritten(f, blobs[f], *proof)
	}
	r = r.retested(repo, files, newTests, erroredOf(runDir, newTests), s)
	r.Base = base
	if a.Main != "" {
		r.Reds = reds
	}
	// Its scenario still has its tests, as declared: never one guessed
	// from a name (ADR-0065, change 4).
	if why := r.recovered(intents, newTests, files...); why != "" {
		return block("scenario-without-test", why)
	}
	word := "**Rewritten**"
	if len(files) > 1 {
		word += " " + codes(files) + ","
	}
	if missing {
		word = "**Added** in " + codes(files)
	}
	mr := map[string]any{"push": commitFor(files, a.URL, missing, committerSettings(repo))}
	if a.Main != "" {
		// The merge committed whole, its tree this one: no patch beside it.
		settled := a.Conflicts
		if len(settled) == 0 {
			settled = files // git put both sides together
		}
		word, patches = "**Both sides kept** in "+codes(settled)+", `"+a.Base+"` merged in", nil
		mr = map[string]any{"push": fmt.Sprintf("Merge branch '%s' into %s%d\n\nConflicts settled: %s\n\nRefs %s", a.Base, testmark.TestsBranch, a.Issue, strings.Join(settled, ", "), a.URL),
			"merge": a.Main, "tree": tree}
		if err := worktree.BundleMerge(filepath.Join(runDir, devmark.MergeBundle), repo, tree, "HEAD", a.Main); err != nil {
			return fail(err)
		}
	}
	out := append(slices.Clone(patches),
		reply(read+word+", the tester's own commit on this branch, red on the base: "+reason+why+guardsSaid(*proof)+unprovenSaid(*proof)+"\n"+act.Line()),
		intent.Intention{Kind: "comment", Value: r.intention()["comment"]})
	out = append(out, a.toReview(word+": "+reason)...)
	for _, in := range intents {
		if in.Kind == "note" && (!a.FiveWhys || !whys.Is(noteText(in.Value))) {
			out = append(out, in) // the five whys are in the thread already
		}
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), out); err != nil {
		return fail(err)
	}
	data, err := yaml.Marshal(mr)
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "out", "merge-request.yaml"), data, 0o644); err != nil {
		return fail(err)
	}
	done := "the test is rewritten"
	if missing {
		done = "the test missing is added"
	}
	if a.Main != "" {
		done = a.Base + " merged into the Draft, both sides' tests kept"
	}
	proof.Summary = done + ", red on the base: " + proof.Summary + whysSaid(a) + left
	return write(runDir, *proof)
}

// subjectMax is the committer's subject indicator as it ships: a subject
// past it is said on every merge request, and the developer, which only
// adds commits, cannot mend the tester's (#1941).
const subjectMax = 72

// committerSettings are the committer's settings for the project: its
// subject indicator and allowed types. Unread, the role's own as it ships
// them, else the indicator alone.
func committerSettings(repo string) commitmsg.Settings {
	r, err := role.Load(os.Getenv("WORKLINE_ROLES_DIR"), "committer")
	if err != nil {
		return commitmsg.Settings{SubjectChars: subjectMax}
	}
	own, _ := commitmsg.SettingsFrom(r.MergedSettings(&role.ProjectConfig{}))
	if own.SubjectChars <= 0 {
		own.SubjectChars = subjectMax
	}
	cfg, err := role.LoadProjectConfig(repo)
	if err != nil {
		return own
	}
	s, err := commitmsg.SettingsFrom(r.MergedSettings(cfg))
	if err != nil {
		return own
	}
	if s.SubjectChars <= 0 {
		s.SubjectChars = subjectMax
	}
	return s
}

// objectionCommit is the message of the tester's commit on an
// objection: the file's base name in the subject, the subject within
// the committer's indicator whatever the path, of a type it allows, the full
// path in the body.
func objectionCommit(file, url string, missing bool, cs commitmsg.Settings) string {
	typ := "test"
	if len(cs.Types) > 0 && !slices.Contains(cs.Types, typ) {
		typ = cs.Types[0]
	}
	head := typ + ": "
	s, short := head+"rewrite "+path.Base(file)+" on an objection", head+"rewrite a test on an objection"
	if missing {
		s, short = head+"add a test the review asks to "+path.Base(file), head+"add a test the review asks for"
	}
	limit := cs.SubjectChars
	if limit <= 0 {
		limit = subjectMax
	}
	if utf8.RuneCountInString(s) > limit {
		s = short
	}
	if utf8.RuneCountInString(s) > limit {
		var cut string
		for _, w := range strings.Fields(s) {
			next := strings.TrimSpace(cut + " " + w)
			if utf8.RuneCountInString(next) > limit {
				break
			}
			cut = next
		}
		if cut == "" || utf8.RuneCountInString(cut) <= utf8.RuneCountInString(head) {
			cut = string([]rune(s)[:limit])
		}
		s = cut
	}
	return s + "\n\nFile: " + file + "\n\nRefs " + url
}

// commitFor is the message of the tester's commit on an objection that
// writes files: one, objectionCommit's; more, their count in the subject
// and each path in the body.
func commitFor(files []string, url string, missing bool, cs commitmsg.Settings) string {
	if len(files) == 1 {
		return objectionCommit(files[0], url, missing, cs)
	}
	msg := objectionCommit(files[0], url, missing, cs)
	subject, _, _ := strings.Cut(msg, "\n")
	typ, _, _ := strings.Cut(subject, ": ")
	s := fmt.Sprintf("%s: rewrite %d test files on an objection", typ, len(files))
	if missing {
		s = fmt.Sprintf("%s: add the tests the review asks for", typ)
	}
	if limit := cmp.Or(cs.SubjectChars, subjectMax); utf8.RuneCountInString(s) > limit {
		s = subject
	}
	return s + "\n\nFiles: " + strings.Join(files, ", ") + "\n\nRefs " + url
}

// laidWhole is file as diff leaves it, laid on the commit on, on an index
// of its own: the checkout is not touched.
func laidWhole(repo, on, file, diff string) (string, error) {
	tmp, err := os.MkdirTemp("", "workline-laid-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	run := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env, cmd.Stdin = append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index")), strings.NewReader(stdin)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(stderr.String()))
		}
		return string(out), nil
	}
	if _, err := run("", "read-tree", on); err != nil {
		return "", err
	}
	if _, err := run(intent.NormalizeDiff(diff), "apply", "--cached", "--recount", "-"); err != nil {
		return "", err
	}
	return run("", "show", ":"+file)
}

// toReview is a test missing's answer said on the pull request whose
// review found it (#1265), where the review and the developer read it;
// none for another objection, or a why naming no pull request.
func (a answer) toReview(text string) []intent.Intention {
	if a.Kind != "missing" || a.From == 0 {
		return nil
	}
	return []intent.Intention{{Kind: "comment", Value: map[string]any{"merge-request": a.From, "sticky": testmark.TesterAnswerKey + a.Thread,
		"body": reviewmark.TesterAnswer(a.Found, a.Title, a.URL, text)}}}
}

// otherFiles are the record's tests but file, sorted, each in code.
func otherFiles(r draftRecord, file string) []string {
	var out []string
	for _, f := range r.files() {
		if f != file {
			out = append(out, "`"+f+"`")
		}
	}
	if len(out) == 0 {
		return []string{"none"}
	}
	return out
}

// rewritten is the record once file is rewritten to blob, proven by
// proof: a rewrite red unproven says why (ADR-0065); one proven keeps
// what an earlier proof said, the other tests' proof not run again.
func (r draftRecord) rewritten(file, blob string, proof verdict.Verdict) draftRecord {
	files := map[string]string{}
	for f, b := range r.Files {
		files[f] = b
	}
	files[file] = blob
	r.Files = files
	if why := unprovenOf(proof); why != "" {
		r.RedUnproven = why
	}
	return r
}

// retested is the record once files are rewritten, their new tests added:
// the files' old tests come off its Tests, those named file:name and those a
// run of the base with the file as frozen (HEAD's) reports. That run
// failing, the record keeps no test ids, said by the green proof: never
// a test required that the rewrite renamed.
func (r draftRecord) retested(repo string, files, added, errored []string, s Settings) draftRecord {
	if len(r.Tests) == 0 {
		return r
	}
	head, err := gitcmd.Output(repo, "rev-parse", "--verify", "HEAD")
	if err != nil {
		r.Tests, r.Errored = nil, nil
		return r
	}
	old, f := run(repo, r.Base, files, strings.TrimSpace(head), s, "on the base with "+strings.Join(files, ", ")+" as frozen")
	if f != nil && f.Rule != "report-missing" { // no report: a build broken, its tests named file:name
		r.Tests, r.Errored = nil, nil
		return r
	}
	for _, file := range files {
		r = r.withTests(file, old.results, added, errored)
	}
	return r
}

// withTests is r, file's old tests (those old reports, or named file:name)
// replaced by added, errored those of added the red run wrote with no
// class, failed.
func (r draftRecord) withTests(file string, old map[string]result, added, errored []string) draftRecord {
	var tests []string
	for _, t := range r.Tests {
		if _, ok := old[t]; !ok && !strings.HasPrefix(t, file+":") {
			tests = append(tests, t)
		}
	}
	r.Tests = slices.Compact(slices.Sorted(slices.Values(append(tests, added...))))
	kept := slices.DeleteFunc(append(slices.Clone(r.Errored), errored...), func(t string) bool { return !slices.Contains(r.Tests, t) })
	r.Errored = slices.Compact(slices.Sorted(slices.Values(kept)))
	return r
}

// unprovenSaid is the reply's line on a rewrite the judge did not settle.
func unprovenSaid(proof verdict.Verdict) string {
	if why := unprovenOf(proof); why != "" {
		return "\n\n**Red unproven**: " + why
	}
	return ""
}

// whysSaid says the five whys were posted with the answer.
func whysSaid(a answer) string {
	if !a.FiveWhys {
		return ""
	}
	if a.whysPast != "" {
		return ", the five whys with it (" + a.whysPast + ")"
	}
	return ", the five whys with it"
}

// unwrap strips one pair of markdown markers wrapping the whole value,
// bold, italic or code; never a marker that only ends the text, nor the
// outer two of several spans.
func unwrap(v string) string {
	for _, m := range []string{"**", "*", "`"} {
		if len(v) > 2*len(m) && strings.HasPrefix(v, m) && strings.HasSuffix(v, m) {
			if in := v[len(m) : len(v)-len(m)]; !strings.Contains(in, m) {
				return strings.TrimSpace(in)
			}
			return v
		}
	}
	return v
}

// BlockedState is the state an issue the roles do not agree on goes to
// (ADR-0059, decision 6).
const BlockedState = "blocked"

// refineState is the product owner's state in the routing's table, as
// pre read it: refine, shipped.
func (a answer) refineState() string {
	for _, st := range a.Line {
		if st.Role == "product-owner" {
			return st.Name
		}
	}
	return "refine"
}

// move is the label moving the objection's issue to the state named, its
// other states' labels off (the routing's table); the shipped labels when
// the table is not read.
func (a answer) move(to string) []intent.Intention {
	add, remove := []string{record.LabelToRefine}, []string{record.LabelReady, record.LabelNeedsTests, record.LabelBlocked}
	if to == BlockedState {
		add, remove = []string{record.LabelBlocked}, []string{record.LabelReady, record.LabelNeedsTests, record.LabelToRefine, record.LabelDoing}
	}
	if ad, rm, err := (&routing.Config{States: a.Line}).Move(to); err == nil {
		add, remove = ad, rm
	}
	return []intent.Intention{{Kind: "label", Value: map[string]any{"issue": a.Issue, "add": add, "remove": remove}}}
}

// lacked says whether a comment is the tester's answer that it lacks code.
func lacked(body string) bool {
	a, ok := testmark.ReadAnswered(body)
	return ok && a.Act == testmark.LacksCode && testmark.IsAnswered(body)
}

// fixtureReaders are the record's frozen test files that read fixture,
// sorted: each in the fixture's folder or above it, its source text
// naming the fixture by its path from the test's folder or its base name
// (#2484). Only the frozen tests are searched.
func fixtureReaders(repo string, r draftRecord, fixture string, tests testdef.Def) []string {
	fixture = path.Clean(fixture)
	var out []string
	for _, f := range r.files() {
		if f == fixture || !tests.Test(f) {
			continue
		}
		dir := path.Dir(f)
		rel := fixture
		if dir != "." {
			var ok bool
			if rel, ok = strings.CutPrefix(fixture, dir+"/"); !ok {
				continue // the fixture is not in the test's folder, nor below it
			}
		}
		text, err := frozenText(repo, r, f)
		if err != nil {
			continue
		}
		if strings.Contains(text, rel) || strings.Contains(text, path.Base(fixture)) {
			out = append(out, f)
		}
	}
	return out
}

// frozenText is a frozen file's text as the record holds it: its blob,
// else the checkout's file.
func frozenText(repo string, r draftRecord, file string) (string, error) {
	if blob := r.Files[file]; blob != "" {
		if out, err := gitcmd.Output(repo, "cat-file", "blob", blob); err == nil {
			return out, nil
		}
	}
	data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(file)))
	return string(data), err
}

// withReaders are the fixture's patches with each of its readers laid
// whole, as frozen, after them: the fixture's patch first, the cause a
// judge reads.
func withReaders(repo string, r draftRecord, patches []intent.Intention, readers []string) ([]intent.Intention, error) {
	out := slices.Clone(patches)
	for _, f := range readers {
		text, err := frozenText(repo, r, f)
		if err != nil {
			return nil, fmt.Errorf("the frozen test %s, which reads the fixture, cannot be read: %w", f, err)
		}
		out = append(out, intent.Intention{Kind: "patch", Value: map[string]any{"file": f, "content": text}})
	}
	return out, nil
}

// inTestFolder says whether file sits in a folder holding one of the
// record's tests.
func inTestFolder(r draftRecord, file string) bool {
	dir := path.Dir(file)
	for f := range r.Files {
		if path.Dir(f) == dir {
			return true
		}
	}
	return false
}

// after says whether a person's word in a thread came after the call to
// a person on it (#2590); true when the forge does not date one of them,
// as after a block today.
func after(word, call forge.Note) bool {
	w, wok := testmark.When(word)
	c, cok := testmark.When(call)
	return !wok || !cok || w.After(c)
}
