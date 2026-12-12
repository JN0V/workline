package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inventoryFile is the classification file, beside this test.
const inventoryFile = "person-visible.tsv"

// Given the repository's code, When its person-visible sentences are
// found, Then each is classed in the inventory file, and the judgements
// number what the file records.
func TestPersonVisibleInventory(t *testing.T) {
	found, err := personVisible("..", visibleSeeds)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(inventoryFile)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if os.Getenv("WORKLINE_INVENTORY") == "write" {
		if err := os.WriteFile(inventoryFile, []byte(writeInventory(found, string(data))), 0o644); err != nil {
			t.Fatal(err)
		}
		data, _ = os.ReadFile(inventoryFile)
	}
	defects, err := checkInventory(found, string(data))
	if err != nil {
		t.Fatalf("%s: %v", inventoryFile, err)
	}
	if base, ok, onMain := baseRecorded(".."); !ok {
		const skipped = "no count at the merge base with origin/main to compare with"
		if baseSkipped(inCI(), onMain, mainReadable("..")) {
			defects = append(defects, skipped+": in CI, once main holds the file, the comparison must run; fetch origin/main whole (fetch-depth: 0) and merge it")
		} else {
			t.Logf("%s: %s", inventoryFile, skipped)
		}
	} else if d := raisedFromBase(string(data), base); d != "" {
		defects = append(defects, d)
	}
	if len(defects) > 0 {
		t.Errorf("%s: %d defects; class each new sentence fact, judgement or question:\n%s", inventoryFile, len(defects), strings.Join(defects, "\n"))
	}
}

// inventorySample is a tree whose one writer says two sentences on the
// forge, one of them through a helper, and an error no person reads there.
func inventorySample(t *testing.T, extra string) string {
	t.Helper()
	return sampleTree(t, map[string]string{
		"internal/line/say.go": `package line

import (
	"fmt"

	"github.com/JN0V/workline/internal/backlog"
)

const waits = "it waits on a person's answer"

func block(n int) (string, error) {
	if n < 0 {
		return "", fmt.Errorf("a negative count is never an issue's")
	}
	return backlog.Said("The line", "blocks this issue", why(n), waits), nil
}

func why(n int) string {
	return fmt.Sprintf("%d rounds ran on its pull request", n)` + extra + `
}

func unused() string { return "a sentence no writer ever calls for" }
`,
		"internal/backlog/say.go": "package backlog\n\nfunc Said(who, did, why, next string) string { return who + did + why + next }\n",
	})
}

const inventorySampleFile = "# judgements: 0\n" +
	"fact\tinternal/line/say.go\t(package)\t\"it waits on a person's answer\"\n" +
	"fact\tinternal/line/say.go\twhy\t\"%d rounds ran on its pull request\"\n"

