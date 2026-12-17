// Package documentalist holds the deterministic part of the documentalist
// role (roles/documentalist): which docs became suspect because a source
// changed, which are only pending because the cascade is cut, the hygiene
// checks (budgets, duplicates, links, identifiers gone from the code), and the
// judge of the patches the agent proposes for suspect docs.
package documentalist

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/gitrange"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/jsonfile"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/release"
	"github.com/JN0V/workline/internal/base/tools"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/docmark"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/worktree"
	"go.yaml.in/yaml/v3"
)

// The role joins the engine by name (internal/runner/contract).
func init() {
	contract.Join("documentalist", contract.Role{Pre: Pre, Post: Post,
		Docs: &contract.Docs{Coverage: Coverage, UnreadDocs: UnreadDocs},
		DocsSample: &contract.DocsSample{Settings: sampleView,
			SourcesAt: SourcesAt, SourceFileAt: SourceFileAt, QuoteIn: QuoteIn, InCodeAt: InCodeAt},
	})
}

// Settings are the role's settings, as merged by the engine.
type Settings struct {
	Docs        []string `json:"docs"`
	Propagation []struct {
		From string `json:"from"`
		To   string `json:"to"`
		When string `json:"when"`
	} `json:"propagation"`
	Budgets    Budgets    `json:"budgets"`
	Duplicates Duplicates `json:"duplicates"`
	Freshness  Freshness  `json:"freshness"`
	Reader     Reader     `json:"reader"`
	// MaxOpenMergeRequests stops gardening while this many of the role's
	// merge requests wait for review (ADR-0006).
	MaxOpenMergeRequests int `json:"max-open-merge-requests"`
	Truth                struct {
		Doc []string `json:"doc"` // docs the code follows: never rewritten to match it
	} `json:"truth"`
	AIMaxCalls int               `json:"ai-max-calls"`
	Derive     map[string]string `json:"derive"` // name -> command giving a derived block
	// Documented: the code the project wants described; a file of it no
	// doc names in its sources is reported.
	Documented []string `json:"documented"`
	// JudgeInParts judges a doc whose sources do not fit a task in parts,
	// instead of leaving it to a person (ADR-0009), in as many parts as it
	// needs; PartsMaxPerRun paces the parts asked in one run.
	JudgeInParts   bool `json:"judge-in-parts"`
	PartsMaxPerRun int  `json:"parts-max-per-run"`
	// PartsMoveChecked moves the `checked` of a doc judged in parts when
	// they found nothing wrong and every line stating something is
	// supported (#482); off, such a doc waits for a person.
	PartsMoveChecked bool `json:"parts-move-checked"`
	// For measuring whole against parts on the same doc (tests/evaluation):
	// PartsAlways judges in parts even a doc that fits whole, PartChars
	// caps the sources' share of a part, so that small sources still split.
	PartsAlways bool `json:"parts-always"`
	PartChars   int  `json:"part-chars"`
	// History and Decisions: the project's globs of history docs and of
	// decision records, added to the names the usual tools give them
	// (records.go).
	History   []string `json:"history"`
	Decisions []string `json:"decisions"`
	// Language: the docs' language, whose glue and fact words the removal
	// rule reads ("en", "fr"); "" reads each doc's own (words.go).
	Language string `json:"language"`
	// Versions: how the project writes a version, when not in three parts
	// (a regexp), and the files saying its version (values.go).
	Versions struct {
		Pattern string   `json:"pattern"`
		Files   []string `json:"files"`
	} `json:"versions"`
	// WholeChars is the characters a doc's sources may take to be judged
	// whole; past it, the doc is judged in parts, or by a person when the
	// project turned parts off.
	WholeChars int `json:"whole-chars"`
	// Sample: who reads the weekly sample of the docs vouched for
	// (ADR-0014, step 4; workline sample).
	Sample docmark.SampleSettings `json:"sample"`
	// Examples: the command checking the code examples a fix writes, run
	// on a checkout with the fixed docs in it (examples.go); unset, they
	// are said unverified.
	Examples struct {
		Check string `json:"check"`
	} `json:"examples"`
}

// splitSource turns "api:docs/x.md#part" into ("api", "docs/x.md", "part").
func splitSource(s string) (repo, path, anchor string) {
	s, anchor, _ = strings.Cut(s, "#")
	if r, p, ok := strings.Cut(s, ":"); ok && !strings.Contains(r, "/") {
		return r, p, anchor
	}
	return "", s, anchor
}

// body drops a doc's header: recording who checked a doc is not a change of
// what it says.
func body(content string) string {
	_, n := docmark.Header(content)
	if n == 0 {
		return content
	}
	return strings.Join(strings.Split(content, "\n")[n:], "\n")
}

// Section returns the text under the heading whose slug is anchor, up to the
// next heading of the same or a higher level. An empty anchor means the body.
func Section(content, anchor string) (string, bool) {
	text := body(content)
	if anchor == "" {
		return strings.TrimSpace(text), true
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		level := len(l) - len(strings.TrimLeft(l, "#"))
		if level == 0 || level > 6 || slug(strings.TrimSpace(l[level:])) != anchor {
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if lv := len(lines[j]) - len(strings.TrimLeft(lines[j], "#")); lv > 0 && lv <= level && strings.HasPrefix(lines[j][lv:], " ") {
				end = j
				break
			}
		}
		return strings.TrimSpace(strings.Join(lines[i:end], "\n")), true
	}
	return "", false
}

// slug is the anchor a heading gets on GitHub, by github-slugger's rule:
// lowercased, every character dropped but letters, marks, digits, letter
// numbers, connectors such as `_`, and `-`; each space made a hyphen. The en
// and em dash are punctuation: dropped. GitHub slugs the text it shows: a
// link gives its words, not its target. The capital dotted I lowers to i and a
// dot, as JavaScript and Ruby lower it.
func slug(heading string) string {
	heading = strings.ReplaceAll(inlineLink.ReplaceAllString(heading, ""), "İ", "i̇")
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-', unicode.In(r, unicode.L, unicode.M, unicode.Nd, unicode.Nl, unicode.Pc, unicode.Other_Alphabetic):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// changed says what changed in a source since checked, as text for a person;
// empty means nothing that matters. dir is the repository holding the source,
// rev the revision to compare with (HEAD, or a branch for another repository).
func changed(dir, checked, rev, path, anchor string, names map[string]bool) (string, error) {
	if isPart(path, anchor) {
		return partChanged(dir, checked, rev, path, anchor, names)
	}
	if !strings.HasSuffix(path, ".md") {
		out, err := gitcmd.Trimmed(dir, "log", "--format=%H %h %s", checked+".."+rev, "--", path)
		if err != nil || out == "" {
			return out, err
		}
		var kept []string
		for _, l := range strings.Split(out, "\n") {
			full, rest, _ := strings.Cut(l, " ")
			if !headersOnly(dir, full, path) && touchesNames(dir, full, path, names) {
				kept = append(kept, rest)
			}
		}
		return strings.Join(kept, "\n"), nil
	}
	// A doc renamed or written since `checked`, or its section added since:
	// the doc is suspect, judged against it as it is now. Never an error,
	// which would hold the whole run, every other doc with it.
	before, err := gitcmd.Trimmed(dir, "show", checked+":"+path)
	if err != nil {
		if _, e := gitcmd.Trimmed(dir, "rev-parse", "--verify", "-q", checked+"^{commit}"); e != nil {
			return "", err
		}
		before = ""
	}
	after, err := gitcmd.Trimmed(dir, "show", rev+":"+path)
	if err != nil {
		return "", fmt.Errorf("%s no longer exists", path)
	}
	old, okOld := Section(before, anchor)
	now, okNow := Section(after, anchor)
	if !okNow {
		return "section #" + anchor + " is gone", nil
	}
	if okOld && old == now {
		return "", nil
	}
	out, err := gitcmd.Trimmed(dir, "log", "--format=%h %s", checked+".."+rev, "--", path)
	if err == nil && out == "" {
		out = fmt.Sprintf("(section #%s of %s was not there at %s)", anchor, path, checked)
	}
	return out, err
}

// onMain returns the commit to compare a doc's sources with: the one its
// `checked` names, when rev holds it; else the commit of rev that brought
// that name into the doc — the squash or the rebased commit of the merge
// request where the doc was judged. ok is false when rev has neither.
func onMain(repo, rev, doc, checked string) (string, bool) {
	a := anchorFor(repo, rev, doc, checked)
	return a.commit, a.ok
}

// anchorFor is onMain's answer, saying also when the clone is too shallow to
// give one: the commit that brought the name in is at the clone's edge,
// where every file looks added because its parents were not fetched.
func anchorFor(repo, rev, doc, checked string) anchored {
	key := strings.Join([]string{repo, rev, doc, checked}, "\x00")
	if a, ok := onMainSeen[key]; ok {
		return a
	}
	a := anchored{commit: checked, ok: true}
	if _, err := gitcmd.Trimmed(repo, "merge-base", "--is-ancestor", checked, rev); err != nil {
		out, err := gitcmd.Trimmed(repo, "log", "--reverse", "--format=%H", "-S"+checked, rev, "--", doc)
		first, _, _ := strings.Cut(out, "\n")
		a = anchored{commit: first, ok: err == nil && first != ""}
		if a.ok {
			if edge, err := shallowEdge(repo); err != nil {
				a = anchored{err: err}
			} else if edge[first] {
				a = anchored{cut: true}
			}
		}
	}
	onMainSeen[key] = a
	return a
}

// anchored is what onMain found, kept for the doc's other sources. cut: the
// clone is too shallow to tell; err: whether it is could not be read.
type anchored struct {
	commit  string
	ok, cut bool
	err     error
}

var onMainSeen = map[string]anchored{}

// shallowEdge is the commits at a shallow clone's edge, whose parents were
// not fetched; none in a whole clone.
func shallowEdge(repo string) (map[string]bool, error) {
	if e, ok := shallowSeen[repo]; ok {
		return e, nil
	}
	p, err := gitcmd.Trimmed(repo, "rev-parse", "--git-path", "shallow")
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(repo, p)
	}
	e := map[string]bool{}
	data, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, c := range strings.Fields(string(data)) {
		e[c] = true
	}
	shallowSeen[repo] = e
	return e, nil
}

var shallowSeen = map[string]map[string]bool{}

// headersOnly says whether a commit changed, under path, only the headers of
// docs: recording who checked a doc changes nothing it says, and would
// otherwise make the docs naming a folder of docs suspect at every check.
// semver is a version number, as release tools write and bump them.
var semver = regexp.MustCompile(`v?\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?`)

// versionsOnly says whether a commit changed path only by putting one
// version number in place of another, line for line — a release tool's
// bump (release-please's `x-release-please-version`, a manifest) — and
// which versions it replaced.
func versionsOnly(dir, commit, path string) (bool, []string) {
	out, err := gitcmd.Trimmed(dir, "show", "--format=", "-U0", "--no-color", commit, "--", path)
	if err != nil || out == "" {
		return false, nil
	}
	var removed, added, old []string
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "---"), strings.HasPrefix(l, "+++"):
		case strings.HasPrefix(l, "-"):
			old = append(old, semver.FindAllString(l[1:], -1)...)
			removed = append(removed, semver.ReplaceAllString(l[1:], "V"))
		case strings.HasPrefix(l, "+"):
			added = append(added, semver.ReplaceAllString(l[1:], "V"))
		}
	}
	if len(removed) == 0 || len(removed) != len(added) {
		return false, nil
	}
	for i := range removed {
		if removed[i] != added[i] || !strings.Contains(removed[i], "V") {
			return false, nil
		}
	}
	return true, old
}

