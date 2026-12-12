package reviewer

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// ClosedIssue is an issue the change says it closes, as the lenses read it.
type ClosedIssue struct {
	ID        int                 `json:"id"`
	Text      string              `json:"text"`                // its title and the sections of intentSections, as given
	Scenarios []worktext.Scenario `json:"scenarios,omitempty"` // its Validation's scenarios, each the intent lens answers
	Kind      string              `json:"kind,omitempty"`      // its kind, by its labels (backlog.KindOf)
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
		scenarios := worktext.Scenarios(worktext.ByMeaning(is.Body)[worktext.Validation].Text)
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
		// A scenario the cut left out is not asked of the lens; nor one
		// named by a step's keyword (`- **Given** …`), nor two sharing a
		// name, which no answer tells apart: each said.
		var kept []worktext.Scenario
		for _, sc := range scenarios {
			switch {
			case len(locate(strings.Split(text, "\n"), sc.Name)) == 0:
			case stepName.MatchString(sc.Name):
				said = append(said, verdict.Finding{Rule: "scenario-unasked", Where: fmt.Sprintf("#%d", id), Level: "info",
					Message: fmt.Sprintf("a scenario of #%d is named by its step's keyword (%q): no scenario of its own to answer, not asked one by one", id, sc.Name)})
			case slices.ContainsFunc(scenarios, func(o worktext.Scenario) bool { return o.Text != sc.Text && sameName(o.Name, sc.Name) }):
				said = append(said, verdict.Finding{Rule: "scenario-unasked", Where: fmt.Sprintf("#%d", id), Level: "info",
					Message: fmt.Sprintf("scenarios of #%d share the name %q: no answer tells them apart, not asked one by one", id, sc.Name)})
			default:
				kept = append(kept, sc)
			}
		}
		kind, _ := record.KindOf(is.Labels)
		out = append(out, ClosedIssue{ID: id, Text: text, Scenarios: kept, Kind: kind})
	}
	return out, said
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
// told apart, are said, none shown. Capped at limit lines. "" when there
// is no forge, or no comment of a person.
func peopleSaid(repo string, issues []ClosedIssue, limit int) string {
	if os.Getenv("WORKLINE_FORGE") == "" {
		return ""
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	b, ok := f.(forge.Backlog)
	if err != nil || !ok {
		return ""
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
			fmt.Fprintf(&out, "\n### On %s\n\nIts comments could not be read (%s): none is shown.\n", where, oneLine(err.Error(), 200))
			continue
		}
		// Workline's own: its account wrote it and it holds a marker; a
		// person's quoting a marker's name is a person's (#2669).
		kept, err := forge.KeptOf(f, notes)
		if err != nil {
			fmt.Fprintf(&out, "\n### On %s\n\nWho wrote its comments could not be read (%s): none is shown.\n", where, oneLine(err.Error(), 200))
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
		return ""
	}
	return capLines(peopleHead+out.String(), limit, "the comments are cut here, past issue-lines-max")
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
// developer's record, stay hidden. Capped at limit lines; "" when there is no merge request, no
// forge, or no such answer; one that could not be read is said.
func rolesSaid(repo string, limit int) string {
	t := mergeRequest()
	if t == nil || os.Getenv("WORKLINE_FORGE") == "" {
		return ""
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if _, ok := f.(forge.Backlog); err != nil || !ok {
		return ""
	}
	kept, err := forge.ReadKept(f, *t)
	if err != nil {
		return rolesHead + "Its answers could not be read (" + oneLine(err.Error(), 200) + "): none is shown.\n"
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
		return ""
	}
	return capLines(rolesHead+b.String(), limit, "the roles' answers are cut here, past issue-lines-max")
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
	log, err := git(repo, "log", "--format=- %h %s%n%w(0,2,2)%b", st.Base+".."+st.Head)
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

// stepName is a scenario's name that is only a Gherkin step's keyword.
var stepName = regexp.MustCompile(`(?i)^(given|when|then|and|but)$`)

// scenarioKeyword opens a name written with Gherkin's keyword.
var scenarioKeyword = regexp.MustCompile(`(?i)^(scenario outline|scenario template|scenario|example)\s*:\s*`)

// nameKey is a scenario's name as names are compared: its keyword
// (`Scenario:`), its marks (`*`, `_`), colons and full stops left out,
// spaces and case aside.
func nameKey(n string) string {
	n = strings.Trim(strings.TrimSpace(n), "*_ ")
	n = scenarioKeyword.ReplaceAllString(n, "")
	n = strings.Map(func(r rune) rune {
		if strings.ContainsRune("*_:.", r) {
			return -1
		}
		return r
	}, n)
	return strings.ToLower(norm(n))
}

func sameName(a, b string) bool { return nameKey(a) == nameKey(b) }

// scenarioKey keys a scenario of an issue by its place in the issue's
// Validation, never by its name alone.
func scenarioKey(is ClosedIssue, i int) string { return fmt.Sprintf("%s %d", is.Ref(), i) }

// scenarioOf is the scenario of an issue the change closes a name gives,
// and its place; the issue is the one a ref names (`#4`), or, none named,
// the first holding a scenario of that name.
func scenarioOf(st state, ref, name string) (*ClosedIssue, int) {
	for i := range st.Issues {
		is := &st.Issues[i]
		if ref != "" && is.Ref() != ref {
			continue
		}
		for j := range is.Scenarios {
			if sameName(is.Scenarios[j].Name, name) {
				return is, j
			}
		}
	}
	return nil, -1
}

// wholeRead says whether the intent lens read the whole change, from the
// base, in one part: only then is a scenario it leaves unanswered judged
// (unshown). A push read after another, or a change read in parts, shows
// it a share: what it does not answer may lie in the rest.
func wholeRead(st state) bool {
	return st.lensFrom() == st.Base && st.Upto == "" && st.Parts <= 1
}

// shown reads the intent lens's answer that a scenario of the issue is
// done and proven: the code doing it and the test proving it, each quoted
// and found again at the head; or, in place of the test, the reason no
// test can check it, said. One missing the code, or the test and a
// reason, or whose quote is not found again, shows nothing: the scenario
// is then judged as shown by nothing (unshown).
func (c *candidates) shown(repo string, st state, intentAsked bool, v any) {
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
	ref := ""
	if raw.Issue != nil {
		ref = "#" + strings.TrimPrefix(strings.TrimSpace(fmt.Sprint(raw.Issue)), "#")
	}
	is, i := scenarioOf(st, ref, raw.Scenario)
	if is == nil {
		said("no scenario of that name in the Validation of the issues the change closes")
		return
	}
	quotes := []struct {
		what string
		at   *Quote
	}{{"code doing it", raw.Code}}
	reason := strings.TrimSpace(raw.Reason)
	if raw.Test != nil || reason == "" {
		quotes = append(quotes, struct {
			what string
			at   *Quote
		}{"test proving it", raw.Test})
	}
	for _, q := range quotes {
		if q.at == nil || strings.TrimSpace(q.at.Quote) == "" {
			said(fmt.Sprintf("it quotes no %s: judged as shown by nothing", q.what))
			return
		}
		path := clean(q.at.Path)
		if to, ok := st.Change.Moved[path]; ok {
			path = to
		}
		text, ok := fileAt(repo, st.Head, path)
		if !ok || len(locate(strings.Split(text, "\n"), q.at.Quote)) == 0 {
			said(fmt.Sprintf("its %s is not found in %s at %s: judged as shown by nothing", q.what, path, short(st.Head)))
			return
		}
	}
	if len(quotes) == 1 {
		c.Logged = append(c.Logged, verdict.Finding{Rule: "scenario-no-test", Where: is.Ref(), Level: "warn",
			Message: fmt.Sprintf("the scenario %q is shown done by its code, no test proving it: %s", is.Scenarios[i].Name, oneLine(reason, 300))})
	}
	if key := scenarioKey(*is, i); !slices.Contains(c.Shown, key) {
		c.Shown = append(c.Shown, key)
	}
}

// unshown makes a finding of each scenario of the issues the change
// closes that the intent lens, asked and answering on the whole change,
// neither showed done and proven, nor found missing: an important one,
// its cause the scenario's name in the issue, which its judge, shown the
// issue and the change, keeps or drops. A "no finding" is never taken on
// the lens's silence; on a share of the change, nothing is, said. Its
// judge is shown the whole change, workline's own last commits too
// (st.OwnFiles), which the lens never sees.
func (c *candidates) unshown(repo string, s Settings, st state) {
	if st.Spec != nil || !slices.Contains(st.Lenses, "intent") || slices.Contains(c.Failed, "intent") {
		return
	}
	if !wholeRead(st) {
		for _, is := range st.Issues {
			if len(is.Scenarios) > 0 {
				c.Logged = append(c.Logged, verdict.Finding{Rule: "scenario-unasked", Where: is.Ref(), Level: "info",
					Message: fmt.Sprintf("the intent lens read a share of the change (a push after the last review, or a part): the scenarios of %s it left unanswered are not judged on this run, only on a run reading the whole change", is.Ref())})
			}
		}
		return
	}
	for _, is := range st.Issues {
		for i, sc := range is.Scenarios {
			if slices.Contains(c.Shown, scenarioKey(is, i)) || c.foundOn(is, i) {
				continue
			}
			f, why := found(repo, st, "intent", false, map[string]any{
				"severity": "important",
				"title":    fmt.Sprintf("No code and test shown for the scenario %q", sc.Name),
				"why":      fmt.Sprintf("the intent lens quoted no code at the head doing this scenario of %s and no test proving it, nor found either missing: %s", is.Ref(), oneLine(sc.Text, 300)),
				"fix":      "do the scenario, and a test that proves it",
				"cause":    map[string]any{"path": is.Ref(), "quote": sc.Name},
			}, "")
			if why != "" {
				c.Logged = append(c.Logged, verdict.Finding{Rule: "scenario-unshown", Level: "warn",
					Message: fmt.Sprintf("the scenario %q of %s, shown by nothing: %s", sc.Name, is.Ref(), why)})
				continue
			}
			c.put(s, f)
		}
	}
}

// scenarioSpan is where the i-th scenario lies in the issue as the lenses read it:
// from the line naming it to the line before the next scenario's, or
// before the next section; 0, 0 when its name is not found.
func scenarioSpan(is ClosedIssue, i int) (from, to int) {
	lines := strings.Split(is.Text, "\n")
	val := 0
	for n, l := range lines {
		if strings.HasPrefix(l, "#### ") && strings.Contains(l, worktext.Name(worktext.Validation)) {
			val = n + 1
			break
		}
	}
	after := func(name string, from int) int {
		for _, p := range locate(lines, name) {
			if p.From > from {
				return p.From
			}
		}
		return 0
	}
	at := val
	for j := 0; j <= i; j++ {
		if at = after(is.Scenarios[j].Name, at); at == 0 {
			return 0, 0
		}
	}
	from, to = at, len(lines)
	if i+1 < len(is.Scenarios) {
		if next := after(is.Scenarios[i+1].Name, at); next > 0 {
			to = next - 1
		}
	}
	for n := from; n < to && n < len(lines); n++ {
		if strings.HasPrefix(lines[n], "#### ") {
			to = n
			break
		}
	}
	return from, to
}

// foundOn says whether a finding or a question of the intent lens is on
// the i-th scenario of an issue: its cause, quoted from the issue, found
// within the scenario's lines.
func (c *candidates) foundOn(is ClosedIssue, i int) bool {
	from, to := scenarioSpan(is, i)
	if from == 0 {
		return false
	}
	lines := strings.Split(is.Text, "\n")
	on := func(f Finding) bool {
		if f.Lens != "intent" || f.Cause.Path != is.Ref() {
			return false
		}
		for _, p := range locate(lines, f.Cause.Quote) {
			if p.From >= from && p.To <= to {
				return true
			}
		}
		return false
	}
	for _, f := range slices.Concat(c.Related, c.Questions) {
		if on(f) || slices.ContainsFunc(f.Also, on) {
			return true
		}
	}
	return false
}
