package reviewer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/checks/commitmsg"
	"go.yaml.in/yaml/v3"
)

func TestComment(t *testing.T) {
	for _, c := range []struct {
		file, line, text string
		ok               bool
	}{
		{"a.go", "\t// The bug was here.", "The bug was here.", true},
		{"a.go", "x := 1 // used to be 2", "used to be 2", true},
		{"a.go", `s := "a // b"`, "", false},
		{"a.py", "# previously None", "previously None", true},
		{"a.go", "x := 1", "", false},
		{"a.sql", "-- old", "old", true},
		{"Makefile", "# a target", "a target", true},
	} {
		text, ok, _ := comment(c.file, c.line)
		if ok != c.ok || text != c.text {
			t.Errorf("comment(%q, %q) = %q, %v; want %q, %v", c.file, c.line, text, ok, c.text, c.ok)
		}
	}
}

// A code internal to the project in a comment added warns by default
// (internal-code: warn) and holds the review only when the project sets
// block; nothing else a comment says is a rule's.
func TestInternalCodeAtTheSettingsLevel(t *testing.T) {
	c := Change{Added: map[string][]Line{"a.go": {
		{"a.go", 7, "// Args splits the range (PROJ-12). Fields used"},
		{"a.go", 8, "// to drop the empty words."},
		{"a.go", 9, "func Args() {}"},
	}}}
	for _, level := range []string{"warn", "block"} {
		found, err := mechanical(c, Settings{InternalCode: level}, commitmsg.Settings{InternalCodes: []string{`\b[A-Z]{1,4}-[0-9]+\b`}})
		if err != nil || len(found) != 1 || found[0].Rule != "internal-code" || found[0].Level != level || found[0].Where != "a.go:7" {
			t.Errorf("internal-code: %s: %v %v", level, found, err)
		}
	}
}

func TestParseDiffInsideAHunk(t *testing.T) {
	diff := "diff --git a/q.sql b/q.sql\n--- a/q.sql\n+++ b/q.sql\n@@ -3,2 +3,2 @@\n--- an old comment\n-select 1;\n+++ a new one\n+select 2;\n" +
		"diff --git a/gone.go b/gone.go\ndeleted file mode 100644\n--- a/gone.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-package gone\n"
	c := parseDiff(diff)
	if got := c.Added["q.sql"]; len(got) != 2 || got[0] != (Line{"q.sql", 3, "++ a new one"}) || got[1].At != 4 {
		t.Errorf("added: %v", c.Added)
	}
	if got := c.Removed["q.sql"]; len(got) != 2 || got[0].Text != "-- an old comment" {
		t.Errorf("removed: %v", c.Removed)
	}
	if got := c.Removed["gone.go"]; len(got) != 1 || got[0].Text != "package gone" {
		t.Errorf("a deleted file's lines: %v", c.Removed)
	}
}

// A file moved is read as moved (#358): one moved and changed is one file,
// only its changed line added, and a quote of a line it removed, on its
// old path, is found on the new; one moved whole is said to be.
func TestChangeFindsRenames(t *testing.T) {
	repo := gitRepo(t, map[string]string{"calc/calc.go": sumGo, "calc/mean.go": calcGo})
	run, _ := gitSteps(t, repo)
	base := run("rev-parse", "HEAD")
	run("mv", "calc/calc.go", "calc/sum.go")
	run("mv", "calc/mean.go", "calc/avg.go")
	os.WriteFile(filepath.Join(repo, "calc/sum.go"), []byte(strings.Replace(sumGo, "values[1:]", "values", 1)), 0o644)
	run("commit", "-qam", "move")
	files, err := changedFiles(repo, base, "HEAD")
	want := []File{{Path: "calc/avg.go", Was: "calc/mean.go", Same: true}, {Path: "calc/sum.go", Was: "calc/calc.go"}}
	if err != nil || !slices.Equal(files, want) {
		t.Fatalf("files: %+v, %v; want %+v", files, err, want)
	}
	c, err := readChange(repo, base, "HEAD", files[1:])
	if err != nil || len(c.Added["calc/sum.go"]) != 1 || c.Added["calc/sum.go"][0].At != 6 || c.Moved["calc/calc.go"] != "calc/sum.go" {
		t.Fatalf("change: %+v, %v", c, err)
	}
	head := run("rev-parse", "HEAD")
	f, why := found(repo, state{Head: head, Change: c}, "correctness", false, map[string]any{"severity": "important", "title": "t",
		"cause": map[string]string{"path": "calc/calc.go", "quote": "for _, v := range values[1:] {"}}, "")
	if why != "" || !f.Related || f.Where != "calc/sum.go:6" {
		t.Errorf("a removed line quoted on the old path: %+v, %s", f, why)
	}
}