// docNames are what a doc names that a change of code can make false: the
// names it writes in backticks — flags, identifiers, settings, files —,
// lowercased, leading dashes cut, four characters or more; and the values
// it states anywhere, numbers of two characters or more (3600, 1.4.1). A
// doc writing no name in backticks gets nil: any change to a source makes
// it suspect, as always. The shorter names it writes are not looked for
// (`if`, `id` are on every line), and are said where that leaves a change
// unread (shortNames).
func docNames(text string) map[string]bool {
	names := map[string]bool{}
	for _, m := range backticked.FindAllStringSubmatch(text, -1) {
		for _, n := range nameWord.FindAllString(m[1], -1) {
			if n = strings.ToLower(strings.TrimLeft(n, "-")); len(n) >= 4 {
				names[n] = true
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	for _, v := range valueWord.FindAllString(text, -1) {
		names[v] = true
	}
	return names
}

var (
	backticked = regexp.MustCompile("`([^`\\n]{1,80})`")
	nameWord   = regexp.MustCompile(`-*[A-Za-z_][A-Za-z0-9_.-]*`)
	valueWord  = regexp.MustCompile(`\b[0-9][0-9.]*[0-9]\b`)
)

// shortNames are the names a doc writes in backticks that docNames does
// not look for, under four characters, in the order written.
func shortNames(text string) []string {
	var out []string
	for _, m := range backticked.FindAllStringSubmatch(text, -1) {
		for _, n := range nameWord.FindAllString(m[1], -1) {
			if k := strings.ToLower(strings.TrimLeft(n, "-")); k != "" && len(k) < 4 && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// passedByNames are the commits since checked that changed path, a code
// source, touching none of the names a doc writes: the doc is not made
// suspect for them ("%h %s" lines).
func passedByNames(dir, checked, rev, path string, names map[string]bool) []string {
	out, err := gitcmd.Trimmed(dir, "log", "--format=%H %h %s", checked+".."+rev, "--", path)
	if err != nil || out == "" || names == nil {
		return nil
	}
	var passed []string
	for _, l := range strings.Split(out, "\n") {
		full, rest, _ := strings.Cut(l, " ")
		if !headersOnly(dir, full, path) && !touchesNames(dir, full, path, names) {
			passed = append(passed, rest)
		}
	}
	return passed
}

// touchesNames says whether a commit's change to path touches what its doc
// names (ADR-0014, amended 2026-10-21): a file the doc names, changed at
// all; or a line removed or changed holding a name or a value the doc
// writes. A line added alone makes nothing the doc says false. With no
// names, any change does. What escapes: a change of behaviour that renames
// nothing the doc names; staleness and the weekly sample read such a doc
// again.
func touchesNames(dir, commit, path string, names map[string]bool) bool {
	if names == nil {
		return true
	}
	out, err := gitcmd.Trimmed(dir, "show", "--format=", "-U0", "--no-color", commit, "--", path)
	if err != nil {
		return true // cannot tell: suspect, never a silent pass
	}
	for _, l := range strings.Split(out, "\n") {
		if f, ok := strings.CutPrefix(l, "diff --git a/"); ok {
			f, _, _ = strings.Cut(f, " b/")
			if names[strings.ToLower(f)] || names[strings.ToLower(filepath.Base(f))] {
				return true
			}
			continue
		}
		if !strings.HasPrefix(l, "-") || strings.HasPrefix(l, "---") {
			continue
		}
		if holdsName(l, names) {
			return true
		}
	}
	return false
}

// holdsName says whether a line holds a name or a value a doc writes.
func holdsName(l string, names map[string]bool) bool {
	for _, n := range append(nameWord.FindAllString(l, -1), valueWord.FindAllString(l, -1)...) {
		if names[strings.ToLower(strings.TrimLeft(n, "-"))] {
			return true
		}
	}
	return false
}

// dropBumps leaves out of a doc's commits ("%h %s" lines), on a release
// tool's pull request, those that only bumped a version in path, unless the
// doc still says a version they replaced as the version now — a pin, which
// must follow the bump — never as history: the release a feature came in,
// a minimum, stay true at every later release (saysAsNow, #346). The
// tool's own bump says nothing else a doc describes, and would make the
// release's docs suspect at every release. The bump stays in the history of
// every later run, so it is read so on every run: on a part of a file
// (`ci.yml#env.VERSION`), which names exactly what the doc describes, any
// bump; on a whole file, with marked, only the bumps the tool marks
// (release.OnlyBumps: `x-release-please-version`, its manifest). A whole
// file's version bumped by hand is a change like any: the docs it touches
// are judged (the evaluation's drifted-version-bump).
func dropBumps(dir, commits, path, doc string, marked bool) string {
	if commits == "" || strings.HasPrefix(commits, "(") {
		return commits
	}
	var kept []string
	for _, l := range strings.Split(commits, "\n") {
		hash, _, _ := strings.Cut(l, " ")
		bump, old := versionsOnly(dir, hash, path)
		pinned := slices.ContainsFunc(old, func(v string) bool { return saysAsNow(doc, v) })
		if !bump || pinned || marked && !toolBump(dir, hash, path) {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

// DropReleaseBumps is dropBumps for a doc whose whole file is a source, as
// the documentalist reads it outside a release branch: commits are "%h %s"
// lines, and only a release tool's marked bumps are left out. It lets a test
// of a doc's `checked` apply the suspect rule of `workline docs`.
func DropReleaseBumps(dir, commits, path, doc string) string {
	return dropBumps(dir, commits, path, doc, true)
}

// toolBump says whether a commit bumped versions in path only as a release
// tool does, by its own marks (release.OnlyBumps).
func toolBump(dir, commit, path string) bool {
	diff, err := gitcmd.Trimmed(dir, "diff", "-U0", "--no-color", "--no-ext-diff", commit+"^", commit, "--", path)
	if err != nil {
		return false
	}
	return release.OnlyBumps(path, diff, func() (string, error) { return gitcmd.Trimmed(dir, "show", commit+":"+path) })
}

func headersOnly(dir, commit, path string) bool {
	under := strings.TrimSuffix(path, "/")
	files := commitFiles(dir, commit)
	found := false
	for i := range files {
		f := &files[i]
		if f.path != under && !strings.HasPrefix(f.path, under+"/") {
			continue
		}
		if !strings.HasSuffix(f.path, ".md") {
			return false
		}
		if f.headerOnly == nil {
			before, err1 := gitcmd.Trimmed(dir, "show", commit+"^:"+f.path)
			after, err2 := gitcmd.Trimmed(dir, "show", commit+":"+f.path)
			same := err1 == nil && err2 == nil && body(before) == body(after)
			f.headerOnly = &same
		}
		if !*f.headerOnly {
			return false
		}
		found = true
	}
	return found
}

// changedFile is a file a commit changed; headerOnly, once read, says
// whether it is a doc whose header alone changed.
type changedFile struct {
	path       string
	headerOnly *bool
}

// commitFilesSeen keeps what each commit changed: the same commits come back
// for every source of every doc, thousands of times on a large repository.
var commitFilesSeen = map[string][]changedFile{}

func commitFiles(dir, commit string) []changedFile {
	key := dir + "\x00" + commit
	if files, ok := commitFilesSeen[key]; ok {
		return files
	}
	var files []changedFile
	if out, err := gitcmd.Paths(dir, "diff-tree", "--no-commit-id", "--name-only", "-r", commit); err == nil {
		for _, f := range out {
			files = append(files, changedFile{path: f})
		}
	}
	commitFilesSeen[key] = files
	return files
}

// evidenceLines caps what one source's change shows the agent.
const evidenceLines = 80

// evidence shows the agent what changed in a source: the diff of a file, or a
// doc section before and after.
func evidence(dir, checked, rev, path, anchor string, max int) string {
	if isPart(path, anchor) {
		old, _, _ := partAt(dir, checked, path, anchor)
		now, _, _ := partAt(dir, rev, path, anchor)
		lang := partLang(path)
		return "Before:\n\n```" + lang + "\n" + truncate(old, max) + "\n```\n\nNow:\n\n```" + lang + "\n" + truncate(now, max) + "\n```"
	}
	if !strings.HasSuffix(path, ".md") {
		diff, err := gitcmd.Trimmed(dir, "diff", checked, rev, "--", path)
		if err != nil {
			return "(the diff could not be read: " + err.Error() + ")"
		}
		return "```diff\n" + truncate(diff, max) + "\n```"
	}
	before, _ := gitcmd.Trimmed(dir, "show", checked+":"+path)
	after, _ := gitcmd.Trimmed(dir, "show", rev+":"+path)
	old, _ := Section(before, anchor)
	now, _ := Section(after, anchor)
	return "Before:\n\n```markdown\n" + truncate(old, max) + "\n```\n\nNow:\n\n```markdown\n" + truncate(now, max) + "\n```"
}

func truncate(s string, max int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= max {
		return s
	}
	return strings.Join(lines[:max], "\n") + fmt.Sprintf("\n… (%d more lines)", len(lines)-max)
}

type projectRepos struct {
	Repos map[string]struct {
		URL    string `yaml:"url"`
		Branch string `yaml:"branch"`
	} `yaml:"repos"`
}

// external is returned when a source repository cannot be read.
type external struct{ error }

// place is where a source's repository can be read, at which revision.
type place struct{ dir, rev string }

// places resolves repository names to where they can be read. Another
// repository is fetched once per run, into a bare copy in the git directory.
type places struct {
	repo, gitDir string
	cfg          projectRepos
	known        map[string]place
}

func (p *places) get(name string) (place, error) {
	if name == "" {
		if pl, ok := p.known[""]; ok { // this repository read at another revision
			return pl, nil
		}
		return place{p.repo, "HEAD"}, nil
	}
	if pl, ok := p.known[name]; ok {
		return pl, nil
	}
	r, ok := p.cfg.Repos[name]
	if !ok {
		return place{}, fmt.Errorf("repository %q is not declared in .workline/config.yaml", name)
	}
	cache := filepath.Join(p.gitDir, "workline", "repos", name)
	if _, err := os.Stat(cache); err == nil {
		if _, err := gitcmd.Trimmed(cache, "fetch", "-q", "origin", "+refs/heads/*:refs/heads/*"); err != nil {
			return place{}, external{fmt.Errorf("cannot read repository %q (%s): %v", name, r.URL, err)}
		}
	} else if out, err := exec.Command("git", "clone", "-q", "--bare", r.URL, cache).CombinedOutput(); err != nil {
		os.RemoveAll(cache)
		return place{}, external{fmt.Errorf("cannot read repository %q (%s): %s", name, r.URL, strings.TrimSpace(string(out)))}
	}
	pl := place{cache, orDefault(r.Branch, "main")}
	p.known[name] = pl
	return pl, nil
}

// suspectDoc is a doc to put before the agent, with what made it suspect.
type suspectDoc struct {
	doc      *docmark.Doc
	why      []string
	evidence []string
	// tooLarge: the doc, with what changed in its sources, does not fit in a
	// task alone; judged by a person, never confirmed unread.
	tooLarge bool
	// whole: every source of the doc is given whole in its task, as it is
	// now. Only then may `checked` move (ADR-0014): a doc judged on diffs,
	// or beside a doc of the same task, is fixed and records `judged`.
	whole bool
	// read is what the task gave of the doc's sources when not all went
	// whole — what changed in one, the doc it follows — said beside what it
	// did not give (#120).
	read   []sourceRead
	shown  int  // lines of evidence shown so far, within docEvidenceLines
	capped bool // more changed than docEvidenceLines shows
	// overWhole: what changed in its sources fits a task, they do not, as
	// they are now; rest: so read in parts when gardening, not judged on
	// what changed alone, which leaves the rest unread (#462).
	overWhole, rest bool
	// note says what became of a doc judged in parts, or why it was not:
	// such a doc is not put in a task of its own.
	note     string
	deferred bool // left for the run's next round
	// earlier: judged by an earlier round of this run, whose merge request
	// is proposed, not opened yet: that round's finding stands.
	earlier bool
	// said: why a record kept on a merged merge request does not hold the
	// doc, said beside its finding; the doc is judged again (kept.go).
	said string
}

// sourceRead is what a task gave of one source of a doc not given whole.
type sourceRead struct {
	src  string // as the doc's header names it
	what string // "what changed in src/a.go since abc1234"
	part bool   // the rest of the source was not given
}

// readScope says, of a doc whose sources did not all go whole into its
// task, what the agent read and what it did not. Nothing found wrong is said
// of what was read, never of the rest (#120): a diff alone leaves the doc's
// other claims unread against the code.
type readScope struct {
	Read    []string `yaml:"read"`
	NotRead []string `yaml:"not-read"`
}

// scope is what the task gave of the doc's sources, and what it did not,
// in the order its header names them.
func (sd *suspectDoc) scope() readScope {
	var r readScope
	given := map[string]sourceRead{}
	for _, g := range sd.read {
		r.Read = append(r.Read, g.what)
		given[g.src] = g
	}
	for _, src := range sd.doc.Sources {
		switch g, ok := given[src]; {
		case !ok:
			r.NotRead = append(r.NotRead, src)
		case g.part:
			r.NotRead = append(r.NotRead, "the rest of "+src)
		}
	}
	return r
}

// String is the scope as a person reads it: "read: what changed in a.go
// since abc1234; not read: the rest of a.go, b.go".
func (r readScope) String() string {
	read := "none of its sources"
	if len(r.Read) > 0 {
		read = strings.Join(r.Read, ", ")
	}
	if len(r.NotRead) == 0 {
		return "read: " + read
	}
	return "read: " + read + "; not read: " + strings.Join(r.NotRead, ", ")
}

// readInParts is said of a doc whose sources were given whole in a task
// the engine read in parts: never "nothing found wrong" of the whole.
const readInParts = "read: its sources, in a task read in parts past the role's context budget; not read: the doc against all its sources in one call"

// readUnrecorded is said of a doc not given whole when the run did not
// record what it gave: never "nothing found wrong" of the rest.
const readUnrecorded = "read: only part of its sources, not recorded by this run; not read: the rest"

// abbrev is a commit as a person reads it.
func abbrev(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

// docEvidenceLines is what one doc shows of what changed in all its sources:
// one budget for the doc, so naming more files does not grow its task.
// Measured on DomoticsCore (2026-09-29): 80 lines a source made a doc naming
// ten files cost more than one naming their folder.
const docEvidenceLines = 240

// evidenceFor is what changed in one source, within what is left of the
// doc's budget; past it, how much changed, and how to see it.
func (sd *suspectDoc) evidenceFor(dir, checked, rev, path, anchor string) string {
	left := min(evidenceLines, docEvidenceLines-sd.shown)
	if left <= 0 {
		sd.capped = true
		stat, _ := gitcmd.Trimmed(dir, "diff", "--shortstat", checked, rev, "--", path)
		return fmt.Sprintf("(not shown, past this doc's share of the task: %s; `git diff %s %s -- %s` shows it)", strings.TrimSpace(stat), checked, rev, path)
	}
	e := evidence(dir, checked, rev, path, anchor, left)
	sd.shown += min(left, strings.Count(e, "\n"))
	sd.capped = sd.capped || strings.Contains(e, " more lines)")
	return e
}

// readingChars is what one reading holds within the role's context budget
// (48000 tokens, about 57000 characters at agent.Tokens' ratio, facets
// included). It sizes a reading — a part of a doc judged in parts, a doc
// read where it lies, the docs one task puts together — and refuses no
// doc: one alone past it is given all the same, the engine reading its
// task in parts.
const readingChars = 40000

// Pre finds suspect and pending docs, runs the hygiene checks, and writes the
// suspect docs into task.md for the agent to judge. It exits 3 when a source
// repository cannot be read: what was not read has not been checked. A check
// that cannot run blocks, its reason said, on a pull request too.
// Each step is a method of preRun, in the order it runs.
func Pre(runDir, repo string) int {
	r, err := newPreRun(runDir, repo)
	if err != nil {
		return fail(err)
	}
	for _, step := range []func() error{
		r.findSuspects, r.sayShallow, r.giveSourcesNow, r.holdJudged, r.cutCascade,
		r.checkHygiene, r.deriveBlocks, r.writeRecords,
		r.askSuspects, r.askPropagate, r.pauseIfBackpressure, r.askStale, r.writeParts,
		r.askRewrite, r.askReader, r.leaveForNextRound, r.writeTask,
	} {
		if err := step(); err != nil {
			// A source not read: an outside service failed, exit 3.
			if _, ok := err.(sourceUnread); ok {
				fmt.Fprintln(os.Stderr, "documentalist:", err)
				return 3
			}
			// A check that cannot run blocks with its reason, git's own text
			// among it, never a bare exit 99 with nothing said: on a pull
			// request too, where the documentalist only informs, as a check
			// that did not run is no information (principle 12). There, what
			// was found before it is kept, said as a pull request says it.
			fmt.Fprintln(os.Stderr, "documentalist:", err)
			v := verdict.Verdict{Status: verdict.Block, Summary: err.Error()}
			if informs() {
				v.Summary = "a docs check could not run: " + err.Error()
				v.Findings = foundBefore(r.findings)
			}
			if werr := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &v); werr != nil {
				return fail(err)
			}
			return 10 // the engine's exitNothing: the verdict written is final
		}
	}
	return 0
}

// foundBefore is what a pull request's run found before a check failed,
// said, none of it blocking: the failure alone blocks the run, and a
// project's enforcement lowering one of these never lifts it. Only what
// would block elsewhere, a check that did run, is told it does not here.
func foundBefore(fs []verdict.Finding) []verdict.Finding {
	out := make([]verdict.Finding, 0, len(fs))
	for _, f := range fs {
		if f.Level == "block" && !notRun[f.Rule] {
			f.Message += "; " + informsSaid
		}
		if f.Blocks() {
			f.Level = "warn"
		}
		out = append(out, f)
	}
	return out
}

// sourceUnread is a source repository that cannot be read: Pre exits 3.
type sourceUnread struct{ error }

// preRun is one run of Pre: what its steps read, and what each leaves for
// the next.
type preRun struct {
	runDir, repo string
	s            Settings
	tree         Tree
	docs         []*docmark.Doc
	byPath       map[string]*docmark.Doc
	pl           *places

	touched map[string]bool // the files the commits in range touched
	ranged  bool            // given the commits of a push or a merge request
	atPush  bool            // at a push or on a merge request: only the docs they touched
	onMain  bool            // on main after a merge: no doc judged

	findings  []verdict.Finding
	suspects  map[string]*suspectDoc
	stale     map[string]*suspectDoc // docs confirmed too long ago, whose sources fit in a task
	propagate map[string]*suspectDoc // docs due now, at the moment their edge names
	cut       []string               // docs whose `checked` the shallow clone lacks
	cutHeld   bool                   // one of them is the task: the run blocks

	problems []Problem
	ofPush   map[string]bool
	fixes    map[string]string
	fallback []intent.Intention

	adopting, recording, gardening, partsNow bool
	wait                                     waiting

	task, then, next string // then: the task this round asks alone (in/then); next: the one it leaves for a round of its own
	judged           map[string]map[string]string
	inParts          map[string]string
	vouchedInParts   map[string]string // of them, those whose `checked` moves (#482)
	partsAsked       int
	partsFallback    []intent.Intention
	readerAsked      bool
}

// newPreRun reads the settings, the docs and where their sources are, and
// what the event asks: the commits in range, a push, main after a merge.
func newPreRun(runDir, repo string) (*preRun, error) {
	var s Settings
	if err := jsonfile.Read(filepath.Join(runDir, "in", "settings.json"), &s); err != nil {
		return nil, err
	}
	useRecords(s)
	useLanguage(s)
	if err := useVersions(s); err != nil {
		return nil, err
	}
	tree, err := loadTree(repo, s.Docs)
	if err != nil {
		return nil, err
	}
	docs, err := trackedDocs(tree, s.Docs)
	if err != nil {
		return nil, err
	}
	var cfg projectRepos
	if data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml")); err == nil {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, err
		}
	}
	gitDir, err := gitcmd.Trimmed(repo, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	r := &preRun{runDir: runDir, repo: repo, s: s, tree: tree, docs: docs,
		pl:       &places{repo: repo, gitDir: gitDir, cfg: cfg, known: map[string]place{}},
		byPath:   map[string]*docmark.Doc{},
		suspects: map[string]*suspectDoc{}, propagate: map[string]*suspectDoc{}}

	// Given the commits of a push or a merge request, only the docs they
	// made suspect are the task; the others are reported, for gardening.
	if r.touched, r.ranged, err = rangeFiles(runDir, repo); err != nil {
		return nil, err
	}
	// At a push and on a merge request, only the docs its commits touched
	// are read: one of their sources, or the doc itself. Whether the others
	// are suspect from before is gardening's; the checks across every doc,
	// main's after the merge, once, and gardening's; reading them took
	// about 5 s a push (ADR-0050).
	ev := os.Getenv("WORKLINE_EVENT")
	r.atPush = r.ranged && (ev == "pre-push" || ev == "merge-request")
	// On main after a merge, the whole repository's budgets, links,
	// duplicates and counts, no doc judged: what the merge made suspect
	// was its merge request's, the rest is gardening's.
	r.onMain = ev == "main"
	if r.onMain {
		r.touched, r.ranged = map[string]bool{}, false
	}
	if len(docs) == 0 && ev != "init" && !r.onMain { // main finds none suspect: it reads none
		// Not an error, but never a silent "all good": say what was looked at.
		// On init, each doc is said with the header that would track it.
		r.findings = append(r.findings, verdict.Finding{Rule: "nothing-tracked",
			Message: fmt.Sprintf("no doc declares its sources under %v, so none can be found suspect", s.Docs)})
	}
	for _, d := range docs {
		r.byPath[d.Path] = d
	}
	gone, err := goneSaid(runDir)
	r.findings = append(r.findings, gone...)
	return r, err
}

// goneSettings are the settings the documentalist no longer reads, each
// with why: a project still setting one is told, never silently ignored.
var goneSettings = map[string]string{
	"parts-max": "a doc judged in parts takes the parts it needs; parts-max-per-run paces the parts of a run",
}

// goneSaid is a warning for each setting of goneSettings the project
// still sets.
func goneSaid(runDir string) ([]verdict.Finding, error) {
	var set map[string]any
	if err := jsonfile.Read(filepath.Join(runDir, "in", "settings.json"), &set); err != nil {
		return nil, err
	}
	var out []verdict.Finding
	for _, name := range slices.Sorted(maps.Keys(goneSettings)) {
		if _, ok := set[name]; ok {
			out = append(out, verdict.Finding{Rule: "setting-gone", Level: "warn",
				Message: name + " is no longer read: " + goneSettings[name] + "; take it off the project's settings"})
		}
	}
	return out, nil
}

// findSuspects finds each doc one of whose own sources changed since it was
// checked: suspect now, pending until the moment its edge names, or due now.
// It returns sourceUnread when a source repository cannot be read.
func (r *preRun) findSuspects() error {
	s, tree, touched, ranged, pl, repo := r.s, r.tree, r.touched, r.ranged, r.pl, r.repo
	for _, d := range r.docs {
		sourceTouched := docTouched(d, touched)
		if r.onMain || r.atPush && !sourceTouched && !touched[d.Path] {
			continue
		}
		for _, src := range d.Sources {
			name, path, anchor := splitSource(src)
			checked := d.Checked[name]
			if checked == "" || checked == "HEAD" {
				r.findings = append(r.findings, verdict.Finding{Rule: "unchecked", Where: d.Path,
					Message: fmt.Sprintf("no commit recorded in `checked` for %s", src)})
				continue
			}
			if r.atPush && !sourceTouched { // the doc itself pushed: its header said, its sources not read
				continue
			}
			where, err := pl.get(name)
			var commits string
			// A doc fixed on a merge request names a commit of its branch,
			// which a squash or a rebase leaves out of main.
			unanchored := false
			gone := name == "" && !tree.exists(strings.TrimSuffix(path, "/"))
			if err == nil && name == "" {
				switch a := anchorFor(repo, where.rev, d.Path, checked); {
				case a.err != nil:
					r.findings = append(r.findings, verdict.Finding{Rule: "unknown", Where: d.Path, Level: "block",
						Message: fmt.Sprintf("cannot tell whether %s changed since %s: %v", src, checked, a.err)})
					continue
				case a.cut:
					if !slices.Contains(r.cut, d.Path) {
						r.cut = append(r.cut, d.Path)
					}
					r.cutHeld = r.cutHeld || !ranged || docTouched(d, touched)
					if gone { // said without history; what removed it is beyond the clone
						r.findings = append(r.findings, verdict.Finding{Rule: "source-gone", Where: d.Path,
							Message: fmt.Sprintf("names %s as a source, which no longer exists: name what replaced it, or drop it", src)})
					}
					continue
				case a.ok:
					checked = a.commit
				default:
					unanchored = true
				}
			}
			// A doc the commits did not touch is only left for gardening:
			// once it is found suspect, its other sources need no reading.
			if !gone && ranged && hasSuspect(r.findings, d.Path) && !docTouched(d, touched) {
				continue
			}
			// A source gone is said, and what removed it makes the doc suspect.
			if err == nil && gone {
				r.findings = append(r.findings, verdict.Finding{Rule: "source-gone", Where: d.Path,
					Message: fmt.Sprintf("names %s as a source, which no longer exists: name what replaced it, or drop it", src)})
				commits, err = gitcmd.Trimmed(where.dir, "log", "--format=%h %s", checked+".."+where.rev, "--", path)
			} else if err == nil && unanchored {
				commits = fmt.Sprintf("(`checked` names %s, which %s does not hold, and no commit brought it there)", checked, where.rev)
			} else if err == nil {
				names := docNames(tree.Docs[d.Path])
				commits, err = changed(where.dir, checked, where.rev, path, anchor, names)
				if short := shortNames(tree.Docs[d.Path]); err == nil && commits == "" && len(short) > 0 && !isPart(path, anchor) && !strings.HasSuffix(path, ".md") {
					// A pass on the names a doc writes is a guess: said where
					// a shorter name it writes was not looked for.
					if passed := passedByNames(where.dir, checked, where.rev, path, names); len(passed) > 0 {
						r.findings = append(r.findings, verdict.Finding{Rule: "names-unread", Level: "info", Where: d.Path,
							Message: fmt.Sprintf("%s changed since it was checked, touching none of the names of four characters or more it writes, so it is not suspect; its shorter names, `%s`, were not looked for: read it against\n%s",
								src, strings.Join(short, "`, `"), strings.Join(passed, "\n"))})
					}
				}
				if err == nil && name == "" {
					marked := !isPart(path, anchor) && os.Getenv("WORKLINE_RELEASE_BRANCH") == ""
					commits = dropBumps(where.dir, commits, path, tree.Docs[d.Path], marked)
				}
			}
			if _, ok := err.(external); ok {
				return sourceUnread{err}
			}
			if err != nil {
				r.findings = append(r.findings, verdict.Finding{Rule: "unknown", Where: d.Path, Level: "block",
					Message: fmt.Sprintf("cannot tell whether %s changed since %s: %v", src, checked, err)})
				continue
			}
			if commits != "" && ranged && !docTouched(d, touched) {
				if !hasSuspect(r.findings, d.Path) {
					r.findings = append(r.findings, verdict.Finding{Rule: "suspect", Where: d.Path,
						Message: fmt.Sprintf("%s changed since it was checked, but not changed by these commits: left for gardening\n%s", src, commits)})
				}
				continue
			}
			if commits != "" {
				why := fmt.Sprintf("%s changed since it was checked:\n%s", src, commits)
				// A doc following another doc along an edge due later waits for
				// that moment (a product doc, at gardening), then is propagated.
				into := r.suspects
				if when := edge(s, path, d.Path); name == "" && strings.HasSuffix(path, ".md") && when != "" && when != "now" {
					if os.Getenv("WORKLINE_EVENT") != when {
						if !hasPending(r.findings, d.Path) {
							r.findings = append(r.findings, verdict.Finding{Rule: "pending", Where: d.Path,
								Message: fmt.Sprintf("%s changed since it was checked; due at %s", src, when)})
						}
						continue
					}
					r.findings = append(r.findings, verdict.Finding{Rule: "due", Where: d.Path,
						Message: fmt.Sprintf("%s changed since it was checked, and this %s is when it follows", src, when)})
					into = r.propagate
				} else {
					r.findings = append(r.findings, verdict.Finding{Rule: "suspect", Where: d.Path, Message: why})
				}
				sd := into[d.Path]
				if sd == nil {
					sd = &suspectDoc{doc: d}
					into[d.Path] = sd
				}
				sd.why = append(sd.why, why)
				if unanchored { // nothing to compare with: judged against its sources as they are now
					sd.capped = true
				} else {
					sd.evidence = append(sd.evidence, fmt.Sprintf("What changed in %s:\n\n%s", src, sd.evidenceFor(where.dir, checked, where.rev, path, anchor)))
					// A source gone: what changed is all of it.
					sd.read = append(sd.read, sourceRead{src: src, what: fmt.Sprintf("what changed in %s since %s", src, abbrev(checked)), part: !gone})
				}
			}
		}
	}
	return nil
}

// sayShallow says when a clone too shallow to hold what a doc was checked
// against cannot tell whether its sources changed since: said, never read as
// a pass. It blocks when one of them is the task — not a doc that commits in
// range did not touch, which they would only leave for gardening.
func (r *preRun) sayShallow() error {
	if len(r.cut) == 0 {
		return nil
	}
	named := strings.Join(r.cut, ", ")
	if len(r.cut) > 5 {
		named = fmt.Sprintf("%s and %d more docs", strings.Join(r.cut[:5], ", "), len(r.cut)-5)
	}
	level := ""
	if r.cutHeld {
		level = "block"
	}
	r.findings = append(r.findings, verdict.Finding{Rule: "shallow-clone", Level: level,
		Message: fmt.Sprintf("this clone is shallow: it lacks the commit `checked` names in %s, so whether their sources changed since cannot be told; fetch the whole history (actions/checkout's `fetch-depth: 0`, GitLab's `GIT_DEPTH: 0`, or `git fetch --unshallow`)", named)})
	return nil
}

// giveSourcesNow gives each suspect doc its sources as they are now, when
// they fit. A doc far behind its sources is judged against them as they are
// now: what changed would not fit, and reading months of diffs cut short
// lets nobody vouch for it. Sources too large for that go to a person.
func (r *preRun) giveSourcesNow() error {
	for _, into := range []map[string]*suspectDoc{r.suspects, r.propagate} {
		for _, sd := range into {
			if !sd.capped {
				// Vouching for every sentence the doc keeps needs its sources,
				// not only what changed in them (ADR-0012): beside the diffs,
				// when they fit. One that cannot be read leaves it judged on
				// the diffs, so `checked` cannot move (#239).
				now, err := sourcesNow(sd.doc, r.pl, wholeChars(r.s))
				if err == nil && len(now) > 0 {
					sd.evidence = append(sd.evidence, append([]string{"Its sources as they are now, in full, beside what changed: judge each sentence of the doc against them, not only the lines that changed."}, now...)...)
					sd.whole = true
				}
				sd.overWhole = err == errTooLarge
				continue
			}
			now, err := sourcesNow(sd.doc, r.pl, wholeChars(r.s))
			if err == errTooLarge {
				sd.tooLarge = true
				continue
			}
			if err != nil { // nothing else to judge it on: a person
				sd.note = unreadNote(err)
				continue
			}
			sd.evidence = append([]string{"More changed in its sources since it was checked than a task can show. Here they are as they are now, in full: judge each sentence of the doc against them."}, now...)
			sd.whole, sd.read = len(now) > 0, nil // what changed is no longer shown
		}
	}
	return nil
}

// holdJudged sends to parts the docs whose sources do not fit, when
// gardening, and holds the docs already judged: in parts, or by a merge
// request whose records the documentalist's comment keeps.
func (r *preRun) holdJudged() error {
	// When gardening, a doc whose sources do not fit whole is read in parts
	// against them, not judged on what changed alone (#462).
	if os.Getenv("WORKLINE_EVENT") == "schedule" && r.s.JudgeInParts {
		if err := restInParts(r.suspects, r.repo, r.s); err != nil {
			return err
		}
	}
	holdJudgedInParts(r.suspects, r.repo)
	// On a person's merge request, the records the documentalist's comment
	// keeps hold the docs they still stand for (ADR-0013, amended
	// 2026-10-17).
	keptFindings, err := readKept(r.runDir, r.repo, r.suspects)
	if err != nil {
		return err
	}
	r.findings = append(r.findings, keptFindings...)

	if r.s.JudgeInParts && r.s.PartsAlways { // measuring: every suspect doc in parts
		for _, into := range []map[string]*suspectDoc{r.suspects, r.propagate} {
			for _, sd := range into {
				sd.tooLarge = true
			}
		}
	}
	return nil
}

// cutCascade cuts the cascade: a doc depending on a suspect doc is pending,
// unless the propagation edge between them says `now`.
func (r *preRun) cutCascade() error {
	for grew := true; grew; {
		grew = false
		for _, d := range r.docs {
			if r.suspects[d.Path] != nil {
				continue
			}
			for _, src := range d.Sources {
				name, path, _ := splitSource(src)
				if name != "" || r.suspects[path] == nil || r.byPath[path] == nil {
					continue
				}
				if edge(r.s, path, d.Path) == "now" {
					why := fmt.Sprintf("it follows %s, which is suspect", path)
					r.suspects[d.Path], grew = &suspectDoc{doc: d, why: []string{why},
						evidence: []string{fmt.Sprintf("%s is judged in this same task: make this doc agree with it as you leave it.", path)},
						read:     []sourceRead{{src: src, what: path + ", judged in this same task"}}}, true
					r.findings = append(r.findings, verdict.Finding{Rule: "suspect", Where: d.Path, Message: why})
				} else if !hasPending(r.findings, d.Path) {
					r.findings = append(r.findings, verdict.Finding{Rule: "pending", Where: d.Path,
						Message: fmt.Sprintf("it follows %s, which is suspect; due %s", path, orDefault(edge(r.s, path, d.Path), "later"))})
				}
			}
		}
	}
	return nil
}

// checkHygiene runs the checks that need no judgement: files left
// undocumented, docs the role does not read, budgets and duplicates, names
// gone from the code, links and freshness when gardening, and line counts.
func (r *preRun) checkHygiene() error {
	s, tree, docs := r.s, r.tree, r.docs
	var added map[string]bool
	if r.ranged {
		var err error
		if added, err = addedFiles(rangeOf(r.runDir), r.repo); err != nil {
			return err
		}
	}
	r.findings = append(r.findings, undocumented(tree, docs, s.Documented, added, r.ranged)...)
	if err := r.checkedNotAncestor(); err != nil {
		return err
	}
	// Docs the role does not read: said when gardening and when adopting,
	// not on each change, which adds nothing to them.
	if ev := os.Getenv("WORKLINE_EVENT"); ev == "schedule" || ev == "init" {
		if msg := unreadMessage(unreadDocs(tree.Files, s.Docs)); msg != "" {
			r.findings = append(r.findings, verdict.Finding{Rule: "docs-not-read", Message: msg})
		}
	}

	// Hygiene: what needs no judgement is reported by the checks themselves;
	// at a push, of the docs it touched or made suspect only.
	r.ofPush = map[string]bool{}
	if r.atPush {
		for p, yes := range r.touched {
			if _, doc := tree.Docs[p]; yes && doc {
				r.ofPush[p] = true
			}
		}
		for _, into := range []map[string]*suspectDoc{r.suspects, r.propagate} {
			for p := range into {
				r.ofPush[p] = true
			}
		}
		r.problems = HygieneOf(tree, s.Budgets, s.Duplicates, r.ofPush)
	} else {
		r.problems = Hygiene(tree, s.Budgets, s.Duplicates)
	}
	var gone []Problem
	var err error
	switch {
	case r.onMain: // a name gone from the code is its change's, or gardening's
	case r.ranged:
		gone, err = IdentifiersRemoved(r.repo, rangeOf(r.runDir), tree.Docs)
	default:
		gone, err = IdentifiersGone(r.repo, tree.Docs)
	}
	if err != nil {
		return err
	}
	// Links to other sites and freshness: checked when gardening only, since
	// they go wrong with no change to the repository.
	if os.Getenv("WORKLINE_EVENT") == "schedule" {
		if r.problems, err = withExternalLinks(r.repo, tree, r.problems); err != nil {
			return err
		}
		r.findings = append(r.findings, staleDocs(docs, r.pl, s.Freshness, time.Now(), func(p string) bool {
			return r.suspects[p] != nil || hasPending(r.findings, p)
		})...)
		r.stale = staleForAgent(r.findings, r.byPath, r.pl, s)
		// Whether the user pages serve their reader (#193): no agent.
		r.problems = append(r.problems, ReaderChecks(tree, s.Reader)...)
		// What the duplicates check leaves out, said once a night.
		if _, short := paragraphs(tree, s.Duplicates); short > 0 && duplicatesUnset(s.Duplicates) == nil {
			r.findings = append(r.findings, verdict.Finding{Rule: "duplicates-unread", Level: "info",
				Message: fmt.Sprintf("%d paragraphs under duplicates.min-words (%d words) were not compared for a passage written twice; lower it to compare them", short, s.Duplicates.MinWords)})
		}
	}
	// Line counts off: counted by the engine, never vouched for (ADR-0014).
	counted := docs
	if r.atPush {
		counted = slices.DeleteFunc(slices.Clone(docs), func(d *docmark.Doc) bool { return !r.ofPush[d.Path] })
	}
	counts := CountsOff(r.repo, tree, counted)
	// The budgets of the user pages a merge request takes over, within them
	// on its base, are said apart, a warning, with no agent (#2248); a page
	// over on its base is listed: that debt is gardening's. Neither blocks:
	// on a pull request the documentalist informs.
	pages := userPages(tree, s.Reader)
	for _, p := range append(append(r.problems, gone...), counts...) {
		if r.onMain && p.Rule == "links-not-checked" {
			continue // links to other sites are the night's: main's issue lists problems, not checks left to it
		}
		f := verdict.Finding{Rule: p.Rule, Where: p.Where, Message: p.Message, Level: p.Level}
		if p.Rule == "setting-missing" && f.Level == "" {
			f.Level = "block" // a check that could not run is not a pass; a size unset is only said
		}
		if doc, _, _ := strings.Cut(p.Where, "#"); (p.Rule == "doc-too-long" || p.Rule == "section-too-long") && os.Getenv("WORKLINE_EVENT") == "merge-request" && slices.Contains(pages, doc) && takenOver(r.repo, rangeOf(r.runDir), doc, tree.Docs[doc], p.Key, s.Budgets) {
			f.Level, f.Message = "warn", f.Message+" "+docmark.TakenOver
		}
		r.findings = append(r.findings, f)
	}
	return nil
}

// takenOver says doc is over key's budget at head, within it at the merge base
// under its name there (a page added is), both trimmed; a base unread is not.
func takenOver(repo, rng, doc, now, key string, b Budgets) bool {
	head, old := gitrange.Head(rng), doc
	base, err := gitcmd.Trimmed(repo, "merge-base", gitrange.Base(rng), head)
	moved, _ := gitcmd.Paths(repo, "diff", "-M", "--diff-filter=R", "--name-status", base, head)
	for i := 0; i+2 < len(moved); i += 3 { // R<score>, old, new
		if moved[i+2] == doc {
			old = moved[i+1]
		}
	}
	was, _ := gitcmd.Trimmed(repo, "show", base+":"+old)
	over := func(c string) bool {
		return slices.ContainsFunc(budgets(Tree{Docs: map[string]string{doc: strings.TrimSpace(c)}}, b), func(q Problem) bool { return q.Key == key })
	}
	return err == nil && over(now) && !over(was)
}

// deriveBlocks regenerates the derived blocks, with no judgement needed —
// on the default branch only; a branch's may lag behind (ADR-0027). Main's
// run after a merge proposes nothing: gardening regenerates them. It writes
// the fallback: those patches, the checklist and the tracking issue.
func (r *preRun) deriveBlocks() error {
	var derivedFindings []verdict.Finding
	if !r.onMain {
		derivedFindings, r.fixes = Derive(r.repo, r.tree.Docs, r.s.Derive, onBranch())
	}
	r.findings = append(r.findings, derivedFindings...)
	for _, p := range slices.Sorted(maps.Keys(r.fixes)) {
		// A diff of the derived lines alone: the agent's patch of the same doc
		// then applies beside it, instead of replacing it (intent.Merge).
		diff, err := zeroContextDiff(p, r.tree.Docs[p], r.fixes[p])
		if err != nil {
			return err
		}
		r.fallback = append(r.fallback, intent.Intention{Kind: "patch", Value: diff})
	}
	if c, ok := checklist(r.findings); ok {
		r.fallback = append(r.fallback, c)
	}
	if i, ok := trackingIssue(r.findings); ok {
		r.fallback = append(r.fallback, i)
	}
	return intent.Write(filepath.Join(r.runDir, "in", "fallback.yaml"), r.fallback)
}

// writeRecords writes, when gardening, the records merged merge requests
// kept, on the default branch in a round of their own, the merge policy's
// `records` kind (ADR-0010, amended 2026-10-17): the docs they stand for are
// not put before an agent, and this round asks nothing else.
func (r *preRun) writeRecords() error {
	// Adopting a repository: the docs saying nothing of their sources are the
	// task; the suspect ones wait for the next run, once the person has
	// reviewed what this one proposes.
	r.adopting = os.Getenv("WORKLINE_EVENT") == "init"
	// A round the engine runs once the others are done, for one task alone
	// (in/then), budget or reader: nothing else is asked nor
	// proposed again, and what the earlier rounds said stands.
	r.then = os.Getenv("WORKLINE_THEN")
	var err error
	if r.wait, err = readWaiting(r.runDir); err != nil {
		return err
	}
	if os.Getenv("WORKLINE_EVENT") != "schedule" || r.then != "" {
		return nil
	}
	s, wait := r.s, r.wait
	merged, more, err := recordsMerged(r.repo, r.suspects)
	if err != nil {
		return err
	}
	r.findings = append(r.findings, more...)
	if len(merged) > 0 {
		_, waits, earlier := wait.holds(recordsTask)
		covered := wait.read(recordsTask)
		for _, m := range merged {
			covered = covered && slices.Contains(wait.files[recordsTask], m.Doc)
		}
		n, err := strconv.Atoi(os.Getenv("WORKLINE_OPEN_MERGE_REQUESTS"))
		paused := err == nil && s.MaxOpenMergeRequests > 0 && n >= s.MaxOpenMergeRequests
		then := "is written in workline/documentalist/records, in this round"
		switch {
		case earlier:
			then = "is proposed in workline/documentalist/records by an earlier round of this run"
		case waits && covered:
			then = "waits in workline/documentalist/records"
		case paused:
			then = "is written once fewer merge requests of the documentalist wait"
		default:
			r.recording = true
		}
		for _, m := range merged {
			sd := r.suspects[m.Doc]
			sd.note = fmt.Sprintf("(judged on merge request #%d at %s, nothing to fix, not vouched for; the doc and its sources as they were then in %s, the commit it became, and now: not put before an agent again; `%s: %s` %s. A person reads it against its sources, then moves `checked`)",
				m.MR, abbrev(m.At), abbrev(m.As), m.Key, m.As[:7], then)
			sd.earlier = earlier
		}
	}
	if !r.recording {
		return nil
	}
	patches, replaced, err := recordPatches(r.tree.Docs, merged, r.fixes)
	if err != nil {
		return err
	}
	var kept []intent.Intention // a doc's derived block goes in its record's patch
	for _, f := range r.fallback {
		drop := false
		for _, p := range replaced {
			if d, err := zeroContextDiff(p, r.tree.Docs[p], r.fixes[p]); err == nil && f.Kind == "patch" && f.Value == d {
				drop = true
			}
		}
		if !drop {
			kept = append(kept, f)
		}
	}
	r.fallback = append(kept, patches...)
	_ = os.Remove(filepath.Join(r.runDir, "in", "fallback.yaml"))
	if err := intent.Write(filepath.Join(r.runDir, "in", "fallback.yaml"), r.fallback); err != nil {
		return err
	}
	if err := writeYAML(filepath.Join(r.runDir, "in", "records.yaml"), merged); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.runDir, "in", "task-kind"), []byte(recordsTask+"\n"), 0o644)
}

// askSuspects writes the task: the docs adopted, or the suspect docs, then
// those too large to be judged whole, in parts.
func (r *preRun) askSuspects() error {
	holdWaitingTasks(r.wait, r.suspects, r.stale)
	var err error
	if r.adopting {
		var more []verdict.Finding
		if more, r.task, r.judged, err = adoption(r.runDir, r.repo, r.tree, r.s); err != nil {
			return err
		}
		r.findings = append(r.findings, more...)
	} else if r.then == "" && !r.recording {
		if r.task, r.judged, err = suspectTask(r.suspects, r.s, r.pl, r.repo); err != nil {
			return err
		}
	}
	// Docs too large to be judged whole are judged in parts, unless the
	// project turns it off (ADR-0009): the parts first, then one call to fix. A
	// run asking parts asks nothing else: the rest waits for the next.
	// Only when gardening (#458): a merge request leaves such a doc for the
	// next gardening, which judges it once, not once a merge request.
	// `parts-always`, for measuring, judges in parts on any event.
	r.partsNow = os.Getenv("WORKLINE_EVENT") == "schedule" || r.s.PartsAlways
	r.inParts = map[string]string{}
	r.vouchedInParts = map[string]string{}
	return r.inPartsTask(r.suspects)
}

// inPartsTask asks, when gardening, the parts of the docs too large to be
// judged whole, the one read longest ago first; on another event, it leaves
// them for gardening.
func (r *preRun) inPartsTask(docs map[string]*suspectDoc) error {
	if r.adopting || !r.s.JudgeInParts || r.then != "" || r.recording {
		return nil
	}
	// A doc no part could judge, whatever its sources hold, says so in
	// this round too, rather than wait for a round that would not judge it.
	for _, p := range slices.Sorted(maps.Keys(docs)) {
		if sd := docs[p]; sd.tooLarge && sd.note == "" {
			_, why, err := partsRoom(sd.doc, r.repo)
			if err != nil {
				return err
			}
			sd.note = why
		}
	}
	if !r.partsNow {
		return leftForGardening(docs, r.repo, r.s)
	}
	if r.task != "" {
		return nil
	}
	var cands []*suspectDoc
	for _, p := range slices.Sorted(maps.Keys(docs)) {
		if sd := docs[p]; sd.tooLarge && sd.note == "" {
			cands = append(cands, sd)
		}
	}
	readLongestAgoFirst(cands, r.repo)
	t, j, fb, ip, vp, err := partsFor(r.runDir, r.repo, cands, r.s, &r.partsAsked, &r.findings)
	if err != nil {
		return err
	}
	r.task, r.judged, r.partsFallback = t, j, append(r.partsFallback, fb...)
	for p, at := range ip {
		r.inParts[p] = at
	}
	for p, at := range vp {
		r.vouchedInParts[p] = at
	}
	if r.task != "" {
		return os.WriteFile(filepath.Join(r.runDir, "in", "task-kind"), []byte("fix\n"), 0o644)
	}
	return nil
}

// asksNothing tells whether nothing is asked yet, in a round that may ask.
func (r *preRun) asksNothing() bool {
	return r.task == "" && r.partsAsked == 0 && r.then == "" && !r.recording
}

// askPropagate asks, when nothing else is, the docs due now (the moment
// their edge names): each is brought up to date for its reader.
func (r *preRun) askPropagate() error {
	if !r.asksNothing() || len(r.propagate) == 0 {
		return nil
	}
	var err error
	if r.task, r.judged, err = docTask(`Kind: propagate

These docs follow technical docs that changed, and are updated now, at the
moment their edge names. For each, update it for its reader — what they can
do, what changed for them — from what changed in its sources below, and say
nothing those changes do not back. A patch: a unified diff with context lines,
whose hunks cite the doc's lines by the numbers shown here. It may grow the
doc when its reader really gained something to know.

`, r.propagate, r.s, r.pl, r.repo); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.runDir, "in", "task-kind"), []byte("propagate\n"), 0o644)
}

// pauseIfBackpressure: while enough of the role's merge requests wait for
// review, gardening proposes nothing more; what it finds is still reported.
func (r *preRun) pauseIfBackpressure() error {
	r.gardening = os.Getenv("WORKLINE_EVENT") == "schedule"
	n, err := strconv.Atoi(os.Getenv("WORKLINE_OPEN_MERGE_REQUESTS"))
	if err != nil || !r.gardening || r.s.MaxOpenMergeRequests <= 0 || n < r.s.MaxOpenMergeRequests {
		return nil
	}
	r.task, r.judged, r.stale, r.gardening, r.inParts, r.partsFallback, r.partsAsked = "", nil, nil, false, map[string]string{}, nil, 0
	r.vouchedInParts = map[string]string{}
	_ = os.RemoveAll(filepath.Join(r.runDir, "in", "parts"))
	var kept []intent.Intention // derived blocks too would open one more merge request
	for _, f := range r.fallback {
		if f.Kind != "patch" {
			kept = append(kept, f)
		}
	}
	r.fallback = kept
	_ = os.Remove(filepath.Join(r.runDir, "in", "fallback.yaml"))
	if err := intent.Write(filepath.Join(r.runDir, "in", "fallback.yaml"), kept); err != nil {
		return err
	}
	r.findings = append(r.findings, verdict.Finding{Rule: "gardening-paused",
		Message: fmt.Sprintf("%d merge requests of the documentalist wait for review (max-open-merge-requests: %d): no task proposed until fewer wait", n, r.s.MaxOpenMergeRequests)})
	return nil
}

// askStale asks, when gardening with no suspect doc to judge, the stale docs
// read again, whole or in parts.
func (r *preRun) askStale() error {
	holdJudgedInParts(r.stale, r.repo)
	if r.asksNothing() && len(r.stale) > 0 {
		var err error
		if r.task, r.judged, err = staleTask(r.stale, r.s, r.pl, r.repo); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(r.runDir, "in", "task-kind"), []byte("stale\n"), 0o644); err != nil {
			return err
		}
	}
	return r.inPartsTask(r.stale)
}

// writeParts writes what the docs judged in parts need once judged: the
// header recording when, which fixes stay unvouched, which `checked` moves.
func (r *preRun) writeParts() (err error) {
	if len(r.partsFallback) > 0 { // the header of each doc judged in parts records when
		_ = os.Remove(filepath.Join(r.runDir, "in", "fallback.yaml"))
		err = intent.Write(filepath.Join(r.runDir, "in", "fallback.yaml"), append(r.fallback, r.partsFallback...))
	}
	if len(r.inParts) > 0 { // their fixes are judged as fixes in parts: `checked` stays
		err = errors.Join(err, writeYAML(filepath.Join(r.runDir, "in", "in-parts.yaml"), r.inParts))
	}
	if len(r.vouchedInParts) > 0 { // the engine's own patch moves their `checked` (#482)
		err = errors.Join(err, writeYAML(filepath.Join(r.runDir, "in", vouchedFile), r.vouchedInParts))
	}
	return err
}

// rewriteWaits tells whether a rewrite's merge request waits for review: it
// is not asked again, the next one goes (#356). Said beside the findings it
// would resolve, unless an earlier round of this run proposed it.
func (r *preRun) rewriteWaits(key string, resolves func(verdict.Finding) bool) bool {
	task, waits, earlier := r.wait.holds(key)
	note := "\n(its merge request, workline/documentalist/" + task + ", waits for review: not asked again until it is merged or closed)"
	for i := range r.findings {
		if waits && !earlier && resolves(r.findings[i]) && !strings.HasSuffix(r.findings[i].Message, note) {
			r.findings[i].Message += note
		}
	}
	return waits
}

// askRewrite asks, when gardening with nothing else asked, one rewrite:
// merge a repeated passage (two copies drift apart), else weigh the doc
// most past its size for its reader (in a round of its own if another task
// comes first). Never on a merge request or a push.
func (r *preRun) askRewrite() error {
	problems, tree, s, runDir := r.problems, r.tree, r.s, r.runDir
	if r.asksNothing() && r.gardening {
		if d := pickDedupe(problems, r.rewriteWaits); d != nil {
			r.task = writeDedupeTask(d, problems, tree)
			if err := writeYAML(filepath.Join(runDir, "in", "dedupe.yaml"), d); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(runDir, "in", "task-kind"), []byte("duplicates\n"), 0o644); err != nil {
				return err
			}
			r.waitATurn(func(f verdict.Finding) bool {
				return f.Rule == "duplicate" && !d.resolves(f) && !strings.Contains(f.Message, "waits for review: not asked again")
			}, dedupeLater)
		}
	}
	if r.gardening && (r.then == "" || r.then == "budget") {
		var chosen *splitTask
		for _, c := range splitCandidates(problems) {
			if leftWhole(tree.Docs[c.Doc]) { // its reason given once, recorded: the next doc goes
				for i := range r.findings {
					if c.resolves(r.findings[i]) && !strings.HasSuffix(r.findings[i].Message, weighedNote) {
						r.findings[i].Message += weighedNote
					}
				}
				continue
			}
			if chosen != nil {
				if !r.rewriteWaits(c.key(), c.resolves) {
					r.waitATurn(c.resolves, splitLater)
				}
				continue
			}
			if r.rewriteWaits(c.key(), c.resolves) {
				continue
			}
			// However large the doc, its task is given: past the role's
			// context budget, the engine reads it in parts.
			t := writeSplitTask(c, problems, tree, s.Budgets)
			if !r.asksNothing() && r.then == "" {
				r.next = "budget" // a doc over its budget, whatever task answers it
				break
			}
			r.task = t
			if err := writeYAML(filepath.Join(runDir, "in", "split.yaml"), c); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(runDir, "in", "task-kind"), []byte("split\n"), 0o644); err != nil {
				return err
			}
			chosen = c
		}
	}
	return nil
}

// A gardening run proposes one merge of a repeated passage and one split:
// a pace of what a person reviews, kept as a guard against a flood of
// merge requests. Each one it leaves is said beside its findings.
const (
	dedupeLater = "\n(merged in a later gardening run: a run proposes one merge of a repeated passage, so each change stays reviewable)"
	splitLater  = "\n(split in a later gardening run: a run proposes one split, so each change stays reviewable)"
)

// waitATurn says note beside each finding of, once.
func (r *preRun) waitATurn(of func(verdict.Finding) bool, note string) {
	for i := range r.findings {
		if of(r.findings[i]) && !strings.HasSuffix(r.findings[i].Message, note) {
			r.findings[i].Message += note
		}
	}
}

// askReader asks, last, the pages the reader checks flagged, read by the
// agent for what a reader would miss or skip (#256): in this round when it
// asks nothing else, else in a round of their own once the others are done.
func (r *preRun) askReader() error {
	runDir := r.runDir
	if r.then != "" { // what the earlier rounds proposed is not proposed again
		_ = os.Remove(filepath.Join(runDir, "in", "fallback.yaml"))
	}
	if r.task == "" && r.partsAsked == 0 && r.gardening && !r.recording {
		var rt *readerTask
		var err error
		if rt, r.task, r.findings, err = readerFor(r.findings, r.tree, r.s, r.wait, r.repo); err != nil {
			return err
		}
		if rt != nil {
			if err := writeYAML(filepath.Join(runDir, "in", "reader.yaml"), rt); err != nil {
				return err
			}
			// Whether the agent answered, as the engine tells it: a
			// fallback written only with an answer that reads.
			file := filepath.Join(runDir, "in", "fallback.yaml")
			fb, err := intent.Read(file)
			if err != nil {
				return err
			}
			if err := intent.Write(file, append(fb, readerRead)); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(runDir, "in", "task-kind"), []byte("reader\n"), 0o644); err != nil {
				return err
			}
			r.readerAsked = true
		}
	}
	if r.gardening && r.next == "" && r.then != "reader" && !r.readerAsked && (r.task != "" || r.partsAsked > 0 || r.recording) && readerWaits(r.findings, r.s, r.tree, r.wait) {
		r.next = "reader"
	}
	return os.WriteFile(filepath.Join(runDir, "in", "then"), []byte(r.next), 0o644) // empty: no round of its own
}

