package developer

// The pull request (ADR-0054, step 4): the App's, opened by the engine at
// apply. Its branch starts from the tester's Draft, the acceptance tests
// on it; its code and its tests in commits apart; its body says what
// changed, what was left out, what ran and what was not tried; its record
// is hidden in workline's own comment on it, for the next rounds and the
// auditor (ADR-0046).

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/checks/commitmsg"
	"github.com/JN0V/workline/internal/checks/testdef"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// written are the files its patches touch, its code and its tests apart,
// by the project's one definition of a test file (ADR-0065).
func written(patches []intent.Intention, def testdef.Def) (code, tests []string) {
	for _, p := range patches {
		files, _ := touched(p.Value)
		for _, f := range files {
			if def.Test(f) {
				tests = append(tests, f)
			} else {
				code = append(code, f)
			}
		}
	}
	slices.Sort(code)
	slices.Sort(tests)
	return slices.Compact(code), slices.Compact(tests)
}

// Subjects are its commits' subjects, its tests' and its code's (its title,
// a Draft's too); Note, what its body says of a type a person may change;
// Refused, its agent's summary when it did not pass.
type Subjects struct{ Tests, Code, Note, Refused string }

// shippedTaskNote is what a task typed fix says to a person (#2198).
const shippedTaskNote = "- Typed `fix`: a task that changes shipped code, so that release tools list it and bump its package. " +
	"If it removes or renames a public name, a person marks it a breaking change: `fix!:` in its title, before the merge."

// squashRoom is what a squash adds to the title it lands, GitHub's
// " (#N)" for a number of five digits (ADR-0051), as forge.TitleMax.
var squashRoom = len(" (#NNNNN)")

// subjects are its commits' subjects for the issue, as the project's
// committer checks them: `test` and the issue's kind, the folder its
// Scope shares, a task's type by the code it changes; the summary its
// agent wrote (own, one line, its own `type: ` dropped), else its title,
// each as summaryOf reads it, the first whose subject passes the check
// where a squash lands it, a Draft's prefix too, never cut; else "the
// code of #n".
func subjects(issue int, own, title, kind string, scope, code []string, s commitmsg.Settings) Subjects {
	sc, typ, r, own := commitScope(scope), commitType(kind, code), s, strings.TrimSpace(own)
	if r.SubjectChars = forge.TitleMax - len("Draft: "); s.SubjectChars > 0 {
		r.SubjectChars = min(s.SubjectChars-squashRoom, forge.TitleMax) - len("Draft: ")
	}
	sum, mine := fmt.Sprintf("the code of #%d", issue), summaryOf(typeHead.ReplaceAllString(own, ""), s)
	if strings.ContainsAny(own, "\r\n") {
		mine = "" // one line, or none
	}
	for _, c := range []string{mine, summaryOf(title, s)} {
		if found, err := commitmsg.Check(subject(typ, sc, c, r), r); c != "" && err == nil && len(found) == 0 {
			sum = c
			break
		}
	}
	sub := Subjects{Tests: subject("test", sc, sum, r), Code: subject(typ, sc, sum, r)}
	if own != "" && mine != sum {
		sub.Refused = own
	}
	if kind == devmark.KindTask && typ == "fix" && strings.HasPrefix(sub.Code, typ) {
		sub.Note = shippedTaskNote
	}
	return sub
}

// openedAt is out/merge-request.yaml at its opening's head h: the
// branch's key, the issue's title, its body; ready only when green with
// no cap reached; the branch from the tester's Draft, the tests in a
// commit apart; the record kept on it. left, what its agent lists as left
// (LeftFile), beside its refusals, kept in its record for the next rounds
// (#2572); said, its agent's notes, shown and nothing more.
func openedAt(a devmark.Act, title string, sub Subjects, h atHead, left, said []string) map[string]any {
	ready := isReady(a)
	h.Draft = !ready
	b := describe(a, ready, sub, h, left, said...)
	r := a.Written(b)
	r.Left = left
	mr := map[string]any{"key": fmt.Sprint(a.Issue), "title": title, "body": b, "draft": !ready,
		"record": map[string]any{"sticky": devmark.RecordKey, "body": recordBody(r)}, "message": sub.Code}
	if sub.Code != "" {
		mr["title"] = sub.Code
	}
	if a.From != "" {
		mr["from"] = a.From
	}
	if a.Merged != "" {
		mr["merged"] = a.Merged
	}
	if len(a.Tests) > 0 {
		mr["commits"] = []map[string]any{{"message": sub.Tests, "files": a.Tests}}
	}
	return mr
}