// A cause is found on the side of the change it lies on, said (#570); a
// block looked for again on its side alone: one found on the head's lines
// is not found on a removed line holding its quote too.
func TestFoundOnASide(t *testing.T) {
	repo := gitRepo(t, map[string]string{"calc/mean.go": calcGo})
	run, commit := gitSteps(t, repo)
	base := run("rev-parse", "HEAD")
	// Main's line rewritten, then rewritten again by a fix: the quote is
	// on the line added first, then on main's line, removed, alone.
	var st []state
	for _, text := range []string{"return sum(values) / len(values) + 1", "return sum(values) / max(len(values), 1)"} {
		head := commit("calc/mean.go", strings.Replace(calcGo, "return sum(values) / len(values)", text, 1))
		files, _ := changedFiles(repo, base, head)
		c, err := readChange(repo, base, head, files)
		if err != nil {
			t.Fatal(err)
		}
		st = append(st, state{Head: head, Base: base, Change: c})
	}
	at := func(st state, on string) (Finding, string) {
		return found(repo, st, "correctness", false, map[string]any{"severity": "important", "title": "t",
			"cause": map[string]string{"path": "calc/mean.go", "quote": "sum(values) / len(values)"}}, on)
	}
	if f, why := at(st[0], ""); why != "" || !f.Related || f.Side != onHead || f.Where != "calc/mean.go:5" {
		t.Errorf("on the line added: %+v, %s", f, why)
	}
	if f, why := at(st[1], ""); why != "" || !f.Related || f.Side != onRemoved {
		t.Errorf("a lens's, on main's line removed: %+v, %s", f, why)
	}
	if f, why := at(st[1], onHead); why == "" && f.Related {
		t.Errorf("a block found at the head, its quote on a removed line only: %+v", f)
	}
	if f, why := at(st[1], onRemoved); why != "" || !f.Related || f.Side != onRemoved {
		t.Errorf("a block found on a removed line, still removed: %+v, %s", f, why)
	}
}

// A removal — a hunk removing more lines than it adds — is placed in the
// new file, and the kept lines within three of it count as the change;
// those further do not, nor those beside a replacement or an addition.
func TestExposedBesideARemoval(t *testing.T) {
	diff := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -6,3 +5,0 @@\n-x\n-y\n-z\n@@ -20,3 +18 @@\n-a\n-b\n-c\n+new\n" +
		"@@ -40 +38 @@\n-old\n+new\n@@ -50,0 +48 @@\n+added\n"
	c := parseDiff(diff)
	if got := c.Removals["a.go"]; !slices.Equal(got, []Place{{6, 5}, {18, 18}}) {
		t.Errorf("removals: %v", got)
	}
	for n, want := range map[int]bool{2: false, 3: true, 8: true, 9: false, 14: false, 15: true, 21: true, 22: false, 37: false, 47: false} {
		if c.exposedAt("a.go", n) != want {
			t.Errorf("line %d exposed: %v, want %v", n, !want, want)
		}
	}
}

func TestLocate(t *testing.T) {
	lines := []string{"func A() {", "\treturn  x / y", "}", "func B() {", "\treturn x / y", "}", "", "if !ok {", "\treturn w", "}"}
	for _, c := range []struct {
		quote string
		want  []Place
	}{
		{"return x / y", []Place{{2, 2}, {5, 5}}},       // one line, spaces aside
		{"func B() {\n  return x / y", []Place{{4, 5}}}, // two lines
		{"if !ok { return w }", []Place{{8, 10}}},       // three lines quoted as one
		{"}\nfunc B", []Place{{3, 4}}},                  // across a line break
		{"return x / z", nil},
	} {
		if got := locate(lines, c.quote); !slices.Equal(got, c.want) {
			t.Errorf("%q: %v, want %v", c.quote, got, c.want)
		}
	}
}