// leaveForNextRound says, in each finding, what became of its doc: judged
// by a person, too large, or left for the engine's next round, which it
// writes in in/more; then the issue for a person, and a draft's count.
func (r *preRun) leaveForNextRound() error {
	s, runDir := r.s, r.runDir
	asked := r.task != "" || r.partsAsked > 0 || r.recording
	var left strings.Builder
	saidOnce := map[string]bool{}
	said := newPersonSaid(r.repo)
	for i := range r.findings {
		if r.adopting || r.then != "" {
			said.unreconsidered() // no doc's line was decided: what was kept stands
			break                 // adoption said itself what it left for the next round; the reader's round leaves nothing
		}
		f := &r.findings[i]
		// Only the docs this run could put before the agent are left for its
		// next round: not those left for gardening, nor those too large.
		var sd *suspectDoc
		switch f.Rule {
		case "suspect":
			sd = r.suspects[f.Where]
		case "due":
			sd = r.propagate[f.Where]
		case "stale":
			sd = r.stale[f.Where]
		}
		if sd != nil && sd.said != "" && !saidOnce[f.Where] { // a record that no longer holds it
			saidOnce[f.Where] = true
			f.Message += "\n" + sd.said
		}
		if sd == nil || r.judged[f.Where] != nil && sd.note == "" {
			if sd != nil {
				said.decide(f.Where)
			}
			continue
		}
		if sd.earlier {
			f.Rule = "" // what the earlier round said of it stands: left out below
			said.keep(f.Where)
			continue
		}
		if sd.note != "" {
			f.Message += "\n" + said.line(f.Where, sd.doc, sd.note)
			if sd.deferred {
				fmt.Fprintf(&left, "%s %s\n", f.Rule, f.Where)
			}
			continue
		}
		if sd.tooLarge && s.JudgeInParts && asked && f.Rule != "due" {
			said.decide(f.Where)
			f.Message += "\n(to be judged in parts in a later round: this round asks something else)"
			fmt.Fprintf(&left, "%s %s\n", f.Rule, f.Where)
			continue
		}
		if sd.tooLarge {
			f.Message += "\n" + said.line(f.Where, sd.doc, "(too large to be put before the agent — the doc with what changed in its sources, or with its sources as they are now: "+personJudges+")")
			continue
		}
		said.decide(f.Where)
		if asked {
			f.Message += "\n(not put before the agent in this round: over ai-max-calls or the task's size, or the round judges docs in parts or writes records)"
			fmt.Fprintf(&left, "%s %s\n", f.Rule, f.Where)
		}
	}
	r.findings = slices.DeleteFunc(r.findings, func(f verdict.Finding) bool {
		return f.Rule == "" || r.then != "" && !slices.Contains(readerShown, f.Rule) && f.Rule != "reader-declined-unread"
	})
	said.keepUndecided()
	if err := said.write(runDir); err != nil {
		return err
	}
	// Once each finding says what became of its doc: those left to a person.
	if i, ok := personIssue(r.findings, r.repo); ok && r.then == "" {
		file := filepath.Join(runDir, "in", "fallback.yaml")
		fallback, err := intent.Read(file)
		if err != nil {
			return err
		}
		if err := intent.Write(file, append(fallback, i)); err != nil {
			return err
		}
	}
	if left.Len() > 0 { // the engine runs another round, once this one is applied
		if err := os.WriteFile(filepath.Join(runDir, "in", "more"), []byte(left.String()), 0o644); err != nil {
			return err
		}
	}
	// A draft (ADR-0050): its agent set aside by the engine, the docs this
	// change made suspect are counted, and judged once it is ready.
	if n := len(r.suspects); n > 0 && os.Getenv("WORKLINE_AI_WAITS") == "ready" {
		docs, are := "docs", "are"
		if n == 1 {
			docs, are = "doc", "is"
		}
		r.findings = append(r.findings, verdict.Finding{Rule: verdict.WaitsForReady, Level: "warn",
			Message: fmt.Sprintf("a draft: %d %s this change made suspect %s judged once it is marked ready", n, docs, are)})
	}
	// A push after ready (ADR-0051): the agent judged this merge request
	// once, at ready; what this push made suspect is listed, for its author
	// and for the docs pull request once merged.
	if n := len(r.suspects); n > 0 && os.Getenv("WORKLINE_AI_WAITS") == "judged-at-ready" {
		docs := "docs"
		if n == 1 {
			docs = "doc"
		}
		r.findings = append(r.findings, verdict.Finding{Rule: "judged-at-ready", Level: "warn",
			Message: fmt.Sprintf("%d %s this change made suspect, listed: the agent judges a merge request once, when it is marked ready", n, docs)})
	}
	return nil
}

