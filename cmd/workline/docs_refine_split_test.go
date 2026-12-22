package main_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// refineDir is the folder of the refine pages, from the repository's root.
const refineDir = "docs/spec/backlog-acts"

var (
	refineLinkTarget = regexp.MustCompile(`\]\([^)]*\)`)
	// A Go name's package, which a move of its code changes.
	refineQualifier = regexp.MustCompile("`(backlog|acts|record)\\.([A-Z])")
	refineHeading   = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*$`)
	refineAnyLink   = regexp.MustCompile(`((?:[\w.-]+/)*refine(?:-[\w-]+)?\.md)#([\w-]+)`)
	refineIndexLink = regexp.MustCompile(`\]\((?:\./)?(refine-[^)#\s]*\.md)`)
)

// refineOldHeadings are the section headings of refine.md before it was split.
var refineOldHeadings = []string{
	"Refining to ready",
	"A question nobody answers",
	"No test possible: a proof kind picked",
	"A blocked issue read again",
	"Its size at ready",
	"Granting a size",
	"The tester's Verification",
	"A body's footer",
	"Naming its sources",
}

// refineRewritten maps a line of the old refine.md, rewritten on purpose
// since the split, to the line of a page that now stands in its place.
var refineRewritten = map[string]string{
	// #3015: drafts past the wait are the agent's to weigh, never readied
	// by the engine on the delay alone.
	"  `workline:draft`, or a person's later comment. Past it, the engine": "  `workline:draft`, or a person's later comment. Past it, the agent is",
	// #3184: a section a refine keeps is a warning, said.
	"  or one the role wrote before — is never rewritten (`section-kept`), but": "  or one the role wrote before — is never rewritten (`section-kept`, a",
	// #3184: the weigh is the one, said.
	"  moves the issue to ready with no agent, its draft marks out, a line": "  told once a wait (`State.DraftsTold`) and weighs them, told this is",
	"  under Assumptions saying the draft was taken as written; an agent's": "  the one weigh: its `ready` takes them as written, its draft marks out,",
	"  `ready` passes so too. At `cautious`, `ready` still needs a person;": "  the drafts wait for one (`drafts-wait-judgement`). At `cautious`, `ready` still needs a person;",
	// #2569: the late-answer mark is written with the login bare, never an @.
	"  (`assumed-at`) marks each line \"Answered by @x on <day>: their answer": "  \"Answered by <login> on <day>: their answer stands over it\", the",
	"  stands over it\", with no agent, and is read as a person's comment on":  "  agent, and is read as a person's comment on",
	// The engine states facts, the role judges: an ask beside a sources is
	// asked, the role judging what the code answers.
	"  ([below]()). An `ask` beside a `sources` the same run does alone for":   "  ([below]()). An `ask` beside a `sources` for the same issue is asked;",
	"  the same issue is not asked (`code-first`, `codeFirst`): the issue is":  "  the code named is read at the next run all the same. Whether the code",
	"  read again with that code first, and its reporter never asked what the": "  answers the question is the role's to judge: its prompt says never to",
	"  code answers ([#548]()),": "  ask what the code answers",
	"  nor, for an imported issue, what the file it came from says around its": "  ([#548]()), nor, for an",
	"  item: the task gives it ([Reading]()).":                                 "  task gives it ([Reading]()).",
	// The same sources named again are no refusal, only said.
	"([#951]()). The sources its":                                          "([#951]()). Sources its",
	"state names already, their code given in the run, are dropped":        "state names already, their code given in the run, are nothing new to",
	"(`sources-same`): named again, the issue would only be read again. A": "([ADR-0078]()). A",
	// A ready quoting an answer is taken. A prose Validation holds no
	// ready: it goes to its tests, the tester naming its scenarios; a
	// person's is never proposed rewritten only to name them (#3028).
	"  the role's own text, the agent is told once a body to rewrite it (a":       "  the agent is told once a body to rewrite it (a `refine`, the",
	"  `refine`, the Validation among those it revises); a person's, a person":    "  Validation among those it revises). A person's prose goes on to its",
	"  rewrites it, the agent told to `ask` its reporter.":                        "  name them: a correction (`correct`) is for a fact the repository",
	"  with none of these — prose — is held in refine where the tester is routed": "  with none of these — prose — holds no `ready`: a person may write it",
	"  (`scenarios-unread`): the Definition of Ready of Tests is named":           "  so. Where the tester is routed, the role's own prose the product",
	"  scenarios. It is said on the issue in the role's comment with the":         "  owner rewrites as scenarios, and the spec reviewer reads the rewrite:",
	"  form expected, and kept until it reads":                                    "  tests as they wrote it, the tester naming its scenarios from their",
	"  [#1019]()):": "  [#1019](),",
	"  project routes the tester, an issue whose Validation names scenarios": "  project routes the tester, the issue gets `workline:needs-tests`",
	"  gets `workline:needs-tests` instead: the tester's result makes it":    "  instead, its Validation in prose too: the tester's result makes it",
	"  did not write since it last read it) answers it; on any":              "  did not write since it last read it) answers it. The role reads an",
	// #3196: a person's answer the ready quotes takes the drafts.
	"  issue, never in a proposal (`not-ready` otherwise, naming what is": "  issue, never in a proposal —, or a person's answer the `ready` quotes",
	"  missing); a mark left in a section a person edited is taken out.":  "  `not-ready` otherwise, naming what is missing; a mark left in a",
	// #3028: what a person's comment settles, the product owner writes
	// into the body; until then the developer takes the comment.
	// #3201: what a comment settles in a person's section is proposed
	// for their yes; the task quotes it, who and when.
	"  Scope on an issue holding a person's comment the role has not read —":  "  On an issue holding a person's comment the role has not read:",
	"  an answer to the reviewer's question among them: what it settles goes": "  what it settles for the Scope goes there, the tester reading the body",
	"  into the Scope, the tester and the developer building from the body,":  "  alone, and until it is there the developer takes the comment over the",
	"  never from its comments. The task quotes those comments":               "  The task quotes those comments, who and when",
	"  ([#1331]()). It gives": "  [#3028]()). It gives",
	// `Draft:` sections, all an issue lacks, wait on a person's yes.
	"  accepts it ([#1019]()). Done, the issue gets": "  accepts it ([#1019]()).",
	// A rewrite lifts no block: the engine's own unblock went with the
	// "left lacking" block it lifted.
	"- **A `refine` alone**, on an issue the line blocked from refine for":    "- **A `refine` alone** moves nothing: a rewrite lifts no block. The",
	"  the product owner's own read left lacking, its text rewritten and no":  "  engine's own move back to refine",
	"  `unblock`, `blocked`, `close` nor `split` on it: the engine moves it":  "  block it lifted, \"left lacking\", which no issue gets now: such an",
	"  back to refine in the same run, said as an `unblock`. The read it was": "  issue waits on its reporter in refine instead.",
	"  blocked on is gone, so it is read again in refine as it stands, not":   "  issue waits on its reporter in refine instead.",
	"  left blocked a week more": "  issue waits on its reporter in refine instead.",
	"  ([#1206]()). A refine":    "  ([#1206]()) went with the",
	"  proposed or dropped moves nothing; nor does any refine on a block a": "- **A `refine` alone** moves nothing: a rewrite lifts no block. The",
	"  person or another role made, or one on a run's size: a rewrite does": "- **A `refine` alone** moves nothing: a rewrite lifts no block. The",
	"  not lift those.": "- **A `refine` alone** moves nothing: a rewrite lifts no block. The",
	// A kept ready on a prose Validation stays ready: said as it is.
	"  too while it has no Draft of the tester's open nor a proof kind": "  too while its Validation names scenarios and it has no Draft of the",
	"  recorded; otherwise its labels stay":                             "  tester's open nor a proof kind recorded; otherwise its labels stay,",
	// Only a near copy is dropped.
	"    design. Past `repeated-percent-max` (40 by default, 1 to 100), the": "    design. Past `repeated-percent-weigh-at` (90 by default, 1 to 100: a near copy), the",
	// A count opens a judgement (2026-12-16): a repeat waits for the
	// role's next read; a kind undone often is weighed, not proposed
	// everywhere.
	"    draft is left out, the rest of the refine kept (`repeated`, said),":  "    draft is not written in that run, the rest of the refine kept (`repeated`, said),",
	"    again what is above it.\" A person's text is only read; what a":      "    then is written as it weighed. A person's text is only read; what a",
	"  proposed only where a person undid one on that issue, or `undone-max`": "  proposed only where a person undid one on that issue (ADR-0038). One",
	"  across the issues (ADR-0038). One proposed before, still waiting, is":  "  proposed only where a person undid one on that issue (ADR-0038). One",
	"  done at the next run with no agent. One bearing neither label is":      "  proposed before, still waiting, is done at the next run with no agent.",
	"  dropped (`unready-not-ready`). No quote; the state must read.":         "  One bearing neither label is dropped (`unready-not-ready`). No quote;",
	// #2947: `large` doubles the backstop, the product owner asked first.
	"- **Never the backstop**: the issue's runs in all still stop at 4× its": "- **`large` doubles the backstop too**: the issue's runs in all stop",
	"  normal, for a person": "  at 8× its normal. At its backstop, the product owner is asked once to",
	// A count is an indicator: past about 5 files, kept and said.
	"The files, or folders, must be in the commit the run is on (1 to 5;":       "The files, or folders, must be in the commit the run is on, one at least",
	"`sources-unknown` otherwise). A quote, when given, is found in one of the": "`why`). A quote, when given, is found in one of the",
	// A refine's sources past about 5 are kept and said, never cut.
	"  marker alone; the role now writes the marker alone. Scope names every file the change edits; up to 5 of them are its `sources` (1 to 5, in": "  marker alone; the role now writes the marker alone. Scope names every file the change edits; about 5 of them are its `sources` (in",
	"  the commit, as for naming its sources), which the issue's state gets when":                                                                  "  agent's reason, `sources-unknown`), which the issue's state gets when",
	// #3104: an earlier engine's `plain` and `description` are no longer read.
	"  opening (`wrote: {Description: …}`), an import's key, or an earlier":    "  opening (`wrote: {Description: …}`) or an import's key; opened before that digest",
	"  engine's rewrite in plain words (`plain`); opened before that digest":   "  opening (`wrote: {Description: …}`) or an import's key; opened before that digest",
	"  - A `description` given apart, as an earlier engine asked, is left out": "    was proposed, the top taken only if it said so.",
	"    (`description-kept`, said).":                                          "    was proposed, the top taken only if it said so.",
	// #3198: the Scope is prose, written whole as the role gives it: its
	// paths are no longer checked, a source not found only leaves the
	// sources; a guessed Scope or one on an unread comment is no special
	// case. A line removed outright maps to "" (a page's blank line).
	"  names that the commit holds (`.PathsIn`). A Scope naming none, or":      "  names that the commit holds (`.PathsIn`). A source the commit does",
	"  a path the commit does not hold, is left out, the rest of the refine":   "  not hold is left out of them, said (`source-not-found`), but a file",
	"  written (`scope-without-files`, said in the summary with what a person": "",
	"  may do). Each path the Scope writes in backticks is the developer's":    "  itself is prose, written as the role gives it, whole: its paths are",
	"  hint, so each must be found":                                            "  the developer's hint",
	"  ([ADR-0065, change 2](),":                                               "  ([ADR-0065, change 2]()),",
	"  [#1228](); `work.Unfound`):":                                            "",
	"  a file or folder the commit holds, a glob matching one of its files,":   "  never checked to leave it or a line of it out; a person's Scope it",
	"  or a file to create on a line `New:`. A Scope naming only new files,":   "",
	"  each on a `New:` line, needs no `sources`. A word with no `/` (a name,": "",
	"  `os.Getenv`) is no path to check, nor one the repository's ignore":      "",
	"  rules match: a file the build writes, `app/build/outputs/…`, is a":      "",
	"  value in the Scope": "",
	"  ([#1411]()). A file the developer asked the Scope widened with, on its":                                  "  the developer asked the Scope widened with, on its blocked issue: its",
	"  blocked issue, is kept though the commit does not hold it: its pull":                                     "  the developer asked the Scope widened with, on its blocked issue: its",
	"  request adds it ([#1061]()).":                                                                            "  pull request adds it",
	"  That widening left out, an `unblock` beside it is refused":                                               "",
	"  (`scope-not-widened`): the issue stays blocked. Nothing to add drops the act (`nothing-to-refine`). The": "  rewrites is said `Changed: Scope` on the issue. Nothing to add drops the act (`nothing-to-refine`). The",
	"  Its paths, checked as above, are kept as the issue's sources, the":                                       "  Its sources, checked as above, are kept as the issue's, the",
	"  ([#1228]()) — is the role's to rewrite: once its code is given,":                                         "  ([#1228]()) — holds no",
	"  a refine's new Scope replaces it, never dropped as there already":                                        "  other issue back; once its code is given, a refine's new Scope",
	"  ([#1126]()). So is a": "  replaces it ([#1126]()).",
	// #3219: the note is said beside a proposal.
	"  summary (`nothing-proposed`) and on the issue, in the role's comment": "  summary (`nothing-proposed`) and on the issue, in the role's comment,",
}

