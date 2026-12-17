// Package inspector is the inspector's built-in steps (roles/inspector):
// on a merge request, the findings the project's gates report the change
// adds, triaged by the agent — each explained in the project's words, a
// likely false positive said with why, the fixes put in order — and never
// their verdict: a finding that blocks still blocks (ADR-0049, step 4).
// It reads apart from the verdict, which never waits for it (ADR-0050).
// A finding triaged once is not asked again, by its fingerprint
// (ADR-0013). With no agent, nothing is triaged, and that is said.
package inspector

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/gitrange"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/jsonfile"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/checks/gate"
	"github.com/JN0V/workline/internal/line/issue/inspectmark"
	"github.com/JN0V/workline/internal/runner/contract"
)

// The role joins the engine by name (internal/runner/contract).
func init() {
	contract.Join("inspector", contract.Role{Pre: Pre, Post: Post, Record: &contract.Record{Merge: MergeComment, Into: MergeInto}})
}

const (
	exitNothing = 10 // no question for the agent: the verdict pre wrote is final

	// part is the one part the agent is asked in: the findings to triage.
	part = "triage"

	// warnApart, warnOnly: the input `warn` of a line split from the run
	// apart (ADR-0050): the verdict's run leaves the triage, the run apart
	// is where it reads.
	warnApart = "apart"
	warnOnly  = "only"

	// textMax is the most of one text of the agent's shown or kept.
	textMax = 400
)

// Settings are the role's, as role.yaml and the project set them.
type Settings struct {
	FindingsWeighAt int    `json:"findings-weigh-at"` // new findings a triage usually holds: past it, the agent triages first those that matter most, says what it left; the left asked at the next push
	Renamed         string `json:"-"`                 // the old name of a setting the project still sets: read no more, said
	LinesAround     int    `json:"lines-around"`      // lines of the head's code shown above and below each finding
	ForgeWrites     bool   `json:"forge-writes"`      // on a merge request: the comment, the record in it
	// OutOfRange: a count set out of the range expected, said in the
	// run's findings; the run goes on with the value it reads.
	OutOfRange []verdict.Finding `json:"-"`
}

// Run is what the inspector settles, kept between pre's passes and read
// by post: the findings at the head, the record, what to say.
type Run struct {
	Head     string              `json:"head"`
	Found    []inspectmark.Found `json:"found"`           // every new finding of the gates, triaged or not
	Asked    []string            `json:"asked,omitempty"` // the fingerprints put to the agent this run
	Record   inspectmark.Record  `json:"record"`
	Read     string              `json:"read,omitempty"` // the record as the run read it: the apply merges the comment's with it (#580)
	Local    bool                `json:"local"`          // the record is kept on this machine
	Status   string              `json:"status"`
	Summary  string              `json:"summary"`
	Findings []verdict.Finding   `json:"findings,omitempty"`
	Said     []string            `json:"said,omitempty"` // lines the comment says beside the triage
}

// Pre prepares the triage: the gates' new findings read, those triaged
// before taken from the record, the others put to the agent as one part;
// then, its answer read, the comment and the verdict.
func Pre(runDir, repo string) int {
	s, err := settings(runDir)
	if err != nil {
		return fail(err)
	}
	if os.Getenv("WORKLINE_PARTS") == "answered" {
		return answered(runDir, repo, s)
	}
	return prepare(runDir, repo, s)
}