// writeTask writes the findings and, when the agent is asked, the task with
// the docs whose sources went whole into it.
func (r *preRun) writeTask() error {
	runDir := r.runDir
	sort.SliceStable(r.findings, func(i, j int) bool { return r.findings[i].Where < r.findings[j].Where })
	if err := writeYAML(filepath.Join(runDir, "in", "findings.yaml"), r.findings); err != nil {
		return err
	}
	if r.task == "" {
		return nil
	}
	if err := readTree(r.repo, runDir, r.task); err != nil { // the project read in a tree at HEAD
		return err
	}
	// The docs whose sources went whole into the task: only theirs may
	// have `checked` moved (ADR-0014). The judge refuses any other move.
	// The others: what their task gave of their sources, and what it
	// did not, for what the run says of them (#120).
	whole, notWhole := []string{}, map[string]readScope{}
	for p := range r.judged {
		var given *suspectDoc
		for _, m := range []map[string]*suspectDoc{r.suspects, r.propagate, r.stale} {
			if sd := m[p]; sd != nil && sd.whole && !sd.tooLarge {
				whole = append(whole, p)
				given = nil
				break
			} else if sd != nil && !sd.tooLarge && given == nil { // too large: judged in parts, said apart
				given = sd
			}
		}
		if given != nil {
			notWhole[p] = given.scope()
		}
	}
	sort.Strings(whole)
	return errors.Join(writeYAML(filepath.Join(runDir, "in", "judged.yaml"), r.judged), writeYAML(filepath.Join(runDir, "in", "read-whole.yaml"), whole),
		writeYAML(filepath.Join(runDir, "in", "read-not-whole.yaml"), notWhole), os.WriteFile(filepath.Join(runDir, "in", "task.md"), []byte(r.task), 0o644))
}

