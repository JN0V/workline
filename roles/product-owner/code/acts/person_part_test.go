package acts

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// personPartFixture is a repository holding export.go and a CI workflow,
// and a fake forge with issue #7, opened by ann, whose body is the given
// text, its state comment confirmed and in refine.
func personPartFixture(t *testing.T, body string) (*forge.Fake, string) {
	t.Helper()
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if err := os.MkdirAll(filepath.Join(repo, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		"export.go":                  "package export\n",
		".github/workflows/ci.yml": "on: push\njobs: {}\n",
	} {
		if err := os.WriteFile(filepath.Join(repo, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=T", "-c", "user.email=t@x.invalid", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, c...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	st := record.State{Confirmed: "abc1234"}
	item := forge.FakeItem{
		ID: 7, Author: "ann", Insider: true, Title: "Export and test it on push", Body: body,
		Labels:   []string{record.LabelToRefine},
		Comments: []forge.FakeComment{{Body: record.FormatState(st) + "\n\n" + record.StateMarker(role)}},
	}
	data, _ := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{item}})
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &forge.Fake{Path: path}, repo
}

const personPartBody = "## Need\n\nThe shop's orders are exported, and tested on each push.\n\n## Validation\n\n- **Export:** Given orders, When exported, Then a CSV is written.\n\n---\n\n## Scope\n\nEdit `export.go`, and add a test job to `.github/workflows/ci.yml`.\n"

// Split said:
// Given an issue whose Scope asks a change to a CI workflow and to code,
// with `split` off by the role's default,
// When the product owner refines it into the code part and a part titled
// `For a person: …`,
// Then the split is not dropped: the two parts are two issues, and what
// the issue reads of it names the person's part and says why.
func TestSplitOfAPersonsPartIsDone(t *testing.T) {
	f, repo := personPartFixture(t, personPartBody)
	cfg := record.Config{
		Level: record.Normal, Wait: record.DefaultWait, MovedPercent: 100,
		Acts:  map[string]record.Setting{"split": {Mode: record.Off, WeighAt: 2}}, // the role's default
		Scope: []int{7},
	}
	person := "For a person: Run the export's tests on push"
	split := record.Proposal{Do: "split", Issue: 7, Why: "the workflow is a file only a person changes", Into: []record.Child{
		{Title: "Export orders as CSV", Need: "Orders are exported as CSV.", Validation: "- **CSV:** Given orders, When exported, Then a CSV is written.", Scope: "`export.go`", Sources: []string{"export.go"}},
		{Title: person, Need: "The export's tests run on each push.", Validation: "- **On push:** Given a push, When CI runs, Then the export's tests run.", Scope: "Add a test job to `.github/workflows/ci.yml`.", Sources: []string{".github/workflows/ci.yml"}},
	}}
	plan, err := Decide(f, repo, role, cfg, map[int]record.Proposal{0: split}, []int{7}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range plan.Decisions {
		if d.Act.Do != "split" || d.Mode == record.Off {
			continue
		}
		if len(d.Act.Into) != 2 {
			t.Fatalf("the split makes %d issues, want the code part and the person's part", len(d.Act.Into))
		}
		said := record.Offer(d.Act)
		if !strings.Contains(said, `"`+person+`"`) || !strings.Contains(said, "only a person changes") {
			t.Errorf("the issue does not say the person's part and why; it reads: %q", said)
		}
		return
	}
	t.Fatalf("the split of a person's part out of #7 is dropped with `split` off by default: %+v %+v", plan.Decisions, plan.Findings)
}

// Person-only issue, the product owner's act:
// Given an issue whose whole Scope is a CI workflow, `rename` off by the
// role's default,
// When the product owner refines it and retitles it `For a person: …`,
// Then that retitle is not dropped.
func TestPersonOnlyIssueRetitleIsNotDropped(t *testing.T) {
	body := "## Need\n\nThe export's tests run on each push.\n\n## Validation\n\n- **On push:** Given a push, When CI runs, Then the export's tests run.\n\n---\n\n## Scope\n\nAdd a test job to `.github/workflows/ci.yml`.\n"
	f, repo := personPartFixture(t, body)
	cfg := record.Config{
		Level: record.Normal, Wait: record.DefaultWait, MovedPercent: 100,
		Acts:  map[string]record.Setting{"rename": {Mode: record.Off}, "split": {Mode: record.Off, WeighAt: 2}},
		Scope: []int{7},
	}
	retitle := record.Proposal{Do: "rename", Issue: 7, Title: "For a person: Run the export's tests on push", Why: "its whole Scope is a file only a person changes"}
	plan, err := Decide(f, repo, role, cfg, map[int]record.Proposal{0: retitle}, []int{7}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range plan.Decisions {
		if d.Act.Do == "split" && d.Mode != record.Off {
			t.Errorf("a person-only issue is split, want it retitled itself: %+v", d)
		}
	}
	for _, d := range plan.Decisions {
		if d.Act.Do == "rename" && d.Mode != record.Off && strings.HasPrefix(strings.TrimSpace(d.Act.Title), "For a person: ") {
			return
		}
	}
	t.Fatalf("the retitle of a person-only issue is dropped: %+v %+v", plan.Decisions, plan.Findings)
}

// Mention only:
// Given an issue whose Scope names a CI workflow as context, not a change,
// When the product owner refines it and readies it,
// Then it is readied as usual: no split, no retitle asked of it.
func TestScopeNamingAWorkflowAsContextIsReadied(t *testing.T) {
	body := "## Need\n\nThe shop's orders are exported as CSV.\n\n## Validation\n\n- **Export:** Given orders, When exported, Then a CSV is written.\n\n---\n\n## Scope\n\nEdit `export.go`. `.github/workflows/ci.yml` runs its tests already; it stays as it is.\n"
	f, repo := personPartFixture(t, body)
	cfg := record.Config{
		Level: record.Enterprising, Wait: record.DefaultWait, MovedPercent: 100,
		Acts:  map[string]record.Setting{"ready": {Mode: record.Act}},
		Scope: []int{7},
	}
	ready := record.Proposal{Do: "ready", Issue: 7, Why: "the spec is complete"}
	plan, err := Decide(f, repo, role, cfg, map[int]record.Proposal{0: ready}, []int{7}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range plan.Decisions {
		if d.Act.Do == "ready" && d.Mode == record.Act {
			return
		}
	}
	t.Fatalf("an issue naming a workflow only as context is not readied: %+v %+v", plan.Decisions, plan.Findings)
}