func prepare(runDir, repo string, s Settings) int {
	switch side := input(runDir, "warn"); side {
	case "", warnOnly:
	case warnApart:
		return final(runDir, verdict.Pass, "the triage reads apart from the verdict, which never waits for it: nothing asked in this run", nil)
	default:
		return fail(fmt.Errorf("input warn %q: %s, the verdict's run, or %s, the run apart", side, warnApart, warnOnly))
	}
	// A draft asks no agent (ADR-0050): the templates give it no gates'
	// result to wait for either.
	if os.Getenv("WORKLINE_AI_WAITS") == "ready" {
		return final(runDir, verdict.Pass, "a draft: the triage waits for it to be marked ready", []verdict.Finding{{Rule: "not-triaged", Level: "warn",
			Message: "the gates' new findings not triaged: a draft, the triage waits for it to be marked ready; they stand as the gates report them"}})
	}
	file := input(runDir, "gates")
	if file == "" {
		return final(runDir, verdict.Pass, "no gate's result reached the inspector: nothing to triage", []verdict.Finding{{Rule: "gates-not-given", Level: "warn",
			Message: "no gate ran before the inspector in the line, nor was the gates' result given (--gates-from): nothing to triage; list the inspector after the gates in `routing:`"}})
	}
	found, said, err := readGates(file)
	if err != nil {
		return final(runDir, verdict.Pass, "the gates' result could not be read: nothing triaged", []verdict.Finding{{Rule: "gates-unread", Level: "warn",
			Message: fmt.Sprintf("the gates' result, %s, could not be read (%v): their findings stand as the gates report them, none triaged", file, err)}})
	}
	head, err := headOf(repo, input(runDir, "range"))
	if err != nil {
		return fail(err)
	}
	run := Run{Head: head, Found: found, Said: said, Status: verdict.Pass, Findings: slices.Clone(s.OutOfRange)}
	if s.Renamed != "" {
		run.Findings = append(run.Findings, verdict.Finding{Rule: "setting-gone", Level: "warn",
			Message: s.Renamed + "; past the number the agent weighs what to triage first, nothing is cut; set the new name in the project's settings"})
	}
	rec, where, local, err := loadRecord(repo, s)
	run.Local = local
	if err != nil {
		// Never read as none in silence: every finding is asked again, and
		// the comment written holds the record anew.
		run.Findings = append(run.Findings, verdict.Finding{Rule: "record-unread", Level: "warn",
			Message: "the record of what was triaged before, " + where + ", could not be read (" + err.Error() + "): every new finding is triaged again"})
		rec = inspectmark.Record{}
	}
	run.Record = rec
	run.Read, _ = rec.Lines(nil, 1<<30)
	var fresh []inspectmark.Found
	t, r := 0, 0
	for i, f := range run.Found {
		if _, ok := rec.Find(f.Fingerprint); ok {
			r++
			run.Found[i].ID = "r" + strconv.Itoa(r)
			continue
		}
		t++
		run.Found[i].ID = "t" + strconv.Itoa(t)
		fresh = append(fresh, run.Found[i])
	}
	switch {
	case len(run.Found) == 0:
		run.Summary = "no new finding of the gates: nobody asked"
		return settled(runDir, s, run)
	case len(fresh) == 0:
		run.Summary = fmt.Sprintf("%d new %s of the gates, each triaged before: nobody asked", len(run.Found), wording.Plural(len(run.Found), "finding", "findings"))
		return settled(runDir, s, run)
	}
	if why := noAgent(); why != "" {
		run.Findings = append(run.Findings, verdict.Finding{Rule: "not-triaged", Level: "warn",
			Message: fmt.Sprintf("%d new %s of the gates not triaged: %s; %s as the gates report %s", len(fresh), wording.Plural(len(fresh), "finding", "findings"), why,
				wording.Plural(len(fresh), "it stands", "they stand"), wording.Plural(len(fresh), "it", "them"))})
		run.Said = append(run.Said, fmt.Sprintf("Not triaged: %d, %s.", len(fresh), why))
		run.Summary = fmt.Sprintf("%d new %s of the gates, %d not triaged: %s", len(run.Found), wording.Plural(len(run.Found), "finding", "findings"), len(fresh), why)
		return settled(runDir, s, run)
	}
	// Every new finding is put to the agent: past findings-weigh-at, it
	// triages first those that matter most and says in a note what it
	// left; the left are asked again at the next push.
	asked := fresh
	if s.FindingsWeighAt > 0 && len(asked) > s.FindingsWeighAt {
		run.Findings = append(run.Findings, verdict.Finding{Rule: "findings-past-weigh-at", Level: "info",
			Message: fmt.Sprintf("%d new findings of the gates, past findings-weigh-at (%d): each put to the agent, which triages first those that matter most", len(asked), s.FindingsWeighAt)})
	}
	for _, f := range asked {
		run.Asked = append(run.Asked, f.Fingerprint)
	}
	dir := filepath.Join(runDir, "in", "parts", part)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "task.md"), []byte(task(repo, s, run, asked)), 0o644); err != nil {
		return fail(err)
	}
	if err := writeJSON(filepath.Join(runDir, "in", "inspector-state.json"), run); err != nil {
		return fail(err)
	}
	return 0
}

// noAgent says why no agent triages, "" when one does.
func noAgent() string {
	if os.Getenv("WORKLINE_AI") == "" || os.Getenv("WORKLINE_AI") == "none" {
		return "no agent (--ai none)"
	}
	return ""
}