// readHere is where an agent that reads finds the project, a doc too long to be shown among it.
const readHere = "in your working directory, a checkout of the commit judged"

// reading tells an agent that reads files itself (claude) to read the project, whole or in parts (#2307).
func reading() string {
	if agent.ReadsFiles(os.Getenv("WORKLINE_AI")) {
		return "You read the project yourself, " + readHere + ": search it before calling words unbacked; what nothing in it does is contradicted, cited by the code standing where it would happen.\n\n"
	}
	return ""
}

// readTree checks HEAD out once a run, when the task says to read it there: the task's tree, each part named reads it too.
func readTree(repo, runDir, task string, parts ...string) (err error) {
	if !strings.Contains(task, readHere) {
		return nil
	} else if agent.ReadTree(runDir) == "" {
		err = worktree.RunTree(repo, "HEAD", runDir, agent.ReadTreeDir)
	}
	for _, p := range parts {
		dir := filepath.Join(runDir, "parts", p)
		err = errors.Join(err, os.MkdirAll(dir, 0o755), os.WriteFile(agent.TreeAt(dir, agent.ReadTreeDir), []byte(agent.ReadTree(runDir)+"\n"), 0o644))
	}
	return err
}

// personJudges ends the note of a doc no agent can judge: a person does.
const personJudges = "a person judges it: reads it against its sources, then moves `checked`"

// suspectTask writes the question for the agent: each suspect doc, with line
// numbers, what changed in its sources, and the commits its `checked` must
// name once judged. It returns those commits per doc, for the judge.
func suspectTask(suspects map[string]*suspectDoc, s Settings, pl *places, repo string) (string, map[string]map[string]string, error) {
	return docTask(`Kind: suspect

These docs may no longer be true, because something they depend on changed.
For each one, say whether it still is, with a patch: a unified diff with
context lines, whose hunks cite the doc's lines by the numbers shown here.
If the doc is still true, the patch only sets `+"`checked`"+`. If not, it also
fixes what is now wrong, and nothing else.

`, suspects, s, pl, repo)
}

// docTask writes a task putting docs before the agent, each with why it is
// there and what it is judged against, under the header saying the kind.
func docTask(header string, suspects map[string]*suspectDoc, s Settings, pl *places, repo string) (string, map[string]map[string]string, error) {
	header += citeTask + reading() // a reader reads the project, a checkout of HEAD, beside the docs shown (#2307)
	maxDocs := s.AIMaxCalls
	var b strings.Builder
	b.WriteString(header)
	judged := map[string]map[string]string{}
	files, err := trackedFiles(repo)
	if err != nil {
		return "", nil, err
	}
	for _, p := range slices.Sorted(maps.Keys(suspects)) {
		if maxDocs > 0 && len(judged) >= maxDocs {
			break
		}
		sd := suspects[p]
		content, err := os.ReadFile(filepath.Join(repo, p))
		if err != nil {
			return "", nil, err
		}
		// A doc too long to share a task with its sources is read where it
		// lies by an agent that reads, never left to a person for its length.
		shown := len(numberedDoc(p, string(content)))
		byName := agent.ReadsFiles(os.Getenv("WORKLINE_AI")) && shown > readingChars*3/4 &&
			(sd.tooLarge || len(header)+shown+len(strings.Join(sd.evidence, "\n")) > taskChars(s))
		if sd.tooLarge && !byName || sd.note != "" {
			continue // a person judges it, or it is judged in parts
		}
		sd.tooLarge, sd.whole = false, sd.whole && !byName
		want := map[string]string{}
		var short []string
		names := slices.Sorted(maps.Keys(sd.doc.Checked))
		for _, n := range names {
			where, err := pl.get(n)
			if err != nil {
				return "", nil, err
			}
			full, err := gitcmd.Trimmed(where.dir, "rev-parse", where.rev)
			if err != nil {
				return "", nil, err
			}
			want[n] = full
			if n == "" {
				short = append(short, full[:7])
			} else {
				short = append(short, n+": "+full[:7])
			}
		}
		checked := "checked: " + strings.Join(short, "")
		if len(names) > 1 || (len(names) == 1 && names[0] != "") {
			checked = "checked: {" + strings.Join(short, ", ") + "}"
		}
		var entry strings.Builder
		if sd.whole {
			fmt.Fprintf(&entry, "## %s\n\nIf you vouch for every sentence it keeps, your patch sets `%s`: the commit this doc is judged against now, not the commit that changed a source.", p, checked)
			if full := want[""]; full != "" {
				fmt.Fprintf(&entry, " If you cannot, it leaves `checked` as it is and sets `judged: %s` instead.", full[:7])
			}
		} else {
			// Not every source could be given whole: nobody can vouch for
			// the doc from this task, so `checked` stays (ADR-0014).
			fmt.Fprintf(&entry, "## %s\n\nNot every source of this doc could be given whole in this task, so `checked` cannot move: your patch fixes what you find wrong, leaves `checked` as it is", p)
			if full := want[""]; full != "" {
				fmt.Fprintf(&entry, " and sets `judged: %s`, the commit it is judged at", full[:7])
			}
			entry.WriteString(". A person reads it against its sources, then moves `checked`.")
		}
		entry.WriteString("\n\nWhy it is here:\n\n")
		for _, w := range sd.why {
			fmt.Fprintf(&entry, "- %s\n", strings.ReplaceAll(w, "\n", "\n  "))
		}
		// Line counts the engine counted (ADR-0014, step 2): told, so the
		// agent neither vouches for them nor counts them itself.
		if off := countsOff(repo, files, sd.doc, string(content)); len(off) > 0 {
			entry.WriteString("\nLine counts this doc states wrong, counted by the engine in the files as they are now. Bring each to the engine's number: that change needs no `claim`, the engine's count being the evidence (a count is not words a file holds, so it cannot be quoted from one). `checked` cannot move while one stands.\n\n")
			for _, c := range off {
				fmt.Fprintf(&entry, "- %s\n", c.message())
			}
		}
		if isAuthority(s, p) {
			fmt.Fprintf(&entry, "\nThis doc is an authority (`truth: doc`): the code follows it, not the reverse. Do not change what it says. "+
				"If the code now disagrees with it, return an `issue` titled %q, saying where they disagree and quoting both; "+
				"your patch then only sets %s, the disagreement being tracked by the issue.\n", "The code disagrees with "+p, map[bool]string{true: "`checked` and `verified`", false: "`judged`"}[sd.whole])
		}
		for _, e := range sd.evidence {
			entry.WriteString("\n" + e + "\n")
		}
		if byName {
			fmt.Fprintf(&entry, "\nThe doc is too long to be shown here: read `%s` whole %s, and its sources there; your hunks cite its lines by their numbers in that file.\n\n", p, readHere)
		} else {
			entry.WriteString("\nThe doc as it is now, with its line numbers:\n\n```\n")
			for i, l := range strings.Split(strings.TrimSuffix(string(content), "\n"), "\n") {
				fmt.Fprintf(&entry, "%4d | %s\n", i+1, l)
			}
			entry.WriteString("```\n\n")
		}
		// One reading a task (ADR-0014): a doc that would take the task past
		// what a reading holds waits for the next round, never cut from its
		// sources by the engine's parts. A doc alone past it is given still:
		// the engine reads it in parts, and Post then moves no `checked`.
		if len(judged) > 0 && b.Len()+entry.Len() > taskChars(s) {
			break
		}
		b.WriteString(entry.String())
		judged[p] = want
	}
	if len(judged) == 0 {
		return "", nil, nil
	}
	return b.String(), judged, nil
}

