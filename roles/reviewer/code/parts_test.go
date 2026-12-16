package reviewer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/jsonfile"
	"github.com/JN0V/workline/internal/base/verdict"
)

// diffOf is a diff of files, each a hunk a list of changed lines, a line
// of context between them.
func diffOf(files map[string][][]string) string {
	var names []string
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "diff --git a/%s b/%s\nindex 1..2 100644\n--- a/%s\n+++ b/%s\n", n, n, n, n)
		at := 1
		for _, h := range files[n] {
			o, n := hunkSpan(append([]string{" ctx"}, h...))
			fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@ func f()\n ctx\n", at, o, at, n)
			for _, l := range h {
				b.WriteString(l + "\n")
			}
			at += 10
		}
	}
	return b.String()
}

// changedOf are the changed lines of a diff, in its hunks, in order.
func changedOf(diff string) []string {
	var out []string
	inHunk := false
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			inHunk = false
		case strings.HasPrefix(l, "@@"):
			inHunk = true
		case inHunk && (strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-")):
			out = append(out, l)
		}
	}
	return out
}

// Reading in parts
// Given a change of small files, a file of many hunks and a file of one
// hunk each larger than a part,
// When it is packed into parts of a given room,
// Then every changed line is in exactly one part, in order; a part stays
// within the room; a file is cut between its hunks, and a hunk between
// its lines, each piece under its file's header and a hunk header whose
// counts are its own.
func TestPackReadsEveryChangedLine(t *testing.T) {
	lines := func(prefix string, n int) []string {
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf("%s line %03d of the change, long enough to weigh", prefix, i))
		}
		return out
	}
	var hunks [][]string
	for i := range 12 {
		hunks = append(hunks, lines(fmt.Sprintf("+h%02d", i), 8))
	}
	diff := diffOf(map[string][][]string{
		"a.go":    {lines("+a", 3)},
		"b.go":    {lines("-b", 2), lines("+b", 2)},
		"many.go": hunks,
		"one.go":  {lines("+one", 80)},
	})
	const room = 1500
	parts := pack(fileDiffs(diff), room)
	if len(parts) < 4 {
		t.Fatalf("%d parts, want the change cut in several", len(parts))
	}
	var read strings.Builder
	for i, p := range parts {
		size := 0
		for _, u := range p {
			size += len(u.text)
			if !strings.HasPrefix(u.text, "diff --git a/"+u.path+" ") {
				t.Errorf("part %d: a piece of %s without its file's header: %.60q", i+1, u.path, u.text)
			}
			for _, h := range strings.Split(u.text, "\n") {
				if m := hunkHead.FindStringSubmatch(h); m != nil {
					body := strings.SplitAfter(strings.SplitN(u.text[strings.Index(u.text, h)+len(h)+1:], "\n@@", 2)[0], "\n")
					o, n := hunkSpan(slices.DeleteFunc(body, func(l string) bool { return l == "" }))
					if m[2] != fmt.Sprint(o) || m[4] != fmt.Sprint(n) {
						t.Errorf("part %d: %q counts -%s +%s, its lines -%d +%d", i+1, h, m[2], m[4], o, n)
					}
				}
			}
			read.WriteString(u.text)
		}
		if size > room {
			t.Errorf("part %d holds %d characters, past %d", i+1, size, room)
		}
	}
	if got, want := changedOf(read.String()), changedOf(diff); !slices.Equal(got, want) {
		t.Errorf("the parts hold %d changed lines, the change %d: every line once, in order", len(got), len(want))
	}
	if one := pack(fileDiffs(diff), 0); len(one) != 1 || len(one[0]) != 4 {
		t.Errorf("no room known: %d parts, want one holding the 4 files", len(one))
	}
}

// The count
// Given a diff of 3 files, its headers and 3 lines of context a hunk,
// When its size is counted,
// Then only the lines it adds and removes count, a line removed that
// reads `--` or added that reads `++` among them.
func TestChangedLinesCountsNoContextNorHeader(t *testing.T) {
	diff := "diff --git a/x.go b/x.go\nindex 1..2 100644\n--- a/x.go\n+++ b/x.go\n@@ -1,7 +1,7 @@\n ctx\n ctx\n ctx\n--- a comment\n+++ a comment\n ctx\n ctx\n ctx\n" +
		"diff --git a/y.go b/y.go\nnew file mode 100644\n--- /dev/null\n+++ b/y.go\n@@ -0,0 +1,2 @@\n+one\n+two\n"
	if n := changedLines(diff); n != 4 {
		t.Errorf("changedLines = %d, want 4", n)
	}
}

