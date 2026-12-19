package states

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// Wait said (#3175): given the developer's pull request whose head is
// blocked, when a person reads the issue's wait, then it names who acts
// next, never "its review, its checks, then its merge" alone: the
// developer while its round at that head is to run; once it ran there,
// the tester it objected to, else a person. The block is the line's
// verdict kept, as GitHub and the local forge keep it; with none kept,
// as on GitLab, the gates' summary comment that says they blocked the
// head. A head the line passed still reads as before.
func TestBlockedPullRequestWaitsOnWhoActsNext(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "first")
	git("commit", "-q", "--allow-empty", "-m", "the developer's")
	head := git("rev-parse", "HEAD")
	git("update-ref", "refs/remotes/origin/workline/developer/3", head)

	record := func(act string) string {
		return "**The developer**'s record of this pull request.\n\n<!-- workline:developer-act " + act + " -->\n<!-- workline:sticky=developer/code -->"
	}
	gates := func(blocked string) string {
		c := "### Gates: 2 new findings\n\nOn `" + head[:7] + "`, only what this change adds since `1111111` counts.\n\n- **`errcheck`**, 2 new: `t.sh:3`, `t.sh:4`"
		if blocked != "" {
			c += "\n\n" + forge.GatesBlock(blocked)
		}
		return c + "\n" + forge.GatesMarker
	}
	ran := record(`{"act":"code","issue":3,"round":1,"gates-at":"` + head[:7] + `"}`)
	objected := record(`{"act":"code","issue":3,"round":1,"gates-at":"` + head[:7] + `","widen":{"at":"` + head + `","scope":"e3b0c44298fc","objected":true,"draft":1}}`)
	before := record(`{"act":"code","issue":3,"round":1,"gates-at":"2222222"}`)

	for _, c := range []struct {
		name     string
		verdict  string // the class kept on head; "" none, as GitLab
		comments []string
		want     string
		edited   bool // another account edited the comments last
	}{
		{"passed", "pass", []string{ran}, "waits on its pull request #2: its review, its checks, then its merge", false},
		{"no record", "red", nil, "waits on the developer: the line's verdict blocks its pull request #2 at its head " + head[:7] + "; what blocks it is said there", false},
		{"round before this head", "red", []string{before}, "waits on the developer: the line's verdict blocks", false},
		{"round objected here", "red", []string{objected}, "waits on the tester: the line's verdict blocks its pull request #2 at its head " + head[:7] + ", and the developer's round there objected to its frozen tests on its Draft !1", false},
		{"round ran here", "red", []string{ran}, "waits on a person: the line's verdict blocks its pull request #2 at its head " + head[:7] + ", and the developer's round there asked what blocks it and pushed no fix: no second round comes at this head", false},
		{"no verdict, gates passed", "", []string{gates(""), ran}, "waits on its pull request #2: its review, its checks, then its merge", false},
		{"no verdict, gates blocked another head", "", []string{gates("3333333333333333333333333333333333333333")}, "waits on its pull request #2: its review, its checks, then its merge", false},
		{"no verdict, gates blocked", "", []string{gates(head)}, "waits on the developer: its gates block its pull request #2 at its head " + head[:7], false},
		{"no verdict, gates blocked, round objected here", "", []string{gates(head), objected}, "waits on the tester: its gates block", false},
		{"no verdict, gates blocked, round ran here", "", []string{gates(head), ran}, "waits on a person: its gates block", false},
		{"no verdict, gates' comment edited by another", "", []string{gates(head)}, "waits on its pull request #2: its review, its checks, then its merge", true},
		{"record edited by another", "red", []string{ran}, "waits on the developer: the line's verdict blocks", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var notes []forge.FakeComment
			for _, b := range c.comments {
				n := forge.FakeComment{Body: b}
				if c.edited {
					n.Editor = "mallory"
				}
				notes = append(notes, n)
			}
			data, _ := json.Marshal(forge.FakeState{
				Issues:        []forge.FakeItem{{ID: 3, Title: "Multiply", Labels: []string{}}},
				MergeRequests: []forge.FakeItem{{ID: 2, Branch: "workline/developer/3", Labels: []string{}, Comments: notes}},
			})
			path := filepath.Join(t.TempDir(), "forge.json")
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
			f := &forge.Fake{Path: path, Repo: repo}
			if c.verdict != "" {
				if err := f.KeepVerdict(head, c.verdict, "[over-threshold] the line's verdict on its head is block (gate:lint block): over-threshold"); err != nil {
					t.Fatal(err)
				}
			}
			res := &Result{}
			mrWaits(res, f, repo, routing.State{Name: doingState, Label: "workline:developing"}, forge.Issue{ID: 3},
				forge.MergeRequest{ID: 2, Branch: "workline/developer/3"})
			if len(res.Findings) != 1 {
				t.Fatalf("findings %v, want the wait alone", res.Findings)
			}
			if got := res.Findings[0].Message; !strings.Contains(got, c.want) {
				t.Errorf("wait %q, want %q", got, c.want)
			}
		})
	}
}