// isReady says its pull request is ready for review by its record: green,
// no cap reached, its agent not failed.
func isReady(a devmark.Act) bool {
	return a.Proof != nil && a.Proof.Result == devmark.Green && len(a.Caps) == 0 && a.AgentFailed == ""
}

// atHead is what a description says of the head it is written at (#2572):
// the review round that wrote it, 0 its opening; a Draft on the forge as
// the round read it; whether the round pushed it; the tries its agent
// listed (TriedFile); Words, whether it said anything beside its code;
// Checks, what the project's checks on the forge said there, "" when
// still running.
type atHead struct {
	Round  int
	Draft  bool
	Pushed bool
	Tries  []string
	Words  bool
	Checks string
	// Size: its change past its Scope's estimate, in one sentence
	// (sized); "" within it, or with no estimate.
	Size string
}

// describe is its pull request's body at head h: the issue it closes, or
// is part of when a part is left (after #2216). What is left is a fact
// or its agent's own field, never read out of prose, the engine stating facts only: a
// file the change needed refused, as only a person's; left, the items
// its agent lists in LeftFile but its follow-ups for the product owner,
// listed under FollowUpHeading, which keep nothing open (#3026). Then
// what changed, what was left out, what ran, what was tried at h. Its
// shipped type's note under its changes. said: its agent's notes, shown
// under NotedHeading; they keep nothing open.
func describe(a devmark.Act, ready bool, sub Subjects, h atHead, left []string, said ...string) string {
	var b strings.Builder
	persons, others := refusals(a.Refused)
	left, next := followUps(left)
	if all := catchAll(a.Refused); all != "" { // said once, above the files it refused
		persons = slices.Insert(persons, 0, strings.ToUpper(all[:1])+all[1:]+".")
	}
	left = slices.Concat(persons, left)
	kept, unread := said, a.Unread
	if len(left) == 0 {
		fmt.Fprintf(&b, "Closes #%d\n\n", a.Issue)
	} else { // on top, where the reviewer's intent lens and a person read first
		fmt.Fprintf(&b, "Part of #%d\n\n## %s\n\nLeft out of this change, so #%d stays open: a person does each, or says it is not needed.\n\n%s\n\n", a.Issue, LeftHeading, a.Issue, strings.Join(left, "\n\n"))
	}
	switch {
	case ready && len(left) > 0:
		fmt.Fprintf(&b, "The developer's code for part of #%d: the project's tests green on it, not on what is left above.\n\n", a.Issue)
	case ready && len(a.Unproven) > 0:
		fmt.Fprintf(&b, "The developer's code for #%d: the project's tests green on it; the scenarios under %s no test proves.\n\n", a.Issue, UnprovenHeading)
	case ready:
		fmt.Fprintf(&b, "The developer's code for #%d, proven on the project's tests.\n\n", a.Issue)
	default:
		fmt.Fprintf(&b, "The developer's code for #%d, **a Draft**: not proven green, a cap reached, or its agent failed. "+
			"A person takes it from here, or removes the claim on the issue.\n\n", a.Issue)
	}
	b.WriteString("## Changes\n\n")
	files := func(l []string) string {
		q := make([]string, len(l))
		for i, f := range l {
			q[i] = "`" + f + "`"
		}
		return strings.Join(q, ", ")
	}
	if len(a.Code) > 0 {
		fmt.Fprintf(&b, "- Code: %s.\n", files(a.Code))
	}
	if h.Size != "" {
		fmt.Fprintf(&b, "- Its size: %s.\n", h.Size)
	}
	if len(a.Tests) > 0 {
		fmt.Fprintf(&b, "- Tests, in a commit apart: %s.\n", files(a.Tests))
	}
	if len(a.Beside) > 0 {
		fmt.Fprintf(&b, "- New test files beside the issue's %s: %s; the product owner adds them to the %[1]s at its next run.\n", worktext.Name(worktext.Scope), files(a.Beside))
	}
	if a.NoTest {
		b.WriteString("- The tester found that no acceptance test applied to this issue: no test is frozen for it.\n")
	}
	if len(a.Acceptance) > 0 {
		fmt.Fprintf(&b, "- The tester's acceptance tests, read-only to the developer, from `%s%d`: %s.\n", testmark.TestsBranch, a.Issue, files(a.Acceptance))
	}
	if a.RedUnproven != "" {
		fmt.Fprintf(&b, "- **Red unproven**: their red proof on the base was not settled by the tester's judge: %s.\n", a.RedUnproven)
	}
	if len(a.Beyond) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\nFiles changed beyond the issue's %s, the product owner's hint, each with its agent's reason: the reviewer's intent lens judges each.\n\n%s",
			BeyondHeading, worktext.Name(worktext.Scope), devmark.BeyondLines(a.Beyond))
	}
	if len(a.Unproven) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\n%s\n\n%s\n", UnprovenHeading, unprovenLead, strings.Join(a.Unproven, "\n"))
	}
	if len(next) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\nFollow-ups found on the way, each an issue to open, posted on #%d for the product owner: they keep nothing open.\n\n%s\n", FollowUpHeading, a.Issue, strings.Join(next, "\n"))
	}
	if len(others) > 0 {
		b.WriteString("\n## Left out\n\nRefused at apply, out of its bounds: an issue for a person, not this change.\n\n" + strings.Join(others, "\n") + "\n")
	}
	if len(kept) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\nIts agent's notes, as it wrote them. They are not read for what keeps #%d open: that is a file refused, or an item its agent lists in `%s` for a person, both on top.\n\n%s\n", NotedHeading, a.Issue, LeftFile, strings.Join(kept, "\n\n"))
	}
	if len(unread) > 0 {
		b.WriteString("\n## Its agent's words, unread\n\nRead as no YAML, nothing of them applied: they keep nothing open, and no objection in them reached the tester.\n\n")
		for _, u := range unread {
			b.WriteString(u + "\n")
		}
	}
	fmt.Fprintf(&b, "\n## %s\n\n", worktext.Name(worktext.Verification))
	fmt.Fprintf(&b, "- %s\n", rightsLine())
	if a.AgentFailed != "" {
		fmt.Fprintf(&b, "- Its agent failed: %s. What it edited was proven all the same.\n", a.AgentFailed)
	}
	if a.Proof != nil {
		b.WriteString(devmark.ProofLines(*a.Proof, a.Caps))
	}
	b.WriteString(tried(a, ready, h))
	out := b.String()
	if sub.Note != "" {
		out = strings.Replace(out, "## Changes\n\n", "## Changes\n\n"+sub.Note+"\n", 1)
	}
	return out
}

