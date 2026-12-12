package backlog

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// A person's text on top is its Need, whatever it opens on (#2554): the
// line's word on an issue left unrefined never says it lacks one, as the
// product owner's task says it has one. A role's text on top is not.
func TestMissingAPersonsTextOnTopIsItsNeed(t *testing.T) {
	rest := "\n\n## Validation\n\n- **One urgent:** Given two urgent issues, When the line ticks, Then one keeps Urgent.\n\n## Scope\n\n- `internal/line/states.go`"
	for _, c := range []struct {
		name string
		is   forge.Issue
		st   *record.State
		want []string
	}{
		// #2342's opening: a bold label, no heading.
		{"a bold label", forge.Issue{Author: "ann", Body: "**Need:** a maintainer needs at most one Urgent issue at a time." + rest}, &record.State{}, nil},
		// #1945's opening: a plain label.
		{"a plain label", forge.Issue{Author: "ann", Body: "Need: a maintainer whose heartbeat stops is told so." + rest}, &record.State{}, nil},
		// #2398's opening: another label.
		{"another label", forge.Issue{Author: "ann", Body: "Hurts the builder: a run lost to a quota is not run again." + rest}, &record.State{}, nil},
		{"no label", forge.Issue{Author: "ann", Body: "Exports lose their last row." + rest}, nil, nil},
		{"a person's, no Validation", forge.Issue{Author: "ann", Body: "Exports lose their last row.\n\n## Scope\n\n- `src/export.go`"}, &record.State{}, []string{"Validation"}},
		{"no text on top", forge.Issue{Author: "ann", Body: rest}, &record.State{}, []string{"Need"}},
		{"a role's text on top", forge.Issue{Author: "workline-app[bot]", Body: "The loop ends early." + rest + "\n\n<!-- workline:opened-by=reviewer -->"}, nil, []string{"Need"}},
	} {
		if got := record.Missing(c.is, c.st); !slices.Equal(got, c.want) {
			t.Errorf("%s: lacks %q, want %q", c.name, got, c.want)
		}
	}
}
