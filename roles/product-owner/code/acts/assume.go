package acts

// Questions time out, as lazy consensus (ADR-0060, decision 1): a
// question to an issue's reporter left unanswered for the level's delay
// (acts.ask.wait) is taken as the role's best assumption, written on the
// issue — "Assumption taken: …" — and the issue goes on. A Validation or
// Need draft no person accepted is a question too. The person's Need is
// never rewritten: the assumptions go in a section of the role's own,
// `## Assumptions`, at the end of the body. A person corrects one by
// answering on the issue, or by editing its line.
//
// The delay is counted from the question's comment as the forge dates it
// (its created_at), never from the issue's last update; for drafts, from
// when the forge says the issue got workline:draft, or a person's last
// comment after it.

import (
	"fmt"
	"strings"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// draftable are the sections a draft no person accepted is taken of.
var draftable = []worktext.Meaning{worktext.Need, worktext.Validation}

// DraftNames are the headings of an issue's drafts no person accepted.
func DraftNames(is forge.Issue, st *record.State) []string {
	have := worktext.ByMeaning(is.Body)
	var out []string
	for _, m := range draftable {
		if strings.TrimSpace(have[m].Text) != "" && record.IsDraft(is.Body, m, st) {
			out = append(out, have[m].Heading)
		}
	}
	return out
}

// WithAssumption is a body with one more line under its Assumptions
// section, the section added at the end — above a footer — when it has
// none. The issue's other sections are left as they are.
func WithAssumption(body, line string) string {
	body, footer := worktext.Footer(body)
	if text, ok := worktext.Sections(body)[record.AssumptionsName]; ok {
		return worktext.WithFooter(fill(body, record.AssumptionsName, strings.TrimRight(strings.TrimSpace(text)+"\n"+line, "\n")), footer)
	}
	return worktext.WithFooter(strings.TrimRight(body, " \r\n")+"\n\n## "+record.AssumptionsName+"\n\n"+line, footer)
}

// Assumptions are the lines of an issue's Assumptions section.
func Assumptions(body string) []string {
	body, _ = worktext.Footer(body)
	var out []string
	for _, l := range strings.Split(worktext.Sections(body)[record.AssumptionsName], "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// AssumptionLine is one line of the Assumptions section: when, why, what.
func AssumptionLine(day, how, text string) string {
	text = strings.Join(strings.Fields(text), " ")
	return fmt.Sprintf("- %s on %s, %s: %s", record.AssumedLead, day, how, strings.TrimSuffix(text, ".")+".")
}

// answeredMark ends an assumption's line a person answered after.
const answeredMark = " Answered by "

// WithAnswered is a body whose assumptions not answered yet say who
// answered after them, and when: their word stands over them.
func WithAnswered(body, who, day string) string {
	lines := Assumptions(body)
	changed := false
	for i, l := range lines {
		if strings.HasPrefix(l, "- "+record.AssumedLead) && !strings.Contains(l, answeredMark) {
			lines[i] = l + fmt.Sprintf("%s%s on %s: their answer stands over it.", answeredMark, record.Bare(who), day)
			changed = true
		}
	}
	if !changed {
		return body
	}
	main, footer := worktext.Footer(body)
	return worktext.WithFooter(fill(main, record.AssumptionsName, strings.Join(lines, "\n")), footer)
}

// AnsweredAfter says who answered an issue's assumptions: a counted
// comment written after the role took its last one, the author of the
// last; "" when none did, or none is open.
func AnsweredAfter(is forge.Issue, st *record.State, notes []forge.Note) string {
	if st == nil || st.AssumedAt == "" || !hasOpenAssumption(is.Body) {
		return ""
	}
	at, ok := record.ReadTime(st.AssumedAt)
	if !ok {
		return ""
	}
	who := ""
	for _, n := range record.Counted(notes, is) {
		if t, known := record.ReadTime(n.Created); known && t.After(at) {
			who = n.Author
		}
	}
	return who
}

// hasOpenAssumption says whether a body holds an assumption no person
// answered after.
func hasOpenAssumption(body string) bool {
	for _, l := range Assumptions(body) {
		if strings.HasPrefix(l, "- "+record.AssumedLead) && !strings.Contains(l, answeredMark) {
			return true
		}
	}
	return false
}

// checkAssume checks an assumption against the issue as it is: its
// question unanswered past the delay — or asked in this run at a level
// that goes on at once —, not taken already; the engine's own mark of a
// person's answer after the assumptions, that one came.
func (p *Plan) checkAssume(f forge.Backlog, role string, c *record.Proposal) (rule, why string) {
	if c.Do != "assume" {
		return "", ""
	}
	is, ok := p.issues[c.Issue]
	if !ok {
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	}
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: c.Issue})
	if err != nil {
		return "no-state", err.Error()
	}
	st, _, _ := record.ReadState(forge.Bodies(notes), role)
	if c.Answered != "" {
		if AnsweredAfter(is, st, notes) == "" {
			return "assume-not-answered", "no person wrote after its assumptions: they stand"
		}
		return "", ""
	}
	if strings.TrimSpace(c.Assumption) == "" {
		return "assume-empty", "nothing assumed: the assumption was empty"
	}
	w, now := p.config.Wait.For(is), clock.Now()
	s, open := record.Unanswered(notes, role, is)
	switch round := p.askedNow[c.Issue]; {
	case round > 0 && !w.Never && w.D == 0:
		// Asked in this run, at a level that goes on at once.
		c.Round, c.Asked = round, ""
		c.Written = AssumptionLine(today(), "asked in the same run, the role going on at once (acts.ask.wait 0)", c.Assumption)
		return "", ""
	case round > 0:
		return "assume-early", fmt.Sprintf("asked in this run: its answer is waited for %s (acts.ask.wait) before an assumption is taken", w.Say())
	case !open:
		return "assume-nothing-asked", "no question to its reporter waits for an answer: nothing to assume"
	case w.Never:
		return "assume-waits", "the role waits for the answer: a feature, or autonomy cautious (acts.ask.wait never)"
	case !s.Dated:
		return "assume-undated", "the forge does not say when the question was asked: its answer is waited for"
	case st != nil && st.Assumed >= s.Round:
		return "assumed-already", "an assumption was taken on this question already"
	case !w.Passed(s.Since, now):
		return "assume-early", fmt.Sprintf("asked on %s: an assumption is taken from %s (acts.ask.wait %s)",
			s.Since.UTC().Format("2006-01-02 15:04 UTC"), s.Since.Add(w.D).UTC().Format("2006-01-02 15:04 UTC"), w.Say())
	}
	c.Round, c.Asked = s.Round, s.Since.UTC().Format(record.DateLayout)
	c.Written = AssumptionLine(today(), fmt.Sprintf("the question of %s unanswered after %s", c.Asked, w.Say()), c.Assumption)
	return "", ""
}

// answerTakes are the drafts no person accepted that a ready takes on a
// person's answer to the role's question, the words it quotes (#3196):
// an answer is never silence, whatever the level's delay. Its line under
// the Assumptions names who answered and their words; c.Answered, who.
// None when the ready quotes nothing on the issue, or the issue lacks
// more than its drafts, or its writer marked one `Draft:`; none, why
// saying it, on facts the engine holds: no person wrote the words quoted
// since the question; this run gives an ask on it, or one waits as a
// proposal; a draft this run's refine gave is not the one in the issue
// (asking, unwritten). Whether the drafts say the answer is the role's.
func (p *Plan) answerTakes(is forge.Issue, st *record.State, c *record.Proposal) (names []string, written, why string) {
	if c.Quote == nil || c.Quote.Issue != is.ID || !record.OnlyDrafts(is, st) || record.Marked(is) {
		return nil, "", ""
	}
	who := p.answerQuoted(is, st, c.Quote)
	switch names = DraftNames(is, st); {
	case len(names) == 0:
		return nil, "", ""
	case who == "":
		return nil, "", "; the words quoted are in no comment nor edit of a person since the question, so no answer takes its drafts"
	case p.asking[is.ID]:
		return nil, "", "; a question of this run, or one proposed, waits on it, so the answer quoted takes no draft"
	case p.unwritten[is.ID] > 0:
		return nil, "", "; a draft rewritten in this run was not written in the issue, so the answer quoted takes no draft"
	}
	drafts := "draft"
	if len(names) > 1 {
		drafts = "drafts"
	}
	c.Answered = who
	return names, AssumptionLine(today(), fmt.Sprintf("the %s %s, written from %s's answer", record.And(names), drafts, who), c.Quote.Text), ""
}

// assumable are the drafts of an issue a ready takes as assumptions —
// all that keeps it from ready, no person's answer for the level's delay
// —, and the line it writes; none, and when they will be, said after a
// not-ready. None while its question waits with no answer nor
// assumption, but one this run takes: the question decides first.
func (p *Plan) assumable(f forge.Backlog, is forge.Issue, st *record.State) (names []string, written, later string) {
	w := p.config.Wait.For(is)
	if w.Never || !record.OnlyDrafts(is, st) || record.Marked(is) {
		// A `Draft:` of its writer's is never an assumption (#1019).
		return nil, "", ""
	}
	if names = DraftNames(is, st); len(names) == 0 || f == nil && w.D > 0 {
		return nil, "", ""
	}
	var notes []forge.Note
	if f != nil {
		var err error
		if notes, err = f.Notes(forge.Target{Kind: "issue", ID: is.ID}); err != nil {
			return nil, "", ""
		}
	}
	if s, open := record.Unanswered(notes, record.Keeper, is); open && (st == nil || st.Assumed < s.Round) && !p.assumedNow[is.ID] {
		return nil, "", "; its question waits for an answer or an assumption: its drafts are not taken before"
	}
	drafts := "draft"
	if len(names) > 1 {
		drafts = "drafts"
	}
	how := fmt.Sprintf("the %s %s, the role going on at once (acts.ask.wait 0)", record.And(names), drafts)
	if w.D > 0 {
		trail, err := f.Trail(is.ID, record.LabelDraft)
		if err != nil {
			return nil, "", ""
		}
		since, known := record.DraftsSince(trail.Labeled, notes, is)
		switch {
		case !known:
			return nil, "", "; the forge does not say when its drafts were written: they wait for a person"
		case !w.Passed(since, clock.Now()):
			return nil, "", fmt.Sprintf("; its drafts are taken as assumptions from %s, with no answer (acts.ask.wait %s)",
				since.Add(w.D).UTC().Format("2006-01-02 15:04 UTC"), w.Say())
		}
		how = fmt.Sprintf("the %s %s unanswered after %s", record.And(names), drafts, w.Say())
	}
	return names, AssumptionLine(today(), how, "written as the role drafted it, for a person to correct"), ""
}
