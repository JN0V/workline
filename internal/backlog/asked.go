package backlog

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
)

// Asked records in the state the body the role asks its reporter on: its
// digest, and its lines' (answerQuoted).
func (s *State) Asked(body string) {
	s.AskedOn = BodyDigest(body)
	s.AskedLines = lineDigests(body)
}

// Written records a body the engine or a role wrote, as Keep does; with a
// question open, the mark of the ask moves onto it: its lines are the
// line's, never a person's answer. A person's edit made before that write
// is then read as an answer only in a comment of theirs.
func (s *State) Written(body string) {
	s.Keep(body)
	if s.AskedOn == "" {
		return
	}
	s.AskedOn = BodyDigest(body)
	s.AskedLines = append(s.AskedLines, lineDigests(body)...)
	slices.Sort(s.AskedLines)
	s.AskedLines = slices.Compact(s.AskedLines)
}

// writtenSince says whether the words want (squeezed) lie on lines of body
// absent from the body asked on and from every body the line wrote since:
// lines a person wrote or changed, read in runs of consecutive lines.
func (s *State) writtenSince(body, want string) bool {
	if len(s.AskedLines) == 0 || want == "" {
		return false
	}
	var run []string
	found := false
	flush := func() {
		if len(run) > 0 && strings.Contains(squeeze(strings.Join(run, " ")), want) {
			found = true
		}
		run = run[:0]
	}
	for _, l := range strings.Split(body, "\n") {
		t := squeeze(l)
		if t == "" {
			continue
		}
		if _, old := slices.BinarySearch(s.AskedLines, lineDigest(t)); old {
			flush()
			continue
		}
		run = append(run, t)
	}
	flush()
	return found
}

// lineDigests are the sorted digests of a body's lines that hold words.
func lineDigests(body string) []string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if t := squeeze(l); t != "" {
			out = append(out, lineDigest(t))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func lineDigest(line string) string {
	sum := sha256.Sum256([]byte(line))
	return fmt.Sprintf("%x", sum[:4])
}
