package reviewer

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/contract"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/verdict"
	"github.com/JN0V/workline/internal/steer"
	"github.com/JN0V/workline/internal/work"
)

// ClosedIssue is an issue the change says it closes, as the lenses read it.
type ClosedIssue struct {
	ID        int             `json:"id"`
	Text      string          `json:"text"`                // its title and the sections of intentSections, as given
	Scenarios []work.Scenario `json:"scenarios,omitempty"` // its Validation's scenarios, each the intent lens answers
	Kind      string          `json:"kind,omitempty"`      // its kind, by its labels (backlog.KindOf)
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
	b.WriteString("## What the change is for: the issue the change closes\n\nAs the issue reads now. A finding quoting it gives its number as the path: `path: \"#4\"`. A part its Scope leaves to a person, or one only a file the author may not change does (\"The author's bounds\"), is not the author's to do: left undone, it is a finding holding `decision`, for a person, and holds nothing of the change (#2490).\n\n")
	for _, is := range issues {
		b.WriteString(is.Text + "\n")
	}
	if beyond != "" {
		fmt.Fprintf(&b, "\n### %s, as the author lists them\n\nThe %s is the product owner's hint, not a fence (ADR-0065): each file below was changed beyond it, its reason the author's. Judge each against the issue.\n\n%s", beyondHeading, work.Name(work.Scope), beyond)
	}
	return b.String()
}

// keptFrom says, for a file, why its author may not change it, the
// developer's own bounds read at the change's base (its Guarded, offered
// through the contract, #2490): what CODEOWNERS lists or an agent file, a
// CI file or a gate's; "" for a file the author may change, and for every
// file when the bounds could not be read, so a finding blocks as before.
// A guarded file is kept only from the line's agents: one a person wrote,
// or any file of a change all a person's, is theirs to change, its
// finding a block as before (byPerson).
func keptFrom(repo string, st state) func(string) string {
	at := st.Base
	if at == "" {
		at = st.Head
	}
	rule := boundsRule(repo, at)
	person := byPerson(repo, at, st.Head)
	whole := person(".")
	return func(p string) string {
		if p == "" || strings.HasPrefix(p, "#") {
			return ""
		}
		var why string
		switch rule(p) {
		case "steering-file":
			why = "CODEOWNERS (or, with none, the agent files) keeps it from the author: a person changes it"
		case "gate-file":
			why = "a CI or a gate file, kept from the author: a person changes it"
		default:
			return ""
		}
		if whole || person(p) {
			return "" // a person's change: they may change the file, its finding blocks
		}
		return why
	}
}

// byPerson is the developer's rule telling a person's commits from the
// line's agents' (contract.Code.ByPerson: the Workline-Role trailer, the
// engine's commit identities), for the commits from..head: whether every
// one that changed a file is a person's. With none linked, as in a test
// of this role alone, it tells no change a person's.
func byPerson(repo, from, head string) func(string) bool {
	c, _ := contract.Builtins().Code()
	if c == nil || c.ByPerson == nil || from == "" || head == "" || from == head {
		return func(string) bool { return false }
	}
	return func(p string) bool { return c.ByPerson(repo, from, head, p) }
}

// boundsRule is the rule of the role whose code the engine merges, the
// developer's (contract.Code.Guarded); with none linked, as in a test of
// this role alone, the files that steer agents (CODEOWNERS's list, else
// the agent files), the same rule the developer's reads for them.
func boundsRule(repo, at string) func(string) string {
	if c, _ := contract.Builtins().Code(); c != nil && c.Guarded != nil {
		return c.Guarded(repo, at)
	}
	files, err := steer.Files(repo, at)
	return func(p string) string {
		switch {
		case err != nil:
			return "bounds-unread"
		case files(p) != "" || steer.Agent(p):
			return "steering-file"
		}
		return ""
	}
}