// A size is a question
// Given a change past size-indicator-lines in changed lines,
// When the reviewer says its size,
// Then it asks whether it could be split, says it is read whole, and the
// remark holds nothing; at or under it, or at 0, nothing is said.
func TestSizeSaidAsksNeverHolds(t *testing.T) {
	var h []string
	for i := range 30 {
		h = append(h, fmt.Sprintf("+l%d", i))
	}
	diff := diffOf(map[string][][]string{"a.go": {h}})
	f := sizeSaid(diff, Settings{SizeIndicator: 29})
	if len(f) != 1 || f[0].Rule != "change-size" || f[0].Blocks() || f[0].Level != "info" ||
		!strings.Contains(f[0].Message, "30 lines changed") || !strings.Contains(f[0].Message, "could this change be split") || !strings.Contains(f[0].Message, "read whole") {
		t.Errorf("sizeSaid = %+v", f)
	}
	for _, at := range []int{30, 31, 0} {
		if f := sizeSaid(diff, Settings{SizeIndicator: at}); f != nil {
			t.Errorf("at %d: %+v, want nothing said", at, f)
		}
	}
}

// partsRun is a run folder whose reader was asked in parts: each part's
// answer as the engine leaves it (answer.yaml), or why it got none
// (unanswered).
func partsRun(t *testing.T, answers map[string]string) (string, []readerPart) {
	t.Helper()
	runDir := t.TempDir()
	var parts []readerPart
	var names []string
	for n := range answers {
		names = append(names, n)
	}
	slices.Sort(names)
	for i, n := range names {
		dir := filepath.Join(runDir, "in", "parts", n)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		file, text := "answer.yaml", answers[n]
		if why, ok := strings.CutPrefix(text, "unanswered: "); ok {
			file, text = "unanswered", why
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, readerPart{Name: n, Files: []string{fmt.Sprintf("f%d.go", i+1)}, Changed: 10 * (i + 1)})
	}
	if err := errors.Join(os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{}),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{}),
		writeJSON(filepath.Join(runDir, "in", readerPartsFile), parts)); err != nil {
		t.Fatal(err)
	}
	return runDir, parts
}

// readInPartsReview is the review once post read the parts' answers and
// applied them, as Post does.
func readInPartsReview(t *testing.T, runDir string, parts []readerPart) Review {
	t.Helper()
	v := Review{Status: "pass", Summary: "0 findings", Complete: true, Record: Record{Reviewed: []string{"abc"}}}
	why, err := partsRead(runDir, t.TempDir(), parts, &v)
	if err == nil {
		err = writeJSON(filepath.Join(runDir, "out", "review.json"), v)
	}
	if err != nil {
		t.Fatal(err)
	}
	verifiedApplied(runDir, t.TempDir(), why)
	if err := jsonfile.Read(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// A change read in parts
// Given a reader asked in three parts,
// When every part answers, one with a hold, Then the holds of every part
// are the review's, the summary says it was read in three parts, and no
// review-not-whole is said;
// When one part got no answer, or one that does not read, Then the rest
// is applied, and review-not-whole names that part's files and why, the
// commits not recorded as read;
// When no part answered, Then the change is not reviewed, as when the one
// reader gives no answer.
func TestPartsReadAsOneReader(t *testing.T) {
	clean := "- note: |\n    no blocking defect\n"
	hold := "- note: |\n    BLOCK f2.go:3 — the count is off by one\n"
	runDir, parts := partsRun(t, map[string]string{"reader-1": clean, "reader-2": hold, "reader-3": clean})
	calls := ""
	for _, p := range parts {
		calls += `{"task":"part","for":"` + p.Name + `","model":"m","tokens-in":100,"tokens-out":10}` + "\n"
	}
	if err := errors.Join(os.MkdirAll(filepath.Join(runDir, "out"), 0o755), os.WriteFile(filepath.Join(runDir, "out", "calls.jsonl"), []byte(calls), 0o644)); err != nil {
		t.Fatal(err)
	}
	v := readInPartsReview(t, runDir, parts)
	if len(v.Calls) != 3 || v.Calls[1].For != "reader-2" || v.Calls[1].Lenses != verifierLens || !strings.Contains(v.Summary, "tokens: 300 in, 30 out (3 calls)") {
		t.Errorf("the parts' calls: %+v, summary %q", v.Calls, v.Summary)
	}
	if v.Status != verdict.Block || !strings.Contains(v.Summary, "the reader, in 3 parts: 1 blocking, 0 warnings") || !v.Complete ||
		slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == "review-not-whole" }) {
		t.Errorf("every part answered: %+v", v)
	}

	for unread, why := range map[string]string{
		"unanswered: unavailable: the provider is overloaded\n": "unavailable: the provider is overloaded",
		"- note: |\n    looks fine to me\n":                     "refused, in none of its forms",
		"- note: |\n    **BLOCK**\n    the count is off\n":      "a BLOCK line that does not read",
	} {
		runDir, parts := partsRun(t, map[string]string{"reader-1": clean, "reader-2": unread, "reader-3": hold})
		v := readInPartsReview(t, runDir, parts)
		i := slices.IndexFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == "review-not-whole" })
		if i < 0 || v.Complete || len(v.Record.Reviewed) != 0 || v.Status != verdict.Block ||
			!strings.Contains(v.Findings[i].Message, "part 2 of 3 of the change, 20 changed lines in f2.go, was read by no agent: "+why) {
			t.Errorf("part 2 %q: %+v", why, v)
		}
	}

	runDir, parts = partsRun(t, map[string]string{"reader-1": "unanswered: spent: x\n", "reader-2": "unanswered: spent: x\n"})
	if v := readInPartsReview(t, runDir, parts); v.Status != verdict.BlockedExternal || v.Complete ||
		!strings.Contains(v.Summary, "the reader gave no answer: no part of the change got an answer that reads (part 1: spent: x)") {
		t.Errorf("no part answered: %+v", v)
	}
}

