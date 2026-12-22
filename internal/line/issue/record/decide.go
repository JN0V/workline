package record

import (
	"crypto/sha256"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// PathLike is a path a text names: `src/a.go`, `docs/x.md`, a folder
// `internal/doctor`, a file named alone `csv.go`, or a link's address.
var PathLike = regexp.MustCompile(`[\w.-]+(?:/[\w.-]+)+|[\w-]+\.[A-Za-z]{1,5}\b`)

// fileLink is the part of a forge's address that shows a file or a
// folder of the repository: `…/blob/main/`, GitLab's `…/-/tree/HEAD/`.
var fileLink = regexp.MustCompile(`/(?:-/)?(?:blob|tree)/[^/]+/(.+)$`)

// RepoPath is the path of the repository a name stands for: a link's
// address to a file on the forge read as that file, the punctuation
// around it left out.
func RepoPath(p string) string {
	p, _, _ = strings.Cut(p, "#")
	if m := fileLink.FindStringSubmatch(p); m != nil {
		p = m[1]
	}
	p = strings.TrimPrefix(strings.Trim(p, "`'\""), "./")
	return strings.TrimRight(p, ".,;:/")
}

// Missing names the required sections an issue's body lacks, or has
// empty, st its product owner's state: the line's word on an issue left
// unrefined (#951). A person's text on top is its Need (NeedOnTop,
// #2554), whatever it opens on.
func Missing(is forge.Issue, st *State) []string { return MissingSections(is, st) }

// MissingSections names the required sections an issue's body lacks, or
// has empty; a person's text on top is its Need (NeedOnTop).
func MissingSections(is forge.Issue, st *State) []string {
	var lacks []string
	have := worktext.ByMeaning(is.Body)
	for _, m := range worktext.Required {
		if strings.TrimSpace(have[m].Text) == "" && (m != worktext.Need || !NeedOnTop(is, st)) {
			lacks = append(lacks, worktext.Name(m))
		}
	}
	return lacks
}

// LabelOr is the label the role set, or its usual name.
func (s *State) LabelOr() string {
	if s != nil && s.Label != "" {
		return s.Label
	}
	return LabelProposed
}

func Squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }

