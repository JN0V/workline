package record

import (
	"regexp"
	"strconv"
)

// Done is one act of the role's a person may undo: its issue, its kind, the
// value it had and the value the role set.
type Done struct {
	Issue int    `yaml:"issue,omitempty"` // left out in the issue's own state
	Act   string `yaml:"act"`
	Was   string `yaml:"was,omitempty"`
	Set   string `yaml:"set,omitempty"`
	Level string `yaml:"level,omitempty"` // the autonomy level it was done at
}

// Undo is an act a person undid, and what shows it.
type Undo struct {
	Issue    int    `yaml:"issue,omitempty"` // left out in the issue's own state
	Act      string `yaml:"act"`
	Evidence string `yaml:"evidence"`
	Day      string `yaml:"day,omitempty"` // when a run found it, YYYY-MM-DD: the weekly sample counts it against one act
}

// PartOf is the parent a split's part names, 0 for none (ParentOfPart).
func PartOf(body string) int { return ParentOfPart(body) }

// ParentOfPart is the parent a split's part names: the marker it was opened
// with (SplitKey), else the line the engine writes first (ChildBody); 0
// for none.
func ParentOfPart(body string) int {
	m := splitMarker.FindStringSubmatch(body)
	if m == nil {
		m = partOfLine.FindStringSubmatch(body)
	}
	if m == nil {
		return 0
	}
	id, _ := strconv.Atoi(m[1])
	return id
}

var (
	splitMarker = regexp.MustCompile(`<!-- workline:split=(\d+)/`)
	partOfLine  = regexp.MustCompile(`^\s*Part of #(\d+)\.`)
)