// answered reads the agent's triage, keeps each one that reads in the
// record, and settles the comment and the verdict.
func answered(runDir, repo string, s Settings) int {
	var run Run
	if err := jsonfile.Read(filepath.Join(runDir, "in", "inspector-state.json"), &run); err != nil {
		return fail(err)
	}
	dir := filepath.Join(runDir, "in", "parts", part)
	notRead := func(why string) int {
		n := len(run.Asked)
		run.Findings = append(run.Findings, verdict.Finding{Rule: "triage-failed", Level: "warn",
			Message: fmt.Sprintf("the agent's triage %s: the %d new %s asked %s as the gates report %s, asked again at the next push", why, n, wording.Plural(n, "finding", "findings"),
				wording.Plural(n, "stands", "stand"), wording.Plural(n, "it", "them"))})
		run.Said = append(run.Said, fmt.Sprintf("Not triaged: %d, the agent's answer %s.", n, why))
		run.Summary = fmt.Sprintf("%d new %s of the gates, %d not triaged: the agent's answer %s", len(run.Found), wording.Plural(len(run.Found), "finding", "findings"), n, why)
		return settled(runDir, s, run)
	}
	if why, err := os.ReadFile(filepath.Join(dir, "unanswered")); err == nil {
		return notRead("did not read (" + strings.TrimSpace(string(why)) + ")")
	}
	if !exists(filepath.Join(dir, "answer.yaml")) {
		return notRead("was not asked")
	}
	answers, err := intent.Read(filepath.Join(dir, "answer.yaml"))
	if err != nil {
		return notRead(fmt.Sprintf("does not read (%v)", err))
	}
	byID := map[string]inspectmark.Found{}
	for _, f := range run.Found {
		if slices.Contains(run.Asked, f.Fingerprint) || strings.HasPrefix(f.ID, "r") {
			byID[f.ID] = f
		}
	}
	model := triageModel(runDir)
	order := map[string]int{} // fingerprint -> the place the agent gave it
	kept := map[string]bool{} // the ids whose answer was kept: one more is refused
	refuse := func(id, why string) {
		run.Findings = append(run.Findings, verdict.Finding{Rule: "triage-refused", Level: "warn", Where: id, Message: why})
	}
	for _, a := range answers {
		if a.Kind == "note" { // what it left past findings-weigh-at, and why
			if said := strings.TrimSpace(fmt.Sprint(a.Value)); said != "" {
				run.Said = append(run.Said, "The agent left: "+wording.OneLine(said)) // whole: the only trace of what it left
			}
			continue
		}
		m, ok := a.Value.(map[string]any)
		if a.Kind != "triage" || !ok {
			refuse("", fmt.Sprintf("a %s, not a triage: not read", a.Kind))
			continue
		}
		id := strings.TrimSpace(fmt.Sprint(m["finding"]))
		f, known := byID[id]
		switch {
		case !known:
			refuse(id, fmt.Sprintf("names %q, no finding the task gave: not read", id))
			continue
		case kept[id]:
			refuse(id, "answered twice: the first kept")
			continue
		}
		place, placed := number(m["order"])
		if strings.HasPrefix(id, "r") { // triaged before: its place only
			if placed && place > 0 {
				order[f.Fingerprint], kept[id] = place, true
			}
			continue
		}
		t := inspectmark.Triaged{Fingerprint: f.Fingerprint, Gate: f.Gate, Check: f.Check, Tool: f.Tool, Rule: f.Rule, Where: f.Where(), At: run.Head, Model: model,
			Matters: text(m["matters"]), Fix: text(m["fix"]), Why: text(m["why"])}
		fp, _ := m["false-positive"].(bool)
		t.FalsePositive = fp
		switch {
		case t.Matters == "":
			refuse(id, "says not why it matters here (`matters`): not kept, asked again at the next push")
			continue
		case t.FalsePositive && t.Why == "":
			refuse(id, "calls it a likely false positive without saying why (`why`): not kept, asked again at the next push")
			continue
		}
		if !t.FalsePositive {
			t.Why = ""
		}
		kept[id] = true
		if placed && place > 0 {
			order[f.Fingerprint] = place
		}
		run.Record = run.Record.With(t)
	}
	left := 0
	for _, fp := range run.Asked {
		if _, ok := run.Record.Find(fp); !ok {
			left++
		}
	}
	if left > 0 {
		run.Said = append(run.Said, fmt.Sprintf("Not triaged: %d, the agent's answer giving no triage that reads for %s, asked again at the next push.", left, wording.Plural(left, "it", "them")))
	}
	run.Record = run.Record.Ordered(run.Found, order)
	return settled(runDir, s, run)
}

