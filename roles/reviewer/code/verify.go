package reviewer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
	"github.com/JN0V/workline/internal/runner/worktree"
	"go.yaml.in/yaml/v3"
)

// Verified is what the reader (tasks/verify.md) said. One reader is the
// review of a change (docs/adr/0078 §2): asked once the rules passed, reading
// the repository at the change's head, before the verdict is read and
// applied; what it blocks on blocks, what it warns of warns. No lens nor
// judge is asked before it: it is shown no point to keep or drop.
type Verified struct {
	Shown    []string `json:"shown,omitempty"`     // the points shown, C1 first
	Kept     []string `json:"kept,omitempty"`      // C<n> — why
	Dropped  []string `json:"dropped,omitempty"`   // C<n> — why
	Added    []string `json:"added,omitempty"`     // where — why: it blocks
	Warned   []string `json:"warned,omitempty"`    // where — why: it warns
	NoAnswer string   `json:"no-answer,omitempty"` // why it gave none
}

// verifierLens names what the verifier adds: its findings' rule, and the
// lens of its blocks in the record. Such a block stands, run after run,
// until the verifier reads the change again (standing, applyVerifier).
const verifierLens = "verifier"

// verifierOwes tells whether a point the verifier added stands from
// another commit than the head: the verifier has not read the change there.
func verifierOwes(blocks []Block, head string) bool {
	return slices.ContainsFunc(blocks, func(b Block) bool { return b.Lens == verifierLens && b.At != head })
}

// verifierReads keeps for post (askVerifier) what the verifier is asked on
// a run that may ask no lens (nothing new to read, no code changed, the
// other run's turn), while a point it added stands from a commit before
// the head (#2736): what the change is for and what is said of it, as a
// run of the lenses reads them. A draft's run, its agent set aside, asks
// nobody.
func (st *state) verifierReads(runDir, repo string, s Settings) error {
	if !verifierOwes(st.Standing, st.Head) || os.Getenv("WORKLINE_AI_WAITS") == "ready" {
		return nil
	}
	mr, _ := mergeRequestText(repo) // unread: the commit messages alone
	msgs, err := git(repo, "log", "--format=%B", st.Base+".."+st.Head)
	if err != nil {
		return err
	}
	if st.Issues, _ = readIssues(repo, closes(mr, msgs), s.IssueLinesMax); len(st.Issues) > 0 {
		st.Beyond = beyondListed(mr, msgs)
	}
	st.People = peopleSaid(repo, st.Issues, s.IssueLinesMax)
	st.Roles = rolesSaid(repo, s.IssueLinesMax)
	if st.Testimony, _, err = testimony(repo, *st, mr, s.TestimonyLines); err != nil {
		return err
	}
	return writeJSON(filepath.Join(runDir, "in", "review-state.json"), st)
}

