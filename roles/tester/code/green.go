package tester

// The green proof, on the pull request that closes the issue, marked
// ready: each test the tester froze passes on the head, run once in a
// fresh checkout, again only when one is red, to tell flaky from red.
// With a draft-command naming {packages}, base and head run the folders
// of the tester's test files alone; the pull request's test job runs the
// whole suite. Required: the ids the tester's record keeps, and the new
// tests beside them in the folders run (roles/tester/docs/green-proof.md).

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
)

// greenRuns is how many times the head runs at most: a second run only
// when the first holds a red test, to tell a flaky test from a red one.
const greenRuns = 2

// green runs the green proof on HEAD, against the merge base of onto,
// the branch the pull request goes into (or a commit of it), and HEAD:
// today's base, not the older commit the record was written on (#2389);
// the record's base when onto is "" or not known here. A frozen test
// named from its file that no head id holds, while the head holds new
// tests it may run as, is the judge's to tell (renamed): a guess, such
// as which new test a frozen one was renamed to, may only pass; its miss
// goes to the judge, never a block (rule A of the decision record
// docs/adr/0065-code-only-what-converges-language-knowledge-in-packs.md).
// A new test red in one run of two is the judge's to weigh too (flaky):
// the count of runs alone never blocks.
func green(repo string, rec draftRecord, s Settings, onto string) (verdict.Verdict, *renamed, *flaky) {
	if v := unset(s); v != nil {
		v.Summary = "the green proof did not run"
		return *v, nil, nil
	}
	s.gated = true // the tester's gated tests run, judged (#2600)
	mb, err := greenBase(repo, onto, rec.Base)
	if err != nil {
		return *refuse("the green proof did not run", verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}), nil, nil
	}
	// The head's runs share one fresh checkout: a second build there is
	// the runner's cache, not a new compile (Go: 1 s, not 4.5 s, on
	// workline's tester package). A test that a run before it breaks is
	// flaky too: it fails on a person's second run.
	head, err := gitcmd.Output(repo, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return *refuse("the green proof did not run", verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}), nil, nil
	}
	head = strings.TrimSpace(head) // the commit run: its ids kept by its tree, even if HEAD moves meanwhile
	tree, done, f := checkout(repo, head)
	if f != nil {
		return *refuse("the green proof did not run", *f), nil, nil
	}
	defer done()
	// The folders of the tester's test files alone, when draft-command
	// names {packages}: not the whole suite, which the test job runs.
	if pkgs := scopeOf(tree, rec, s); len(pkgs) > 0 {
		s.Command, s.packages = s.DraftCommand, pkgs
	}
	// The base's tests by their ids alone: those a run of the same tree
	// by the same command found, when one is kept (runcache.go), else
	// one run of it. Scoped, the command as run would name the folders
	// the base holds: the Draft's red proof kept that same run.
	baseSkips, at, kept := readSkips(repo, mb, s.keyed(onBase(repo, mb, s)), s.Report)
	if kept {
		fmt.Fprintf(os.Stderr, "workline: tester: the base %s's %d tests as a run of the same tree found them at %s UTC, not run again\n",
			wording.Short(mb), len(baseSkips), at.Format("2006-01-02 15:04:05"))
	} else {
		baseRun, f := run(repo, mb, nil, "", s, "on the base "+wording.Short(mb))
		// No report and exit 0 on the base: a module with no test yet
		// (Gradle's NO-SOURCE), an empty run, as the red proof reads it
		// (#2091). The head's runs still need their report.
		if f != nil && (f.Rule != "report-missing" || baseRun.failure != exitedZero) {
			return *refuse("the green proof did not run", *f), nil, nil
		}
		baseSkips = map[string]bool{}
		for id, res := range baseRun.results {
			baseSkips[id] = res == skipped
		}
	}
	hs := s
	if len(s.packages) > 0 {
		hs.Command = strings.ReplaceAll(s.Command, "{packages}", strings.Join(s.packages, " "))
	}
	var runs []ran
	for i := 1; i <= greenRuns; i++ {
		where := "on the head"
		if i > 1 {
			where = "on the head again, a test red in the first run"
		}
		r, f := runIn(tree, hs, where)
		if f != nil {
			return *refuse("the green proof did not run", *f), nil, nil
		}
		runs = append(runs, r)
		if !r.anyRed() {
			break
		}
	}
	// The head's tests, kept as its first run found them: once merged up
	// to date, its tree is the next pull request's base.
	keepIDs(repo, head, hs.keyed(hs.Command), s.Report, runs[0])
	ids := map[string]bool{}
	for _, r := range runs {
		for id := range r.results {
			ids[id] = true
		}
	}
	v := verdict.Verdict{Status: verdict.Pass}
	// The tester's tests, by the ids its record keeps: each found in the
	// head's reports, or a finding naming it.
	frozen := map[string]bool{}
	var missing []string
	for _, t := range rec.Tests {
		found := rec.frozenIn(t, ids)
		if len(found) == 0 {
			missing = append(missing, t)
		}
		for _, id := range found {
			frozen[id] = true
		}
	}
	if len(rec.Tests) == 0 {
		v.Findings = append(v.Findings, verdict.Finding{Rule: "frozen-ids-unknown", Level: "warn", Where: "tester-record",
			Message: "the tester's record names its files, not its tests (written before it kept them): the proof takes the head's tests " +
				"the base lacks, so a test the change stops running is not seen; the tester's next write or rewrite records them"})
	}
	var added, old []string
	for id := range ids {
		switch _, ok := baseSkips[id]; {
		case frozen[id]:
		case ok:
			old = append(old, id)
		default:
			added = append(added, id)
		}
	}
	slices.Sort(added)
	slices.Sort(old)
	// A frozen id missing: blocking when it is a report's test case (it
	// converges) or when no new test of the head could be it; one named
	// from its file, or by its file alone, or a record the red run wrote with no class, failed
	// (a file it could not collect), is the judge's.
	var doubt *renamed
	for _, t := range missing {
		if (named(rec, t) || fileAlone(rec, t) || slices.Contains(rec.Errored, t)) && len(added) > 0 {
			if doubt == nil {
				doubt = &renamed{Candidates: added, Runs: len(runs)}
			}
			doubt.Missing = append(doubt.Missing, t)
			continue
		}
		v.Findings = append(v.Findings, missingFinding(t, len(runs), ""))
	}
	if doubt != nil {
		doubt.Facts = renameFacts(repo, mb, rec, doubt)
	}
	var required []string
	for id := range frozen {
		required = append(required, id)
	}
	slices.Sort(required)
	required = append(required, added...)
	if len(rec.Tests) == 0 && len(added) == 0 {
		return *refuse("the green proof found no new test", verdict.Finding{Rule: "no-new-test", Where: s.Report,
			Message: fmt.Sprintf("the head's reports name no test the base's (%s) does not: the tester's tests did not run on the head", wording.Short(mb))}), nil, nil
	}
	var fl *flaky
	for _, id := range required {
		switch f := judge(id, runs, baseSkips[id]); {
		case f == nil:
		case f.Rule == "test-flaky": // weighed, never blocking on the count
			if fl == nil {
				fl = &flaky{}
			}
			fl.Findings = append(fl.Findings, *f)
		default:
			v.Findings = append(v.Findings, *f)
		}
	}
	if fl != nil {
		fl.Facts = flakyFacts(repo, mb, runs, fl)
	}
	// A test the base already had, flaky here, is not the change's: said,
	// not blocking (principle 8).
	for _, id := range old {
		if f := judge(id, runs, baseSkips[id]); f != nil && f.Rule == "test-flaky" {
			f.Level = "warn"
			f.Message += "; it is the base's, not the change's: an issue naming it, the ecosystem's skip, never deleted"
			v.Findings = append(v.Findings, *f)
		}
	}
	what := fmt.Sprintf("the tester's %d test%s", len(rec.Tests), wording.Plural(len(rec.Tests), "", "s"))
	if len(added) > 0 {
		what += fmt.Sprintf(" and %d more new test%s", len(added), wording.Plural(len(added), "", "s"))
	}
	if len(rec.Tests) == 0 {
		what = fmt.Sprintf("%d new test%s", len(added), wording.Plural(len(added), "", "s"))
	}
	v.Summary = what + greenSaid
	if len(s.packages) > 0 {
		v.Findings = append(v.Findings, verdict.Finding{Rule: "proof-scope", Level: "info", Where: "draft-command",
			Message: "run on the folders holding the tester's tests alone, " + strings.Join(s.packages, " ") + ": the pull request's own checks run the whole suite"})
	}
	return settled(v), doubt, fl
}