// Describe says one closing in a line, its evidence quoted.
func Describe(c Proposal, verb string) string {
	if c.Do == "open" {
		v := "Opened"
		if verb == "Close" {
			v = "Open"
		}
		return fmt.Sprintf("%s %q, from %s.", v, c.Title, c.Quote.Path)
	}
	if c.Do == "milestone" && c.Milestone == "" {
		return fmt.Sprintf("Move #%d out of the milestone %q, released: no open milestone to move it to. %s", c.Issue, c.From, strings.TrimSpace(c.Why))
	}
	if c.Do == "milestone" {
		return fmt.Sprintf("Put #%d in the milestone %q (was: %s): %s", c.Issue, c.Milestone, c.Before, strings.TrimSpace(c.Why))
	}
	if c.Do == "order" {
		return fmt.Sprintf("Set #%d's priority to %s (was: %s): %s", c.Issue, scale.Value(c.Priority), c.Before, strings.TrimSpace(c.Why))
	}
	if c.Do == "effort" {
		return fmt.Sprintf("Set #%d's effort to %s (was: %s): %s", c.Issue, scale.EffortValue(c.Effort), c.Before, strings.TrimSpace(c.Why))
	}
	done := verb != "Close"
	if !done && c.Spent {
		// The rounds spent: a person's to settle, with the reporter.
		what := "would ask: " + strings.TrimSpace(c.Questions)
		if c.Do == "refine" {
			what = "would propose its refined text again. " + strings.TrimSpace(c.Why)
		}
		return fmt.Sprintf("Settle #%d with its reporter, written to %d times already: answer them, refine it, or close it. The product owner %s", c.Issue, c.Round-1, what)
	}
	if c.Guard != "" && (c.Do == "unblock" || c.Do == "blocked") {
		return GuardSaid(c, done)
	}
	switch c.Do {
	case "size":
		return fmt.Sprintf("%s #%d `%s`: %s Every size target of its runs ×%d. Wrong? Take the label off; the role does not grant it again.", map[bool]string{true: "Granted", false: "Grant"}[done], c.Issue, TierLabel(c.Tier), strings.TrimSuffix(strings.TrimSpace(c.Why), ".")+".", TierFactor(c.Tier))
	case "kind":
		return fmt.Sprintf("%s #%d `%s`, a %s: %s Wrong? Change the label; the role does not set it again.", map[bool]string{true: "Labelled", false: "Label"}[done], c.Issue, c.KindLabel, c.IssueKind, strings.TrimSpace(c.Why))
	case "rename":
		return fmt.Sprintf("%s #%d from %q to %q: %s", map[bool]string{true: "Renamed", false: "Rename"}[done], c.Issue, c.Before, strings.TrimSpace(c.Title), strings.TrimSpace(c.Why))
	case "split":
		var titles []string
		for _, ch := range c.Into {
			titles = append(titles, fmt.Sprintf("%q", strings.TrimSpace(ch.Title)))
		}
		return fmt.Sprintf("Split #%d into %d issues: %s. %s", c.Issue, len(c.Into), strings.Join(titles, ", "), strings.TrimSpace(c.Why))
	case "refine":
		if c.ToReporter {
			return fmt.Sprintf("%s #%d's reporter (an outsider) the sections %s, in a comment: nothing written in the issue until they or a maintainer agree. %s", map[bool]string{true: "Proposed to", false: "Propose to"}[done], c.Issue, strings.Join(c.Added, ", "), strings.TrimSpace(c.Why))
		}
		var names []string
		lifted := slices.Contains(c.Added, DescriptionName)
		for _, n := range c.Added {
			switch {
			case n == DescriptionName:
				continue
			case lifted && worktext.MeaningOf(n) == worktext.Need:
				n += " (draft, from the text on top)"
			case Drafted(n):
				n += " (draft)"
			}
			names = append(names, n)
		}
		return fmt.Sprintf("%s #%d: %s. %s", map[bool]string{true: "Refined", false: "Refine"}[done], c.Issue, strings.Join(names, ", "), strings.TrimSpace(c.Why))
	case "ready":
		tail := ""
		if c.Proof != nil {
			// No test possible, said the tester: the kind picked in place
			// of its Draft, and why.
			tail += fmt.Sprintf(", proved by %s in place of new tests (%s)", c.Proof.Kind, strings.TrimSuffix(strings.TrimSpace(c.Proof.Reason), "."))
		}
		switch {
		case len(c.Assumed) > 0 && c.Answered != "":
			// Drafts taken on a person's answer the ready quotes (#3196),
			// its words on one line, as under the Assumptions.
			tail += fmt.Sprintf(", its %s taken as written on %s's answer, “%s”, said under %s", And(c.Assumed), c.Answered, strings.Join(strings.Fields(c.Quote.Text), " "), AssumptionsName)
		case len(c.Assumed) > 0:
			// Drafts no person accepted past the delay, weighed by the
			// role's agent (ADR-0060, amended).
			tail += fmt.Sprintf(", its %s taken as written after no answer, on the role's judgement, said under %s", And(c.Assumed), AssumptionsName)
		}
		return fmt.Sprintf("%s #%d to ready%s: %s", map[bool]string{true: "Moved", false: "Move"}[done], c.Issue, tail, strings.TrimSpace(c.Why))
	case "unready":
		if done {
			return fmt.Sprintf("Moved #%d back to refine (%s off, %s on; put %s back to undo): %s", c.Issue, LabelReady, LabelToRefine, LabelReady, strings.TrimSpace(c.Why))
		}
		return fmt.Sprintf("Move #%d back to refine (%s off, %s on): %s", c.Issue, LabelReady, LabelToRefine, strings.TrimSpace(c.Why))
	case "unblock":
		label := StateLabel(c.To)
		if done {
			return fmt.Sprintf("Moved #%d out of Blocked, to %s (%s off, %s on; put %s back to undo): %s", c.Issue, c.To, LabelBlocked, label, LabelBlocked, strings.TrimSpace(c.Why))
		}
		return fmt.Sprintf("Move #%d out of Blocked, to %s (%s off, %s on): %s", c.Issue, c.To, LabelBlocked, label, strings.TrimSpace(c.Why))
	case "weigh":
		return fmt.Sprintf("Weighed #%d, as the line asked: %s: %s", c.Issue, map[string]string{"go": "it goes on", "wait": "it waits", "person": "a person decides"}[Weighed(c)], strings.TrimSpace(c.Why))
	case "blocked":
		who := ""
		if c.Person {
			who = ", for a person to lift"
		}
		return fmt.Sprintf("Kept #%d blocked%s, read again: %s", c.Issue, who, strings.TrimSpace(c.Why))
	case "depend":
		return fmt.Sprintf("%s #%d as waiting on %s: %s", map[bool]string{true: "Marked", false: "Mark"}[done], c.Issue, IssueList(c.BlockedBy), strings.TrimSpace(c.Why))
	case "undepend":
		return fmt.Sprintf("%s the link the role set from #%d to %s: %s", map[bool]string{true: "Took off", false: "Take off"}[done], c.Issue, IssueList(c.BlockedBy), strings.TrimSpace(c.Why))
	case "ask":
		again := ""
		if c.Round > 1 {
			again = fmt.Sprintf(" again, after their answer (round %d)", c.Round)
		}
		return fmt.Sprintf("%s #%d's reporter%s: %s", map[bool]string{true: "Asked", false: "Ask"}[done], c.Issue, again, strings.TrimSpace(c.Questions))
	case "assume":
		if c.Answered != "" {
			return fmt.Sprintf("Marked the assumptions on #%d as answered by @%s: their answer stands over them.", c.Issue, c.Answered)
		}
		return fmt.Sprintf("%s on #%d: %s Answer here, or edit its line under %s in the issue, to change it.",
			AssumedLead, c.Issue, strings.TrimSuffix(strings.Join(strings.Fields(c.Assumption), " "), ".")+".", AssumptionsName)
	}
	if c.Do == "sources" {
		v := "Named"
		if verb == "Close" {
			v = "Name"
		}
		if c.Quote == nil {
			return fmt.Sprintf("%s the code #%d is about: %s. %s", v, c.Issue, strings.Join(c.Sources, ", "), strings.TrimSpace(c.Why))
		}
		return fmt.Sprintf("%s the code #%d is about: %s. %s %s", v, c.Issue, strings.Join(c.Sources, ", "), Cite(*c.Quote), strings.TrimSpace(c.Why))
	}
	if c.Do == "keep" {
		return fmt.Sprintf("Kept #%d open, announced obsolete on %s: %s.", c.Issue, c.Announced, strings.TrimSuffix(strings.TrimSpace(c.Why), "."))
	}
	if c.Parent {
		why := strings.TrimSpace(c.Why)
		if c.Symptom != "" {
			why = strings.TrimSuffix(why, ".") + "; " + c.Symptom // a bug's, its symptom gone (#1212)
		}
		return fmt.Sprintf("%s #%d as completed: %s", map[bool]string{true: "Closed", false: "Close"}[done], c.Issue, why)
	}
	what := fmt.Sprintf("%s #%d as obsolete", verb, c.Issue)
	if c.Reason == NotPlanned {
		return fmt.Sprintf("%s #%d as not planned, if a person of the project agrees: %s %s", verb, c.Issue, Cite(*c.Quote), strings.TrimSpace(c.Why))
	}
	switch {
	case c.Announce && done:
		return fmt.Sprintf("Announced #%d as obsolete, to be closed at a run from %s if nobody writes on it and a second judge agrees: %s %s", c.Issue, c.Until, Cite(*c.Quote), strings.TrimSpace(c.Why))
	case c.Announced != "":
		judge := ""
		if c.Judge != "" {
			judge = " (" + c.Judge + ")"
		}
		what += fmt.Sprintf(", announced on %s: nobody wrote since, a second judge agreed%s", c.Announced, judge)
	}
	if c.Reason == "duplicate" {
		what = fmt.Sprintf("%s #%d as a duplicate of #%d", verb, c.Issue, c.DuplicateOf)
	}
	return fmt.Sprintf("%s: %s %s", what, Cite(*c.Quote), strings.TrimSpace(c.Why))
}