// askVerifier leaves the engine the verifier's task in out/shadow, on a
// review of the whole change, or on any run while a point it added stands
// from a commit before the head, the lenses asked or not (verifierReads),
// so that no such point is carried to a head the verifier did not read
// (#2736); never in the run of only the warning lenses (input `warn:
// only`, see warnOnly), which gives no verdict.
func askVerifier(runDir, repo string, v *Review) {
	st, c, ai, b, shown := state{}, candidates{}, os.Getenv("WORKLINE_AI"), strings.Builder{}, []string{}
	s, err := settings(runDir)
	if err != nil || v.Subject == "spec" || readJSON(filepath.Join(runDir, "in", "review-state.json"), &st) != nil || st.Warn == warnOnly {
		return
	}
	if st.Held != "" && !verifierOwes(st.Standing, st.Head) || st.Upto != "" {
		return
	}
	diff, err2 := wholeChange(repo, s, st.Base, st.Head)
	if err := readJSON(filepath.Join(runDir, "in", "candidates.json"), &c); err != nil && !errors.Is(err, fs.ErrNotExist) { // none: no lens was asked
		return
	}
	for _, f := range points(c) {
		fmt.Fprintf(&b, "### C%d — %s lens, at %s\n\n%s\n\n%s\n\n", len(shown)+1, f.Lens, f.Where, f.Title, strings.TrimSpace(f.Why+"\n"+f.Decision))
		shown = append(shown, fmt.Sprintf("C%d %s, at %s: %s", len(shown)+1, f.Lens, f.Where, f.Title))
	}
	dir, where := filepath.Join(runDir, "out", "shadow"), "You have no files but this task."
	err3 := os.MkdirAll(filepath.Join(dir, "in"), 0o755)
	if agent.ReadsFiles(ai) && errors.Join(err2, err3) == nil {
		where, err3 = "Your working directory holds the repository at the change's head.", worktree.RunTree(repo, st.Head, dir, agent.ReadTreeDir)
	}
	ignored, errIgnored := ignoredFiles(repo, s, st.Base, st.Head)
	if errIgnored != nil { // said, never read as none
		v.Findings = append(v.Findings, verdict.Finding{Rule: "ignored-unlisted", Level: "warn",
			Message: "the files the change touches that `ignore` keeps out of the reader's diff could not be listed (" + errIgnored.Error() + "): the reader was not told which they are"})
	}
	canRead := strings.HasPrefix(where, "Your working directory")
	taskOf := func(chars, names int) (string, int, string, []string, string) {
		shownDiff, all, left, past := cutChange(diff, s.DiffLinesMax, chars)
		task := fmt.Sprintf("# The change to review\n\nThe commits %s..%s. %s\n\n%s\n%s\n%s\n%s\n## The change\n\n```diff\n%s```\n",
			short(st.Base), short(st.Head), where, st.Testimony, whatFor(st.Issues, st.Beyond), st.People, st.Roles, shownDiff)
		task += ignoredSaid(ignored, errIgnored, names, canRead)
		if all > 0 { // what is not shown whole is named
			read := "Read each in the repository at the head, against the base."
			if !canRead {
				read = "You cannot read them: what you were not shown is not reviewed, so never answer that it holds nothing."
			}
			task += "\n## Files the change touches, not shown whole above\n\nThe change is past what one task shows. " + read + "\n\n- " + strings.Join(left, "\n- ") + "\n"
		}
		if len(shown) > 0 {
			task += "\n## A first review\n\n" + b.String()
		}
		return task, all, shownDiff, left, past
	}
	// The diff within diff-lines-max and three quarters of the room the
	// context budget leaves (diffRoom, as notWhole says it). The code comes
	// first: past the room, the names of the files ignore keeps out go,
	// their count said, before the diff is cut again to fit, said.
	room, names := readerRoom(runDir, repo), min(len(ignored), ignoredNamesMax)
	task, _, shownDiff, _, _ := taskOf(room*3/4, names)
	if room > 0 && len(task) > room && names > 0 {
		names = 0
		task, _, shownDiff, _, _ = taskOf(room*3/4, names)
	}
	if over := len(task) - room; room > 0 && over > 0 {
		var all int
		var left []string
		var past string
		if task, all, shownDiff, left, past = taskOf(max(len(shownDiff)-over-1024, 1), names); all > 0 && !slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == "review-not-whole" }) {
			v.Findings = append(v.Findings, notWholeSaid(all, strings.Count(shownDiff, "\n")-2, len(left), past))
		}
	}
	if err = errors.Join(err2, err3); err == nil {
		err = errors.Join(os.WriteFile(filepath.Join(dir, "in", "task-kind"), []byte("verify\n"), 0o644), os.WriteFile(filepath.Join(dir, "in", "task.md"), []byte(task), 0o644))
	}
	if v.Verifier = (&Verified{Shown: shown}); err != nil {
		notRead(v, st, err.Error())
	}
}

// notRead says that the reader gave no answer, and why: the change is not
// reviewed. Its commits are not recorded as read, what stood stands, and
// the run ends as one whose agent was out of reach, unless it blocks
// already: the next run asks the reader again.
func notRead(v *Review, st state, why string) {
	v.Verifier = &Verified{Shown: v.Verifier.Shown, NoAnswer: why}
	v.Summary = strings.TrimPrefix(v.Summary+"; the reader gave no answer: "+oneLine(why, 200)+": the change is not reviewed", "; ")
	v.Complete, v.Record = false, st.Record
	v.Record.Blocks = st.Standing
	if v.Status != verdict.Block {
		v.Status = verdict.BlockedExternal
	}
}

// points are the points the verifier is shown, C1 first: every one the
// lenses raised but nits, whatever its judge said.
func points(c candidates) []Finding {
	var out []Finding
	for _, g := range append(append(slices.Clone(c.Related), c.Outside...), c.Questions...) {
		out = append(out, slices.DeleteFunc(members(g), func(f Finding) bool { return f.Severity == "nit" })...)
	}
	return out
}

// unverified says that the verifier gave no answer, and why: the review
// stands as it was.
func unverified(v Review, s Settings, why string) Review {
	v.Verifier, v.Summary = &Verified{NoAnswer: why}, v.Summary+"; the reader gave no answer: "+oneLine(why, 200)
	return v
}

