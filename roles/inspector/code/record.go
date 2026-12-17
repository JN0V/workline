package inspector

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/inspectmark"
)

// commentMax is the most characters the comment holds: GitHub takes
// 65,536. shownMax, the most triages it lists; the run's summary holds
// them all.
const (
	commentMax = 60000
	shownMax   = 25
)

// comment is the inspector's one comment on the merge request: the
// triage of the findings at the head, in the order to fix them, and the
// record hidden below.
func comment(run Run, shown []inspectmark.Triaged) string {
	var b strings.Builder
	n := len(run.Found)
	fps := 0
	for _, t := range shown {
		if t.FalsePositive {
			fps++
		}
	}
	switch {
	case n == 0:
		fmt.Fprintf(&b, "**workline inspector** — no new finding of the gates at %s.\n\n", span(wording.Short(run.Head)))
	default:
		fmt.Fprintf(&b, "**workline inspector** — the gates' %d new %s at %s: %d triaged, %d likely %s.\n\n", n, wording.Plural(n, "finding", "findings"),
			span(wording.Short(run.Head)), len(shown), fps, wording.Plural(fps, "a false positive", "false positives"))
	}
	b.WriteString("It reads apart from the verdict and never changes it: a finding that blocks still blocks. The gates show each finding beside its line; here, why it matters and the order to fix them.\n\n")
	for i, t := range shown {
		if i == shownMax {
			fmt.Fprintf(&b, "\n%d more triaged, not listed here: the run's summary lists them all.\n", len(shown)-shownMax)
			break
		}
		fmt.Fprintf(&b, "%d. **%s** at %s: ", i+1, span(t.RuleName()), span(t.Where))
		if t.FalsePositive {
			b.WriteString("**likely a false positive**: " + sentence(inert(t.Why)) + " ")
		}
		b.WriteString(sentence(inert(t.Matters)))
		if t.Fix != "" {
			b.WriteString(" Fix: " + sentence(inert(t.Fix)))
		}
		b.WriteString("\n")
	}
	if len(shown) > 0 {
		b.WriteString("\n")
	}
	for _, s := range run.Said {
		b.WriteString("- " + s + "\n")
	}
	keep := map[string]bool{}
	for _, f := range run.Found {
		keep[f.Fingerprint] = true
	}
	const note = "- %d triages not kept in this comment, past its size: asked again at the next push.\n"
	body := strings.TrimRight(b.String(), "\n") + "\n"
	at := forge.At(run.Head) // the head and the run, above the record (#598)
	record, left := run.Record.Lines(keep, commentMax-len(body)-len(note)-len(at)-10)
	if left > 0 {
		body += fmt.Sprintf(note, left)
	}
	return body + at + record
}

// task is the one part put to the agent: the findings to triage, each
// with the head's code around it, and those triaged before, for their
// place in the order only.
func task(repo string, s Settings, run Run, asked []inspectmark.Found) string {
	var b strings.Builder
	b.WriteString("# The gates' new findings to triage\n\n")
	fmt.Fprintf(&b, "The project's own tools, its gates, report these findings on the change, each new since the merge base. "+
		"Their verdict decides whether the change may merge: you never change it. At the head, %s.\n\n", wording.Short(run.Head))
	b.WriteString("For each finding to triage, answer one `triage`: why it matters in this project, in its own words, from the code shown; what to change; whether it looks like a false positive, and why; and its place in the order to fix every finding listed here, 1 the first.\n\n")
	if s.FindingsWeighAt > 0 && len(asked) > s.FindingsWeighAt {
		fmt.Fprintf(&b, "A triage usually holds no more than %d new findings (findings-weigh-at); here are %d. Weigh which matter most and triage those first; then one `note` saying which you left and why: those are asked again at the next push. Nothing you triage is cut.\n\n", s.FindingsWeighAt, len(asked))
	}
	for _, f := range asked {
		fmt.Fprintf(&b, "## %s — `%s`, %s", f.ID, wording.OneLine(f.Name()), f.Where())
		if f.Level != "" {
			fmt.Fprintf(&b, " (%s)", f.Level)
		}
		b.WriteString("\n\n")
		if f.Message != "" {
			fmt.Fprintf(&b, "%s\n\n", wording.OneLine(f.Message))
		}
		b.WriteString(around(repo, run.Head, f, s.LinesAround))
		b.WriteString("\n")
	}
	var before []inspectmark.Found
	for _, f := range run.Found {
		if strings.HasPrefix(f.ID, "r") {
			before = append(before, f)
		}
	}
	if len(before) > 0 {
		b.WriteString("## Triaged before, still new at the head\n\nGive each its place in the order only: `{finding: r1, order: 3}`.\n\n")
		for _, f := range before {
			t, _ := run.Record.Find(f.Fingerprint)
			fp := ""
			if t.FalsePositive {
				fp = " (likely a false positive)"
			}
			fmt.Fprintf(&b, "- %s — `%s`, %s: %s%s\n", f.ID, wording.OneLine(f.Name()), f.Where(), t.Matters, fp)
		}
	}
	return b.String()
}