// TriedHeading heads what its description says was tried at its head,
// and not: a pull request tells its own try under this heading, the
// project's rule written in
// docs/adr/0043-a-try-is-told-in-its-pull-request.md.
const TriedHeading = "Tried"

// The lines of `## Tried` a ready run rewrites (#2572): its Draft state,
// the project's checks on the forge.
const (
	draftLine  = "- Draft: "
	checksLine = "- The project's checks on the forge at this head: "
)

// tried is its description's `## Tried` at head h: its Draft state, its
// code on the project's tests, the project's checks on the forge, the
// tries its agent reported; what was not tried.
func tried(a devmark.Act, ready bool, h atHead) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n## %s\n\n", TriedHeading)
	switch {
	case ready && !h.Draft:
		b.WriteString(draftLine + "no, ready for review: its code proven green, no cap reached.\n")
	case ready:
		b.WriteString(draftLine + "yes, until every project check at this head is green: then the developer marks it ready for review.\n")
	default:
		var why []string
		switch {
		case a.Proof == nil:
			why = append(why, "no proof of its code")
		case a.Proof.Result != devmark.Green:
			why = append(why, "its code not proven green")
		}
		if len(a.Caps) > 0 {
			why = append(why, "a cap reached")
		}
		if a.AgentFailed != "" {
			why = append(why, "its agent failed")
		}
		b.WriteString(draftLine + "yes: " + strings.Join(why, ", ") + ".\n")
	}
	at := "before this opened"
	if h.Round > 0 {
		at = fmt.Sprintf("at review round %d", h.Round)
	}
	if a.Proof != nil {
		fmt.Fprintf(&b, "- Its code on the project's tests, on a fresh checkout, %s: %s.\n", at, a.Proof.Said())
	} else {
		b.WriteString("- Its code not run on the project's tests.\n")
	}
	switch {
	case h.Checks != "":
		b.WriteString(checksLine + h.Checks + ".\n")
	case h.Round > 0 && !h.Pushed:
		b.WriteString(checksLine + "no new head pushed by this round: as they were.\n")
	default:
		b.WriteString(checksLine + "pending as this is written: they run on its push.\n")
	}
	switch {
	case len(h.Tries) > 0:
		fmt.Fprintf(&b, "- Tried by its agent, as it lists it in `%s`:\n", TriedFile)
		for _, t := range h.Tries {
			fmt.Fprintf(&b, "  - %s\n", t)
		}
	case h.Words:
		// Its words are shown as it wrote them, never read for a try:
		// the engine says what it knows, no "not tried" in its name.
		fmt.Fprintf(&b, "- Its agent lists no try in `%s`; what it says it ran, if anything, is in its own words on this pull request.\n", TriedFile)
	default:
		fmt.Fprintf(&b, "- Its agent lists no try in `%s`, and says nothing beside its code.\n", TriedFile)
	}
	b.WriteString("- Not tried by a person.\n")
	return b.String()
}

