package reviewer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
)

// A verifier that cannot be prepared (here the diff: no such commits)
// leaves the review as it was, and says it gave no answer (#2308).
func TestVerifierNotPreparedGivesNoAnswer(t *testing.T) {
	runDir := t.TempDir()
	if err := errors.Join(os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
		os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{Base: "nope", From: "nope", Head: "nope"}),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{})); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_AI", "fake:x")
	v := Review{Status: "block", Summary: "1 finding"}
	askVerifier(runDir, t.TempDir(), &v)
	if v.Status != "block" || !strings.HasPrefix(v.Summary, "1 finding; the reader gave no answer: ") || v.Verifier == nil || v.Verifier.NoAnswer == "" {
		t.Errorf("review = %+v, want it as it was, and the verifier's no answer said", v)
	}
	if exists(filepath.Join(runDir, "out", "shadow", "in", "task.md")) {
		t.Error("a task was left for the engine to ask")
	}
}

// The verifier's answer, once asked: each point kept or dropped with its
// reason, what it added, one summary line; an answer out of its format,
// one saying it will not verify, or no note, is a refusal; a call that
// failed gives no answer (#2308). What it adds blocks (#2392); none, the
// review stands as it was.
func TestVerifierAnswerRecorded(t *testing.T) {
	cases := []struct{ why, answer, said, record, status string }{
		{"answered", "- note: |\n    KEEP C1 — divides by zero\n    DROP C2 — not this change's\n    DROP C9 — never shown\n    BLOCK a/b.go:3 — no test\n",
			"the reader: 1 blocking, 0 warnings; of a first review, 1 kept, 2 dropped", `"kept":["C1 — divides by zero"],"dropped":["C2 — not this change's","C9 — never shown"],"added":["a/b.go:3 — no test"]`, "block"},
		{"answered", "- note: no blocking defect\n", "the reader: 0 blocking, 0 warnings", `"shown":["C1`, "pass"},
		{"answered", "- note: \"**No blocking defect.**\"\n", "the reader: 0 blocking, 0 warnings", `"shown":["C1`, "pass"},
		{"answered", "- note: NO BLOCKING DEFECT\n", "the reader: 0 blocking, 0 warnings", `"shown":["C1`, "pass"},
		{"answered", "- note: I will not verify this change.\n", "the reader gave no answer: refused, in none of its forms: I will not verify this change.", `"no-answer":"refused, in none of its forms: I will not verify this change."`, verdict.BlockedExternal},
		{"answered", "- finding: {title: x}\n", "the reader gave no answer: refused, in none of its forms: map[", `"shown":["C1`, verdict.BlockedExternal},
		{"answered", "I will not answer this.\n", "the reader gave no answer: refused, in none of its forms: ", `"no-answer":"refused, in none of its forms: `, verdict.BlockedExternal},
		{"the agent did not answer within 10m0s", "", "the reader gave no answer: the agent did not answer within 10m0s", `"no-answer":"the agent did not answer within 10m0s"`, verdict.BlockedExternal},
	}
	for _, c := range cases {
		runDir := t.TempDir()
		dir := filepath.Join(runDir, "out", "shadow")
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
			os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
			writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{}),
			writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{}),
			writeJSON(filepath.Join(runDir, "out", "review.json"), Review{Status: "pass", Summary: "0 findings", Verifier: &Verified{Shown: []string{"C1 correctness, at a.go:1: x", "C2 tests, at a.go:2: y"}}})); err != nil {
			t.Fatal(err)
		}
		if c.answer != "" {
			if err := os.WriteFile(filepath.Join(dir, "out", "intentions.yaml"), []byte(c.answer), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want := 0
		switch c.status {
		case "block":
			want = exitBlock
		case verdict.BlockedExternal: // no answer: the change is not reviewed
			want = exitExternal
		}
		if code := verifiedApplied(runDir, t.TempDir(), c.why); code != want {
			t.Fatalf("%q: exit %d, want %d", c.answer, code, want)
		}
		var v Review
		if err := readJSON(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
			t.Fatal(err)
		}
		record, _ := json.Marshal(v.Verifier)
		if !strings.HasPrefix(v.Summary, "0 findings; ") || !strings.Contains(v.Summary, "; "+c.said) || !strings.Contains(string(record), c.record) || v.Status != c.status {
			t.Errorf("%q: recorded %s, review %+v", c.answer, record, v)
		}
	}
}

