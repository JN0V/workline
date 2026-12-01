package forge

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The documentalist's findings on a commit are read back from GitHub
// (#2248): the latest check run `workline findings` on it, then its
// annotations, every page; a commit with none reads none, one call.
func TestGitHubFindings(t *testing.T) {
	calls := fakeGH(t, `case "$*" in
*check-runs\?check_name=*) echo 77 ;;
*check-runs/77/annotations*)
  echo '{"path":"README.md","line":1,"level":"failure","title":"documentalist/doc-too-long","message":"5 lines; within it on the base, this merge request takes it over"}'
  echo '{"path":"docs/guide.md","line":4,"level":"warning","title":"documentalist/section-too-long","message":"20 words"}' ;;
esac
`)
	g := &github{repo: t.TempDir()}
	notes, err := g.Findings("abc1234")
	if err != nil {
		t.Fatal(err)
	}
	want := []Annotation{
		{Path: "README.md", Line: 1, Level: "failure", Title: "documentalist/doc-too-long", Message: "5 lines; within it on the base, this merge request takes it over"},
		{Path: "docs/guide.md", Line: 4, Level: "warning", Title: "documentalist/section-too-long", Message: "20 words"},
	}
	if fmt.Sprint(notes) != fmt.Sprint(want) {
		t.Errorf("findings:\n%+v\nwant\n%+v", notes, want)
	}
	asked := strings.Join(callsIn(t, calls), "\n")
	for _, w := range []string{"repos/{owner}/{repo}/commits/abc1234/check-runs?check_name=workline%20findings&filter=latest", "--paginate repos/{owner}/{repo}/check-runs/77/annotations?per_page=100", "start_line", "annotation_level"} {
		if !strings.Contains(asked, w) {
			t.Errorf("gh not asked for %q:\n%s", w, asked)
		}
	}

	calls = fakeGH(t, "echo 0\n")
	if notes, err := g.Findings("abc1234"); err != nil || notes != nil {
		t.Errorf("no check read as %+v, %v", notes, err)
	}
	if n := len(callsIn(t, calls)); n != 1 {
		t.Errorf("%d calls with no check, want 1", n)
	}
}

// The simulated forge reads the last check `workline findings` on a head;
// another check's annotations, or another head's, are not its.
func TestFakeFindings(t *testing.T) {
	path := t.TempDir() + "/forge.json"
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &Fake{Path: path}
	for _, c := range []struct{ head, name, msg string }{
		{"abc1234aaaaaaa", FindingsCheck, "old"},
		{"abc1234aaaaaaa", FindingsCheck, "new"},
		{"abc1234aaaaaaa", GatesCheck, "a gate's"},
		{"def5678bbbbbbb", FindingsCheck, "another head's"},
	} {
		if _, err := f.Annotate(c.head, c.name, "t", "s", []Annotation{{Path: "README.md", Line: 1, Level: "failure", Message: c.msg}}); err != nil {
			t.Fatal(err)
		}
	}
	notes, err := f.Findings("abc1234")
	if err != nil || len(notes) != 1 || notes[0].Message != "new" {
		t.Errorf("findings %+v, %v: want the latest check's", notes, err)
	}
	if notes, _ := f.Findings("0000000"); notes != nil {
		t.Errorf("a head with no check read %+v", notes)
	}
}
