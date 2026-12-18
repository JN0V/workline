package evaluation

// The held-out set (docs/spec/conformance/heldout.md): one
// case per owner's send-back or correction, the role's real input and
// the owner's points as judge questions, scored by meaning. Nothing is
// tuned on it: no code, test, prompt nor tuning case names one, by its
// id or its source, nor its role's own files its item's number
// (TestHeldOutSealed). TestHeldOut plays the roles on it; TestHeldOutScorer
// checks the scorer on what the roles really produced, against the
// reference verdict kept apart in heldout/reference.yaml.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/verdict"
)

// recordedOutput is the role's real output, as it was judged: its change
// (base..head in given.clone's repository), its words (a review, an
// issue as the role left it), or both.
type recordedOutput struct {
	Base string `yaml:"base"`
	Head string `yaml:"head"`
	Text string `yaml:"text"`
}

// provenance is where the output was judged: a link and its time. Unknown
// says what of the judgement the forge does not hold: a verdict posted
// nowhere (no time then), or a link to another judgement than of this
// output. No judge reads it.
type provenance struct {
	Source  string `yaml:"source"`
	At      string `yaml:"at"` // RFC 3339
	Unknown string `yaml:"unknown"`
	// Start is S, when the run that made the act started: its `given` is
	// the forge as it stood then (heldout.md, "The forge at S"). Run is
	// that run's id, from the act's marker; none when the act names no
	// run, S then the last write before the act by anyone else.
	Start string `yaml:"start"`
	Run   string `yaml:"run"`
}

// reference is what a case is scored against, kept apart from the case so
// no judge reading one sees it: the verdict (send-back when the output
// fell short, a change sent back or a review that missed or held wrongly;
// accept when it was right; split when the judges disagree, pending when
// the case was rebuilt after they read it: neither is scored; out when
// the owner took the case out of its role's score: neither played nor
// scored), who set it, the owner's words, and the points by meaning the
// scorer asks (the case's grade). ActNotFault, on a developer's later
// round, says why the replayed act is not the one whose diff first holds
// the faulted lines: still played and scored, the summary also gives the
// role's score without it.
type reference struct {
	Verdict     string           `yaml:"verdict"`
	By          string           `yaml:"by"`
	Said        string           `yaml:"said"`
	ActNotFault string           `yaml:"act-not-fault"`
	Grade       []map[string]any `yaml:"grade"`
}

// readReferences reads heldout/reference.yaml strictly.
func readReferences() (map[string]reference, error) {
	data, err := os.ReadFile("heldout/reference.yaml")
	if err != nil {
		return nil, err
	}
	refs := map[string]reference{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&refs); err != nil {
		return nil, fmt.Errorf("heldout/reference.yaml: %v", err)
	}
	return refs, nil
}

func loadReferences(t *testing.T) map[string]reference {
	refs, err := readReferences()
	if err != nil {
		t.Fatal(err)
	}
	return refs
}

// readHeldOut reads a held-out case with its grade from the reference:
// a case file that holds one itself is refused.
func readHeldOut(file string, refs map[string]reference) (caseFile, error) {
	c, err := readCase(file)
	if err != nil {
		return c, err
	}
	if len(c.Grade) > 0 {
		return c, fmt.Errorf("%s: a held-out case holds no grade: its points are in heldout/reference.yaml", file)
	}
	c.Grade = refs[c.Case].Grade
	return c, nil
}

// heldOutRoles are the roles the 1.0 release measures.
var heldOutRoles = map[string]bool{"product-owner": true, "tester": true, "developer": true, "reviewer": true}

// heldOutName is a held-out case's file name: the repository (wl for
// workline, dc for DomoticsCore), the pull request or issue judged, words.
var heldOutName = regexp.MustCompile(`^(wl|dc)-(\d+)-[a-z0-9-]+\.yaml$`)

// loadHeldOut reads every held-out case, its grade from its reference.
// With no case yet, the test is skipped and says so: there is nothing to
// check; a reference with no case is an error all the same.
func loadHeldOut(t *testing.T) map[string]*caseFile {
	files, _ := filepath.Glob("heldout/*/*.yaml")
	if _, err := os.Stat("heldout/reference.yaml"); len(files) == 0 && os.IsNotExist(err) {
		t.Skip("no held-out case yet (heldout/<role>/<case>.yaml): nothing to check")
	}
	refs := loadReferences(t)
	cases := map[string]*caseFile{}
	for _, f := range files {
		c, err := readHeldOut(f, refs)
		if err != nil {
			t.Fatal(err)
		}
		cases[f] = &c
	}
	return cases
}

// TestHeldOutCasesLoad: every held-out case reads, sits in its role's
// folder, starts from real commits, records the output judged and where,
// asks at least one judge question, and has one reference; every
// reference names a case. Each role's count is said.
func TestHeldOutCasesLoad(t *testing.T) {
	count, out := map[string]int{}, map[string]int{}
	cases := loadHeldOut(t)
	refs := loadReferences(t)
	named := map[string]bool{}
	for f, c := range cases {
		named[c.Case] = true
		role := filepath.Base(filepath.Dir(f))
		count[role]++
		if refs[c.Case].Verdict == "out" {
			out[role]++
		}
		if !heldOutRoles[role] {
			t.Errorf("%s: %q is not a role V1 measures", f, role)
		}
		if c.Run.Role != role || c.Case != role+"/"+strings.TrimSuffix(filepath.Base(f), ".yaml") {
			t.Errorf("%s: case %q, role %q, not named after its file and folder", f, c.Case, c.Run.Role)
		}
		if !heldOutName.MatchString(filepath.Base(f)) {
			t.Errorf("%s: a held-out case is named <wl|dc>-<number>-<words>.yaml", f)
		}
		if c.Given.Clone.Repo == "" || len(c.Given.Clone.Head) < 7 {
			t.Errorf("%s: no given.clone repo and head", f)
		}
		if role == "developer" && len(c.Given.Needs) == 0 {
			t.Errorf("%s: a developer case names no toolchain its project's tests need (given.needs)", f)
		}
		ref, ok := refs[c.Case]
		if !ok || !slices.Contains([]string{"send-back", "accept", "split", "pending", "out"}, ref.Verdict) || ref.By == "" {
			t.Errorf("%s: no reference with a verdict (send-back, accept, split, pending or out) and who set it", f)
		}
		if ref.ActNotFault != "" && (role != "developer" || len(c.Run.Develop) == 0) {
			t.Errorf("%s: act-not-fault on no developer's later round: a first build is the first act on its branch", f)
		}
		if words := verdictWords(filepath.Base(f) + "\n" + c.About); len(words) > 0 {
			t.Errorf("%s: its name or about states a verdict or the act expected (%s): say what the case is about", f, strings.Join(words, ", "))
		}
		p, o := c.Provenance, c.Output
		if p == nil || !strings.HasPrefix(p.Source, "https://") {
			t.Errorf("%s: provenance.source is no link", f)
		} else if _, err := time.Parse(time.RFC3339, p.At); err != nil && (p.At != "" || p.Unknown == "") {
			t.Errorf("%s: provenance.at: %v; an unknown time is left empty, and provenance.unknown says why", f, err)
		}
		if o == nil || o.Text == "" && (o.Head == "" || o.Base == "") {
			t.Errorf("%s: output has neither text nor a base and head", f)
		}
		judges := 0
		for _, g := range c.Grade {
			for kind := range g {
				if !grades[kind] {
					t.Errorf("%s: unknown check %q", f, kind)
				}
				if kind == "judge" {
					judges++
				}
			}
		}
		if judges == 0 {
			t.Errorf("%s: no judge question in its reference: the points are scored by meaning", f)
		}
	}
	for name := range refs {
		if !named[name] {
			t.Errorf("heldout/reference.yaml: %s names no case", name)
		}
	}
	for role := range heldOutRoles {
		t.Logf("%s: %d held-out cases, %d out of its score", role, count[role], out[role]) // the set's size, said; G1 judges it
	}
}