// Post judges the agent's patches, then turns the findings into a verdict.
// Suspect and pending docs are reported for a person, unless a patch handled
// them; a source that could not be judged, or a check that could not run,
// blocks, on a pull request too, where all else is only said.
func Post(runDir, repo string) int {
	var findings []verdict.Finding
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "findings.yaml")); err == nil {
		if err := yaml.Unmarshal(data, &findings); err != nil {
			return fail(err)
		}
	}
	intents, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		return fail(err)
	}
	judged := map[string]map[string]string{}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "judged.yaml")); err == nil {
		if err := yaml.Unmarshal(data, &judged); err != nil {
			return fail(err)
		}
	}
	// The docs whose sources all went whole into the task; a file missing
	// means none did: `checked` moves for no doc (ADR-0014).
	whole := map[string]bool{}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "read-whole.yaml")); err == nil {
		var paths []string
		if err := yaml.Unmarshal(data, &paths); err != nil {
			return fail(err)
		}
		for _, p := range paths {
			whole[p] = true
		}
	}
	// The engine read the task in parts, past the role's context budget:
	// no one call read a doc against all its sources, so `checked` moves
	// for none (ADR-0014). Such a doc stays in whole, false: its sources
	// were given whole, in a task read in parts.
	_, err = os.Stat(filepath.Join(runDir, "out", "task-in-parts.md"))
	taskInParts := err == nil
	if taskInParts {
		for p := range whole {
			whole[p] = false
		}
	}
	// What the others were given, and not given: "nothing found wrong" is
	// said of what was read, never of the rest (#120).
	notWhole := map[string]readScope{}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "read-not-whole.yaml")); err == nil {
		if err := yaml.Unmarshal(data, &notWhole); err != nil {
			return fail(err)
		}
	}
	readOf := func(p string) string {
		if given, ok := whole[p]; given {
			return ""
		} else if ok {
			return readInParts
		}
		if r, ok := notWhole[p]; ok {
			return r.String()
		}
		return readUnrecorded
	}
	var s Settings
	if err := jsonfile.Read(filepath.Join(runDir, "in", "settings.json"), &s); err != nil {
		return fail(err)
	}
	useRecords(s)
	useLanguage(s)
	if err := useVersions(s); err != nil {
		return fail(err)
	}
	fallback, err := intent.Read(filepath.Join(runDir, "in", "fallback.yaml"))
	if err != nil {
		return fail(err)
	}
	var refused, reported, withheld []verdict.Finding
	var weighed weighing // past an indicator: said, and put to the judge
	var judgedFix *judgedFixes
	var readerOutcome map[string]string   // the pages read for their reader (#256), and what became of each
	var readerClaims map[string][]claim   // what a reader would miss or skip, by page
	inParts := map[string]string{}        // the docs judged in parts, by the commit they were judged at
	vouchedInParts := map[string]string{} // of them, those whose `checked` the engine moves (#482)
	if data, err := os.ReadFile(filepath.Join(runDir, "in", vouchedFile)); err == nil {
		if err := yaml.Unmarshal(data, &vouchedInParts); err != nil {
			return fail(err)
		}
	}
	// Only while the engine's own patch moving it is to be applied: a set
	// of proposals refused whole takes it out, and the doc stays listed.
	for p := range vouchedInParts {
		if !slices.ContainsFunc(intents, func(in intent.Intention) bool {
			return in.Kind == "patch" && isFallback(in, fallback) && slices.Contains(intent.PatchFiles(in.Value), p)
		}) {
			delete(vouchedInParts, p)
		}
	}
	patched, partly := map[string]bool{}, map[string]bool{}
	resolved := map[string]bool{}  // "rule where" of budget problems a split patch resolves
	var sizeDoc *splitTask         // the doc that seems too big, when it is the task
	var sizeSaid string            // why the agent left it whole, or changed it, in its notes
	var sizeLeft map[string]string // "rule where" of its sizes the patch accepted leaves it past, as they stand once it is applied
	sizePatched := false           // the agent answered its size with a patch
	var mergedPair []string        // the two docs a duplicates patch merged
	// A task moving text between docs judges the agent's patches as git
	// applies them, their hunks placed by the engine (placedPatches), and
	// the engine applies them so once none is refused (#592).
	var asPlaced []intent.Intention
	placedFor := func() ([]intent.Intention, error) {
		p, changed, err := placedPatches(repo, s, intents, fallback)
		if changed {
			asPlaced = p
		}
		return p, err
	}
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "split.yaml")); err == nil {
		var c splitTask
		if err := yaml.Unmarshal(data, &c); err != nil {
			return fail(err)
		}
		placedIn, err := placedFor()
		if err != nil {
			return fail(err)
		}
		if refused, weighed, sizeLeft, err = judgeSplit(repo, s, &c, placedIn, fallback); err != nil {
			return fail(err)
		}
		sizePatched = proposedPatch(intents, fallback)
		for _, k := range c.Keys {
			_, left := sizeLeft[k]
			resolved[k] = len(refused) == 0 && sizePatched && !left
		}
		sizeDoc, sizeSaid = &c, notesSaid(intents, fallback, c.Doc)
	} else if data, err := os.ReadFile(filepath.Join(runDir, "in", "reader.yaml")); err == nil {
		// The pages read for their reader: what the agent answers never
		// blocks; what cannot be checked is withheld, said (#256).
		var r readerTask
		if err := yaml.Unmarshal(data, &r); err != nil {
			return fail(err)
		}
		if readerAnswered(intents) {
			j, err := judgeReader(repo, &r, intents, fallback)
			if err != nil {
				return fail(err)
			}
			intents, withheld, readerOutcome, readerClaims = j.intents, j.withheld, j.outcome, j.claims
			if err := writeIntents(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
				return fail(err)
			}
		}
	} else if data, err := os.ReadFile(filepath.Join(runDir, "in", "dedupe.yaml")); err == nil {
		var d dedupeTask
		if err := yaml.Unmarshal(data, &d); err != nil {
			return fail(err)
		}
		placedIn, err := placedFor()
		if err != nil {
			return fail(err)
		}
		if refused, weighed, err = judgeDedupe(repo, s, &d, placedIn, fallback); err != nil {
			return fail(err)
		}
		if len(refused) == 0 && proposedPatch(intents, fallback) {
			mergedPair = d.Docs
		}
	} else {
		kind, _ := os.ReadFile(filepath.Join(runDir, "in", "task-kind"))
		if strings.TrimSpace(string(kind)) == "sources" {
			refused, patched, err = judgeSources(repo, s, judged, intents, fallback)
		} else {
			if data, err := os.ReadFile(filepath.Join(runDir, "in", "in-parts.yaml")); err == nil {
				if err := yaml.Unmarshal(data, &inParts); err != nil {
					return fail(err)
				}
			}
			var partial map[string][]partialCite // what the parts judged partial (#467)
			if data, err := os.ReadFile(filepath.Join(runDir, "in", partialFile)); err == nil {
				if err := yaml.Unmarshal(data, &partial); err != nil {
					return fail(err)
				}
			}
			var j patchJudgement
			j, err = judgePatches(repo, s, judged, inParts, partial, whole, intents, fallback, strings.TrimSpace(string(kind)) == "propagate")
			refused, patched, partly, judgedFix, reported, withheld, weighed = j.refused, j.patched, j.partly, j.fix, j.reported, j.withheld, j.weighed
			// The patches narrowed to what holds are what the engine applies
			// (ADR-0014, step 4).
			if err == nil && len(refused) == 0 && j.intents != nil {
				intents = j.intents
				err = writeIntents(filepath.Join(runDir, "out", "intentions.yaml"), intents)
			}
		}
		if err != nil {
			return fail(err)
		}
	}
	if len(refused) == 0 && asPlaced != nil {
		intents = asPlaced
		if err := writeIntents(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
			return fail(err)
		}
	}
	// A doc left whole, its reason said: its header records the body it
	// was weighed as, so that the next gardening weighs the next doc, and
	// this one again once it changes.
	if len(refused) == 0 && sizeDoc != nil && !sizePatched && sizeSaid != "" {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(sizeDoc.Doc)))
		if err != nil {
			return fail(err)
		}
		was := string(data)
		d, err := unifiedDiff(sizeDoc.Doc, was, withHeaderRecord(was, weighedKey, readerHash(was)), 3)
		if err != nil {
			return fail(err)
		}
		intents = append(intents, intent.Intention{Kind: "patch", Value: d})
		if err := writeIntents(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
			return fail(err)
		}
	}
	// A comment given as the only reason for a fix is reported for a person,
	// whatever the agent answers when asked again (ADR-0014, step 2): kept
	// beside the run's answers until the run ends.
	commentsFile := filepath.Join(runDir, "out", "comments-disagree.yaml")
	var comments []verdict.Finding
	if data, err := os.ReadFile(commentsFile); err == nil {
		if err := yaml.Unmarshal(data, &comments); err != nil {
			return fail(err)
		}
	}
	if len(reported) > 0 {
		comments = sortedFindings(append(comments, reported...))
		if err := writeYAML(commentsFile, comments); err != nil {
			return fail(err)
		}
	}
	if len(refused) > 0 {
		// Only the refusals: they are what the agent is asked again with, and
		// the docs they name are the suspect ones.
		v := verdict.Verdict{Status: verdict.Block, Summary: "the proposed patch was refused", Findings: refused}
		if err := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &v); err != nil {
			return fail(err)
		}
		return 1
	}
	// A doc judged in parts whose fix changed nothing of what they found:
	// what they found is said for a person, where they read it (#2197).
	open, err := openInParts(runDir, inParts, judged, judgedFix)
	if err != nil {
		return fail(err)
	}
	if len(open) > 0 {
		sayOpenInIssue(intents, open)
		if err := writeIntents(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
			return fail(err)
		}
	}
	// On a person's merge request, a doc whose patch only records when it
	// was judged gets no commit: its record goes to the documentalist's
	// comment (ADR-0013, amended 2026-10-17).
	var keptDocs map[string]bool
	keptIn, err := readKeptInput(runDir)
	if err != nil {
		return fail(err)
	}
	if taskKind, _ := os.ReadFile(filepath.Join(runDir, "in", "task-kind")); keptIn.Keep && onPersonsMergeRequest() &&
		(strings.TrimSpace(string(taskKind)) == "" || strings.TrimSpace(string(taskKind)) == "suspect") {
		if intents, keptDocs, err = keepRecords(repo, keptIn, intents, fallback, judged, inParts, judgedFix); err != nil {
			return fail(err)
		}
		if keptDocs != nil {
			if err := writeIntents(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
				return fail(err)
			}
		}
	}
	blocking := 0
	var unrun []string // on a pull request, the rules of the checks that did not run
	var kept []verdict.Finding
	said := map[string]bool{}
	for _, f := range findings {
		if i := strings.Index(f.Message, checkedMovesTo); i >= 0 && vouchedInParts[f.Where] == "" {
			// The engine's patch is not applied: a set of proposals refused
			// whole takes it out.
			f.Message = f.Message[:i] + "every line stating something supported by its sources, but the engine's patch moving `checked` is not among what this run applies (a set of proposals refused whole takes it out), so it stays: a person reads it whole, then moves `checked`)"
		}
		if _, ok := inParts[f.Where]; ok && strings.Contains(f.Message, partsFixAsked) {
			// What the fix call made of what the parts found, now known.
			if n := judgedFix.placesSaid(f.Where); n != "" {
				f.Message = strings.Replace(f.Message, partsFixAsked, "what they found wrong is fixed in this run, in "+n, 1)
			} else {
				f.Message = openSaid(f.Message, open[f.Where], !said[f.Where+" open"])
				said[f.Where+" open"] = true
			}
		}
		if v, ok := patched[f.Where]; ok && !v && (f.Rule == "suspect" || f.Rule == "stale") {
			f.Level = "" // judged, its header says when: a person's now, as one judged in parts
			if !said[f.Where] {
				said[f.Where] = true
				// A move of `checked` withheld over the answer's own note,
				// and nothing else: not a fix refused, a doc its note doubts.
				f.Message += "\n" + notVouched(judgedFix.placesSaid(f.Where), partly[f.Where] && !onlyDoubted(withheld, f.Where), readOf(f.Where))
				if keptDocs[f.Where] {
					f.Message += "\n(its record is kept in the documentalist's comment on this merge request: nothing committed for it)"
				}
			}
		}
		if (f.Rule == "suspect" || f.Rule == "stale" || f.Rule == "due" || f.Rule == "no-sources") && (patched[f.Where] || vouchedInParts[f.Where] != "") || resolved[f.Rule+" "+f.Where] ||
			f.Rule == "duplicate" && len(mergedPair) == 2 && slices.Contains(mergedPair, f.Where) && strings.Contains(f.Message, " "+otherOf(mergedPair, f.Where)+" ") {
			continue // judged and patched, or split, in this run
		}
		if judgedFix.countFixed(f) {
			f.Message += " (fixed in this run)"
		}
		if key := f.Rule + " " + f.Where; sizeDoc != nil && slices.Contains(sizeDoc.Keys, key) {
			switch now, left := sizeLeft[key]; {
			case sizePatched && left:
				f.Message += "\n(weighed in this run's merge request, which leaves it past this size; once applied, still: " + now + ")"
			case sizePatched:
				f.Message += "\n(weighed in this run's merge request, which leaves it past this size)"
			case sizeSaid != "":
				f.Message += "\nLeft as it is, the agent's judgement: " + sizeSaid
			case os.Getenv("WORKLINE_AGENT_ANSWERED") == "true":
				f.Message += "\nLeft as it is: the agent gave no reason, and is asked again at the next gardening"
			}
		}
		switch {
		case f.Level == "block" && informs() && notRun[f.Rule]:
			if !slices.Contains(unrun, f.Rule) {
				unrun = append(unrun, f.Rule)
			}
			f.Level = ""
		case f.Level == "block" && informs():
			f.Level, f.Message = "warn", f.Message+"; "+informsSaid
		case f.Level == "block":
			blocking++
			f.Level = ""
		}
		kept = append(kept, f)
	}
	// A version the fixes replace, still said beside them: reported, for a
	// person (ADR-0014, step 2).
	if judgedFix != nil {
		kept = append(kept, valuesLeft(judgedFix.fixes, judgedFix.after, judgedFix.files, func(p string) string {
			data, _ := os.ReadFile(filepath.Join(repo, filepath.FromSlash(p)))
			return string(data)
		})...)
	}
	kept = append(kept, judgedFix.exampleFindings()...)
	kept = append(kept, withheld...)
	kept = append(kept, weighed.said...)
	kept = append(kept, comments...)
	if proposedPatch(intents, fallback) || len(fallback) > 0 {
		outcome := outcomes(judged, inParts, vouchedInParts, patched, partly, judgedFix, readOf)
		for p, found := range open {
			outcome[p] = "judged in parts; " + partsLeftOpen + foundList(found, "  ")
		}
		if readerOutcome != nil {
			outcome = readerOutcome
		}
		switch {
		case sizeDoc != nil && sizePatched && sizeSaid != "":
			outcome[sizeDoc.Doc] = sizeSaid
		case sizeDoc != nil && sizeSaid != "":
			outcome[sizeDoc.Doc] = "left whole, the agent's judgement: " + sizeSaid
		}
		mr := mergeRequest(runDir, judged, inParts, proposedPatch(intents, fallback), withheld, outcome)
		if list := readerList(readerClaims); list != "" {
			mr["body"] = strings.Replace(mr["body"], "\nRunning the same task", "\nWhat a reader would miss or skip, as the agent read the pages:\n\n"+list+"\nRunning the same task", 1)
		}
		if err := writeYAML(filepath.Join(runDir, "out", "merge-request.yaml"), mr); err != nil {
			return fail(err)
		}
	}
	v := verdict.Verdict{Status: verdict.Pass, Findings: kept}
	// Nothing of the answer was refused: what blocks — a check that could
	// not run — is not the answer's, and asking the agent again would
	// change none of it.
	switch {
	case len(unrun) > 0:
		// A check that did not run is no information: on a pull request,
		// where the rest is only said, it blocks, named. The rest is
		// warned, so that a project's enforcement lowers the block as any
		// block (verdict.Enforce): a finding at no level would hold it.
		v.Status, v.Summary, v.Final = verdict.Block, "some docs checks could not run ("+strings.Join(unrun, ", ")+") — see the findings", true
		for i, f := range kept {
			if f.Level == "" && !notRun[f.Rule] {
				kept[i].Level = "warn"
			}
		}
	case blocking > 0:
		v.Status, v.Summary, v.Final = verdict.Block, "some sources could not be judged, or some checks could not run", true
	case len(intents) > 0:
		v.Summary = "docs updated"
	case slices.ContainsFunc(kept, func(f verdict.Finding) bool { return f.Rule == verdict.WaitsForReady }):
		v.Summary = "a draft: the docs it made suspect are judged once it is marked ready — see the findings"
	case len(kept) > 0:
		v.Summary = "docs to check — see the findings"
	default:
		v.Summary = "docs are up to date"
	}
	if c, ok, err := personComment(runDir); err != nil {
		return fail(err)
	} else if ok && v.Status == verdict.Pass {
		// What was said of the docs left to a person, kept for the next head.
		if err := writeIntents(filepath.Join(runDir, "out", "intentions.yaml"), append(intents, c)); err != nil {
			return fail(err)
		}
	}
	if v.Status == verdict.Pass {
		// What crossed an indicator, put to the judge once this passes.
		if err := weighed.ask(runDir); err != nil {
			return fail(err)
		}
	}
	if err := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &v); err != nil {
		return fail(err)
	}
	if v.Status == verdict.Block {
		return 1
	}
	return 0
}