// keptFiles are the files the change touches its author may not change,
// each with why (keptFrom), in the order of their paths.
func keptFiles(repo string, st state) []string {
	kept := keptFrom(repo, st)
	var paths []string
	for _, m := range []map[string][]Line{st.Change.Added, st.Change.Removed} {
		for p := range m {
			if !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	slices.Sort(paths)
	var out []string
	for _, p := range paths {
		if why := kept(p); why != "" {
			out = append(out, fmt.Sprintf("- `%s`: %s", p, why))
		}
	}
	return out
}

// authorsBoundsHead opens what a lens, a judge and the verifier are told
// of the author's bounds.
const authorsBoundsHead = "## The author's bounds\n\n"

// authorsBounds is the section telling a lens, a judge or the verifier the
// files of the change the author may not change, and that a finding asking
// a change to one, or to a part the issue's Scope leaves to a person, goes
// to a person: never a block, never a round for the author (#2490). ""
// when the change touches none.
func authorsBounds(kept []string) string {
	if len(kept) == 0 {
		return ""
	}
	return authorsBoundsHead + "The author may not change these files of the change; a person does (CODEOWNERS, the agent files, the CI's and the gates' files):\n\n" +
		strings.Join(kept, "\n") +
		"\n\nA finding whose fix lies in one of them, or in a part the issue's Scope leaves to a person, is listed for a person: it never blocks, and the author is given no round for it. Say whether it holds all the same.\n"
}

// beyondHeading heads the developer's list of the files it changed
// beyond the issue's Scope, on its pull request and in a round's commit
// (roles/developer/code, BeyondHeading).
var beyondHeading = "Beyond the " + work.Name(work.Scope)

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
var intentSections = []work.Meaning{work.Need, work.Example, work.Steps, work.Validation, work.Verification, work.Scope}

// issueText is what the lenses read of an issue: its title, then each of
// intentSections it holds, under its heading; its whole body when it has
// none of them.
func issueText(is *forge.Issue) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Issue #%d: %s\n", is.ID, is.Title)
	sections := work.ByMeaning(is.Body)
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
		scenarios := work.Scenarios(work.ByMeaning(is.Body)[work.Validation].Text)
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
		var kept []work.Scenario
		for _, sc := range scenarios {
			switch {
			case len(locate(strings.Split(text, "\n"), sc.Name)) == 0:
			case stepName.MatchString(sc.Name):
				said = append(said, verdict.Finding{Rule: "scenario-unasked", Where: fmt.Sprintf("#%d", id), Level: "info",
					Message: fmt.Sprintf("a scenario of #%d is named by its step's keyword (%q): no scenario of its own to answer, not asked one by one", id, sc.Name)})
			case slices.ContainsFunc(scenarios, func(o work.Scenario) bool { return o.Text != sc.Text && sameName(o.Name, sc.Name) }):
				said = append(said, verdict.Finding{Rule: "scenario-unasked", Where: fmt.Sprintf("#%d", id), Level: "info",
					Message: fmt.Sprintf("scenarios of #%d share the name %q: no answer tells them apart, not asked one by one", id, sc.Name)})
			default:
				kept = append(kept, sc)
			}
		}
		kind, _ := backlog.KindOf(is.Labels)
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
const peopleHead = "## What the people of the project said\n\nTheir comments on the issue the change closes and on the merge request, oldest first, each as written: workline's own and a bot's left out.\n"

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
		head := false
		for _, n := range notes {
			if !n.Insider || n.Bot || n.Own || strings.Contains(n.Body, "<!-- workline:") || strings.TrimSpace(n.Body) == "" {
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
			fmt.Fprintf(&out, "\n%s:\n\n> %s\n", by, strings.ReplaceAll(strings.TrimSpace(n.Body), "\n", "\n> "))
		}
	}
	if out.Len() == 0 {
		return ""
	}
	return capLines(peopleHead+out.String(), limit, "the comments are cut here, past issue-lines-max")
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

// testimony is what the author says of the change, for the lenses to check
// against it: the messages of the commits not reviewed yet, whole, and the
// merge request's title and body; the commits reviewed before named. The
// base's commits a merge brought in are not the author's (#134), nor those
// left past commits-per-push (ADR-0050). Capped at limit lines; cut, the
// lines it held.
func testimony(repo string, st state, mr string, limit int) (string, int, error) {
	log, err := git(repo, "log", "--format=- %h %s%n%w(0,2,2)%b", st.From+".."+st.lensTo(), "^"+st.Base)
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
	if st.From != st.Base {
		before, err := git(repo, "log", "--format=- %h %s", st.Base+".."+st.From)
		if err != nil {
			return "", 0, err
		}
		fmt.Fprintf(&b, "\nReviewed before, not shown here:\n\n%s", before)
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
		if strings.HasPrefix(l, "#### ") && strings.Contains(l, work.Name(work.Validation)) {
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