// A finding the verifier drops warns, its reason beside it, out of the
// record's blocks; one it keeps is left as it was; a point it adds
// blocks, an Important at its place, with its reason (#2392).
func TestVerifierApplied(t *testing.T) {
	f := Finding{Lens: "correctness", Severity: "important", Title: "divides by zero", Why: "one value", Where: "a.go:3", Verified: "verified, independence: model"}
	g := Finding{Lens: "tests", Severity: "important", Title: "no test", Why: "none", Where: "a.go:9", Verified: "verified, independence: model"}
	for _, c := range []struct{ answer, status, level, says string }{
		{"DROP C1 — the issue asks it", "block", "warn", "dropped by the verifier, a warning only: the issue asks it"},
		{"KEEP C1 — it does", "block", "", ""},
		{"DROP C1 — asked\n    DROP C2 — not this change's", "pass", "warn", "dropped by the verifier"},
		{"DROP C1 — asked\n    DROP C2 — no\n    BLOCK b.go:1 — b breaks", "block", "warn", "dropped by the verifier"},
	} {
		runDir := t.TempDir()
		dir := filepath.Join(runDir, "out", "shadow")
		v := Review{Change: []Finding{f, g}, Record: Record{Blocks: []Block{{Lens: f.Lens, Where: f.Where}, {Lens: g.Lens, Where: g.Where}}}, Verifier: &Verified{}}
		for _, x := range v.Change {
			v.Findings = append(v.Findings, verdict.Finding{Rule: x.Lens, Where: x.Where, Message: message(x)})
		}
		v.Status, v.Summary = status(v.Findings), "2 findings on the change; the author fixes what blocks"
		data, _ := json.Marshal(map[string]any{"verifier": "shadow", "ai-findings": "block"})
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
			os.WriteFile(filepath.Join(runDir, "in", "settings.json"), data, 0o644),
			writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{}),
			writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{Related: []Finding{f, g}}),
			writeJSON(filepath.Join(runDir, "out", "review.json"), v),
			os.WriteFile(filepath.Join(dir, "out", "intentions.yaml"), []byte("- note: |\n    "+c.answer+"\n"), 0o644)); err != nil {
			t.Fatal(err)
		}
		verifiedApplied(runDir, t.TempDir(), "answered")
		s, err := settings(runDir)
		if err != nil {
			t.Fatal(err)
		}
		var got Review
		if err := readJSON(filepath.Join(runDir, "out", "review.json"), &got); err != nil {
			t.Fatal(err)
		}
		if got.Status != c.status || len(got.Findings) < 2 || got.Findings[0].Level != c.level || !strings.Contains(got.Findings[0].Message, c.says) ||
			!strings.HasPrefix(got.Findings[0].Message, "Important: divides by zero") {
			t.Errorf("%q: review %+v", c.answer, got)
		}
		if blocks := slices.ContainsFunc(got.Record.Blocks, func(b Block) bool { return b.Lens == f.Lens }); blocks != (c.level == "") || s.blocking(got.Change[0]) != (c.level == "") {
			t.Errorf("%q: record's blocks %+v, change %+v", c.answer, got.Record.Blocks, got.Change[0])
		}
		if c.status == "pass" && strings.Contains(got.Summary, "the author fixes what blocks") {
			t.Errorf("%q: summary %q still asks a fix", c.answer, got.Summary)
		}
		if added := strings.Contains(c.answer, "BLOCK"); added != slices.ContainsFunc(got.Findings, func(x verdict.Finding) bool {
			return x.Rule == "verifier" && x.Where == "b.go:1" && x.Level == "" && strings.HasPrefix(x.Message, "Important: b breaks")
		}) {
			t.Errorf("%q: findings %+v", c.answer, got.Findings)
		}
	}
}