// verified is post run again once the verifier was asked (WORKLINE_SHADOW:
// answered, or why not), before the engine reads the verdict: its answer
// is recorded in the review, and the line the summary says of it in
// out/shadow/said; applied then acts on it.
func verified(runDir, why string) int {
	var v Review
	if err := readJSON(filepath.Join(runDir, "out", "review.json"), &v); err != nil || v.Verifier == nil {
		return fail(errors.Join(errors.New("no review to record the verifier's answer in"), err))
	}
	dir, vf, said := filepath.Join(runDir, "out", "shadow"), v.Verifier, ""
	intents, err := intent.Read(filepath.Join(dir, "out", "intentions.yaml"))
	if notes := afterProse(filepath.Join(dir, "out", "agent-answer.txt")); err == nil && len(intents) == 0 && strings.HasPrefix(why, agent.ErrInvalidOutput.Error()) && notes != nil {
		intents, why = notes, "answered" // prose before its note, left out (#2582)
	}
	if err != nil {
		said = err.Error()
	}
	for _, in := range intents {
		said += fmt.Sprintln(in.Value)
	}
	clean, unread := readLines(said, vf)
	switch {
	case why != "answered":
	case len(unread) > 0: // a hold never lost to its form: no answer, asked again
		why = "a BLOCK line that does not read as `BLOCK <path>:<line> — <why>`: " + oneLine(unread[0], 200)
	case len(vf.Kept)+len(vf.Dropped)+len(vf.Added)+len(vf.Warned) == 0 && !clean:
		why = "refused, in none of its forms: " + oneLine(said, 200)
	}
	line := fmt.Sprintf("the reader: %d blocking, %d %s", len(vf.Added), len(vf.Warned), plural(len(vf.Warned), "warning", "warnings"))
	if s, err := settings(runDir); err == nil && !s.readerBlocks() && len(vf.Added) > 0 {
		n := len(vf.Added) + len(vf.Warned)
		line = fmt.Sprintf("the reader: 0 blocking, %d %s (%d it would block on, ai-findings: warn)", n, plural(n, "warning", "warnings"), len(vf.Added))
	}
	if n := len(vf.Kept) + len(vf.Dropped); n > 0 {
		line += fmt.Sprintf("; of a first review, %d kept, %d dropped", len(vf.Kept), len(vf.Dropped))
	}
	if why != "answered" {
		*vf, line = Verified{Shown: vf.Shown, NoAnswer: why}, "the reader gave no answer: "+oneLine(why, 200)
	}
	if err := errors.Join(writeJSON(filepath.Join(runDir, "out", "review.json"), v), os.WriteFile(filepath.Join(dir, "said"), []byte(line+"\n"), 0o644)); err != nil {
		return fail(err)
	}
	return 0
}

// readLines reads the reader's lines into vf: KEEP, DROP, BLOCK and WARN
// opening a line (a list's mark aside), a reason running on the lines
// after it. clean is `no blocking defect` alone on its line, in a common
// variant. unread are holds in another form, or as a heading over a
// place, never dropped in silence (docs/verifier.md).
func readLines(said string, vf *Verified) (clean bool, unread []string) {
	to := map[string]*[]string{"KEEP": &vf.Kept, "DROP": &vf.Dropped, "BLOCK": &vf.Added, "WARN": &vf.Warned}
	var last *string // the item a reason's next line runs on
	heading := ""    // a block's heading, waiting for the line naming its place
	for _, l := range strings.Split(said, "\n") {
		t := strings.TrimSpace(bullet.ReplaceAllString(strings.TrimSpace(l), ""))
		f := strings.Fields(t)
		if heading != "" && words(f) > 0 { // a rule, a fence or an empty bullet under it: skipped
			if f[0] != "BLOCK" || words(f[1:]) == 0 { // the line under it says its place, or none
				switch {
				case isClean(t): // under it, the reader says nothing blocks
					clean = true
				case !isNone(f): // `Nothing guards a.go:3` names a place: never none
					unread = append(unread, heading+" "+t)
				}
				heading, last = "", nil
				continue
			}
			heading = "" // a BLOCK line of its own under it: read as it is
		}
		switch {
		case len(f) > 0 && to[f[0]] != nil:
			last = nil
			switch {
			case f[0] == "BLOCK" && words(f[1:]) == 0:
				heading = t
			case len(f) > 1 && !noPoint(f[1:]):
				list := to[f[0]]
				*list = append(*list, strings.Join(f[1:], " "))
				last = &(*list)[len(*list)-1]
			}
		case isClean(t):
			clean, last = true, nil
		case namesBlock(t):
			_, rest, _ := strings.Cut(strings.TrimLeftFunc(t, notLetter), " ")
			switch r := headingNouns(strings.Fields(rest)); {
			case blockAt.MatchString(t): // a place is never none
				unread = append(unread, t)
			case words(r) == 0:
				heading = t
			case !noPoint(r): // `BLOCK: none` holds nothing, in any form
				unread = append(unread, t)
			}
			last = nil
		case t == "":
			last = nil
		case last != nil:
			*last += " " + t
		}
	}
	if heading != "" { // a heading over nothing: what it holds is not said
		unread = append(unread, heading)
	}
	return clean, unread
}