// A hold standing in a part no agent read
// Given a hold the reader raised on f2.go at a head before, and the change
// read in two parts, the first answering that nothing blocks, the second,
// holding f2.go, with no answer,
// When post applies the parts' answers,
// Then the hold stands: in the findings, in the record kept for the next
// run, and in the summary's count of a review before; the review is not
// whole, and blocks on it.
func TestHoldStandsInAPartUnread(t *testing.T) {
	runDir, parts := partsRun(t, map[string]string{"reader-1": "- note: |\n    no blocking defect\n", "reader-2": "unanswered: unavailable: the provider is overloaded\n"})
	hold := Block{Lens: verifierLens, At: "0000000", Where: "f2.go:3", Title: "Important: the count is off by one"}
	if err := writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{Head: "abc1234", Standing: []Block{hold}}); err != nil {
		t.Fatal(err)
	}
	v := Review{Status: verdict.Block, Summary: "0 findings on the change" + still(1), Stood: 1, Complete: true,
		Findings: []verdict.Finding{{Rule: verifierLens, Where: "f2.go:3", Message: "Important: the count is off by one (found reviewing 0000000)"}},
		Record:   Record{Reviewed: []string{"abc"}, Blocks: []Block{hold}}}
	why, err := partsRead(runDir, t.TempDir(), parts, &v)
	if err == nil {
		err = writeJSON(filepath.Join(runDir, "out", "review.json"), v)
	}
	if err != nil {
		t.Fatal(err)
	}
	verifiedApplied(runDir, t.TempDir(), why)
	v = Review{}
	if err := jsonfile.Read(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
		t.Fatal(err)
	}
	if v.Status != verdict.Block || v.Complete || !strings.Contains(v.Summary, still(1)) || v.Stood != 1 {
		t.Errorf("status %s, complete %v, stood %d, summary %q: want the hold standing, the review not whole", v.Status, v.Complete, v.Stood, v.Summary)
	}
	if !slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == verifierLens && f.Where == "f2.go:3" }) ||
		!slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == "review-not-whole" }) {
		t.Errorf("findings %+v: want the hold on f2.go:3 and review-not-whole", v.Findings)
	}
	if !slices.ContainsFunc(v.Record.Blocks, func(b Block) bool { return b.Lens == verifierLens && b.Where == "f2.go:3" && b.At == "0000000" }) {
		t.Errorf("record %+v: want the hold kept for the next run", v.Record.Blocks)
	}

	// The part holding f2.go read, the hold not raised again: it goes.
	runDir, parts = partsRun(t, map[string]string{"reader-1": "unanswered: unavailable: the provider is overloaded\n", "reader-2": "- note: |\n    no blocking defect\n"})
	if err := writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{Head: "abc1234", Standing: []Block{hold}}); err != nil {
		t.Fatal(err)
	}
	v = Review{Status: verdict.Block, Summary: "0 findings on the change" + still(1), Stood: 1, Complete: true,
		Findings: []verdict.Finding{{Rule: verifierLens, Where: "f2.go:3", Message: "Important: the count is off by one"}},
		Record:   Record{Blocks: []Block{hold}}}
	if why, err = partsRead(runDir, t.TempDir(), parts, &v); err == nil {
		err = writeJSON(filepath.Join(runDir, "out", "review.json"), v)
	}
	if err != nil {
		t.Fatal(err)
	}
	verifiedApplied(runDir, t.TempDir(), why)
	v = Review{}
	if err := jsonfile.Read(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
		t.Fatal(err)
	}
	if v.Status != verdict.Pass || v.Stood != 0 || len(v.Record.Blocks) != 0 || slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == verifierLens }) {
		t.Errorf("f2.go read again: status %s, stood %d, record %+v, findings %+v: want the hold gone", v.Status, v.Stood, v.Record.Blocks, v.Findings)
	}
}
