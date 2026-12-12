package backlog

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/worktext"
)

// How far the role goes (ADR-0026): one setting, `autonomy`, a preset of
// the acts' modes and caps the role ships (role.yaml, `levels`); a kind the
// project sets wins over it, field by field; a kind a person undid on an
// issue is proposed there from then on, and everywhere once undone
// undone-max times (ADR-0038, amended).

// The autonomy levels, from the least to the most the role does alone.
const (
	Cautious     = "cautious"
	Normal       = "normal"
	Enterprising = "enterprising"
)

// Where a kind's mode comes from, as the task and the report say it.
const (
	FromLevel   = "level"   // the autonomy level's preset
	FromSetting = "setting" // the project set this kind itself
	FromDemoted = "demoted" // undone undone-max times across the issues: proposed everywhere
)

// Config is how far the role goes in a run, read from its settings.
type Config struct {
	Level        string             // cautious, normal or enterprising
	LevelFrom    string             // where Level comes from (ADR-0060, §3): role setting, project default, role default; "" unknown
	Acts         map[string]Setting // each kind's mode and cap, the project's laid over the level's
	Origins      map[string]string  // each kind's: level or setting
	MovedPercent int                // the share of the open issues a run moves
	NextMax      int                // the ready issues the job's summary lists first; 0 none (ADR-0031)
	StuckDays    int                // the days an issue waits on a person before the summary says it stuck
	// RepeatedPercent: the share of a draft's words already said above it
	// past which it is not written (ADR-0039, amended).
	RepeatedPercent int
	// UndoneMax: the acts of a kind a person undoes, across the issues,
	// before that kind is proposed everywhere; ProposalsMax, the issues
	// waiting on a person before the role reads only those answered
	// (ADR-0038).
	UndoneMax    int
	ProposalsMax int
	// ChangedNeeds: a person's change to a Need or a Scope, or to an
	// imported file's lines, flags the issues built on it (ADR-0032); off
	// unless set (ADR-0038).
	ChangedNeeds bool
	// Gone are the settings the project still sets that the role no
	// longer reads: said, never silently ignored.
	Gone []string
	// Archived are the files no longer a source, as globs: an issue
	// imported from one is not flagged when its lines change (ADR-0032).
	Archived []string
	// SpecReview: the project's line runs the reviewer after the role, so
	// ready is held while the reviewer's important findings on the spec are
	// open (#128); set by the caller, from the routing.
	SpecReview bool
	// Tester: the project's line routes the tester, so a ready holds an
	// issue whose Validation no test can name (#855); set by the caller,
	// from the routing.
	Tester bool
	// Read is what the run read the backlog with, kept with each act it
	// does (ADR-0046); set by the caller, from the run.
	Read Read
	// Priority and Effort: where the project keeps each axis, as its
	// settings say (ADR-0040); unset, workline's own priority labels, and
	// no effort read.
	Priority, Effort scale.Setting
	// CodeRead are the issues whose code this run gave the agent: an
	// effort is estimated on them only (ADR-0040); set by the caller,
	// from what pre wrote (CodeReadFile).
	CodeRead []int
	// CodeGiven are the files whose code this run gave the agent, by
	// issue (the code picker, ADR-0063 §8): sources naming only those
	// leave nothing to read again (#1089). Set by the caller, from what
	// pre wrote (CodeGivenFile).
	CodeGiven map[int][]string
	// RunAgain: the run is one the line started again at once for the
	// code its agent said it lacked (the input `needs`, ADR-0063 §6),
	// those files given to the issue the event is about (#1146). Set by
	// the caller, from the run's input.
	RunAgain bool
	// Notes are the agent's notes of this run, as it wrote them: the
	// reason said on an issue it left with nothing (ADR-0059, decision 1).
	Notes []string
	// Scope are the issues an event woke the run for (ADR-0059): only
	// their records are read and written (#804); none, every open
	// issue's. Set by the caller, from what pre wrote (ScopeFile).
	Scope []int
	// RevisitFrom: on a blocked issue the line woke the role on, the
	// state it was blocked from, "" unknown: where an unblock may send it
	// besides refine (ADR-0059, amended). Set by the caller, from the
	// run's input.
	RevisitFrom string
	// Wait: how long a question to a person, or a draft no person
	// accepted, waits before the role goes on with its assumption
	// (acts.ask.wait, ADR-0060): never at cautious, 24 h at normal, at
	// once at enterprising.
	Wait Delay
	// Kinds: the project's labels per kind, the first that exists set by
	// the kind act (`kinds`, ADR-0039 (c)); none for a kind, KindLabels'.
	Kinds map[string][]string
	// Untestable: the label of an issue the line cannot test, never moved
	// to ready and never offered next; "" when unset.
	Untestable string
	// Sized: the issue the event names, 0 for none; SizeAsked, the line
	// asked the role on its size (the input `size`). A split `too-big`
	// holds on that issue alone, asked or in refine, its size predicted
	// at ready (ADR-0064, §2). Set by the caller, from the run.
	Sized     int
	SizeAsked bool
	// Symptom reads the tester's proof of a bug's parent's symptom, on
	// the issue (ReadSymptom, #1212); nil, none is read. Tested says
	// whether the tester's Draft of an issue holds its tests: a bug is
	// split only then; nil, not known, as before. Set by the caller.
	Symptom func(issue int) (Symptom, bool, error)
	Tested  func(issue int) (bool, error)
	// ModeSet are the kinds whose mode the project wrote itself, even
	// equal to the level's: a `split` it turned off is never turned on for
	// an issue's size (ADR-0064, §3, the panel of 2026-11-08).
	ModeSet []string
}

