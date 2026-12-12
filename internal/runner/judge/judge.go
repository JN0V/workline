// Package judge asks an agent one yes-or-no question on what a role
// produced, at the best independence available from the agent that produced
// it (ADR-0005): another provider, another model of it, or the same model in
// a context of its own. The engine asks it when a role's judge step has a
// question no check can answer; the evaluation, to grade. A judge asked so
// (AskReading) may first ask to read code, and answer unsure (ADR-0045).
package judge

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/judgemark"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// readingIntentions are what a judge that may read answers with, besides
// its note: its reads, and the quote a no rests on.
var readingIntentions = []string{"read", "quote"}

// Ask puts question and material to the agent spec names, in a run folder of
// its own, as the judge role.
func Ask(spec string, judgeRole *role.Role, question, material string) (judgemark.Answer, error) {
	return ask(spec, judgeRole, question, material, asNote)
}

// AskVerdict puts a question whose verdict is read from the answer's last
// line, `VERDICT: yes` or `VERDICT: no`, never from the note's first word:
// words before the note do not lose it. An answer with no such line is
// refused. The question asks for the line; the judge's facets stay as
// they are.
func AskVerdict(spec string, judgeRole *role.Role, question, material string) (judgemark.Answer, error) {
	return ask(spec, judgeRole, question+"\n\n"+verdictLineAsk, material, asVerdictLine)
}

// verdictLineAsk is what AskVerdict adds to its question.
const verdictLineAsk = "After your note, end your answer with one last line of its own, outside the YAML: `VERDICT: yes` or `VERDICT: no`, as your note says."

// AskReading puts a question whose judge may read before it answers
// (ADR-0045): it answers a note — yes, no or unsure — or asks to read, and
// quotes the lines a no rests on. The question says what it may still read.
func AskReading(spec string, judgeRole *role.Role, question, material string) (judgemark.Answer, error) {
	return ask(spec, readingRole(judgeRole), question, material, asReading)
}

// form is how a judge's answer is read.
type form int

const (
	asNote        form = iota // its note's first word
	asReading                 // its note, its reads and its quote (AskReading)
	asVerdictLine             // its last line (AskVerdict)
)

// readingRole is the judge as a question that lets it read asks it: its
// facets as they are, its output contract showing reads and a quote too.
// How to answer so is the question's to say, never the facets': every
// other judge's prompt stays as it was.
func readingRole(judgeRole *role.Role) *role.Role {
	reading := *judgeRole
	reading.Intentions = append(slices.Clone(judgeRole.Intentions), readingIntentions...)
	return &reading
}

// writeTask writes what a judge is asked: the question, then its material.
func writeTask(dir, question, material string) error {
	task := fmt.Sprintf("## Question\n\n%s\n\n%s\n", question, material)
	return os.WriteFile(filepath.Join(dir, "in", "task.md"), []byte(task), 0o644)
}

func ask(spec string, judgeRole *role.Role, question, material string, f form) (judgemark.Answer, error) {
	ag, err := agent.Parse(spec)
	if err != nil {
		return judgemark.Answer{}, err
	}
	if ag == nil {
		return judgemark.Answer{}, errors.New("no agent to judge with")
	}
	dir, err := os.MkdirTemp("", "workline-judge-")
	if err != nil {
		return judgemark.Answer{}, err
	}
	defer os.RemoveAll(dir)
	os.MkdirAll(filepath.Join(dir, "in"), 0o755)
	os.MkdirAll(filepath.Join(dir, "out"), 0o755)
	if err := writeTask(dir, question, material); err != nil {
		return judgemark.Answer{}, err
	}
	start := time.Now()
	call, err := ag.Propose(agent.Request{RunDir: dir, Repo: dir, Role: judgeRole})
	call.Task = "judge"
	call.Seconds = math.Round(time.Since(start).Seconds()*10) / 10 // what a judge took, in the run's summary (ADR-0050)
	a := judgemark.Answer{Model: call.Model, Call: call}
	if f == asVerdictLine && (err == nil || errors.Is(err, agent.ErrInvalidOutput)) {
		raw, _ := os.ReadFile(filepath.Join(dir, "out", "agent-answer.txt")) // the answer as it came
		a.Yes, a.Why, err = VerdictLine(string(raw))
		return a, err
	}
	reading := f == asReading
	if errors.Is(err, agent.ErrInvalidOutput) {
		// A note left unquoted is no YAML ("- note: no: …"), yet it says its verdict.
		raw, _ := os.ReadFile(filepath.Join(dir, "out", "agent-answer.txt"))
		if reading { // its reads and its quote, item by item
			return answerReading(a, raw)
		}
		a.Yes, a.Why, err = Verdict(string(raw))
		return a, err
	}
	if err != nil {
		return a, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "out", "intentions.yaml"))
	if err != nil {
		return a, err
	}
	if reading {
		return answerReading(a, data)
	}
	var notes []map[string]string
	if err := yaml.Unmarshal(data, &notes); err != nil || len(notes) == 0 || notes[0]["note"] == "" {
		return a, fmt.Errorf("the judge answered no note: %.200s", data)
	}
	a.Yes, a.Why, err = Verdict(notes[0]["note"])
	return a, err
}

