package forge

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The state comment, decided in docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md,
// §1 and §2: one comment of workline's own an
// issue or a merge request, a section a role's sticky key, a short dated
// history at its end. Each section is the comment it was, body and
// marker, under the digest of what workline wrote: one a person edited no
// longer matches it, and is read as edited (Kept.Unread).
var (
	stateHead   = Marker("state")
	historyMark = Marker("history")
	sectionRe   = regexp.MustCompile(`(?m)^<!-- workline:section ([0-9a-f]+) -->\n#### [^\n]*\n\n`)
	stickyRe    = regexp.MustCompile(`<!-- workline:sticky=.*? -->`)
)

const (
	stateLimit = 65536 // GitHub's, in characters
	historyMax = 10
)

// stateSettle is how long a write waits before reading the comment back:
// a write another run made meanwhile has landed by then (two writers).
var stateSettle = 300 * time.Millisecond

// inState says whether a sticky comment keyed by marker is a section: a
// role's, never a wait for a person (merge-waits=…) nor the line's
// needs-spent, kept their own comment until the calls (#2350, #2351), nor
// the gates' summary of a push, no role's.
func inState(marker string) bool {
	return stickyRe.MatchString(marker) && marker != Marker("sticky=line/needs-spent") && marker != GatesMarker
}

// stickyOf is the last sticky marker a comment carries, its key.
func stickyOf(body string) string {
	all := stickyRe.FindAllString(body, -1)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1]
}

// apart: the product owner's state, posted anew (Renew), stays its own
// comment where it is one: never folded, edited where it is.
func apart(marker string) bool { return marker == Marker("sticky=product-owner/state") }

// section is a role's part of the state comment; sum, the digest it was
// read under when it no longer matches its text, a person's edit: kept
// as read on a rewrite, the section still read as edited until its role
// writes it again; "" when it matches, rendered under its digest.
type section struct{ marker, text, sum string }

func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:6]) }

// parseState reads a state comment's sections, and its history lines.
func parseState(body string) (secs []section, history []string) {
	// A person's edit in the browser sends each line ending as \r\n.
	body, hist, _ := strings.Cut(strings.ReplaceAll(body, "\r\n", "\n"), historyMark)
	for _, l := range strings.Split(hist, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "- ") {
			history = append(history, l)
		}
	}
	idx := sectionRe.FindAllStringSubmatchIndex(body, -1)
	for i, m := range idx {
		end := len(body)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		text := strings.TrimSpace(body[m[1]:end])
		s := section{stickyOf(text), text, ""}
		if sum := body[m[2]:m[3]]; sum != digest(text) {
			s.sum = sum
		}
		secs = append(secs, s)
	}
	return secs, history
}

func roleOf(marker string) string {
	k := strings.TrimSuffix(strings.TrimPrefix(marker, "<!-- workline:sticky="), " -->")
	k, _, _ = strings.Cut(k, "/")
	k, _, _ = strings.Cut(k, " ")
	return k
}

func renderState(secs []section, history []string) string {
	var b strings.Builder
	b.WriteString(stateHead + "\n")
	for _, s := range secs {
		sum := s.sum
		if sum == "" {
			sum = digest(s.text)
		}
		fmt.Fprintf(&b, "<!-- workline:section %s -->\n#### %s\n\n%s\n\n", sum, roleOf(s.marker), s.text)
	}
	if len(history) > 0 {
		b.WriteString(historyMark + "\n---\n\n" + strings.Join(history, "\n") + "\n")
	}
	return b.String()
}

// unfold hands each section of a state comment to its readers as the
// comment it was; a section a person edited keeps the comment's editor,
// the others none (Kept).
func unfold(notes []Note) []Note {
	var out []Note
	for _, n := range notes {
		if !strings.HasPrefix(n.Body, stateHead) {
			out = append(out, n)
			continue
		}
		secs, _ := parseState(n.Body)
		for _, s := range secs {
			m := n
			m.Body, m.intact = s.text, s.sum == ""
			if m.intact {
				m.Editor = ""
			} else if m.Editor == "" {
				m.Editor = "someone"
			}
			out = append(out, m)
		}
	}
	return out
}