// LeftHeading heads what its change left for a person, on top of its
// pull request.
const LeftHeading = "Left for a person"

// FollowUpHeading heads its agent's follow-ups for the product owner on
// its pull request: listed, they keep nothing open.
const FollowUpHeading = "For the product owner"

// NotedHeading heads its agent's notes on its pull request: shown, they
// keep the issue open not.
const NotedHeading = "Noted by its agent"

// refusals says each refusal, a line each: persons, of a file only a
// person changes — a gate's, the CI's, one that steers agents, one not
// text: work the issue may need, left; others, a frozen test, a path out
// of the worktree.
func refusals(refused []devmark.Refusal) (persons, others []string) {
	for _, r := range refused {
		switch r.Rule {
		case "gate-file", "steering-file", "not-text":
			persons = append(persons, fmt.Sprintf("- `%s`: refused at apply: %s", r.File, why(r)))
		default:
			others = append(others, fmt.Sprintf("- `%s`: %s", r.File, why(r)))
		}
	}
	return persons, others
}

// recordBody is the comment holding the record on its pull request: what
// a fresh run reads of the last, and the auditor of its code.
func recordBody(a devmark.Act) string {
	r := a
	r.Act, r.Passed = "code", nil
	var b strings.Builder
	b.WriteString("**The developer**'s record of this pull request, for its next runs and the auditor.\n\n")
	for _, x := range r.Rounds {
		fmt.Fprintf(&b, "- %s: %d asked, %s", devmark.RoundName(x, "Review round"), len(x.Asked), devmark.RoundResult(x))
		if x.Whys {
			b.WriteString(", the five whys run")
		}
		b.WriteString(".\n")
	}
	if len(r.Rounds) > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s\n", r.Line())
	return b.String()
}

// FromPersonHeading heads a person's text on its description, kept apart
// from the engine's part, which each round rewrites (#2572).
const FromPersonHeading = "From a person"

// personLead opens the person's part: what it is, said once.
const personLead = "A person's text on this pull request, kept as they left it: each round rewrites the developer's part above, never this one."

// personMark is where the person's part opens on a description.
const personMark = "\n## " + FromPersonHeading + "\n\n" + personLead + "\n"

// withPerson is the engine's part of a description, the person's text of
// live, the description on the forge, kept below it under its own
// heading (#2572); a the record that says what the engine wrote last.
func withPerson(engine string, a devmark.Act, live string) string {
	p := personPart(a, live)
	if p == "" {
		return engine
	}
	return strings.TrimRight(engine, "\n") + "\n" + personMark + "\n" + p + "\n"
}

// splitPerson is a description written by the engine, its own part and
// the person's apart.
func splitPerson(d string) (engine, person string) {
	d = strings.ReplaceAll(d, "\r\n", "\n")
	at := personAt(d)
	if at < 0 {
		return d, ""
	}
	return d[:at], strings.TrimSpace(d[at+len(personMark):])
}

