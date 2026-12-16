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

// partRoomMin is the least room a part leaves for its share of the diff;
// less, and what every part holds fills the window already: the part is
// asked all the same, and the engine says its prompt over the budget.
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
// hunks, else within one; a line longer than a part is read alone.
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
	k := 0
	for k < len(hunk) && len(header)+len(hunkPiece(hunk[:k+1], oldFrom, newFrom, m[5])) <= chars {
		k++
	}
	if k == 0 {
		if !force {
			return u, u, false
		}
		k = 1
	}
	if k == len(hunk) {
		return unit{u.path, header + hunkPiece(hunk, oldFrom, newFrom, m[5])}, unit{u.path, header + strings.Join(body[j:], "")}, true
	}
	o, n := hunkSpan(hunk[:k])
	restOld, restNew := oldFrom+o, newFrom+n
	if oldFrom == 0 { // a new file: no old line to start from
		restOld = 0
	}
	if newFrom == 0 { // a file removed
		restNew = 0
	}
	return unit{u.path, header + hunkPiece(hunk[:k], oldFrom, newFrom, m[5])},
		unit{u.path, header + hunkPiece(hunk[k:], restOld, restNew, m[5]) + strings.Join(body[j:], "")}, true
}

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
// where the rest is.
func partNote(k, n int, mine, others []string, canRead bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## This part\n\nThe change does not fit one call: it is read in %d parts, each asked apart, each holding a share of its diff; every changed line is in one of them. This is part %d of %d. Review its diff below as the change's reviewer, and answer for it.", n, k, n)
	if canRead {
		b.WriteString(" What the change owes may be done in another part: before you say something is missing, look for it in the repository at the head, the other parts' files included.")
	} else {
		b.WriteString(" What the change owes may be done in another part, which you cannot read: never say missing what the other parts' files may hold.")
	}
	b.WriteString("\n\nThis part's files:\n\n- " + strings.Join(mine, "\n- ") + "\n")
	if len(others) > 0 {
		b.WriteString("\nThe other parts' files:\n\n- " + strings.Join(others, "\n- ") + "\n")
	}
	return b.String() + "\n"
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
	in := readerInput{st: st, canRead: agent.ReadsFiles(ai), ignored: ignored, errIgnored: errIgnored}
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
	// What every part holds, its own note at its longest: past half the
	// room, the names of the files ignore keeps out go first, counted.
	names := min(len(ignored), ignoredNamesMax)
	common := len(in.task("", names, partNote(99, 99, all, nil, in.canRead)))
	if names > 0 && common > room/2 {
		names = 0
		common = len(in.task("", names, partNote(99, 99, all, nil, in.canRead)))
	}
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
		task := in.task(text.String(), names, partNote(k+1, len(shares), p.Files, others, in.canRead))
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

// partSaid is what a part of the reader answered, its notes together; or
// why it got none that reads: the engine's reason, its prose rescued as
// the one reader's is (afterProse).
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
// The review is not whole: its commits are not recorded as read, so the
// next run reads them again; until then the merge waits.
func partsUnread(runDir string, st state, v *Review) {
	parts := partsAsRead(runDir)
	for i, p := range parts {
		if p.Unread == "" {
			continue
		}
		v.Findings = append(v.Findings, verdict.Finding{Rule: "review-not-whole", Level: "warn",
			Message: fmt.Sprintf("part %d of %d of the change, %d changed %s in %s, was read by no agent: %s; the commits are read again on the next run, and the merge waits until then",
				i+1, len(parts), p.Changed, wording.Plural(p.Changed, "line", "lines"), strings.Join(p.Files, ", "), p.Unread)})
		v.Complete, v.Record = false, st.Record
		v.Record.Blocks = st.Standing
	}
}
