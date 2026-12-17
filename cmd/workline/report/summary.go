package report

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/doclink"
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/checks/gate"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/agent"
	auditor "github.com/JN0V/workline/roles/auditor/code"
)

// Summary is what a CI job's page shows a person, in Markdown: what ran,
// each step's verdict and findings, what the agent was asked, and what waits
// to be applied, with no log nor JSON to read. Every finding is there, those
// that name no file too.
type Summary struct {
	Title          string // the command: "route merge-request", "apply"
	Status, Text   string
	Steps          []Step // a line's steps
	Findings       []verdict.Finding
	Calls          []stepCall
	Notes          [][2]string // the step, the agent's note
	Reads          [][2]string // the sample: each doc read, and its verdict
	Map            []string    // an import's map: each item to its issue or its reason
	Lines          []string    // Markdown list lines, as written ("- a", "  - b"): the curator's measures
	Applied        []string
	Refused        []string
	Pending        int // runs judged and not applied yet
	NothingToApply bool
	// Issues and Waiting link the issues a backlog's findings name, and the
	// saved filter of what waits on a person (runner.Result's).
	Issues, Waiting string
	// Times: a line's seconds, each step's after the total; Over, what it
	// says when its moment went over its budget (ADR-0050). Empty, nothing.
	Times, Over string
}

// Step is one step of a line: its verdict, and the findings it made.
type Step struct {
	Name, Status, Text string
	Findings           []verdict.Finding
	ToApply            bool // judged, not applied: its acts are what will be done
	// New: what a gate run here found the change adds, each one: the
	// place the gates' check and comment point to for those they leave
	// out.
	New []gate.Finding
}

type stepCall struct {
	step string
	agent.Call
}

// LineSummary is the summary of a line's run: each step with its findings,
// then the line's own (a routing that could not run).
func LineSummary(title string, r *states.Result) Summary {
	s := Summary{Title: title, Status: r.Status, Text: r.Summary, Pending: len(r.Pending), Times: r.Times(), Over: r.OverBudget()}
	n := 0
	for _, st := range r.Steps {
		step := Step{Name: st.Name, Status: st.Status}
		if st.Gate != nil {
			step.Text, step.Findings = st.Gate.Summary, st.Gate.Findings
		}
		if st.New != nil {
			step.New = st.New.Findings
		}
		if st.Result != nil {
			step.Text, step.Findings = st.Result.Summary, st.Result.Findings
			step.ToApply = st.Result.ToApply || len(st.Result.Pending) > 0
			if st.Result.Issues != "" {
				s.Issues, s.Waiting = st.Result.Issues, st.Result.Waiting
			}
			for _, c := range st.Result.Calls {
				s.Calls = append(s.Calls, stepCall{st.Name, c})
			}
			for _, note := range st.Result.Notes {
				s.Notes = append(s.Notes, [2]string{st.Name, note})
			}
		}
		n += len(step.Findings)
		s.Steps = append(s.Steps, step)
	}
	if n <= len(r.Findings) {
		s.Findings = r.Findings[n:]
	}
	return s
}

// RoleSummary is the summary of one role's run, or of runs applied.
func RoleSummary(title, role string, r *runner.Result) Summary {
	s := Summary{Title: title, Status: r.Status, Text: r.Summary, Findings: r.Findings, Applied: r.Applied, Refused: r.Refused,
		Issues: r.Issues, Waiting: r.Waiting}
	for _, c := range r.Calls {
		s.Calls = append(s.Calls, stepCall{role, c})
	}
	for _, n := range r.Notes {
		s.Notes = append(s.Notes, [2]string{role, n})
	}
	switch {
	case len(r.Pending) > 0:
		s.Pending = len(r.Pending)
	case r.ToApply:
		s.Pending = 1
	}
	return s
}

// SampleSummary is the summary of the weekly sample's read or write.
func SampleSummary(title string, r *auditor.Result) Summary {
	s := Summary{Title: title, Status: r.Status, Text: r.Summary, Findings: r.Findings, Applied: r.Applied, Refused: r.Refused}
	for _, c := range r.Calls {
		s.Calls = append(s.Calls, stepCall{"judge", c})
	}
	for _, rd := range r.Reads {
		s.Reads = append(s.Reads, [2]string{rd.Doc, rd.Verdict})
	}
	return s
}

