package reviewer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/jsonfile"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/worktree"
)

// A change whose reader's task does not fit one call is read in parts, by
// the engine's parts (in/parts/<name>/task.md, asked as the verify task):
// each part holds what every part needs — what the author says, the issue,
// what people and roles said, every file named — then a share of the
// diff, its files packed in order, a file larger than a part cut between
// its hunks, a hunk larger than a part cut between its lines. Every changed
// line is in one part; none is left out for the change's size. Post reads
// every part's answer as the one reader's (partsRead); a part that got no
// answer leaves its files unread, said (review-not-whole).

// readerPart is one part of a change read in parts: its name under
// in/parts, the files its share of the diff holds, its changed lines; once
// read, why it got no answer that reads ("": it did).
type readerPart struct {
	Name    string   `json:"name"`
	Files   []string `json:"files"`
	Changed int      `json:"changed"`
	Unread  string   `json:"unread,omitempty"`
}

// readerPartsFile keeps the parts pre wrote, for post, under in/; and,
// under out/, each as post read it.
const readerPartsFile = "reader-parts.json"

// partRoomMin is the least room a part leaves for its share of the diff,
// what every part holds shrunk already (shared): reached only on a
// context budget that barely holds the reader's instruction.
const partRoomMin = 4000

// askedAgainChars is the room kept in a part for an answer asked again
// once (the engine's parts): what was refused, about a thousand characters.
const askedAgainChars = 2000

// unit is a share of the diff of one file: its header, then whole hunks,
// or the lines of one hunk with a header of their own.
type unit struct {
	path string
	text string
}

// fileDiffs splits a diff into each file's, its header first, in git's
// order.
func fileDiffs(diff string) []unit {
	var out []unit
	for _, line := range strings.SplitAfter(diff, "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "diff --git ") || len(out) == 0 {
			out = append(out, unit{path: diffPathOf(strings.TrimSuffix(line, "\n"))})
		}
		out[len(out)-1].text += line
	}
	return out
}

// pack shares the units into parts, in order, each within chars
// characters (0: one part). A unit that fits a part of its own is never
// cut to fill one; a larger one is cut to fill what is left, between its
// hunks, else within one; a line longer than a part, in marked pieces.
func pack(units []unit, chars int) [][]unit {
	if chars <= 0 {
		return [][]unit{units}
	}
	var parts [][]unit
	var cur []unit
	used := 0
	flush := func() {
		if len(cur) > 0 {
			parts = append(parts, cur)
		}
		cur, used = nil, 0
	}
	queue := slices.Clone(units)
	for len(queue) > 0 {
		u := queue[0]
		if len(u.text) <= chars-used {
			cur, used = append(cur, u), used+len(u.text)
			queue = queue[1:]
			continue
		}
		if len(cur) > 0 && len(u.text) <= chars {
			flush()
			continue
		}
		head, rest, ok := u.cut(chars-used, false)
		if !ok {
			if len(cur) > 0 {
				flush()
				continue
			}
			if head, rest, ok = u.cut(chars, true); !ok { // nothing to cut it by: whole, alone
				head, rest = u, unit{path: u.path}
			}
		}
		cur = append(cur, head)
		if rest.empty() {
			queue = queue[1:]
		} else {
			queue[0] = rest
		}
		flush()
	}
	flush()
	return parts
}

// empty says whether the unit holds no line of its file's change: what is
// left of one cut at its end.
func (u unit) empty() bool {
	return !strings.HasPrefix(u.text, "@@") && !strings.Contains(u.text, "\n@@")
}