// answerReading reads the answer of a judge that may read: a yes or a no
// is its verdict, a no with the quote it rests on; else its reads, if it
// asks any; else unsure.
func answerReading(a judgemark.Answer, data []byte) (judgemark.Answer, error) {
	var items []map[string]any
	if err := yaml.Unmarshal(data, &items); err != nil {
		items = itemsOf(string(data))
	}
	note, said, why := "", "", ""
	var noteErr error
	if len(items) == 0 { // a note given bare, as today's judge's is read: "yes: …"
		note = string(data)
		said, why, noteErr = verdict(note, true)
	}
	for _, it := range items {
		switch {
		case it["note"] != nil && note == "":
			note = fmt.Sprint(it["note"])
			said, why, noteErr = verdict(note, true)
		case it["read"] != nil:
			if r, ok := readOf(it["read"]); ok {
				a.Reads = append(a.Reads, r)
			}
		case it["grep"] != nil || it["name"] != nil || it["path"] != nil: // a read given bare
			if r, ok := readOf(it); ok {
				a.Reads = append(a.Reads, r)
			}
		case it["quote"] != nil && a.Quote == nil:
			if m, ok := it["quote"].(map[string]any); ok {
				a.Quote = &judgemark.Quote{Path: strings.TrimSpace(fmt.Sprint(m["path"])), Text: text(m["text"])}
			}
		}
	}
	switch {
	case said == "yes" || said == "no":
		a.Yes, a.Why, a.Reads = said == "yes", why, nil
	case len(a.Reads) > 0:
		a.Why, a.Quote = why, nil
	case said == "unsure":
		a.Unsure, a.Why = true, why
	case note == "":
		return a, fmt.Errorf("the judge answered no note and asked no read: %.200s", data)
	default:
		return a, noteErr
	}
	return a, nil
}

// itemsOf reads an answer that is no YAML as a whole item by item, each
// starting with "- ": a note left unquoted ("- note: no: …") is kept as
// its text, so a broken item loses neither the reads nor the quote beside.
func itemsOf(raw string) []map[string]any {
	var chunks []string
	for _, l := range strings.SplitAfter(raw, "\n") {
		if strings.HasPrefix(l, "- ") || len(chunks) == 0 {
			chunks = append(chunks, l)
		} else {
			chunks[len(chunks)-1] += l
		}
	}
	var items []map[string]any
	for _, c := range chunks {
		var one []map[string]any
		switch {
		case yaml.Unmarshal([]byte(c), &one) == nil && len(one) == 1:
			items = append(items, one[0])
		case strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(c, "- ")), "note:"):
			items = append(items, map[string]any{"note": strings.TrimSpace(c)})
		}
	}
	return items
}

// readOf is one read a judge asked, from its YAML: false when it names
// nothing to read.
func readOf(v any) (judgemark.Read, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return judgemark.Read{}, false
	}
	r := judgemark.Read{Path: text(m["path"]), Lines: strings.ReplaceAll(text(m["lines"]), " ", ""), Name: text(m["name"]), Grep: text(m["grep"]), Why: text(m["why"])}
	return r, r.Path != "" || r.Name != "" || r.Grep != ""
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// Verdict reads the judge's note: "yes: why" or "no: why". The note may come
// raw, with its YAML around it.
func Verdict(note string) (yes bool, why string, err error) {
	said, why, err := verdict(note, false)
	return said == "yes", why, err
}

// verdictLineRe is the line an answer asked by AskVerdict ends with.
var verdictLineRe = regexp.MustCompile(`(?i)^verdict:\s*(yes|no)\.?$`)

// VerdictLine reads an answer whose last line is `VERDICT: yes` or
// `VERDICT: no` (Markdown marks around it, a fence after it, let be):
// that line is the verdict. The reason is the note's, when one reads;
// else the words before the line. No such line, or a note saying the
// other, is no verdict.
func VerdictLine(answer string) (yes bool, why string, err error) {
	lines := strings.Split(answer, "\n")
	// Markdown's emphasis and code marks, wherever they are on the line
	// (`**VERDICT:** yes`), are no part of the verdict.
	bare := func(l string) string { return strings.TrimSpace(strings.NewReplacer("*", "", "_", "", "`", "").Replace(l)) }
	last := len(lines) - 1
	for last >= 0 && bare(lines[last]) == "" {
		last--
	}
	var m []string
	if last >= 0 {
		m = verdictLineRe.FindStringSubmatch(bare(lines[last]))
	}
	if m == nil {
		return false, "", fmt.Errorf("the judge's answer did not end with VERDICT: yes or VERDICT: no: %.200s", strings.Join(strings.Fields(answer), " "))
	}
	said := strings.ToLower(m[1])
	before := strings.Join(lines[:last], "\n")
	why = strings.Join(strings.Fields(before), " ")
	if i := strings.LastIndex(before, "note:"); i >= 0 {
		if noted, reason, err := verdict(before[i:], false); err == nil {
			if noted != said {
				return false, "", fmt.Errorf("the judge's note says %s and its last line %s: %.200s", noted, said, why)
			}
			why = reason
		}
	}
	if r := []rune(why); len(r) > 300 { // cut on runes: a cut byte breaks a letter
		why = string(r[:300]) + "…"
	}
	return said == "yes", why, nil
}

// verdict reads a note: yes, no, or, for a judge that may read, unsure.
func verdict(note string, reading bool) (said, why string, err error) {
	s := strings.TrimSpace(note)
	s = strings.TrimSpace(strings.TrimPrefix(s, "-"))
	s = strings.TrimSpace(strings.TrimPrefix(s, "note:")) // a note, as a list's item or not
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') {
		s = strings.TrimSuffix(s[1:], s[:1]) // the note quoted whole
	}
	v, reason, _ := strings.Cut(s, ":")
	reason = strings.Join(strings.Fields(reason), " ")
	switch v := strings.ToLower(strings.TrimSpace(v)); {
	case v == "yes", v == "no", v == "unsure" && reading:
		return v, reason, nil
	}
	if reading {
		return "", "", fmt.Errorf("the judge said neither yes, no nor unsure: %.200s", strings.Join(strings.Fields(note), " "))
	}
	return "", "", fmt.Errorf("the judge said neither yes nor no: %.200s", strings.Join(strings.Fields(note), " "))
}
