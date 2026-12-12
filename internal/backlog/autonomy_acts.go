package backlog

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// AutonomyLevels are the autonomy levels a project may pick.
var AutonomyLevels = []string{record.Cautious, record.Normal, record.Enterprising}

// GoneSettings are the settings the role no longer reads, each with why:
// a project still setting one is told so.
var GoneSettings = map[string]string{
	// The pause lived on the report, gone (ADR-0038).
	"ignored-runs-max": "the role keeps no report, and never pauses (ADR-0038)",
	// Its own weekly issue, folded into every role's (ADR-0046).
	"weekly-sample": "the weekly sample of every role's acts draws the product owner's, and says the level they suggest (ADR-0046)",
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
// and how much a draft may repeat. A level or a number out of range is an error, never read as a
// default (principle 12).
func ReadConfig(settings map[string]any) (record.Config, error) {
	c := record.Config{Level: record.Normal, Acts: Settings(settings), Origins: map[string]string{},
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
	for _, b := range []struct {
		name     string
		min, max int
		to       *int
	}{{"next-max", 0, NextMaxLimit, &c.NextMax}, {"stuck-days", 1, StuckDaysLimit, &c.StuckDays},
		{"undone-max", 1, UndoneMaxLimit, &c.UndoneMax}, {"proposals-max", 1, ProposalsMaxLimit, &c.ProposalsMax},
		{"repeated-percent-max", 1, 100, &c.RepeatedPercent}} {
		if v, ok := settings[b.name]; ok && v != nil {
			n, isNumber := whole(v)
			if !isNumber || n < b.min || n > b.max {
				return c, fmt.Errorf("%s: %v is not a number from %d to %d", b.name, v, b.min, b.max)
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
