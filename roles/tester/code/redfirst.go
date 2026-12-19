package tester

// Whether a build the change's tests broke on the base is red for the
// right reason (ADR-0065, change 1). Kept mechanical: the errors the
// build-errors rows read, the names the base lacks (`git grep -w`). A
// fast path that may only pass: each error a missing name the base lacks
// and the issue names verbatim. Anything else is not guessed here: the
// judge reads the raw facts (judged.go). The rule and its limits:
// roles/tester/docs/missing-name.md.

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/mask"
)

// redFirst reads the build errors of the run where the change's tests
// were laid on the base.
type redFirst struct {
	repo, base string
	issue      string              // the issue's text, "" when not known
	code       func() string       // the lines the change's code adds or removes, "" when tests alone
	test       func(string) string // a test file of the change, as the head holds it
	at         string              // the change's head, where a test file cut is read whole
	tests      []string            // the change's test files
	before     string              // the base's run's output, without the change's tests
	inBase     map[string]bool
}

// lacks says whether the base holds no word name (its last part) in any
// file. A search that fails says it holds it.
func (r *redFirst) lacks(name string) bool {
	last := lastPart.FindString(name)
	if last == "" {
		return false
	}
	if r.inBase == nil {
		r.inBase = map[string]bool{}
	}
	if has, ok := r.inBase[last]; ok {
		return !has
	}
	err := exec.Command("git", "-C", r.repo, "grep", "-q", "-w", "-F", "-e", last, r.base, "--").Run()
	var exit *exec.ExitError
	has := !errors.As(err, &exit) || exit.ExitCode() != 1
	r.inBase[last] = has
	return !has
}

// named says whether the issue names name verbatim, as a whole word; no
// issue known (`workline test check`), whether the change's code does.
func (r *redFirst) named(name string) bool {
	if r.issue != "" {
		return namedIn(name, r.issue)
	}
	return namedIn(name, r.code())
}

// fast says each error is red by the fast path: in a test of the change,
// a missing name the build-errors rows read, the base lacks it, and the
// issue names it. Sure of a yes, or false: never a no.
func (r *redFirst) fast(errs []buildError) bool {
	if len(errs) == 0 {
		return false
	}
	for _, e := range errs {
		if !e.inTest || !e.missing || e.name == "" || !r.lacks(e.name) || !r.named(e.name) {
			return false
		}
	}
	return true
}

// facts are what the judge reads of a broken build, raw: the issue, the
// change's test files, what the run said beside the base's, clipped and
// masked, and whether the base holds each name the errors quote.
func (r *redFirst) facts(errs []buildError, output string) string {
	var b strings.Builder
	r.head(&b)
	r.built(&b, errs, output)
	return b.String()
}

// ranFacts are what the judge reads of new tests that ran on the base and
// failed (#2482): the issue, the change's test files, each red test's
// failure whole (failure), every red test, and what the run said beside
// the base's; with the build's facts first when it broke too (errs).
func (r *redFirst) ranFacts(ran []string, errs []buildError, output string) string {
	var b strings.Builder
	r.head(&b)
	if len(errs) > 0 {
		r.built(&b, errs, output)
	}
	b.WriteString("\n## The new tests that ran on the base and failed, each with what it failed on\n")
	left := factsFailuresMax
	for _, x := range ran {
		x = mask.Mask(x)
		if n := utf8.RuneCountInString(x); n > left {
			// Past the failures' budget: the test named, its first line,
			// so the judge still reads every red test.
			first, _, _ := strings.Cut(x, "\n")
			x = first + fmt.Sprintf("\n(its failure cut: the judge reads %d characters of failures at most)", factsFailuresMax)
		} else {
			left -= n
		}
		fmt.Fprintf(&b, "\n````\n%s\n````\n", x)
	}
	if len(errs) == 0 {
		r.said(&b, output)
	}
	return b.String()
}

// said is what the run with the change's tests on the base said beside
// the base's run, whatever the tool: the lines its output holds that the
// base's does not, the first factsLinesMax, how many more said; none,
// the output's last factsLinesMax, how many above said. Masked before
// it is cut.
func (r *redFirst) said(b *strings.Builder, output string) {
	output = mask.Mask(output)
	title, lines, more := "What the run said that the base's run did not", newLines(output, r.before), ""
	switch {
	case len(lines) == 0:
		all := outLines(output)
		title, lines = "The output's end", all[max(0, len(all)-factsLinesMax):]
		if len(all) > len(lines) {
			more = fmt.Sprintf("(%d lines above)\n", len(all)-len(lines))
		}
	case len(lines) > factsLinesMax:
		lines, more = lines[:factsLinesMax], fmt.Sprintf("(and %d more lines)\n", len(lines)-factsLinesMax)
	}
	cut := make([]string, len(lines))
	for i, l := range lines {
		cut[i] = clipRunes(l, quoteLine)
	}
	fmt.Fprintf(b, "\n## %s, on the base with these tests\n\n```\n%s\n```\n%s", title, strings.Join(cut, "\n"), more)
}

// head is the issue and the change's test files, the facts' first part.
func (r *redFirst) head(b *strings.Builder) {
	issue := r.issue
	if issue == "" {
		issue = "(not known: the tests are proven on their own)"
	}
	fmt.Fprintf(b, "## The issue\n\n%s\n", mask.Mask(issue))
	b.WriteString("\n## The change's test files\n")
	left := factsTestsMax
	for _, f := range r.tests {
		c := clipRest(mask.Mask(r.test(f)), max(left, 200), fmt.Sprintf("git show %.7s:%s", r.at, f))
		left -= len([]rune(c))
		fmt.Fprintf(b, "\n### `%s`\n\n````\n%s\n````\n", f, strings.TrimRight(c, "\n"))
	}
}

