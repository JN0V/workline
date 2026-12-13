package reviewer

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/reviewmark"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// lensesRead is what a run's lenses read: those that answered, on a review
// read whole (no lens failed, no finding left unjudged), and the files of
// the commits they read. A run asking no lens reads nothing.
type lensesRead struct {
	lenses []string
	files  []string
	reader bool // the one reader read the head whole: a lens it replaced reads nothing again
}

// answered are the reviewer's own open threads on this run's side that
// the code now answers, as a block goes (judge.md): its keyed line gone
// from the head, or its lens read the file again (a test file touching it,
// for the tests lens) and found it no more; or the test file the tester
// answered it added, read by its lens this run, the finding not raised
// again (#2194); or its lens is one the reader replaced, the reader
// having read the head (#2805). A thread a person opened or spoke in is
// left; one unread is said, never an error.
func answered(repo string, s Settings, st state, lines []forge.LineComment, r lensesRead) ([]string, *verdict.Finding) {
	t := mergeRequest()
	if t == nil || !s.ForgeWrites {
		return nil, nil
	}
	unread := func(err error) ([]string, *verdict.Finding) {
		return nil, &verdict.Finding{Rule: "threads-unread", Level: "warn",
			Message: "the merge request's conversations on lines could not be read, none of the reviewer's resolved: " + forge.Said(err)}
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil {
		return unread(err)
	}
	th, ok := f.(forge.Threaded)
	if _, resolves := f.(forge.Resolver); !ok || !resolves {
		return nil, nil
	}
	kept, err := forge.ReadKept(f, *t)
	if err != nil {
		return unread(err)
	}
	threads, err := th.Threads(t.ID)
	if err != nil {
		return unread(err)
	}
	stands := map[string]bool{}
	for _, c := range lines {
		stands[c.Key] = true
	}
	files := map[string][]string{}
	linesOf := func(path string) []string {
		if l, ok := files[path]; ok {
			return l
		}
		if text, ok := fileAt(repo, st.Head, path); ok {
			files[path] = strings.Split(text, "\n")
		} else {
			files[path] = nil
		}
		return files[path]
	}
	for _, b := range st.Standing {
		if path, n, ok := fileLine(b.Where); ok {
			stands[lineKeyOf(linesOf(path), path, n, b.Lens)] = true
		}
	}
	lensOf := lensReader(repo)
	fixed := fixedRows(kept)
	var added []reviewmark.Answer
	for _, c := range kept.Each("<!-- workline:sticky=tester/" + testmark.TesterAnswerKey) {
		if a, ok := reviewmark.Added(c); ok {
			added = append(added, a)
		}
	}
	var out []string
	for _, t := range threads {
		if t.Resolved || len(t.Comments) == 0 || !kept.Wrote(t.Comments[0]) {
			continue
		}
		if slices.ContainsFunc(t.Comments[1:], func(n forge.Note) bool { return !kept.Wrote(n) && !n.Bot }) {
			continue // a person spoke in it: theirs to resolve
		}
		keys := forge.LineKeys(t.Comments[0].Body)
		if len(keys) != 1 || stands[keys[0]] {
			continue
		}
		by, _, _ := strings.Cut(keys[0], "/")
		if !ofThisSide(st) {
			continue
		}
		// A lens asked this run that did not answer whole could not raise
		// it again: its warning waits for a run that reads cleanly.
		failed := slices.Contains(facets(st), by) && !slices.Contains(r.lenses, by)
		warnFixed := !s.AIFindings.Blocks(by) && !failed && fixedWarn(fixed, by, t)
		title, _ := lineTitle(t.Comments[0].Body)
		// The test the tester added for it, its lens reading it this
		// run: the file need not touch the finding's by name (#2194).
		file, ok := answerTo(added, fmt.Sprintf("%s:%d", t.Path, t.Line), title)
		testRead := ok && slices.Contains(r.lenses, by) && slices.Contains(r.files, file)
		// A lens one reader replaced (docs/adr/0078 §2) reads the file no
		// more: the reader having read the head whole, its answer stands in
		// the thread's place (#2805).
		replaced := r.reader && slices.Contains(changeLenses, by)
		if gone(linesOf(t.Path), t.Path, by, keys[0]) || readAgain(repo, s, st, r, lensOf, by, t.Path) || warnFixed || testRead || replaced {
			out = append(out, t.ID)
		}
	}
	return out, nil
}

// fileOf is the file of a place, path:line.
func fileOf(where string) string {
	if path, _, ok := fileLine(where); ok {
		return path
	}
	return where
}

// answerTo is the tester's answer, among answers, to the finding titled
// title at where: one naming it by its title, on its file, its line moved
// or not; one with no title, on its line. The last one said wins.
func answerTo(answers []reviewmark.Answer, where, title string) (string, bool) {
	reason, found := "", false
	for _, a := range answers {
		if a.Title != "" && (a.Title != reviewmark.FindingTitle(title) || fileOf(a.Where) != fileOf(where)) || a.Title == "" && a.Where != where {
			continue
		}
		reason, found = a.Reason, true
	}
	return reason, found
}

// lineTitle is the title of a finding's comment on its line (lineBody).
func lineTitle(body string) (string, bool) {
	_, rest, ok := strings.Cut(body, "**Important: ")
	if !ok {
		return "", false
	}
	title, _, _ := strings.Cut(rest, "**")
	return "Important: " + title, true
}

// ofThisSide says whether a key's finder is this run's to settle: on the
// verdict's run, every one; the reader reads the change on that run.
func ofThisSide(st state) bool {
	return st.Warn != warnOnly
}

// gone says whether no line of the file at the head holds key: the line
// it was found on changed, or was removed, or its file is gone.
func gone(lines []string, path, by, key string) bool {
	for n := 1; n <= len(lines); n++ {
		if lineKeyOf(lines, path, n, by) == key {
			return false
		}
	}
	return true
}

// readAgain says whether the lens by read the file again and did not find
// its finding: the file among those the commits it read change, or, for
// a lens whose judge reads tests, a test file touching it.
func readAgain(repo string, s Settings, st state, r lensesRead, lensOf func(string) (Lens, error), by, path string) bool {
	if !slices.Contains(r.lenses, by) {
		return false
	}
	if slices.Contains(r.files, path) {
		return true
	}
	l, err := lensOf(by)
	if err != nil || l.Judge.Reads != "tests" {
		return false
	}
	return slices.ContainsFunc(testFiles(repo, st.Head, path, s.Tests), func(f string) bool { return slices.Contains(r.files, f) })
}

// resolvedLine is what the summary comment says of the conversations it
// resolves.
func resolvedLine(n int) string {
	return fmt.Sprintf("**Resolved**: %d %s on %s of a review before, the code answering %s now.",
		n, plural(n, "conversation", "conversations"), plural(n, "a line", "lines"), plural(n, "it", "them"))
}

// fixedRows are the reviewer's rows the developer's rounds asked and
// answered with a fix pushed, its tests green, as its record on the merge
// request keeps them (sticky=developer/code): what a warning's thread
// needs to be settled (#1050). No record, or one that does not read: none.
func fixedRows(kept forge.Kept) []string {
	c, ok := kept.Last(forge.Marker("sticky=developer/code"))
	if !ok {
		return nil
	}
	const opening = "<!-- workline:developer-act "
	i := strings.Index(c, opening)
	if i < 0 {
		return nil
	}
	body, _, _ := strings.Cut(c[i+len(opening):], " -->")
	var act struct {
		Rounds []struct {
			Asked  []string `json:"asked"`
			Result string   `json:"result"`
		} `json:"rounds"`
	}
	if json.Unmarshal([]byte(body), &act) != nil {
		return nil
	}
	var out []string
	for _, r := range act.Rounds {
		if r.Result == "green" {
			out = append(out, r.Asked...)
		}
	}
	return out
}

// fixedWarn says whether a round of the developer answered a warning's
// thread, a fix pushed: its row names the thread's lens, file and title
// (`warns <lens> `+"`path:line`"+`: Important: <title>`). A warning asks nothing
// (ADR-0051, cut 4), so the run after that fix, not finding it again,
// settles it, its lens reading the file or not (#1050).
func fixedWarn(rows []string, lens string, t forge.Thread) bool {
	_, rest, ok := strings.Cut(t.Comments[0].Body, "**Important: ")
	if !ok {
		return false
	}
	title, _, _ := strings.Cut(rest, "**")
	for _, row := range rows {
		head, text, ok := strings.Cut(row, ": Important: ")
		if !ok || text != title || !strings.HasPrefix(head, "warns "+lens+" `"+t.Path+":") {
			continue
		}
		return true
	}
	return false
}
