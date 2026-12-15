package record

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/JN0V/workline/internal/forge"
)

// What the role holds is kept on each issue, never in a report (ADR-0038):
// the acts it proposes there, waiting on a person's yes; the acts it did
// alone, a person may undo; what it did, each with its day — all in the
// issue's own state comment, its one comment, edited in place. An issue
// waiting on a person bears the label workline:proposed (GitLab:
// workline::proposed): a saved filter on it is what waits on a person.
// What the role knows of the whole backlog is read from these, each run;
// none of it is kept anywhere else.

// The labels of a proposal (ADR-0038): the role's, on an issue waiting on
// a person; and a person's yes, read in either spelling.
const (
	LabelProposed  = "workline:proposed"
	ScopedProposed = "workline::proposed"
	ScopedAccepted = "workline::accepted"
)

// ProposedLabel is the label the role puts on an issue waiting on a person,
// as the forge names it: scoped on GitLab.
func ProposedLabel(f any) string {
	if forge.ScopedLabels(f) {
		return ScopedProposed
	}
	return LabelProposed
}

// AcceptedLabel is the label a person agrees with, as the role creates it
// on the forge: scoped on GitLab, so it replaces workline::proposed where
// the plan has scoped labels exclusive. Either spelling is a yes.
func AcceptedLabel(f any) string {
	if forge.ScopedLabels(f) {
		return ScopedAccepted
	}
	return LabelAccepted
}

// AcceptedLabels are a person's yes, in both spellings.
var AcceptedLabels = []string{LabelAccepted, ScopedAccepted}

// Proposed says whether an issue bears the role's label, either spelling.
func Proposed(is forge.Issue) bool {
	return slices.Contains(is.Labels, LabelProposed) || slices.Contains(is.Labels, ScopedProposed)
}

// plusOne is a comment that says nothing but agreement or a vote: never an
// answer to read.
var plusOne = regexp.MustCompile(`^(?:[+-]1|:[+-]1:|:thumbsup:|:thumbsdown:|👍|👎|\s)+$`)

