package developer

// The pull request (ADR-0054, step 4): the App's, opened by the engine at
// apply. Its branch starts from the tester's Draft, the acceptance tests
// on it; its code and its tests in commits apart; its body says what
// changed, what was left out, what ran and what was not tried; its record
// is hidden in workline's own comment on it, for the next rounds and the
// auditor (ADR-0046).

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/kit/devmark"
	"github.com/JN0V/workline/internal/kit/testmark"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/intent"
	"github.com/JN0V/workline/internal/kit/commitmsg"
	"github.com/JN0V/workline/internal/kit/testdef"
	"github.com/JN0V/workline/internal/work"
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
var squashRoom = len(" (#12345)")

// subjects are its commits' subjects for the issue, as the project's
// committer checks them: `test` and the issue's kind, the folder its
// Scope shares, a task's type by the code it changes; the summary its
// agent wrote (own, one line, its own `type: ` dropped), else its title,
// each as summaryOf reads it, the first whose subject passes the check
// where a squash lands it, a Draft's prefix too, never cut; else "the
// code of #n".
func subjects(issue int, own, title, kind string, scope, code []string, s commitmsg.Settings) Subjects {
	sc, typ, r, own := commitScope(scope), commitType(kind, code), s, strings.TrimSpace(own)
	if r.SubjectMax = forge.TitleMax - len("Draft: "); s.SubjectMax > 0 {
		r.SubjectMax = min(s.SubjectMax-squashRoom, forge.TitleMax) - len("Draft: ")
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

// mergeRequest is out/merge-request.yaml: the branch's key, the issue's
// title, its body; ready only when green with no cap reached; the branch
// from the tester's Draft, the tests in a commit apart; the record kept
// on it; left, what it leaves for a person beside its refusals.
func mergeRequest(a devmark.Act, title string, sub Subjects, left ...string) map[string]any {
	return openedAt(a, title, sub, atHead{}, left, nil)
}

// openedAt is mergeRequest at its opening's head h: said, its agent's
// words of a part not done, left too and kept in its record for the next
// rounds (#2572).
func openedAt(a devmark.Act, title string, sub Subjects, h atHead, left, said []string) map[string]any {
	ready := isReady(a)
	h.Draft = !ready
	b := describe(a, ready, sub, h, slices.Concat(left, said)...)
	r := a.Written(b)
	r.Left = said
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
// reported; Checks, what the project's checks on the forge said there,
// "" when still running.
// Scenarios, the issue's Validation scenarios, and ForPerson, the open
// issues titled `For a person:` linked to it, say which of its agent's words keep the
// issue open (#2645); NotRun, the tries those words say not run.
type atHead struct {
	Round     int
	Draft     bool
	Pushed    bool
	Tries     []string
	Checks    string
	Scenarios []string
	ForPerson []int
	NotRun    []string
}

// body is its pull request's body at its opening.
func body(a devmark.Act, ready bool, left ...string) string {
	return describe(a, ready, Subjects{}, atHead{Draft: !ready}, left...)
}

// describe is its pull request's body at head h: the issue it closes, or
// is part of when a part is left (after #2216): a file the change needed
// refused, a Validation scenario its agent's words say not met, a try
// they say not run that no `For a person:` issue holds (#2645); what
// changed, what was left out, what ran, what was tried and not at h. Its
// shipped type's note under its changes. said: its agent's notes.
func describe(a devmark.Act, ready bool, sub Subjects, h atHead, said ...string) string {
	var b strings.Builder
	persons, others := refusals(a.Refused)
	left, kept, notRun := slices.Clone(persons), []string(nil), []string(nil)
	var tryLeft bool
	var unread []string
	for i, w := range slices.Concat(said, a.Unread) {
		named, opens, nr, held := partLeft(w, h)
		// An issue with no scenario: its agent's note keeps it open, as
		// before #2645, nothing else to read it by.
		opens = opens || i < len(said) && len(h.Scenarios) == 0
		notRun = append(notRun, nr...)
		wTryLeft := len(nr) > held
		tryLeft = tryLeft || wTryLeft
		switch {
		case opens && len(named) > 0:
			left = append(left, scenariosLine(named)+"\n\n"+w)
		case opens, i < len(said) && wTryLeft: // a note of a try left keeps it open: never under Noted
			left = append(left, w)
		case i < len(said):
			kept = append(kept, w)
		default:
			unread = append(unread, w)
		}
	}
	if tryLeft {
		left = append(left, fmt.Sprintf("- A try its agent could not run, told under `## %s`: no open `%s` issue linked to this one, and named, holds it.", TriedHeading, ForPersonPrefix))
	}
	h.NotRun = notRun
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
	if len(a.Tests) > 0 {
		fmt.Fprintf(&b, "- Tests, in a commit apart: %s.\n", files(a.Tests))
	}
	if len(a.Beside) > 0 {
		fmt.Fprintf(&b, "- New test files beside the issue's %s: %s; the product owner adds them to the %[1]s at its next run.\n", work.Name(work.Scope), files(a.Beside))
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
			BeyondHeading, work.Name(work.Scope), devmark.BeyondLines(a.Beyond))
	}
	if len(a.Unproven) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\n%s\n\n%s\n", UnprovenHeading, unprovenLead, strings.Join(a.Unproven, "\n"))
	}
	if len(others) > 0 {
		b.WriteString("\n## Left out\n\nRefused at apply, out of its bounds: an issue for a person, not this change.\n\n" + strings.Join(others, "\n") + "\n")
	}
	if len(kept) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\nIts agent's words of a part not done that name none of the issue's Validation scenarios: they do not keep #%d open; a person reads them.\n\n%s\n", NotedHeading, a.Issue, strings.Join(kept, "\n\n"))
	}
	if len(unread) > 0 {
		b.WriteString("\n## Its agent's words, unread\n\nA person reads them: a part not done, or an objection to a frozen test, may be among them.\n\n")
		for _, u := range unread {
			b.WriteString(u + "\n")
		}
	}
	fmt.Fprintf(&b, "\n## %s\n\n", work.Name(work.Verification))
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
	if len(h.NotRun) > 0 {
		b.WriteString("- Not run by its agent, as it says why:\n")
		for _, t := range h.NotRun {
			fmt.Fprintf(&b, "  - %s\n", t)
		}
	}
	if len(h.Tries) == 0 {
		b.WriteString("- Not tried: the commands the issue names to verify it, nor a person's use of it.\n")
		return b.String()
	}
	b.WriteString("- Tried by its agent, as it reports it:\n")
	for _, t := range h.Tries {
		fmt.Fprintf(&b, "  - %s\n", t)
	}
	b.WriteString("- Not tried: a person's use of it; the commands the issue names to verify it, but for what its agent reports above.\n")
	return b.String()
}