// Sections is a comment's body as its readers get it: a state comment,
// each of its sections, the comment it was, its history aside; any other,
// itself.
func Sections(body string) []string {
	if !strings.HasPrefix(body, stateHead) {
		return []string{body}
	}
	secs, _ := parseState(body)
	out := make([]string, len(secs))
	for i, s := range secs {
		out[i] = s.text
	}
	return out
}

// statePlan is a write of the state comment: the comment edited (-1:
// posted), its new body, and the older comments folded in, to delete.
type statePlan struct {
	at   int
	body string
	fold []int
}

// planState writes body under marker into notes' state comment, workline's
// own: its older own comments of a key folded in, a person's left. ok
// false: nothing to write; apart true: the marker's own comment is kept.
func planState(notes []Note, own Own, body, marker string, create bool, now time.Time) (p statePlan, ok, kept bool) {
	p.at = -1
	if apart(marker) && slices.ContainsFunc(notes, func(n Note) bool {
		return !strings.HasPrefix(n.Body, stateHead) && strings.Contains(n.Body, marker)
	}) {
		return p, false, true
	}
	var secs []section
	var history []string
	if p.at = stateAt(notes, own); p.at >= 0 {
		secs, history = parseState(notes[p.at].Body)
	}
	add := func(s section) {
		if !slices.ContainsFunc(secs, func(o section) bool { return o.marker == s.marker }) {
			secs = append(secs, s)
		}
	}
	text := body + "\n\n" + marker
	for i, n := range notes {
		mk := stickyOf(n.Body)
		switch {
		case i == p.at || !own.Wrote(n):
		case strings.HasPrefix(n.Body, stateHead): // another writer's at once: one comment again
			more, _ := parseState(n.Body)
			for _, s := range more {
				add(s)
			}
			p.fold = append(p.fold, i)
		case mk == "" || apart(mk) || !inState(mk):
		default:
			s := section{mk, strings.TrimSpace(n.Body), ""}
			if n.Editor != "" && !own.Wrote(Note{Author: n.Editor}) {
				s.sum = "0" // a person edited it last: folded, still read as edited
			}
			add(s)
			p.fold = append(p.fold, i)
		}
	}
	folded := len(p.fold) > 0
	if p.at < 0 && folded { // the first folded becomes it: an edit, no mail
		p.at, p.fold = p.fold[0], p.fold[1:]
	}
	at := slices.IndexFunc(secs, func(s section) bool { return s.marker == marker })
	changed := at >= 0 && secs[at].text != text || at < 0 && create
	switch {
	case !changed && !folded:
		return p, false, false
	case at >= 0:
		secs[at].text, secs[at].sum = text, ""
	case create:
		secs = append(secs, section{marker, text, ""})
	}
	if changed {
		history = append(history, fmt.Sprintf("- %s %s: %s", now.UTC().Format("2006-01-02 15:04")+" UTC", roleOf(marker), sentence(body)))
	}
	history = history[max(0, len(history)-historyMax):]
	p.body = renderState(secs, history)
	if utf8.RuneCountInString(p.body) > stateLimit {
		p.body = cutState(secs)
	}
	return p, true, false
}