func TestRecord(t *testing.T) {
	read := func(text string) Record {
		t.Helper()
		r, err := parseRecord(text)
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		return r
	}
	r := Record{}.add([]string{"aa", "bb"}, []string{"0a"}).add([]string{"bb", "cc"}, []string{"0a", "0c"})
	back := read("text before\n" + r.String() + "\nafter")
	if !slices.Equal(back.Reviewed, []string{"aa", "bb", "cc"}) || !slices.Equal(back.Patches, []string{"0a", "0c"}) || back.Runs != 2 {
		t.Errorf("record read back: %+v", back)
	}
	if empty := read("no record here"); len(empty.Reviewed) != 0 || empty.Runs != 0 {
		t.Errorf("no record: %+v", empty)
	}
	// A record an engine wrote before patch ids (#286) still reads.
	if old := read("<!-- workline:record reviewed=aa,bb runs=3 -->"); !slices.Equal(old.Reviewed, []string{"aa", "bb"}) || len(old.Patches) != 0 || old.Runs != 3 {
		t.Errorf("a record without patch ids: %+v", old)
	}
	// Every lens owed by a run on ready a rule held (#129) reads back; a run
	// added after it owes none.
	owed := Record{Reviewed: []string{"aa"}, Runs: 1, Owed: true}
	if back := read(owed.String()); !back.Owed || back.Runs != 1 || !slices.Equal(back.Reviewed, []string{"aa"}) {
		t.Errorf("an owed record read back: %+v from %s", back, owed)
	}
	if back := read(owed.add([]string{"bb"}, nil).String()); back.Owed {
		t.Errorf("a run added still owes every lens: %+v", back)
	}
	// The lenses that did not answer (#588) read back; a run recording
	// commits leaves none owing them.
	failed := Record{Runs: 1, Failed: []string{"edge-cases", "diff-alone"}}
	if back := read(failed.String()); !slices.Equal(back.Failed, failed.Failed) || back.Runs != 1 || back.ReadAll {
		t.Errorf("a record owed by failed lenses read back: %+v from %s", back, failed)
	}
	if back := read(failed.add([]string{"aa"}, nil).String()); back.Failed != nil {
		t.Errorf("a run added still owes failed lenses: %+v", back)
	}
	// Owing: those not asked still owe, those answering no longer do, the
	// new ones join.
	if got := failed.owing([]string{"edge-cases", "tests"}, []string{"tests"}); !slices.Equal(got, []string{"diff-alone", "tests"}) {
		t.Errorf("owing = %v, want diff-alone, tests", got)
	}
	// A record an engine of the lenses wrote, naming those that left
	// commits past commits-per-push (#591) after failed=, still reads; it
	// is written back without them.
	old := "<!-- workline:record reviewed= runs=2 read=all failed=tests left-by=claims,diff-alone -->"
	if back := read(old); !slices.Equal(back.Failed, []string{"tests"}) || !back.ReadAll || back.Runs != 2 {
		t.Errorf("a record naming the lenses that left commits read back: %+v from %s", back, old)
	} else if again := back.String(); strings.Contains(again, "left-by") {
		t.Errorf("written back, it still names lenses that left commits: %s", again)
	}
	// The findings that block (#326) read back whole, whatever they hold:
	// nothing in them ends the comment hiding them, a run added keeps them.
	blocked := Record{Reviewed: []string{"aa"}, Runs: 1, Blocks: []Block{{Lens: "correctness", At: "aa", Where: "a.go:3",
		Title: "Important: x -- y --> z", Cause: Quote{Path: "a.go", Quote: "if n --> 0 {\n\treturn `--`"}}}}
	text := blocked.add([]string{"bb"}, nil).String()
	_, hidden, _ := strings.Cut(text, "<!-- workline:blocks ")
	if strings.Count(text, "-->") != 2 || strings.Contains(strings.TrimSuffix(hidden, " -->"), "--") {
		t.Errorf("a finding's text could end the comment hiding it:\n%s", text)
	}
	if back := read("before\n" + text + "\nafter"); !slices.Equal(back.Blocks, blocked.Blocks) || back.Runs != 2 {
		t.Errorf("blocks read back: %+v from\n%s", back, text)
	}
	// A record an engine wrote before the blocks reads with none; blocks
	// that do not read are said, never read as none.
	if back := read(r.String()); back.Blocks != nil {
		t.Errorf("a record without blocks: %+v", back)
	}
	if _, err := parseRecord(r.String() + "\n<!-- workline:blocks [{\"lens\": -->"); err == nil {
		t.Error("blocks that do not read: no error")
	}
	// A record line that does not read, blocks without their record, and
	// a summary comment or a file holding no record are said (#302).
	for _, text := range []string{"<!-- workline:record reviewed=aa runs=one -->", "<!-- workline:blocks [] -->"} {
		if _, err := parseRecord(text); err == nil {
			t.Errorf("%s: no error", text)
		}
	}
	if _, err := readRecord("Reviewed.\n\n<!-- workline:sticky=reviewer/summary -->"); err == nil || !strings.Contains(err.Error(), "no `workline:record` line") {
		t.Errorf("a summary comment holding no record: %v", err)
	}
}