// isClean says whether a line is the clean answer, `no blocking defect`,
// alone on it: in backticks, quotes, bold, plural, closed by a period or
// by `found` as well.
func isClean(t string) bool {
	t = strings.TrimSuffix(strings.ToLower(strings.Trim(t, "*_.!`'\"“”‘’ ")), " found")
	return t == "no blocking defect" || t == "no blocking defects"
}

// isNone says whether a line is only `none`, `nothing` or `no`, whatever
// marks go with it: under a heading, the one answer that holds nothing.
func isNone(f []string) bool {
	return words(f) == 1 && noPoint(f)
}

// headingNouns are the fields after a block's word, the nouns a heading
// gives it left out (`Blocking issues`, `BLOCKERS found:`).
func headingNouns(f []string) []string {
	for len(f) > 0 && slices.Contains([]string{"issue", "issues", "defect", "defects", "finding", "findings", "problem", "problems", "found"}, strings.ToLower(strings.TrimFunc(f[0], notWord))) {
		f = f[1:]
	}
	return f
}

// bullet is the mark of a list item opening a line.
var bullet = regexp.MustCompile(`^([-*+]|[0-9]+[.)])\s+`)

// blockAt is BLOCK in capitals, or BLOCKING, BLOCKER or BLOCKS, before a
// place, `<path>:<line>` or `#<n>`, wherever it stands in a line.
var blockAt = regexp.MustCompile(`\bBLOCK(S|ING|ERS?)?\b[^A-Za-z0-9#]*(\S+:[0-9]+|#[0-9]+)`)

// namesBlock says whether a line names a hold in a form readLines does
// not read: BLOCK, BLOCKING, BLOCKER or BLOCKS in capitals opening it,
// whatever marks, brackets, emphasis or sign stand around it; the word in
// any case before a place, or alone as a heading (`**Blocking**`, `##
// Blockers`, `Blocking issues:`); or BLOCK before a place anywhere. Prose
// naming the word (`the BLOCK above`, `Block quotes are fine`) is none.
func namesBlock(t string) bool {
	if blockAt.MatchString(t) {
		return true
	}
	first, rest, _ := strings.Cut(strings.TrimLeftFunc(t, notLetter), " ")
	word := strings.TrimRight(first, "*`_:.,;!])")
	switch strings.ToUpper(word) {
	case "BLOCK", "BLOCKS", "BLOCKING", "BLOCKER", "BLOCKERS":
		return word == strings.ToUpper(word) || words(headingNouns(strings.Fields(rest))) == 0 || blockAt.MatchString("BLOCK "+rest)
	}
	return false
}

// notLetter is what is not a letter.
func notLetter(r rune) bool { return !unicode.IsLetter(r) }

// notWord is what is neither a letter nor a digit.
func notWord(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// words counts the words among fields, dashes and marks aside.
func words(fields []string) int {
	n := 0
	for _, f := range fields {
		if strings.TrimFunc(f, notWord) != "" {
			n++
		}
	}
	return n
}

// noPoint tells whether what follows KEEP, DROP or BLOCK names nothing to
// keep, drop or add (#2736): no word at all, `none` or `nothing` first, or
// `no` alone, whatever dashes and punctuation go with them (`BLOCK — none.
// The first review raised nothing.`, `BLOCK none`, `BLOCK: no.`). A place
// is never called so; `BLOCK — no test calls it` still adds its point.
func noPoint(rest []string) bool {
	var words []string
	for _, f := range rest {
		if w := strings.ToLower(strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })); w != "" {
			words = append(words, w)
		}
	}
	return len(words) == 0 || words[0] == "none" || words[0] == "nothing" || len(words) == 1 && words[0] == "no"
}

// verifiedApplied is post with the verifier's answer: recorded (verified),
// then acted on (applied).
func verifiedApplied(runDir, repo, why string) int {
	if code := verified(runDir, why); code != 0 {
		return code
	}
	return applied(runDir, repo)
}

