package developer

// The bounds at apply (ADR-0054, step 2): post, with no agent, leaves out
// each patch reaching a gate's file, a file that steers agents, a frozen
// test or a path out of the repository, and the agent's labels and
// comments but an objection; roles/developer/docs/bounds.md says why. The
// issue's Scope is a hint, not a fence (ADR-0065, change 2): a file
// beyond it is applied and listed on the pull request.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/checks/steer"
	"github.com/JN0V/workline/internal/checks/testdef"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/role"
)

const boundsFile = "bounds.json"

// NoteMax is the most bytes of the one comment the developer posts on its
// own issue, its notes joined: a bound, as #694 asks, the note copied
// into its pull request's body and read by other roles.
const NoteMax = 4000

// cutAtLine is text within max bytes: whole, or cut at its last line
// that fits (a rune's start when no line does), a fence it opened closed.
func cutAtLine(text string, max int) (string, bool) {
	if len(text) <= max {
		return text, false
	}
	cut := strings.LastIndexByte(text[:max], '\n')
	if cut <= 0 {
		for cut = max; cut > 0 && !utf8.RuneStart(text[cut]); cut-- {
		}
	}
	return devmark.InertText(strings.TrimRight(text[:cut], "\n") + "\n…"), true
}

// noteOf is the body of the note bounded kept among the proposals after the
// claim: a comment on the issue, with no merge request nor objection.
func noteOf(kept []intent.Intention, issue int) string {
	for _, in := range kept {
		m, ok := in.Value.(map[string]any)
		if !ok || in.Kind != "comment" || m["merge-request"] != nil || fmt.Sprint(m["issue"]) != strconv.Itoa(issue) {
			continue
		}
		if body, ok := m["body"].(string); ok {
			return body
		}
	}
	return ""
}

// Bounds are what pre read of the issue and the forge for post to hold the
// patches to.
type Bounds struct {
	Issue int `json:"issue"`
	// Scope: the paths the issue's Scope names and the product owner's
	// sources for it.
	Scope []string `json:"scope"`
	// Estimate: the lines of code, tests apart, its Scope estimates, as
	// the product owner writes a size (worktext.Estimate); 0 for none.
	Estimate int `json:"estimate,omitempty"`
	// Kind: the issue's kind, as its labels say it; its commits' type.
	Kind string `json:"kind,omitempty"`
	// Scenarios: the names of the issue's Validation scenarios, the one
	// an objection names among them (#913).
	Scenarios []string `json:"scenarios,omitempty"`
	// Covers: each scenario's tests, as the tester's agent declared them
	// on its Draft's record: an objection naming a test is on the
	// scenario it covers (ADR-0065, change 4).
	Covers map[string][]string `json:"covers,omitempty"`
	// Frozen: each test the tester froze on an open Draft, by its issue;
	// a file two Drafts froze, the issue's own Draft's.
	Frozen map[string]int `json:"frozen,omitempty"`
	// Blobs: each frozen test's blob, as the tester's record names it.
	Blobs map[string]string `json:"blobs,omitempty"`
	// Unread: the issue's tester Drafts whose record could not be read,
	// their frozen tests unknown.
	Unread []int `json:"unread,omitempty"`
	// Draft is the tester's open Draft for the issue, 0 when none, and
	// Head its branch's commit, where an objection goes on a line.
	Draft int    `json:"draft,omitempty"`
	Head  string `json:"head,omitempty"`
	// RedUnproven: why the judge did not settle the Draft's red proof
	// (ADR-0065), as its record says; its pull request says it too.
	RedUnproven string `json:"red-unproven,omitempty"`
	// Unproven: the scenarios no test of the Draft proves, each with the
	// tester's reason, as its record says them: its pull request lists
	// them for the person who accepts it.
	Unproven []testmark.Unproven `json:"unproven,omitempty"`
	// Proof: the kind of proof the tester recorded in place of a Draft
	// (ADR-0059, decision 4), when it did.
	Proof *record.Proof `json:"proof,omitempty"`
	// TestPaths, TestHomes: the tester's test-paths and test-homes, the
	// project's one definition of a test file (ADR-0065): a new test file
	// whose code lives beside the Scope is not beyond it (ADR-0063, §9).
	// Unset, or its settings unread, the generic ones (testdef).
	TestPaths []string       `json:"test-paths,omitempty"`
	TestHomes []testdef.Home `json:"test-homes,omitempty"`
	// HomesIgnored: why the project's test-homes were ignored, the
	// generic ones read in their place; said on the bounds' verdict.
	HomesIgnored string `json:"homes-ignored,omitempty"`
	// Beside: the new test files an earlier step or round wrote beside
	// the Scope, as its record names them: on its branch now, still
	// beside it, whatever the commit the rules are read at holds (a
	// review round in CI runs on the pull request's head).
	Beside []string `json:"beside,omitempty"`
	// Notes are the issue's comments, oldest first, with who wrote them:
	// the task gives them (thread.go); pre's only, never written.
	Notes []forge.Note `json:"-"`
	// AuthorsUnknown: the forge read them without saying who is of the
	// project; none is then taken for a person's.
	AuthorsUnknown bool `json:"-"`
	// Own: workline's own account on the forge, whose records the task
	// leaves out; nil when the forge could not say.
	Own *forge.Own `json:"-"`
}

