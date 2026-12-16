package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
)

// The tester's second reader (#2326), a role's that sets `second-reader`:
// between the tester's first answer and its proof, a reader asks of each
// test the cheapest wrong change to the code it would still pass on; when it names one, the tester answers
// once more, and that answer is the one proved, no third round. It reads
// only: the tester's read tree, with read tools alone (claude: Read, Glob,
// Grep, no shell), or its task alone. With no agent nothing is asked, it
// no more than the tester.
const (
	// secondReaderFacet is the reader's prompt, among the role's.
	secondReaderFacet = "second-reader.md"
	// secondReaderDir is where its call runs, in the tester's run.
	secondReaderDir = "second-reader"
	// secondReaderKept is the first answer, kept when the reader objects:
	// given back to the tester as its last refused answer is.
	secondReaderKept = "refused-0"
	// objectionWord opens each note of the reader's that objects; its
	// answer is `NO OBJECTION` when no cheap wrong change passes.
	objectionWord = "OBJECTION"
)

// secondReaderRole is the role the second reader runs as: the tester's,
// read with its own prompt, a note its only answer, no skill, and the
// role's rules last, never a kind of task's own (ForTask).
func secondReaderRole(r *role.Role) role.Role {
	reader := *r
	reader.InstructionFacet, reader.PolicyFacet = secondReaderFacet, ""
	reader.Intentions, reader.TaskIntentions = []string{"note"}, nil
	reader.Context.Skills = nil
	return reader
}

// readsSecond says whether this answer is read by the second reader: a
// role's whose `second-reader` is set (the tester's), its writing task,
// on an issue or its moment, its first answer of the run that reads and
// holds a patch (a test). One that could not be read, asked
// again, leaves the reader to the answer that follows; once asked, it is
// asked no more this run.
func readsSecond(r *role.Role, o Options, runDir string, res *Result) bool {
	if !r.SecondReader || (o.Event != "issue" && o.Event != "schedule") || taskKind(runDir) != "" || res.readSecond {
		return false
	}
	in, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	return err == nil && slices.ContainsFunc(in, func(i intent.Intention) bool { return i.Kind == "patch" })
}

// secondRead asks the second reader of the answer in runDir and, when it
// objects, the tester once more, told the objection: that second answer
// is the one post proves. The reader's call failing, or the second
// answer, keeps the first as it is, as the measured arm did: each call
// recorded, a failed one with why (out/calls.jsonl), and why the reader
// was not read, or the second answer, written with the reader's run
// (second-reader/out/not-read.txt). No finding: the issue adds no rule
// code (#2326).
func secondRead(ag agent.Agent, req agent.Request, runDir string, res *Result) error {
	out := filepath.Join(runDir, "out")
	res.readSecond = true
	objection, why, other := readSecond(ag, req, runDir, res)
	if other != "" {
		// A note of its that objects to nothing it names: taken for no
		// objection, as before, but said, never in silence (#2326).
		secondNotRead(runDir, "the tester's second reader's note neither objected (opening on `OBJECTION:`) nor said `NO OBJECTION`: "+
			strconv.Quote(agent.Clip(other, 200))+"; taken for no objection, its first answer is proved as it is")
	}
	if why != "" {
		// Not read: the first answer is proved as it is, and the run
		// records why, never silently (#2326).
		secondNotRead(runDir, "the tester's second reader did not read its tests: "+why+"; its first answer is proved as it is")
		return nil
	}
	if objection == "" {
		return nil
	}
	fb := "- second-reader: " + strings.ReplaceAll(objection, "\n", "\n  ") + "\n\n" +
		"A second reader read your answer: each objection names a change to the code that would leave a test green without doing what its scenario says. " +
		"For each: tighten the test, its setup or its assertion, so that it fails on that change; or keep it, and say in a `note` why the objection does not hold. " +
		"Change nothing else. This answer is your last: no second reader reads it.\n"
	if err := readyNextAsk(runDir, fb, secondReaderKept); err != nil {
		return err
	}
	err := callAgent(ag, req, taskKind(runDir), runDir, res)
	if err == nil {
		if _, err = intent.Read(filepath.Join(out, "intentions.yaml")); err == nil {
			return nil
		}
	}
	secondNotRead(runDir, "the tester's answer to its second reader could not be had: "+err.Error()+"; its first answer is proved as it is")
	// The second answer failed or does not read: the first stands, told
	// to no later ask as refused.
	_ = os.Rename(filepath.Join(out, secondReaderKept+".yaml"), filepath.Join(out, "intentions.yaml"))
	_ = os.Rename(filepath.Join(out, secondReaderKept+"-answer.txt"), filepath.Join(out, "agent-answer.txt"))
	_ = os.Remove(filepath.Join(out, "feedback.md"))
	return nil
}