// greenSaid and redSaid end a green proof's summary, passed or not.
const (
	greenSaid = " green on the head"
	redSaid   = ", not each found green on the head"
)

// scopeOf is the folders the green proof runs, those holding the
// record's test files in tree, when draft-command names {packages}; none
// otherwise: the test command, the whole suite.
func scopeOf(tree string, rec draftRecord, s Settings) []string {
	if !strings.Contains(s.DraftCommand, "{packages}") || len(rec.Files) == 0 {
		return nil
	}
	var files []string
	for f := range rec.Files {
		files = append(files, f)
	}
	slices.Sort(files)
	return Packages(tree, files, s.Paths, s.ModuleFiles)
}

// onBase is the command run on the base rev: {packages} named by those
// of s.packages rev holds, as run does.
func onBase(repo, rev string, s Settings) string {
	if len(s.packages) == 0 {
		return s.Command
	}
	var here []string
	for _, p := range s.packages {
		dir := strings.TrimPrefix(strings.TrimPrefix(p, "."), "/") // "." is the root, rev's own tree
		if out, err := gitcmd.Output(repo, "cat-file", "-t", rev+":"+dir); err == nil && strings.TrimSpace(out) == "tree" {
			here = append(here, p)
		}
	}
	return strings.ReplaceAll(s.Command, "{packages}", strings.Join(here, " "))
}

