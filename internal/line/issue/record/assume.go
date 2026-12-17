package record

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// Delay is how long a question to a person waits for an answer before the
// role goes on with its assumption: D, or Never, the answer waited for.
type Delay struct {
	D     time.Duration
	Never bool
}

// WaitNever is the setting's word for waiting for the answer.
const WaitNever = "never"

// DefaultWait is the delay when acts.ask.wait is not set: normal's.
var DefaultWait = Delay{D: 24 * time.Hour}

// ReadWait reads acts.ask.wait: `never`, `0`, a Go duration (`24h`,
// `90m`) or days (`2d`). Anything else is an error, never a default
// (principle 12).
func ReadWait(v any) (Delay, error) {
	switch n := v.(type) {
	case nil:
		return DefaultWait, nil
	case int:
		if n == 0 {
			return Delay{}, nil
		}
	case float64:
		if n == 0 {
			return Delay{}, nil
		}
	case string:
		s := strings.TrimSpace(n)
		switch {
		case s == WaitNever:
			return Delay{Never: true}, nil
		case s == "0":
			return Delay{}, nil
		case strings.HasSuffix(s, "d"):
			if days, err := strconv.Atoi(strings.TrimSuffix(s, "d")); err == nil && days >= 0 {
				return Delay{D: time.Duration(days) * 24 * time.Hour}, nil
			}
		default:
			if d, err := time.ParseDuration(s); err == nil && d >= 0 {
				return Delay{D: d}, nil
			}
		}
	}
	return Delay{}, fmt.Errorf("acts.ask.wait: %v is not %s, 0, a duration such as 24h or 30m, nor days such as 2d", v, WaitNever)
}

// Say says the delay as a person reads it: "24 h", "30 min", "at once",
// "until it is answered".
func (w Delay) Say() string {
	switch {
	case w.Never:
		return "until it is answered"
	case w.D == 0:
		return "at once"
	case w.D%time.Hour == 0:
		return fmt.Sprintf("%d h", int(w.D.Hours()))
	case w.D%time.Minute == 0:
		return fmt.Sprintf("%d min", int(w.D.Minutes()))
	}
	return w.D.String()
}

// Passed says whether a silence since since has lasted the delay at now.
func (w Delay) Passed(since, now time.Time) bool {
	return !w.Never && !now.Before(since.Add(w.D))
}

// For is the delay of an issue's questions and drafts: a feature's is a
// product choice, never settled by silence; it waits for a person.
func (w Delay) For(is forge.Issue) Delay {
	if k, _ := KindOf(is.Labels); k == KindFeature {
		return Delay{Never: true}
	}
	return w
}

// AskWait reads the delay of a role's settings, as merged by the engine:
// its default when unset or unreadable — ReadConfig says the error.
func AskWait(settings map[string]any) Delay {
	acts, _ := settings["acts"].(map[string]any)
	ask, _ := acts["ask"].(map[string]any)
	w, err := ReadWait(ask["wait"])
	if err != nil {
		return DefaultWait
	}
	return w
}

// Silence is a question to an issue's reporter no comment followed: its
// round, when the forge dated it (Dated false when it does not say).
type Silence struct {
	Round int
	Since time.Time
	Dated bool
}

// Unanswered is the role's last question to an issue's reporter when no
// counted comment came after it (a bot's, an outsider's or a "+1" does
// not answer, ADR-0038); false when there is none, or the last round was
// a proposal to an outsider, whose issue is theirs.
func Unanswered(notes []forge.Note, role string, is forge.Issue) (Silence, bool) {
	var s Silence
	open, round := false, 0
	for _, n := range notes {
		last, engine := EngineMarker(n.Body)
		switch {
		case Round(n.Body, role):
			round++
			open = strings.HasPrefix(last, "<!-- workline:"+role+"/ask")
			s = Silence{Round: round}
			s.Since, s.Dated = ReadTime(n.Created)
		case !engine && !strings.Contains(n.Body, "<!-- workline:") && countsAnswer(n, is):
			open = false
		}
	}
	return s, open
}

// Due says whether a silence is due for the role's assumption at now:
// past the delay, dated by the forge, not taken already (State.Assumed).
func (s Silence) Due(w Delay, st *State, now time.Time) bool {
	if !s.Dated || st != nil && st.Assumed >= s.Round {
		return false
	}
	return w.Passed(s.Since, now)
}

// OnlyDrafts says whether all that keeps an issue from ready is a Need or
// Validation draft no person accepted: its sections there. A draft of
// the role's, or its writer's `Draft:` (Marked), which waits on a
// person's yes too, never taken as written by silence.
func OnlyDrafts(is forge.Issue, st *State) bool {
	return !Accepted(is) && len(notReady(is, st, true, false)) == 0 && len(NotReady(is, st, false)) > 0
}

// DraftsKey names the wait an issue's drafts got no answer for: its
// body, and since when they waited (none with acts.ask.wait 0). The agent
// is told of it once (State.DraftsTold).
func DraftsKey(is forge.Issue, since time.Time) string {
	at := "0"
	if !since.IsZero() {
		at = since.UTC().Format(time.RFC3339)
	}
	return BodyDigest(is.Body) + "@" + at
}

// DraftsSince is when the drafts of an issue started waiting on a
// person: the forge's time of its workline:draft label, or a counted
// comment after it — a person who wrote since is waited for again. With
// no time for the label — drafts whose marks came in the body, never
// labelled (#1021) —, from the product owner's first comment on it.
func DraftsSince(labeled string, notes []forge.Note, is forge.Issue) (time.Time, bool) {
	at, ok := ReadTime(labeled)
	if !ok {
		at, ok = firstRead(notes)
	}
	if !ok {
		return time.Time{}, false
	}
	for _, n := range Counted(notes, is) {
		if t, known := ReadTime(n.Created); known && t.After(at) {
			at = t
		}
	}
	return at, true
}

// firstRead is when the product owner first wrote on an issue, as the
// forge dates it: its state, an ask or a proposal; false when the forge
// dates none.
func firstRead(notes []forge.Note) (time.Time, bool) {
	for _, n := range notes {
		if Round(n.Body, Keeper) || strings.Contains(n.Body, "<!-- workline:sticky="+Keeper+"/") {
			if t, ok := ReadTime(n.Created); ok {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

// AssumptionsName heads the section the role writes its assumptions in,
// its own, at the end of the body.
const AssumptionsName = "Assumptions"

// AssumedLead starts each assumption's line, and its line in the role's
// comment.
const AssumedLead = "Assumption taken"

// Bare is a login as a record writes it: its name, never a mention that
// would notify the person.
func Bare(who string) string {
	return strings.ReplaceAll(who, "@", "")
}