// A point the verifier adds is a block of the record: a later run, on new
// commits alone, carries it, and asks the verifier again; once it no
// longer adds it, it goes. (#2392)
func TestVerifierAddedPointKeptInRecord(t *testing.T) {
	answer := func(runDir, said string, v Review) Review {
		t.Helper()
		dir := filepath.Join(runDir, "out", "shadow")
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
			os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
			writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{Head: "abc1234"}),
			writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{}),
			writeJSON(filepath.Join(runDir, "out", "review.json"), v),
			os.WriteFile(filepath.Join(dir, "out", "intentions.yaml"), []byte("- note: |\n    "+said+"\n"), 0o644)); err != nil {
			t.Fatal(err)
		}
		verifiedApplied(runDir, t.TempDir(), "answered")
		var got Review
		if err := readJSON(filepath.Join(runDir, "out", "review.json"), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := answer(t.TempDir(), "BLOCK b.go:1 — b breaks", Review{Status: "pass", Summary: "0 findings", Verifier: &Verified{}})
	i := slices.IndexFunc(got.Record.Blocks, func(b Block) bool { return b.Lens == verifierLens })
	if got.Status != "block" || i < 0 || got.Record.Blocks[i].Where != "b.go:1" || got.Record.Blocks[i].Title != "Important: b breaks" {
		t.Fatalf("review %+v, record's blocks %+v: want the added point among them", got, got.Record.Blocks)
	}
	rec, err := parseRecord(got.Record.String())
	if err != nil || len(rec.Blocks) != 1 {
		t.Fatalf("record read back %+v, %v", rec, err)
	}
	// The next run, on new commits alone: it still blocks, and the verifier is asked again.
	st := state{Base: "nope", From: "nope2", Head: "nope3"}
	st.Standing = standing(t.TempDir(), Settings{}, st, rec.Blocks)
	later := review(st, nil, "only the rules ran")
	if later.Status != "block" || len(later.Record.Blocks) != 1 || len(later.Findings) != 1 || !strings.HasPrefix(later.Findings[0].Message, "Important: b breaks (found reviewing abc1234") {
		t.Errorf("later review %+v: want it to block on the added point", later)
	}
	runDir := t.TempDir()
	if err := errors.Join(os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
		os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), st),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{})); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_AI", "fake:x")
	asked := later
	if askVerifier(runDir, t.TempDir(), &asked); asked.Verifier == nil {
		t.Error("the verifier was not asked again while its point stands")
	}
	// A head reviewed already, no lens asked there: asked all the same
	// (#2736); its point found at the head, it has read it, and is not:
	// verifierReads leaves it nothing to read then.
	reviewed := func(at string) *Verified {
		st.From, st.Standing[0].At = st.Head, at
		err := errors.Join(os.Remove(filepath.Join(runDir, "in", "candidates.json")), writeJSON(filepath.Join(runDir, "in", "review-state.json"), st))
		if !verifierOwes(st.Standing, st.Head) {
			err = errors.Join(err, os.Remove(filepath.Join(runDir, "in", "review-state.json")))
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		asked := later
		askVerifier(runDir, t.TempDir(), &asked)
		return asked.Verifier
	}
	if reviewed("abc1234") == nil {
		t.Error("the verifier was not asked at a head it did not read, no lens asked there")
	}
	if reviewed(st.Head) != nil {
		t.Error("the verifier was asked again at the head its point was found at")
	}
	// Asked again, it no longer adds it: the block goes.
	later.Verifier = &Verified{}
	again := answer(t.TempDir(), "no blocking defect", later)
	if again.Status != "pass" || verifierOwes(again.Record.Blocks, "") || slices.ContainsFunc(again.Findings, func(f verdict.Finding) bool { return f.Rule == verifierLens }) {
		t.Errorf("review %+v: want the verifier's old block gone", again)
	}
}