// secondNotRead records with the reader's run why its reading was not
// had, the first answer proved as it is: in the run's files, and in the
// log on CI.
func secondNotRead(runDir, why string) {
	phase("tester", why)
	_ = os.WriteFile(filepath.Join(runDir, secondReaderDir, "out", "not-read.txt"), []byte(why+"\n"), 0o644)
}

// readSecond asks the second reader of the tester's answer in runDir:
// its objection, "" when it has none; why it could not be asked, or its
// answer read, when it was not; other, a note of its that neither
// objects nor says NO OBJECTION, when it objects to nothing.
func readSecond(ag agent.Agent, req agent.Request, runDir string, res *Result) (objection, why, other string) {
	dir := filepath.Join(runDir, secondReaderDir)
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return "", err.Error(), ""
		}
	}
	task, err := os.ReadFile(filepath.Join(runDir, "in", "task.md"))
	if err != nil {
		return "", err.Error(), ""
	}
	answer, err := os.ReadFile(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		return "", err.Error(), ""
	}
	// It reads the project where the tester did, read tools alone; none
	// given, its task is all it reads.
	if tree := agent.ReadTree(runDir); tree != "" {
		if err := os.WriteFile(agent.TreeAt(dir, agent.ReadTreeDir), []byte(tree+"\n"), 0o644); err != nil {
			return "", err.Error(), ""
		}
	}
	reader := secondReaderRole(req.Role)
	rreq := req
	rreq.RunDir, rreq.Role, rreq.ReadOnly = dir, &reader, true
	// A task cut to the budget says so in itself, where it was cut, and
	// in the log on CI.
	cut, err := writeReaderTask(rreq, string(task), string(answer))
	if err != nil {
		return "", err.Error(), ""
	}
	if cut != "" {
		phase("tester", cut)
	}
	// An answer that cannot be read, prose in place of its list, is asked
	// again once, told why; read neither time, it is said, never taken
	// for no objection (#2326).
	var unread string
	for ask := 1; ask <= 2; ask++ {
		if ask == 2 {
			if err := readyNextAsk(dir, readerAgain(unread), secondReaderKept); err != nil {
				return "", err.Error(), ""
			}
			// The feedback is in its prompt now: the task cut again to fit.
			if cut, err = writeReaderTask(rreq, string(task), string(answer)); err != nil {
				return "", err.Error(), ""
			}
			if cut != "" {
				phase("tester", cut)
			}
		}
		err := callAgent(ag, rreq, "second-reader", runDir, res)
		if err != nil && !errors.Is(err, agent.ErrInvalidOutput) {
			return "", "its call failed: " + err.Error(), ""
		}
		objection, unread = "", "its answer was no YAML list: "+fmt.Sprint(err)
		if err == nil {
			objection, other, unread = readerAnswer(filepath.Join(dir, "out", "intentions.yaml"))
		}
		if unread == "" {
			return objection, "", other
		}
		if ask == 1 {
			phase("tester", "the tester's second reader's answer could not be read ("+unread+"): asked again once")
		}
	}
	return "", "its answer could not be read, asked twice: " + unread + " (second-reader/out/" + secondReaderKept + "-answer.txt, second-reader/out/agent-answer.txt)", ""
}

// readerAgain is what the second reader is told when its answer could not
// be read: why, and the answer its prompt asks.
func readerAgain(why string) string {
	return "- agent-invalid-output: " + why + "\n\nYour answer could not be read, so it objected to nothing. " +
		"Answer with one `note` and nothing else, no prose around it: `- note: NO OBJECTION`, " +
		"or `- note: |` then, on the lines below, `OBJECTION:` and your objections. " + agent.BlockScalars + "\n"
}

