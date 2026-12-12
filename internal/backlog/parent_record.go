package backlog

import (
	"regexp"
	"slices"
	"strconv"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// taskRef is a task list's item naming one issue: "- [ ] #13".
var taskRef = regexp.MustCompile(`(?m)^\s*[-*+] \[[ xX]\] #(\d+)\b`)

// Parts are an issue's children as the forge shows them, one rule for the
// report, the order and the comment: its relation (GitHub's sub-issues,
// GitLab's tasks) and the task list under "## Sub-issues" in its body —
// where a split links its children, or lists them. A part a person
// unlinked is no longer one.
func Parts(is forge.Issue) []int {
	return SplitInto(is, nil)
}

// SplitInto are its parts and the children the role's split recorded in
// its state (st may be nil): never closed by the role, nor split again.
func SplitInto(is forge.Issue, st *State) []int {
	var out []int
	add := func(n int) {
		if n != is.ID && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	for _, n := range is.Children {
		add(n)
	}
	for _, m := range taskRef.FindAllStringSubmatch(worktext.Sections(is.Body)["Sub-issues"], -1) {
		if n, err := strconv.Atoi(m[1]); err == nil {
			add(n)
		}
	}
	if st != nil {
		for _, n := range st.Split {
			add(n)
		}
	}
	slices.Sort(out)
	return out
}