// personAt is where personMark opens on d outside every fenced block,
// -1 when it does not: its agent's text keeps a block as written, the
// engine quotes its words in one, and a marker there is the agent's,
// never the opening of a person's part.
func personAt(d string) int {
	lines := strings.Split(d, "\n")
	fenced, _ := record.Fenced(lines, true)
	off := 0
	for i, l := range lines {
		if i > 0 && !fenced[i] && l == "## "+FromPersonHeading && strings.HasPrefix(d[off-1:], personMark) {
			return off - 1
		}
		off += len(l) + 1
	}
	return -1
}

// personPart is a person's text on live, the description on the forge:
// the part the engine kept apart when live is the last it wrote; else,
// a person edited it: what they wrote below the engine's part, or, when
// they edited that part, the whole of live, as they left it. A record
// from before its description was kept: a description of the engine's
// own shape (its closing line, its `## Tried`) is the engine's, any other
// a person's.
func personPart(a devmark.Act, live string) string {
	l := strings.TrimSpace(strings.ReplaceAll(live, "\r\n", "\n"))
	switch {
	case l == "":
		return ""
	case a.WroteMark == "":
		closing := fmt.Sprintf("Closes #%d\n", a.Issue)
		part := fmt.Sprintf("Part of #%d\n", a.Issue)
		if (strings.HasPrefix(l, closing) || strings.HasPrefix(l, part)) && strings.Contains(l, "\n## "+TriedHeading+"\n") {
			return ""
		}
		return l
	case devmark.DescriptionMark(l) == a.WroteMark:
		_, p := splitPerson(l)
		return p
	}
	if a.Wrote != "" {
		engine, _ := splitPerson(a.Wrote)
		if engine = strings.TrimSpace(engine); strings.HasPrefix(l, engine) {
			rest := l[len(engine):]
			if at := personAt(rest); at >= 0 {
				rest = rest[at+len(personMark):]
			} else if strings.HasPrefix(strings.TrimSpace(rest), "## "+FromPersonHeading+"\n") {
				_, rest, _ = strings.Cut(strings.TrimSpace(rest), "\n")
			}
			return strings.TrimSpace(rest)
		}
	}
	return l
}

// readyDescription is its description once its Draft is marked ready at
// head, every project check there green (#2572): the last the engine
// wrote, its Draft state and its checks said anew, a person's edit kept
// apart; "" when its record keeps no description to say it in.
func readyDescription(a devmark.Act, live, head string) string {
	if a.Wrote == "" {
		return ""
	}
	engine, _ := splitPerson(a.Wrote)
	draft := fmt.Sprintf("The developer's code for #%d, **a Draft**:", a.Issue)
	lines := strings.Split(engine, "\n")
	for i, l := range lines {
		switch {
		case strings.HasPrefix(l, draft):
			lines[i] = fmt.Sprintf("The developer's code for #%d: every project check green at its head, marked ready for review; its own proof below.", a.Issue)
		case strings.HasPrefix(l, draftLine):
			lines[i] = draftLine + "no, marked ready for review: every project check at this head green, no cap reached."
		case strings.HasPrefix(l, checksLine):
			lines[i] = checksLine + "every one green at " + devmark.ShortSHA(head) + "."
		}
	}
	return withPerson(strings.Join(lines, "\n"), a, live)
}

// described is a, its round n ended, with the description it writes on
// its pull request at the head the round ends at (#2572), put in mr: a
// person's edit on r's, the live one, kept apart; left, what its agent
// lists as left this round, nil when it wrote no LeftFile: the last list
// stands; words, its agent's notes and closing words, its tries read in
// them. Kept in its record, for the next round.
func described(runDir, repo string, b Bounds, r round, a devmark.Act, n int, pushed bool, left, words []string, mr map[string]any) devmark.Act {
	if left != nil {
		a.Left = left
	}
	a.Unproven = unprovenLines(b.Unproven)
	cs, _ := committerSettings(repo, fmt.Sprintf("merge request %d", r.MR))
	sub := subjects(a.Issue, "", issueTitle(runDir, a.Issue), b.Kind, b.Scope, union(a.Code, draftCode(repo, a.At, a.From, b)), cs)
	h := atHead{Round: n, Draft: r.Draft, Pushed: pushed, Tries: triedIn(runDir), Words: slices.ContainsFunc(words, func(w string) bool { return strings.TrimSpace(w) != "" })}
	desc := withPerson(describe(a, isReady(a), Subjects{Note: sub.Note}, h, a.Left), a, r.Description)
	mr["body"], mr["describe"] = desc, true
	return a.Written(desc)
}