// tryWords are its agent's words that report a try: a note, or a
// paragraph of its closing words, opening on Tried, Ran or Run (#2572);
// each made one inert line.
var tryWords = regexp.MustCompile(`(?i)^(?:[-*>]\s*)?(?:\*\*)?(?:tried|ran|run|tested by hand)\b`)

// tries are the tries its agent reported in texts, its notes and its
// closing words.
func tries(texts ...string) []string {
	var out []string
	for _, t := range texts {
		for _, p := range strings.Split(strings.ReplaceAll(t, "\r\n", "\n"), "\n\n") {
			p = strings.TrimSpace(p)
			if !tryWords.MatchString(p) {
				continue
			}
			line := strings.Join(strings.Fields(p), " ")
			if line = devmark.InertText(line); !slices.Contains(out, line) {
				out = append(out, line)
			}
		}
	}
	return out
}

// LeftHeading heads what its change left for a person, on top of its
// pull request.
const LeftHeading = "Left for a person"

// notDoneWords are its agent's words saying a part left (#2216): they
// keep the issue open only by the Validation scenario they name (#2645).
var notDoneWords = regexp.MustCompile(`(?im)^\s*>?\s*(?:not done|left out)\b`)

// notRunWords are its agent's words saying a try it could not run: a
// paragraph opening on Not tried or Not run (#2645).
var notRunWords = regexp.MustCompile(`(?i)^(?:[-*>]\s*)?(?:\*\*)?not (?:tried|run)\b`)

// tryWord is a try a paragraph speaks of; notRunPhrase, a run it says
// not made: `was not run`, `could not run`, `never tried`… (#2645).
var (
	tryWord      = regexp.MustCompile(`(?i)\btr(?:y|ies)\b`)
	notRunPhrase = regexp.MustCompile(`(?i)\b(?:not|never|cannot|can't|couldn't|wasn't|weren't)\s+(?:been\s+|be\s+)?(?:run|ran|tried)\b`)
)

// saysNotRun says paragraph p tells a try not run, whatever its opening
// words (#2645): opening on Not tried or Not run; a try it says not run
// or never tried; or `Not done:` words of a try, as #2612's and #2628's
// "Not done: the Verification's manual try … was not run".
func saysNotRun(p string) bool {
	return notRunWords.MatchString(p) ||
		tryWord.MatchString(p) && (notDoneWords.MatchString(p) || notRunPhrase.MatchString(p))
}

// issueNumber is an issue its agent's words name, `#n`.
var issueNumber = regexp.MustCompile(`#(\d+)\b`)

// fence is a line that opens or closes a fence, `~~~` or three backticks.
var fence = regexp.MustCompile("(?m)^(?:~~~+|```+)[^\n]*$")