func Cite(q Quote) string {
	where := q.Path
	if q.Issue > 0 {
		where = fmt.Sprintf("#%d", q.Issue)
	}
	return fmt.Sprintf("%s says `%s` —", where, strings.ReplaceAll(Squeeze(q.Text), "`", "'"))
}

// ImportKey is the marker key of an issue opened from a file's text: the
// file and a digest of the text, so the same text is never opened twice.
func ImportKey(q Quote) string {
	sum := sha256.Sum256([]byte(Squeeze(q.Text)))
	return fmt.Sprintf("import=%s:%x", q.Path, sum[:6])
}

// Locate finds a quote in a file, as written but for spaces: the lines it
// spans, from 1, and those lines as the file has them.
func Locate(repo, path, text string) (from, to int, original string, ok bool) {
	out, err := exec.Command("git", "-C", repo, "show", "HEAD:"+path).Output()
	if err != nil {
		return 0, 0, "", false
	}
	return LocateIn(strings.Split(string(out), "\n"), text)
}

// LocateIn finds a quote in a file's lines, as Locate does.
func LocateIn(lines []string, text string) (from, to int, original string, ok bool) {
	want := Squeeze(text)
	if want == "" {
		return 0, 0, "", false
	}
	first := strings.Fields(want)[0]
	for i := range lines {
		if !strings.Contains(lines[i], first) {
			continue
		}
		acc := ""
		for j := i; j < len(lines) && len(Squeeze(acc)) <= len(want)+len(lines[j]); j++ {
			acc += lines[j] + "\n"
			if strings.Contains(Squeeze(acc), want) {
				// The first line holding the quote's first word may come
				// before it: start at the last line that still holds it all.
				k := i
				for k < j && strings.Contains(Squeeze(strings.Join(lines[k+1:j+1], "\n")), want) {
					k++
				}
				return k + 1, j + 1, strings.Join(lines[k:j+1], "\n"), true
			}
		}
	}
	return 0, 0, "", false
}
