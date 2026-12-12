package backlog

import (
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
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

// recorded is the heading a section of meaning m is recorded under in one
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

// BasisText is the text Basis keeps of a body's watched section, by its
// meaning: "" when the body has none.
func BasisText(body, name string) string {
	_, text := RecordedUnder(Basis(body), worktext.MeaningOf(name))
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

// Rewritten are the watched sections a person rewrote since the state was
// kept, spaces aside: a section written where there was none is not a
// change to what others were built on, nor is a state that kept none yet.
func Rewritten(st *State, body string) []string {
	if st == nil || st.Sections == nil {
		return nil
	}
	now := Basis(body)
	var out []string
	for _, m := range Watched {
		kept, old := RecordedUnder(st.Sections, m)
		name, text := RecordedUnder(now, m)
		if old == "" || Squeeze(old) == Squeeze(text) {
			continue
		}
		if name == "" {
			name = kept // gone from the body: named as it was kept
		}
		out = append(out, name)
	}
	return out
}

// How an issue is touched by a change.
const (
	TouchPart    = "part"    // a part of the changed issue: read again
	TouchWaits   = "waits"   // waits on it: listed for a person
	TouchSources = "sources" // names the same code: listed for a person
	TouchImport  = "import"  // opened from the lines that changed: read again
)

// Change is a change to what open issues were built on, as the record
// keeps it until a person ticks it seen or its issues are closed.
type Change struct {
	Issue int      `yaml:"issue"`               // the issue whose sections changed, or the one opened from the lines
	What  []string `yaml:"what,flow,omitempty"` // the sections a person rewrote
	Path  string   `yaml:"path,omitempty"`      // an imported file whose lines changed
	Lines string   `yaml:"lines,omitempty"`     // those lines then, and now: "7-8 → 7-9"
	Since string   `yaml:"since,omitempty"`     // the day it was found, YYYY-MM-DD
	Touch []Touch  `yaml:"touched"`             // the open issues it touches
	Was   string   `yaml:"was,omitempty"`       // the text before, for the agent (not kept in the record)
	Now   string   `yaml:"now,omitempty"`       // the text after, for the agent (not kept in the record)
}

// Touch is an open issue a change touches, and how.
type Touch struct {
	Issue int    `yaml:"issue"`
	How   string `yaml:"how"`
	Files string `yaml:"files,omitempty"` // the code shared, for TouchSources
	Read  bool   `yaml:"read,omitempty"`  // read again by the run that found it, with the change
}

// Key is the change's box in the report: an issue's sections and the
// lines it was imported from are two changes, which one run may find
// together.
func (c Change) Key() string {
	if c.Path != "" {
		return fmt.Sprintf("changed-lines/%d", c.Issue)
	}
	return fmt.Sprintf("changed/%d", c.Issue)
}

// said names the change in a line.
func (c Change) said() string {
	if c.Path != "" {
		return fmt.Sprintf("the lines of %s it was opened from, changed", c.Path)
	}
	return fmt.Sprintf("#%d's %s, changed by a person", c.Issue, strings.Join(c.What, " and "))
}

// Touched lists the open issues a change to issue id's sections touches,
// none twice, a part first: its open parts (read again), the open issues
// that wait on it, and — its Scope changed — those whose sources share a
// file with its own: a Need rewritten moves what is built on it, not
// every issue on the same code.
func Touched(id int, open []forge.Issue, sources map[int][]string, scope bool) []Touch {
	var out []Touch
	seen := map[int]bool{id: true}
	byID := map[int]forge.Issue{}
	for _, is := range open {
		byID[is.ID] = is
	}
	for _, n := range Parts(byID[id]) {
		if _, ok := byID[n]; ok && !seen[n] {
			seen[n] = true
			out = append(out, Touch{Issue: n, How: TouchPart})
		}
	}
	for _, is := range open {
		if !seen[is.ID] && slices.Contains(Blockers(is), id) {
			seen[is.ID] = true
			out = append(out, Touch{Issue: is.ID, How: TouchWaits})
		}
	}
	mine := files(sources[id])
	if !scope {
		mine = nil
	}
	for _, is := range open {
		if seen[is.ID] || len(mine) == 0 {
			continue
		}
		var shared []string
		for _, f := range files(sources[is.ID]) {
			if slices.Contains(mine, f) {
				shared = append(shared, f)
			}
		}
		if len(shared) > 0 {
			seen[is.ID] = true
			out = append(out, Touch{Issue: is.ID, How: TouchSources, Files: strings.Join(shared, ", ")})
		}
	}
	return out
}

// files are the paths sources name, a symbol aside.
func files(sources []string) []string {
	var out []string
	for _, s := range sources {
		p, _, _ := strings.Cut(s, "#")
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// importedFrom reads where an issue was imported from, as the import wrote
// it: its file and the lines it was opened from.
var importedFrom = regexp.MustCompile("[Oo]pened from `([^`]+)`, lines (\\d+) to (\\d+) by the ")

// Imported is the file and lines an issue was opened from by an import,
// ok false when its body no longer says so or holds no import key.
func Imported(body string) (path string, from, to int, ok bool) {
	if !strings.Contains(body, "<!-- workline:import=") {
		return "", 0, 0, false
	}
	m := importedFrom.FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, "<!-- workline:import="+m[1]+":") {
		return "", 0, 0, false
	}
	from, _ = strconv.Atoi(m[2])
	to, _ = strconv.Atoi(m[3])
	return m[1], from, to, from > 0 && to >= from
}

// hunk is one change of a diff with no context: old lines [Old, Old+OldN),
// new lines [New, New+NewN); with OldN 0, lines added after line Old.
type hunk struct{ Old, OldN, New, NewN int }

var hunkHead = regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func hunks(diff string) []hunk {
	var out []hunk
	for _, m := range hunkHead.FindAllStringSubmatch(diff, -1) {
		n := func(s string, def int) int {
			if s == "" {
				return def
			}
			v, _ := strconv.Atoi(s)
			return v
		}
		out = append(out, hunk{n(m[1], 0), n(m[2], 1), n(m[3], 0), n(m[4], 1)})
	}
	return out
}

// follow carries lines [from, to] of a file through a diff's hunks: where
// they are after it, and whether a hunk changed them — lines among them
// changed, removed, or added between two of them.
func follow(hs []hunk, from, to int) (nfrom, nto int, changed bool) {
	nfrom, nto = from, to
	shift := func(n int, last bool) int {
		d := 0
		for _, h := range hs {
			switch {
			case h.OldN == 0 && h.Old < n, h.OldN > 0 && h.Old+h.OldN-1 < n:
				d += h.NewN - h.OldN
			case h.OldN > 0 && h.Old <= n && n <= h.Old+h.OldN-1:
				// Inside a hunk: its first new line, or its last.
				if last {
					return h.New + h.NewN - 1 - n
				}
				if h.NewN == 0 {
					return h.New + 1 - n
				}
				return h.New - n
			}
		}
		return d
	}
	for _, h := range hs {
		if h.OldN == 0 && from <= h.Old && h.Old < to || h.OldN > 0 && h.Old <= to && from <= h.Old+h.OldN-1 {
			changed = true
		}
	}
	return from + shift(from, false), to + shift(to, true), changed
}

// LinesChange says whether a commit between base and head changed lines
// [from, to] of path as they were at opened — the commit the issue was
// opened at, its lines then — with the text at base and at head, and where
// the lines are now; an empty now when they are gone. A commit git cannot
// read — gone after a force-push, beyond a shallow clone — is an error,
// never read as no change.
func LinesChange(repo, path string, from, to int, opened, base, head string) (was, now string, nfrom, nto int, changed bool, err error) {
	diff := func(a, b string) []hunk {
		if err != nil {
			return nil
		}
		out, e := exec.Command("git", "-C", repo, "diff", "--no-ext-diff", "-U0", a, b, "--", path).Output()
		if e != nil {
			err = fmt.Errorf("git diff %s %s -- %s: %v", a, b, path, e)
			return nil
		}
		return hunks(string(out))
	}
	show := func(rev string, a, b int) string {
		out, err := exec.Command("git", "-C", repo, "show", rev+":"+path).Output()
		if err != nil || b < a {
			return ""
		}
		lines := strings.Split(string(out), "\n")
		if a < 1 || a > len(lines) {
			return ""
		}
		return strings.Join(lines[a-1:min(b, len(lines))], "\n")
	}
	if base != opened {
		from, to, _ = follow(diff(opened, base), from, to)
	}
	nfrom, nto, changed = follow(diff(base, head), from, to)
	if err != nil || !changed {
		return "", "", nfrom, nto, false, err
	}
	return show(base, from, to), show(head, nfrom, nto), nfrom, nto, true, nil
}

// readChanges reads the changes this run found — a file archived since
// aside —: an issue read again for one has every act on it proposed
// (ADR-0032). They are said in the job's summary when found; nothing of
// them is kept (ADR-0038).
func (p *Plan) readChanges(found []Change) {
	p.changedFor = map[int]Change{}
	for _, c := range found {
		if c.Path != "" && pathglob.Any(p.config.Archived, c.Path) {
			continue
		}
		for _, t := range c.Touch {
			if _, ok := p.changedFor[t.Issue]; t.Read && !ok {
				p.changedFor[t.Issue] = c // read with each change; the first names them
			}
		}
	}
}