// applied acts on the verifier's answer verified recorded (applyVerifier),
// or, none, the review stands as it was; the summary says either, and the
// verdict is written again.
func applied(runDir, repo string) int {
	var v Review
	if err := readJSON(filepath.Join(runDir, "out", "review.json"), &v); err != nil || v.Verifier == nil {
		return fail(errors.Join(errors.New("no review to apply the verifier's answer to"), err))
	}
	said, err := os.ReadFile(filepath.Join(runDir, "out", "shadow", "said"))
	if err != nil {
		return fail(err)
	}
	var st state
	var c candidates
	s, err := settings(runDir)
	if err = errors.Join(err, readJSON(filepath.Join(runDir, "in", "review-state.json"), &st)); err != nil {
		return fail(err)
	}
	if err := readJSON(filepath.Join(runDir, "in", "candidates.json"), &c); err != nil && !errors.Is(err, fs.ErrNotExist) { // none: no lens was asked
		return fail(err)
	}
	// The reader was asked after the summary was settled: its call is
	// counted, and its answer said, before the summary comment is written
	// again (#2894).
	recount(runDir, s, st, c, &v)
	if v.Verifier.NoAnswer != "" {
		// Not reviewed: nothing of the run is recorded, the summary
		// comment written again without the commits it took as read.
		notRead(&v, st, v.Verifier.NoAnswer)
		if err := resummarized(runDir, repo, s, st, &v, nil); err != nil {
			return fail(err)
		}
		return written(runDir, v)
	}
	v.Summary = strings.TrimPrefix(v.Summary+"; "+strings.TrimSpace(string(said)), "; ")
	if err := applyVerifier(runDir, repo, &v); err != nil {
		return fail(err)
	}
	if v.Complete && v.Subject != "spec" { // the record kept on this machine, the answer applied
		if err := saveLocal(repo, v.Warn, v.Record); err != nil {
			return fail(err)
		}
	}
	return written(runDir, v)
}

// applyVerifier applies the verifier's answer to the review (#2392): a
// point it drops (`DROP C<n> — why`) warns, its reason shown, never
// deleted; a point it adds (`BLOCK <where> — why`) blocks, an Important
// of its own; one it keeps is left as it is. Something changed, the
// summary comment on the merge request is written again to say it.
func applyVerifier(runDir, repo string, v *Review) error {
	s, err := settings(runDir)
	if err != nil {
		return err
	}
	var c candidates
	var st state
	if err := readJSON(filepath.Join(runDir, "in", "candidates.json"), &c); err != nil && !errors.Is(err, fs.ErrNotExist) { // none: no lens was asked
		return err
	}
	if err := readJSON(filepath.Join(runDir, "in", "review-state.json"), &st); err != nil {
		return err
	}
	shown, vf, before := points(c), v.Verifier, v.Status
	// The verifier read the change again: what it added before stands no
	// more but by its answer now (standing keeps it until then), and the
	// summary counts it no more among the findings of a review before
	// (Stood, the count it was written with). A block of a lens it
	// replaced, recorded on a merge request open before one reader read
	// changes (docs/adr/0078 §2), no lens reads again: the reader read the
	// head whole, its answer now holds or not in its place.
	read := func(lens, where string) bool {
		return lens == verifierLens || s.standsFor(lens) && slices.ContainsFunc(st.Standing, func(b Block) bool { return b.Lens == lens && b.Where == where })
	}
	gone, found := len(v.Record.Blocks), len(v.Findings)
	v.Record.Blocks = slices.DeleteFunc(v.Record.Blocks, func(b Block) bool { return read(b.Lens, b.Where) })
	v.Findings = slices.DeleteFunc(v.Findings, func(f verdict.Finding) bool { return read(f.Rule, f.Where) })
	gone -= len(v.Record.Blocks)
	changed := gone > 0 || len(v.Findings) != found
	if gone > 0 {
		if gone > v.Stood || !strings.Contains(v.Summary, still(v.Stood)) {
			return fmt.Errorf("the summary does not count the %d findings of a review before it was written with (%q): %d of them, the verifier's, cannot be taken off it", v.Stood, v.Summary, gone)
		}
		v.Summary = strings.Replace(v.Summary, still(v.Stood), still(v.Stood-gone), 1)
		v.Stood -= gone
	}
	for _, d := range vf.Dropped {
		n, reason := pointOf(d)
		if n < 1 || n > len(shown) {
			continue // no point of the review: recorded, nothing to drop
		}
		if dropPoint(s, v, shown[n-1], reason) {
			changed = true
		}
	}
	for _, a := range vf.Added {
		where, reason := addedOf(a)
		if !s.readerBlocks() { // ai-findings warns: shown as an Important, holds nothing, not kept
			v.Findings = append(v.Findings, verdict.Finding{Rule: verifierLens, Where: where, Level: "warn", Message: "Important: " + reason})
			changed = true
			continue
		}
		v.Findings = append(v.Findings, verdict.Finding{Rule: verifierLens, Where: where, Message: "Important: " + reason})
		if v.Subject != "spec" { // kept in the record: a later run carries it (#326)
			path, _, ok := fileLine(where)
			if !ok {
				path = where
			}
			v.Record.Blocks = append(v.Record.Blocks, Block{Lens: verifierLens, At: st.Head, Where: where, Title: "Important: " + reason,
				Cause: Quote{Path: path}, Side: onUnfound})
		}
		changed = true
	}
	// Its warnings within findings-max, its holds first and never cut;
	// the rest counted in the summary.
	room := len(vf.Warned)
	if s.FindingsMax > 0 {
		room = max(min(room, s.FindingsMax-len(vf.Added)), 0)
	}
	// Each an Important that warns: owed an answer before the merge, never
	// a fix (the maintainer, 2026-12-10), so the developer's round asks it
	// and the merge policy holds on it, as on any Important warning.
	for _, a := range vf.Warned[:room] { // never held on: not kept in the record
		where, reason := addedOf(a)
		v.Findings = append(v.Findings, verdict.Finding{Rule: verifierLens, Where: where, Level: "warn", Message: "Important: " + reason})
		changed = true
	}
	if left := len(vf.Warned) - room; left > 0 {
		v.Summary += fmt.Sprintf("; %d more %s of the reader's not shown, past findings-max", left, plural(left, "warning", "warnings"))
		changed = true
	}
	if changed {
		v.Status = status(v.Findings)
		switch {
		case before == verdict.Block && v.Status == verdict.Pass:
			v.Summary = strings.Replace(v.Summary, "; the author fixes what blocks", "", 1)
		case before != verdict.Block && v.Status == verdict.Block:
			v.Summary += "; the author fixes what blocks"
		}
	}
	// Written again whatever changed: the reader read the head, so the
	// threads of the lenses it replaced are settled with it (answered).
	return resummarized(runDir, repo, s, st, v, &lensesRead{reader: v.Subject != "spec"})
}

