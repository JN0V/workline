package reviewer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/JN0V/workline/internal/agent"
	"github.com/JN0V/workline/internal/intent"
	"github.com/JN0V/workline/internal/kit/verdict"
	"github.com/JN0V/workline/internal/kit/worktree"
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
	shownDiff, all, left := cutChange(diff, s.DiffLinesMax)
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
	task := fmt.Sprintf("# The change to review\n\nThe commits %s..%s. %s\n\n%s\n%s\n%s\n## The change\n\n```diff\n%s```\n",
		short(st.Base), short(st.Head), where, st.Testimony, whatFor(st.Issues, st.Beyond), st.People, shownDiff)
	if all > 0 { // what is not shown whole is named
		read := "Read each in the repository at the head, against the base."
		if !strings.HasPrefix(where, "Your working directory") {
			read = "You cannot read them: what you were not shown is not reviewed, so never answer that it holds nothing."
		}
		task += "\n## Files the change touches, not shown whole above\n\nThe change is past what one task shows. " + read + "\n\n- " + strings.Join(left, "\n- ") + "\n"
	}
	if len(shown) > 0 {
		task += "\n## A first review\n\n" + b.String()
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
	to := map[string]*[]string{"KEEP": &vf.Kept, "DROP": &vf.Dropped, "BLOCK": &vf.Added, "WARN": &vf.Warned}
	for _, l := range strings.Split(said, "\n") {
		if f := strings.Fields(strings.TrimLeft(l, " >*-")); len(f) > 1 && to[f[0]] != nil && !noPoint(f[1:]) {
			*to[f[0]] = append(*to[f[0]], strings.Join(f[1:], " "))
		}
	}
	if why == "answered" && len(vf.Kept)+len(vf.Dropped)+len(vf.Added)+len(vf.Warned) == 0 && !strings.Contains(strings.ToLower(said), "no blocking defect") {
		why = "refused, in none of its forms: " + oneLine(said, 200)
	}
	line := fmt.Sprintf("the reader: %d blocking, %d warnings", len(vf.Added), len(vf.Warned))
	if s, err := settings(runDir); err == nil && !s.readerBlocks() && len(vf.Added) > 0 {
		line = fmt.Sprintf("the reader: 0 blocking, %d warnings (%d it would block on, ai-findings: warn)", len(vf.Added)+len(vf.Warned), len(vf.Added))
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
	if v.Verifier.NoAnswer != "" {
		// Not reviewed: nothing of the run is recorded, the summary
		// comment written again without the commits it took as read.
		var st state
		s, err := settings(runDir)
		if err = errors.Join(err, readJSON(filepath.Join(runDir, "in", "review-state.json"), &st)); err != nil {
			return fail(err)
		}
		notRead(&v, st, v.Verifier.NoAnswer)
		if err := resummarized(runDir, repo, s, st, &v); err != nil {
			return fail(err)
		}
		return written(runDir, v)
	}
	if err := applyVerifier(runDir, repo, &v); err != nil {
		return fail(err)
	}
	if v.Complete && v.Subject != "spec" { // the record kept on this machine, the answer applied
		if err := saveLocal(repo, v.Warn, v.Record); err != nil {
			return fail(err)
		}
	}
	v.Summary = strings.TrimPrefix(v.Summary+"; "+strings.TrimSpace(string(said)), "; ")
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
	// (Stood, the count it was written with).
	gone, found := len(v.Record.Blocks), len(v.Findings)
	v.Record.Blocks = slices.DeleteFunc(v.Record.Blocks, func(b Block) bool { return b.Lens == verifierLens })
	v.Findings = slices.DeleteFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == verifierLens })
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
	for _, a := range vf.Warned { // said, never held on: not kept in the record
		where, reason := addedOf(a)
		v.Findings = append(v.Findings, verdict.Finding{Rule: verifierLens, Where: where, Level: "warn", Message: "Warning: " + reason})
		changed = true
	}
	if !changed {
		return nil
	}
	v.Status = status(v.Findings)
	switch {
	case before == verdict.Block && v.Status == verdict.Pass:
		v.Summary = strings.Replace(v.Summary, "; the author fixes what blocks", "", 1)
	case before != verdict.Block && v.Status == verdict.Block:
		v.Summary += "; the author fixes what blocks"
	}
	return resummarized(runDir, repo, s, st, v)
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
func resummarized(runDir, repo string, s Settings, st state, v *Review) error {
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
	intents[at] = summaryIntention(repo, s, st, v, v.Change, issues, nil)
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

// notWhole says a change past diff-lines-max on every run of its head,
// the reader asked or not (a re-run reads nothing new): the review may not
// be whole, and the merge policy holds on it.
func notWhole(repo string, s Settings, base, head string) []verdict.Finding {
	diff, err := wholeChange(repo, s, base, head)
	_, all, left := cutChange(diff, s.DiffLinesMax)
	if err != nil || all == 0 {
		return nil
	}
	return []verdict.Finding{{Rule: "review-not-whole", Level: "warn",
		Message: fmt.Sprintf("the change given to the reviewer's agent is cut from %d to %d lines, past diff-lines-max: %d %s not shown whole, named to it: the review may not be whole; raise %s, or split the change",
			all, s.DiffLinesMax, len(left), plural(len(left), "file", "files"), verdict.Setting("reviewer", "diff-lines-max"))}}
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
// lines: the diff shown, the lines the change holds (0: not cut), and the
// files not shown whole, the one the cut falls in first.
func cutChange(diff string, max int) (shown string, all int, left []string) {
	lines := strings.SplitAfter(diff, "\n")
	if lines[len(lines)-1] == "" { // the newline ending the last line opens none
		lines = lines[:len(lines)-1]
	}
	if max <= 0 || len(lines) <= max {
		return diff, 0, nil
	}
	midway := ""
	for i, l := range lines {
		name := diffPathOf(strings.TrimSuffix(l, "\n"))
		if name == "" {
			continue
		}
		if i < max {
			midway = name + " (cut midway)"
		} else {
			if i == max {
				midway = "" // the cut falls between two files
			}
			left = append(left, name)
		}
	}
	if midway != "" {
		left = append([]string{midway}, left...)
	}
	return strings.Join(lines[:max], "") + "\n(the change is cut here, past diff-lines-max: the files named below are not shown whole)\n", len(lines), left
}
