package acts

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// AutonomyLevels are the autonomy levels a project may pick.
var AutonomyLevels = []string{record.Cautious, record.Normal, record.Enterprising}

// GoneSettings are the settings the role no longer reads, each with why:
// a project still setting one is told so.
var GoneSettings = map[string]string{
	// The pause lived on the report, gone (ADR-0038).
	"ignored-runs-max": "the role keeps no report, and never pauses",
	// Its own weekly issue, folded into every role's (ADR-0046).
	"weekly-sample": "the weekly sample of every role's acts draws the product owner's, and says the level they suggest",
}

// byLevel is the setting the engine adds beside a role's own: its settings
// as the level alone gives them (role.ByLevel).
const byLevel = "by-level"

// projectSet is the project's own settings for the role, as written
// (role.ProjectSet).
const projectSet = "project-set"

// levelFrom is the setting the engine adds beside it: where the level
// comes from (role.LevelFrom).
const levelFrom = "level-from"

// ScopeFile is where, in the run's folder, pre lists the issues an event
// woke the run for: none on a run over the whole backlog.
const ScopeFile = "scope"

// CodeReadFile is where, in the run's folder, pre lists the issues whose
// code it gave the agent.
const CodeReadFile = "code-read"

// CodeGivenFile is where, in the run's folder, pre lists the files whose
// code it gave the agent: a line an issue, its number then the paths.
const CodeGivenFile = "code-given"

// ReadFile is where, in the run's folder, the role's pre step writes what
// it read.
const ReadFile = "read.yaml"

// ReadConfig reads the role's settings: the level, the acts, the moved
// share, what the summary lists first, the undoing, the proposals waiting
// and how much a draft may repeat. A level that is none of them, or a
// number that does not read, is an error, never read as a default
// (principle 12); a number out of its range is said (OutOfRange).
func ReadConfig(settings map[string]any) (record.Config, error) {
	c := record.Config{Level: record.Cautious, Acts: Settings(settings), Origins: map[string]string{},
		MovedPercent: MovedPercent(settings), NextMax: NextMax, StuckDays: StuckDays,
		UndoneMax: UndoneMax, ProposalsMax: ProposalsMax, RepeatedPercent: RepeatedPercentMax}
	if v, ok := settings["autonomy"]; ok && v != nil {
		s, _ := v.(string)
		if !slices.Contains(AutonomyLevels, s) {
			return c, fmt.Errorf("autonomy: %v is not one of %s", v, strings.Join(AutonomyLevels, ", "))
		}
		c.Level = s
	}
	if from, ok := settings[levelFrom].(map[string]any); ok {
		c.LevelFrom, _ = from["autonomy"].(string)
	}
	for _, name := range slices.Sorted(maps.Keys(GoneSettings)) {
		if v, ok := settings[name]; ok && v != nil {
			// A project still setting one is told, never silently ignored
			// (principle 12).
			c.Gone = append(c.Gone, name)
		}
	}
	var err error
	if c.Priority, err = scale.ReadSetting(scale.Priority, settings[scale.Priority.Axis]); err != nil {
		return c, err
	}
	if c.Effort, err = scale.ReadSetting(scale.Effort, settings[scale.Effort.Axis]); err != nil {
		return c, err
	}
	if v, ok := settings["changed-needs"]; ok && v != nil {
		b, isBool := v.(bool)
		if !isBool {
			return c, fmt.Errorf("changed-needs: %v is not true or false", v)
		}
		c.ChangedNeeds = b
	}
	// A number out of the range expected is said and run with: as set
	// where it can run, else the nearest value that does (a count under
	// the least it needs, a share past 100 percent). Only a value that
	// does not read as a whole number stops the run.
	for _, b := range []struct {
		name     string
		min, max int
		share    bool // a percent: past 100 cannot run
		to       *int
	}{{"next-max", 0, NextMaxLimit, false, &c.NextMax}, {"stuck-days", 1, StuckDaysLimit, false, &c.StuckDays},
		{"undone-max", 1, UndoneMaxLimit, false, &c.UndoneMax}, {"proposals-max", 1, ProposalsMaxLimit, false, &c.ProposalsMax},
		{"repeated-percent-max", 1, 100, true, &c.RepeatedPercent}} {
		if v, ok := settings[b.name]; ok && v != nil {
			n, isNumber := whole(v)
			if !isNumber {
				return c, fmt.Errorf("%s: %v is not a whole number", b.name, v)
			}
			*b.to = n
			said := fmt.Sprintf("%s: %d is out of the range expected, %d to %d", b.name, n, b.min, b.max)
			switch {
			case n < b.min:
				*b.to = b.min
				c.OutOfRange = append(c.OutOfRange, fmt.Sprintf("%s; run with %d, the least it runs with", said, b.min))
			case n > b.max && b.share:
				*b.to = b.max
				c.OutOfRange = append(c.OutOfRange, fmt.Sprintf("%s; run with %d, a share being 100 percent at most", said, b.max))
			case n > b.max:
				c.OutOfRange = append(c.OutOfRange, said+"; run with it as set")
			}
		}
	}
	if v, ok := settings["archived"]; ok && v != nil {
		list, isList := v.([]any)
		for _, x := range list {
			s, isText := x.(string)
			if !isText || strings.TrimSpace(s) == "" {
				isList = false
				break
			}
			c.Archived = append(c.Archived, s)
		}
		if !isList {
			return c, fmt.Errorf("archived: %v is not a list of file paths or globs", v)
		}
	}
	acts, _ := settings["acts"].(map[string]any)
	ask, _ := acts["ask"].(map[string]any)
	if c.Wait, err = record.ReadWait(ask["wait"]); err != nil {
		return c, err
	}
	c.Kinds = KindNames(settings)
	if v, ok := settings["untestable-label"]; ok && v != nil {
		s, isText := v.(string)
		if !isText {
			return c, fmt.Errorf("untestable-label: %v is not a label name", v)
		}
		c.Untestable = strings.TrimSpace(s)
	}
	own, _ := settings[projectSet].(map[string]any)
	ownActs, _ := own["acts"].(map[string]any)
	for kind, v := range ownActs {
		if m, ok := v.(map[string]any); ok && m["mode"] != nil {
			c.ModeSet = append(c.ModeSet, kind)
		}
	}
	level, _ := settings[byLevel].(map[string]any)
	preset := Settings(level)
	for kind, s := range c.Acts {
		c.Origins[kind] = record.FromLevel
		if p, ok := preset[kind]; level != nil && (!ok || !same(s, p)) {
			c.Origins[kind] = record.FromSetting
		}
	}
	return c, nil
}