func TestAIFindingsByLens(t *testing.T) {
	lenses := `"spec-lenses": ["ambiguous", "unverifiable", "contradicted"]`
	for _, c := range []struct {
		value  string
		blocks []string // the lenses whose finding blocks
		err    bool
	}{
		{`"warn"`, nil, false},
		{`"block"`, []string{"ambiguous", "unverifiable", "contradicted"}, false},
		{`{"ambiguous": "block", "unverifiable": "warn"}`, []string{"ambiguous"}, false},
		{`{"correctness": "block", "ambiguous": "block"}`, []string{"ambiguous"}, false}, // a change's lens: read no more
		{`{}`, nil, false},
		{`null`, nil, false},
		{`"blocks"`, nil, true},
		{`""`, nil, true},
		{`{"ambiguous": "on"}`, nil, true},
		{`{"security": "block"}`, nil, false}, // a project's own lens: said gone, the review goes on
		{`["ambiguous"]`, nil, true},
	} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "in"), 0o755); err != nil {
			t.Fatal(err)
		}
		data := fmt.Sprintf(`{%s, "ai-findings": %s}`, lenses, c.value)
		if err := os.WriteFile(filepath.Join(dir, "in", "settings.json"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := settings(dir)
		if (err != nil) != c.err {
			t.Errorf("ai-findings %s: error %v, want one: %v", c.value, err, c.err)
			continue
		}
		if own := strings.Contains(c.value, "security"); own != slices.ContainsFunc(s.Gone, func(g string) bool { return strings.Contains(g, "security") }) {
			t.Errorf("ai-findings %s: gone %q", c.value, s.Gone)
		}
		if c.err {
			continue
		}
		for _, lens := range []string{"ambiguous", "unverifiable", "contradicted"} {
			if got, want := s.AIFindings.Blocks(lens), slices.Contains(c.blocks, lens); got != want {
				t.Errorf("ai-findings %s: the %s lens blocks = %v, want %v", c.value, lens, got, want)
			}
		}
	}
}