// around is the head's code around a finding's line, numbered, the line
// marked; a file the head does not hold is said.
func around(repo, head string, f inspectmark.Found, n int) string {
	if f.Path == "" || f.Line <= 0 {
		return "(no line named)\n"
	}
	out, err := gitcmd.Output(repo, "show", head+":"+f.Path)
	if err != nil {
		return fmt.Sprintf("(%s is not at the head)\n", f.Path)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	from, to := max(f.Line-n, 1), min(f.Line+n, len(lines))
	if f.Line > len(lines) {
		return fmt.Sprintf("(%s holds %d lines at the head)\n", f.Path, len(lines))
	}
	var code strings.Builder
	for i := from; i <= to; i++ {
		mark := " "
		if i == f.Line {
			mark = ">"
		}
		fmt.Fprintf(&code, "%s%5d  %s\n", mark, i, lines[i-1])
	}
	fence := "```"
	for strings.Contains(code.String(), fence) {
		fence += "`"
	}
	return fence + "\n" + code.String() + fence + "\n"
}

// loadRecord reads the record: from the merge request's comment when the
// run is on one and may write there, else from the machine's. It says
// where it read it, whether it is the machine's, and why it could not.
// Only the last comment workline's own account wrote is read, the one
// Sticky edits (ADR-0051): on a public merge request anyone may comment,
// and the record is shown again under workline's name.
func loadRecord(repo string, s Settings) (inspectmark.Record, string, bool, error) {
	if t := mergeRequest(); t != nil && s.ForgeWrites {
		where := fmt.Sprintf("in its comment on merge request %d", t.ID)
		f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
		if err != nil {
			return inspectmark.Record{}, where, false, fmt.Errorf("the forge: %v", err)
		}
		if f == nil {
			return inspectmark.Record{}, where, false, errors.New("no forge to read the merge request's comments from")
		}
		kept, err := forge.ReadKept(f, *t)
		if err != nil {
			return inspectmark.Record{}, where, false, err
		}
		if text, ok := kept.Last(inspectmark.Marker); ok {
			r, err := inspectmark.ReadRecord(text)
			return r, where, false, err
		}
		return inspectmark.Record{}, where, false, kept.Unread(inspectmark.Marker)
	}
	file := localRecord(repo)
	where := "in " + file
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return inspectmark.Record{}, where, true, nil
	}
	if err != nil {
		return inspectmark.Record{}, where, true, err
	}
	r, err := inspectmark.ReadRecord(string(data))
	return r, where, true, err
}