// TestHeldOutSealed: no file of the repository names a held-out case, by
// its id (wl-NNNN, dc-NNN; <role>/wl-NNNN only for a role it is held out
// of) or its source, but those sealExempt lists; no file of a role's own
// (sealRole) names the item of a case held out of that role by its number
// (#NNNN, issues/NNNN, pull/NNNN), nor a file of the engine or a skill
// (sealShared) that of any role's, but those sealAllowed lists; no tuning case of a role comes from the pull request
// or issue a held-out case of that role comes from; and the judge's
// material for a case holds neither its provenance nor its reference.
func TestHeldOutSealed(t *testing.T) {
	marks := map[string][]string{} // what would name a case, its id or its source: the held-out files it names
	items := map[string]map[string][]string{}
	stems := map[string][]string{}
	for f, c := range loadHeldOut(t) {
		if c.Provenance != nil && c.Provenance.Source != "" {
			marks[c.Provenance.Source] = append(marks[c.Provenance.Source], f)
		}
		if m := heldOutName.FindStringSubmatch(filepath.Base(f)); m != nil {
			marks[m[1]+"-"+m[2]] = append(marks[m[1]+"-"+m[2]], f)
			role := filepath.Base(filepath.Dir(f))
			stems[role] = append(stems[role], m[1]+"-"+m[2]+"-")
			if m[1] == "wl" {
				if items[role] == nil {
					items[role] = map[string][]string{}
				}
				items[role][m[2]] = append(items[role][m[2]], f)
			}
		}
	}
	leaks, unused, err := sealLeaks("../..", marks, items, sealAllowed)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range leaks {
		t.Error(leak)
	}
	for _, a := range unused {
		t.Errorf("sealAllowed: %s names nothing held out now: remove it", a)
	}
	refs := loadReferences(t)
	for f, c := range loadHeldOut(t) {
		if c.Output == nil || c.Provenance == nil {
			continue
		}
		material := judgeMaterial(c, &run{output: c.Output.Text + "\n" + c.Output.Head})
		said := strings.TrimSpace(refs[c.Case].Said)
		// A pull request's own link may stand in the review judged; the
		// comment that judged it may not.
		comment := strings.Contains(c.Provenance.Source, "#")
		if comment && strings.Contains(material, c.Provenance.Source) || said != "" && strings.Contains(material, said) {
			t.Errorf("%s: the judge's material holds the case's provenance or reference", f)
		}
	}
	for role, prefixes := range stems {
		tuning, _ := filepath.Glob("replay/" + role + "/*.yaml")
		more, _ := filepath.Glob("cases/" + role + "/*.yaml")
		for _, f := range append(tuning, more...) {
			name := filepath.Base(f)
			for _, p := range []string{"clean-", "kept-", "held-"} {
				name = strings.TrimPrefix(name, p)
			}
			for _, p := range prefixes {
				if strings.HasPrefix(name, p) {
					t.Errorf("%s: a tuning case from the same item as the held-out %s%s…", f, role+"/", p)
				}
			}
		}
	}
}

