package record

import (
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
)

// A changed need flags the open issues it touches (ADR-0032), as a
// requirements tool marks a link suspect when the item upstream changes:
// a person's change to an issue's Need or Scope, or to the lines of a file
// an issue was imported from, has the issues built on it read again or
// listed for a person; every act on them is proposed, never done alone.

// Watched are the sections whose change touches the issues built on an
// issue: what it needs, and the part of the code it holds.
var Watched = []worktext.Meaning{worktext.Need, worktext.Scope}

// Basis is what an issue's state keeps of its watched sections, to tell a
// person's change from the engine's: their text, the engine's own lines
// (a draft line, a blocked-by line) left out, each under its heading in
// the body.
func Basis(body string) map[string]string {
	have := worktext.ByMeaning(body)
	out := map[string]string{}
	for _, m := range Watched {
		var kept []string
		for _, l := range strings.Split(have[m].Text, "\n") {
			if !strings.Contains(l, "<!-- workline:") {
				kept = append(kept, l)
			}
		}
		if t := strings.TrimSpace(strings.Join(kept, "\n")); t != "" {
			out[have[m].Heading] = t
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// An issue's state records each section under the heading it had in the
// body, and is read by meaning (ADR-0039): a section the role wrote, or a
// person deleted, under a heading is the same section under any other
// heading of its meaning — one deleted under an old name is never written
// under a new one.

// RecordedUnder is the heading a section of meaning m is recorded under in one
// of the state's lists, keyed by heading, and what it holds there; "" when
// none.
func RecordedUnder(kept map[string]string, m worktext.Meaning) (string, string) {
	for _, h := range worktext.Headings.Of(m) {
		if v := kept[h]; v != "" {
			return h, v
		}
	}
	return "", ""
}

// wrote is the heading the role recorded writing a section of meaning m
// under, and the digest of what it wrote; "" when it wrote none.
func (s *State) wrote(m worktext.Meaning) (string, string) {
	if s == nil {
		return "", ""
	}
	return RecordedUnder(s.Wrote, m)
}

// SetWrote records that the role wrote a section under a heading, by its
// digest: in place of what it recorded under another heading of the same
// meaning.
func (s *State) SetWrote(name, digest string) {
	if s.Wrote == nil {
		s.Wrote = map[string]string{}
	}
	if m := worktext.MeaningOf(name); m != "" {
		for _, h := range worktext.Headings.Of(m) {
			delete(s.Wrote, h)
		}
	}
	s.Wrote[name] = digest
}

// KeptText is the text the state kept of a watched section, by its
// meaning, under whichever heading it was kept: "" when none.
func (s *State) KeptText(name string) string {
	if s == nil {
		return ""
	}
	_, text := RecordedUnder(s.Sections, worktext.MeaningOf(name))
	return text
}

// Keep records in the state the body the engine read or left: its digest,
// and its watched sections.
func (s *State) Keep(body string) {
	s.Body = BodyDigest(body)
	s.Sections = Basis(body)
	s.Deleted = DeletedSections(s, body)
}

// DeletedSections are the sections the role wrote (State.Wrote) that a
// person took out of the body since — the heading gone, or its text —,
// with those the state holds already: each a "no" for that section, never
// written again (ADR-0038).
func DeletedSections(s *State, body string) []string {
	if s == nil {
		return nil
	}
	out := slices.Clone(s.Deleted)
	have := worktext.ByMeaning(body)
	for _, m := range Layout() {
		if name, wrote := s.wrote(m); wrote != "" && strings.TrimSpace(have[m].Text) == "" && !worktext.Has(out, m) {
			out = append(out, name)
		}
	}
	return out
}