// readBounds reads, on the forge, what bounds the issue's patches.
func readBounds(f forge.Forge, bl forge.Backlog, repo string, is forge.Issue) (Bounds, error) {
	files := repoFiles(repo)
	// The Scope's paths and globs, nothing guessed from a name (ADR-0065,
	// change 2): a hint, a file beyond it listed on the pull request.
	b := Bounds{Issue: is.ID, Scope: inRepo(scopePaths(is.Body, files), files), Frozen: map[string]int{}, Blobs: map[string]string{},
		Estimate: worktext.Estimate(worktext.ByMeaning(is.Body)[worktext.Scope].Text)}
	for _, sc := range worktext.Scenarios(worktext.ByMeaning(is.Body)[worktext.Validation].Text) {
		b.Scenarios = append(b.Scenarios, sc.Name)
	}
	// The project's one definition, as every role reads it (ADR-0065).
	tests, err := role.TestDef(os.Getenv("WORKLINE_ROLES_DIR"), repo)
	b.TestPaths, b.TestHomes = tests.Paths, tests.Homes
	if errors.Is(err, testdef.ErrHomes) {
		b.HomesIgnored = err.Error()
	}
	notes, err := bl.Notes(forge.Target{Kind: "issue", ID: is.ID})
	b.AuthorsUnknown = errors.Is(err, forge.ErrAuthorsUnknown)
	if err != nil && !b.AuthorsUnknown {
		return b, err
	}
	b.Notes = notes
	if own, err := forge.OwnAccount(f); err == nil {
		b.Own = &own
	}
	comments := forge.Bodies(notes)
	if st, found, err := record.ReadState(comments, "product-owner"); found && err == nil {
		for _, s := range st.Sources {
			if s, ok := scopeEntry(s); ok && !slices.Contains(b.Scope, s) {
				b.Scope = append(b.Scope, s)
			}
		}
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		return b, err
	}
	for _, mr := range mrs {
		n := testmark.BranchIssue(mr.Branch)
		if n == 0 {
			continue
		}
		r, ok, err := testmark.ReadDraft(f, mr.ID)
		if err != nil {
			return b, err
		}
		if !ok {
			if n == is.ID {
				b.Unread = append(b.Unread, mr.ID)
			}
			continue
		}
		for file, blob := range r.Files {
			if r.Issue != is.ID && b.Frozen[file] == is.ID {
				continue // a file two Drafts share: the issue's own Draft's blob
			}
			b.Frozen[file], b.Blobs[file] = r.Issue, blob
		}
		if n == is.ID {
			b.Draft, b.RedUnproven, b.Covers, b.Unproven = mr.ID, r.RedUnproven, r.Covers, r.Unproven
			for _, ref := range []string{"refs/remotes/origin/" + mr.Branch, "refs/heads/" + mr.Branch} {
				if h, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", ref+"^{commit}"); err == nil && h != "" {
					b.Head = h
					break
				}
			}
		}
	}
	return b, nil
}

// ciFiles are the files and folders a CI runs from: GitHub's workflows and
// actions, GitLab's pipeline, workline's own settings and gates.
var ciFiles = []string{".workline", ".github/workflows", ".github/actions", ".gitlab-ci.yml", ".gitlab/ci"}