// anyRed says whether a run holds a test not passed: the head runs
// again to tell flaky from red.
func (r ran) anyRed() bool {
	for _, res := range r.results {
		if res != passed {
			return true
		}
	}
	return false
}

// settled is v blocking, its summary said so, when a finding blocks.
func settled(v verdict.Verdict) verdict.Verdict {
	for _, f := range v.Findings {
		if f.Level == "" && v.Status != verdict.Block {
			v.Status = verdict.Block
			v.Summary = strings.Replace(v.Summary, greenSaid, redSaid, 1)
			break
		}
	}
	return v
}

// missingFinding is a frozen test in none of the runs, blocking; why is
// the judge's word when it told so.
func missingFinding(t string, runs int, why string) verdict.Finding {
	msg := fmt.Sprintf("a test the tester froze is not in the head's reports, in any of the %d runs: the change stops it running "+
		"(a build file, a filter, a skip) or renames it", runs)
	if why != "" {
		msg = "a test the tester froze is not in the head's reports, and the judge says it was dropped, not run under another name: " + why
	}
	return verdict.Finding{Rule: "frozen-test-missing", Where: t,
		Message: msg + ". Run it again as the tester wrote it; a test that does not fit, object on its line, the comment opened by `workline:objection`"}
}

// named says whether t is a test the red proof named from its file
// (file:name, the file one the record freezes): no report named it yet.
func named(r draftRecord, t string) bool {
	i := strings.LastIndex(t, ":")
	return i > 0 && r.Files[t[:i]] != "" && t[i+1:] != ""
}

// fileAlone says whether t is a test the red proof named by its file
// alone (the file one the record freezes): its build broke on the base,
// and its ecosystem has no test-name to name its tests by (#1293).
func fileAlone(r draftRecord, t string) bool {
	return r.Files[t] != ""
}