// dropPoint makes the finding of the change the verifier dropped warn,
// its reason beside it: its group's row, its comment on its line, its
// block in the record. It tells whether it found it.
func dropPoint(s Settings, v *Review, p Finding, reason string) bool {
	for i, g := range v.Change {
		ms := members(g)
		j := slices.IndexFunc(ms, func(f Finding) bool { return f.Lens == p.Lens && f.Where == p.Where && f.Title == p.Title })
		if j < 0 || ms[j].Dropped != "" {
			continue
		}
		old := verdict.Finding{Rule: g.Lens, Where: g.Where, Level: level(s, g), Message: message(g)}
		if j == 0 {
			g.Dropped = reason
		} else {
			g.Also = slices.Clone(g.Also)
			g.Also[j-1].Dropped = reason
		}
		v.Change[i] = g
		if k := slices.Index(v.Findings, old); k >= 0 {
			v.Findings[k] = verdict.Finding{Rule: g.Lens, Where: g.Where, Level: level(s, g), Message: message(g)}
		}
		if level(s, g) != "" {
			v.Record.Blocks = slices.DeleteFunc(v.Record.Blocks, func(b Block) bool { return b.Lens == g.Lens && b.Where == g.Where })
		}
		return true
	}
	return false
}

// level is a group's level in the verdict: blocking ("") while one of its
// findings blocks, else a warning.
func level(s Settings, g Finding) string {
	if slices.ContainsFunc(members(g), s.blocking) {
		return ""
	}
	return "warn"
}

// pointOf reads `C<n> — why`: n, 0 when it names no point, and why.
func pointOf(said string) (int, string) {
	id, why, _ := strings.Cut(said, " ")
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimRight(id, ":,."), "C"))
	if err != nil || !strings.HasPrefix(id, "C") {
		return 0, said
	}
	return n, reasonOf(why)
}

// addedOf reads `<where> — why`: where, and why.
func addedOf(said string) (string, string) {
	where, why, _ := strings.Cut(said, " ")
	return strings.Trim(where, "`:,"), reasonOf(why)
}

// reasonOf is a reason without the dash or colon it opens on.
func reasonOf(why string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(why), "—–-:"))
}