// gateFiles are the files a gate's checks run or read their config from,
// as .workline/config.yaml declares them: a word of a check's command
// that is a file of the repository, and its `config`. A config that
// cannot be read is an error: no gate's file is known then. At rev, a
// commit, they are read there, never in the checkout; "" reads the
// checkout.
func gateFiles(repo, rev string) ([]string, error) {
	var cfg struct {
		Gates map[string]struct {
			Checks []struct {
				Run    string   `yaml:"run"`
				Config []string `yaml:"config"`
			} `yaml:"checks"`
		} `yaml:"gates"`
	}
	data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml"))
	if rev != "" {
		data, err = readAt(repo, rev, ".workline/config.yaml")
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf(".workline/config.yaml: %w", err)
	}
	var out []string
	for _, g := range cfg.Gates {
		for _, c := range g.Checks {
			for _, f := range c.Config {
				if f, ok := repoPath(f); ok {
					out = append(out, f)
				}
			}
			for _, w := range strings.Fields(c.Run) {
				w = strings.Trim(w, `"'`)
				if kindAt(repo, rev, w) == "file" {
					if f, ok := repoPath(w); ok {
						out = append(out, f)
					}
				}
			}
		}
	}
	return out, nil
}

// repoPath is p cleaned, its slashes forward, when it names a file or a
// folder inside the repository other than its root.
func repoPath(p string) (string, bool) {
	p = path.Clean(strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"))
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p) || filepath.IsAbs(p) {
		return "", false
	}
	return p, true
}

// scopeEntry is a Scope's or a source's path, when it bounds less than
// the whole repository: "." or "./" would put every file in bounds.
func scopeEntry(p string) (string, bool) {
	return repoPath(p)
}

// inRepo is scope, each path a file of files names in its place: `parts.go`
// the one file of that name (worktext.InRepo); a folder, or a name several
// files have, left as written.
func inRepo(scope, files []string) []string {
	out := slices.Clone(scope)
	for i, p := range out {
		if f := worktext.InRepo(p, files); f != "" {
			out[i] = f
		}
	}
	return out
}

// under says whether p is one of roots or in one of them, or matches one
// that is a pattern, as the tester reads a Scope (worktext.Files, #801).
func under(p string, roots []string) bool {
	return slices.ContainsFunc(roots, func(r string) bool {
		r = path.Clean(r)
		if worktext.Pattern(r) && pathglob.Match(r, p) {
			return true
		}
		return r != "." && (p == r || strings.HasPrefix(p, r+"/"))
	})
}

// tests is the project's one definition of a test file (ADR-0065).
func (b Bounds) tests() testdef.Def { return testdef.From(b.TestPaths, b.TestHomes) }

// besideTest says whether p is a test (the project's definition,
// ADR-0065) in a scope file's folder or under a scope folder, new or not:
// `foo_test.go` beside `foo.go`. A test elsewhere is beside the Scope only
// when new (newTestBeside): an existing one, a fixture a frozen test may
// read, is beyond it. A folder's own folder is not its neighbourhood: a
// Scope `src` holds no test at the root.
func besideTest(p string, scope []string, isDir func(string) bool, tests testdef.Def) bool {
	if !tests.Test(p) {
		return false
	}
	d := path.Dir(p)
	return slices.ContainsFunc(scope, func(s string) bool { return d == path.Dir(s) && !isDir(s) || under(d, []string{s}) })
}

// checker says, for a file a patch touches, the rule that refuses it, ""
// when it may be touched.
type checker struct {
	b     Bounds
	at    string // the commit the rules are read at; "" the checkout
	gates []string
	repo  string
	// steer says whether a path never merges alone: CODEOWNERS's list,
	// else the files that steer agents (internal/checks/steer).
	steer func(string) bool
	// catchAll names the CODEOWNERS rule that gives every file an owner,
	// "" when none does (steer.Codeowners.CatchAll): kept on each
	// steering-file refusal, said once on their list (catchAll).
	catchAll string
	// unread is why the gates or the steering files could not be read:
	// every file is refused then, rather than one let past.
	unread error
}

func newChecker(repo string, b Bounds) checker { return newCheckerAt(repo, b, "") }

// Guarded says, for a file, the rule that keeps a change to it from
// being trusted to its own run — "gate-file" (CI, workline's config, a
// gate's script or config), "steering-file" (what CODEOWNERS lists, an
// agent file), or
// "bounds-unread" when those could not be read —, the rules read at the
// commit at; "" for any other file.
func Guarded(repo, at string) func(string) string {
	c := newCheckerAt(repo, Bounds{}, at)
	return func(p string) string {
		switch r := c.rule(p); r {
		case "gate-file", "steering-file", "bounds-unread":
			return r
		}
		return ""
	}
}