// settled writes what the run proposes — the comment, the record in it —
// and what post reads.
func settled(runDir string, s Settings, run Run) int {
	shown := current(run)
	fps := 0
	for _, t := range shown {
		if t.FalsePositive {
			fps++
		}
	}
	if run.Summary == "" {
		n := len(run.Found)
		run.Summary = fmt.Sprintf("%d new %s of the gates, %d triaged", n, wording.Plural(n, "finding", "findings"), len(shown))
		if before := len(shown) - countNew(run, shown); before > 0 {
			run.Summary += fmt.Sprintf(" (%d before)", before)
		}
		if left := n - len(shown); left > 0 {
			run.Summary += fmt.Sprintf(", %d not", left)
		}
	}
	if len(shown) > 0 {
		run.Summary += fmt.Sprintf("; %d likely %s", fps, wording.Plural(fps, "a false positive", "false positives"))
		run.Summary += fmt.Sprintf("; fix first: %s (%s)", shown[0].Where, shown[0].RuleName())
	}
	run.Summary += "; the gates' verdict stands"
	for i, t := range shown {
		msg := fmt.Sprintf("fix %d of %d, %s: %s", i+1, len(shown), t.RuleName(), sentence(t.Matters))
		if t.FalsePositive {
			msg = fmt.Sprintf("fix %d of %d, %s: likely a false positive: %s %s", i+1, len(shown), t.RuleName(), sentence(t.Why), sentence(t.Matters))
		}
		if t.Fix != "" {
			msg += " Fix: " + sentence(t.Fix)
		}
		run.Findings = append(run.Findings, verdict.Finding{Rule: "triage", Level: "warn", Where: t.Where, Message: msg})
	}
	var fallback []intent.Intention
	if !run.Local {
		body := comment(run, shown)
		// Nothing triaged to show: only a comment an earlier push left is
		// edited, never one opened to say nothing. With the record the run
		// read, which the apply merges with the one the comment holds by
		// then, a run applied since having written it (#580).
		value := map[string]any{"sticky": inspectmark.StickyKey, "body": body, "read": run.Read}
		if len(shown) == 0 {
			value["update-only"] = true
		}
		fallback = append(fallback, intent.Intention{Kind: "comment", Value: value})
	}
	if err := intent.Write(filepath.Join(runDir, "in", "fallback.yaml"), fallback); err != nil {
		return fail(err)
	}
	if err := writeJSON(filepath.Join(runDir, "in", "inspector.json"), run); err != nil {
		return fail(err)
	}
	return 0
}

// current are the record's triages of the findings at the head, in the
// order to fix them, each at its place there.
func current(run Run) []inspectmark.Triaged {
	var out []inspectmark.Triaged
	for _, f := range run.Found {
		if t, ok := run.Record.Find(f.Fingerprint); ok {
			t.Where = f.Where()
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return rank(out[a]) < rank(out[b]) })
	return out
}

// rank is a triage's place; none given, after those given.
func rank(t inspectmark.Triaged) int {
	if t.Order > 0 {
		return t.Order
	}
	return 1 << 30
}

// countNew is how many of the triages shown this run made.
func countNew(run Run, shown []inspectmark.Triaged) int {
	n := 0
	for _, t := range shown {
		if slices.Contains(run.Asked, t.Fingerprint) {
			n++
		}
	}
	return n
}

// Post writes the verdict pre settled, always a pass: the triage never
// holds a merge request, the gates' verdict is the line's. On a machine,
// it keeps the record there.
func Post(runDir, repo string) int {
	var run Run
	if err := jsonfile.Read(filepath.Join(runDir, "in", "inspector.json"), &run); err != nil {
		return fail(err)
	}
	if run.Local {
		if err := saveLocal(repo, run.Record); err != nil {
			return fail(err)
		}
	}
	if err := writeJSON(filepath.Join(runDir, "out", "inspector.json"), run); err != nil {
		return fail(err)
	}
	if err := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &verdict.Verdict{Status: verdict.Pass, Summary: run.Summary, Findings: run.Findings, Final: true}); err != nil {
		return fail(err)
	}
	return 0
}

