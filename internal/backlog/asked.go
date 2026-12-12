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

// Written records a body the engine or a role wrote over the body read
// just before, as Keep does; with a question open, the mark of the ask
// moves onto it, and the lines the write added are the line's, never a
// person's answer. Lines already in read stay as they were: a person's
// edit there stays theirs, read later in a quote (#2790).
func (s *State) Written(read, body string) {
	s.Keep(body)
	if s.AskedOn == "" {
		return
	}
	s.AskedOn = BodyDigest(body)
	had := lineDigests(read)
	for _, d := range lineDigests(body) {
		if _, ok := slices.BinarySearch(had, d); !ok {
			s.AskedLines = append(s.AskedLines, d)
		}
	}
	slices.Sort(s.AskedLines)
	s.AskedLines = slices.Compact(s.AskedLines)
}

// writtenSince says whether the words want (squeezed) lie on lines of body
// absent from the body asked on and from every body the line wrote since:
// lines a person wrote or changed, read in runs of consecutive lines.
func (s *State) WrittenSince(body, want string) bool {
	if len(s.AskedLines) == 0 || want == "" {
		return false
	}
	var run []string
	found := false
	flush := func() {
		if len(run) > 0 && strings.Contains(Squeeze(strings.Join(run, " ")), want) {
			found = true
		}
		run = run[:0]
	}
	for _, l := range strings.Split(body, "\n") {
		t := Squeeze(l)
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
		if t := Squeeze(l); t != "" {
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
