// Package udiff reads a unified diff: the files its headers name, as git
// writes them, and its hunks' headers. What a reader makes of the lines
// is its own.
package udiff

import (
	"regexp"
	"strconv"
	"strings"
)

// Name is the file a `---` or `+++` line names, rest the text after its
// marker: what follows a tab cut (git writes one after a name holding a
// space, other tools a date), a name git quotes read back, then side,
// "a/" or "b/", dropped. "/dev/null" names no file.
func Name(rest, side string) string {
	rest, _, _ = strings.Cut(strings.TrimSpace(rest), "\t")
	if strings.HasPrefix(rest, `"`) {
		if u, err := strconv.Unquote(rest); err == nil {
			rest = u
		}
	}
	return strings.TrimPrefix(rest, side)
}

// Hunk is a hunk's header, `@@ -Old,OldLines +New,NewLines @@`: a count
// left out is one.
type Hunk struct{ Old, OldLines, New, NewLines int }

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// ReadHunk reads a hunk's header; false for a line that is none.
func ReadHunk(l string) (Hunk, bool) {
	m := hunkHeader.FindStringSubmatch(l)
	if m == nil {
		return Hunk{}, false
	}
	n := func(s string) int {
		if s == "" {
			return 1
		}
		v, _ := strconv.Atoi(s)
		return v
	}
	return Hunk{Old: n(m[1]), OldLines: n(m[2]), New: n(m[3]), NewLines: n(m[4])}, true
}

// File is one file of git's diff: where it was and where it is, as its
// `---` and `+++` lines name them (Name), "" for a line it lacks; and its
// lines past its header, from its first hunk's.
type File struct {
	Old, New string
	Lines    []string
}

// Files splits git's diff output into its files. A file's `---` and `+++`
// lines are read in its header only, from its `diff --git` line to its
// first hunk: inside a hunk, a line removed that read `-- x` is `--- x`,
// a line, not a file. Lines before the first header are a File with no
// name.
func Files(diff string) []File {
	var out []File
	header := false
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			out, header = append(out, File{}), true
		case header && strings.HasPrefix(l, "--- "):
			out[len(out)-1].Old = Name(l[4:], "a/")
		case header && strings.HasPrefix(l, "+++ "):
			out[len(out)-1].New = Name(l[4:], "b/")
		case header && !hunkHeader.MatchString(l):
		default:
			if len(out) == 0 {
				out = append(out, File{})
			}
			header = false
			out[len(out)-1].Lines = append(out[len(out)-1].Lines, l)
		}
	}
	return out
}