// resummarized writes the summary comment again, the verifier's answer
// applied, in place of the one pre proposed; none proposed, nothing.
// Given what was read (r), it settles the threads answered again; nil,
// those pre settled stand.
func resummarized(runDir, repo string, s Settings, st state, v *Review, r *lensesRead) error {
	file := filepath.Join(runDir, "out", "intentions.yaml")
	if _, err := os.Stat(file); err != nil {
		return nil // refused whole, or never written: nothing to write again
	}
	intents, err := intent.Read(file)
	if err != nil {
		return err
	}
	issues, at := 0, -1
	for i, in := range intents {
		m, _ := in.Value.(map[string]any)
		switch {
		case in.Kind == "issue":
			issues++
		case in.Kind == "comment" && m["sticky"] == keyOf(st.Warn) && m["issue"] == nil:
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	intents[at] = summaryIntention(repo, s, st, v, v.Change, issues, r)
	return intent.Write(file, intents)
}

// afterProse reads the reader's note list in its raw answer, the engine
// having refused it for the prose around it (#2582, #2793): the list from
// its first line opening on `- note:` to the first line after it that is
// neither indented, blank nor another item, each item a note; none, nil.
// The verify task's only kind is note: a line of prose is never a note
// lost.
func afterProse(path string) []intent.Intention {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for i, l := range lines {
		if !strings.HasPrefix(l, "- note:") {
			continue
		}
		end := i + 1
		for end < len(lines) && (lines[end] == "" || strings.HasPrefix(lines[end], " ") || strings.HasPrefix(lines[end], "\t") || strings.HasPrefix(lines[end], "- ")) {
			end++
		}
		var list []map[string]any
		if yaml.Unmarshal([]byte(strings.Join(lines[i:end], "\n")), &list) != nil || len(list) == 0 {
			return nil
		}
		var out []intent.Intention
		for _, m := range list {
			if len(m) != 1 || m["note"] == nil {
				return nil
			}
			out = append(out, intent.Intention{Kind: "note", Value: m["note"]})
		}
		return out
	}
	return nil
}

// wholeChange is the change base..head, its code files only, as the
// reader's task gives it before any cut.
func wholeChange(repo string, s Settings, base, head string) (string, error) {
	files, err := codeFiles(repo, s, base, head)
	if err != nil {
		return "", err
	}
	return git(repo, append([]string{"diff", "--no-color", "--no-ext-diff", "--find-renames", base, head, "--"}, pathspec(files)...)...)
}

// ignoredNamesMax is the most files ignore keeps out of the diff that the
// reader's task names; the rest are counted.
const ignoredNamesMax = 50

// ignoredFiles are the files base..head changes that the reviewer's
// ignore leaves out of the reader's diff, by their path at head: named to
// the reader, not shown.
func ignoredFiles(repo string, s Settings, base, head string) ([]File, error) {
	all, err := changedFiles(repo, base, head)
	if err != nil {
		return nil, err
	}
	var out []File
	for _, f := range all {
		if !f.Same && pathglob.Any(s.Ignore, f.Path) {
			out = append(out, f)
		}
	}
	return out, nil
}

// ignoredSaid is the part of the reader's task naming the files ignore
// keeps out of the diff: the first names of them, each deleted one said
// so, the rest counted; or why they could not be listed. Never inlined:
// their diff would push the code past the cut.
func ignoredSaid(files []File, err error, names int, canRead bool) string {
	const head = "\n## Files the change touches, not in the diff above\n\n"
	if err != nil {
		return head + "The files the project's `ignore` keeps out of the diff could not be listed (" + err.Error() + "): the change may touch more than the diff above shows.\n"
	}
	if len(files) == 0 {
		return ""
	}
	read := "Read each in the repository at the head when it bears on the change: a page the change makes false, one it should have updated."
	if !canRead {
		read = "You cannot read them: they are named so you know they changed."
	}
	var b strings.Builder
	b.WriteString(head + "The project's `ignore` keeps these out of the diff, not out of the review. " + read + "\n\n")
	for _, f := range files[:names] {
		if f.Deleted {
			fmt.Fprintf(&b, "- %s (deleted)\n", f.Path)
		} else {
			fmt.Fprintf(&b, "- %s\n", f.Path)
		}
	}
	if rest := len(files) - names; rest > 0 {
		fmt.Fprintf(&b, "- and %d more, not named here\n", rest)
	}
	return b.String()
}

// notWhole says a change past diff-lines-max, or past what the context
// budget leaves the diff (diffRoom), on every run of its head, the reader
// asked or not (a re-run reads nothing new): the review may not be whole,
// and the merge policy holds on it.
func notWhole(runDir, repo string, s Settings, base, head string) []verdict.Finding {
	diff, err := wholeChange(repo, s, base, head)
	shown, all, left, past := cutChange(diff, s.DiffLinesMax, diffRoom(runDir, repo))
	if err != nil || all == 0 {
		return nil
	}
	return []verdict.Finding{notWholeSaid(all, strings.Count(shown, "\n")-2, len(left), past)}
}

// notWholeSaid is review-not-whole: the change of all lines cut to shown,
// past what cut it, files not shown whole.
func notWholeSaid(all, shown, files int, past string) verdict.Finding {
	raise := verdict.Setting("reviewer", "diff-lines-max")
	if past != "diff-lines-max" {
		raise = "the role's context budget (context.budget in its role.yaml)"
	}
	return verdict.Finding{Rule: "review-not-whole", Level: "warn",
		Message: fmt.Sprintf("the change given to the reviewer's agent is cut from %d to %d lines, past %s: %d %s not shown whole, named to it: the review may not be whole; raise %s, or split the change",
			all, shown, past, files, plural(files, "file", "files"), raise)}
}

// readerRoom is the characters the reader's task may hold for its call
// to stay within the role's context budget, measured as the engine
// measures it: the same role and facets (agent.Prompt), agent.Tokens, the
// run's size factor in. 0 when the role or its budget is not known: the
// engine then says a prompt too large when it asks.
func readerRoom(runDir, repo string) int {
	r, err := role.Load(os.Getenv("WORKLINE_ROLES_DIR"), roleName())
	if err != nil || r.Context.Budget <= 0 {
		return 0
	}
	asked := *r.ForTask("verify").Asked()
	budget := asked.Context.Budget * role.SizeFactor()
	asked.Context.Budget = 0
	dir, err := os.MkdirTemp(filepath.Join(runDir, "in"), "measure-")
	if err != nil {
		return 0
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if os.MkdirAll(filepath.Join(dir, "in"), 0o755) != nil || os.WriteFile(filepath.Join(dir, "in", "task.md"), nil, 0o644) != nil {
		return 0
	}
	system, user, err := agent.Prompt(agent.Request{RunDir: dir, Repo: repo, Role: &asked})
	if err != nil {
		return 0
	}
	return max(charsWithin(budget)-len(system)-len(user), 1)
}

// diffRoom is the characters of the diff the reader's task holds: three
// quarters of its room, the rest left to what the author says, the issue,
// the comments and the files named. 0: no limit known.
func diffRoom(runDir, repo string) int {
	return readerRoom(runDir, repo) * 3 / 4
}

// charsWithin is the most characters a prompt holds within so many
// tokens, by agent.Tokens' own estimate, whatever its ratio.
func charsWithin(budget int) int {
	lo, hi := 0, max(budget, 0)*16
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if agent.Tokens(mid) <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// diffPathOf is the file a `diff --git` line names, its new path; git
// quotes a path holding a special character ("b/caf\303\251.go"). Any
// other line, "".
func diffPathOf(l string) string {
	rest, ok := strings.CutPrefix(l, "diff --git ")
	if !ok {
		return ""
	}
	if i := strings.LastIndex(rest, ` "b/`); i >= 0 {
		if u, err := strconv.Unquote(rest[i+1:]); err == nil {
			return strings.TrimPrefix(u, "b/")
		}
	}
	_, name, _ := strings.Cut(rest, " b/")
	return name
}

// cutChange is the change as the reader's task shows it, cut past max
// lines or, chars above 0, past that many characters, whichever comes
// first: the diff shown, the lines the change holds (0: not cut), the
// files not shown whole, the one the cut falls in first, and what cut it.
func cutChange(diff string, max, chars int) (shown string, all int, left []string, past string) {
	lines := strings.SplitAfter(diff, "\n")
	if lines[len(lines)-1] == "" { // the newline ending the last line opens none
		lines = lines[:len(lines)-1]
	}
	at, size, past := len(lines), 0, "diff-lines-max"
	for i, l := range lines {
		if size += len(l); max > 0 && i >= max || chars > 0 && size > chars {
			at = i
			if max <= 0 || i < max {
				past = "what the reviewer's context budget leaves it"
			}
			break
		}
	}
	if at == len(lines) {
		return diff, 0, nil, ""
	}
	midway := ""
	for i, l := range lines {
		name := diffPathOf(strings.TrimSuffix(l, "\n"))
		if name == "" {
			continue
		}
		if i < at {
			midway = name + " (cut midway)"
		} else {
			if i == at {
				midway = "" // the cut falls between two files
			}
			left = append(left, name)
		}
	}
	if midway != "" {
		left = append([]string{midway}, left...)
	}
	return strings.Join(lines[:at], "") + "\n(the change is cut here, past " + past + ": the files named below are not shown whole)\n", len(lines), left, past
}