// hunkHead is a hunk's header, its numbers read to cut it.
var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)`)

// cut is the longest head of the unit within chars characters, holding at
// least one line of its change, and the rest; false when not even one
// fits, unless forced: then one line. It cuts between hunks, else within
// the first, each piece with the file's header and a hunk header of its
// own.
func (u unit) cut(chars int, force bool) (head, rest unit, ok bool) {
	all := strings.SplitAfter(u.text, "\n")
	if all[len(all)-1] == "" {
		all = all[:len(all)-1]
	}
	h := 0 // the file's header: up to its first hunk
	for h < len(all) && !strings.HasPrefix(all[h], "@@") {
		h++
	}
	header, body := strings.Join(all[:h], ""), all[h:]
	if len(body) == 0 {
		return u, u, false
	}
	taken, end := header, 0 // whole hunks first, while they fit
	for i := 0; i < len(body); {
		j := i + 1
		for j < len(body) && !strings.HasPrefix(body[j], "@@") {
			j++
		}
		if len(taken)+len(strings.Join(body[i:j], "")) > chars {
			break
		}
		taken, end, i = taken+strings.Join(body[i:j], ""), j, j
	}
	if end > 0 {
		return unit{u.path, taken}, unit{u.path, header + strings.Join(body[end:], "")}, true
	}
	m := hunkHead.FindStringSubmatch(strings.TrimRight(body[0], "\n"))
	if m == nil {
		return u, u, false
	}
	j := 1
	for j < len(body) && !strings.HasPrefix(body[j], "@@") {
		j++
	}
	hunk := body[1:j]
	oldFrom, _ := strconv.Atoi(m[1])
	newFrom, _ := strconv.Atoi(m[3])
	k := 0 // lines while they fit, a `\` line never apart from the line before it
	for k < len(hunk) {
		next := k + 1
		for next < len(hunk) && strings.HasPrefix(hunk[next], `\`) {
			next++
		}
		if len(header)+len(hunkPiece(hunk[:next], oldFrom, newFrom, m[5])) > chars {
			break
		}
		k = next
	}
	var pieces []string
	if k == 0 {
		if !force {
			return u, u, false
		}
		// One line longer than a part: cut in pieces, each a hunk of its
		// own, marked, so every character of it is read.
		if pieces, k = linePieces(u.path, header, hunk, oldFrom, newFrom, m[5], chars); pieces == nil {
			k = 1 // not even a mark fits: the line whole, alone
		}
	}
	after := strings.Join(body[j:], "") // the hunks after this one
	if pieces != nil {
		if k < len(hunk) {
			o, n := hunkSpan(hunk[:k])
			after = hunkPiece(hunk[k:], restAt(oldFrom, o), restAt(newFrom, n), m[5]) + after
		}
		return unit{u.path, header + pieces[0]}, unit{u.path, header + strings.Join(pieces[1:], "") + after}, true
	}
	if k == len(hunk) {
		return unit{u.path, header + hunkPiece(hunk, oldFrom, newFrom, m[5])}, unit{u.path, header + strings.Join(body[j:], "")}, true
	}
	o, n := hunkSpan(hunk[:k])
	return unit{u.path, header + hunkPiece(hunk[:k], oldFrom, newFrom, m[5])},
		unit{u.path, header + hunkPiece(hunk[k:], restAt(oldFrom, o), restAt(newFrom, n), m[5]) + after}, true
}

// restAt is the line the rest of a hunk starts at, from its first and
// the lines taken before it: 0 for a side with no line, a new file's old
// side, a removed file's new one.
func restAt(from, taken int) int {
	if from == 0 {
		return 0
	}
	return from + taken
}

// linePieces cuts the first line of a hunk, longer than a part, into
// pieces within chars characters each, its file's header in: each a hunk
// of that one line, a piece of it, and a mark after it saying which line
// of which file, its length, and which piece of how many. A `\` line
// after it (no newline at end of file) goes with the last piece. It
// returns the pieces and the lines of the hunk they hold; none when not
// even a mark and a few characters fit.
func linePieces(path, header string, hunk []string, oldAt, newAt int, section string, chars int) ([]string, int) {
	line := strings.TrimSuffix(hunk[0], "\n")
	if line == "" {
		return nil, 0
	}
	sign, text := line[:1], line[1:]
	taken := 1
	for taken < len(hunk) && strings.HasPrefix(hunk[taken], `\`) {
		taken++
	}
	tail := strings.Join(hunk[1:taken], "")
	what, at := "line", newAt
	switch sign {
	case "+":
		what = "added line"
	case "-":
		what, at = "removed line", oldAt
	}
	head := hunkPiece([]string{sign + "\n"}, oldAt, newAt, section)
	head = head[:len(head)-2] // the hunk's header alone
	const goesOn = "; it goes on in the next piece"
	mark := func(k, n int) string {
		said := fmt.Sprintf("\\ %s %d of %s, %d characters, cut for its length: piece %d of %d", what, at, path, utf8.RuneCountInString(text), k, n)
		if k < n {
			said += goesOn
		}
		return said + "\n"
	}
	// Each piece within chars: its mark at its longest, as many pieces as
	// characters.
	size := chars - len(header) - len(head) - len(sign) - 1 - len(tail) - len(mark(len(text), len(text))) - len(goesOn)
	if size < pieceMin {
		return nil, 0
	}
	var chunks []string
	for rest := text; rest != ""; {
		end := min(size, len(rest))
		for end < len(rest) && end > 0 && !utf8.RuneStart(rest[end]) {
			end-- // never within a character
		}
		if end == 0 {
			end = min(size, len(rest))
		}
		chunks = append(chunks, rest[:end])
		rest = rest[end:]
	}
	pieces := make([]string, len(chunks))
	for k, c := range chunks {
		pieces[k] = head + sign + c + "\n"
		if k == len(chunks)-1 {
			pieces[k] += tail
		}
		pieces[k] += mark(k+1, len(chunks))
	}
	return pieces, taken
}

// pieceMin is the least a piece of a line cut for its length holds: less,
// and the line goes whole, alone.
const pieceMin = 64

// hunkPiece is lines of a hunk under a header of their own, from the old
// and new lines given.
func hunkPiece(lines []string, oldAt, newAt int, section string) string {
	o, n := hunkSpan(lines)
	return fmt.Sprintf("@@ -%d,%d +%d,%d @@%s\n", oldAt, o, newAt, n, section) + strings.Join(lines, "")
}

// hunkSpan counts the old and new lines a hunk's lines hold.
func hunkSpan(lines []string) (o, n int) {
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "-"):
			o++
		case strings.HasPrefix(l, "+"):
			n++
		case strings.HasPrefix(l, `\`): // no newline at end of file
		default:
			o, n = o+1, n+1
		}
	}
	return o, n
}

// changedLines counts the lines a diff adds and removes, in its hunks:
// neither a file's header (`+++`, `---`) nor a line of context.
func changedLines(diff string) int {
	n, inHunk := 0, false
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			inHunk = false
		case strings.HasPrefix(l, "@@"):
			inHunk = true
		case inHunk && (strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-")):
			n++
		}
	}
	return n
}

// sizeSaid is the remark on a change past size-indicator-lines: its
// changed lines, and a question to its author, whether it could be split.
// An indicator only: the change is read whole all the same, and nothing
// holds on it.
func sizeSaid(diff string, s Settings) []verdict.Finding {
	n := changedLines(diff)
	if s.SizeIndicator <= 0 || n <= s.SizeIndicator {
		return nil
	}
	return []verdict.Finding{{Rule: "change-size", Level: "info",
		Message: fmt.Sprintf("%d lines changed, past the %d at which the reviewer asks: could this change be split, a move apart from a change of behaviour, one concern a pull request? It is read whole all the same; this holds nothing", n, s.SizeIndicator)}}
}

// partNote tells a part that it holds a share of the change, which, and
// where the rest is: its files and the other parts' by name, or, listed
// false, counted, each named in the diff that holds it.
func partNote(k, n int, mine, others []string, canRead, listed bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## This part\n\nThe change does not fit one call: it is read in %d parts, each asked apart, each holding a share of its diff; every changed line is in one of them. This is part %d of %d. Review its diff below as the change's reviewer, and answer for it.", n, k, n)
	if canRead {
		b.WriteString(" What the change owes may be done in another part: before you say something is missing, look for it in the repository at the head, the other parts' files included.")
	} else {
		b.WriteString(" What the change owes may be done in another part, which you cannot read: never say missing what the other parts' files may hold.")
	}
	switch {
	case !listed:
		fmt.Fprintf(&b, "\n\nThis part holds %d of the change's %d files, each named in its diff below; the other parts hold the other %d.\n", len(mine), len(mine)+len(others), len(others))
	default:
		b.WriteString("\n\nThis part's files:\n\n- " + strings.Join(mine, "\n- ") + "\n")
		if len(others) > 0 {
			b.WriteString("\nThe other parts' files:\n\n- " + strings.Join(others, "\n- ") + "\n")
		}
	}
	return b.String() + "\n"
}

// piecesSaid tells a part whose diff holds a line cut for its length how
// to read it; "" when it holds none.
func piecesSaid(diff string) string {
	if !strings.Contains(diff, cutForItsLength) {
		return ""
	}
	return "A line too long for one part is cut in pieces, each under a hunk header of that line and marked after it (`\\ ... " + cutForItsLength + " piece 2 of 3`): read them as one line, the pieces another part holds included.\n\n"
}

// cutForItsLength marks each piece of a line cut for its length.
const cutForItsLength = "cut for its length:"

// shared is what every part of the reader holds but its share of the
// diff, shrunk until that share has half the room at least: past it,
// the names of the files ignore keeps out go first, counted; then the
// change's files, counted, each named in the diff that holds it; then
// what the author says, what people and the other roles said, and the
// issues, each cut by its last lines, said (cut). names and listed are
// what the note keeps; files, the change's; common, the characters it
// holds, its note at its longest.
func (in *readerInput) shared(room int, files []string, cut func(what string, from, to int)) (names int, listed bool, common int) {
	names, listed = min(len(in.ignored), ignoredNamesMax), true
	measure := func() int { // its own note at its longest: every file named
		mine, others := files, []string(nil)
		if len(files) > 1 {
			mine, others = files[:1], files[1:]
		}
		return len(in.task("", names, partNote(99999, 99999, mine, others, in.canRead, listed)+piecesSaid(cutForItsLength)))
	}
	if common = measure(); common <= room/2 {
		return names, listed, common
	}
	if names = 0; measure() <= room/2 {
		return names, listed, measure()
	}
	if listed = false; measure() <= room/2 {
		return names, listed, measure()
	}
	texts := []struct {
		what string
		text *string
	}{
		{"what the author says (the commit messages, the merge request)", &in.st.Testimony},
		{"what people said on the issues and the merge request", &in.st.People},
		{"what the other roles said on the merge request", &in.st.Roles},
	}
	for i := len(in.st.Issues) - 1; i >= 0; i-- {
		texts = append(texts, struct {
			what string
			text *string
		}{"the issue " + in.st.Issues[i].Ref() + " the change closes", &in.st.Issues[i].Text})
	}
	for _, t := range texts {
		over := measure() - room/2
		if over <= 0 {
			break
		}
		if kept, from, to := cutChars(*t.text, len(*t.text)-over); to < from {
			*t.text = kept
			cut(t.what, from, to)
		}
	}
	return names, listed, measure()
}

// cutChars keeps the first whole lines of text within chars characters,
// a line saying the cut last; from and to are its lines before and
// after, the same when it fits.
func cutChars(text string, chars int) (kept string, from, to int) {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(text) <= chars {
		return text, len(lines), len(lines)
	}
	said := func(n int) string {
		return fmt.Sprintf("\n(cut here: %d more lines, so that each part of the change has room for its share of the diff)\n", n)
	}
	room, size := chars-len(said(len(lines))), 0
	for to < len(lines) && size+len(lines[to]) <= room {
		size += len(lines[to])
		to++
	}
	return strings.Join(lines[:to], "") + said(len(lines)-to), len(lines), to
}

// readInParts writes the reader's task in parts when the whole change's
// does not fit one call (readerRoom): one part a share of the diff, each
// asked by the engine as the verify task, reading the run's one tree at
// the head when the agent reads files. A task that fits, or a run that
// asks no reader, writes none: post asks the one reader (askVerifier).
func readInParts(runDir, repo string) int {
	st, ai := state{}, os.Getenv("WORKLINE_AI")
	s, err := settings(runDir)
	if err != nil || jsonfile.Read(filepath.Join(runDir, "in", "review-state.json"), &st) != nil || st.Warn == warnOnly {
		return 0
	}
	room := readerRoom(runDir, repo)
	diff, err := wholeChange(repo, s, st.Base, st.Head)
	if err != nil || room <= 0 { // post says what failed, or the engine a prompt too large
		return 0
	}
	ignored, errIgnored := ignoredFiles(repo, s, st.Base, st.Head)
	in := readerInput{st: st, canRead: agent.ReadsFiles(ai), ignored: ignored, errIgnored: errIgnored, left: leftSaid(s)}
	if in.fits(diff, room) {
		return 0
	}
	// One tree at the head for every part, the run's, dropped with it.
	if in.canRead && agent.ReadTree(runDir) == "" {
		if err := worktree.RunTree(repo, st.Head, runDir, agent.ReadTreeDir); err != nil {
			return fail(err)
		}
	}
	units := fileDiffs(diff)
	var all []string
	for _, u := range units {
		all = append(all, u.path)
	}
	// What every part holds, shrunk until a part's share of the diff has
	// half the room at least: never a part refused for its size.
	names, listed, common := in.shared(room, all, func(what string, from, to int) {
		_ = verdict.SayCut(runDir, fmt.Sprintf("%s, given to each part of the reviewer's agent, is cut from %d to %d lines, so that each part has room for its share of the change", what, from, to))
	})
	shares := pack(units, max(room-common-askedAgainChars, partRoomMin))
	width := len(strconv.Itoa(len(shares)))
	var parts []readerPart
	for k, share := range shares {
		p := readerPart{Name: fmt.Sprintf("reader-%0*d", width, k+1)}
		var text strings.Builder
		for _, u := range share {
			text.WriteString(u.text)
			if !slices.Contains(p.Files, u.path) {
				p.Files = append(p.Files, u.path)
			}
		}
		p.Changed = changedLines(text.String())
		others := slices.DeleteFunc(slices.Clone(all), func(f string) bool { return slices.Contains(p.Files, f) })
		task := in.task(text.String(), names, partNote(k+1, len(shares), p.Files, others, in.canRead, listed)+piecesSaid(text.String()))
		dir := filepath.Join(runDir, "in", "parts", p.Name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(err)
		}
		if err := errors.Join(os.WriteFile(filepath.Join(dir, "task.md"), []byte(task), 0o644), os.WriteFile(filepath.Join(dir, "task-kind"), []byte("verify\n"), 0o644)); err != nil {
			return fail(err)
		}
		if in.canRead { // the engine asks the part in runDir/parts/<name>: it reads the run's one tree
			part := filepath.Join(runDir, "parts", p.Name)
			if err := errors.Join(os.MkdirAll(part, 0o755), os.WriteFile(agent.TreeAt(part, agent.ReadTreeDir), []byte(agent.ReadTree(runDir)+"\n"), 0o644)); err != nil {
				return fail(err)
			}
		}
		parts = append(parts, p)
	}
	if err := writeJSON(filepath.Join(runDir, "in", readerPartsFile), parts); err != nil {
		return fail(err)
	}
	return 0
}

// readerParts are the parts pre wrote; none when the one reader is asked.
func readerParts(runDir string) []readerPart {
	var parts []readerPart
	if jsonfile.Read(filepath.Join(runDir, "in", readerPartsFile), &parts) != nil {
		return nil
	}
	return parts
}

// partsRead reads what each part of the reader answered, once the engine
// asked them all, as the one reader's answer (verified): the notes of the
// parts that read, in out/shadow/out, and why, "answered" unless no part
// did. A part with no answer, or one that does not read as a reader's
// (readLines), is kept unread, why said, for applied (partsUnread).
func partsRead(runDir, repo string, parts []readerPart, v *Review) (string, error) {
	var st state
	s, err := settings(runDir)
	if err = errors.Join(err, jsonfile.Read(filepath.Join(runDir, "in", "review-state.json"), &st)); err != nil {
		return "", err
	}
	_, errIgnored := ignoredFiles(repo, s, st.Base, st.Head)
	ignoredUnlisted(v, errIgnored)
	v.Verifier = &Verified{}
	var notes []intent.Intention
	why := ""
	for i, p := range parts {
		said, err := partSaid(runDir, p.Name)
		var vf Verified
		clean, bad := readLines(said, &vf)
		switch {
		case err != nil:
			parts[i].Unread = err.Error()
		case len(bad) > 0:
			parts[i].Unread = "a BLOCK line that does not read as `BLOCK <path>:<line> — <why>`: " + wording.OneLineCut(bad[0], 200)
		case len(vf.Added)+len(vf.Warned) == 0 && !clean:
			parts[i].Unread = "refused, in none of its forms: " + wording.OneLineCut(said, 200)
		default:
			notes = append(notes, intent.Intention{Kind: "note", Value: unsaid(said, notes)})
			continue
		}
		if why == "" {
			why = fmt.Sprintf("no part of the change got an answer that reads (part %d: %s)", i+1, parts[i].Unread)
		}
	}
	if len(notes) > 0 {
		why = "answered"
	}
	out := filepath.Join(runDir, "out", "shadow", "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	if err := errors.Join(intent.Write(filepath.Join(out, "intentions.yaml"), notes), writeJSON(filepath.Join(runDir, "out", readerPartsFile), parts)); err != nil {
		return "", err
	}
	return why, nil
}

// unsaid is a part's answer without the points a part before it made
// already, word for word: two parts finding the same hold, an issue's ask
// not done, say it once.
func unsaid(said string, before []intent.Intention) string {
	seen := map[string]bool{}
	for _, n := range before {
		for _, l := range strings.Split(fmt.Sprint(n.Value), "\n") {
			seen[strings.TrimSpace(l)] = true
		}
	}
	var kept []string
	for _, l := range strings.Split(said, "\n") {
		t := strings.TrimSpace(l)
		if f := strings.Fields(t); len(f) > 1 && (f[0] == "BLOCK" || f[0] == "WARN") && seen[t] {
			continue
		}
		kept = append(kept, l)
	}
	return strings.Join(kept, "\n")
}

// partSaid is what a part of the reader answered, its notes together,
// the prose after them in; or why it got none that reads: the engine's
// reason, its prose rescued as the one reader's is (afterProse).
func partSaid(runDir, name string) (string, error) {
	dir := filepath.Join(runDir, "in", "parts", name)
	var answers []intent.Intention
	switch why, err := os.ReadFile(filepath.Join(dir, "unanswered")); {
	case err == nil:
		// Prose before its note, left out, as the one reader's (#2582).
		if answers = afterProse(filepath.Join(runDir, "parts", name, "out", "agent-answer.txt")); answers == nil || !strings.HasPrefix(string(why), "invalid") {
			return "", errors.New(strings.TrimSpace(string(why)))
		}
	case !exists(filepath.Join(dir, "answer.yaml")):
		return "", errors.New("not asked")
	default:
		if answers, err = intent.Read(filepath.Join(dir, "answer.yaml")); err != nil {
			return "", fmt.Errorf("its answer does not read: %w", err)
		}
	}
	var said strings.Builder
	for _, a := range answers {
		if a.Kind == "note" {
			fmt.Fprintln(&said, a.Value)
		}
	}
	// Prose after its note, the engine skipped (answer-mended): read as
	// the note's, so a hold written in it is never lost.
	if raw, err := os.ReadFile(filepath.Join(runDir, "parts", name, "out", "agent-answer.txt")); err == nil {
		if _, prose, _, ok := agent.BeforeProse(string(raw), []string{"note"}); ok {
			fmt.Fprintln(&said, "\n"+prose)
		}
	}
	return said.String(), nil
}

// partsAsRead are the parts as post read them (partsRead), each with why
// it got no answer that reads; none when the one reader was asked.
func partsAsRead(runDir string) []readerPart {
	var parts []readerPart // in/ is pre's, never written after it
	if jsonfile.Read(filepath.Join(runDir, "out", readerPartsFile), &parts) != nil {
		return nil
	}
	return parts
}

// unreadFiles are the files of the parts no agent read: what stood on
// them from a review before stands, none of it read again (applyVerifier).
func unreadFiles(runDir string) []string {
	var files []string
	for _, p := range partsAsRead(runDir) {
		if p.Unread != "" {
			files = append(files, p.Files...)
		}
	}
	return files
}

// partsUnread says what of the change no part read, the parts read: each
// part with no answer that reads, its files and why (review-not-whole).
// The review is not whole: its commits are not recorded as read, and the
// merge waits until a run on the head reads them (the review's check
// re-run) or a person who read those files puts workline:accepted-whole;
// nothing starts that run on its own.
func partsUnread(runDir string, st state, v *Review) {
	parts := partsAsRead(runDir)
	for i, p := range parts {
		if p.Unread == "" {
			continue
		}
		v.Findings = append(v.Findings, verdict.Finding{Rule: "review-not-whole", Level: "warn",
			Message: fmt.Sprintf("part %d of %d of the change, %d changed %s in %s, was read by no agent: %s. Its commits are not recorded as read, and the merge waits: re-run the review's check on this head, or read those files and put `workline:accepted-whole`",
				i+1, len(parts), p.Changed, wording.Plural(p.Changed, "line", "lines"), strings.Join(p.Files, ", "), p.Unread)})
		v.Complete, v.Record = false, st.Record
		v.Record.Blocks = st.Standing
	}
}