// informs says the run is on a pull request, where the documentalist
// lists what it finds and never blocks (decision 13 of
// docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md): a
// pull request owes no docs (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md, cut 3).
// What would block elsewhere is said as a warning, but a check that could
// not run (notRun, or a step of Pre failing), which is no information:
// never a pass (principle 12), it blocks, named. A push from a person's
// machine still blocks on all of it.
func informs() bool { return os.Getenv("WORKLINE_EVENT") == "merge-request" }

// notRun are the rules of a check that could not run: on a pull request
// they block the run, where any other finding is only said.
var notRun = map[string]bool{
	"shallow-clone": true, "unknown": true, "derive-unknown": true,
	"derive-failed": true, "setting-missing": true,
}

// informsSaid ends a warning that blocks on another event.
const informsSaid = "said, not blocking: on a pull request the documentalist informs"

func edge(s Settings, from, to string) string {
	for _, e := range s.Propagation {
		if match(e.From, from) && match(e.To, to) {
			if e.When == "release" { // the documentalist no longer runs there (ADR-0051): gardening
				return "schedule"
			}
			return e.When
		}
	}
	return ""
}

func hasPending(f []verdict.Finding, where string) bool {
	for _, x := range f {
		if x.Rule == "pending" && x.Where == where {
			return true
		}
	}
	return false
}

// loadTree reads the docs the role looks after — the Markdown files matching
// the docs globs, and the agents' entry points at the root — and lists every
// tracked file.
func loadTree(repo string, globs []string) (Tree, error) {
	t := Tree{Docs: map[string]string{}, Files: map[string]bool{}}
	files, err := gitcmd.Paths(repo, "ls-files")
	if err != nil {
		return t, err
	}
	for _, f := range files {
		t.Files[f] = true
		isAgentFile := false
		for _, a := range rootAgentFiles {
			isAgentFile = isAgentFile || f == a
		}
		if !isAgentFile && (!strings.HasSuffix(f, ".md") || !matchAny(globs, f)) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(repo, f))
		if os.IsNotExist(err) {
			continue // deleted in the working tree
		}
		if err != nil {
			return t, err
		}
		t.Docs[f] = string(data)
	}
	return t, nil
}

// trackedFiles lists the files the repository tracks.
func trackedFiles(repo string) (map[string]bool, error) {
	out := map[string]bool{}
	files, err := gitcmd.Paths(repo, "ls-files")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		out[f] = true
	}
	return out, nil
}

// trackedDocs lists the docs that declare their sources.
func trackedDocs(t Tree, globs []string) ([]*docmark.Doc, error) {
	paths := make([]string, 0, len(t.Docs))
	for p := range t.Docs {
		if matchAny(globs, p) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var docs []*docmark.Doc
	for _, p := range paths {
		d, err := docmark.ParseDoc(p, []byte(t.Docs[p]))
		if err != nil {
			return nil, err
		}
		if d != nil {
			docs = append(docs, d)
		}
	}
	return docs, nil
}

// rangeFiles returns the files the commits of the run's `range` input
// touched; ranged is false when the run was given no range.
func rangeFiles(runDir, repo string) (touched map[string]bool, ranged bool, err error) {
	data, err := os.ReadFile(filepath.Join(runDir, "in", "input", "range"))
	if os.IsNotExist(err) || err == nil && strings.TrimSpace(string(data)) == "" {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	// A merge's own changes too (--cc): what it holds that neither parent
	// does, never what it brings from the other side. Read with -z:
	// `/<hash>`, then its files: a commit's first after a newline, a
	// merge's after an empty field. No path git stores starts with `/`,
	// so no file reads as a commit.
	out, err := gitcmd.Output(repo, append([]string{"log", "-z", "--name-only", "--cc", "--format=/%H"}, gitrange.Args(string(data))...)...)
	if err != nil {
		return nil, false, err
	}
	fields := strings.Split(out, "\x00")
	// A doc whose commits changed only its header, who checked it, is not
	// touched: what the docs following it say did not change.
	touched = map[string]bool{}
	commit, first := "", false
	for _, f := range fields {
		if strings.HasPrefix(f, "/") {
			commit, first = f[1:], true
			continue
		}
		if first {
			first = false
			if f == "" { // a merge: its files follow
				continue
			}
			f = strings.TrimPrefix(f, "\n")
		}
		switch {
		case f == "" || touched[f]:
		case strings.HasSuffix(f, ".md"):
			before, err1 := gitcmd.Trimmed(repo, "show", commit+"^:"+f)
			after, err2 := gitcmd.Trimmed(repo, "show", commit+":"+f)
			touched[f] = err1 != nil || err2 != nil || body(before) != body(after)
		default:
			touched[f] = true
		}
	}
	return touched, true, nil
}

// rangeOf is the range of commits the run was given.
func rangeOf(runDir string) string {
	data, _ := os.ReadFile(filepath.Join(runDir, "in", "input", "range"))
	return strings.TrimSpace(string(data))
}

// addedFiles returns the files the commits of the range rng added.
func addedFiles(rng, repo string) (map[string]bool, error) {
	files, err := gitcmd.Paths(repo, append([]string{"log", "--diff-filter=A", "--name-only", "--format="}, gitrange.Args(rng)...)...)
	if err != nil {
		return nil, err
	}
	added := map[string]bool{}
	for _, f := range files {
		added[f] = true
	}
	return added, nil
}

// touches says whether one of the files is path, or under it.
func touches(files map[string]bool, path string) bool {
	dir := strings.TrimSuffix(path, "/")
	for f, yes := range files {
		if yes && (f == dir || strings.HasPrefix(f, dir+"/")) {
			return true
		}
	}
	return false
}

// undocumented reports, by folder, the files matching the documented globs
// that no doc names in its sources: those the commits add, given a range,
// else all of them.
func undocumented(t Tree, docs []*docmark.Doc, globs []string, added map[string]bool, ranged bool) []verdict.Finding {
	if len(globs) == 0 {
		return nil
	}
	var sources []string
	for _, d := range docs {
		for _, src := range d.Sources {
			if name, path, _ := splitSource(src); name == "" {
				sources = append(sources, strings.TrimSuffix(path, "/"))
			}
		}
	}
	byDir := map[string][]string{}
	for f := range t.Files {
		if ranged && !added[f] || !matchAny(globs, f) {
			continue
		}
		covered := false
		for _, s := range sources {
			covered = covered || f == s || strings.HasPrefix(f, s+"/")
		}
		if !covered {
			byDir[filepath.Dir(f)] = append(byDir[filepath.Dir(f)], filepath.Base(f))
		}
	}
	var out []verdict.Finding
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		files := byDir[d]
		sort.Strings(files)
		out = append(out, verdict.Finding{Rule: "undocumented", Where: d,
			Message: fmt.Sprintf("no doc names these in its sources, so no doc goes wrong when they change: %s; add them to the sources of the doc that describes them, or write one", strings.Join(files, ", "))})
	}
	return out
}

// docTouched says whether the commits touched one of the doc's own sources.
// Such a doc is judged whole, every changed source with it: moving
// `checked` vouches for all of them.
func docTouched(d *docmark.Doc, touched map[string]bool) bool {
	for _, src := range d.Sources {
		if name, path, _ := splitSource(src); name == "" && touches(touched, path) {
			return true
		}
	}
	return false
}

// hasSuspect says whether a doc is reported suspect already.
func hasSuspect(f []verdict.Finding, where string) bool {
	for _, x := range f {
		if x.Rule == "suspect" && x.Where == where {
			return true
		}
	}
	return false
}

// Coverage sorts the docs under the docs globs: those declaring their
// sources, which alone can be found suspect; those declaring none
// (`sources: []`), a decision record or a generated doc; and those declaring
// nothing.
func Coverage(repo string, globs []string) (tracked, none, untracked []string, err error) {
	t, err := loadTree(repo, globs)
	if err != nil {
		return nil, nil, nil, err
	}
	for p, content := range t.Docs {
		if !matchAny(globs, p) {
			continue
		}
		declared, sources := declaresSources(content)
		switch {
		case len(sources) > 0:
			tracked = append(tracked, p)
		case declared:
			none = append(none, p)
		default:
			untracked = append(untracked, p)
		}
	}
	sort.Strings(tracked)
	sort.Strings(none)
	sort.Strings(untracked)
	return tracked, none, untracked, nil
}

// declaresSources says whether a doc's header has a `sources` key, even an
// empty one, and what it lists. A header that does not parse declares nothing.
func declaresSources(content string) (bool, []string) {
	block, n := docmark.Header(content)
	if n == 0 {
		return false, nil
	}
	var fm struct {
		Sources *[]string `yaml:"sources"`
	}
	if yaml.Unmarshal([]byte(block), &fm) != nil || fm.Sources == nil {
		return false, nil
	}
	return true, *fm.Sources
}

func matchAny(globs []string, path string) bool {
	for _, g := range globs {
		if match(g, path) {
			return true
		}
	}
	return false
}

func match(glob, path string) bool { return pathglob.Match(glob, path) }

// lastCommit is the last commit that changed path; empty when there is none,
// as on a branch with no commit yet (an empty history, not an error).
func lastCommit(dir, path string) (string, error) {
	out, err := gitcmd.Trimmed(dir, "log", "-1", "--format=%H", "--", path)
	if err != nil && branchUnborn(dir) {
		return "", nil
	}
	return out, err
}

// branchUnborn is true when HEAD names a branch that holds no commit yet. It
// asks git's plumbing, never its message, which is translated by locale.
func branchUnborn(dir string) bool {
	ref, err := gitcmd.Trimmed(dir, "symbolic-ref", "-q", "HEAD")
	if err != nil || ref == "" {
		return false
	}
	// --quiet: a ref that is absent exits 1 with nothing said; one that
	// exists but is broken says why.
	_, err = gitcmd.Trimmed(dir, "show-ref", "--verify", "--quiet", ref)
	var e *gitcmd.Error
	return errors.As(err, &e) && strings.TrimSpace(e.Stderr) == ""
}

// gitIn runs git with stdin.
func gitIn(dir, stdin string, args ...string) (string, error) {
	out, err := gitcmd.Cmd{Dir: dir, Args: args, Stdin: strings.NewReader(stdin)}.Output()
	return strings.TrimSpace(out), err
}

// zeroContextDiff is the diff from old to now of the file at path, with no
// line of context: it applies wherever those lines still read as they did.
func zeroContextDiff(path, old, now string) (string, error) {
	return unifiedDiff(path, old, now, 0)
}

// unifiedDiff is the diff from old to now of the file at path, with that
// many lines of context; empty when they are the same.
func unifiedDiff(path, old, now string, context int) (string, error) {
	dir, err := os.MkdirTemp("", "workline-diff-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	for side, content := range map[string]string{"a": old, "b": now} {
		file := filepath.Join(dir, side, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			return "", err
		}
	}
	cmd := exec.Command("git", "-c", "core.quotePath=off", "diff", "--no-index", "--no-prefix", "--no-color", fmt.Sprintf("-U%d", context), "a/"+path, "b/"+path)
	cmd.Dir = dir
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		err = nil // the files differ, as they should
	}
	return string(out), err
}

// writeIntents writes a set of intentions, an empty one as such.
func writeIntents(path string, in []intent.Intention) error {
	if len(in) == 0 {
		return os.WriteFile(path, []byte("[]\n"), 0o644)
	}
	return intent.Write(path, in)
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func writeYAML(path string, v any) error {
	data, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "documentalist:", err)
	return 99
}

