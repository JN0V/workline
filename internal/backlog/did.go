package backlog

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/clock"
)

// Below is where a line of the role's comment says the comment it wrote
// to the reporter is, until it links to it.
const Below = "in the comment below"

// The acts kept: those of the last DidDays days, at most didMax over the
// backlog, each said in at most didLine characters.
const (
	DidDays = 35
	didMax  = 200
	didLine = 240
)

// recordDid keeps an act the role did, with today's day.
func (p *Plan) recordDid(c Proposal) {
	if c.Do == "keep" || c.Do == "undepend" || c.From != "" {
		return
	}
	now := clock.Now().UTC()
	line := Describe(c, "Closed")
	var to *ReporterComment
	switch {
	case c.Do == "refine" && !c.ToReporter:
		line = refined(c)
	case c.Do == "ask" || c.Do == "refine":
		// What it asked or proposed is in that comment, which notifies
		// them: said here, never written twice.
		line, to = wrote(c), &ReporterComment{Proposes: c.Do == "refine", AtRound: c.Round}
	}
	if utf8.RuneCountInString(line) > didLine {
		line = string([]rune(line)[:didLine-1]) + "…"
	}
	oldest := now.AddDate(0, 0, -DidDays).Format(DateLayout)
	p.Record.Did = slices.DeleteFunc(p.Record.Did, func(d Did) bool { return d.Day < oldest })
	d := Did{Issue: c.Issue, Act: c.Kind(), Level: p.config.Level, Day: now.Format(DateLayout), Line: line, Yes: c.Ticked, To: to,
		At: p.config.Read.At, Body: p.config.Read.Bodies[c.Issue]}
	if c.Ticked == "" {
		d.Model = p.config.Read.Model
	}
	if d.Act == "ready" && slices.ContainsFunc(p.Record.Did, func(e Did) bool {
		return e.Issue == d.Issue && e.Act == d.Act && e.Day == d.Day && e.Line == d.Line && Bare(e.Yes) == Bare(d.Yes)
	}) {
		return // a ready said again that day, the same, on an issue already ready: no new line
	}
	p.Record.Did = append(p.Record.Did, d)
	if n := len(p.Record.Did); n > didMax {
		p.Record.Did = p.Record.Did[n-didMax:]
	}
}

// wrote says, on the issue, that the role wrote to its reporter, and
// where: the question or the proposal is in that comment, not repeated.
func wrote(c Proposal) string {
	switch {
	case c.Do == "refine":
		return "Proposed sections to the reporter, who is outside the project, " + Below + ": nothing is written in the issue until they or a maintainer agree."
	case c.Round > 1:
		return "Asked the reporter again, after their answer, " + Below + "."
	}
	return "Asked the reporter a question, " + Below + "."
}

// unaccept takes a person's yes off a parent: one given to its closing,
// a part open again since (#1208), or one left on it with no closing
// proposed (#1213), never a yes to it. Said in the role's comment, with
// what comes next, then.
func (p *Plan) unaccept(c Proposal, why, then string) {
	if p.Unaccepted == nil {
		p.Unaccepted = map[int]string{}
	}
	p.Unaccepted[c.Issue] = why
	now := clock.Now().UTC()
	line := fmt.Sprintf("Took `%s` off #%d, put by %s: %s; %s.", LabelAccepted, c.Issue, c.Ticked, strings.TrimSuffix(why, "."), then)
	p.Record.Did = append(p.Record.Did, Did{Issue: c.Issue, Act: "unaccept", Level: p.config.Level, Day: now.Format(DateLayout), Line: line,
		At: p.config.Read.At, Body: p.config.Read.Bodies[c.Issue]})
}
