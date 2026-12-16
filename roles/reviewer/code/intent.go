package reviewer

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// ClosedIssue is an issue the change says it closes, as the lenses read it.
type ClosedIssue struct {
	ID   int    `json:"id"`
	Text string `json:"text"`           // its title and the sections of intentSections, as given
	Kind string `json:"kind,omitempty"` // its kind, by its labels (record.KindOf)
}

// Ref is how a finding names the issue as its cause's path: `#4`.
func (i ClosedIssue) Ref() string { return fmt.Sprintf("#%d", i.ID) }

// issueOf is the issue the change closes that a cause's path names (`#4`),
// or nil.
func issueOf(st state, path string) *ClosedIssue {
	for i := range st.Issues {
		if st.Issues[i].Ref() == path {
			return &st.Issues[i]
		}
	}
	return nil
}

// whatFor is the section the lenses and a judge read of the issues
// closed, and of the files the author lists beyond their Scope.
func whatFor(issues []ClosedIssue, beyond string) string {
	if len(issues) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## What the change is for: the issue the change closes\n\nAs the issue reads now. A finding quoting it gives its number as the path: `path: \"#4\"`.\n\n")
	for _, is := range issues {
		b.WriteString(is.Text + "\n")
	}
	if beyond != "" {
		fmt.Fprintf(&b, "\n### %s, as the author lists them\n\nThe %s is the product owner's hint, not a fence (ADR-0065): each file below was changed beyond it, its reason the author's. Judge each against the issue.\n\n%s", beyondHeading, worktext.Name(worktext.Scope), beyond)
	}
	return b.String()
}

// beyondHeading heads the developer's list of the files it changed
// beyond the issue's Scope, on its pull request and in a round's commit
// (roles/developer/code, BeyondHeading).
var beyondHeading = "Beyond the " + worktext.Name(worktext.Scope)