// Markdown renders the summary as GitHub's job summary and GitLab's
// Markdown both show it.
func (s Summary) Markdown() string {
	var b strings.Builder
	title := "### workline " + s.Title
	var agents []string
	for _, c := range s.Calls {
		if c.Agent != "" && !slices.Contains(agents, c.Agent) {
			agents = append(agents, c.Agent)
		}
	}
	if len(agents) > 0 {
		title += " (" + strings.Join(agents, ", ") + ")"
	}
	b.WriteString(title + "\n\n**" + s.Status + "**")
	if s.Text != "" {
		b.WriteString(" — " + wording.OneLine(s.Text))
	}
	b.WriteString("\n\n")
	for _, st := range s.Steps {
		fmt.Fprintf(&b, "- **%s**: %s", st.Name, st.Status)
		if st.Text != "" {
			b.WriteString(" — " + wording.OneLine(st.Text))
		}
		b.WriteString("\n")
		s.findings(&b, "  ", st.Findings, st.ToApply)
		for _, f := range st.New {
			b.WriteString("  " + newFinding(f))
		}
	}
	s.findings(&b, "", s.Findings, s.Pending > 0)
	if s.Times != "" {
		b.WriteString("- **seconds**: " + s.Times + "\n")
	}
	if s.Over != "" {
		b.WriteString("- **over its budget**: " + strings.Replace(s.Over, "(routing.budgets)", "([routing.budgets]("+doclink.URL(doclink.WaitBudgets)+"))", 1) + "\n")
	}
	for _, r := range s.Reads {
		fmt.Fprintf(&b, "- read, %s: %s\n", r[0], r[1])
	}
	for _, m := range s.Map {
		fmt.Fprintf(&b, "- map, %s\n", wording.OneLine(m))
	}
	for _, l := range s.Lines {
		b.WriteString(l + "\n")
	}
	for _, c := range s.Calls {
		model := c.Model
		if model == "" {
			model = c.Asked
		}
		if model == "" {
			model = "?"
		}
		fmt.Fprintf(&b, "- agent, %s: %s %d tokens in, %d out\n", c.step, model, c.TokensIn, c.TokensOut)
	}
	for _, n := range s.Notes {
		fmt.Fprintf(&b, "- note from the agent, %s: %s\n", n[0], firstLine(n[1]))
	}
	if len(s.Applied) > 0 {
		fmt.Fprintf(&b, "- applied: %s\n", strings.Join(s.Applied, ", "))
	}
	if len(s.Refused) > 0 {
		fmt.Fprintf(&b, "- refused: %s\n", strings.Join(s.Refused, ", "))
	}
	switch {
	case s.Pending == 1:
		b.WriteString("- to apply: 1 run, by the job that holds the write token (`workline apply`)\n")
	case s.Pending > 1:
		fmt.Fprintf(&b, "- to apply: %d runs, by the job that holds the write token (`workline apply`)\n", s.Pending)
	case s.NothingToApply:
		b.WriteString("- nothing to apply: the line proposed nothing\n")
	}
	b.WriteString("\n")
	return b.String()
}

// A group of a backlog's findings, one line an issue under its heading
// (ADR-0038): what was done or will be, what waits on a person.
type group struct {
	rules       []string
	done, ahead string // the heading once applied, and when judged only
	waiting     bool   // linked to the saved filter of what waits on a person
}

var groups = []group{
	{[]string{"done"}, "done alone", "to do alone, once applied", false},
	{[]string{"done-as-accepted"}, "done, as a person accepted", "to do, as a person accepted", false},
	{[]string{"urgent-set"}, "set to " + scale.Priority.Name(1) + ", to check", "to set to " + scale.Priority.Name(1) + ", to check", false},
	{[]string{"proposed"}, "proposed, waiting on a person", "to propose, once applied", true},
	{[]string{"left-to-a-person", "asks-spent", "spec-rounds-spent"}, "left to a person, its rounds spent", "left to a person, its rounds spent", true},
	{[]string{"nothing-proposed", "scope-without-files", "sources-unknown"}, "read, left incomplete: yours to complete, or to leave", "read, left incomplete: yours to complete, or to leave", false},
	{[]string{"set-aside"}, "set aside by a person", "set aside by a person", false},
	{[]string{"next-ready"}, "next to build", "next to build", false},
	{[]string{"stuck"}, "stuck", "stuck", false},
	{[]string{"left-for-later"}, "left for a later run by the role, read again first", "to leave for a later run, read again first", false},
	{heldBack, "held back by the engine, nothing for you to do", "held back by the engine, nothing for you to do", false},
}

// plain are a backlog's findings on no one issue, said without their
// rule's name: the message says it all.
var plain = []string{"proposals-waiting", "undone-past", "next-more", "setting-gone", "plan-unread", "report-closed", "values-where", "level-unknown", "next-unestimated", "estimates-stuck", "values-hidden"}