// A lens no reader asks, named in ai-findings — a change's lens the
// reader replaced, or one of the project's own — or asked with --lenses,
// is said once a run, in one warning, never refused; set to block, the
// reader blocks.
func TestOwnLensSaid(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"spec-lenses": ["ambiguous"], "ai-findings": {"correctness": "block", "intent": "block", "ambiguous": "block"}}`
	if err := os.WriteFile(filepath.Join(dir, "in", "settings.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := settings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s.AIFindings.Blocks("ambiguous") || !s.readerBlocks() {
		t.Errorf("ai-findings %+v: want the spec lens kept, the reader blocking for the lenses no reader asks", s.AIFindings)
	}
	said := goneSaid(s, "correctness")
	want := "read no more, one reader reads the change (the reviewer's settings: https://github.com/JN0V/workline/blob/main/roles/reviewer/README.md#settings): `ai-findings` for correctness, intent (no reader asks that lens: set to block, it makes the reader's holds block the merge, whatever they find), `--lenses correctness`; take them off the project's settings"
	if len(said) != 1 || said[0].Rule != "setting-gone" || said[0].Level != "warn" || said[0].Message != want {
		t.Errorf("said %+v, want one warning: %s", said, want)
	}
	if said := goneSaid(Settings{}, "all"); said != nil {
		t.Errorf("nothing gone, the run on ready's lenses=all: said %+v", said)
	}
}

// workline's own config holds the merge on what the reader blocks on, as
// a verified correctness finding did, and says no lens read no more.
func TestWorklinesOwnGateHolds(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", ".workline", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Roles map[string]struct {
			Settings map[string]any `yaml:"settings"`
		} `yaml:"roles"`
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	set, err := json.Marshal(map[string]any{"ai-findings": cfg.Roles["reviewer"].Settings["ai-findings"]})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "in", "settings.json"), set, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := settings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s.readerBlocks() || len(s.Gone) > 0 {
		t.Errorf("workline's ai-findings %s: reader blocks %v, said %v; want it blocking, nothing said", set, s.readerBlocks(), s.Gone)
	}
}

// The reader's BLOCK holds the merge only when the project asked findings
// to block: ai-findings block, or a change's lens or one of the project's
// own set to block; a spec lens set to block, or the default warn, leaves
// it warning.
func TestReaderBlocksByAIFindings(t *testing.T) {
	for _, c := range []struct {
		value string
		want  bool
	}{
		{`"warn"`, false}, {`"block"`, true}, {`{}`, false},
		{`{"correctness": "block"}`, true}, {`{"intent": "block", "tests": "warn"}`, true},
		{`{"correctness": "warn"}`, false}, {`{"ambiguous": "block"}`, false},
		{`{"security": "block"}`, true}, {`{"security": "warn"}`, false}, // a project's own lens: the reader stands in for it
		{`{"verifier": "block"}`, true}, {`{"verifier": "warn"}`, false}, // the reader's own rule
	} {
		dir := t.TempDir()
		data := `{"spec-lenses": ["ambiguous"], "ai-findings": ` + c.value + `}`
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "in"), 0o755), os.WriteFile(filepath.Join(dir, "in", "settings.json"), []byte(data), 0o644)); err != nil {
			t.Fatal(err)
		}
		s, err := settings(dir)
		if err != nil || s.readerBlocks() != c.want {
			t.Errorf("ai-findings %s: reader blocks %v (%v), want %v", c.value, s.readerBlocks(), err, c.want)
		}
	}
}

// specs-per-run and spec-rounds read 5 when unset, as the engine wrote
// them else (it says a count out of its range, internal/base/count).
// code-lines-max below 1 reads as 600, the reviewer's default, said.
func TestCodeLinesBelowOneSaidNotRefused(t *testing.T) {
	for _, c := range []struct {
		set         string
		specs, runs int
		lines       int
		said        string
	}{{"", 5, 5, 600, ""}, {`, "specs-per-run": 30, "spec-rounds": 1`, 30, 1, 600, ""},
		{`, "code-lines-max": 0`, 5, 5, 600, "code-lines-max: 0 is below 1, the least it can run with: the review runs with 600, the reviewer's default"}} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "in"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "in", "settings.json"), []byte(`{"base": "main"`+c.set+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := settings(dir)
		if err != nil || s.SpecsPerRun != c.specs || s.SpecRounds != c.runs || s.CodeLinesMax != c.lines {
			t.Errorf("%s: specs-per-run %d, spec-rounds %d, code-lines-max %d, %v; want %d, %d, %d", c.set, s.SpecsPerRun, s.SpecRounds, s.CodeLinesMax, err, c.specs, c.runs, c.lines)
		}
		switch {
		case c.said == "" && len(s.OutOfRange) > 0:
			t.Errorf("%s: said %+v, want nothing", c.set, s.OutOfRange)
		case c.said != "" && (len(s.OutOfRange) != 1 || s.OutOfRange[0].Rule != "setting-out-of-range" || s.OutOfRange[0].Level != "warn" || !strings.Contains(s.OutOfRange[0].Message, c.said)):
			t.Errorf("%s: said %+v, want one warning saying %q", c.set, s.OutOfRange, c.said)
		}
	}
}

// Two questions on one line are one; two on different words of one issue,
// which has no lines, are two (#126).
func TestQuestionAt(t *testing.T) {
	q := func(where, quote string) Finding { return Finding{Where: where, Cause: Quote{Quote: quote}} }
	if questionAt(q("a.go:3", "x := 1")) != questionAt(q("a.go:3", "y := 2")) {
		t.Error("two questions on one line are not one")
	}
	if questionAt(q("#4", "how long it lasts")) == questionAt(q("#4", "who unlocks it")) {
		t.Error("two open points of one issue are one")
	}
	if questionAt(q("#4", "how long  it\nlasts")) != questionAt(q("#4", "how long it lasts")) {
		t.Error("one open point quoted with other spaces is two")
	}
}
