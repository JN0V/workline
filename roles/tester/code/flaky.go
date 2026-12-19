package tester

// A new test red in one run of two on the head is flaky: two runs are a
// count, not a cause, and the count alone never blocks a merge. The
// judge weighs the cause from the raw facts (the run it was red in, what
// its report or the run's output says, the change beside it), as it
// does a frozen test not found under its name (renamed.go): the change's
// defect (its code races, its test leaves state a next run trips on)
// blocks, the reason said; not the change's (the machine, the network,
// the runner) warns, said; unsure, no answer or no agent warns, for a
// person to read. Each is written on the pull request (greenEnd).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/mask"
	"github.com/JN0V/workline/internal/base/verdict"
	"go.yaml.in/yaml/v3"
)

// flakyKey is the folder pre asks the judge in (in/judge/<key>).
const flakyKey = "flaky-tests"

// flaky is what the judge reads of the new tests red in one run of two,
// and the proof's verdict kept while it reads.
type flaky struct {
	Findings []verdict.Finding `json:"findings"` // each test-flaky, as judge gave it, no level
	Facts    string            `json:"facts"`
	Verdict  verdict.Verdict   `json:"verdict"`
	Matched  map[string]string `json:"matched,omitempty"` // as renamed's, when no rename is asked beside
	Cut      string            `json:"cut,omitempty"`     // the change past what the judge reads, said once it is asked
}

// flakyFacts is what the judge reads, raw: each flaky test, the run it
// was red in and what that run said of it, then the change, masked and
// clipped; a clip is kept in fl.Cut, said to the person when the judge
// reads it.
func flakyFacts(repo, mb string, runs []ran, fl *flaky) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## The new tests red in one run of %d on the head\n\n"+
		"The runs are one after the other, in one fresh checkout of the head: what one run leaves there, the next finds.\n", len(runs))
	for _, f := range fl.Findings {
		fmt.Fprintf(&b, "\n### `%s`\n\n", f.Where)
		for i, r := range runs {
			res, ok := r.results[f.Where]
			switch {
			case !ok:
				fmt.Fprintf(&b, "- run %d: not in its report\n", i+1)
			case res == passed:
				fmt.Fprintf(&b, "- run %d: passed\n", i+1)
			default:
				fmt.Fprintf(&b, "- run %d: red: %s\n", i+1, failingLine(r, f.Where, r.output, ""))
			}
		}
	}
	diff, err := gitcmd.Output(repo, "diff", "--no-color", mb, "HEAD", "--", ".")
	if err != nil {
		diff = "(the diff could not be read: " + err.Error() + ")"
	}
	diff = mask.Mask(diff)
	if n := utf8.RuneCountInString(diff); n > renameDiffMax {
		fl.Cut = fmt.Sprintf("the change given to the tester's judge weighing a flaky test is cut from %d to %d characters, a cap no setting changes: its cause may lie past the cut", n, renameDiffMax)
	}
	fmt.Fprintf(&b, "\n## The change, its tests in it\n\n```diff\n%s\n```\n", strings.TrimRight(clipRunes(diff, renameDiffMax), "\n"))
	return b.String()
}

// flakyQuestion is what the judge is asked.
const flakyQuestion = "A test the change brings was red in one run of the head and green in the other. " +
	"Is the cause the change's own defect, in its code or in its test (a race, an order or a state left by a run before that it depends on, " +
	"a clock or a random value it does not fix), so that it would fail for a person too? " +
	"Or is it not the change's (the machine, the network, the runner, a test the change does not touch)?"

// ask keeps the proof and writes the judge's question, for the engine
// to put and pre to run again with its answer.
func (fl *flaky) ask(runDir string) error {
	dir := filepath.Join(runDir, "in", "judge", flakyKey)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Said to the person too, not to the judge alone.
	if err := verdict.SayCut(runDir, fl.Cut); err != nil {
		return err
	}
	data, err := json.Marshal(fl)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), data, 0o644); err != nil {
		return err
	}
	m := fl.Facts + "\n## How to answer\n\nNo read is served: answer from these facts. Your answer is one note: " +
		"yes, the change's defect, naming it in its code or test; no, not the change's, naming the cause; or unsure, when you cannot tell:\n\n" +
		"- note: \"yes: `TestSave` writes `out.txt` and never removes it; the second run finds it and fails.\"\n" +
		"- note: \"no: the red run timed out reaching the network; the test and the code it calls do not.\"\n" +
		"- note: \"unsure: the red run says only `exit status 1`, and the change shows no shared state.\"\n"
	q, _ := json.Marshal(map[string]any{"question": flakyQuestion, "material": m, "reads": true}) // reads: so unsure is an answer
	return os.WriteFile(filepath.Join(dir, "question.yaml"), q, 0o644)
}

// flakyAnswered is v (the kept verdict and matches when have is false)
// with each flaky test settled by the judge's answer, pre run again;
// have when no question was kept.
func flakyAnswered(runDir string, v verdict.Verdict, matched map[string]string, have bool) (verdict.Verdict, map[string]string, bool, error) {
	dir := filepath.Join(runDir, "in", "judge", flakyKey)
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if os.IsNotExist(err) {
		return v, matched, have, nil
	} else if err != nil {
		return v, matched, have, err
	}
	var fl flaky
	if err := json.Unmarshal(data, &fl); err != nil {
		return v, matched, have, fmt.Errorf("the green proof kept for its judge cannot be read: %w", err)
	}
	if !have {
		v, matched = fl.Verdict, fl.Matched
	}
	var a redAnswer
	data, err = os.ReadFile(filepath.Join(dir, "answer.yaml"))
	if err == nil {
		err = yaml.Unmarshal(data, &a)
	}
	who := fmt.Sprintf("independence: %s, %s", a.Level, a.Model)
	switch {
	case err != nil:
		return fl.unweighed(v, "the judge gave no answer"), matched, true, nil
	case a.Error != "":
		return fl.unweighed(v, "the judge did not answer: "+a.Error), matched, true, nil
	case len(a.Reads) > 0:
		return fl.unweighed(v, "the judge asked to read, and no read is served"), matched, true, nil
	case a.Unsure:
		return fl.unweighed(v, "the judge cannot tell"+said(a.Why)), matched, true, nil
	case a.Yes == nil:
		return fl.unweighed(v, "the judge said neither yes, no nor unsure"), matched, true, nil
	case *a.Yes:
		v.Findings = clone(v.Findings)
		for _, f := range fl.Findings {
			f.Message += "; the judge weighs the cause the change's: " + a.Why + " (" + who + ")"
			v.Findings = append(v.Findings, f)
		}
		return settled(v), matched, true, nil
	}
	v.Findings = clone(v.Findings)
	for _, f := range fl.Findings {
		f.Level = "warn"
		f.Message += "; the judge weighs the cause not the change's: " + a.Why + " (" + who + "): said, not blocking"
		v.Findings = append(v.Findings, f)
	}
	v.Summary += ", a new test flaky, not the change's"
	return settled(v), matched, true, nil
}

// unweighed is v with each flaky test said, its cause not weighed (why):
// a person reads it; the count of runs alone never blocks.
func (fl *flaky) unweighed(v verdict.Verdict, why string) verdict.Verdict {
	v.Findings = clone(v.Findings)
	for _, f := range fl.Findings {
		f.Level = "warn"
		f.Message += "; its cause is not weighed (" + why + "): a person reads it, the count of runs alone does not block"
		v.Findings = append(v.Findings, f)
	}
	v.Summary += ", a new test flaky, its cause not weighed"
	return settled(v)
}