// cutState fits the comment to the forge's limit: the history goes
// first, then the largest section is cut, saying so; still over, as
// when two sections near half the limit each leave it, the next largest
// is cut too, down to the same length: the longest length every section
// may keep with the comment within the limit.
func cutState(secs []section) string {
	if body := renderState(secs, nil); utf8.RuneCountInString(body) <= stateLimit {
		return body
	}
	at := func(keep int) string { // each section cut to keep characters at most
		cut := slices.Clone(secs)
		for i, s := range cut {
			r := []rune(strings.TrimSuffix(s.text, s.marker))
			if len(r) > keep {
				cut[i].text = string(r[:keep]) + fmt.Sprintf("\n\n*This section was cut: %d characters past the comment's limit left out.*\n\n", len(r)-keep) + s.marker
			}
		}
		return renderState(cut, nil)
	}
	lo, hi := 0, stateLimit // the longest keep within the limit
	for lo < hi {
		if mid := (lo + hi + 1) / 2; utf8.RuneCountInString(at(mid)) <= stateLimit {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return at(lo)
}

// sentence is a body's first sentence, as the history line says it.
func sentence(body string) string {
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(strings.ReplaceAll(strings.TrimLeft(l, "#*>-_ |"), "**", ""))
		if l == "" || strings.HasPrefix(l, "<!--") {
			continue
		}
		if i := strings.Index(l, ". "); i > 0 {
			l = l[:i+1]
		}
		if r := []rune(l); len(r) > 120 {
			l = string(r[:119]) + "…"
		}
		return l
	}
	return "updated its section."
}

// stateAt is the state comment own wrote that a write edits, the last;
// -1: none.
func stateAt(notes []Note, own Own) int {
	for i := len(notes) - 1; i >= 0; i-- {
		if own.Wrote(notes[i]) && strings.HasPrefix(notes[i].Body, stateHead) {
			return i
		}
	}
	return -1
}

// sectionOf is the text under marker in notes' state comment of own, the
// one a write edits; "" when it holds none.
func sectionOf(notes []Note, own Own, marker string) string {
	at := stateAt(notes, own)
	if at < 0 {
		return ""
	}
	secs, _ := parseState(notes[at].Body)
	if i := slices.IndexFunc(secs, func(s section) bool { return s.marker == marker }); i >= 0 {
		return secs[i].text
	}
	return ""
}

// writeState writes a section on a remote forge: read, write, read back
// after settle; a section another writer's edit lost is written again,
// and still lost, the write fails, for the next run to write it. The
// same section written by another writer since, neither what this one
// wrote nor what it read, is the later write: it stands. apart: the
// marker's own comment is kept, for the caller to edit. editors, who
// last edited each comment by its id, is asked only when one is folded.
func writeState(read func() ([]Note, error), editors func() (map[string]string, error), edit func(id, body string) error, post func(body string) error, del func(id string) error, own Own, body, marker string, create bool, settle time.Duration) (apart bool, err error) {
	want := body + "\n\n" + marker // the section as written: cut, when over the limit
	was := ""                      // the section as read before the last write
	for try := 0; ; try++ {
		notes, err := read()
		if err != nil {
			return false, err
		}
		// Written, or another writer's of the same section since: read
		// back after this one's write, it is neither, nor gone.
		now := sectionOf(notes, own, marker)
		if now == want || try > 0 && now != "" && now != was {
			return false, nil
		}
		was = now
		if try == 3 {
			return false, fmt.Errorf("the section %s of workline's comment was lost to another write %d times", marker, try)
		}
		p, ok, ap := planState(notes, own, body, marker, create || try > 0, time.Now())
		if len(p.fold) > 0 {
			by, err := editors()
			if err != nil {
				return false, fmt.Errorf("who last edited the comments to fold could not be read: %w", err)
			}
			for i := range notes {
				notes[i].Editor = by[notes[i].ID]
			}
			p, ok, ap = planState(notes, own, body, marker, create || try > 0, time.Now())
		}
		if !ok {
			return ap, nil
		}
		secs, _ := parseState(p.body)
		if i := slices.IndexFunc(secs, func(s section) bool { return s.marker == marker }); i >= 0 {
			want = secs[i].text
		}
		if p.at >= 0 {
			err = edit(notes[p.at].ID, p.body)
		} else {
			err = post(p.body)
		}
		if err != nil {
			return false, err
		}
		for _, i := range p.fold {
			if err := del(notes[i].ID); err != nil && !errors.Is(err, errNotFound) && !errors.Is(err, errForbidden) {
				return false, err
			}
		}
		time.Sleep(settle)
	}
}
