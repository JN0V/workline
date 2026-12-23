// Package contract is how a role's built-in code joins the engine: the
// role registers its steps by name, and the engine calls them through the
// registry, never by importing the role (ADR-0070 §6 e). It imports no
// engine, line nor role's code package.
package contract

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/docmark"
	"github.com/JN0V/workline/internal/runner/judgemark"
	"github.com/JN0V/workline/internal/runner/role"
)

// Step is a role's built-in pre or post: it reads and writes the run
// folder, and returns the exit code the engine reads from a step's file.
type Step func(runDir, repo string) int

// Role is what a role's built-in code offers: either step may be nil;
// Code, offered by the role whose code the engine merges; Tests, by the
// role that runs the project's tests; Record, by a role whose sticky
// comment keeps a record its next run reads; Review, by the role that
// reviews a change; Docs, by the role that keeps the docs; Acts, by the
// role that keeps the backlog.
type Role struct {
	Pre, Post  Step
	Code       *Code
	Tests      *Tests
	Record     *Record
	Review     *Review
	Docs       *Docs
	DocsSample *DocsSample
	Acts       *Acts
}

// Docs is what the doctor asks of the role that keeps the docs: the
// documentalist's.
type Docs struct {
	// Coverage sorts the docs under globs: those declaring their sources,
	// those declaring none (`sources: []`), those declaring nothing.
	Coverage func(repo string, globs []string) (tracked, none, untracked []string, err error)
	// UnreadDocs says the files read as docs the role does not read; ""
	// when there are none.
	UnreadDocs func(repo string, globs []string) (string, error)
}

// Record is how a role's sticky comment merges its record with the one
// the comment holds by then (#375), what the engine asks as it applies a
// run that read a record (the intention's `read`).
type Record struct {
	// Merge is body, this run's comment, its record merged with found's,
	// the comment's now; read, the record the run read. A record that
	// does not read leaves body as it is.
	Merge func(body, read, found string) string
	// Into is found, the comment's text from a later run applied first,
	// body's record merged into it, marker taken out; "" when a record
	// does not read (#598).
	Into func(found, body, read, marker string) string
}

// Code is what the engine and the line ask of the role whose code they
// merge, beside its steps: the developer's.
type Code struct {
	// Guarded says, for a file, the rule that keeps a change to it from
	// being trusted to its own run, the rules read at the commit at; ""
	// for any other file.
	Guarded func(repo, at string) func(string) string
	// RoundDue says whether a round of the role is due on mr, its open
	// request: what the line's reconciler wakes it for.
	RoundDue func(f forge.Forge, repo string, mr forge.MergeRequest) (bool, error)
	// Held are the files each claimed issue holds, by its open requests'
	// changes (changed) or its Scope's paths; Overlapping, the first held
	// issue whose files is's Scope overlaps, and the path.
	Held        func(issues []forge.Issue, mrs []forge.MergeRequest, claimLabel string, letGo map[int]bool, files []string, changed Diffs) map[int][]string
	Overlapping func(is forge.Issue, held map[int][]string, files []string) (int, string)
	// Changed reads open requests' changed files with git in repo; RepoFiles,
	// the files the repository's index holds.
	Changed   func(repo string, keeps bool) Diffs
	RepoFiles func(repo string) []string
	// ClaimHours: the hours a claim with no pull request is kept, read
	// from the role's settings.
	ClaimHours func(settings map[string]any) int
}

// Review is what the engine and other roles ask of the role that reviews
// a change: the reviewer's.
type Review struct {
	// ReviewedAll says whether the record a summary comment holds covers
	// every commit base..head, by its id or its change's patch id (#1254).
	ReviewedAll func(repo, base, head, summary string) (bool, error)
	// RulesOn runs the reviewer's rules, no agent, on what head adds to
	// base in repo, as the project sets them: the findings that block.
	// Another role runs them on what it writes before the review (#1040).
	RulesOn func(repo, base, head string) ([]verdict.Finding, error)
	// ServeReads serves reads a judge asked, as a judge of the code's are:
	// the text served, the lines it holds, each read refused with why.
	ServeReads func(repo, rev, cause string, reads []judgemark.Read, left, linesMax int) (served string, lines int, refused []string)
}

// Registry holds roles by name.
type Registry struct {
	mu    sync.RWMutex
	roles map[string]Role
}

// NewRegistry returns an empty registry: a test fills its own with
// fixture roles, apart from the shipped ones.
func NewRegistry() *Registry { return &Registry{roles: map[string]Role{}} }