// The summary's count of the findings of a review before follows the
// verifier's answer (#2736): written with Stood, it loses those of the
// verifier that went, and a lens's the reader replaced, no lens reading
// them again; a summary that does not hold that count fails the run,
// never left saying they stand.
func TestVerifierAnswerMovesTheStandingCount(t *testing.T) {
	apply := func(summary string, stood int) (Review, error) {
		runDir := t.TempDir()
		if err := errors.Join(os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
			os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
			writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{Head: "abc1234", Standing: []Block{{Lens: verifierLens, At: "0000000", Where: "a.go:1"}, {Lens: "correctness", Where: "b.go:2"}}})); err != nil {
			t.Fatal(err)
		}
		v := Review{Status: "block", Summary: summary, Stood: stood, Verifier: &Verified{},
			Findings: []verdict.Finding{{Rule: verifierLens, Where: "a.go:1", Message: "Important: a breaks (found reviewing 0000000"}, {Rule: "correctness", Where: "b.go:2", Message: "Important: b breaks"}}}
		// The record: the verifier's block, and a lens's standing from a
		// review before one reader replaced the lenses.
		v.Record.Blocks = []Block{{Lens: verifierLens, At: "0000000", Where: "a.go:1"}, {Lens: "correctness", Where: "b.go:2"}}
		err := applyVerifier(runDir, t.TempDir(), &v)
		return v, err
	}
	v, err := apply("1 findings on the change"+still(2)+"; tokens: 1 in", 2)
	if want := "1 findings on the change; tokens: 1 in"; err != nil || v.Summary != want || v.Stood != 0 || len(v.Record.Blocks) != 0 || len(v.Findings) != 0 {
		t.Errorf("summary %q, stood %d, blocks %+v, %v: want %q", v.Summary, v.Stood, v.Record.Blocks, err, want)
	}
	if _, err = apply("only the rules ran"+still(1), 1); err == nil {
		t.Error("a summary counting fewer than the blocks that went: want an error")
	}
	if v, err = apply("only the rules ran"+still(2), 2); err != nil || v.Summary != "only the rules ran" || v.Stood != 0 {
		t.Errorf("summary %q, stood %d, %v: want the count gone", v.Summary, v.Stood, err)
	}
	if _, err = apply("a summary without its count", 2); err == nil {
		t.Error("a summary not holding the count it was written with: want an error")
	}
	if _, err = apply("no finding stood", 0); err == nil {
		t.Error("a verifier block gone that the summary never counted: want an error")
	}
}

// The answer of #2498 in the measure (#2582): prose holding backticks and a
// colon, then its note: the note is read, the prose left out.
func TestVerifierAnswerOfTheMeasureAfterProse(t *testing.T) {
	raw := "The first review raised nothing. I checked the change in the repository and found one thing that holds the merge: the measure the issue asks for was never run.\n\n" +
		"The red test the run reports, `routing/ready-overlap-gone-wait-said`, does not involve the tester and expects no agent call. The change does not cause it, so I am not holding on it.\n\n" +
		"- note: |\n    BLOCK #2326 — The issue's Verification asks for this before the line runs the reader: …\n"
	v := afterProseAnswer(t, raw, "agent answered without valid proposals: expected a YAML list of proposals (yaml: line 3: could not find expected ':')")
	record, _ := json.Marshal(v.Verifier)
	if !strings.Contains(v.Summary, "the reader: 1 blocking, 0 warnings") || !strings.Contains(string(record), "#2326") || strings.Contains(string(record), "first review raised") || v.Status != "block" {
		t.Errorf("recorded %s, review %+v", record, v)
	}
	// The answer of the try on #2726 (#2736), and its variants: a BLOCK
	// naming nothing adds no point.
	for _, none := range []string{"BLOCK — none. The first review raised nothing.", "BLOCK none", "BLOCK None.", "BLOCK: none", "BLOCK - nothing", "BLOCK — no.", "BLOCK nothing — the change holds", "**BLOCK** — none", "BLOCK —"} {
		if v = afterProseAnswer(t, "- note: |\n    "+none+"\n    no blocking defect\n", "agent answered without valid proposals: prose"); !strings.Contains(v.Summary, "the reader: 0 blocking, 0 warnings") || v.Status != "pass" {
			t.Errorf("%q: review %+v", none, v)
		}
	}
	// One naming a place, or only a reason, still adds its point.
	for _, point := range []string{"BLOCK calc/calc.go:11 — none of the tests calls it", "BLOCK #12 — nothing guards it", "BLOCK — no test calls Average", "BLOCK no_test.go:3 — it is skipped"} {
		if v = afterProseAnswer(t, "- note: |\n    "+point+"\n", "agent answered without valid proposals: prose"); !strings.Contains(v.Summary, "the reader: 1 blocking, 0 warnings") || v.Status != "block" {
			t.Errorf("%q: review %+v", point, v)
		}
	}
	// Prose after the note, or a tag, is left out too (#2793): the note is
	// read, its points taken.
	for _, after := range []string{"\nI'm holding the merge on the block: it is enough on its own.\n", "</br>\n", "<br>\n\n**Verdict: hold the merge.** The rest is fine.\n"} {
		if v = afterProseAnswer(t, raw+"    WARN a.go:3 — the comment is stale\n"+after, "agent answered without valid proposals: expected a YAML list of proposals (yaml: line 8: could not find expected ':')"); !strings.Contains(v.Summary, "the reader: 1 blocking, 1 warning") || strings.Contains(v.Summary, "1 warnings") || v.Status != "block" {
			t.Errorf("prose after the note %q: review %+v", after, v)
		}
	}
	// A call that failed otherwise is no answer, whatever its words.
	if v = afterProseAnswer(t, raw, "agent unavailable: timed out"); !strings.Contains(v.Summary, "the reader gave no answer: agent unavailable") || v.Status != verdict.BlockedExternal {
		t.Errorf("review %+v", v)
	}
}

