package tester

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/gitcmd"
)

func TestReadCoverageLCOVByFolder(t *testing.T) {
	lcov := "TN:\nSF:src/a/x.js\nDA:1,1\nDA:2,0\nend_of_record\nSF:src/b/y.js\nDA:1,3\nend_of_record\n"
	pkgs, unit, err := readCoverage(bufio.NewScanner(strings.NewReader(lcov)))
	if err != nil || unit != "lines" {
		t.Fatalf("unit %q, err %v", unit, err)
	}
	if pkgs["src/a"] != (cover{2, 1}) || pkgs["src/b"] != (cover{1, 1}) {
		t.Fatalf("got %+v", pkgs)
	}
}

func TestReadTimesSuiteTimeNotSubtests(t *testing.T) {
	file := filepath.Join(t.TempDir(), "r.xml")
	xml := `<testsuites><testsuite name="p" time="3"><testcase classname="p" name="TestA" time="2"/>` +
		`<testcase classname="p" name="TestA/one" time="2"/><testcase classname="p" name="TestB" time="1"><failure/></testcase></testsuite></testsuites>`
	if err := os.WriteFile(file, []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	out := map[string]timed{}
	total, err := readTimes(file, out)
	if err != nil || total != 3 {
		t.Fatalf("total %v, err %v", total, err)
	}
	if out["p.TestB"].res != failed || out["p.TestA"].seconds != 2 {
		t.Fatalf("got %+v", out)
	}
	parents := parentsOf([]string{"p.TestA", "p.TestA/one/two", "p.TestB"})
	if !parents["p.TestA"] || !parents["p.TestA/one"] || parents["p.TestB"] {
		t.Fatal("subtests not told")
	}
}

// A reason that is true: Given a coverage report the tester cannot
// read (a folder in its place), When its lines are said, Then they say
// it could not be read and why, never that it is in neither format; and
// a line of any length is read.
func TestCoverageUnreadSaysWhy(t *testing.T) {
	tree := t.TempDir()
	if err := os.Mkdir(filepath.Join(tree, "cover.out"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(coverageLines(tree, "cover.out"), "\n")
	if !strings.Contains(got, "cover.out could not be read") || strings.Contains(got, "neither") {
		t.Errorf("got %q: want the read's own error", got)
	}
	long := "TN:" + strings.Repeat("x", 3<<20) + "\nSF:a/a.go\nDA:1,1\nend_of_record\n"
	pkgs, _, err := readCoverage(bufio.NewScanner(strings.NewReader(long)))
	if err != nil || pkgs["a"] != (cover{1, 1}) {
		t.Errorf("a long line: %+v, %v", pkgs, err)
	}
}

// Folders left for their size are said: Given a folder of tests over
// code-lines-max beside one under it, When the curator picks the folder
// to weigh, Then it picks the smaller and names the larger, its lines.
func TestPickFolderNamesTheFoldersOverTheBound(t *testing.T) {
	repo := t.TempDir()
	for name, lines := range map[string]int{"tests/big/a_test.go": 20, "tests/small/b_test.go": 3} {
		p := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Repeat("x\n", lines)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
		if _, err := gitcmd.Output(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	dir, _, over, err := pickFolder(repo, Settings{Paths: []string{"tests/**"}, CodeLinesMax: 10}, History{}, nil)
	if err != nil || dir != "tests/small" || len(over) != 1 || over[0] != "`tests/big` (20 lines)" {
		t.Errorf("pickFolder = %q, over %q, %v", dir, over, err)
	}
}