// Join adds a role; a name joined twice, a second role offering Code,
// Tests, Review, Docs or Acts, or a Record, Tests, Review, Docs or Acts
// missing a function, is a programming error.
func (r *Registry) Join(name string, role Role) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.roles[name]; ok {
		panic(fmt.Sprintf("contract: the role %q joined twice", name))
	}
	if role.Review != nil && (role.Review.RulesOn == nil || role.Review.ServeReads == nil) {
		panic(fmt.Sprintf("contract: the role %q offers a review missing a function", name))
	}
	if role.Code != nil {
		for n, other := range r.roles {
			if other.Code != nil {
				panic(fmt.Sprintf("contract: the role %q offers the code the engine merges, as %q does", name, n))
			}
		}
	}
	if role.Tests != nil {
		for n, other := range r.roles {
			if other.Tests != nil {
				panic(fmt.Sprintf("contract: the role %q offers the project's tests, as %q does", name, n))
			}
		}
	}
	if role.Review != nil {
		for n, other := range r.roles {
			if other.Review != nil {
				panic(fmt.Sprintf("contract: the role %q offers the review of a change, as %q does", name, n))
			}
		}
	}
	if role.Docs != nil {
		for n, other := range r.roles {
			if other.Docs != nil {
				panic(fmt.Sprintf("contract: the role %q offers the docs, as %q does", name, n))
			}
		}
	}
	if role.Record != nil && (role.Record.Merge == nil || role.Record.Into == nil) {
		panic(fmt.Sprintf("contract: the role %q offers a record missing a merge", name))
	}
	if role.Review != nil && role.Review.ReviewedAll == nil {
		panic(fmt.Sprintf("contract: the role %q offers a review missing ReviewedAll", name))
	}
	if role.Tests != nil && (role.Tests.CommandRuns == nil || role.Tests.Settings == nil || role.Tests.OnChange == nil) {
		panic(fmt.Sprintf("contract: the role %q offers tests missing a function", name))
	}
	if role.Docs != nil && (role.Docs.Coverage == nil || role.Docs.UnreadDocs == nil) {
		panic(fmt.Sprintf("contract: the role %q offers docs missing a check", name))
	}
	if role.DocsSample != nil {
		role.DocsSample.whole(name)
		for n, other := range r.roles {
			if other.DocsSample != nil {
				panic(fmt.Sprintf("contract: the role %q offers the docs' sample, as %q does", name, n))
			}
		}
	}
	if role.Acts != nil {
		role.Acts.whole(name)
		for n, other := range r.roles {
			if other.Acts != nil {
				panic(fmt.Sprintf("contract: the role %q offers the acts on the backlog, as %q does", name, n))
			}
		}
	}
	r.roles[name] = role
}

// RecordOf is how the role name merges its sticky comment's record; nil
// when it offers none.
func (r *Registry) RecordOf(name string) *Record {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.roles[name].Record
}

// Step returns a role's built-in step, "pre" or "post"; false when the
// role has none.
func (r *Registry) Step(name, step string) (Step, bool) {
	r.mu.RLock()
	role, ok := r.roles[name]
	r.mu.RUnlock()
	if !ok {
		return nil, false
	}
	var s Step
	switch step {
	case "pre":
		s = role.Pre
	case "post":
		s = role.Post
	}
	return s, s != nil
}

// Code is what the role whose code the engine merges offers, and that
// role's name, one at most (Join); nil when none joined offers it.
func (r *Registry) Code() (*Code, string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, n := range r.names() {
		if c := r.roles[n].Code; c != nil {
			return c, n
		}
	}
	return nil, ""
}

// Names lists the roles joined, sorted.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.names()
}

