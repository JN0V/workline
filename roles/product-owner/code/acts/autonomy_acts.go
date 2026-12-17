package acts

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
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
	// A count opens the role's judgement, never a cut: each renamed so no
	// key reads as a limit (the owner's decision of 2026-12-16).
	"moved-percent-max":    "renamed moved-percent-weigh-at: past that share of the open issues moved in a run, the role weighs which moves matter most",
	"proposals-max":        "renamed proposals-weigh-at: past that many issues waiting on a person, the role weighs each new proposal; every issue is still read",
	"undone-max":           "renamed undone-weigh-at: past that many acts of a kind undone by people, the role weighs each act of that kind",
	"repeated-percent-max": "renamed repeated-percent-weigh-at: a draft past that share of words said above it is weighed by the role",
	"next-max":             "renamed next-listed: the ready issues the summary lists first, the rest counted",
}

// ReadRenamed are the renamed settings still read under their new name
// where a project sets the old one alone, said each run: a project's
// moved-percent-max was never read before it was renamed, so the value
// it set takes effect while it is told to rename it. Set beside its new
// name, the old one is gone.
var ReadRenamed = map[string]string{"moved-percent-max": "moved-percent-weigh-at"}

// actMaxGone is said of an act's `max` a project still sets: renamed
// weigh-at, never read.
const actMaxGone = "renamed weigh-at: past that many acts of the kind in a run, the role weighs which matter most; none is cut"