// refineSplitPages lists the refine-*.md pages, from the repository's root.
func refineSplitPages(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(userRepo, refineDir, "refine-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	var pages []string
	for _, f := range files {
		pages = append(pages, refineDir+"/"+filepath.Base(f))
	}
	sort.Strings(pages)
	return pages
}

// refineAnchors reads the headings of a file, outside fenced code, and
// the anchors they make.
func refineAnchors(t *testing.T, rel string) (headings []string, anchors map[string]bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(userRepo, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	anchors = map[string]bool{}
	fenced := false
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
			continue
		}
		m := refineHeading.FindStringSubmatch(l)
		if fenced || m == nil {
			continue
		}
		headings = append(headings, m[1])
		var b strings.Builder
		for _, r := range strings.ToLower(m[1]) {
			switch {
			case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
				b.WriteRune(r)
			case r == ' ':
				b.WriteRune('-')
			}
		}
		anchors[b.String()] = true
	}
	return headings, anchors
}

// Pages exist
//
// Given the change is merged on its branch,
// When I list docs/spec/backlog-acts/,
// Then refine.md is an index linking to at least 3 refine-*.md pages, each
// page is at most 200 lines, and each page has a non-empty `sources` list in
// its header.
func TestRefineSplitPagesExist(t *testing.T) {
	pages := refineSplitPages(t)
	if len(pages) < 3 {
		t.Fatalf("%s holds %d refine-*.md pages, want at least 3: %v", refineDir, len(pages), pages)
	}
	index, err := os.ReadFile(filepath.Join(userRepo, refineDir, "refine.md"))
	if err != nil {
		t.Fatal(err)
	}
	linked := map[string]bool{}
	for _, m := range refineIndexLink.FindAllStringSubmatch(string(index), -1) {
		if slices.Contains(pages, refineDir+"/"+m[1]) {
			linked[m[1]] = true
		}
	}
	if len(linked) < 3 {
		t.Errorf("refine.md links to %d refine-*.md pages, want at least 3", len(linked))
	}
	for _, page := range append([]string{refineDir + "/refine.md"}, pages...) {
		data, err := os.ReadFile(filepath.Join(userRepo, filepath.FromSlash(page)))
		if err != nil {
			t.Fatal(err)
		}
		if n := len(strings.Split(strings.TrimRight(string(data), "\n"), "\n")); n > 200 {
			t.Errorf("%s has %d lines, want at most 200", page, n)
		}
	}
	for _, page := range pages {
		sources, has, _ := userPageRead(t, page)
		if !has || len(sources) == 0 {
			t.Errorf("%s: `sources` is missing or empty", page)
		}
	}
}