// NotedHeading heads its agent's words of a part not done that keep the
// issue open not (#2645).
const NotedHeading = "Noted by its agent"

// partLeft reads w, its agent's words, by paragraph, as h's issue holds
// them (#2645): named, the issue's Validation scenarios its `Not done:`
// words name; opens, whether those keep the issue open: a scenario
// named, or, the issue naming none, `Not done:` words alone, nothing else
// to read them by; notRun, the tries it says not run, each an inert line,
// held of them by a `For a person:` issue they name.
func partLeft(w string, h atHead) (named []string, opens bool, notRun []string, held int) {
	// Closing words unread come fenced: the fence is not theirs.
	w = fence.ReplaceAllString(strings.ReplaceAll(w, "\r\n", "\n"), "")
	for _, p := range strings.Split(w, "\n\n") {
		p = strings.TrimSpace(p)
		if notDoneWords.MatchString(p) {
			if len(h.Scenarios) == 0 {
				opens = true
			}
			for _, sc := range h.Scenarios {
				if namesScenario(p, sc) && !slices.Contains(named, sc) {
					named, opens = append(named, sc), true
				}
			}
		}
		if saysNotRun(p) {
			line := devmark.InertText(strings.Join(strings.Fields(p), " "))
			if namesAny(p, h.ForPerson) {
				line += " (held by a linked `" + ForPersonPrefix + "` issue it names)"
				held++
			}
			notRun = append(notRun, line)
		}
	}
	return named, opens, notRun, held
}

// namesScenario says p names the scenario sc as the issue writes it:
// its whole name, case and all, between word bounds, bolded or not; a
// word of it, or a word holding it, names it not (#2645).
func namesScenario(p, sc string) bool {
	sc = strings.TrimSpace(sc)
	if sc == "" {
		return false
	}
	return regexp.MustCompile(`(?:^|[^\pL\pN_])` + regexp.QuoteMeta(sc) + `(?:$|[^\pL\pN_])`).MatchString(p)
}

// namesAny says p names one of the issues forPerson.
func namesAny(p string, forPerson []int) bool {
	for _, m := range issueNumber.FindAllStringSubmatch(p, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && slices.Contains(forPerson, n) {
			return true
		}
	}
	return false
}

// scenariosLine names the Validation scenarios its agent says not met.
func scenariosLine(named []string) string {
	q := make([]string, len(named))
	for i, n := range named {
		q[i] = "**" + n + "**"
	}
	if len(q) == 1 {
		return "- The Validation scenario not met, as its agent names it: " + q[0] + "."
	}
	return "- The Validation scenarios not met, as its agent names them: " + strings.Join(q, ", ") + "."
}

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
		if line := mergeRoundLine(x); line != "" {
			fmt.Fprintf(&b, "- Review round %d: %s", x.N, line)
		} else {
			fmt.Fprintf(&b, "- Review round %d: %d asked, %s", x.N, len(x.Asked), devmark.RoundResult(x))
		}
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
	engine, person, _ = strings.Cut(d, personMark)
	return engine, strings.TrimSpace(person)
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
			if _, p, ok := strings.Cut(rest, personMark); ok {
				rest = p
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

// notDone are its agent's notes of round n that say a part not done, as
// its description says them under what is left (after #2216).
func notDone(notes []string, n int) []string {
	var out []string
	for _, t := range notes {
		if notDoneWords.MatchString(t) || notRunWords.MatchString(strings.TrimSpace(t)) {
			out = append(out, fmt.Sprintf("Its agent's note, review round %d:\n\n%s", n, devmark.InertText(t)))
		}
	}
	return out
}

// described is a, its round n ended, with the description it writes on
// its pull request at the head the round ends at (#2572), put in mr: a
// person's edit on r's, the live one, kept apart; words, its agent's
// notes and closing words, its tries and its part not done read in them.
// Kept in its record, for the next round.
func described(runDir, repo string, b Bounds, r round, a devmark.Act, n int, pushed bool, words []string, mr map[string]any) devmark.Act {
	if said := notDone(words, n); len(said) > 0 {
		a.Left = said
	}
	a.Unproven = unprovenLines(b.Unproven)
	cs, _ := committerSettings(repo, fmt.Sprintf("merge request %d", r.MR))
	sub := subjects(a.Issue, "", issueTitle(runDir, a.Issue), b.Kind, b.Scope, union(a.Code, draftCode(repo, a.At, a.From, b)), cs)
	h := atHead{Round: n, Draft: r.Draft, Pushed: pushed, Tries: tries(words...), Scenarios: b.Scenarios, ForPerson: b.ForPerson}
	desc := withPerson(describe(a, isReady(a), Subjects{Note: sub.Note}, h, a.Left...), a, r.Description)
	mr["body"], mr["describe"] = desc, true
	return a.Written(desc)
}