// Detects says whether the settings ask where the project keeps an axis:
// the forge's labels are then read to find it (Where).
func (c Config) Detects() bool { return c.Priority.Set() || c.Effort.Set() }

// Read is what a run of the role read: the commit and each open issue's
// body, as its pre step wrote them (ReadFile), and the agents and models
// the run asked, the engine's to say.
type Read struct {
	At     string         `yaml:"at"`
	Bodies map[int]string `yaml:"bodies,omitempty"` // each open issue's body, by its digest (BodyDigest)
	Model  string         `yaml:"-"`
}

// KindMode is one kind of act's mode in a run, and where it comes from.
type KindMode struct {
	Kind   string
	Mode   string
	Max    int
	Drafts string // refine: Need and Validation proposed when "propose"
	Origin string
}

// Modes lists each kind of act's mode, the kinds demoted proposed whatever
// the level or the setting.
func (c Config) Modes(demoted []string) []KindMode {
	var out []KindMode
	for _, kind := range ActKinds {
		if kind == "effort" && !c.Effort.Set() {
			continue // read nowhere, said nowhere (ADR-0040)
		}
		s, ok := c.Acts[kind]
		if !ok {
			s = Setting{Mode: Propose}
		}
		m := KindMode{Kind: kind, Mode: s.Mode, Max: s.Max, Drafts: s.Drafts, Origin: c.Origins[kind]}
		if m.Origin == "" {
			m.Origin = FromSetting // not in the role's settings: the project removed it
		}
		if slices.Contains(demoted, kind) && m.Mode == Act {
			m.Mode, m.Origin = Propose, FromDemoted
		}
		out = append(out, m)
	}
	return out
}

// ActKinds are the kinds of act as the settings name them, in the order the
// task and the report list them.
var ActKinds = []string{"sources", "close-duplicate", "close-obsolete", "milestone", "order", "effort", "kind", "size", "refine", "ready", "ask", "split", "depend", "rename", "open"}

// Say says one kind's mode in a few words: "act, 5 a run (level)".
func (m KindMode) Say() string {
	what := m.Mode
	if m.Mode == Act && m.Max > 0 {
		what = fmt.Sprintf("act, %d a run", m.Max)
	}
	if m.Kind == "refine" && m.Mode == Act && m.Drafts == Propose {
		what += fmt.Sprintf(", %s and %s drafts proposed", worktext.Name(worktext.Need), worktext.Name(worktext.Validation))
	}
	what += " (" + m.Origin + ")"
	if strings.HasPrefix(m.Kind, "close-") && m.Mode == Off {
		what += "; write one all the same when the evidence settles it: said on the issue for a person to close, never closed by the role"
	}
	if m.Kind == "split" && m.Mode == Off {
		what += "; on, `too-big: true`, for an issue the task says is past its size"
	}
	return what
}