// whole reads a setting's whole number: 2.5, from JSON, is none —
// never cut to 2.
func whole(v any) (int, bool) {
	if f, ok := v.(float64); ok && f != float64(int(f)) {
		return 0, false
	}
	return number(v)
}

// same says whether two settings of a kind say the same.
func same(a, b record.Setting) bool {
	days := func(s record.Setting) int {
		if s.Days == nil {
			return -1
		}
		return *s.Days
	}
	return a.Mode == b.Mode && a.Max == b.Max && a.Rounds == b.Rounds && a.Drafts == b.Drafts &&
		days(a) == days(b) && slices.Equal(a.Exempt, b.Exempt)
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
func Modes(c record.Config, demoted []string) []KindMode {
	var out []KindMode
	for _, kind := range record.ActKinds {
		if kind == "effort" && !c.Effort.Set() {
			continue // read nowhere, said nowhere (ADR-0040)
		}
		s, ok := c.Acts[kind]
		if !ok {
			s = record.Setting{Mode: record.Propose}
		}
		m := KindMode{Kind: kind, Mode: s.Mode, Max: s.Max, Drafts: s.Drafts, Origin: c.Origins[kind]}
		if m.Origin == "" {
			m.Origin = record.FromSetting // not in the role's settings: the project removed it
		}
		if slices.Contains(demoted, kind) && m.Mode == record.Act {
			m.Mode, m.Origin = record.Propose, record.FromDemoted
		}
		out = append(out, m)
	}
	return out
}

// Say says one kind's mode in a few words: "act, 5 a run (level)".
func (m KindMode) Say() string {
	what := m.Mode
	if m.Mode == record.Act && m.Max > 0 {
		what = fmt.Sprintf("act, %d a run", m.Max)
	}
	if m.Kind == "refine" && m.Mode == record.Act && m.Drafts == record.Propose {
		what += fmt.Sprintf(", %s and %s drafts proposed", worktext.Name(worktext.Need), worktext.Name(worktext.Validation))
	}
	what += " (" + m.Origin + ")"
	if strings.HasPrefix(m.Kind, "close-") && m.Mode == record.Off {
		what += "; write one all the same when the evidence settles it: said on the issue for a person to close, never closed by the role"
	}
	if m.Kind == "split" && m.Mode == record.Off {
		what += "; on, `too-big: true`, for an issue the task says is past its size"
	}
	return what
}