// newCheckerAt reads the rules at the commit at: the gates, the files
// that never merge alone, a Scope's folders; "" reads them in the
// checkout, the steering files at HEAD.
func newCheckerAt(repo string, b Bounds, at string) checker {
	c := checker{b: b, repo: repo, at: at, steer: func(string) bool { return false }}
	c.gates, c.unread = gateFiles(repo, at)
	tip := at
	if tip == "" {
		tip = "HEAD"
	}
	if s, co, err := steer.FilesOf(repo, tip); err != nil {
		c.unread = errors.Join(c.unread, fmt.Errorf("the files that steer agents: %w", err))
	} else {
		c.steer = func(p string) bool { return s(p) != "" }
		if co != nil {
			c.catchAll = co.CatchAll()
		}
	}
	return c
}

// refusal is the refusal of a file by its rule, with what explains it:
// why the bounds could not be read, the catch-all rule holding a
// steering file.
func (c checker) refusal(file, rule string) devmark.Refusal {
	r := devmark.Refusal{File: file, Rule: rule}
	switch rule {
	case "bounds-unread":
		r.Detail = c.unread.Error()
	case "steering-file":
		r.Detail = c.catchAll
	}
	return r
}

func (c checker) rule(p string) string {
	p = path.Clean(filepath.ToSlash(p))
	switch {
	case p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p):
		return "outside-repo"
	case under(p, ciFiles) || under(p, c.gates):
		return "gate-file"
	case c.unread != nil:
		return "bounds-unread"
	case c.steer(p) || steer.Agent(p):
		return "steering-file"
	case c.b.Frozen[p] > 0:
		return "acceptance-test-edit"
	}
	return ""
}

// beyond says whether p, a file the rules let in, lies beyond the issue's
// Scope (ADR-0065, change 2): not in it, nor a test beside it. Applied
// all the same, and listed on the pull request for the reviewer's
// `intent` lens to judge.
func (c checker) beyond(p string) bool {
	p = path.Clean(filepath.ToSlash(p))
	return !under(p, c.b.Scope) && !besideTest(p, c.b.Scope, c.isDir, c.b.tests()) && !c.newTestBeside(p)
}