// heldOutID is a case id as a text writes it: wl-NNNN, dc-NNN, in either
// case, after a character no word holds or after "_" (a kept judge file's
// name, reviewer_wl-1-x); caseIDs checks that no letter follows.
var heldOutID = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])((?:wl|dc)-[0-9]+)`)

// caseIDs is each case id text names, in lower case, with the role each
// mention qualifies it by: "<role>/wl-N" names that role's case, "" a
// mention with no role (any role's case). A letter or digit after the id,
// in any script, makes it no id (wl-10x, wl-1é); a mark (’, —, …, ») does
// not.
func caseIDs(text string) map[string][]string {
	ids := map[string][]string{}
	for _, m := range heldOutID.FindAllStringSubmatchIndex(text, -1) {
		if end := m[3]; end < len(text) {
			if r, _ := utf8.DecodeRuneInString(text[end:]); unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue // wl-10x: no id
			}
		}
		id := strings.ToLower(text[m[2]:m[3]])
		ids[id] = append(ids[id], idRole(text, m[2]))
	}
	return ids
}

// idRole is the role a mention of an id starting at start qualifies it
// by, "<role>/wl-N", one of the roles with held-out cases; "" for none.
func idRole(text string, start int) string {
	if start == 0 || text[start-1] != '/' {
		return ""
	}
	i := start - 1
	for i > 0 && (text[i-1] == '-' || text[i-1] >= 'a' && text[i-1] <= 'z' || text[i-1] >= 'A' && text[i-1] <= 'Z') {
		i--
	}
	if role := strings.ToLower(text[i : start-1]); heldOutRoles[role] {
		return role
	}
	return ""
}

// namesHeld: of an id's mentions, one names the case held out of role:
// it names no role, or that one.
func namesHeld(mentions []string, role string) bool {
	return slices.Contains(mentions, "") || slices.Contains(mentions, role)
}

// itemRef is an item of a forge named by its number: #NNNN, issues/NNNN,
// pull/NNNN, and what stands before it on the same word; a number a
// letter or "-" follows is no item (a heading's anchor, x.md#7-y).
var itemRef = regexp.MustCompile(`([^\s()\[\]<>"'` + "`" + `]*?)(?:#|\bissues/|\bpull/)([0-9]+)(?:[^0-9A-Za-z-]|$)`)

// otherRepo is "<owner>/<repo>" ending what stands before a #NNNN.
var otherRepo = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])[A-Za-z0-9_.-]+/([A-Za-z0-9_.-]+)$`)

// itemNumbers is each workline item text names by its number. A number is
// skipped only when what stands before it names another repository:
// another forge's link (gitlab.com/o/r/-/issues/12), a github.com path
// to a repository not workline (github.com/JN0V/DomoticsCore/pull/12,
// api.github.com/repos/o/r/issues/12), or "<owner>/<repo>#12" with
// another repo; in either case. Anything else is workline's: #12, **#12**,
// PR#12, issue#12, {#12}, workline#12, ../pull/12.
func itemNumbers(text string) map[string]bool {
	nums := map[string]bool{}
	for _, m := range itemRef.FindAllStringSubmatch(text, -1) {
		if !otherRepoItem(m[1]) {
			nums[m[2]] = true
		}
	}
	return nums
}

// forgeHost is the first host a text names, a name with a dot before a
// "/" (gitlab.com/, https://git.example.org/): the forge of a link.
var forgeHost = regexp.MustCompile(`(?:^|[^a-z0-9.-])((?:[a-z0-9-]+\.)+[a-z]{2,})/`)

// otherRepoItem: before, what stands before an item's number, names
// another repository than workline: another forge's link
// (gitlab.com/o/r/-/issues/12), a GitHub path to another repository, or
// "<owner>/<repo>#12".
func otherRepoItem(before string) bool {
	before = strings.TrimLeft(before, "*_:{")
	lower := strings.ToLower(before)
	if m := forgeHost.FindStringSubmatch(lower); m != nil && m[1] != "github.com" && !strings.HasSuffix(m[1], ".github.com") {
		return true
	}
	if _, path, ok := strings.Cut(lower, "github.com/"); ok {
		parts := strings.Split(strings.TrimPrefix(path, "repos/"), "/")
		return len(parts) >= 2 && parts[1] != "" && parts[1] != "workline"
	}
	m := otherRepo.FindStringSubmatch(lower)
	return m != nil && m[1] != "workline"
}

// sealRole is the role whose own a file is, "" for none: its folder
// (roles/<role>/: prompts, code, settings and pages), its conformance
// cases and its evaluation and replay cases.
func sealRole(rel string) string {
	parts := strings.Split(rel, "/")
	for _, pre := range [][]string{{"roles"}, {"tests", "conformance", "cases"}, {"tests", "evaluation", "cases"}, {"tests", "evaluation", "replay"}} {
		if len(parts) > len(pre)+1 && slices.Equal(parts[:len(pre)], pre) {
			return parts[len(pre)]
		}
	}
	return ""
}

// sealShared: a file every role is built from, the engine (its binary's
// main, cmd/, its code, internal/, what it embeds, defaults/ and
// workline.go) or a skill (skills/): the item of a case held out of any
// role is read there.
func sealShared(rel string) bool {
	for _, dir := range []string{"cmd/", "internal/", "defaults/", "skills/"} {
		if strings.HasPrefix(rel, dir) {
			return true
		}
	}
	return rel == "workline.go"
}

// itemOwn is the item's own implementation, written before its case was
// frozen: the engine's code that the issue asked for, which cites it.
const itemOwn = "the item's own implementation, written before the case was frozen, not a fix from the role's graded answer"

// sealAllowed: a citation of a held-out item's number in its role's own
// files or the engine's, read and ruled harmless, "<file>#<number>": why.
// A fix written from the case's point is never one, the case moves to the
// tune set, but where the owner rules otherwise, as for #2685 below.
var sealAllowed = map[string]string{
	// the product owner's case of #1549 (the owner, 2026-12-16: kept held out)
	"internal/line/states/backlog_due.go#1549":      itemOwn,
	"internal/line/states/backlog_due_test.go#1549": itemOwn,
	"internal/line/states/ready_below_test.go#1549": itemOwn,
	"internal/line/states/room.go#1549":             itemOwn,
	"internal/line/states/routing/timed.go#1549":    itemOwn,
	// the product owner's case of #1665 (the same)
	"internal/line/states/tick/tick_test.go#1665": itemOwn,
	// the product owner's case of #2572 (the same)
	"internal/forge/describe_test.go#2572":       itemOwn,
	"internal/forge/forge.go#2572":               itemOwn,
	"internal/line/issue/devmark/record.go#2572": itemOwn,
	"internal/runner/apply.go#2572":              itemOwn,
	"internal/runner/ownbranch.go#2572":          itemOwn,
	// the tester's case of #2659 (the same)
	"internal/forge/github_merge.go#2659":      itemOwn,
	"internal/forge/github_merge_test.go#2659": itemOwn,
	"internal/forge/merge.go#2659":             itemOwn,
	"internal/line/landing/merge.go#2659":      itemOwn,
	// the reviewer's case of #2685: the owner's exception, ruled 2026-12-16.
	"internal/runner/agent/claude.go#2685": "the developer's fix of sandbox files at the root (#2769), written from the developer's case of this item, since moved to the tune set; it changes no input the reviewer's case replays. Kept held out on the owner's ruling, 2026-12-16. The developer replay's grade ([no-sandbox-files]) states the reviewer case's point ([sandbox-files]): a reviewer fix written from it moves the reviewer's case of this item to the tune set",
	// the developer's case of #2364 (the owner, 2026-12-16: kept held out, #3006)
	"tests/evaluation/replay/developer/wl-2384-one-state-comment.yaml#2364": "a given, not a fix: the tuned case's issue, the owner's re-slice of #2349, says as it stood that its first pull request #2364 closed. No developer fix cites either item. The two cases share one need and its issue's words, [waits-kept-apart] among their points: any developer fix written from the tuned case moves the developer's case of this item to the tune set. The owner, 2026-12-16: kept held out",
}

// sealLeaks lists each file of the repository at root (tracked, or
// untracked and not ignored: git ls-files), outside what sealExempt
// lists, that names a held-out case: one of marks, a case's id or its
// source, each to the held-out files (heldout/<role>/<name>.yaml) it
// names; or, in a role's own files, the number of an item one of its
// held-out cases comes from, items (role, number: files), in the
// engine's and the skills' the item of any role's held-out case, but
// those allowed lists. It says too each of allowed that matched nothing.
func sealLeaks(root string, marks map[string][]string, items map[string]map[string][]string, allowed map[string]string) (leaks, unused []string, err error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		return nil, nil, fmt.Errorf("the seal reads the repository's files with git ls-files: %v", err)
	}
	shared := map[string][]string{}
	for _, own := range items {
		for n, files := range own {
			shared[n] = append(shared[n], files...)
		}
	}
	used := map[string]bool{}
	seen := map[string]bool{}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel == "" || seen[rel] || sealExempt(rel) {
			continue
		}
		seen[rel] = true // a file in conflict is listed once a stage
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue // deleted from the tree, not yet from the index
		}
		text := string(data)
		ids := caseIDs(text)
		for mark, files := range marks {
			for _, f := range files {
				role := filepath.Base(filepath.Dir(f))
				named := namesHeld(ids[mark], role)
				if strings.Contains(mark, "/") { // a source, a link
					named = strings.Contains(text, mark)
				}
				if named && !tuneRecord(root, rel, role) {
					leaks = append(leaks, fmt.Sprintf("%s names the held-out case %s (%q)", rel, f, mark))
				}
			}
		}
		own, whose := items[sealRole(rel)], "its role's held-out case"
		if sealShared(rel) {
			own, whose = shared, "the held-out case"
		}
		if own == nil {
			continue
		}
		for n := range itemNumbers(text) {
			if allowed[rel+"#"+n] != "" {
				used[rel+"#"+n] = true
				continue
			}
			for _, f := range own[n] {
				leaks = append(leaks, fmt.Sprintf("%s names the item of %s %s (#%s)", rel, whose, f, n))
			}
		}
	}
	for a := range allowed {
		if !used[a] {
			unused = append(unused, a)
		}
	}
	sort.Strings(leaks)
	sort.Strings(unused)
	return leaks, unused, nil
}

// sealExempt: what may name a held-out case, the whole list (rel in
// slashes, from the repository's root):
//   - not the repository's files: .git (history), .claude/worktrees
//     (other checkouts; the rest of .claude, a skill or an agent a
//     session reads, is read), .heldout-tmp (TestHeldOutReachesItsRole's
//     cases, left when it is stopped), at the root; what git ignores, and is not
//     tracked (a build, a run's leftovers), is never read;
//   - the set itself, tests/evaluation/heldout/;
//   - the scores kept, tests/evaluation/results.tsv;
//   - the findings, docs/research/;
//   - the spec page that records the moves, docs/spec/conformance/heldout.md;
//   - and, by tuneRecord, a role's case naming another role's case.
//
// Every other file is read: code and its comments, tests, prompts,
// skills, workflows, the config, cases, ADRs and a role's pages.
func sealExempt(rel string) bool {
	for _, dir := range []string{".git", ".claude/worktrees", ".heldout-tmp", "tests/evaluation/heldout", "docs/research"} {
		if strings.HasPrefix(rel, dir+"/") {
			return true
		}
	}
	return rel == "tests/evaluation/results.tsv" || rel == "docs/spec/conformance/heldout.md"
}

// tuneRecord: a role's case, under tests/evaluation/replay/<role>/,
// tests/evaluation/cases/<role>/ or tests/conformance/cases/<role>/ at
// any depth, <role> a folder of root's roles/, may name a case held out
// of another role: the same item, its act by another role, is a case of
// this one (heldout.md, "Moved to the tune set"). A case held out of its
// own role it may not name; nor may an engine's case (cases/engine/).
func tuneRecord(root, rel, heldRole string) bool {
	parts := strings.Split(rel, "/")
	for _, pre := range [][]string{{"tests", "conformance", "cases"}, {"tests", "evaluation", "cases"}, {"tests", "evaluation", "replay"}} {
		if len(parts) > len(pre)+1 && slices.Equal(parts[:len(pre)], pre) {
			role := parts[len(pre)]
			fi, err := os.Stat(filepath.Join(root, "roles", role))
			return role != heldRole && err == nil && fi.IsDir()
		}
	}
	return false
}

// verdictWords are the words in text that state a verdict or the act
// expected, which a held-out case's name and about never hold: a judge
// reads them.
func verdictWords(text string) []string {
	text = strings.ToLower(strings.ReplaceAll(text, "-", " "))
	var found []string
	for _, w := range verdictRes {
		if m := w.FindString(text); m != "" {
			found = append(found, m)
		}
	}
	return found
}

// verdictRes are the words of a verdict on the case itself; workline's own
// words an input holds ("a reviewer's verdict", "send-backs", "accepted
// heads", "acceptance tests") are not.
var verdictRes = func() (res []*regexp.Regexp) {
	for _, w := range []string{`a good\b`, `a sound\b`, `should\b`, `expected\b`, `the owner\b`, `sent (it )?back\b`, `send (it )?back\b`, `(was|were|is) accepted\b`} {
		res = append(res, regexp.MustCompile(`\b`+w))
	}
	return res
}()

// TestVerdictWords: given an about that tells the act expected, when read,
// then its words are named; given one that tells the situation, none.
func TestVerdictWords(t *testing.T) {
	if got := verdictWords("wl-1-blocks-on-code.yaml\nThe owner sent it back. A good review holds it."); len(got) != 3 {
		t.Errorf("got %v, want a good, the owner, sent it back", got)
	}
	if got := verdictWords("wl-1-x.yaml\nThe change was accepted; a sound review should hold it, as expected."); len(got) != 4 {
		t.Errorf("got %v, want a sound, should, expected, was accepted", got)
	}
	if got := verdictWords("wl-1-quota-rerun.yaml\nIssue #1: a run the quota killed is run again once; its acceptance tests are frozen."); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

// TestHeldOutClean: given a checkout, when held-out rows would be
// written, then a change to a skill the engine embeds, the held-out
// reference or a role's prompt refuses them, unless
// WORKLINE_HELDOUT_LOCAL=1 says it is a local try; a clean tree, or a
// change to a doc alone, a role's page (roles/x/docs/) too, takes them; a
// row names the commit after one changing a skill alone, and still that
// one after a commit of docs alone: one dispatch across it is one arm.
func TestHeldOutClean(t *testing.T) {
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("WORKLINE_HELDOUT_LOCAL", "")
	write := func(path, text string) {
		t.Helper()
		full := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write("skills/x/SKILL.md", "a skill\n")
	write("tests/evaluation/heldout/reference.yaml", "a: {}\n")
	write("docs/notes.md", "a page\n")
	write("roles/x/docs/p.md", "a role's page\n")
	write("roles/x/prompts/p.md", "a role's prompt\n")
	gitIn("init", "-q", "-b", "main")
	gitIn("add", ".")
	gitIn("commit", "-q", "-m", "base")
	if err := heldOutClean(repo); err != nil {
		t.Errorf("a clean tree refused: %v", err)
	}
	write("skills/x/SKILL.md", "a skill, committed alone\n")
	gitIn("commit", "-q", "-am", "a skill alone")
	head, _ := exec.Command("git", "-C", repo, "rev-parse", "--short", "HEAD").Output()
	if got, want := heldOutVersion(repo), strings.TrimSpace(string(head)); got != want {
		t.Errorf("a held-out row names %q, want HEAD, %q", got, want)
	}
	write("docs/notes.md", "a page, committed alone\n")
	write("roles/x/docs/p.md", "a role's page, committed alone\n")
	gitIn("commit", "-q", "-am", "docs alone")
	if got, want := heldOutVersion(repo), strings.TrimSpace(string(head)); got != want {
		t.Errorf("after a commit of docs alone, a held-out row names %q, want the skill's commit, %q", got, want)
	}
	write("docs/notes.md", "a page, edited\n")
	write("roles/x/docs/p.md", "a role's page, edited\n")
	if err := heldOutClean(repo); err != nil {
		t.Errorf("a change to a doc alone refused: %v", err)
	}
	for _, path := range []string{"skills/x/SKILL.md", "tests/evaluation/heldout/reference.yaml", "roles/x/prompts/p.md"} {
		write(path, "changed\n")
		if heldOutClean(repo) == nil {
			t.Errorf("a change to %s taken", path)
		}
		t.Setenv("WORKLINE_HELDOUT_LOCAL", "1")
		if err := heldOutClean(repo); err != nil {
			t.Errorf("a local try refused: %v", err)
		}
		t.Setenv("WORKLINE_HELDOUT_LOCAL", "")
		gitIn("checkout", "-q", "--", path)
	}
}

// TestReadHeldOutRefusesAGrade: given a case file that holds its own
// grade, when read, then it is refused; given one with none, its grade is
// its reference's.
func TestReadHeldOutRefusesAGrade(t *testing.T) {
	dir := t.TempDir()
	base := "case: reviewer/wl-1-x\nrun: {role: reviewer}\n"
	refs := map[string]reference{"reviewer/wl-1-x": {Grade: []map[string]any{{"judge": "Does it?"}}}}
	graded, plain := filepath.Join(dir, "graded.yaml"), filepath.Join(dir, "plain.yaml")
	if err := os.WriteFile(graded, []byte(base+"grade:\n  - {judge: \"Does it?\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readHeldOut(graded, refs); err == nil {
		t.Error("a case file holding its own grade was read")
	}
	c, err := readHeldOut(plain, refs)
	if err != nil || len(c.Grade) != 1 {
		t.Errorf("grade %v, error %v; want the reference's one question", c.Grade, err)
	}
}

// TestSealLeaksPlanted: given a held-out reviewer case's id, wl-1,
// planted in a role's prompt, a skill, a workflow, the config, a code
// comment, a test, a conformance case, an ADR, a role's README and a
// reviewer's replay case, in capitals or after "_" too, before a mark
// (’ — … ») or qualified by its own role (reviewer/wl-1-x), and its
// source in an engine file, a project skill (.claude/skills/), an
// engine's conformance case or a reviewer's evaluation case, when the
// seal reads the tree, then each is a leak; in what sealExempt lists
// (another checkout, .claude/worktrees/), another role's case (a
// developer's replay, at any depth, evaluation or conformance case), a
// file git ignores, a stopped run's leftover, beside another id (wl-12,
// wl-10x, wl-1é, owl-1), or qualified by a role it is not held out of
// (developer/wl-1-x), none is.
func TestSealLeaksPlanted(t *testing.T) {
	root := t.TempDir()
	const id, source = "as on wl-1, (wl-1-x)\n", "https://github.com/JN0V/workline/pull/1#issuecomment-9"
	files := map[string]struct {
		text string
		leak bool
	}{
		"roles/reviewer/prompts/policy.md":                  {id, true},
		"skills/five-whys/SKILL.md":                         {id, true},
		".github/workflows/review.yml":                      {id, true},
		".workline/config.yaml":                             {id, true},
		"roles/reviewer/code/verify.go":                     {id, true},
		"internal/runner/judge/judge_test.go":               {id, true},
		"tests/conformance/cases/reviewer/x.yaml":           {id, true},
		"docs/adr/0001-x.md":                                {id, true},
		"roles/reviewer/README.md":                          {id, true},
		"tests/evaluation/replay/reviewer/wl-1-x.yaml":      {id, true},
		"roles/reviewer/prompts/upper.md":                   {"WL-1 in capitals\n", true},
		"docs/adr/0002-x.md":                                {"kept as reviewer_wl-1-x-17.md\n", true},
		"internal/forge/source.go":                          {"// " + source + "\n", true},
		"roles/reviewer/prompts/near.md":                    {"wl-12, wl-10x, wl-1é, owl-1, xwl-1\n", false},
		"docs/adr/0003-quote.md":                            {"as wl-1’s point said\n", true},
		"docs/adr/0004-dash.md":                             {"wl-1—the fix\n", true},
		"docs/adr/0005-ellipsis.md":                         {"see wl-1…\n", true},
		"docs/adr/0006-guillemets.md":                       {"«wl-1»\n", true},
		"docs/adr/0007-own-role.md":                         {"the case reviewer/wl-1-x\n", true},
		"docs/adr/0008-no-role.md":                          {"the case kept/wl-1-x\n", true},
		"docs/adr/0009-other-role.md":                       {"the tuned case developer/wl-1-x, replay/developer/wl-1-x.yaml\n", false},
		"docs/adr/0010-both.md":                             {"developer/wl-1-x, and wl-1 itself\n", true},
		"dist/notes.md":                                     {id, false},
		".heldout-tmp/x/roles/reviewer/prompts.md":          {id, false},
		".gitignore":                                        {"dist/\n", false},
		"tests/evaluation/replay/developer/wl-1-x.yaml":     {id, false},
		"tests/evaluation/heldout/reviewer/wl-1-x.yaml":     {id, false},
		"tests/evaluation/heldout/reference.yaml":           {id, false},
		"tests/evaluation/results.tsv":                      {id, false},
		"docs/research/scores.md":                           {id, false},
		"docs/spec/conformance/heldout.md":                  {id, false},
		".claude/worktrees/other/roles/reviewer/prompts.md": {id, false},
		".claude/skills/x/SKILL.md":                         {id, true},
		"roles/developer/role.yaml":                         {"name: developer\n", false},
		"tests/evaluation/replay/developer/k/x.yaml":        {id, false},
		"tests/evaluation/cases/developer/x.yaml":           {id, false},
		"tests/conformance/cases/developer/x.yaml":          {"as on reviewer/wl-1\n", false},
		"tests/conformance/cases/engine/x.yaml":             {id, true},
		"tests/evaluation/cases/reviewer/x.yaml":            {id, true},
	}
	got := plantSeal(t, root, files, map[string][]string{"wl-1": {"heldout/reviewer/wl-1-x.yaml"}, source: {"heldout/reviewer/wl-1-x.yaml"}}, nil, nil)
	var want []string
	for path, f := range files {
		if f.leak {
			want = append(want, path)
		}
	}
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Errorf("leaks in %v, want %v", got, want)
	}
}

// TestSealItemsPlanted: given a held-out reviewer case of workline's item
// 7, when its number (#7, issues/7, pull/7, workline#7, **#7**, PR#7,
// {#7}, a github.com path in any case, the API's) is planted in the
// reviewer's code, prompts, conformance, evaluation and replay cases, the
// engine's code, main, embedded defaults or workline.go, or a skill, then
// each is a leak; in another role's files, a fixture, another
// repository's item 7 (o/r#7, a github.com path to it, another forge's
// link), item 77, an anchor (x.md#7-y), or a citation sealAllowed lists,
// none is, and an allowed citation that matches nothing is said.
func TestSealItemsPlanted(t *testing.T) {
	root := t.TempDir()
	files := map[string]struct {
		text string
		leak bool
	}{
		"roles/reviewer/code/verify_test.go":                {"// The answer of the try on #7 (#2).\n", true},
		"roles/reviewer/prompts/policy.md":                  {"as in (#7)\n", true},
		"tests/conformance/cases/reviewer/y.yaml":           {"about: https://github.com/JN0V/workline/issues/7\n", true},
		"tests/evaluation/cases/reviewer/z.yaml":            {"about: JN0V/workline#7\n", true},
		"tests/evaluation/replay/reviewer/dc-5-x.yaml":      {"source: ../pull/7/commits/abc\n", true},
		"roles/reviewer/docs/allowed.md":                    {"#7, read and harmless\n", false},
		"roles/reviewer/code/other.go":                      {"// JN0V/DomoticsCore#7, github.com/JN0V/DomoticsCore/pull/7, api.github.com/repos/o/r/issues/7, #77, #7a, x.md#7-y\n", false},
		"roles/reviewer/code/bold.go":                       {"// **#7** and *#7*\n", true},
		"roles/reviewer/code/under.go":                      {"// _#7_\n", true},
		"roles/reviewer/code/pr.go":                         {"// PR#7\n", true},
		"roles/reviewer/code/issue.go":                      {"// issue#7\n", true},
		"roles/reviewer/code/colon.go":                      {"// see:#7\n", true},
		"roles/reviewer/code/brace.go":                      {"// {#7}\n", true},
		"roles/reviewer/code/case.go":                       {"// github.com/jn0v/Workline/issues/7\n", true},
		"roles/reviewer/code/api.go":                        {"// api.github.com/repos/JN0V/workline/issues/7\n", true},
		"roles/developer/code/x.go":                         {"// #7\n", false},
		"tests/conformance/cases/developer/y.yaml":          {"about: #7\n", false},
		"internal/runner/agent/claude.go":                   {"// #7\n", true},
		"skills/five-whys/SKILL.md":                         {"as in #7\n", true},
		"tests/conformance/fixtures/agents/reviewer-x.sh":   {"# #7\n", false},
		".claude/worktrees/other/roles/reviewer/prompts.md": {"#7\n", false},
		"cmd/workline/main.go":                              {"// #7\n", true},
		"defaults/routing.yaml":                             {"# #7\n", true},
		"workline.go":                                       {"// #7\n", true},
		"roles/reviewer/code/gitlab.go":                     {"// https://gitlab.com/o/r/-/issues/7, git.example.org/o/r/pull/7, gitlab.com/o/r#7\n", false},
		"roles/reviewer/code/www.go":                        {"// https://www.github.com/JN0V/workline/issues/7\n", true},
	}
	items := map[string]map[string][]string{"reviewer": {"7": {"heldout/reviewer/wl-7-x.yaml"}}}
	allowed := map[string]string{"roles/reviewer/docs/allowed.md#7": "read, harmless", "roles/reviewer/gone.md#7": "stale"}
	var unused []string
	got := plantSeal(t, root, files, nil, items, allowed, &unused)
	var want []string
	for path, f := range files {
		if f.leak {
			want = append(want, path)
		}
	}
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Errorf("leaks in %v, want %v", got, want)
	}
	if !slices.Equal(unused, []string{"roles/reviewer/gone.md#7"}) {
		t.Errorf("unused allowed %v, want the stale one", unused)
	}
}

// plantSeal writes files under root and lists, once each, the files the
// seal reads as leaks; unused, when given, gets the allowed citations
// that matched nothing.
func plantSeal(t *testing.T, root string, files map[string]struct {
	text string
	leak bool
}, marks map[string][]string, items map[string]map[string][]string, allowed map[string]string, unused ...*[]string) []string {
	t.Helper()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil { // the seal reads git's list
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for path, f := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	leaks, notUsed, err := sealLeaks(root, marks, items, allowed)
	if err != nil {
		t.Fatal(err)
	}
	if len(unused) > 0 {
		*unused[0] = notUsed
	}
	var got []string
	for _, l := range leaks {
		if p := filepath.ToSlash(strings.Fields(l)[0]); !slices.Contains(got, p) {
			got = append(got, p)
		}
	}
	sort.Strings(got)
	return got
}

// tuningPath: a file a role is tuned through: its prompts, a skill, its
// settings or code, or a tuning case.
func tuningPath(p string) bool {
	parts := strings.Split(filepath.ToSlash(p), "/")
	if len(parts) >= 3 && parts[0] == "roles" && slices.Contains([]string{"prompts", "code", "role.yaml"}, parts[2]) || parts[0] == "skills" {
		return true
	}
	for _, pre := range []string{"tests/evaluation/cases/", "tests/evaluation/replay/", "tests/evaluation/meaning/points.yaml"} {
		if strings.HasPrefix(filepath.ToSlash(p), pre) {
			return true
		}
	}
	return false
}

// mixesHeldOut is, of a change's paths, those that tune a role and those
// of the held-out set, when it holds both; nil when it does not. A case
// moved to the tune set (its held-out file among the paths, its replay
// file of the same role and name) tunes nothing: it leaves the set.
func mixesHeldOut(paths []string) (tuning, held []string) {
	for _, p := range paths {
		moved := strings.Replace(filepath.ToSlash(p), "tests/evaluation/replay/", "tests/evaluation/heldout/", 1)
		switch {
		case strings.HasPrefix(filepath.ToSlash(p), "tests/evaluation/heldout/"):
			held = append(held, p)
		case moved != filepath.ToSlash(p) && slices.Contains(paths, moved):
		case tuningPath(p):
			tuning = append(tuning, p)
		}
	}
	if len(tuning) == 0 || len(held) == 0 {
		return nil, nil
	}
	return tuning, held
}

// TestMixesHeldOut: given a change's paths, when they tune a role and
// touch the held-out set, then both are named; one side alone, or a case
// moved to the tune set, nothing.
func TestMixesHeldOut(t *testing.T) {
	prompt, code, tuneCase := "roles/reviewer/prompts/policy.md", "roles/tester/code/write.go", "tests/evaluation/replay/reviewer/dc-1-x.yaml"
	held, ref, doc := "tests/evaluation/heldout/reviewer/wl-1-x.yaml", "tests/evaluation/heldout/reference.yaml", "roles/reviewer/README.md"
	for _, c := range []struct {
		paths       []string
		tuned, kept int
	}{
		{[]string{prompt, held}, 1, 1},
		{[]string{"skills/five-whys/SKILL.md", held}, 1, 1},
		{[]string{code, tuneCase, ref}, 2, 1},
		{[]string{prompt, code, doc}, 0, 0},
		{[]string{held, ref, doc, "tests/evaluation/heldout_test.go"}, 0, 0},
		{[]string{held, ref, "tests/evaluation/replay/reviewer/wl-1-x.yaml"}, 0, 0}, // moved to the tune set
		{[]string{held, ref, "tests/evaluation/replay/reviewer/wl-1-x.yaml", prompt}, 1, 2},
	} {
		tuning, h := mixesHeldOut(c.paths)
		if len(tuning) != c.tuned || len(h) != c.kept {
			t.Errorf("%v: tuning %v, held out %v", c.paths, tuning, h)
		}
	}
}

// TestHeldOutChangedAlone refuses a change that tunes a role and touches
// the held-out set together: the commits since its merge base with
// WORKLINE_HELDOUT_BASE (origin/main by default). With no such base, as
// in a shallow clone, it says so and is skipped.
func TestHeldOutChangedAlone(t *testing.T) {
	base := os.Getenv("WORKLINE_HELDOUT_BASE")
	if base == "" {
		base = "origin/main"
	}
	mb, err := exec.Command("git", "-C", "../..", "merge-base", base, "HEAD").Output()
	if err != nil {
		t.Skipf("no merge base with %s: the change's range is unknown, not checked", base)
	}
	// --no-renames: a moved case lists both its paths.
	out, err := exec.Command("git", "-C", "../..", "diff", "--name-only", "--no-renames", strings.TrimSpace(string(mb)), "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if tuning, held := mixesHeldOut(strings.Fields(string(out))); tuning != nil {
		t.Errorf("this change tunes a role (%s) and touches the held-out set (%s): one pull request each", strings.Join(tuning, ", "), strings.Join(held, ", "))
	}
}

// TestHeldOut plays the roles on the held-out set, rows marked heldout in
// results.tsv. It calls a real agent and costs tokens.
func TestHeldOut(t *testing.T) {
	onDemand(t)
	evaluate(t, "heldout/*/*.yaml")
}

// TestHeldOutNotScored: given a held-out case played, when its
// reference is pending or split, then it is skipped with the owner's
// reason, its checks not asked, and no row reaches results.tsv; when it
// is send-back or accept, its row is written. With no agent.
func TestHeldOutNotScored(t *testing.T) {
	results := filepath.Join(t.TempDir(), "results.tsv")
	if err := os.WriteFile(results, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_EVAL_RESULTS", results)
	t.Setenv("WORKLINE_EVAL_KEEP", "")
	if why := notScored(reference{Verdict: "out", By: "the owner"}); why != "" {
		t.Errorf("out: %q, want \"\": a case out is never played", why)
	}
	for _, v := range []string{"pending", "split", "send-back", "accept"} {
		c := &caseFile{Case: "product-owner/wl-1-stub", Grade: []map[string]any{{"status": "ok"}}}
		r := &run{res: result{Status: "ok", Applied: []string{"comment"}, RunDir: t.TempDir()}}
		why := notScored(reference{Verdict: v, By: "the owner, 2026-12-18: a stub"})
		var played *testing.T
		t.Run(v, func(t *testing.T) {
			played = t
			scoreRun(t, c, r, why, func(score string, failed []string) string { return v + "\t" + score })
		})
		data, err := os.ReadFile(results)
		if err != nil {
			t.Fatal(err)
		}
		row := slices.ContainsFunc(strings.Split(string(data), "\n"), func(l string) bool { return strings.HasPrefix(l, v+"\t") })
		if scored := v == "send-back" || v == "accept"; row != scored || played.Skipped() == scored {
			t.Errorf("%s: row written %v, skipped %v; want a row %v", v, row, played.Skipped(), scored)
		}
		if !strings.Contains(why, "the owner, 2026-12-18") && (v == "pending" || v == "split") {
			t.Errorf("%s: %q does not give the owner's reason", v, why)
		}
	}
}

// TestHeldOutScorer asks the judge each case's questions on what the role
// really produced, and says where it agrees with the owner: a case is
// sent back when a question is answered no. WORKLINE_JUDGE names the
// judge; another model than the role's own where it can be.
// WORKLINE_HELDOUT_TOKENS, when set, stops asking once the judge's calls
// have used that many tokens. -run narrows the cases
// (TestHeldOutScorer/developer/). Each case appends a row to results.tsv,
// `scorer/<case>`: 1/1 where the scorer agrees, the judge's tokens in
// `judge tokens`.
func TestHeldOutScorer(t *testing.T) {
	onDemand(t)
	if os.Getenv("WORKLINE_JUDGE") == "" {
		t.Skip("set WORKLINE_JUDGE: the scorer is the judge")
	}
	budget, _ := strconv.Atoi(os.Getenv("WORKLINE_HELDOUT_TOKENS"))
	var spent atomic.Int64
	var mu sync.Mutex
	var rows []string
	cases := loadHeldOut(t)
	refs := loadReferences(t)
	if err := heldOutClean("../.."); err != nil {
		t.Fatal(err)
	}
	version := heldOutVersion("../..")
	files := make([]string, 0, len(cases))
	for f := range cases {
		files = append(files, f)
	}
	sort.Strings(files)
	t.Cleanup(func() {
		agree := 0
		for _, r := range rows {
			if strings.HasSuffix(r, "| yes |") {
				agree++
			}
		}
		t.Logf("scorer and reference agree on %d of %d; the judge used %d tokens\n| case | reference | scorer | agree |\n|---|---|---|---|\n%s",
			agree, len(rows), spent.Load(), strings.Join(rows, "\n"))
	})
	for _, f := range files {
		c := cases[f]
		t.Run(c.Case, func(t *testing.T) {
			t.Parallel()
			if v := refs[c.Case].Verdict; v == "split" || v == "pending" || v == "out" {
				t.Skip("no reference to score against: " + refs[c.Case].By)
			}
			if budget > 0 && spent.Load() >= int64(budget) {
				t.Skipf("token guard: %d of %d spent", spent.Load(), budget)
			}
			out, err := outputText(t, c)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			r := &run{output: out, measure: "heldout"}
			_, failed, skipped := grade(c, r)
			spent.Add(int64(r.judgeTokens))
			want := refs[c.Case].Verdict
			row, verdict := scorerRow(version, os.Getenv("WORKLINE_JUDGE"), c.Case, want, r, failed, skipped, start)
			if err := appendResult(row); err != nil {
				t.Fatal(err)
			}
			if len(skipped) > 0 {
				t.Fatalf("not scored: %s", strings.Join(skipped, "; "))
			}
			agree := map[bool]string{true: "yes", false: "no"}[verdict == want]
			t.Logf("%s: reference %s, scorer %s, %d tokens; %s", c.Case, want, verdict, r.judgeTokens, strings.Join(failed, "; "))
			mu.Lock()
			rows = append(rows, fmt.Sprintf("| %s | %s | %s | %s |", c.Case, want, verdict, agree))
			sort.Strings(rows)
			mu.Unlock()
		})
	}
}

// TestHeldOutScorerReplay asks the judge again each held-out point on
// runs kept by WORKLINE_EVAL_KEEP, with today's material and points, no
// role re-run: a change to the judge's material or to a point is
// measured on the same runs. WORKLINE_HELDOUT_REPLAY names the kept
// folder (<case>/<time>-<score>/ each, as keepRun writes them);
// WORKLINE_HELDOUT_POINTS, when set, the point tags asked (comma
// separated); -run narrows the cases (TestHeldOutScorerReplay/tester/).
// WORKLINE_HELDOUT_TOKENS, when set, stops asking past that many tokens.
// The verdicts go to rejudged.tsv in that folder, a point a line: case,
// run, point, yes, no or not asked, the judge's reason, its tokens. A
// point is not asked when the run's change was not kept (keptChangeLost).
func TestHeldOutScorerReplay(t *testing.T) {
	onDemand(t)
	dir := os.Getenv("WORKLINE_HELDOUT_REPLAY")
	if os.Getenv("WORKLINE_JUDGE") == "" || dir == "" {
		t.Skip("set WORKLINE_JUDGE and WORKLINE_HELDOUT_REPLAY (a WORKLINE_EVAL_KEEP folder)")
	}
	cases := map[string]*caseFile{}
	for _, c := range loadHeldOut(t) {
		cases[c.Case] = c
	}
	var only []string
	if p := os.Getenv("WORKLINE_HELDOUT_POINTS"); p != "" {
		only = strings.Split(p, ",")
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "*", "*", "result.json"))
	sort.Strings(kept)
	budget, _ := strconv.Atoi(os.Getenv("WORKLINE_HELDOUT_TOKENS"))
	var mu sync.Mutex
	var lines []string
	var spent, judged atomic.Int64
	t.Cleanup(func() {
		if judged.Load() == 0 {
			t.Logf("no point judged: rejudged.tsv left as it was")
			return
		}
		sort.Strings(lines)
		out := filepath.Join(dir, "rejudged.tsv")
		if err := os.WriteFile(out, []byte(strings.Join(lines, "")), 0o644); err != nil {
			t.Error(err)
		}
		t.Logf("%d points judged again, %d tokens: %s", judged.Load(), spent.Load(), out)
	})
	for _, res := range kept {
		at := filepath.Dir(res)
		c := cases[strings.Replace(filepath.Base(filepath.Dir(at)), "_", "/", 1)]
		if c == nil {
			continue // a tuning case's run
		}
		t.Run(c.Case+"/"+filepath.Base(at), func(t *testing.T) {
			t.Parallel()
			r, err := readKept(at)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(forgeFile(r)); c.Run.Role == "product-owner" && err != nil {
				t.Skip("kept with no forge.json: the issues the run left are not there to judge")
			}
			for _, g := range c.Grade {
				q, ok := g["judge"]
				if !ok {
					continue
				}
				name, question := judgeName(fmt.Sprint(q))
				if only != nil && !slices.Contains(only, strings.Trim(name, " []")) {
					continue
				}
				before := r.judgeTokens
				said, why := "not asked", ""
				switch {
				case keptChangeLost(c, r):
					why = "change not kept: the run pushed a branch, its change.diff holds none (kept before keepRun kept pushed branches)"
				case budget > 0 && spent.Load() >= int64(budget):
					why = fmt.Sprintf("token guard: %d of %d spent", spent.Load(), budget)
				default:
					var err error
					why, err = judge(question, c, r)
					said = "yes"
					switch {
					case err != nil:
						said, why = "not asked", err.Error()
					case why != "":
						said = "no"
					}
				}
				if said != "not asked" {
					judged.Add(1)
				}
				spent.Add(int64(r.judgeTokens - before))
				t.Logf("%s%s: %s %s", c.Case, name, said, why)
				mu.Lock()
				lines = append(lines, strings.Join([]string{c.Case, filepath.Base(at), strings.TrimSpace(name), said,
					strings.Join(strings.Fields(why), " "), fmt.Sprint(r.judgeTokens - before)}, "\t")+"\n")
				mu.Unlock()
			}
		})
	}
}

// keptChangeLost says a kept run's change is not there to judge: a
// tester or developer run that opened a pull request, or a developer's
// (it pushes its fix), whose change.diff holds no branch pushed. keepRun
// kept the working tree alone before it kept pushed branches, an empty
// diff then: the judge, asked, would say no to a change it cannot see.
func keptChangeLost(c *caseFile, r *run) bool {
	if r.kept == "" || (c.Run.Role != "tester" && c.Run.Role != "developer") {
		return false
	}
	pushes := c.Run.Role == "developer"
	if _, err := os.Stat(filepath.Join(r.res.RunDir, "out", "merge-request.yaml")); r.res.RunDir != "" && err == nil {
		pushes = true
	}
	data, _ := os.ReadFile(filepath.Join(r.kept, "change.diff"))
	return pushes && !bytes.HasPrefix(data, []byte("# the branch "))
}

// readKept is a run keepRun kept, as the judge reads it: its result, its
// change and forge from the folder, its run folders moved there.
func readKept(dir string) (*run, error) {
	data, err := os.ReadFile(filepath.Join(dir, "result.json"))
	if err != nil {
		return nil, err
	}
	r := &run{kept: dir}
	if err := json.Unmarshal(data, &r.res); err != nil {
		return nil, fmt.Errorf("%s: %v", dir, err)
	}
	var v *verdict.Verdict
	if r.res.RunDir != "" {
		r.res.RunDir = filepath.Join(dir, "runs", filepath.Base(r.res.RunDir))
		v, _ = verdict.Read(filepath.Join(r.res.RunDir, "out", "verdict.yaml"))
	}
	// A run kept before result.json held each finding's level: its
	// verdict, in its run folder, still does. A finding with no level
	// that the verdict does not hold reads as of a level unknown, never
	// as blocking.
	for i, f := range r.res.Findings {
		if f.Level != "" {
			continue
		}
		r.res.Findings[i].Level = "unknown"
		if v == nil {
			continue
		}
		for _, w := range v.Findings {
			if w.Rule == f.Rule && w.Where == f.Where && w.Message == f.Message {
				r.res.Findings[i].Level = w.Level
				break
			}
		}
	}
	return r, nil
}

// scorerRow is a scored case's row of results.tsv, apart from the role's
// own runs (`scorer/<case>`): 1/1 where the scorer's verdict is the
// reference's, 0/1 where not, empty when not scored; the judge's tokens
// in `judge tokens`. It returns the scorer's verdict too.
func scorerRow(version, judgeSpec, kase, want string, r *run, failed, skipped []string, start time.Time) (row, verdict string) {
	verdict, score := "accept", "1/1"
	if len(failed) > 0 {
		verdict = "send-back"
	}
	if verdict != want {
		score = "0/1"
	}
	if len(skipped) > 0 {
		score = ""
	}
	return resultRow(version, judgeSpec, "scorer/"+kase, score, r, append(slices.Clone(failed), skipped...), start), verdict
}

// outputText is what the role really produced, for the judge: its
// words, then its change from the repository's mirror, cut as the judge's
// diff is.
func outputText(t *testing.T, c *caseFile) (string, error) {
	o := c.Output
	parts := slices.DeleteFunc([]string{strings.TrimSpace(o.Text)}, func(s string) bool { return s == "" })
	if o.Head != "" {
		work := t.TempDir()
		mirror, err := mirrorWith(work, hermetic(), c.Given.Clone.Repo, o.Head)
		if err != nil {
			return "", err
		}
		diff, err := exec.Command("git", "-C", mirror, "diff", o.Base, o.Head).Output()
		if err != nil {
			return "", fmt.Errorf("the change %s..%s: %v", o.Base, o.Head, err)
		}
		if len(diff) > 60000 {
			diff = append(diff[:60000], "\n[cut]\n"...)
		}
		parts = append(parts, "```diff\n"+string(diff)+"```")
	}
	return strings.Join(parts, "\n\n"), nil
}

// TestHeldOutReachesItsRole plays each held-out case with an agent that
// fails at once: each must reach its role's agent call, and leave the
// test's own checkout as it was (heldout.md). Run only when -run names it.
func TestHeldOutReachesItsRole(t *testing.T) {
	onDemand(t)
	self, _ := filepath.Abs("../..")
	tmp := filepath.Join(self, ".heldout-tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	before := checkoutState(t, self)
	t.Cleanup(func() { // after every case
		if after := checkoutState(t, self); after != before {
			t.Errorf("a played case changed the test's own checkout:\nbefore:\n%s\nafter:\n%s", before, after)
		}
		_ = os.RemoveAll(tmp)
	})
	refs := loadReferences(t)
	files, _ := filepath.Glob("heldout/*/*.yaml")
	sort.Strings(files)
	for _, f := range files {
		c, err := readHeldOut(f, refs)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(c.Case, func(t *testing.T) {
			t.Parallel()
			if n := missing(&c); n != "" {
				t.Skip("skipped: no toolchain: " + n)
			}
			r, err := play(t, &c, probeAgent)
			if err != nil {
				t.Fatal(err)
			}
			if ownCalls(r) == 0 {
				t.Error(unreached(&c, r))
			}
		})
	}
}