// Given a writer, the text function it calls and the constant it names,
// When the sentences are found, Then those are listed, and neither an
// error's text nor a function no writer calls.
func TestPersonVisibleFoundThroughTheCode(t *testing.T) {
	found, err := personVisible(inventorySample(t, ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	defects, err := checkInventory(found, inventorySampleFile)
	if err != nil || len(defects) > 0 {
		t.Fatalf("defects %q, error %v; found %v", defects, err, found)
	}
}

// Given a seed whose file is gone (moved or renamed) and one whose
// function is gone, When the sentences are found, Then each fails, naming
// the seed to fix, rather than dropping its sentences silently.
func TestPersonVisibleSeedGoneFails(t *testing.T) {
	root := inventorySample(t, "")
	for seed, want := range map[visibleSeed]string{
		{"internal/backlog/did.go", "wrote"}: "the seed {internal/backlog/did.go, wrote} names a file that is gone (moved or renamed?); fix the seed",
		{"internal/backlog/say.go", "Gone"}:  "internal/backlog/say.go has no Gone; fix the seed",
	} {
		if _, err := personVisible(root, []visibleSeed{seed}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("seed %v: error %v, want %q", seed, err, want)
		}
	}
	if _, err := personVisible(root, []visibleSeed{{"internal/backlog/say.go", "Said"}}); err != nil {
		t.Errorf("a seed present: %v", err)
	}
}

// Given a sentence added to a writer, When the inventory is checked, Then
// it fails, naming the sentence not classed.
func TestPersonVisibleNewSentenceNotClassed(t *testing.T) {
	found, err := personVisible(inventorySample(t, ` + ": the roles do not agree"`), nil)
	if err != nil {
		t.Fatal(err)
	}
	defects, err := checkInventory(found, inventorySampleFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(defects) != 1 || !strings.HasPrefix(defects[0], "not classed: internal/line/say.go, why:") {
		t.Fatalf("defects: %q", defects)
	}
}

// Given a sentence classed a judgement above the count recorded, When the
// inventory is checked, Then it fails: the count only goes down; and a
// count left above what is classed fails too, to be lowered.
func TestPersonVisibleJudgementCountOnlyGoesDown(t *testing.T) {
	found, err := personVisible(inventorySample(t, ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	risen := strings.Replace(inventorySampleFile, "fact\tinternal/line/say.go\twhy", "judgement\tinternal/line/say.go\twhy", 1)
	defects, err := checkInventory(found, risen)
	if err != nil || len(defects) != 1 || !strings.Contains(defects[0], "above the 0 recorded") {
		t.Fatalf("a judgement added: defects %q, error %v", defects, err)
	}
	defects, err = checkInventory(found, strings.Replace(inventorySampleFile, "# judgements: 0", "# judgements: 2", 1))
	if err != nil || len(defects) != 1 || !strings.Contains(defects[0], "lower `# judgements:` to 0") {
		t.Fatalf("a count left high: defects %q, error %v", defects, err)
	}
}

// Given a count recorded above the one main records at the merge base,
// When it is compared, Then it is a defect, though the file agrees with
// itself; the same count or a lower one is none.
func TestPersonVisibleCountNotAboveMain(t *testing.T) {
	risen := strings.Replace(inventorySampleFile, "# judgements: 0", "# judgements: 1", 1)
	if d := raisedFromBase(risen, 0); !strings.Contains(d, "above the 0 main records") {
		t.Fatalf("a count raised: %q", d)
	}
	if d := raisedFromBase(risen, 1) + raisedFromBase(inventorySampleFile, 1); d != "" {
		t.Fatalf("a count kept or lowered: %q", d)
	}
}

// Given a comparison with main that could not be made, When the tests
// run in CI with main holding the file, or with no origin/main to tell,
// Then it is a defect; outside CI, or while main lacks the file, it is
// a log line.
func TestPersonVisibleBaseSkippedFailsInCI(t *testing.T) {
	for _, c := range []struct {
		name                 string
		ci, onMain, mainRead bool
		defect               bool
	}{
		{"CI, main holds it", true, true, true, true},
		{"CI, no origin/main", true, false, false, true},
		{"CI, main lacks it yet", true, false, true, false},
		{"local, main holds it", false, true, true, false},
		{"local, no origin/main", false, false, false, false},
	} {
		if got := baseSkipped(c.ci, c.onMain, c.mainRead); got != c.defect {
			t.Errorf("%s: defect %v, want %v", c.name, got, c.defect)
		}
	}
}

// Given a line for a sentence the code no longer writes, or a class
// unknown, When the inventory is checked, Then each is a defect.
func TestPersonVisibleStaleLineAndUnknownClass(t *testing.T) {
	found, err := personVisible(inventorySample(t, ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	data := strings.Replace(inventorySampleFile, "fact\tinternal/line/say.go\twhy", "opinion\tinternal/line/say.go\twhy", 1) +
		"fact\tinternal/line/say.go\tgone\t\"a sentence deleted since then\"\n"
	defects, err := checkInventory(found, data)
	if err != nil || len(defects) != 2 || !strings.Contains(defects[0], `class "opinion"`) || !strings.HasPrefix(defects[1], "no longer written") {
		t.Fatalf("defects %q, error %v", defects, err)
	}
	if _, err := checkInventory(found, "fact\tonly two\n"); err == nil {
		t.Fatal("a malformed line passed")
	}
	if filepath.Ext(inventoryFile) != ".tsv" {
		t.Fatal("the inventory is a tab-separated file")
	}
}
