package acts

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// decideOne decides one act on #7 of the fixture whose body is body, the
// config cfg, and gives its decision and the plan's findings joined.
func decideOne(t *testing.T, body string, cfg record.Config, c record.Proposal) (Decision, string) {
	t.Helper()
	f, repo := personPartFixture(t, body)
	cfg.Wait, cfg.MovedPercent, cfg.Scope = record.DefaultWait, 100, []int{7}
	plan, err := Decide(f, repo, role, cfg, map[int]record.Proposal{0: c}, []int{7}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, x := range plan.Findings {
		said = append(said, x.Rule+": "+x.Message)
	}
	for _, d := range plan.Decisions {
		if d.Act.Do == c.Do {
			return d, strings.Join(said, "\n")
		}
	}
	t.Fatalf("no decision on the %s: %+v", c.Do, plan.Decisions)
	return Decision{}, ""
}

// personsSplitOf is a split of #7 into its code part and parts.
func personsSplitOf(parts ...record.Child) record.Proposal {
	return record.Proposal{Do: "split", Issue: 7, Why: "the workflow is a file only a person changes", Into: append([]record.Child{
		{Title: "Export orders as CSV", Need: "Orders are exported.", Validation: "- **CSV:** Given orders, When exported, Then a CSV is written.", Scope: "`export.go`", Sources: []string{"export.go"}},
	}, parts...)}
}

// personsChild is a `For a person: …` part naming sources.
func personsChild(title string, sources ...string) record.Child {
	return record.Child{Title: "For a person: " + title, Need: "Tests run on push.", Validation: "- **On push:** Given a push, When CI runs, Then the tests run.", Scope: "The test job.", Sources: sources}
}

// The engine holds the role to the files (#2186): a person's part, or a
// retitled issue, names only files only a person changes; a split of
// person's parts alone makes no parent.
func TestPersonsPartChecked(t *testing.T) {
	off := record.Config{Level: record.Normal, Acts: map[string]record.Setting{"split": {Mode: record.Off, WeighAt: 2}, "rename": {Mode: record.Off}}}
	d, said := decideOne(t, personPartBody, off, personsSplitOf(personsChild("Run the tests on push", ".github/workflows/ci.yml", "export.go")))
	if d.Mode != record.Off || !strings.Contains(said, "person-part") || !strings.Contains(said, "`export.go`") {
		t.Errorf("a person's part naming code is kept: %+v\n%s", d.Mode, said)
	}
	all := record.Proposal{Do: "split", Issue: 7, Why: "only a person", Into: []record.Child{personsChild("One", ".github/workflows/ci.yml"), personsChild("Two", ".github/workflows/ci.yml")}}
	if d, said := decideOne(t, personPartBody, off, all); d.Mode != record.Off || !strings.Contains(said, "person-split") {
		t.Errorf("a split into person's parts alone is kept: %+v\n%s", d.Mode, said)
	}
	retitle := record.Proposal{Do: "rename", Issue: 7, Title: "For a person: Export and test it", Why: "a workflow"}
	if d, said := decideOne(t, personPartBody, off, retitle); d.Mode != record.Off || !strings.Contains(said, "person-rename") {
		t.Errorf("an issue whose Scope names code besides is retitled for a person: %+v\n%s", d.Mode, said)
	}
	newFile := "## Need\n\nTested on push.\n\n## Validation\n\n- **On push:** Given a push, When CI runs, Then the tests run.\n\n---\n\n## Scope\n\nAdd `export_check.go`, and a job to `.github/workflows/ci.yml`.\n"
	if d, said := decideOne(t, newFile, off, retitle); d.Mode != record.Off || !strings.Contains(said, "export_check.go") {
		t.Errorf("an issue whose Scope adds a file of code is retitled for a person: %+v\n%s", d.Mode, said)
	}
	plain := record.Proposal{Do: "rename", Issue: 7, Title: "Export orders and test them", Why: "clearer"}
	if d, _ := decideOne(t, personPartBody, off, plain); d.Mode != record.Off {
		t.Errorf("a rename with no person's title is on with `rename` off: %+v", d.Mode)
	}
}

// At cautious, a person's part is proposed, not split alone; where the
// project set `split` off itself, it is dropped, as a person-asked split.
func TestPersonsSplitHeld(t *testing.T) {
	split := personsSplitOf(personsChild("Run the tests on push", ".github/workflows/ci.yml"))
	cautious := record.Config{Level: "cautious", Acts: map[string]record.Setting{"split": {Mode: record.Off, WeighAt: 2}}}
	if d, said := decideOne(t, personPartBody, cautious, split); d.Mode != record.Propose {
		t.Errorf("at cautious, the person's split is %s, want proposed\n%s", d.Mode, said)
	}
	normal := record.Config{Level: record.Normal, Acts: map[string]record.Setting{"split": {Mode: record.Off, WeighAt: 2}}}
	if d, said := decideOne(t, personPartBody, normal, split); d.Mode != record.Act {
		t.Errorf("at normal, the person's split is %s, want done\n%s", d.Mode, said)
	}
	set := record.Config{Level: record.Normal, Acts: map[string]record.Setting{"split": {Mode: record.Off}}, ModeSet: []string{"split"}}
	if d, _ := decideOne(t, personPartBody, set, split); d.Mode != record.Off {
		t.Errorf("the project set `split` off itself, and the person's split is %s", d.Mode)
	}
}