// built is the facts of a broken build: what the run said beside the
// base's, and whether the base holds each name the errors quote.
func (r *redFirst) built(b *strings.Builder, errs []buildError, output string) {
	r.said(b, output)
	var names []string
	for _, e := range errs {
		for _, n := range quotedNames(e) {
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	if len(names) > 0 {
		b.WriteString("\n## The names the errors give, in the base\n\n")
		for _, n := range names {
			held := "held somewhere in the base's files"
			if r.lacks(n) {
				held = "in none of the base's files"
			}
			fmt.Fprintf(b, "- `%s`: %s\n", n, held)
		}
	}
}

// failingLine is the line a red test failed on, as the run read it: what
// its report says of it (its failure's message and text, a runner's
// framing lines left out), its first failingLines. A test red by an
// error, not by an assertion of its own, adds after them what the run
// said beside the base's run (before), whatever the tool: a build's
// lines, above its summary (#3165); toldLines in all, how many more
// said. A test of which the report says nothing is quoted the run's
// last such lines, toldLines at most, how many above said, else the
// output's last lines: lines of the whole run, which may be another
// test's, said so. Masked before it is cut, on one line, clipped.
// Whether that line is the test's Then or its setup is the judge's to
// read, never a word list's (#2482).
func failingLine(r ran, id string, output, before string) string {
	words := unframed(mask.Mask(unrooted(r.faults[id], r.roots)))
	opening := words[:min(len(words), failingLines)]
	if _, erred := r.erred[id]; len(words) > 0 && !erred {
		return clipRunes(strings.Join(opening, " / "), quoteLine) // a report's text opens on why
	}
	var said []string
	for _, l := range unframed(mask.Mask(strings.Join(newLines(output, before), "\n"))) {
		if !slices.Contains(words, l) && !slices.Contains(said, l) {
			said = append(said, l)
		}
	}
	switch {
	case len(words) > 0 && len(said) > 0:
		return quoted("", append(slices.Clone(opening), said...), toldLines)
	case len(words) > 0:
		return clipRunes(strings.Join(opening, " / "), quoteLine)
	}
	const fromOutput = " (the run's output: its report says nothing of it)"
	if len(said) > 0 {
		end, above := ending(said, toldLines, quoteMax-len("(99999999 lines above) ")-len(fromOutput))
		if above > 0 {
			return fmt.Sprintf("(%d lines above) %s%s", above, strings.Join(end, " / "), fromOutput)
		}
		return strings.Join(end, " / ") + fromOutput
	}
	lines := unframed(mask.Mask(output))
	if len(lines) == 0 {
		return "(no line said)"
	}
	lines = lines[max(0, len(lines)-failingLines):] // an output ends on why
	return clipRunes(strings.Join(lines, " / "), quoteLine) + fromOutput
}

// unframed is text's lines, trimmed, but the blank ones and a runner's
// framing lines.
func unframed(text string) []string {
	var kept []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" && !framing.MatchString(l) {
			kept = append(kept, l)
		}
	}
	return kept
}

// framing is a runner's line around a test's own words: Go's `=== RUN`,
// `--- FAIL`, a bare FAIL or exit status.
var framing = regexp.MustCompile(`^(?:=== (?:RUN|PAUSE|CONT|NAME)\b|--- (?:FAIL|PASS|SKIP):|FAIL$|exit status \d+$)`)

// failingLines is how many lines of a red test failingLine quotes, and
// of the run's output when its report says nothing of it and the run
// said nothing new beside the base's. toldLines, how many it quotes of
// a test red by an error, its report's first lines and what the run
// said beside the base's, or of what the run said for a test its report
// says nothing of: the whole run's lines, never told apart by test.
const (
	failingLines = 3
	toldLines    = 20
)

// failure is what a red test failed on, for the judge: what its report
// says of it, whole, a runner's framing lines left out (their times
// would make the same failure new facts); its report saying nothing,
// as failingLine quotes it. Its id first.
func failure(r ran, id string, output, before string) string {
	var kept []string
	for _, l := range strings.Split(r.faults[id], "\n") {
		if t := strings.TrimSpace(l); t == "" || framing.MatchString(t) {
			continue
		}
		kept = append(kept, strings.TrimRight(l, " \t\r"))
	}
	if len(kept) == 0 {
		return id + ": " + failingLine(r, id, output, before)
	}
	return id + ":\n" + strings.Join(kept, "\n")
}

// quotedNames is the names an error gives: the one its row reads, and
// each word it quotes. Context for the judge, never a verdict.
func quotedNames(e buildError) []string {
	var out []string
	if e.name != "" {
		out = append(out, e.name)
	}
	for _, q := range quotedName.FindAllStringSubmatch(e.msg, -1) {
		if !slices.Contains(out, q[1]) && lastPart.MatchString(q[1]) {
			out = append(out, q[1])
		}
	}
	return out
}

// The judge's material, bounded: the test files' runes all together, the
// lines of what the run said. The issue and each red test's failure are given
// whole: a cut of what the judge reads is its miss (ADR-0078 §5).
const (
	factsTestsMax = 12000
	// factsFailuresMax: the red tests' failures, whole, all together; past
	// it, each further test its first line (ADR-0078 decision 16 gave the
	// judge each failure whole, never 132 stack traces unbounded).
	factsFailuresMax = 30000
	factsLinesMax    = 40
)
