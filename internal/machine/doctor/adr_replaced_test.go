package doctor

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// readADR returns the text of the decision record in docs/adr whose file name starts with prefix.
func readADR(t *testing.T, prefix string) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "docs", "adr")
	names, err := filepath.Glob(filepath.Join(dir, prefix+"-*.md"))
	if err != nil || len(names) != 1 {
		t.Fatalf("want one decision record %s in %s, got %v (%v)", prefix, dir, names, err)
	}
	data, err := os.ReadFile(names[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// replacementLink finds the markdown link to the record "each decision where it
// can be proven" (file 0077-*.md) in text and checks that its file exists.
func replacementLink(t *testing.T, text string) {
	t.Helper()
	m := regexp.MustCompile(`\]\((0077-[^)#\s]*\.md)(#[^)\s]*)?\)`).FindStringSubmatch(text)
	if m == nil {
		t.Errorf("no link to the replacing record's file in:\n%s", text)
		return
	}
	if _, err := os.Stat(filepath.Join("..", "..", "..", "docs", "adr", m[1])); err != nil {
		t.Errorf("the link to the replacing record does not resolve: %v", err)
	}
}

// Replaced on top: Given a reader opening the code budget's exception section
// of the urgent-work record, When they read its first line, Then it says the
// rule is replaced by the record on each decision where it can be proven,
// with the link.
func TestUrgentWorkSectionEightOpensReplaced(t *testing.T) {
	doc := readADR(t, "0075")
	_, rest, ok := strings.Cut(doc, "### 8. The code budget's exception\n")
	if !ok {
		t.Fatal("the urgent-work record has no section 8")
	}
	if before, _, found := strings.Cut(rest, "\n## "); found {
		rest = before
	}
	top, _, _ := strings.Cut(strings.TrimLeft(rest, "\n \t"), "\n\n")
	top = strings.Join(strings.Fields(top), " ")

	lower := strings.ToLower(top)
	at := strings.Index(lower, "replaced by")
	if at < 0 || !strings.Contains(top, "ADR-0077") {
		t.Fatalf("section 8 does not open by saying the rule is replaced by ADR-0077, it opens:\n%s", top)
	}
	if rule := strings.Index(top, "Until 1.0"); rule >= 0 && rule < at {
		t.Errorf("section 8 opens with the rule, not with its replacement:\n%s", top)
	}
	replacementLink(t, top)
}

// Narrowed said: Given the record on roles mirroring human roles, When a
// reader reads its "become code later" line, Then a dated line says the
// record on each decision where it can be proven, its section 4, asks a
// measure for that move.
func TestRoleMirrorBecomeCodeLaterNarrowed(t *testing.T) {
	doc := readADR(t, "0066")
	_, rest, ok := strings.Cut(doc, "### 2. AI first")
	if !ok {
		t.Fatal("the roles record has no section 2")
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	if !strings.Contains(section, "becomes code") {
		t.Fatal("the roles record section 2 lost its \"become code later\" line")
	}
	flat := strings.Join(strings.Fields(section), " ")
	at := strings.Index(flat, "ADR-0077")
	if at < 0 {
		t.Fatalf("section 2 does not mention ADR-0077:\n%s", section)
	}
	from, to := max(0, at-300), min(len(flat), at+400)
	window := flat[from:to]
	if !regexp.MustCompile(`\b20\d\d-\d\d-\d\d\b`).MatchString(window) {
		t.Errorf("the line on the replacing record is not dated:\n%s", window)
	}
	if !regexp.MustCompile(`§\s?4`).MatchString(window) {
		t.Errorf("the line does not name section 4 of the replacing record:\n%s", window)
	}
	if !strings.Contains(strings.ToLower(window), "measure") {
		t.Errorf("the line does not say a measure is asked:\n%s", window)
	}
	replacementLink(t, section)
}