// readGates reads the gates' result, a line's as `--gates-only --json`
// prints it: each gate step's new findings, once each by fingerprint. A
// check whose fix is a command, a formatter's, is said, not triaged: its
// fix is that command (gates.md).
func readGates(file string) ([]inspectmark.Found, []string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	var r struct {
		Steps []struct {
			Name string      `json:"name"`
			New  *gate.Added `json:"new"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, nil, err
	}
	var out []inspectmark.Found
	var said []string
	seen := map[string]bool{}
	for _, st := range r.Steps {
		name, isGate := strings.CutPrefix(st.Name, "gate:")
		if !isGate || st.New == nil {
			continue
		}
		fixes := map[string]string{}
		for _, c := range st.New.Checks {
			if c.Fix != "" && c.New > 0 {
				fixes[c.ID] = c.Fix
				said = append(said, fmt.Sprintf("Not triaged: `%s`'s %d new %s, its fix a command: `%s`.", wording.OneLine(c.ID), c.New, wording.Plural(c.New, "finding", "findings"), wording.OneLine(c.Fix)))
			}
		}
		for _, f := range st.New.Findings {
			if fixes[f.Check] != "" || f.Fingerprint == "" || seen[f.Fingerprint] {
				continue
			}
			seen[f.Fingerprint] = true
			out = append(out, inspectmark.Found{Gate: name, Check: f.Check, Tool: f.Tool, Rule: f.Rule, Level: f.Level, Path: f.Path, Line: f.Line, Message: f.Message, Fingerprint: f.Fingerprint})
		}
	}
	return out, said, nil
}

// headOf is the commit the range judges, else HEAD's.
func headOf(repo, rng string) (string, error) {
	head := "HEAD"
	if rng != "" {
		head = gitrange.Head(rng)
	}
	out, err := gitcmd.Output(repo, "rev-parse", "--verify", head+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("the head %s: %v", head, err)
	}
	return strings.TrimSpace(out), nil
}

// triageModel is the model that wrote the triage, as the engine kept its
// call (out/calls.jsonl).
func triageModel(runDir string) string {
	f, err := os.Open(filepath.Join(runDir, "out", "calls.jsonl"))
	if err != nil {
		return ""
	}
	defer f.Close()
	model := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, math.MaxInt) // a call's line of any length: memory its only bound
	for sc.Scan() {
		var c struct {
			For   string `json:"for"`
			Model string `json:"model"`
			Agent string `json:"agent"`
		}
		if json.Unmarshal(sc.Bytes(), &c) == nil && c.For == part {
			model = c.Model
			if model == "" {
				model = c.Agent
			}
		}
	}
	return model
}

// final ends the run with no question: the verdict is the one written
// here, always a pass.
func final(runDir, status, summary string, findings []verdict.Finding) int {
	if err := verdict.Write(filepath.Join(runDir, "out", "verdict.yaml"), &verdict.Verdict{Status: status, Summary: summary, Findings: findings}); err != nil {
		return fail(err)
	}
	return exitNothing
}

func settings(runDir string) (Settings, error) {
	s := Settings{FindingsWeighAt: 20, LinesAround: 8, ForgeWrites: true}
	data, err := os.ReadFile(filepath.Join(runDir, "in", "settings.json"))
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("settings: %w", err)
	}
	var set map[string]json.RawMessage
	if json.Unmarshal(data, &set) == nil && set["findings-max"] != nil {
		s.Renamed = "renamed, the old name read no more: `findings-max` is now `findings-weigh-at`"
	}
	if s.FindingsWeighAt < 0 {
		return s, fmt.Errorf("settings: findings-weigh-at: %d is below 0 (0: no number told)", s.FindingsWeighAt)
	}
	// lines-around out of 0 to 50 is said, never a refusal: above, as set,
	// a longer task with it; below 0, 0, the finding's line alone.
	switch {
	case s.LinesAround < 0:
		s.OutOfRange = append(s.OutOfRange, verdict.Finding{Rule: "setting-out-of-range", Level: "warn",
			Message: fmt.Sprintf("lines-around: %d is below 0, the least it can run with: the triage runs with 0, each finding's line alone", s.LinesAround)})
		s.LinesAround = 0
	case s.LinesAround > 50:
		s.OutOfRange = append(s.OutOfRange, verdict.Finding{Rule: "setting-out-of-range", Level: "warn",
			Message: fmt.Sprintf("lines-around: %d is past the 0 to 50 expected: the triage runs with %d, as set, each finding's code a longer read for the agent", s.LinesAround, s.LinesAround)})
	}
	return s, nil
}

func input(runDir, name string) string {
	data, _ := os.ReadFile(filepath.Join(runDir, "in", "input", name))
	return strings.TrimSpace(string(data))
}

// text is an answer's text as shown and kept: one line, cut.
func text(v any) string {
	s, _ := v.(string)
	s = wording.OneLine(s)
	if len(s) > textMax {
		s = strings.ToValidUTF8(s[:textMax], "") + "…"
	}
	return s
}

// number reads an integer an answer gave, as YAML reads it.
func number(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), n == float64(int(n))
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	}
	return 0, false
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "inspector:", err)
	return 99
}