// GoneSaid is why a gone setting is no longer read: an act's `max`
// (acts.<kind>.max), or one of GoneSettings.
func GoneSaid(name string) string {
	if strings.HasPrefix(name, "acts.") && strings.HasSuffix(name, ".max") {
		return actMaxGone
	}
	return GoneSettings[name]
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
// (principle 12); a count out of its range the engine said.
func ReadConfig(settings map[string]any) (record.Config, error) {
	c := record.Config{Level: record.Cautious, Acts: Settings(settings), Origins: map[string]string{},
		MovedPercent: MovedPercent, NextListed: NextListed, StuckDays: StuckDays,
		UndoneWeighAt: UndoneWeighAt, ProposalsWeighAt: ProposalsWeighAt, RepeatedPercent: RepeatedPercentWeighAt,
		SplitChildren: SplitChildren, TitleChars: TitleChars, MilestoneChars: MilestoneChars, SourcesNamed: SourcesNamed, BlockersNamed: BlockersNamed}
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
	// What the project set itself, the role's defaults aside, when the
	// engine says it.
	set, hasSet := settings[projectSet].(map[string]any)
	if !hasSet {
		set = settings
	}
	for _, name := range slices.Sorted(maps.Keys(GoneSettings)) {
		v, ok := settings[name]
		switch to := ReadRenamed[name]; {
		case !ok || v == nil:
		case to != "" && set[to] == nil:
			// Read under its new name, below, and said: never silently
			// ignored, nor silently read (principle 12).
			c.Renamed = append(c.Renamed, name)
		default:
			// A project still setting one is told, never silently ignored
			// (principle 12).
			c.Gone = append(c.Gone, name)
		}
	}
	if acts, ok := settings["acts"].(map[string]any); ok {
		for _, kind := range slices.Sorted(maps.Keys(acts)) {
			if m, ok := acts[kind].(map[string]any); ok && m["max"] != nil {
				c.Gone = append(c.Gone, "acts."+kind+".max")
			}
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
	// Its counts as the engine wrote them, run with: it says one out of
	// its range. One that does not read as a whole number stops the run.
	// One set under its old name alone is not the engine's: BoundRenamed.
	for _, b := range countsOf(&c) {
		name := b.name
		for _, old := range c.Renamed {
			if ReadRenamed[old] == b.name {
				name = old // its value set under its old name alone
			}
		}
		if v, ok := settings[name]; ok && v != nil {
			n, isNumber := whole(v)
			if !isNumber {
				return c, fmt.Errorf("%s: %v is not a whole number", name, v)
			}
			*b.to = n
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

// countOf is one of the role's counts: its settings name, and where
// record.Config keeps it.
type countOf struct {
	name string
	to   *int
}

// countsOf are c's counts, each under its settings name.
func countsOf(c *record.Config) []countOf {
	return []countOf{{"next-listed", &c.NextListed}, {"stuck-days", &c.StuckDays}, {"undone-weigh-at", &c.UndoneWeighAt},
		{"proposals-weigh-at", &c.ProposalsWeighAt}, {"repeated-percent-weigh-at", &c.RepeatedPercent}, {"moved-percent-weigh-at", &c.MovedPercent},
		{"split-children", &c.SplitChildren}, {"title-chars", &c.TitleChars}, {"milestone-chars", &c.MilestoneChars},
		{"sources-named", &c.SourcesNamed}, {"blockers-named", &c.BlockersNamed}}
}

// BoundRenamed runs each count c read under its old name alone
// (Renamed) through its new name's declaration in decls, the role's
// counts: the engine reads the new name only. Out of its range, the
// value is said in the engine's sentence, the old name in it, and run
// with as the engine runs a count (docs/spec/role-contract.md, "Counts").
func BoundRenamed(c *record.Config, decls map[string]count.Decl) ([]verdict.Finding, error) {
	var said []verdict.Finding
	for _, old := range c.Renamed {
		d, declared := decls[ReadRenamed[old]]
		if !declared {
			continue
		}
		for _, b := range countsOf(c) {
			if b.name != ReadRenamed[old] {
				continue
			}
			s, err := count.Load(map[string]count.Decl{old: d}, map[string]any{old: *b.to}, 1, 1)
			if err != nil {
				return nil, err
			}
			*b.to, _ = s.Int(old)
			said = append(said, s.Said()...)
		}
	}
	return said, nil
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
	return a.Mode == b.Mode && a.WeighAt == b.WeighAt && a.Rounds == b.Rounds && a.Drafts == b.Drafts &&
		days(a) == days(b) && slices.Equal(a.Exempt, b.Exempt)
}

// KindMode is one kind of act's mode in a run, and where it comes from.
// WeighAt: the acts of the kind a run past which the role weighs which
// matter most; Undone, the kind undone by people across the issues past
// undone-weigh-at: the role weighs each act of it.
type KindMode struct {
	Kind    string
	Mode    string
	WeighAt int
	Drafts  string // refine: Need and Validation proposed when "propose"
	Origin  string
	Undone  bool
}

// Modes lists each kind of act's mode; undone are the kinds people undid
// past undone-weigh-at, said, their mode kept: the role weighs each act.
func Modes(c record.Config, undone []string) []KindMode {
	var out []KindMode
	for _, kind := range record.ActKinds {
		if kind == "effort" && !c.Effort.Set() {
			continue // read nowhere, said nowhere (ADR-0040)
		}
		s, ok := c.Acts[kind]
		if !ok {
			s = record.Setting{Mode: record.Propose}
		}
		m := KindMode{Kind: kind, Mode: s.Mode, WeighAt: s.WeighAt, Drafts: s.Drafts, Origin: c.Origins[kind]}
		if m.Origin == "" {
			m.Origin = record.FromSetting // not in the role's settings: the project removed it
		}
		m.Undone = slices.Contains(undone, kind) && m.Mode == record.Act
		out = append(out, m)
	}
	return out
}

// Say says one kind's mode in a few words: "act, weigh-at 5 a run
// (level)".
func (m KindMode) Say() string {
	what := m.Mode
	if m.Mode == record.Act && m.WeighAt > 0 {
		what = fmt.Sprintf("act, weigh-at %d a run", m.WeighAt)
	}
	if m.Kind == "refine" && m.Mode == record.Act && m.Drafts == record.Propose {
		what += fmt.Sprintf(", %s and %s drafts proposed", worktext.Name(worktext.Need), worktext.Name(worktext.Validation))
	}
	what += " (" + m.Origin + ")"
	if strings.HasPrefix(m.Kind, "close-") && m.Mode == record.Off {
		what += "; write one all the same when the evidence settles it: said on the issue for a person to close, never closed by the role"
	}
	if m.Undone {
		what += "; people undid it often across the issues (undone-weigh-at): weigh each — act where the evidence is plain, `to-person` with why where a person should decide"
	}
	if m.Kind == "split" && m.Mode == record.Off {
		what += "; on, `too-big: true`, for an issue the task says is past its size"
	}
	return what
}