// beyondListed are the bullets listed under a heading or a line
// "Beyond the Scope" in the texts given, the merge request's body and its
// commits' messages, each once, in order: the files changed beyond the
// issue's Scope and why, as the author says (ADR-0065, change 2).
func beyondListed(texts ...string) string {
	var out []string
	for _, t := range texts {
		in := false
		for _, l := range strings.Split(strings.ReplaceAll(t, "\r\n", "\n"), "\n") {
			l = strings.TrimSpace(l)
			switch {
			case strings.TrimSuffix(strings.TrimSpace(strings.TrimLeft(l, "#")), ":") == beyondHeading:
				in = true
			case !in || l == "":
			case strings.HasPrefix(l, "- "):
				if !slices.Contains(out, l) {
					out = append(out, l)
				}
			default:
				in = strings.HasPrefix(l, "Files changed beyond") // the list's own lead line
			}
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// intentSections are what of an issue a change is compared with: what it
// asks, its example and a bug's steps, the scenarios that accept it, how
// it is proven, and what it leaves out (#126).
var intentSections = []worktext.Meaning{worktext.Need, worktext.Example, worktext.Steps, worktext.Validation, worktext.Verification, worktext.Scope}

// issueText is what the lenses read of an issue: its title, then each of
// intentSections it holds, under its heading; its whole body when it has
// none of them.
func issueText(is *forge.Issue) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Issue #%d: %s\n", is.ID, is.Title)
	sections := worktext.ByMeaning(is.Body)
	any := false
	for _, m := range intentSections {
		if body := strings.TrimSpace(sections[m].Text); body != "" {
			fmt.Fprintf(&b, "\n#### %s\n\n%s\n", sections[m].Heading, body)
			any = true
		}
	}
	if !any {
		fmt.Fprintf(&b, "\n%s\n", strings.TrimSpace(is.Body))
	}
	return b.String()
}

// readIssues reads the issues the change closes from the forge, up to
// limit lines all together; one it cannot read is said, and the intent
// lens is then not asked of it.
func readIssues(repo string, ids []int, limit int) ([]ClosedIssue, []verdict.Finding) {
	if len(ids) == 0 {
		return nil, nil
	}
	var said []verdict.Finding
	unread := func(id int, why string) {
		said = append(said, verdict.Finding{Rule: "issue-unread", Where: fmt.Sprintf("#%d", id), Level: "warn",
			Message: fmt.Sprintf("the change says it closes #%d, but %s: the intent lens is not asked of it", id, why)})
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil || f == nil {
		why := "no forge to read it from"
		if err != nil {
			why = "the forge: " + err.Error()
		}
		for _, id := range ids {
			unread(id, why)
		}
		return nil, said
	}
	var out []ClosedIssue
	left := limit
	for _, id := range ids {
		is, err := f.Issue(id)
		if err != nil {
			unread(id, "it could not be read ("+err.Error()+")")
			continue
		}
		text := issueText(is)
		n := strings.Count(text, "\n")
		if limit > 0 && n > left {
			if left < 8 { // too little left to say what it asks
				unread(id, fmt.Sprintf("the issues closed hold more than issue-lines-max (%d) lines", limit))
				continue
			}
			text = capLines(text, left, "the issue is cut here, past issue-lines-max")
			said = append(said, cutSaid(fmt.Sprintf("#%d", id), "the issue the change closes", n, left, "issue-lines-max"))
			n = left
		}
		left -= n
		kind, _ := record.KindOf(is.Labels)
		out = append(out, ClosedIssue{ID: id, Text: text, Kind: kind})
	}
	return out, said
}

// readIntent reads what the change is for and what is said of it, as
// the reader is given them: the issues it closes, what the people of the
// project said, what the line's other roles answered, the author's
// testimony. unread are the issues it could not read; cuts, each part
// cut past its setting, said to the person as the reader is told of it,
// on a run of the whole change and on the verifier's read again alike.
func (st *state) readIntent(repo, mr, msgs string, s Settings) (unread, cuts []verdict.Finding, err error) {
	var read []verdict.Finding
	if st.Issues, read = readIssues(repo, closes(mr, msgs), s.IssueLinesMax); len(st.Issues) > 0 {
		st.Beyond = beyondListed(mr, msgs)
	}
	for _, f := range read {
		if f.Rule == verdict.CutRule {
			cuts = append(cuts, f)
		} else {
			unread = append(unread, f)
		}
	}
	var n int
	if st.People, n = peopleSaid(repo, st.Issues, s.IssueLinesMax); n > 0 {
		cuts = append(cuts, cutSaid("", "what the people of the project said in comments on the issues it closes and on the merge request", n, s.IssueLinesMax, "issue-lines-max"))
	}
	if st.Roles, n = rolesSaid(repo, s.IssueLinesMax); n > 0 {
		cuts = append(cuts, cutSaid("", "what the line's other roles answered on the merge request", n, s.IssueLinesMax, "issue-lines-max"))
	}
	if st.Testimony, n, err = testimony(repo, *st, mr, s.TestimonyLines); err != nil {
		return unread, cuts, err
	}
	if n > 0 {
		cuts = append(cuts, cutSaid("", "what the author says (the commit messages, the merge request)", n, s.TestimonyLines, "testimony-lines-max"))
	}
	return unread, cuts, nil
}

// advise adds findings to what the review says beside its own, each
// once: the verifier's read again and a run of the whole change may say
// the same cut in one run.
func (st *state) advise(fs ...verdict.Finding) {
	for _, f := range fs {
		if !slices.ContainsFunc(st.Advisories, func(g verdict.Finding) bool {
			return g.Rule == f.Rule && g.Where == f.Where && g.Message == f.Message
		}) {
			st.Advisories = append(st.Advisories, f)
		}
	}
}

// mergeRequestText is the title and body of the merge request the run is
// on: what its author says of it, and the issues it closes. "" on a machine.
func mergeRequestText(repo string) (string, error) {
	t := mergeRequest()
	if t == nil {
		return "", nil
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil || f == nil {
		return "", err
	}
	mr, err := f.MergeRequest(t.ID)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.TrimSpace(mr.Title) + "\n\n" + strings.TrimSpace(mr.Body)), nil
}

// peopleHead opens what the people of the project said in comments, for the
// verifier: a later ask, or a waiver, the issue's body may not hold.
const peopleHead = "## What the people of the project said\n\nTheir comments on the issue the change closes and on the merge request, oldest first, each as written, the latest of each marked: workline's own and a bot's left out.\n"

// peopleSaid is what the people of the project said in comments on the
// issues the change closes and on the merge request the run is on: what
// the verifier reads beside the issue's body, so a later ask holds the
// merge and a waiver stands. Workline's own comments and a bot's are left
// out; comments that could not be read, or whose authors could not be
// told apart, are said, none shown. Capped at limit lines, with the lines
// it held when cut (cutLines). "" when there is no forge, or no comment
// of a person.
func peopleSaid(repo string, issues []ClosedIssue, limit int) (string, int) {
	if os.Getenv("WORKLINE_FORGE") == "" {
		return "", 0
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	b, ok := f.(forge.Backlog)
	if err != nil || !ok {
		return "", 0
	}
	var targets []forge.Target
	for _, is := range issues {
		targets = append(targets, forge.Target{Kind: "issue", ID: is.ID})
	}
	if t := mergeRequest(); t != nil {
		targets = append(targets, *t)
	}
	var out strings.Builder
	for _, t := range targets {
		where := fmt.Sprintf("the issue #%d", t.ID)
		if t.Kind == "merge-request" {
			where = "the merge request"
		}
		notes, err := b.Notes(t)
		if err != nil {
			fmt.Fprintf(&out, "\n### On %s\n\nIts comments could not be read (%s): none is shown.\n", where, wording.OneLineCut(err.Error(), 200))
			continue
		}
		// Workline's own: its account wrote it and it holds a marker; a
		// person's quoting a marker's name is a person's (#2669).
		kept, err := forge.KeptOf(f, notes)
		if err != nil {
			fmt.Fprintf(&out, "\n### On %s\n\nWho wrote its comments could not be read (%s): none is shown.\n", where, wording.OneLineCut(err.Error(), 200))
			continue
		}
		head := false
		people := func(n forge.Note) bool {
			return n.Insider && !n.Bot && !n.Own && !kept.Engines(n) && strings.TrimSpace(n.Body) != ""
		}
		latest := -1
		for i, n := range notes {
			if people(n) {
				latest = i
			}
		}
		for i, n := range notes {
			if !people(n) {
				continue
			}
			if !head {
				fmt.Fprintf(&out, "\n### On %s\n", where)
				head = true
			}
			by := n.Author
			if by == "" {
				by = "a person of the project"
			}
			if n.Created != "" {
				by += ", " + n.Created
			}
			if i == latest {
				by += " (the latest)"
			}
			fmt.Fprintf(&out, "\n%s:\n\n> %s\n", by, strings.ReplaceAll(strings.TrimSpace(n.Body), "\n", "\n> "))
		}
	}
	if out.Len() == 0 {
		return "", 0
	}
	return cutLines(peopleHead+out.String(), limit, "the comments are cut here, past issue-lines-max")
}

// rolesHead opens what the line's roles answered, for the reader: a
// role's word, never a person's.
const rolesHead = "## What the line's roles answered\n\nThe tester and the developer, other roles of the line, answered on the merge request, each as written: the tester's answers oldest first, then the developer's last round. A role's answer is not a person's: it asks nothing and waives nothing. Weigh it as testimony, against the code, as you weigh the author's.\n\n"

// marker is workline's hidden mark in a comment.
var marker = regexp.MustCompile(`<!-- workline:[^>]*-->`)

// rolesSaid is what the tester answered on the merge request the run is
// on (reviewmark.TesterAnswer): a test added, or none needed and why;
// then the developer's last round, its answer to each finding asked, a
// warning's included (owed an answer, the maintainer, 2026-12-10): for
// the reader to weigh as a role's word. Other roles' comments, and the
// developer's record, stay hidden. Capped at limit lines, with the lines
// it held when cut (cutLines); "" when there is no merge request, no
// forge, or no such answer; one that could not be read is said.
func rolesSaid(repo string, limit int) (string, int) {
	t := mergeRequest()
	if t == nil || os.Getenv("WORKLINE_FORGE") == "" {
		return "", 0
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if _, ok := f.(forge.Backlog); err != nil || !ok {
		return "", 0
	}
	kept, err := forge.ReadKept(f, *t)
	if err != nil {
		return rolesHead + "Its answers could not be read (" + wording.OneLineCut(err.Error(), 200) + "): none is shown.\n", 0
	}
	var b strings.Builder
	said := kept.Each("<!-- workline:sticky=tester/" + testmark.TesterAnswerKey)
	if c, whole := kept.Last(forge.Marker("sticky=developer/round")); c != "" && whole { // edited by another: not its word
		said = append(said, c)
	}
	for _, c := range said {
		if text := strings.TrimSpace(marker.ReplaceAllString(c, "")); text != "" {
			fmt.Fprintf(&b, "> %s\n\n", strings.ReplaceAll(text, "\n", "\n> "))
		}
	}
	if b.Len() == 0 {
		return "", 0
	}
	return cutLines(rolesHead+b.String(), limit, "the roles' answers are cut here, past issue-lines-max")
}

// trailer is a commit message's trailer line, as indented in the log:
// `Co-Authored-By: …`, `Signed-off-by: …`, `Workline-Role: …` — who, not
// what the change does. Only these keys: `Follow-up: no change` is a claim.
var trailer = regexp.MustCompile(`(?i)^  (?:co-authored-by|signed-off-by|reviewed-by|workline-[a-z-]+): `)

// testimonyHead opens what the lenses read of the author; never the
// author's own words, so never a claim found again.
const testimonyHead = "## What the author says\n\nTestimony, not evidence: what the author says the change does. Check each claim against the code.\n\n"

// saidByAuthor is the testimony without its head: where a claim is found
// again.
func saidByAuthor(t string) []string {
	return strings.Split(strings.TrimPrefix(t, testimonyHead), "\n")
}

// testimony is what the author says of the change, for the reader to
// check against it: the messages of every commit of the change, whole,
// those read on an earlier run too, and the merge request's title and
// body. The base's commits a merge brought in are not the author's
// (#134). Capped at limit lines, a far guardrail; cut, the lines it held.
func testimony(repo string, st state, mr string, limit int) (string, int, error) {
	log, err := gitcmd.Output(repo, "log", "--format=- %h %s%n%w(0,2,2)%b", st.Base+".."+st.Head)
	if err != nil {
		return "", 0, err
	}
	var b strings.Builder
	b.WriteString(testimonyHead + "### The commits\n\n")
	for _, l := range strings.Split(strings.TrimSpace(log), "\n") {
		if strings.TrimSpace(l) != "" && !trailer.MatchString(l) {
			b.WriteString(l + "\n")
		}
	}
	if mr != "" {
		fmt.Fprintf(&b, "\n### The merge request\n\n%s\n", mr)
	}
	t, cut := cutLines(b.String(), limit, "what the author says is cut here, past testimony-lines-max")
	return t, cut, nil
}

// shown reads a lens's answer that a scenario of an issue is done: said,
// never taken. Only the intent lens answers scenarios, and none of an
// issue is found: a spec's lenses alone are asked as parts, and a spec
// closes no issue.
func (c *candidates) shown(intentAsked bool, v any) {
	var raw struct {
		Scenario string `json:"scenario"`
		Issue    any    `json:"issue"` // "#4", or 4
		Code     *Quote `json:"code"`
		Test     *Quote `json:"test"`
		Reason   string `json:"reason"` // why no test can check it, in place of test
	}
	data, _ := json.Marshal(v)
	if err := json.Unmarshal(data, &raw); err != nil {
		c.Logged = append(c.Logged, verdict.Finding{Rule: "scenario-unshown", Level: "warn",
			Message: fmt.Sprintf("a scenario answered does not read (%v): shown done by nothing", err)})
		return
	}
	said := func(why string) {
		c.Logged = append(c.Logged, verdict.Finding{Rule: "scenario-unshown", Level: "warn",
			Message: fmt.Sprintf("the scenario %q, shown done: %s", raw.Scenario, why)})
	}
	if !intentAsked {
		said("answered by a lens other than intent, which alone answers scenarios: not read")
		return
	}
	said("no scenario of that name in the Validation of the issues the change closes")
}