// Counted are an issue's comments that count (ADR-0038): its reporter's
// and the project's people's — never a bot's, an outsider's, an author
// the forge neither names nor says is of the project, the engine's own,
// nor a bare "+1". The local forge names no author: whoever writes in
// the clone is of the project (#1331).
func Counted(notes []forge.Note, is forge.Issue) []forge.Note {
	var out []forge.Note
	for _, n := range notes {
		if _, engine := EngineMarker(n.Body); engine || strings.Contains(n.Body, "<!-- workline:") {
			continue
		}
		if !countsAnswer(n, is) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// countsAnswer says whether a comment, not the engine's, is one that
// counts: a person's, the reporter's or the project's.
func countsAnswer(n forge.Note, is forge.Issue) bool {
	return !n.Bot &&
		(n.Author != "" || n.Insider) &&
		(n.Author == is.Author || n.Insider) &&
		!plusOne.MatchString(strings.TrimSpace(n.Body))
}

// Heard is how many counted comments the state says the role read; a
// state written before it counted them (no `heard`) counted every
// comment not the engine's (`comments`): those it holds are taken as
// read, never more than there are now.
func Heard(st *State, counted int) int {
	switch {
	case st == nil:
		return counted
	case st.Heard == nil:
		return min(st.Comments, counted)
	}
	return *st.Heard
}

// LastID is the id of the n-th counted comment, the last one read when n
// were: "" when n is 0 or the forge names no id.
func LastID(counted []forge.Note, n int) string {
	if n <= 0 || n > len(counted) {
		return ""
	}
	return counted[n-1].ID
}

// SetHeard says the role read the first n counted comments of notes: the
// count and which the last one was.
func (st *State) SetHeard(n int, notes []forge.Note, is forge.Issue) {
	st.Heard, st.HeardLast = &n, LastID(Counted(notes, is), n)
}

// HeardIn is Heard on the counted comments themselves: when the state
// names the last comment it read and that one is not where it was, a
// comment was deleted and another written, and those after it are unread.
func HeardIn(st *State, counted []forge.Note) int {
	h := Heard(st, len(counted))
	if st == nil || st.HeardLast == "" || h <= 0 || h > len(counted) || counted[h-1].ID == st.HeardLast {
		return h
	}
	for i, n := range counted {
		if n.ID == st.HeardLast {
			return i + 1
		}
	}
	if len(counted) < h {
		return h // only some deleted
	}
	return h - 1
}

// Unheard are the counted comments the role has not read yet: a person's
// word on the issue since it last read it (ADR-0038). Which comment is the
// role's is told by its marker, never by its author: the role may write
// with a person's token.
func Unheard(st *State, notes []forge.Note, is forge.Issue) []forge.Note {
	counted := Counted(notes, is)
	if h := HeardIn(st, counted); h < len(counted) {
		return counted[h:]
	}
	return nil
}

// ReadTime reads a forge's time: RFC 3339, or a day.
func ReadTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, DateLayout} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Day reads a forge's time — RFC 3339 or YYYY-MM-DD — as its day in UTC;
// "" when it does not read.
func Day(s string) string {
	if t, ok := ReadMoment(s); ok {
		return t.UTC().Format(DateLayout)
	}
	return ""
}

// Moment reads a forge's time, RFC 3339 or YYYY-MM-DD; false when it is
// neither.
func Moment(s string) (time.Time, bool) { return ReadMoment(s) }

// ReadMoment reads a forge's time, RFC 3339 or YYYY-MM-DD.
func ReadMoment(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(DateLayout, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// ID is a pending proposal's key: its issue and kind, or the text an
// issue to open would be opened from.
func (q Pending) ID() string {
	if q.Key != "" {
		return q.Key
	}
	return fmt.Sprintf("%d/%s", q.Issue, q.Act)
}

// Undrafted says whether a proposal on an issue was recorded with its line
// alone, the act not kept — by an engine before acts were recorded: its
// issue is read again, and the act drafted then.
func (q Pending) Undrafted() bool { return q.Proposal == nil && q.Key == "" && q.Issue > 0 }

// Doable says whether the engine can do a proposal a person accepted: what
// it would do recorded, and not one only a person or the import does.
func (q Pending) Doable() bool {
	c := q.Proposal
	return c != nil && c.Do != "open" && !c.Spent && !c.Advice && (c.Do != "milestone" || c.Milestone != "")
}

// slashLine is a line a GitLab quick action would run: a `/word` at its
// start.
var slashLine = regexp.MustCompile(`(?m)^(\s*)/`)

// Inert is a text the role writes on a forge with every line that starts
// with `/` escaped, outside fenced code: GitLab runs a quick action at a
// line's start when a comment or a description is written, and when it
// is edited. A line is left only when inside a fence both by Fenced and
// by a fence indented up to three spaces: a `/` in doubt is escaped. The
// escape shows as the `/` it was.
func Inert(text string) string {
	lines := strings.Split(text, "\n")
	strict, _ := Fenced(lines, false)
	loose, _ := fenced(lines, false, 3)
	for i, l := range lines {
		if !strict[i] || !loose[i] {
			lines[i] = slashLine.ReplaceAllString(l, `$1\/`)
		}
	}
	return strings.Join(lines, "\n")
}

// Fenced says of each line whether it is a fence or inside a fenced
// block: a run of three backticks or more at the line's very start, no
// backtick after it; closed by as long a run, indented three spaces at
// most, then only spaces or tabs (a CRLF line's \r dropped). With
// tildes, a run of ~ is one too. open is the fence left open at the end,
// "" when none. A fence read elsewhere (indented, in a list item) is not
// one here: a text made inert escapes it (FenceLike).
func Fenced(lines []string, tildes bool) (in []bool, open string) {
	return fenced(lines, tildes, 0)
}

// fenced is Fenced, a fence opening indented up to indent spaces.
func fenced(lines []string, tildes bool, indent int) (in []bool, open string) {
	in = make([]bool, len(lines))
	for i, l := range lines {
		t := strings.TrimLeft(l, " ")
		lead := len(l) - len(t)
		t = strings.TrimRight(t, " \t\r")
		if open == "" {
			if lead <= indent {
				open = fenceRun(t, tildes)
				in[i] = open != ""
			}
			continue
		}
		in[i] = true
		c := open[:1]
		if n := len(t) - len(strings.TrimLeft(t, c)); lead <= 3 && n >= len(open) && n == len(t) {
			open = ""
		}
	}
	return in, open
}

// FenceLike says whether a line may open a fence for some reader: a run
// of three backticks or tildes after any white space, Unicode's too.
func FenceLike(l string) bool {
	t := strings.TrimLeftFunc(l, unicode.IsSpace)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

// fenceRun is the fence t opens, its run of backticks, or of tildes
// with tildes; "" for none.
func fenceRun(t string, tildes bool) string {
	if n := len(t) - len(strings.TrimLeft(t, "`")); n >= 3 && !strings.Contains(t[n:], "`") {
		return t[:n]
	}
	if n := len(t) - len(strings.TrimLeft(t, "~")); tildes && n >= 3 {
		return t[:n]
	}
	return ""
}