func (r *Registry) names() []string {
	names := make([]string, 0, len(r.roles))
	for n := range r.roles {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

var builtins = NewRegistry()

// UseForTest makes r the registry Builtins and BuiltinCode read, until
// restore puts the shipped one back: an in-package test of the engine,
// the line or the sample runs on fixture roles, never the real ones
// (docs/spec/layout.md, Tests).
func UseForTest(r *Registry) (restore func()) {
	old := builtins
	builtins = r
	return func() { builtins = old }
}

// Join adds a compiled-in role to the shipped registry, from its init().
func Join(name string, role Role) { builtins.Join(name, role) }

// Builtins is the registry the compiled-in roles join.
func Builtins() *Registry { return builtins }

// BuiltinCode is what the compiled-in role whose code the engine merges
// offers; none joined is a programming error: the binary links the
// developer (cmd/workline/builtins.go), a test its role or a fixture.
func BuiltinCode() *Code {
	c, _ := builtins.Code()
	if c == nil {
		panic("contract: no compiled-in role offers the code the engine merges")
	}
	return c
}

// Diffs gives the files an open merge request changes, its diff from the
// merge base with its base branch, and whether they were read (#1256).
// nil reads none: each held issue then holds its Scope's prediction.
type Diffs func(forge.MergeRequest) ([]string, bool)

// Backstop says why issue's runs reached its backstop, what a person
// does about it; "" when they did not. Set by the engine's command to
// the line's reading (line.BackstopSaid), which keeps the record and the
// normals; nil, never checked.
var Backstop func(f forge.Forge, repo string, issue int) (string, error)

// ReviewedTip is the commit of tip, a pull request's head, a review must
// read: past the clean merges of the base, at baseTip, into it, the head
// they merged into, as the merge reads it (landing.ReviewedTip). Set by
// the engine's command; nil, tip itself.
var ReviewedTip func(repo, tip, baseTip string) string

// AskJudge puts question and material to the agent spec names, as
// judgeRole, in a run folder of its own: the auditor's panel asks it.
// Set by the engine's command to the engine's judge (judge.Ask); it
// must be set before the panel runs: nil panics.
var AskJudge func(spec string, judgeRole *role.Role, question, material string) (judgemark.Answer, error)

// The product owner asked on an issue's size reads the line's sizes
// through these three (ADR-0064): set by the engine's command to the
// line's readings, which keep the record and the normals. nil, the
// product owner reads none: its caller checks.

// BackstopAsked says whether the line blocked the issue whose comments
// are comments at its backstop (line.BackstopAsked). nil reads as not.
var BackstopAsked func(comments []string) bool

// IssueNormal is the normal of an issue like is, in fresh tokens, and
// whether it is the project's measure rather than the seed
// (line.IssueNormal). nil, no size is predicted at ready.
var IssueNormal func(b forge.Backlog, open []forge.Issue, is forge.Issue) (tokens int, measured bool)

// SpentSaid says what is is spent so far, its record read from
// comments, against its normal and its backstop (line.SpentSaid). nil,
// the spend is said not read.
var SpentSaid func(b forge.Backlog, open []forge.Issue, is forge.Issue, comments []string) string

// Tests is what the doctor asks of the role that runs the project's
// tests: the tester's.
type Tests struct {
	// CommandRuns runs the test command its settings set on rev, apart,
	// a minute at most watched: the command, and nil when it runs, else
	// the finding of why not; an error when the settings do not read.
	CommandRuns func(repo, rev string, settings map[string]any) (command string, f *verdict.Finding, err error)
	// Settings reads the role's settings, merged, for another role that
	// runs the tests through it (the developer's proof); an error when
	// they do not read, what was read kept.
	Settings func(settings map[string]any) (TestSettings, error)
	// OnChange runs the test command once on rev, the patches laid on it,
	// in a fresh tree, stopped past deadline when one is set; a finding
	// when it did not run whole. scope narrows it.
	OnChange func(repo, rev string, patches []intent.Intention, settings TestSettings, deadline time.Time, scope TestScope) (TestOutcome, *verdict.Finding)
}

// TestSettings is what another role reads of the settings of the role
// that runs the tests: its command, its suite's seconds, and the merged
// settings they were read from, which OnChange reads again.
type TestSettings struct {
	Command         string
	SuiteMaxSeconds int
	Merged          map[string]any
}

// TestScope narrows a run to the folders a change touches (#703): Command,
// holding `{packages}`, runs on the folders of Files that hold tests,
// as the curator's proof command does. No Command naming `{packages}`,
// or no such folder: the test command runs whole.
//
// Test and Runs: a flaky-n-of-n proof (ADR-0059, decision 4), the
// command run Runs times on the one tree, `{test}` in it the test's name;
// it stops at the first run not green or not passing Test.
type TestScope struct {
	Command string
	Files   []string
	Test    string
	Runs    int
}

// TestOutcome is one run of the project's test command: the tests it reported
// passed and red (failed, an error, or skipped), and why the command
// exited non-zero, "" when it exited 0; At, the commit its fresh tree
// checked out.
type TestOutcome struct {
	Passed []string
	Red    []string
	Exit   string
	At     string
	// Packages: the folders the scoped command ran on, `./`-prefixed;
	// none when the test command ran whole.
	Packages []string
	// Runs: the runs made, the last one's tests above; 1 but for a
	// Scope's Runs.
	Runs int
	// Missing: the tools its output says were missing, when not green
	// (#760).
	Missing []string
}

// Green says the run proves the change: tests reported, none red, the
// command exited 0.
func (o TestOutcome) Green() bool {
	return len(o.Passed) > 0 && len(o.Red) == 0 && o.Exit == ""
}

// Passes says whether the run's report holds test, and passed: its id
// whole, or its last part after a `.` or a `/` (`TestX` for
// `pkg/x.TestX`).
func (o TestOutcome) Passes(test string) (reported, passed bool) {
	is := func(id string) bool {
		return id == test || strings.HasSuffix(id, "."+test) || strings.HasSuffix(id, "/"+test)
	}
	if slices.ContainsFunc(o.Red, is) {
		return true, false
	}
	ok := slices.ContainsFunc(o.Passed, is)
	return ok, ok
}

// Tests is what the role that runs the project's tests offers, and that
// role's name, one at most (Join); nil when none joined offers it.
func (r *Registry) Tests() (*Tests, string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, n := range r.names() {
		if t := r.roles[n].Tests; t != nil {
			return t, n
		}
	}
	return nil, ""
}

// BuiltinTests is what the compiled-in role that runs the project's tests
// offers; none joined is a programming error: the binary links the
// tester (cmd/workline/builtins.go), a test its role or a fixture.
func BuiltinTests() *Tests {
	t, _ := builtins.Tests()
	if t == nil {
		panic("contract: no compiled-in role offers the project's tests")
	}
	return t
}

// offered is what the first role joined, by name, offers of one kind,
// and its name; nil when none does.
func offered[T any](r *Registry, of func(Role) *T) (*T, string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, n := range r.names() {
		if t := of(r.roles[n]); t != nil {
			return t, n
		}
	}
	return nil, ""
}

// Review is what the role that reviews a change offers, and its name; nil
// when none joined offers it.
func (r *Registry) Review() (*Review, string) {
	return offered(r, func(role Role) *Review { return role.Review })
}

// Docs is what the role that keeps the docs offers, and its name; nil
// when none joined offers it.
func (r *Registry) Docs() (*Docs, string) {
	return offered(r, func(role Role) *Docs { return role.Docs })
}

// BuiltinReview is what the compiled-in role that reviews a change
// offers; none joined is a programming error: the binary links the
// reviewer (cmd/workline/builtins.go), a test its role or a fixture.
func BuiltinReview() *Review {
	v, _ := builtins.Review()
	if v == nil {
		panic("contract: no compiled-in role offers the review of a change")
	}
	return v
}

// BuiltinDocs is what the compiled-in role that keeps the docs offers;
// none joined is a programming error, as for BuiltinReview.
func BuiltinDocs() *Docs {
	d, _ := builtins.Docs()
	if d == nil {
		panic("contract: no compiled-in role offers the docs")
	}
	return d
}

// DocsSample is what the weekly sample of the docs vouched for asks of the
// role that keeps the docs (ADR-0014, step 4): a doc's sources at the commit it was checked at, a quote looked for in them,
// a name looked for in the code, and its settings, as the role reads them.
type DocsSample struct {
	// Settings reads the role's settings, merged, as the sample reads them.
	Settings func(merged map[string]any) (docmark.SampleView, error)
	// SourcesAt reads a doc's sources at the commit each repository's
	// `checked` names, at most limit characters; SourceFileAt one of them.
	SourcesAt    func(repo string, d *docmark.Doc, limit int) (evidence []string, fits bool, err error)
	SourceFileAt func(repo string, d *docmark.Doc, p string) (content, commit string, ok bool)
	// QuoteIn says whether quote is in content, the file p, and in its code
	// rather than a comment, and at which line; InCodeAt whether name is
	// written in the code at rev.
	QuoteIn  func(p, content, quote string) (found, code bool, line int)
	InCodeAt func(repo, rev, name string) (bool, error)
}

// whole refuses a DocsSample missing a function.
func (d *DocsSample) whole(name string) {
	if d.Settings == nil || d.SourcesAt == nil ||
		d.SourceFileAt == nil || d.QuoteIn == nil || d.InCodeAt == nil {
		panic(fmt.Sprintf("contract: the role %q offers the docs' sample missing a function", name))
	}
}

// DocsSample is what the role keeping the docs offers the sample, and its
// name; nil when none joined offers it.
func (r *Registry) DocsSample() (*DocsSample, string) {
	return offered(r, func(role Role) *DocsSample { return role.DocsSample })
}

// BuiltinDocsSample is what the compiled-in role keeping the docs offers
// the sample; none joined is a programming error.
func BuiltinDocsSample() *DocsSample {
	d, _ := builtins.DocsSample()
	if d == nil {
		panic("contract: no compiled-in role offers the docs' sample")
	}
	return d
}