// Sources are precise
//
// Given each new refine-*.md page,
// When I read its `sources` list,
// Then it has 1 to 5 entries, each a path that exists in the repository, and
// no entry is the repository root or a folder holding more than 20 files.
func TestRefineSplitSourcesArePrecise(t *testing.T) {
	docsTestsOnly(t)
	pages := refineSplitPages(t)
	if len(pages) == 0 {
		t.Fatalf("%s holds no refine-*.md page", refineDir)
	}
	for _, page := range pages {
		sources, _, _ := userPageRead(t, page)
		if len(sources) < 1 || len(sources) > 5 {
			t.Errorf("%s: %d `sources` entries, want 1 to 5", page, len(sources))
		}
		for _, src := range sources {
			p, _, _ := strings.Cut(src, "#")
			if c := path.Clean(strings.TrimSpace(p)); c == "." || c == "/" || p == "" {
				t.Errorf("%s: source %q is the repository root", page, src)
				continue
			}
			info, err := os.Stat(filepath.Join(userRepo, filepath.FromSlash(p)))
			if err != nil {
				t.Errorf("%s: source %q is not in the repository", page, src)
				continue
			}
			if !info.IsDir() {
				continue
			}
			files := 0
			_ = filepath.WalkDir(filepath.Join(userRepo, filepath.FromSlash(p)), func(_ string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					files++
				}
				return nil
			})
			if files > 20 {
				t.Errorf("%s: source %q is a folder holding %d files, want at most 20", page, src, files)
			}
		}
	}
}