// heldBack are the reasons the engine did not do, or only proposed, an act
// the product owner's agent wrote (roles/product-owner/code/acts): said in
// plain words, one line an issue, no rule's name.
var heldBack = []string{"no-quote", "nothing-to-refine", "section-kept", "not-ready", "ask-empty", "already-asked",
	"already-proposed", "asked-before", "question-left-out", "sources-unquoted", "not-agreed", "not-accepted", "close-reason", "already-open", "once-a-run",
	"drafts-proposed", "undone-here", "outsider-evidence", "reporter-outside",
	"spec-not-reviewed", "spec-findings-open", "priority-level", "priority-kept", "priority-same", "priority-elsewhere", "priority-no-label", "priority-once", "priority-changed",
	"effort-level", "effort-nowhere", "effort-unread", "effort-elsewhere", "effort-no-label", "effort-kept", "effort-once", "effort-changed", "effort-parent", "priority-blind", "effort-blind", "priority-hidden", "effort-hidden", "title-kept",
	"title-same", "rename-title", "split-size", "split-title", "split-sections", "split-after", "already-split",
	"parent-accepted-by-a-person", "parent-not-split", "parent-part-open", "depend-issue", "depend-same", "depend-cycle", "undepend-issue", "undepend-theirs",
	"undepend-gone", "unready-not-ready", "milestone-title", "not-slipped", "exempt", "announced", "obsolete-kept",
	"not-due", "not-judged", "not-announced", "weigh-without-question"}

// groupMax is how many issues a group lists; "and N more" after, and
// where they are.
const groupMax = 10

// inResult is where every finding of a run lies, when its summary shows
// part of them.
const inResult = "the run's JSON result (`--json`) lists them all"

// findings writes a list of findings: a backlog's grouped first, one line
// an issue, linked, the rest a bullet each, in their order.
func (s Summary) findings(b *strings.Builder, indent string, fs []verdict.Finding, ahead bool) {
	grouped := map[int]bool{}
	for _, g := range groups {
		var order []string
		said := map[string][]string{}
		for i, f := range fs {
			if !slices.Contains(g.rules, f.Rule) {
				continue
			}
			grouped[i] = true
			if _, ok := said[f.Where]; !ok {
				order = append(order, f.Where)
			}
			said[f.Where] = append(said[f.Where], message(f))
		}
		if len(order) == 0 {
			continue
		}
		head := g.done
		if ahead {
			head = g.ahead
		}
		filter := ""
		if g.waiting && s.Waiting != "" {
			filter = "[all that wait on a person](" + s.Waiting + ")"
		}
		fmt.Fprintf(b, "%s- **%s** (%d)", indent, head, len(order))
		if filter != "" {
			b.WriteString(", " + filter)
		}
		b.WriteString("\n")
		for i, where := range order {
			if i == groupMax {
				more := fmt.Sprintf("and %d more: %s", len(order)-groupMax, inResult)
				if filter != "" {
					more = fmt.Sprintf("and %d more: %s", len(order)-groupMax, filter)
				}
				fmt.Fprintf(b, "%s  - %s\n", indent, more)
				break
			}
			fmt.Fprintf(b, "%s  - %s: %s\n", indent, s.issue(where), oneLineEach(said[where]))
		}
	}
	for i, f := range fs {
		switch {
		case grouped[i]:
		case issueRef.MatchString(f.Where), f.Where == "" && slices.Contains(plain, f.Rule):
			// On an issue, or the backlog's: what it says, linked, no
			// rule's name.
			warn := ""
			if f.Level == "warn" || f.Level == "block" {
				warn = ", " + f.Level
			}
			fmt.Fprintf(b, "%s- %s%s: %s\n", indent, s.issue(f.Where), warn, message(f))
		default:
			b.WriteString(indent + finding(f))
		}
	}
}

var issueRef = regexp.MustCompile(`^#(\d+)$`)

// issue is where a finding is, linked to its page when it is an issue.
func (s Summary) issue(where string) string {
	if m := issueRef.FindStringSubmatch(where); m != nil && s.Issues != "" {
		return "[" + where + "](" + s.Issues + m[1] + ")"
	}
	if where == "" {
		return "the backlog"
	}
	return where
}

// oneLineEach is an issue's findings in a group on one line of at most
// lineMax characters: the first perLine, each cut to its share, then how
// many more.
func oneLineEach(said []string) string {
	shown := said[:min(len(said), perLine)]
	budget := lineMax - 2*(len(shown)-1) // "; " between
	more := ""
	if n := len(said) - len(shown); n > 0 {
		more = fmt.Sprintf("and %d more in the JSON result", n)
		budget -= len(more) + 2
	}
	var out []string
	for _, t := range shown {
		out = append(out, short(t, budget/len(shown)))
	}
	if more != "" {
		out = append(out, more)
	}
	return strings.Join(out, "; ")
}

const (
	lineMax = 120
	perLine = 3 // findings on an issue's line, the rest counted
)