// readerAnswer reads the second reader's answer at path: its objections,
// "" when it has none; other, a note that neither objects (opening on
// OBJECTION) nor says NO OBJECTION, when none objects; why it could not
// be read, an answer that is no list of proposals, "" when it was.
func readerAnswer(path string) (objection, other, unread string) {
	in, err := intent.Read(path)
	if err != nil {
		return "", "", "its answer was no YAML list: " + err.Error()
	}
	var notes []string
	none := false
	for _, i := range in {
		if i.Kind != "note" {
			continue
		}
		n := strings.TrimSpace(noteOf(i.Value))
		switch u := strings.ToUpper(n); {
		case strings.HasPrefix(u, "NO "+objectionWord):
			none = true
		case strings.HasPrefix(u, objectionWord):
			notes = append(notes, n)
		default:
			other = n
		}
	}
	if len(notes) > 0 || none {
		other = ""
	}
	return strings.Join(notes, "\n"), other, ""
}

// readerTask is the second reader's task: the tester's, then its answer,
// its tests whole.
func readerTask(task, answer string) string {
	return "# The tester's task\n\nWhat the tester was asked: the issue, its scenarios and the code; its words to the tester are not yours.\n\n" +
		task + "\n\n# The tester's answer\n\nIts tests, each patch a test file, each covers entry the scenario a test checks:\n\n````yaml\n" +
		strings.TrimRight(answer, "\n") + "\n````\n"
}

// readerCutNote closes the tester's task where it was cut for the reader.
const readerCutNote = "\n\n(cut here: the rest of the tester's task, the code it was given, is over the context budget; read the code in the project)\n"

// writeReaderTask writes the second reader's task in rreq's run. The
// tester's task fitted the role's context budget, its answer and the
// reader's prompt added to it may not: the tester's task is then cut
// from its end, where the code it was given lies, the issue and its
// scenarios first, and the answer kept whole, so the reader's call is never
// refused for its size alone (#2326). cut says what was cut, "" when
// nothing was; an error, a task that does not fit even cut whole.
func writeReaderTask(rreq agent.Request, task, answer string) (cut string, err error) {
	file := filepath.Join(rreq.RunDir, "in", "task.md")
	text := readerTask(task, answer)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		return "", err
	}
	budget := rreq.Role.Context.Budget
	if budget <= 0 {
		return "", nil
	}
	// The prompt as it would be, measured whole, and what the budget
	// holds of it in characters (agent.Tokens, inverted).
	measured := rreq
	measured.Role = unbudgeted(rreq.Role)
	system, user, err := agent.Prompt(measured)
	if err != nil {
		return "", nil // refused for another reason than its size: said by the call
	}
	fits := (budget-711)*100/82 - 1
	over := len(system) + len(user) - fits
	if over <= 0 {
		return "", nil
	}
	whole := len(text)
	keep := len(task) - over - len(readerCutNote)
	if keep <= 0 {
		return "", fmt.Errorf("%w: about %d tokens, over the role's budget of %d even with no word of the tester's task: its answer alone is too long", agent.ErrOverBudget, agent.Tokens(len(system)+len(user)-len(task)), budget)
	}
	// Cut on a line's end, a rune never split.
	kept := task[:keep]
	if i := strings.LastIndexByte(kept, '\n'); i > 0 {
		kept = kept[:i]
	}
	text = readerTask(kept+readerCutNote, answer)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("the second reader's task was over the tester's context budget (%d characters, the tester's task and its answer): "+
		"the tester's task cut from its end to its first %d of %d characters, the answer whole; a reader with read tools reads the rest in the project", whole, len(kept), len(task)), nil
}

// unbudgeted is r without a context budget: its prompt measured, never
// refused.
func unbudgeted(r *role.Role) *role.Role {
	c := *r
	c.Context.Budget = 0
	return &c
}

// noteOf is a note's text: the value itself, or its text.
func noteOf(v any) string {
	if m, ok := v.(map[string]any); ok {
		t, _ := m["text"].(string)
		return t
	}
	t, _ := v.(string)
	return t
}