// MergeComment is body, the comment a run writes, its record merged with
// the one the comment holds now, found, when a run applied since this one
// read read (#580): what that run triaged is kept, this run's triage of
// a finding both triaged, the others' gone first past the comment's
// size. A record that does not read leaves body as it is.
func MergeComment(body, read, found string) string {
	ours, err1 := inspectmark.ReadRecord(body)
	now, err2 := inspectmark.ReadRecord(found)
	was, err3 := inspectmark.ReadRecord(read)
	if err1 != nil || err2 != nil || err3 != nil {
		return body
	}
	// Triaged by a run applied since this one read: a finding this run
	// neither read nor triaged; one it read is its own to keep or leave.
	var since []inspectmark.Triaged
	for _, t := range now.Triaged {
		_, read := was.Find(t.Fingerprint)
		_, own := ours.Find(t.Fingerprint)
		if !read && !own {
			since = append(since, t)
		}
	}
	if len(since) == 0 {
		return body
	}
	head := body
	if at := strings.Index(body, inspectmark.RecordOpening); at >= 0 {
		head = strings.TrimSuffix(body[:at], "\n")
	}
	keep := map[string]bool{}
	for _, t := range ours.Triaged {
		keep[t.Fingerprint] = true
	}
	// This run's own lines fit this room already, its note counting those
	// it left out: past it, only triages of the run applied since go, the
	// oldest first and uncounted, as comment drops those of findings not
	// at the head; none of ours goes, so the count is 0.
	merged := inspectmark.Record{Triaged: append(since, ours.Triaged...)}
	record, _ := merged.Lines(keep, commentMax-len(head)-10)
	return head + record
}

// MergeInto is found, the comment a later run wrote, kept as it is but
// for its record, into which body's, an older run's applied after it, is
// merged (#598): what that older run triaged and found does not hold
// joins found's, gone first past the comment's size. marker, the
// comment's own, is taken out: the apply writes it again. "" when a
// record does not read.
func MergeInto(found, body, read, marker string) string {
	now, err1 := inspectmark.ReadRecord(found)
	ours, err2 := inspectmark.ReadRecord(body)
	was, err3 := inspectmark.ReadRecord(read)
	if err1 != nil || err2 != nil || err3 != nil {
		return ""
	}
	head := strings.TrimSpace(strings.Replace(found, marker, "", 1))
	if at := strings.Index(head, inspectmark.RecordOpening); at >= 0 {
		head = strings.TrimSuffix(head[:at], "\n")
	}
	keep := map[string]bool{}
	for _, t := range now.Triaged {
		keep[t.Fingerprint] = true
	}
	merged := now
	for _, t := range ours.Triaged {
		_, read := was.Find(t.Fingerprint)
		if _, there := now.Find(t.Fingerprint); !read && !there {
			merged.Triaged = append([]inspectmark.Triaged{t}, merged.Triaged...)
		}
	}
	record, _ := merged.Lines(keep, commentMax-len(head)-10)
	return head + record
}

// localRecord is the record's file on this machine, in the git directory.
func localRecord(repo string) string {
	dir, err := gitcmd.Output(repo, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return filepath.Join(repo, ".git", "workline", "inspector-record")
	}
	return filepath.Join(strings.TrimSpace(dir), "workline", "inspector-record")
}

// saveLocal keeps the record on this machine.
func saveLocal(repo string, r inspectmark.Record) error {
	file := localRecord(repo)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	text, _ := r.Lines(nil, 1<<30)
	return os.WriteFile(file, []byte(strings.TrimPrefix(text, "\n")+"\n"), 0o644)
}

// mergeRequest is the merge request the run is on, when a forge and a
// target are given and the target is one.
func mergeRequest() *forge.Target {
	if os.Getenv("WORKLINE_FORGE") == "" {
		return nil
	}
	kind, id, ok := strings.Cut(os.Getenv("WORKLINE_TARGET"), ":")
	n, err := strconv.Atoi(id)
	if !ok || err != nil || kind != "merge-request" {
		return nil
	}
	return &forge.Target{Kind: kind, ID: n}
}

// span is text in a code span, its backticks taken out.
func span(s string) string { return "`" + strings.ReplaceAll(wording.OneLine(s), "`", "'") + "`" }

// inert is the agent's text as the comment shows it: one line, its
// mentions and HTML defused.
func inert(s string) string {
	s = strings.ReplaceAll(wording.OneLine(s), "@", "@\u200b")
	return strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(s)
}

// sentence is a text ending as a sentence does.
func sentence(s string) string {
	if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "…") {
		return s
	}
	return s + "."
}
