// Package acts decides what becomes of a role's acts on a project's
// issues (docs/spec/backlog-acts.md): each is checked against the code and
// the forge, then done, proposed to a person, or dropped. Closing is the
// first act built.
//
// It holds the product owner's acts. The issue's record they read and
// write is package record (internal/line/issue/record).
package acts

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Record is what the role holds on the backlog, read from each issue's
// state (Ledger) and written back to each at the end of a run (Persist):
// never kept in one place (ADR-0038).
type Record struct {
	Closed  []Closing `yaml:"closed,omitempty"`
	Wrong   []Closing `yaml:"wrong,omitempty"`        // closings found wrong: their issue open again
	Propose []string  `yaml:"propose,flow,omitempty"` // kinds of act undone by people past undone-weigh-at: each act of them weighed by the role
	// Done are the role's own acts a person may undo, other than closings:
	// a rename, a priority, a milestone, ready, a split (ADR-0026); Undone,
	// those a person undid, with what shows it.
	Done     []record.Done    `yaml:"done,omitempty"`
	Undone   []record.Undo    `yaml:"undone,omitempty"`
	Proposed []record.Pending `yaml:"proposed,omitempty"` // acts proposed, kept until their issue is closed, set aside or proposed again
	// Did are the acts the role did, with their day and level, for its
	// comment on each issue and the weekly sample (ADR-0033).
	Did []record.Did `yaml:"did,omitempty"`
}

// Closing is one issue the role closed.
type Closing struct {
	Issue int    `yaml:"issue"`
	Act   string `yaml:"act"`
	Level string `yaml:"level,omitempty"` // the autonomy level it was done at
}

// Decision is what becomes of one act.
type Decision struct {
	Index  int             `yaml:"index"` // the intention's place in the run
	Mode   string          `yaml:"mode"`  // act, propose, or off (dropped)
	Act    record.Proposal `yaml:"act"`
	Capped bool            `yaml:"capped,omitempty"` // held for a later run, its issue read again first
}

// Plan is what a run does with its acts, decided once, so a resumed run
// does the same.
type Plan struct {
	Decisions []Decision        `yaml:"decisions"`
	Findings  []verdict.Finding `yaml:"findings"`
	Record    Record            `yaml:"record"`
	// Report is an earlier engine's report issue, still open: its record
	// moved to the issues, and Moved, it is closed at the end of the run
	// (ADR-0038).
	Report int  `yaml:"report,omitempty"`
	Moved  bool `yaml:"moved,omitempty"`
	// Records are the hidden lines recording this run's acts, by issue,
	// which Persist writes in the issue's state comment, with those it
	// holds already: the one comment the role keeps there.
	Records map[int][]string `yaml:"-"`
	// codeFirst are the issues this run names the code of: read at the
	// next run, their Scope written from it (#970); an ask beside it is
	// asked: what the code answers is the role's to judge, not the
	// engine's to guess.
	codeFirst map[int]bool
	// firstNamed are the sources each codeFirst issue was named this
	// run: all given by the task, its Scope written now stands (#1089).
	firstNamed map[int][]string
	// readAgain are the issues whose Scope, written at a run again for
	// the code they named, stands on the code given (scopeRead, #1433).
	readAgain map[int]bool
	// drops are the agent's acts this run dropped on each issue, each with
	// why: said on an issue nothing else refined (#951).
	drops map[int][]string
	// asked are the issues whose latest person's comment asks a split.
	asked map[int]bool
	// pastSaid are the counts past their indicator on the act being
	// checked (past): said once it is kept.
	pastSaid []verdict.Finding
	// Visit are the open issues with a state, written back at the end of
	// the run (Persist); SetAside, those a person took workline:proposed
	// off; Answers, a person's comments read as "revise" on each.
	Visit    []int           `yaml:"visit,flow,omitempty"`
	SetAside map[int]bool    `yaml:"set-aside,omitempty"`
	Answers  map[int]*Answer `yaml:"answers,omitempty"`
	// ProposalsWeighAt is how many issues may bear the role's label
	// before each new one is said past it: the role weighed it (#428).
	ProposalsWeighAt int `yaml:"proposals-weigh-at,omitempty"`
	// Silent are the issues read and left with nothing though they lack
	// a section, each with why: said on the issue (ADR-0059, decision 1).
	Silent map[int]string `yaml:"silent,omitempty"`
	// Unaccepted are the parents a person's yes to close was dropped on,
	// a part open again (checkParent), each with why: the yes taken off,
	// said on the issue, so it never stands for a later act (#1208).
	Unaccepted map[int]string `yaml:"unaccepted,omitempty"`
	// Held are the issues whose `ready` was held for a person's comment
	// read in this run, nothing written into the spec (#1331): the
	// comments the role had heard before it, and those counted now.
	Held map[int][2]int `yaml:"held,omitempty"`
	// HeldAsk are those held for a question their reporter answered, asked
	// again (#2781), each with the question.
	HeldAsk map[int]string `yaml:"held-ask,omitempty"`
	// Elsewhere are the open issues a run woken for one issue did not
	// visit that bear the role's label (#804): counted among those
	// waiting, from the listing, their records unread.
	Elsewhere     int          `yaml:"elsewhere,omitempty"`
	open          map[int]bool // the open issues, read once
	issues        map[int]forge.Issue
	judged        map[int]Judged // the second judge's answers on the issues announced obsolete
	settings      map[string]record.Setting
	config        record.Config
	bodies        []string         // their bodies, to find an import again
	seen          map[string]bool  // the imports this run decided
	read          []int            // the issues this run read
	scopeLost     map[int]bool     // the issues whose Scope rewrite was dropped whole, no line valid (#1355)
	widenDropped  map[int][]string // the blocked issues whose Scope widening, for the developer's ask, was dropped: the files asked
	narrowDropped map[int]bool     // the blocked issues asked on their size whose Scope narrowing was dropped: an unblock beside it would cross the same
	ledger        *Ledger          // what the role holds, read from the issues
	ticked        map[string]bool  // the proposals a person accepted this run decided, done or dropped: settled
	added         map[int][]int    // the blockers this run's depend acts add, for the next act's cycle check
	revisited     map[int]string   // the blocked issues this run decided on: unblock or blocked, one a run
	labels        []string         // the project's labels, read once, at the first kind act
	askedNow      map[int]int      // the issues this run asks a question on, each its round: an assumption at once follows it (ADR-0060)
	assumedNow    map[int]bool     // the issues this run takes an assumption on: their drafts may follow it
	hearsay       bool             // the last quote found was only in an outsider's comment
	// changedFor are the issues read again for a change to what they were
	// built on: every act on them proposed (ADR-0032).
	changedFor map[int]Change
	// What a refine's text is made readable with (readable): the forge's
	// file and issue pages, the decisions the commit holds, the issues
	// closed — each read once a run, when first needed.
	pages     *[2]string
	decisions map[int]string
	closed    map[int]bool
	// refining are the issues the agent drafts a refine on in this run.
	refining map[int]bool
	// doneAdvised are the issues this run proposes to close as done, its
	// kind off: none is moved to ready in the same run (#2479).
	doneAdvised map[int]bool
	// closeDropped are the issues whose close as done this run dropped,
	// the same run refining them (#2646).
	closeDropped map[int]bool
}