// estimateWords is a size as the product owner writes it in a Scope,
// "about N lines", a few words between allowed ("about 200 lines of
// non-test Go", "about 50 new lines").
var estimateWords = regexp.MustCompile(`(?i)\babout\s+([0-9][0-9,]*)\s+(?:[a-z-]+\s+){0,2}?lines\b`)

// estimateIn is the lines of code, tests apart, a Scope estimates: the
// first size it gives (estimateWords); 0 for none, nothing measured.
func estimateIn(scope string) int {
	m := estimateWords.FindStringSubmatch(scope)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	return n
}

// patchStats is git's count of the lines a patch adds and removes, by
// file: a diff read as the applier reads it (numstats); a file written
// whole, against its blob at base in repo, none there for a new file. A
// patch git does not read counts none: it is refused at apply.
func patchStats(repo, base string, v any) []stat {
	if diff, ok := v.(string); ok {
		stats, _ := numstats(intent.NormalizeDiff(diff))
		return stats
	}
	m, _ := v.(map[string]any)
	file, _ := m["file"].(string)
	content, written := m["content"].(string)
	if file == "" || !written {
		return nil
	}
	blob, err := gitcmd.Cmd{Dir: repo, Args: []string{"hash-object", "-w", "--stdin"}, Stdin: strings.NewReader(content)}.Output()
	if err != nil {
		return nil
	}
	old := base + ":" + path.Clean(file)
	if _, err := (gitcmd.Cmd{Dir: repo, Args: []string{"cat-file", "-e", old}}).Output(); err != nil {
		n := 0 // a new file: its lines all added
		for range strings.Lines(content) {
			n++
		}
		return []stat{{file: file, lines: n}}
	}
	out, err := gitcmd.Cmd{Dir: repo, Args: []string{"diff", "--numstat", old, strings.TrimSpace(blob)}}.Output()
	if err != nil {
		return nil
	}
	f := strings.Fields(out)
	if len(f) < 2 {
		return nil
	}
	added, _ := strconv.Atoi(f[0])
	removed, _ := strconv.Atoi(f[1])
	return []stat{{file: file, lines: added + removed}}
}

// estimateCount is a Scope's estimate as a count: an indicator in lines
// of code, tests apart, its far the default. Its value is the issue's,
// not a setting: who wrote the Scope set it.
var estimateCount = count.Decl{Name: "estimate", Kind: count.Indicator, Unit: "non-test lines",
	Past: "said on the pull request, delivered whole; far past, the product owner is asked whether the target was misread or the estimate wrong"}

// estimateSetBy is who sets a Scope's estimate.
const estimateSetBy = "the product owner, in the issue's Scope"

// sized checks its change's code against the Scope's estimate: the lines
// its patches add and remove in files that are not tests, by the
// project's one definition of a test file. Past it, said in one sentence
// (count.Overrun.Finding), the change kept whole, guess its agent's note
// read as its reason; far past, the product owner is asked, its question
// written in the run's out/ for the line (count.Overrun.Ask). No
// estimate, or within it: nothing said.
func sized(runDir, repo, base, where string, estimate int, patches []intent.Intention, def testdef.Def, guess string) (string, *verdict.Finding, error) {
	lines := 0
	for _, p := range patches {
		for _, st := range patchStats(repo, base, p.Value) {
			if !def.Test(path.Clean(st.file)) {
				lines += st.lines
			}
		}
	}
	o, past := estimateCount.Over(estimate, lines)
	if !past {
		return "", nil, nil
	}
	guess, _, _ = strings.Cut(strings.TrimSpace(guess), "\n")
	guess = strings.TrimSuffix(strings.TrimSpace(guess), ".")
	asks := ""
	if o.Level == count.FarPast {
		asks = "the product owner is asked whether the target was misread or the estimate wrong"
		if err := o.Ask(filepath.Join(runDir, "out"), estimateSetBy, guess); err != nil {
			return "", nil, err
		}
	}
	f := o.Finding("estimate-past", where, count.Kept(guess), asks)
	return f.Message, &f, nil
}