// Nothing dropped, headings unchanged
//
// Given the old refine.md,
// When I compare its section headings with the headings of refine.md and
// the refine-*.md pages,
// Then every old heading appears, with the same text, in exactly one of them.
func TestRefineSplitKeepsEveryHeading(t *testing.T) {
	pages := refineSplitPages(t)
	if len(pages) < 3 {
		t.Fatalf("%s holds %d refine-*.md pages: refine.md is not split", refineDir, len(pages))
	}
	where := map[string][]string{}
	for _, page := range append([]string{refineDir + "/refine.md"}, pages...) {
		headings, _ := refineAnchors(t, page)
		for _, h := range headings {
			where[h] = append(where[h], page)
		}
	}
	for _, h := range refineOldHeadings {
		if got := where[h]; len(got) != 1 {
			t.Errorf("heading %q appears %d times (%v), want exactly once", h, len(got), got)
		}
	}
}

// Body text kept
//
// Given the old refine.md,
// When I check that every non-blank line of it (outside the front matter and
// the index links) is found word for word in refine.md or one refine-*.md
// page,
// Then none is missing, so no body was dropped under a kept heading.
//
// The old text is the latest version in the whole history of refine.md,
// every side of a merge followed, that still holds all its sections: a
// sentence removed on the main line before the split is not in it. A link's
// target is not compared: a section moved to another page changes the target
// of a link to it; nor a Go name's package, which a move of its code changes.
func TestRefineSplitKeepsEveryBodyLine(t *testing.T) {
	pages := refineSplitPages(t)
	if len(pages) < 3 {
		t.Fatalf("%s holds %d refine-*.md pages: refine.md is not split", refineDir, len(pages))
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", userRepo}, args...)...).Output()
		return string(out), err
	}
	// --full-history keeps the commits of every side of a merge, which the
	// default history simplification drops when the merge equals one parent;
	// --topo-order lists a commit before all its ancestors.
	log, err := git("log", "--full-history", "--topo-order", "--format=%H", "--", refineDir+"/refine.md")
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	old := ""
	for _, h := range strings.Fields(log) {
		text, err := git("show", h+":"+refineDir+"/refine.md")
		if err != nil {
			continue
		}
		whole := true
		for _, heading := range refineOldHeadings {
			if !regexp.MustCompile(`(?m)^#{1,6} ` + regexp.QuoteMeta(heading) + `$`).MatchString(text) {
				whole = false
				break
			}
		}
		if whole {
			old = text
			break
		}
	}
	if old == "" {
		t.Fatal("no version of refine.md in the history holds all its old sections")
	}
	if strings.HasPrefix(old, "---\n") {
		_, old, _ = strings.Cut(old[4:], "\n---\n")
	}
	norm := func(l string) string {
		l = refineQualifier.ReplaceAllString(l, "`.$2")
		return strings.TrimRight(refineLinkTarget.ReplaceAllString(l, "]()"), " \t\r")
	}
	kept := map[string]bool{}
	for _, page := range append([]string{refineDir + "/refine.md"}, pages...) {
		data, err := os.ReadFile(filepath.Join(userRepo, filepath.FromSlash(page)))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(data), "\n") {
			kept[norm(l)] = true
		}
	}
	missing := 0
	for _, l := range strings.Split(old, "\n") {
		if strings.TrimSpace(l) == "" || kept[norm(l)] {
			continue
		}
		if now, ok := refineRewritten[norm(l)]; ok && kept[norm(now)] {
			continue
		}
		if missing++; missing <= 10 {
			t.Errorf("a line of the old refine.md is in no page: %s", l)
		}
	}
	if missing > 10 {
		t.Errorf("%d lines of the old refine.md are in no page", missing)
	}
}