// patchFiles are the files kept patches touch, each once, sorted, those
// keep says.
func patchFiles(patches []intent.Intention, keep func(string) bool) []string {
	var out []string
	for _, p := range patches {
		files, _ := touched(p.Value)
		for _, f := range files {
			f = path.Clean(filepath.ToSlash(f))
			if keep(f) && !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	slices.Sort(out)
	return out
}

// besideKept are the new test files patches wrote beside the Scope, not
// in it nor beside it before (ADR-0063, §9): said on the pull request,
// folded into the Scope after.
func besideKept(repo string, b Bounds, patches []intent.Intention) []string {
	c := newChecker(repo, b)
	return patchFiles(patches, func(f string) bool {
		return c.rule(f) == "" && !under(f, b.Scope) && !besideTest(f, b.Scope, c.isDir, b.tests()) && c.newTestBeside(f)
	})
}

// beyondKept are the files patches wrote beyond the Scope (ADR-0065,
// change 2), each with its agent's one-line reason, or none given.
func beyondKept(repo string, b Bounds, patches []intent.Intention, why map[string]string) []devmark.Beyond {
	c := newChecker(repo, b)
	var out []devmark.Beyond
	for _, f := range patchFiles(patches, func(f string) bool { return c.rule(f) == "" && c.beyond(f) }) {
		out = append(out, devmark.Beyond{File: f, Why: why[f]})
	}
	return out
}

// BeyondHeading heads the list of files beyond the Scope, on the pull
// request and in a round's commit: the reviewer's `intent` lens reads
// it there.
var BeyondHeading = "Beyond the " + worktext.Name(worktext.Scope)

// unionBeyond is a with each file of b it lacks, a later reason kept
// where the earlier gave none.
func unionBeyond(a, b []devmark.Beyond) []devmark.Beyond {
	out := slices.Clone(a)
	for _, x := range b {
		i := slices.IndexFunc(out, func(y devmark.Beyond) bool { return y.File == x.File })
		switch {
		case i < 0:
			out = append(out, x)
		case out[i].Why == "":
			out[i].Why = x.Why
		}
	}
	return out
}

// newTestBeside says whether p is a new test file beside the Scope
// (ADR-0063, §9): a test by the project's definition (ADR-0065), not in
// the commit the rules are read at, and its code's folder (Def.Home) a
// Scope path's folder, in one, or holding one. A test the definition
// misses is beyond the Scope, listed. One named like a class of the main
// code is the reviewer's to judge.
func (c checker) newTestBeside(p string) bool {
	tests := c.b.tests()
	if !tests.Test(p) || kindAt(c.repo, c.at, p) != "" && !slices.Contains(c.b.Beside, p) {
		return false
	}
	return testBeside(tests.Home(p), c.b.Scope, c.isDir)
}

// testBeside says whether a test file's home, its code's folder
// (Def.Home), is a Scope path's folder, is in one, or holds one. The root
// is a home only to a Scope file at the root: a Scope `src/x.c` lets in
// no test of a `test/` at the root.
func testBeside(home string, scope []string, isDir func(string) bool) bool {
	for _, s := range scope {
		s = path.Clean(s)
		if worktext.Pattern(s) {
			continue
		}
		dir := s
		if !isDir(s) {
			dir = path.Dir(s)
		}
		switch {
		case dir == home:
			return true
		case home != "." && strings.HasPrefix(dir, home+"/"):
			return true // Storage/test/… beside Storage/include/…
		case dir != "." && strings.HasPrefix(home, dir+"/"):
			return true
		}
	}
	return false
}

// isDir says whether a Scope's path is a folder: one in the repository,
// or, not there yet, a name with no extension.
func (c checker) isDir(p string) bool {
	if k := kindAt(c.repo, c.at, p); k != "" {
		return k == "dir"
	}
	return path.Ext(p) == ""
}

// kindAt says what p is at rev, a commit, or in the checkout when rev is
// "": "file", "dir", or "" when it is not there.
func kindAt(repo, rev, p string) string {
	if rev == "" {
		st, err := os.Stat(filepath.Join(repo, filepath.FromSlash(p)))
		switch {
		case err != nil:
			return ""
		case st.IsDir():
			return "dir"
		}
		return "file"
	}
	switch t, _ := gitcmd.Trimmed(repo, "cat-file", "-t", rev+":"+path.Clean(filepath.ToSlash(p))); t {
	case "tree":
		return "dir"
	case "blob":
		return "file"
	}
	return ""
}

// readAt reads p at rev, os.ErrNotExist when it is not there.
func readAt(repo, rev, p string) ([]byte, error) {
	if kindAt(repo, rev, p) != "file" {
		return nil, os.ErrNotExist
	}
	return exec.Command("git", "-C", repo, "show", rev+":"+p).Output()
}

// catchAll says, once for a list of refusals, the catch-all CODEOWNERS
// rule that refused its steering files, and what a person can do; ""
// when none did. Each file keeps its short reason (why).
func catchAll(refused []devmark.Refusal) string {
	for _, r := range refused {
		if r.Rule == "steering-file" && r.Detail != "" {
			return "the catch-all rule, " + r.Detail + ", gives every file an owner: no file is the developer's, whatever the scope; a person makes the change, or narrows that rule to the files that define oversight and authority, then runs it again"
		}
	}
	return ""
}

// reasons are the refusals' reasons, in order, for a list with no place
// above it: the catch-all rule said once, on the first steering file
// it refused, the short reason on the others.
func reasons(refused []devmark.Refusal) []string {
	out := make([]string, len(refused))
	all := catchAll(refused)
	for i, r := range refused {
		out[i] = why(r)
		if all != "" && r.Rule == "steering-file" {
			out[i], all = all, ""
		}
	}
	return out
}

// why is what a refusal says to a person.
func why(r devmark.Refusal) string {
	switch r.Rule {
	case "patch-unread":
		return "a patch naming no file, or a diff header whose files cannot be told apart: nothing the bounds can hold, so refused rather than let past"
	case "bounds-unread":
		return "the engine could not read what bounds the developer (" + r.Detail + "): every patch refused rather than one let past; a person fixes it and runs it again"
	case "gate-file":
		return "a gate's definition or the CI's: only a person changes it; a person must do it"
	case "steering-file":
		return "a file that steers agents, or one CODEOWNERS lists: never the developer's, whatever the scope; a person must do it"
	case "symlink-out":
		return "a link leading out of the worktree: nothing outside the repository is the developer's, so refused and reverted"
	case "not-text":
		return "not a text file (a link, a binary, a submodule): the developer writes text files, so refused and reverted; a person must do it"
	case conflictRule:
		return "a file neither in conflict nor changed by the base: a round merging the base in settles its conflicts and fixes only what the base brought"
	case "acceptance-test-edit":
		return "an acceptance test the tester froze: read-only to the developer, which objects to it on its line instead; the tester keeps or rewrites it"
	}
	return "a path out of the repository: nothing outside it is the developer's"
}

// objection is the agent's word against a frozen test, as it proposes it.
type objection struct {
	Test     string `yaml:"test" json:"test"`
	Line     int    `yaml:"line" json:"line"`
	Scenario string `yaml:"scenario" json:"scenario"`
	Kind     string `yaml:"kind" json:"kind"`
	Why      string `yaml:"why" json:"why"`
}

// readObjection reads a comment's `objection` field, if it has one.
func readObjection(v any) (objection, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return objection{}, false
	}
	raw, ok := m["objection"]
	if !ok {
		return objection{}, false
	}
	data, _ := json.Marshal(raw)
	var o objection
	if json.Unmarshal(data, &o) != nil {
		return objection{}, true
	}
	return o, true
}

// key is the objection's on its line, one per test and line (#899): one
// still open there is not posted again; another line of the same test
// opens its own comment.
func (o objection) key() string { return fmt.Sprintf("objection-%s:%d", o.Test, o.Line) }

// body is the objection's first comment on the test's line, in the form
// the tester reads (roles/tester/README.md, frozen tests and objections).
func (o objection) body() string {
	body := testmark.ObjectionWord + "\n- test: " + o.Test
	for _, f := range []struct{ label, v string }{{"scenario", o.Scenario}, {"kind", o.Kind}, {"why", o.Why}} {
		if v := strings.TrimSpace(f.v); v != "" {
			body += "\n- " + f.label + ": " + v
		}
	}
	return body
}

// scenarioOf is the issue's scenario an objection names: the one its name
// spells, letters and digits alike; else the one the tester declared the
// named test covers (`CartTest.addsItem`), whatever the test's name
// (ADR-0065, change 4). "" when none, or two, and the objection keeps the
// name its agent wrote; the name as it is when the issue's are unknown.
// No guess from a test's name.
func scenarioOf(name string, scenarios []string, covers map[string][]string) string {
	if len(scenarios) == 0 {
		return name
	}
	var found []string
	for _, sc := range scenarios {
		if c := compact(sc); c != "" && compact(name) == c {
			found = append(found, sc)
		}
	}
	switch len(found) {
	case 1:
		return found[0]
	case 0:
		if sc := testmark.CoveredBy(covers, name); slices.Contains(scenarios, sc) {
			return sc
		}
	}
	return ""
}

// compact is a name's letters and digits, lower case, as the tester
// matches an objection's scenario to the issue's.
func compact(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bounded holds the agent's proposals to the bounds: the claim pre made,
// the patches within them, the objections on the tester's Draft; the rest
// refused, each said.
func bounded(repo string, b Bounds, claim, proposed []intent.Intention) (kept []intent.Intention, refused []devmark.Refusal, said []string) {
	c := newChecker(repo, b)
	var objections []forge.LineComment
	var notes []string // its notes on its own issue, joined in its one comment
	isClaim := func(i intent.Intention) bool {
		return slices.ContainsFunc(claim, func(f intent.Intention) bool { return f.Kind == i.Kind && same(f.Value, i.Value) })
	}
	for _, i := range proposed {
		switch {
		case isClaim(i):
		case i.Kind == "patch":
			var bad []devmark.Refusal
			files, read := touched(i.Value)
			if !read || len(files) == 0 { // a patch the bounds cannot hold
				ref := devmark.Refusal{File: "(a patch)", Rule: "patch-unread"}
				if c.unread != nil {
					ref = c.refusal(ref.File, "bounds-unread")
				}
				bad = append(bad, ref)
			}
			shown := false // the patch's diff, once, on its first file a person's
			for _, f := range files {
				if r := c.rule(f); r != "" {
					ref := c.refusal(path.Clean(filepath.ToSlash(f)), r)
					if personsFile(r) && !shown {
						ref.Diff, shown = patchText(i.Value), true
					}
					bad = append(bad, ref)
				}
			}
			if len(bad) == 0 {
				kept = append(kept, i)
			}
			refused = append(refused, bad...)
		case i.Kind == "comment":
			o, ok := readObjection(i.Value)
			switch {
			case !ok:
				said = append(said, "a comment: the developer's one comment is an objection to a frozen test; the claim's is the engine's"+objectionHint(b))
			case b.Draft == 0 || b.Frozen[o.Test] != b.Issue:
				said = append(said, fmt.Sprintf("an objection to `%s`: not a test the tester froze for #%d on an open Draft", o.Test, b.Issue))
			case b.Head == "":
				said = append(said, fmt.Sprintf("an objection to `%s`: the commit of the tester's Draft !%d could not be read, so no line to put it on", o.Test, b.Draft))
			default:
				// Posted as its agent wrote it: the tester reads an
				// objection free-form, never refuses one for its form
				// (#2758). A scenario the issue spells is written as the
				// issue does; a comment sits on a line, the first if none.
				if sc := scenarioOf(o.Scenario, b.Scenarios, b.Covers); sc != "" {
					o.Scenario = sc
				}
				o.Line = max(o.Line, 1)
				objections = append(objections, forge.LineComment{Path: o.Test, Line: o.Line, Key: o.key(), Body: o.body()})
			}
		case i.Kind == "note":
			on, body := proposedNote(i.Value, b.Issue)
			switch {
			case on != strconv.Itoa(b.Issue):
				said = append(said, fmt.Sprintf("a note on #%s: the developer's one note is on its own issue, #%d (not-the-developers)", on, b.Issue)+objectionHint(b))
			case strings.TrimSpace(body) == "":
				said = append(said, "a note with no body: nothing to post")
			default:
				notes = append(notes, strings.TrimSpace(body))
			}
		default:
			said = append(said, fmt.Sprintf("a %s: the developer never labels, accepts, merges, closes nor moves an issue", i.Kind))
		}
	}
	kept = append(slices.Clone(claim), kept...)
	if len(notes) > 0 {
		// posted as the developer: it forges no heading and pings no one
		body, cut := cutAtLine(devmark.InertText(strings.Join(notes, "\n\n")), NoteMax)
		if cut {
			said = append(said, fmt.Sprintf("a note on #%d: cut at a line, to its limit of %d bytes", b.Issue, NoteMax))
		}
		kept = append(kept, intent.Intention{Kind: "comment", Value: map[string]any{"issue": b.Issue, "sticky": "note", "body": body}})
	}
	if len(objections) > 0 {
		kept = append(kept, intent.Intention{Kind: "comment", Value: map[string]any{
			"merge-request": b.Draft, "sticky": "objection",
			"body": fmt.Sprintf("**The developer** objects to the tester's tests of #%d, on their lines: the tester keeps or rewrites each.\n\n%s\n%s\n%s",
				b.Issue, forge.ReviewHere, forge.Unplaced(objections, "the engine that applied this run posts no comment on a line").Section(), forge.ReviewEnd),
			"review": map[string]any{"head": b.Head, "body": "", "comments": objections}}})
	}
	return kept, refused, said
}

// proposedNote reads a note's issue and body: a map {issue, body}, its
// body given as text too, or plain text, as the intentions' schema shows
// a note (#902). A note naming no issue is on the developer's own.
func proposedNote(v any, own int) (issue, body string) {
	if text, ok := v.(string); ok {
		return strconv.Itoa(own), text
	}
	m, _ := v.(map[string]any)
	body, _ = m["body"].(string)
	if body == "" {
		body, _ = m["text"].(string)
	}
	if n, ok := m["issue"]; ok && n != nil {
		return fmt.Sprint(n), body
	}
	return strconv.Itoa(own), body
}

// touched lists the files a patch touches, as git apply reads it: its
// `file`, or each file git's own count names, the diff read both ways so
// that the file a rename or a copy starts from is named too: git names
// only where it goes, and a frozen test must not leave by a rename. read
// is false when git reads no file in it: the patch is refused then.
func touched(v any) (files []string, read bool) {
	diff, isDiff := v.(string)
	if !isDiff {
		return intent.PatchFiles(v), true
	}
	diff = intent.NormalizeDiff(diff) // read as the applier applies it
	for _, way := range [][]string{nil, {"-R"}} {
		named, err := numstat(diff, way...)
		if err != nil {
			return nil, false
		}
		files = append(files, named...)
	}
	for i, f := range files {
		files[i] = path.Clean(f)
	}
	slices.Sort(files)
	files = slices.Compact(files)
	return files, len(files) > 0
}

// numstat is the files git apply's count names in diff (numstats), a
// rename's both names.
func numstat(diff string, args ...string) ([]string, error) {
	stats, err := numstats(diff, args...)
	var files []string
	for _, s := range stats {
		if s.from != "" {
			files = append(files, s.from)
		}
		files = append(files, s.file)
	}
	return files, err
}

// stat is a file git apply's count names: where it goes, where a rename
// comes from, and the lines added and removed in it, none for a binary.
type stat struct {
	file, from string
	lines      int
}

// numstats is git apply's count of diff, each file whole (-z), as the
// applier reads it (--recount --unidiff-zero). It runs outside any
// repository: in one's folder, git puts the folder before each path.
func numstats(diff string, args ...string) ([]stat, error) {
	out, err := gitcmd.Cmd{
		Args:  append(append([]string{"apply"}, args...), "--recount", "--unidiff-zero", "--numstat", "-z", "-"),
		Env:   []string{"GIT_DIR=" + os.DevNull},
		Stdin: strings.NewReader(diff),
	}.Output()
	if err != nil {
		return nil, err
	}
	var stats []stat
	recs := strings.Split(out, "\x00")
	for i := 0; i < len(recs); i++ {
		f := strings.SplitN(recs[i], "\t", 3)
		if len(f) != 3 {
			continue
		}
		added, _ := strconv.Atoi(f[0]) // "-" for a binary: none
		removed, _ := strconv.Atoi(f[1])
		switch {
		case f[2] != "":
			stats = append(stats, stat{file: f[2], lines: added + removed})
		case i+2 < len(recs): // a rename as git diff writes it: both names after
			stats = append(stats, stat{from: recs[i+1], file: recs[i+2], lines: added + removed})
			i += 2
		}
	}
	return stats, nil
}

// same says whether two proposals' values are the same, as YAML reads them.
func same(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// objectionHint tells, when the tester froze tests for the issue, that a test
// that cannot pass is objected to in the objections file, not in a text: a
// note or a comment reaches no tester.
func objectionHint(b Bounds) string {
	for _, n := range b.Frozen {
		if n == b.Issue {
			return ". If it says an acceptance test cannot pass, an objection was due: write it in `" + ObjectionsFile +
				"` (test, line, scenario, kind `contradicts` when the test goes against a documented rule), so that the tester keeps or rewrites the test; a text reaches no tester"
		}
	}
	return ""
}

// personsFile says a rule refuses a file only a person changes: a gate's
// or the CI's, one that steers agents.
func personsFile(rule string) bool { return rule == "gate-file" || rule == "steering-file" }

// patchText is a patch as its agent wrote it: its diff, or its file's
// whole content.
func patchText(v any) string {
	if diff, ok := v.(string); ok {
		return diff
	}
	m, _ := v.(map[string]any)
	content, _ := m["content"].(string)
	return fmt.Sprintf("%v, its whole content:\n%s", m["file"], content)
}

// Its refused changes posted, at most suggestMax bytes each and
// suggestShown of them: a person reads them, the rest stay in the run's
// folder.
const (
	suggestMax   = 3000
	suggestShown = 3
)

// suggested is the new comment on issue handing a person each change
// refused as theirs, as its agent wrote it (A4 of the developer's rules
// audit): in backticks longer than any run in it, cut at a line, never
// applied. Copyable: no forge acts on an @ or a keyword in a fenced
// block; only `<!--`, workline's own marker, shows as `<!- -`, said.
// None when none was refused, or each was posted before: posted, the
// digests its record keeps, returned with those this comment shows.
func suggested(issue int, refused []devmark.Refusal, posted []string) ([]intent.Intention, []string) {
	var b strings.Builder
	posted = slices.Clone(posted)
	n := 0
	for _, r := range refused {
		key := devmark.Digest(r.File + "\n" + r.Diff)
		if r.Diff == "" || slices.Contains(posted, key) {
			continue
		}
		if n++; n > suggestShown {
			continue
		}
		posted = append(posted, key)
		text, cut := strings.TrimRight(r.Diff, "\n"), ""
		if len(text) > suggestMax {
			at := strings.LastIndexByte(text[:suggestMax], '\n')
			if at <= 0 {
				at = suggestMax
			}
			text, cut = strings.ToValidUTF8(text[:at], ""), "\n… (cut: whole in the run's folder)"
		}
		said := ""
		if strings.Contains(text, "<!--") {
			said = " each `<!--` in it is shown as `<!- -`, so that workline never reads it as its own record."
			text = strings.ReplaceAll(text, "<!--", "<!- -")
		}
		text += cut
		// Backticks, as every inert text reads a fence (record.Fenced):
		// a `/` line in it is left as written, never escaped.
		fence := "```"
		for strings.Contains(text, fence) {
			fence += "`"
		}
		fmt.Fprintf(&b, "\n`%s` (%s):%s\n\n%sdiff\n%s\n%s\n", r.File, r.Rule, said, fence, text, fence)
	}
	if n == 0 {
		return nil, posted
	}
	head := fmt.Sprintf("**The developer**: its change for #%d needed %d file%s only a person changes. Refused at apply, never applied by the line: each as its agent wrote it, for a person to apply or drop.\n", issue, n, devmark.Plural(n))
	if n > suggestShown {
		head += fmt.Sprintf("\nThe first %d shown; the rest in the run's folder.\n", suggestShown)
	}
	// {body, issue} alone: a new comment, one the forge mails (#2352).
	return []intent.Intention{{Kind: "comment", Value: map[string]any{"issue": issue, "body": head + b.String()}}}, posted
}
