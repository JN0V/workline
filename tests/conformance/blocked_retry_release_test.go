package conformance

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A machine cause is the block's own reason: a role's run that ended
// with no judgement. The line wrote it itself when its tries were spent.
const machineWhy = "the developer's runs on it failed in its state ready: its run failed 3 times (run): the run ended with no verdict"

// A role's judgement: a question a person answers.
const judgementWhy = "the product owner asks which product choice to take, CSV or JSON: a person decides"

// blockedLine makes a repository whose line routes `issue` to the product
// owner, and a fake forge holding three blocked issues, as the line left
// them: #1 by a machine cause, #2 by a person's own label with no record,
// #3 by a role's judgement. It returns the repository and the forge file.
func blockedLine(t *testing.T) (repo, file string) {
	t.Helper()
	dir := t.TempDir()
	repo, file = filepath.Join(dir, "repo"), filepath.Join(dir, "forge.json")
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "routing: {events: {issue: [product-owner]}}\n"
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "config")
	record := func(why string) forge.FakeComment {
		w, _ := json.Marshal(why)
		return forge.FakeComment{Body: "**workline's line** blocks this issue.\n\n<!-- workline:line-record " +
			`{"state":"blocked","from":"ready","body":"0","hops":1,"why":` + string(w) + `,"v":1} -->` + "\n" +
			forge.Marker("sticky=line/state"), Author: "workline-bot", Bot: true}
	}
	issue := func(id int, comments ...forge.FakeComment) forge.FakeItem {
		return forge.FakeItem{ID: id, Title: "Rows lost", Body: "## Need\n\nA user exporting rows loses the last one.\n",
			Labels: []string{"workline:blocked"}, Comments: comments}
	}
	state := forge.FakeState{Issues: []forge.FakeItem{
		issue(1, record(machineWhy)),
		issue(2, forge.FakeComment{Body: "Blocked by me: waiting on the product decision.", Author: "alice"}),
		issue(3, record(judgementWhy)),
	}}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return repo, file
}

// beatAt runs one beat of the line (the reconciler, no agent) with the
// release the line pins set as WORKLINE_VERSION; it returns what it printed.
func beatAt(t *testing.T, repo, file, version string) string {
	t.Helper()
	cmd := exec.Command(engineBin, "route", "reconcile", "--repo", repo, "--roles", rolesDir, "--json", "--ai", "none", "--forge", "fake:"+file)
	cmd.Dir = repo
	cmd.Env = append(hermeticEnv(), "WORKLINE_VERSION="+version, "WORKLINE_CLOCK=2026-12-01T08:00:00Z")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("the beat at %s ended: %v", version, err)
	}
	return string(out)
}

// labelsOf are the labels of issue id on the fake forge.
func labelsOf(t *testing.T, file string, id int) []string {
	t.Helper()
	is, err := (&forge.Fake{Path: file}).Issue(id)
	if err != nil {
		t.Fatal(err)
	}
	return is.Labels
}

// reblock makes issue id blocked again by the machine cause, as a run
// of the line that failed again would: its record kept as the line wrote
// it, whatever it holds besides, its state, origin and reason set, the
// blocked label put back.
func reblock(t *testing.T, file string, id int) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	const open = "<!-- workline:line-record "
	for i := range s.Issues {
		if s.Issues[i].ID != id {
			continue
		}
		s.Issues[i].Labels = []string{"workline:blocked"}
		for j, c := range s.Issues[i].Comments {
			before, after, ok := strings.Cut(c.Body, open)
			if !ok {
				continue
			}
			raw, rest, _ := strings.Cut(after, " -->")
			rec := map[string]any{}
			if err := json.Unmarshal([]byte(raw), &rec); err != nil {
				t.Fatalf("#%d: the line's record does not read: %v: %s", id, err, raw)
			}
			rec["state"], rec["from"], rec["why"] = "blocked", "ready", machineWhy
			out, _ := json.Marshal(rec)
			s.Issues[i].Comments[j].Body = before + open + string(out) + " -->" + rest
			data, _ := json.Marshal(s)
			if err := os.WriteFile(file, data, 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		t.Fatalf("#%d: the line kept no record on it", id)
	}
	t.Fatalf("#%d: no such issue", id)
}

func leftBlocked(labels []string) bool { return slices.Contains(labels, "workline:blocked") }

// Tried again after a release
// Given an issue blocked by a machine cause (a role's run ended with no
// judgement), and others blocked by a person and by a role's judgement,
// When the line's pinned version changes and one beat runs,
// Then only the machine-blocked issue leaves Blocked, back to its state
// before it (ready), and the line says why.
//
// A person's block stays
// Given an issue blocked by a person, and one by a role's judgement (a
// question, a product choice),
// When the pinned version changes,
// Then both stay Blocked.
func TestBlockedByAMachineComesBackAfterARelease(t *testing.T) {
	repo, file := blockedLine(t)
	beatAt(t, repo, file, "v1.0.0") // the line sees them blocked, under this release
	reblock(t, file, 1)             // whatever that beat did, #1 is blocked by the machine cause under v1.0.0
	if out := beatAt(t, repo, file, "v1.0.0"); !leftBlocked(labelsOf(t, file, 1)) {
		t.Fatalf("#1 left Blocked with no new release:\n%s", out)
	}
	out := beatAt(t, repo, file, "v1.1.0") // the pin moved
	if l := labelsOf(t, file, 1); leftBlocked(l) || !slices.Contains(l, "workline:ready") {
		t.Errorf("#1, blocked by a machine cause, labels %v after the pin moved; want workline:ready and no workline:blocked\n%s", l, out)
	}
	for _, id := range []int{2, 3} {
		if l := labelsOf(t, file, id); !leftBlocked(l) || slices.Contains(l, "workline:ready") {
			t.Errorf("#%d, blocked by a person or a role's judgement, labels %v after the pin moved; want it still workline:blocked", id, l)
		}
	}
	said := out
	comments, _ := (&forge.Fake{Path: file}).Comments(forge.Target{Kind: "issue", ID: 1})
	said += strings.Join(comments, "\n")
	if !strings.Contains(said, "v1.1.0") && !strings.Contains(strings.ToLower(said), "release") {
		t.Errorf("the line does not say why it moved #1 back (the new release):\n%s", said)
	}
}

// Not a loop
// Given an issue tried again after a release that blocks again on the
// same cause,
// When the same release still runs, then the next one comes,
// Then it is tried once more with the next release, never twice for one
// version.
func TestBlockedIssueIsTriedOncePerRelease(t *testing.T) {
	repo, file := blockedLine(t)
	beatAt(t, repo, file, "v1.0.0")
	reblock(t, file, 1)
	beatAt(t, repo, file, "v1.1.0")
	if leftBlocked(labelsOf(t, file, 1)) {
		t.Fatal("#1 was not tried again after the first release")
	}
	reblock(t, file, 1) // blocks again on the same cause
	if out := beatAt(t, repo, file, "v1.1.0"); !leftBlocked(labelsOf(t, file, 1)) {
		t.Errorf("#1 tried a second time for the same version, v1.1.0:\n%s", out)
	}
	if out := beatAt(t, repo, file, "v1.2.0"); leftBlocked(labelsOf(t, file, 1)) {
		t.Errorf("#1 not tried once more when the next release, v1.2.0, came:\n%s", out)
	}
	reblock(t, file, 1)
	if out := beatAt(t, repo, file, "v1.2.0"); !leftBlocked(labelsOf(t, file, 1)) {
		t.Errorf("#1 tried twice for v1.2.0:\n%s", out)
	}
}