// Refine pages are not suspect
//
// Given refine.md split into linked pages, each with precise `sources`,
// When `workline docs --ai none` runs on the change's branch,
// Then no page from this split is listed as suspect.
func TestRefineSplitPagesNotSuspect(t *testing.T) {
	docsTestsOnly(t)
	pages := refineSplitPages(t)
	if len(pages) < 3 {
		t.Fatalf("%s holds %d refine-*.md pages: refine.md is not split", refineDir, len(pages))
	}
	listed := append([]string{refineDir + "/refine.md"}, pages...)
	out := userPageDocsRun(t, false)
	for _, m := range userSuspect.FindAllStringSubmatch(out, -1) {
		if slices.Contains(listed, m[1]) {
			t.Errorf("%s is listed as suspect:\n%s", m[1], m[0])
		}
	}
}

// Links hold
//
// Given every link to refine.md#... anywhere in the repository, found by
// searching all files (including docs/spec/backlog-acts.md,
// docs/spec/backlog-acts/autonomy.md, and comments that cite
// `Refining to ready` by heading),
// When I follow each after the change,
// Then it opens the page that now holds that heading, at that heading, and
// `workline docs --ai none` reports no broken link.
func TestRefineSplitLinksHold(t *testing.T) {
	docsTestsOnly(t)
	if len(refineSplitPages(t)) == 0 {
		t.Fatalf("%s holds no refine-*.md page: refine.md is not split", refineDir)
	}
	cache := map[string]map[string]bool{}
	err := filepath.WalkDir(userRepo, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > 2<<20 {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(userRepo, p)
		rel = filepath.ToSlash(rel)
		if rel == "cmd/workline/docs_refine_split_test.go" {
			return nil
		}
		for _, m := range refineAnyLink.FindAllStringSubmatch(string(data), -1) {
			target := path.Join(path.Dir(rel), m[1])
			if _, err := os.Stat(filepath.Join(userRepo, filepath.FromSlash(target))); err != nil {
				target = path.Clean(m[1])
				if _, err := os.Stat(filepath.Join(userRepo, filepath.FromSlash(target))); err != nil {
					t.Errorf("%s: the link to %s#%s opens no page", rel, m[1], m[2])
					continue
				}
			}
			if cache[target] == nil {
				_, cache[target] = refineAnchors(t, target)
			}
			if !cache[target][m[2]] {
				t.Errorf("%s: the link to %s#%s opens %s, which holds no such heading", rel, m[1], m[2], target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The links the issue names each need a new target: the page now holding
	// the heading, not the index.
	for _, file := range []string{"docs/spec/backlog-acts.md", refineDir + "/autonomy.md"} {
		data, err := os.ReadFile(filepath.Join(userRepo, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, m := range refineAnyLink.FindAllStringSubmatch(string(data), -1) {
			if m[2] != "granting-a-size" {
				continue
			}
			found++
			if path.Base(m[1]) == "refine.md" {
				t.Errorf("%s: the link to granting-a-size still opens the index refine.md", file)
			}
		}
		if found == 0 {
			t.Errorf("%s: no link to the heading Granting a size", file)
		}
	}
	out := userPageDocsRun(t, false)
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "dead-link") && strings.Contains(l, "refine") {
			t.Errorf("workline docs reports a broken link: %s", strings.TrimSpace(l))
		}
	}
}

// Index table
//
// Given the `Refining to ready` row of docs/spec/backlog-acts.md,
// When I read it after the change,
// Then each link in it points to the page that holds its heading, and its
// wording is otherwise unchanged.
func TestRefineSplitIndexTableRow(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(userRepo, "docs", "spec", "backlog-acts.md"))
	if err != nil {
		t.Fatal(err)
	}
	row := ""
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(l, "| [Refining to ready]") {
			row = l
		}
	}
	if row == "" {
		t.Fatal("docs/spec/backlog-acts.md has no `Refining to ready` row")
	}
	want := "| [Refining to ready]() | `refine`, `ready`, `unready`, `ask`; [a question nobody answers](), `assume`; " +
		"[a blocked issue read again](), `unblock`, `blocked`; [a count or a clock, weighed](), `weigh`; " +
		"[a body's footer](); [naming its sources](). |"
	if got := refineLinkTarget.ReplaceAllString(row, "]()"); got != want {
		t.Errorf("the row's wording changed:\n got: %s\nwant: %s", got, want)
	}
	for i, m := range regexp.MustCompile(`\]\(([^)]+)\)`).FindAllStringSubmatch(row, -1) {
		file, anchor, _ := strings.Cut(m[1], "#")
		target := path.Join("docs/spec", file)
		if _, err := os.Stat(filepath.Join(userRepo, filepath.FromSlash(target))); err != nil {
			t.Errorf("the link %s opens no page", m[1])
			continue
		}
		switch {
		case i == 0 && target != refineDir+"/refine.md":
			t.Errorf("the link %s should open the index refine.md", m[1])
		case i > 0 && path.Base(target) == "refine.md":
			t.Errorf("the link %s still opens the index: its heading moved to a refine-*.md page", m[1])
		}
		if anchor == "" {
			continue
		}
		if _, anchors := refineAnchors(t, target); !anchors[anchor] {
			t.Errorf("the link %s opens %s, which holds no such heading", m[1], target)
		}
	}
}