// short is a text on one line of n characters at most, cut at a word, its
// "…" and a code span the cut leaves open closed counted in.
func short(t string, n int) string {
	t = wording.OneLine(t)
	r := []rune(t)
	if len(r) <= n {
		return t
	}
	cut := string(r[:max(n-2, 1)])
	if i := strings.LastIndex(cut, " "); i > len(cut)/2 {
		cut = cut[:i]
	}
	cut = strings.TrimRight(cut, " ,;:.") + "…"
	if strings.Count(cut, "`")%2 == 1 {
		cut += "`"
	}
	return cut
}

// finding is a finding's bullet: its rule, where, level and message.
func finding(f verdict.Finding) string {
	where, level := "", ""
	if f.Where != "" {
		where = " " + f.Where
	}
	if f.Level != "" {
		level = " (" + f.Level + ")"
	}
	return fmt.Sprintf("- %s%s%s: %s\n", f.Rule, where, level, message(f))
}

// newFinding is the bullet of a finding a gate found the change adds:
// its check and rule, where, level and message, on one line.
func newFinding(f gate.Finding) string {
	rule := f.Check
	if f.Rule != "" {
		rule += "/" + f.Rule
	}
	if f.Tool != "" && f.Tool != f.Check {
		rule += " (" + f.Tool + ")"
	}
	s := "- new, " + span(rule)
	if f.Path != "" {
		where := f.Path
		if f.Line > 0 {
			where = fmt.Sprintf("%s:%d", f.Path, f.Line)
		}
		s += " " + span(where)
	}
	if f.Level != "" {
		s += " (" + f.Level + ")"
	}
	if m := wording.OneLine(f.Message); m != "" {
		s += ": " + m
	}
	return s + "\n"
}

// message is a finding's first line, and its last when that one is a
// parenthesis, which says how to act on it.
func message(f verdict.Finding) string {
	if f.Message == "" {
		return f.Rule
	}
	l := strings.Split(strings.TrimRight(f.Message, "\n"), "\n")
	if len(l) > 1 && strings.HasPrefix(l[len(l)-1], "(") {
		return l[0] + " " + l[len(l)-1]
	}
	return l[0]
}

func firstLine(s string) string { l, _, _ := strings.Cut(s, "\n"); return l }

var (
	bold = regexp.MustCompile(`\*\*(.+?)\*\*`)
	code = regexp.MustCompile("`([^`]+)`")
	link = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
)

// HTML renders the summary's Markdown as a page a browser shows, for a CI
// that shows an HTML file and no Markdown one: GitLab previews a job's HTML
// artifact (with Pages), not its Markdown. Every text is escaped first.
func (s Summary) HTML() string {
	var b strings.Builder
	inline := func(t string) string {
		t = link.ReplaceAllString(html.EscapeString(t), `<a href="$2">$1</a>`)
		return code.ReplaceAllString(bold.ReplaceAllString(t, "<strong>$1</strong>"), "<code>$1</code>")
	}
	depth := 0
	closeTo := func(d int) {
		for ; depth > d; depth-- {
			b.WriteString("</li></ul>\n")
		}
	}
	b.WriteString("<section>\n")
	for _, l := range strings.Split(strings.TrimRight(s.Markdown(), "\n"), "\n") {
		d, item := 0, ""
		trimmed := strings.TrimLeft(l, " ")
		if x, ok := strings.CutPrefix(trimmed, "- "); ok {
			d, item = (len(l)-len(trimmed))/2+1, x
		}
		switch {
		case d > depth:
			for ; depth < d; depth++ {
				b.WriteString("<ul><li>")
			}
			b.WriteString(inline(item))
		case d > 0:
			closeTo(d)
			b.WriteString("</li><li>" + inline(item))
		case l == "":
		default:
			closeTo(0)
			if h, ok := strings.CutPrefix(l, "### "); ok {
				b.WriteString("<h3>" + inline(h) + "</h3>\n")
			} else {
				b.WriteString("<p>" + inline(l) + "</p>\n")
			}
		}
	}
	closeTo(0)
	b.WriteString("</section>\n")
	return b.String()
}

const htmlHead = `<!doctype html>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>workline summary</title>
<style>body{font-family:system-ui,sans-serif;max-width:60rem;margin:2rem auto;padding:0 1rem;line-height:1.5}code{font-size:.9em}</style>
`

// AppendSummary adds the summary to each file, as GitHub's
// $GITHUB_STEP_SUMMARY is added to: a job that judges, then one that
// applies, write one page. A file named .html gets HTML, any other
// Markdown.
func AppendSummary(files []string, s Summary) error {
	for _, file := range files {
		text := s.Markdown()
		if strings.EqualFold(filepath.Ext(file), ".html") {
			text = s.HTML()
			if st, err := os.Stat(file); err != nil || st.Size() == 0 {
				text = htmlHead + text
			}
		}
		f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		if _, err := f.WriteString(text); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}