// RecordMarker marks the report's comment holding what the role did.
func RecordMarker(role string) string { return forge.Marker("sticky=" + role + "/acts") }

// Kinds are the intentions that are acts on the backlog.
var Kinds = []string{"open", "close", "keep", "sources", "milestone", "order", "effort", "kind", "size", "refine", "ready", "unready", "unblock", "blocked", "ask", "assume", "split", "rename", "depend", "undepend", "weigh"}

// theirs are the acts an outsider's issue is proposed for, not done: it is
// theirs (ADR-0018).
var theirs = map[string]string{"ready": "moving it to ready", "split": "splitting it", "rename": "renaming it"}

// moves are the acts that move an issue in the backlog's order: weighed
// together, past a share of the open issues a run (ADR-0018).
var moves = []string{"milestone", "order", "effort"}

// bookkeeping are the acts that file an issue without refining it: one
// left with these alone is said on it, as one left with nothing (#951).
var bookkeeping = []string{"milestone", "order", "effort", "kind", "rename", "depend", "undepend"}

// Settings reads the role's `acts` setting.
func Settings(settings map[string]any) map[string]record.Setting {
	out := map[string]record.Setting{}
	acts, _ := settings["acts"].(map[string]any)
	for kind, v := range acts {
		m, _ := v.(map[string]any)
		s := record.Setting{Mode: record.Propose}
		if mode, ok := m["mode"].(string); ok {
			s.Mode = mode
		}
		if n, ok := number(m["weigh-at"]); ok {
			s.WeighAt = n
		}
		if n, ok := number(m["rounds"]); ok {
			s.Rounds = n
		}
		if n, ok := number(m["days"]); ok {
			s.Days = &n
		}
		if d, ok := m["drafts"].(string); ok {
			s.Drafts = d
		}
		if l, ok := m["exempt"].([]any); ok {
			s.Exempt = []string{}
			for _, v := range l {
				s.Exempt = append(s.Exempt, fmt.Sprint(v))
			}
		}
		out[kind] = s
	}
	return out
}

// number reads a setting's number, from YAML or JSON.
func number(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	}
	return 0, false
}

// markAsked reads whether a person of the project asked the split c
// proposes, and keeps it in p.asked: the split quotes their comment on the
// issue, `quote: {issue, text}`, and the engine finds those words again in
// a comment of a person of the project, never a bot's (#1726). What the
// words mean is the role's to judge; that they are there, and
// whose they are, the engine's. A failed read is an error, never "no ask".
func (p *Plan) markAsked(f forge.Backlog, c record.Proposal) error {
	if p.asked == nil {
		p.asked = map[int]bool{}
	}
	p.asked[c.Issue] = false
	if c.Quote == nil || c.Quote.Issue != c.Issue || strings.TrimSpace(c.Quote.Text) == "" {
		return nil
	}
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: c.Issue})
	if err != nil {
		return err
	}
	want := record.Squeeze(c.Quote.Text)
	p.asked[c.Issue] = slices.ContainsFunc(notes, func(n forge.Note) bool {
		return n.Insider && !n.Bot && !record.Bot(n.Author) && strings.Contains(record.Squeeze(n.Body), want)
	})
	return nil
}