// ofFile is the ids of results that are a test of file, sorted: an id
// one of whose dotted parts, its name too, is the file by its name
// without extension, the words before it the folders' last ones, or
// none (`test_mul.main`, `tests.test_mul.main`, `tests/test_mul.c.main`
// or, a runner naming a test by its file, `tests.test_mul` for
// `tests/test_mul.c`). A guess: its miss is the judge's, never a block.
func (r ran) ofFile(file string) []string {
	var out []string
	for id := range r.results {
		if ofFile(id, file) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func ofFile(id, file string) bool {
	return fileQualified(id, file)
}

// frozenIn is the head's ids the record's test t is. An id from a report
// is itself; one named by its file alone, each id of a test of that file
// (ofFile); one the red proof named from its file, its build broken on
// the base (file:name, the file one the record freezes), is each id that
// holds name as a whole part: after a dot or at the start, before the
// end or a mark that is no word's nor a dot's (a parameter's `[`, a
// subtest's `/`), qualified by its file: what comes before the name, when
// anything does, is the file's folder or the file (qualifiedBy:
// `calc.TestNew` for `calc/new_test.go`, `tests.test_x.f` for
// `tests/test_x.py`), never a nested folder's test of the same name
// (`calc/sub.TestNew`), nor a same-named folder's elsewhere. A miss is
// the judge's (renamed.go), never a block on this guess.
func (r draftRecord) frozenIn(t string, ids map[string]bool) []string {
	if ids[t] {
		return []string{t}
	}
	alone := fileAlone(r, t)
	if !alone && !named(r, t) {
		return nil
	}
	i := strings.LastIndex(t, ":")
	var out []string
	for id := range ids {
		if alone && ofFile(id, t) || !alone && namedAs(id, t[i+1:], t[:i]) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// namedAs says whether id holds name as a whole part, qualified by file.
func namedAs(id, name, file string) bool {
	for i := 0; i <= len(id)-len(name); {
		j := strings.Index(id[i:], name)
		if j < 0 {
			return false
		}
		j += i
		end := j + len(name)
		before := j == 0 || id[j-1] == '.'
		sub := false // a conformance case: a subtest of TestConformance
		if j > 0 && id[j-1] == '/' {
			pkg, ok := conformanceOf(id[:j-1])
			if !ok || !conformanceQualified(pkg, file) {
				i = j + 1
				continue
			}
			before, sub = true, true
		} else if strings.Contains(name, "/") && path.Ext(file) == ".yaml" {
			i = j + 1
			continue
		}
		after := end == len(id)
		if !after {
			c := []rune(id[end:])[0]
			after = c != '.' && c != '_' && !unicode.IsLetter(c) && !unicode.IsDigit(c)
		}
		if sub && !after || sub && end < len(id) && id[end] != '/' && id[end] != '[' {
			i = j + 1
			continue
		}
		if before && after && (sub || j == 0 || qualifiedBy(id[:j-1], file)) {
			return true
		}
		i = j + 1
	}
	return false
}

// conformanceOf cuts the package from a qualifier that ends with the
// conformance suite's test (`<package>.TestConformance`), whose subtests
// are the cases `<folder>/<case>`.
func conformanceOf(qualifier string) (string, bool) {
	return strings.CutSuffix(qualifier, ".TestConformance")
}

// conformanceQualified says whether the package pkg is the one of the
// conformance case file: a package that is the folder `cases` is in
// (`tests/conformance/cases/merge/x.yaml` for `.../tests/conformance`).
func conformanceQualified(pkg, file string) bool {
	dir := path.Dir(file)
	for dir != "." && dir != "/" {
		if path.Base(dir) == "cases" {
			return qualifiedBy(pkg, path.Join(path.Dir(dir), "x"))
		}
		dir = path.Dir(dir)
	}
	return false
}

// qualifiedBy says whether a test id's qualifier (its package, class or
// module) is file's, its words against the words of file's folders:
//   - a package that is the folder: one ends with the other (a Go
//     package `example.com/app/calc` for `calc/new_test.go`, a runner's
//     `calc`);
//   - a module or class that is the file: a word is the file's name
//     without extension, the words before it the folders' last ones, or
//     none (`tests.test_x`, `tests.test_x.TestK` or `test_x` for
//     `tests/test_x.py`; `com.example.CalcTest` for
//     `src/test/java/com/example/CalcTest.java`; `Calc.Tests.CalcTests`
//     for `tests/Calc.Tests/CalcTests.cs`);
//   - a class named after its file, its name capitalised, its package
//     apart from the folders: past the folders' last words it may end
//     with, none of its words is a folder's (Kotlin's
//     `com.example.CalcTest` for `src/test/kotlin/CalcTest.kt`, a C#
//     namespace). Another folder's class of that name cannot be told
//     from it.
//
// A folder nested in the file's (`calc/sub`), or one of the same name
// elsewhere (`example.com/app/cmd/calc` for `internal/calc/new_test.go`,
// `pkg.tests.test_x` for `tests/test_x.py`), is not it.
func qualifiedBy(qualifier, file string) bool {
	q := idWords(qualifier)
	if len(q) == 0 {
		return false
	}
	dirs := idWords(path.Dir(file))
	if len(dirs) > 0 && (endsWith(q, dirs) || endsWith(dirs, q)) {
		return true
	}
	return fileQualified(qualifier, file)
}

// fileQualified says whether a qualifier is file's: a module or class
// that is the file, or a class named after it (qualifiedBy). A stem of
// several words (`test-mul`) is one part of the qualifier, cut where a
// mark the stem does not hold is: `tests.test-mul-big` is not
// `tests/test-mul.sh`'s.
func fileQualified(qualifier, file string) bool {
	stem := path.Base(file)
	if k := strings.Index(stem, "."); k > 0 {
		stem = stem[:k]
	}
	words := idWords(stem)
	if len(words) == 0 {
		return false
	}
	marks := strings.Map(func(c rune) rune { // the stem's marks between its words
		if isWord(c) {
			return -1
		}
		return c
	}, stem)
	parts := strings.FieldsFunc(qualifier, func(c rune) bool { return !isWord(c) && !strings.ContainsRune(marks, c) })
	dirs := idWords(path.Dir(file))
	var before []string // the words of the parts before parts[k]
	for _, part := range parts {
		if slices.Equal(idWords(part), words) &&
			(endsWith(dirs, before) || unicode.IsUpper([]rune(stem)[0]) && apart(before, dirs)) {
			return true
		}
		before = append(before, idWords(part)...)
	}
	return false
}

// isWord says whether c is a word's: a letter, a digit or an underscore.
func isWord(c rune) bool {
	return c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c)
}

// idWords is s's words: runs of letters, digits and underscores.
func idWords(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return !isWord(c) })
}

// endsWith says whether a's last words are b.
func endsWith(a, b []string) bool {
	return len(b) <= len(a) && slices.Equal(a[len(a)-len(b):], b)
}

// apart says whether a package leaves the folders aside: past the last
// words both end with, none of its words is a folder's.
func apart(pkg, dirs []string) bool {
	for len(pkg) > 0 && len(dirs) > 0 && pkg[len(pkg)-1] == dirs[len(dirs)-1] {
		pkg, dirs = pkg[:len(pkg)-1], dirs[:len(dirs)-1]
	}
	return !slices.ContainsFunc(pkg, func(w string) bool { return slices.Contains(dirs, w) })
}

// judge is id's finding from the runs: nil when it passed in each. A
// test the base skipped (skippedOnBase), skipped on the head too, is no
// worse than on the base: not red (#2389, a test gated by an environment
// variable). One the base lacks, or ran, is still red when skipped.
func judge(id string, runs []ran, skippedOnBase bool) *verdict.Finding {
	var red []string
	for i, r := range runs {
		res, ok := r.results[id]
		if !ok || res != passed && (res != skipped || !skippedOnBase) {
			red = append(red, fmt.Sprint(i+1))
		}
	}
	switch len(red) {
	case 0:
		return nil
	case len(runs):
		return &verdict.Finding{Rule: "test-red-on-head", Where: id,
			Message: fmt.Sprintf("red in each of the %d runs on the head (failed, skipped or not run): the change does not do what it checks", len(runs))}
	}
	return &verdict.Finding{Rule: "test-flaky", Where: id,
		Message: fmt.Sprintf("passed %d of %d runs, red in run %s: a flaky test, not run again until green. "+
			"Find the cause (shared state, order, time, the network) in the code or the test: a test of the tester's, object on its line",
			len(runs)-len(red), len(runs), strings.Join(red, ", "))}
}

// greenBase is the merge base of onto and HEAD, the green proof's base;
// that of the record's base when onto is "" or not known here.
func greenBase(repo, onto, recBase string) (string, error) {
	if onto != "" {
		mb, err := mergeBase(repo, onto)
		if err == nil || recBase == "" {
			return mb, err
		}
	}
	return mergeBase(repo, recBase)
}

// mergeBase is the merge base of base and HEAD; base read as a branch of
// origin when it is not one here, as in a CI checkout.
func mergeBase(repo, base string) (string, error) {
	var errs []string
	for _, ref := range []string{base, "origin/" + base} {
		out, err := gitcmd.Output(repo, "merge-base", ref, "HEAD")
		if err == nil {
			return strings.TrimSpace(out), nil
		}
		errs = append(errs, err.Error())
	}
	return "", fmt.Errorf("the merge base of %s and HEAD is not known (not fetched, or a shallow clone): %s", base, strings.Join(errs, "; "))
}