// afterProseAnswer hands verified a raw answer, as the engine leaves it in
// out/shadow/out/agent-answer.txt when its text did not read as a list of
// proposals, on a review that blocks on nothing, and returns the review.
func afterProseAnswer(t *testing.T, raw, why string) Review {
	t.Helper()
	runDir := t.TempDir()
	dir := filepath.Join(runDir, "out", "shadow")
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
		os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{}),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{}),
		writeJSON(filepath.Join(runDir, "out", "review.json"), Review{Status: "pass", Summary: "0 findings", Verifier: &Verified{}}),
		os.WriteFile(filepath.Join(dir, "out", "agent-answer.txt"), []byte(raw), 0o644)); err != nil {
		t.Fatal(err)
	}
	verifiedApplied(runDir, t.TempDir(), why)
	var v Review
	if err := readJSON(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// A change past diff-lines-max names each file not shown whole: the one
// the cut falls in first, then those after it; a cut between two files
// names only those after it; one file cut names it alone.
func TestCutChangeNamesWhatIsNotShownWhole(t *testing.T) {
	file := func(name string, n int) string {
		s := "diff --git a/" + name + " b/" + name + "\n"
		for i := 0; i < n; i++ {
			s += "+x\n"
		}
		return s
	}
	three := file("a.go", 4) + file("b.go", 4) + file("c.go", 4)
	for _, c := range []struct {
		diff string
		max  int
		want []string
	}{
		{three, 7, []string{"b.go (cut midway)", "c.go"}},
		{three, 5, []string{"b.go", "c.go"}},
		{file("only.go", 9), 4, []string{"only.go (cut midway)"}},
		{three, 100, nil},
		{three, 15, nil}, // exactly diff-lines-max: not cut
		{"diff --git \"a/caf\\303\\251.go\" \"b/caf\\303\\251.go\"\n+x\n+x\n+x\n", 2, []string{"café.go (cut midway)"}},
	} {
		shown, all, left, _ := cutChange(c.diff, c.max, 0)
		if !slices.Equal(left, c.want) || (c.want == nil) != (all == 0) || c.want != nil && !strings.Contains(shown, "not shown whole") {
			t.Errorf("max %d: left %q, all %d; want %q", c.max, left, all, c.want)
		}
	}
}

// A reader's lines
// Given a hold written in a form not read, beside a warning that reads,
// When the reviewer reads the answer,
// Then the hold is never lost: the line is unread, a heading read with
// the line under it; a sentence holding "no blocking defect" is no clean
// answer, the phrase in backticks, plural or closed by a period is one; a
// reason running on the next line is kept whole.
func TestReaderLinesNeverDropAHold(t *testing.T) {
	warn := "WARN b.go:7 — a stale comment\n"
	for _, said := range []string{"BLOCK: a.go:3 — x", "**BLOCK** a.go:3 — x", "`BLOCK a.go:3` — x", "Block a.go:3 — x",
		"**BLOCK**\n- a.go:3 — x", "BLOCK:\n\na.go:3 — x", "BLOCK\n* a.go:3 — x", "## BLOCK\n1. a.go:3 — x", "**BLOCK**", "Blocking:\n- a.go:3 — x",
		"BLOCKING a.go:3 — x", "BLOCKER: a.go:3 — x", "BLOCKER — the count is off", "❌ BLOCK a.go — x", "BLOCK:a.go:3 — none of the callers check it",
		"**BLOCK**\nthe count is off", "**BLOCK**\n- Nothing guards the divisor at a.go:3", "**BLOCK**\nNone of the callers check a.go:3",
		"**BLOCK**\n---\n- a.go:3 — x", "**BLOCK**\n```\na.go:3 — x\n```", "**BLOCK**\n-\n  a.go:3 — x", "**Blocking**\n- a.go:3 — x",
		"## Blocking issues\n- a.go:3 — x", "### Blockers\n- a.go:3 — x", "Blocking defects:\n- a.go:3 — x", "[BLOCK] calc.go — x", "(BLOCK) calc.go — x"} {
		var vf Verified
		if _, unread := readLines(warn+said+"\n", &vf); len(unread) != 1 || len(vf.Added) != 0 || len(vf.Warned) != 1 {
			t.Errorf("%q: unread %q, added %q, warned %q", said, unread, vf.Added, vf.Warned)
		}
	}
	for _, said := range []string{"* BLOCK a.go:3 — x", "+ BLOCK a.go:3 — x", "1. BLOCK a.go:3 — x", "2) BLOCK a.go:3 — x", "## BLOCK\nBLOCK a.go:3 — x"} {
		var vf Verified
		if _, unread := readLines(warn+said+"\n", &vf); len(unread) != 0 || len(vf.Added) != 1 || vf.Added[0] != "a.go:3 — x" {
			t.Errorf("%q: unread %q, added %q", said, unread, vf.Added)
		}
	}
	for _, none := range []string{"**BLOCK** — none", "**BLOCK**\n- none", "BLOCK:\n\nNone.", "Blocking: none", "**BLOCK**", "**BLOCK**\n---\nNothing.", "## Blocking issues\nNone", "Blocking defects: none"} {
		var vf Verified
		if _, unread := readLines(none+"\nno blocking defect\n", &vf); len(unread) != 0 || len(vf.Added) != 0 {
			t.Errorf("%q, naming nothing: unread %q, added %q", none, unread, vf.Added)
		}
	}
	for _, prose := range []string{"The BLOCK above is wrong, read it as a warning.", "Block quotes are fine here.", "Blocking calls are fine here.", "This BLOCKS nothing."} {
		var vf Verified
		if _, unread := readLines(warn+prose+"\n", &vf); len(unread) != 0 || len(vf.Warned) != 1 {
			t.Errorf("%q, prose: unread %q, warned %q", prose, unread, vf.Warned)
		}
	}
	for said, want := range map[string]bool{"no blocking defect": true, "**No blocking defect.**": true, "`no blocking defect`": true, "No blocking defects.": true,
		"- no blocking defect": true, "No blocking defects found.": true, "\"no blocking defect\"": true, "“No blocking defects.”": true, "I cannot say there is no blocking defect.": false, "no blocking defect yet": false} {
		if clean, _ := readLines(said+"\n", &Verified{}); clean != want {
			t.Errorf("%q: clean %v, want %v", said, clean, want)
		}
	}
	for _, said := range []string{"* WARN a.go:3 — x", "+ WARN a.go:3 — x", "1. WARN a.go:3 — x"} {
		var vf Verified
		if clean, unread := readLines(said+"\nno blocking defect\n", &vf); !clean || len(unread) != 0 || len(vf.Warned) != 1 {
			t.Errorf("%q: clean %v, unread %q, warned %q", said, clean, unread, vf.Warned)
		}
	}
	var vf Verified
	if _, unread := readLines("- BLOCK a.go:3 — the count is off\n  by one past the end\n\nno blocking defect\n", &vf); len(unread) != 0 || len(vf.Added) != 1 || vf.Added[0] != "a.go:3 — the count is off by one past the end" {
		t.Errorf("a wrapped reason: added %q, unread %q", vf.Added, unread)
	}
}
