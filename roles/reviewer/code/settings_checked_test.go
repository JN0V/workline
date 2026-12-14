package reviewer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/jsonfile"
)

// settingsFrom reads the reviewer's settings from a settings.json holding data.
func settingsFrom(t *testing.T, data string) (Settings, error) {
	t.Helper()
	dir := t.TempDir()
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "in"), 0o755), os.WriteFile(filepath.Join(dir, "in", "settings.json"), []byte(data), 0o644)); err != nil {
		t.Fatal(err)
	}
	return settings(dir)
}

// internal-code is warn or block, warn by default; any other value is a
// setting that does not read, refused, never read as another value.
func TestInternalCodeValueChecked(t *testing.T) {
	for _, c := range []struct {
		data, want string
		bad        bool
	}{
		{`{}`, "warn", false},
		{`{"internal-code": "block"}`, "block", false},
		{`{"internal-code": "warn"}`, "warn", false},
		{`{"internal-code": "off"}`, "", true},
		{`{"internal-code": ""}`, "", true},
	} {
		s, err := settingsFrom(t, c.data)
		var bad settingInvalid
		if got := errors.As(err, &bad); got != c.bad || !c.bad && s.InternalCode != c.want {
			t.Errorf("%s: internal-code %q, error %v; want %q, refused: %v", c.data, s.InternalCode, err, c.want, c.bad)
		}
		if c.bad && !strings.Contains(err.Error(), "internal-code") {
			t.Errorf("%s: the error does not name the setting: %v", c.data, err)
		}
	}
}

// enforce's block raises internal-code to block whatever its setting;
// anything else leaves the setting's level.
func TestInternalCodeLevelByEnforce(t *testing.T) {
	for _, c := range []struct {
		setting, enforce, want string
	}{
		{"warn", "block", "block"}, {"warn", "", "warn"}, {"block", "", "block"}, {"block", "warn", "block"}, {"warn", "off", "warn"},
	} {
		if got := internalCodeLevel(Settings{InternalCode: c.setting}, map[string]string{"internal-code": c.enforce}); got != c.want {
			t.Errorf("setting %s, enforce %q: %s, want %s", c.setting, c.enforce, got, c.want)
		}
	}
}

// The rules deleted with their settings (comment-block-max, story-words),
// and issues-max, the reviewer opening no issue any more: a project still
// setting them is told, the run goes on.
func TestDeletedRulesSettingsSaidGone(t *testing.T) {
	s, err := settingsFrom(t, `{"comment-block-max": 8, "story-words": ["\\bused to\\b"], "issues-max": 5}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"`comment-block-max`", "`story-words`", "`issues-max`"} {
		if !slices.Contains(s.Gone, k) {
			t.Errorf("gone %q: want %s among them", s.Gone, k)
		}
	}
	if said := goneSaid(s, ""); len(said) != 1 || said[0].Rule != "setting-gone" || said[0].Level != "warn" || !strings.Contains(said[0].Message, "`story-words`") {
		t.Errorf("said %+v: want one warning naming them", said)
	}
}

// What the files ignore keeps out of the diff are, in the reader's task:
// the first names, a deleted one said so, the rest counted, never called
// prose; a list that could not be read said.
func TestIgnoredSaid(t *testing.T) {
	files := []File{{Path: "docs/old.md", Deleted: true}, {Path: "docs/a.md"}, {Path: "vendor/x.go"}}
	got := ignoredSaid(files, nil, 2, true)
	for _, want := range []string{"## Files the change touches, not in the diff above", "- docs/old.md (deleted)\n", "- docs/a.md\n", "- and 1 more, not named here", "Read each in the repository"} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "vendor/x.go") || strings.Contains(got, "Prose") {
		t.Errorf("names past the cap, or calls them prose:\n%s", got)
	}
	if got := ignoredSaid(files, nil, 0, false); !strings.Contains(got, "- and 3 more") || !strings.Contains(got, "You cannot read them") {
		t.Errorf("no name room, no files to read:\n%s", got)
	}
	if got := ignoredSaid(nil, errors.New("git broke"), 0, true); !strings.Contains(got, "could not be listed (git broke)") {
		t.Errorf("an unread list is not said:\n%s", got)
	}
	if got := ignoredSaid(nil, nil, 0, true); got != "" {
		t.Errorf("none ignored: %q, want nothing", got)
	}
}

// A deleted file is listed as deleted, at the path it had.
func TestChangedFilesSaysDeleted(t *testing.T) {
	repo := gitRepo(t, map[string]string{"docs/old.md": "old\n", "a.go": "package a\n"})
	run, _ := gitSteps(t, repo)
	base := strings.TrimSpace(run("rev-parse", "HEAD"))
	run("rm", "-q", "docs/old.md")
	run("commit", "-qm", "drop the page")
	files, err := changedFiles(repo, base, "HEAD")
	if err != nil || len(files) != 1 || files[0] != (File{Path: "docs/old.md", Deleted: true}) {
		t.Errorf("files %+v, %v: want docs/old.md deleted", files, err)
	}
}

// On a run that asks no lens while a point the verifier added stands from
// an older commit (#2736), the verifier is given the tester's answers too,
// as the run of the lenses gives them.
func TestVerifierReadsTheRolesAnswers(t *testing.T) {
	repo := gitRepo(t, map[string]string{"a.go": "package a\n"})
	run, commit := gitSteps(t, repo)
	base := strings.TrimSpace(run("rev-parse", "HEAD"))
	head := strings.TrimSpace(commit("a.go", "package a\n\nvar x = 1\n"))
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"issues": [], "merge-requests": [{"id": 7, "branch": "change", "title": "z", "labels": [], "comments": [
		{"body": "**The tester** answers: **None needed**: TestX covers it.\n\n<!-- workline:sticky=tester/tester-answer-3 -->"}]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_FORGE", "fake:"+path)
	t.Setenv("WORKLINE_TARGET", "merge-request:7")
	t.Setenv("WORKLINE_AI_WAITS", "")
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := state{Base: base, From: head, Head: head, Standing: []Block{{Lens: verifierLens, At: base, Where: "a.go:1"}}}
	if err := st.verifierReads(runDir, repo, Settings{IssueLinesMax: 160, TestimonyLines: 1000}); err != nil {
		t.Fatal(err)
	}
	var kept state
	if err := jsonfile.Read(filepath.Join(runDir, "in", "review-state.json"), &kept); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(kept.Roles, "**None needed**: TestX covers it.") {
		t.Errorf("the verifier's state lacks the tester's answer: %q", kept.Roles)
	}
}

// judge-read-rounds and judge-read-lines-max, read by no judge since one
// reader reads a change: a project still setting them is told.
func TestJudgeReadSettingsSaidGone(t *testing.T) {
	s, err := settingsFrom(t, `{"judge-read-rounds": 0, "judge-read-lines-max": 400}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"`judge-read-rounds`", "`judge-read-lines-max`"} {
		if !slices.Contains(s.Gone, k) {
			t.Errorf("gone %q: want %s among them", s.Gone, k)
		}
	}
}