// withExternalLinks replaces the count of links to other sites with what
// lychee finds of them; without lychee, the count says it is missing.
func withExternalLinks(repo string, tree Tree, problems []Problem) ([]Problem, error) {
	docs := make([]string, 0, len(tree.Docs))
	for p := range tree.Docs {
		docs = append(docs, p)
	}
	found, ok, err := ExternalLinks(repo, docs)
	if err != nil {
		return nil, err
	}
	var out []Problem
	for _, p := range problems {
		if p.Rule != "links-not-checked" {
			out = append(out, p)
		} else if !ok {
			p.Message = fmt.Sprintf("%d link(s) to other sites not checked: lychee is not installed; to install it: %s", p.Size, tools.Lookup("lychee").Install())
			out = append(out, p)
		}
	}
	return append(out, found...), nil
}

// isAuthority says whether the code follows this doc (settings.truth.doc):
// when they disagree, an issue is opened, and the doc is never rewritten.
func isAuthority(s Settings, path string) bool {
	return matchAny(s.Truth.Doc, path)
}

// checklist is the comment that lists, on a merge request run without an
// agent, the docs a person must read again: one comment, edited on each run.
// A doc leaves it when its `checked` moves; with none left, the comment says
// so, and none is opened when there never was one. Not on a draft whose
// agent waits for it to be ready (ADR-0050): the agent judges them then,
// no person is asked to.
func checklist(findings []verdict.Finding) (intent.Intention, bool) {
	if os.Getenv("WORKLINE_AI") != "none" || os.Getenv("WORKLINE_AI_WAITS") != "" || !strings.HasPrefix(os.Getenv("WORKLINE_TARGET"), "merge-request:") {
		return intent.Intention{}, false
	}
	var now, later strings.Builder
	for _, f := range findings {
		why, rest, _ := strings.Cut(f.Message, "\n")
		var commits []string // the lines after "… changed since it was checked:" start with a commit
		for _, l := range strings.Split(rest, "\n") {
			if fs := strings.Fields(l); len(fs) > 0 && !strings.HasPrefix(l, "(") {
				commits = append(commits, fs[0])
			}
		}
		if len(commits) > 0 {
			why = strings.TrimSuffix(why, ":") + " (" + strings.Join(commits, ", ") + ")"
		}
		switch f.Rule {
		case "suspect":
			fmt.Fprintf(&now, "- [ ] `%s` — %s\n", f.Where, why)
		case "pending":
			fmt.Fprintf(&later, "- `%s` — %s\n", f.Where, why)
		}
	}
	value := map[string]any{"sticky": "checklist"}
	if now.Len() == 0 && later.Len() == 0 {
		value["body"] = "**Docs to check**: none left."
		value["update-only"] = true
		return intent.Intention{Kind: "comment", Value: value}, true
	}
	var b strings.Builder
	b.WriteString("**Docs to check** — the documentalist ran without an agent. Read each doc against this change; " +
		"once it is right, move its `checked` to the commit it was read against. This list is rebuilt on each push.\n\n")
	if now.Len() > 0 {
		b.WriteString(now.String())
	}
	if later.Len() > 0 {
		b.WriteString("\nDue later, not in this merge request:\n\n" + later.String())
	}
	value["body"] = b.String()
	return intent.Intention{Kind: "comment", Value: value}, true
}

// notVouched says, for a doc the agent judged without vouching for it, what
// this run did: fixed in so many places, its code examples apart
// (placesSaid), or nothing found wrong; applied in part; and why `checked`
// stays. Never "fixed" for a patch recording only
// `judged` (workline's first nightly, 2026-10-02). read is what the task
// gave of a doc whose sources did not all go whole, and what it did not
// ("" when they did): nothing is said found wrong of what was not read
// (#120).
func notVouched(fixed string, partly bool, read string) string {
	given := "" // what was read, and what was not
	if read != "" {
		given = "not every source of the doc could be given whole in the task — " + read + ". "
	}
	switch {
	case partly && fixed != "":
		return "(fixed in " + fixed + ", applied in part: the places refused are left as they were, each said below; " + given + "`checked` stays — a person fixes them against the sources, then moves `checked`)"
	case partly:
		return "(nothing applied: every place the fix changed was refused, each said below, and left as it was; " + given + "`checked` stays and `judged` records when — a person fixes them against the sources, then moves `checked`)"
	case read != "" && fixed != "":
		return "(fixed in " + fixed + ", not vouched for: what the agent found wrong in what was read is fixed in this run, but " + given + "`checked` stays and `judged` records when — a person reads the doc against what was not read, then moves `checked`)"
	case read != "":
		return "(nothing found wrong in what was read, not vouched for: the agent changed nothing in the doc, but " + given + "`checked` stays and `judged` records when — a person reads the doc against what was not read, then moves `checked`)"
	case fixed != "":
		return "(fixed in " + fixed + ", not vouched for: what the agent found wrong is fixed in this run, but it could not confirm every sentence against the sources, so `checked` stays and `judged` records when; its note says what — a person reads it, then moves `checked`)"
	}
	return "(nothing found wrong, not vouched for: the agent changed nothing in the doc, but it could not confirm every sentence against the sources, so `checked` stays and `judged` records when; its note says what — a person reads it, then moves `checked`)"
}

// outcomes says, for the merge request a gardening task opens, what became
// of each doc it judged: fixed and in how many places, or nothing found
// wrong; `checked` moved, or `judged` recorded; the code examples it wrote,
// unverified or checked. readOf says what the task gave of a doc whose
// sources did not all go whole, and what it did not ("" when they did):
// nothing is said found wrong of what was not read.
func outcomes(judged map[string]map[string]string, inParts, vouched map[string]string, patched, partly map[string]bool, fix *judgedFixes, readOf func(string) string) map[string]string {
	out := map[string]string{}
	fixed := func(p string) string {
		if s := fix.placesSaid(p); s != "" {
			return "fixed in " + s
		}
		return ""
	}
	for p := range inParts {
		switch f := fixed(p); {
		case vouched[p] != "":
			out[p] = "judged in parts, nothing found wrong, every line stating something supported by its sources; `checked` moved"
		case f != "":
			out[p] = "judged in parts, " + f + "; `checked` not moved" + fix.examplesOutcome(p)
		case judged[p] != nil:
			out[p] = "judged in parts; the fix changed nothing of what they found wrong, for a person; `checked` not moved"
		default:
			out[p] = "judged in parts, nothing found wrong; `checked` not moved"
		}
	}
	for p := range judged {
		if _, ok := inParts[p]; ok {
			continue
		}
		v, ok := patched[p]
		f := fixed(p)
		read := readOf(p)
		switch {
		case !ok:
			out[p] = "left as it was"
		case v && f != "":
			out[p] = f + ", `checked` moved" + fix.examplesOutcome(p)
		case v:
			out[p] = "still true, `checked` moved"
		case f != "":
			out[p] = f + ", `judged` recorded, `checked` not moved" + fix.examplesOutcome(p)
		case read != "":
			out[p] = "nothing found wrong in what was read, `judged` recorded, `checked` not moved"
		default:
			out[p] = "nothing found wrong, `judged` recorded, `checked` not moved"
		}
		if partly[p] {
			out[p] += "; places left for a person, below"
		}
		if ok && !v && read != "" {
			out[p] += " — " + read
		}
	}
	return out
}

// otherOf is the doc of a pair that is not p.
func otherOf(pair []string, p string) string {
	if pair[0] == p {
		return pair[1]
	}
	return pair[0]
}

// mergeRequest describes, for a run that opens one (ADR-0006), the merge
// request its patches go to: a key per task, so running the task again
// updates it, and a title a commit can carry. A run judging docs in parts
// proposes their fix, or only the record of when they were judged: a merge
// request of its own either way, keyed by its first doc, never the derived
// blocks' — the docs it holds wait for it, and the next run's docs judged
// in parts go to another (#356).
func mergeRequest(runDir string, judged map[string]map[string]string, inParts map[string]string, byAgent bool, withheld []verdict.Finding, outcome map[string]string) map[string]string {
	kind := "suspect"
	if data, err := os.ReadFile(filepath.Join(runDir, "in", "task-kind")); err == nil {
		kind = strings.TrimSpace(string(data))
	}
	if kind == recordsTask { // what merged merge requests kept, written on the default branch
		return recordsRequest(runDir)
	}
	if len(inParts) > 0 {
		kind = "fix"
	}
	if !byAgent && len(inParts) == 0 { // only what the role regenerates itself
		return map[string]string{"key": "derived", "title": "docs: regenerate the derived blocks",
			"body": "Regenerated by workline's documentalist from the commands the project names in `settings.derive`.\n"}
	}
	var docs []string
	for p := range judged {
		docs = append(docs, p)
	}
	for p := range outcome { // a doc judged in parts with nothing to fix: its header only
		if _, ok := judged[p]; !ok {
			docs = append(docs, p)
		}
	}
	sort.Strings(docs)
	key, title := kind, "docs: bring the docs in line with the code"
	switch kind {
	case "stale":
		title = "docs: read again the docs not confirmed for too long"
	case "propagate":
		title = "docs: bring the product docs up to date"
	case "fix":
		in := slices.Sorted(maps.Keys(inParts))
		wait, _ := readWaiting(runDir) // pre read it first, and failed on an error
		key, title = partsKey(in, wait), "docs: bring "+in[0]+" in line with the code"
		if len(in) > 1 {
			title = fmt.Sprintf("docs: bring %s and %d more in line with the code", in[0], len(in)-1)
		}
		if len([]rune(title)) > forge.TitleMax {
			title = fmt.Sprintf("docs: bring %d docs in line with the code", len(in))
		}
		if !byAgent { // nothing fixed: only what records when the parts judged (#2197)
			title = recordsTitle(in)
		}
	case "split":
		var c splitTask
		if data, err := os.ReadFile(filepath.Join(runDir, "in", "split.yaml")); err == nil && yaml.Unmarshal(data, &c) == nil {
			docs, key, title = []string{c.Doc}, c.key(), "docs: weigh "+c.Doc+" for its reader"
		}
	case "duplicates":
		var d dedupeTask
		if data, err := os.ReadFile(filepath.Join(runDir, "in", "dedupe.yaml")); err == nil && yaml.Unmarshal(data, &d) == nil {
			docs, key, title = d.Docs, d.key(), "docs: keep a repeated passage in one place"
		}
	case "reader":
		var r readerTask
		if data, err := os.ReadFile(filepath.Join(runDir, "in", "reader.yaml")); err == nil && yaml.Unmarshal(data, &r) == nil && len(r.Pages) > 0 {
			docs, key, title = r.Pages, r.Key, "docs: read "+r.Pages[0]+" for its reader"
			if len(r.Pages) > 1 {
				title = fmt.Sprintf("docs: read %s and %d more for their reader", r.Pages[0], len(r.Pages)-1)
			}
			if len([]rune(title)) > forge.TitleMax {
				title = fmt.Sprintf("docs: read %d pages for their reader", len(r.Pages))
			}
		}
	}
	if len([]rune(title)) > forge.TitleMax { // room for the squash's " (#N)" (ADR-0051)
		title = "docs: " + kind + ", proposed by the documentalist"
	}
	var body strings.Builder
	fmt.Fprintf(&body, "Proposed by workline's documentalist, when gardening (task: %s).\n", kind)
	if len(docs) > 0 {
		body.WriteString("\nDocs:\n\n")
		for _, d := range docs {
			if o := outcome[d]; o != "" {
				fmt.Fprintf(&body, "- `%s` — %s\n", d, o)
			} else {
				fmt.Fprintf(&body, "- `%s`\n", d)
			}
		}
	}
	// The places a fix was refused in, left as they were: the person
	// reviewing reads them here (ADR-0014, step 4).
	if len(withheld) > 0 {
		body.WriteString("\nLeft as they were, for a person — the fix refused there, the rest applied, `checked` not moved:\n\n")
		for _, f := range withheld {
			fmt.Fprintf(&body, "- `%s` (%s): %s\n", f.Where, f.Rule, f.Message)
		}
	}
	// Tended when gardening runs (`workline follow --gardening`, ADR-0034, amended).
	body.WriteString("\nRunning the same task again updates this merge request. Once its base moved, gardening rebuilds it on the new tip, or closes it, saying why, when nothing is left to merge; a commit added to its branch by hand is never overwritten, and the branch is then left to that person.\n")
	return map[string]string{"key": key, "title": title, "body": body.String()}
}

// trackingIssue is the one issue listing the docs due later — at the moment
// their edge names — kept in place on the forge when gardening, which sees the main
// branch: a merge request's run would list what is not merged yet. With none
// due, it says so in an issue already open, and opens none.
func trackingIssue(findings []verdict.Finding) (intent.Intention, bool) {
	if os.Getenv("WORKLINE_FORGE") == "" || os.Getenv("WORKLINE_EVENT") != "schedule" {
		return intent.Intention{}, false
	}
	var list strings.Builder
	for _, f := range findings {
		if f.Rule == "pending" {
			why, _, _ := strings.Cut(f.Message, "\n")
			fmt.Fprintf(&list, "- `%s` — %s\n", f.Where, why)
		}
	}
	value := map[string]any{"title": "Docs due later", "sticky": true}
	if list.Len() == 0 {
		value["body"], value["update-only"] = "Nothing is due: every doc that follows another is up to date.", true
	} else {
		value["body"] = "These docs follow docs that changed, and are brought up to date at the moment their edge names (`propagation` in the documentalist's settings).\n\n" + list.String()
	}
	return intent.Intention{Kind: "issue", Value: value}, true
}

// forAPerson says whether a finding leaves its doc to a person: every note
// that does ends by saying what "a person" does — reads it, judges it,
// fixes the places refused — then moves `checked`.
func forAPerson(f verdict.Finding) bool {
	switch f.Rule {
	case "suspect", "due", "stale":
		return strings.Contains(f.Message, "a person ")
	}
	return false
}

// personIssueTitle is the title of the issue personIssue keeps.
const personIssueTitle = "Docs waiting for a person"

// personIssue keeps, when gardening with a forge, one issue listing the
// docs only a person can clear, each with why and what to do: what the
// machine cannot do is said where the person looks, not left in a job's
// log (principle 14). They stay suspect until cleared.
func personIssue(findings []verdict.Finding, repo string) (intent.Intention, bool) {
	if os.Getenv("WORKLINE_FORGE") == "" || os.Getenv("WORKLINE_EVENT") != "schedule" {
		return intent.Intention{}, false
	}
	why := map[string]string{}
	var docs []string
	for _, f := range findings {
		if !forAPerson(f) {
			continue
		}
		doc, _, _ := strings.Cut(f.Where, "#")
		if _, seen := why[doc]; !seen {
			docs = append(docs, doc)
		}
		lines := strings.Split(f.Message, "\n")
		why[doc] = strings.Trim(lines[len(lines)-1], "()")
	}
	sort.Strings(docs)
	value := map[string]any{"title": personIssueTitle, "sticky": true}
	if len(docs) == 0 {
		value["body"], value["update-only"] = "No doc waits for a person: the documentalist judged every one it could.", true
		return intent.Intention{Kind: "issue", Value: value}, true
	}
	head := "HEAD"
	if out, err := exec.Command("git", "-C", repo, "rev-parse", "--short", "HEAD").Output(); err == nil {
		head = strings.TrimSpace(string(out))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The documentalist could not clear these docs by itself: they stay suspect until a person does. For each one: read it whole against its sources (the ones its header names), fix what is wrong, then set `checked: %s` and `verified: human:<you>` in its header, and commit — on a branch, through a pull request. A doc too large for the agent can also be split or condensed, or its `sources` narrowed to the files it describes, so the agent judges it next time.\n\n", head)
	for _, d := range docs {
		fmt.Fprintf(&b, "- [ ] `%s` — %s\n", d, why[d])
	}
	value["body"] = b.String()
	return intent.Intention{Kind: "issue", Value: value}, true
}
