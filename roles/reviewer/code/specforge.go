package reviewer

// A spec on the forge (ADR-0020, #128): in the gardening line, after the
// product owner, the reviewer reads the issues it refined, up to
// `specs-per-run` a run (#433): four sections written, not ready, the body
// not read as it is. What it finds on each goes to one comment on that
// issue, which hides a record the product owner reads back: ready is held
// while an important finding is open; the product owner answers at its
// next refine; past `spec-rounds` reviews in a row with findings open, the
// next is a question to a person, and the reviewer stops reading it.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/jsonfile"
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/role"
)

// gardening is the event the reviewer reads the refined specs on: the
// gardening line's, after the product owner.
const gardening = "schedule"

// issueEvent is the line of states' event (ADR-0059): the product owner
// woken on one issue to refine, the reviewer reads that issue's spec
// alone, at once, not the night's queue.
const issueEvent = "issue"

// onlyIssue is the issue an `issue` event names: its spec alone is read;
// -1 on that event with none named, nothing read; 0 on another event.
func onlyIssue() int {
	if os.Getenv("WORKLINE_EVENT") != issueEvent {
		return 0
	}
	kind, num, _ := strings.Cut(os.Getenv("WORKLINE_TARGET"), ":")
	if n, err := strconv.Atoi(num); kind == "issue" && err == nil && n > 0 {
		return n
	}
	return -1
}

// keeper is the role whose refined issues the reviewer reads on the forge:
// it keeps their state (docs/spec/backlog-acts.md).
const keeper = "product-owner"

// waiting is an issue whose spec waits on a review, and what the reviewer
// recorded on it before.
type waiting struct {
	issue  forge.Issue
	prior  *record.SpecReview
	before string // the reviewer's comment as it reads, its findings carried to a person
	mine   []string
}

// revisable are the sections of an issue the product owner may rewrite to
// answer a finding, by its own rule (record.Revisable, ADR-0060): the
// Scope always, whoever wrote it, never the tester's Verification
// (ADR-0066); the Need, the
// Validation, an example or a bug's steps while a draft no person
// accepted, or a text as it wrote it. The others are a person's: the
// product owner asks its reporter, never rewrites them. Its state not
// read, it wrote nothing the reviewer can tell: drafts by their marker.
// Its text on top, the role's, is among them (record.SpecTop):
// rewritten through the Need it is taken into.
func revisable(is forge.Issue, st *record.State) []string {
	var all []string
	for _, s := range worktext.ByMeaning(is.Body) {
		all = append(all, s.Heading)
	}
	slices.Sort(all)
	mine := record.Revisable(is, st, &record.SpecReview{In: all})
	if record.TopRevisable(is, st) {
		mine = append(mine, record.SpecTop)
	}
	return mine
}

// keepersOrder reads the backlog's order as the product owner does
// (ADR-0040): priority and effort where its settings say the project
// keeps them, unset as before. A setting that does not read, or a family
// the project lacks, is said, and workline's own labels read: the order
// only says which spec is read first.
func keepersOrder(repo string, f forge.Backlog, open []forge.Issue) (*verdict.Finding, error) {
	said := func(err error) *verdict.Finding {
		return &verdict.Finding{Rule: "spec-order", Level: "info",
			Message: "the specs are read in workline's own priority order: the product owner's priority and effort settings do not read (" + err.Error() + ")"}
	}
	c, err := role.LoadProjectConfig(repo)
	if err != nil {
		return said(err), nil
	}
	var cfg record.Config
	settings := c.Roles[keeper].Settings
	if cfg.Priority, err = scale.ReadSetting(scale.Priority, settings[scale.Priority.Axis]); err != nil {
		return said(err), nil
	}
	if cfg.Effort, err = scale.ReadSetting(scale.Effort, settings[scale.Effort.Axis]); err != nil {
		return said(err), nil
	}
	scheme, _, err := record.Where(f, cfg, open)
	if errors.Is(err, forge.ErrUnreachable) {
		return nil, err
	}
	if err != nil {
		return said(err), nil
	}
	scale.Use(scheme)
	return nil, nil
}

// waitingSpecs finds, in the backlog's order, the issues whose spec waits
// on a review: kept by the product owner (on the issue event, the one it
// just ran on), not ready, their four sections
// written (drafts too), their body not read as it is, their rounds not
// stopped. One whose record does not read is passed over and said (#302):
// read again as round 1, it cost an agent call a night, and the issues
// after it waited.
func waitingSpecs(repo string, f forge.Backlog) (ws []waiting, unread []verdict.Finding, err error) {
	open, err := f.Issues()
	if err != nil {
		return nil, nil, err
	}
	if said, err := keepersOrder(repo, f, open); err != nil {
		return nil, nil, err
	} else if said != nil {
		unread = append(unread, *said)
	}
	record.Order(open)
	only := onlyIssue()
	for _, is := range open {
		if only != 0 && is.ID != only {
			continue
		}
		// Its sections read by the product owner's rule (#1062): text on
		// top may be its Need, which only its state tells; so one lacking
		// its Need alone, text on top, is read for that state first.
		lacks := record.NotReady(is, nil, true)
		needOnTop := len(lacks) == 1 && lacks[0] == worktext.Name(worktext.Need)+" is missing" && record.DescriptionOf(is.Body) != ""
		if record.Readied(is) || len(lacks) > 0 && !needOnTop {
			continue
		}
		comments, err := f.Comments(forge.Target{Kind: "issue", ID: is.ID})
		if err != nil {
			return nil, unread, err
		}
		// On the line's issue event, the product owner ran on this issue
		// in this run, just before (#840): judged with no write token, its
		// state comment is not on the forge yet, which the apply writes
		// after the reviewer ran. The night reads only the issues it keeps.
		kst, kept, kerr := record.ReadState(comments, keeper)
		if !kept && only == 0 {
			continue
		}
		if kerr != nil {
			kst = nil
		}
		if needOnTop && len(record.NotReady(is, kst, true)) > 0 {
			continue
		}
		prior, err := record.ReadSpecReview(comments)
		if err != nil {
			if !record.Accepted(is) { // accepted: a person's yes, the record read by nobody
				unread = append(unread, verdict.Finding{Rule: record.SpecRecordUnread, Where: fmt.Sprintf("#%d", is.ID), Level: "warn", Message: record.SpecUnread(err)})
			}
			continue
		}
		if prior != nil && (prior.Stopped || prior.Body == record.BodyDigest(is.Body) || prior.Over == record.BodyDigest(is.Body)) {
			// Read on this body, or not askable on it, its prompt over the
			// budget (#2296): not asked again until it changes.
			continue
		}
		w := waiting{issue: is, prior: prior, mine: revisable(is, kst)}
		for i := len(comments) - 1; i >= 0 && prior != nil; i-- {
			if strings.Contains(comments[i], record.SpecMarker) {
				w.before = comments[i]
				break
			}
		}
		ws = append(ws, w)
	}
	return ws, unread, nil
}

// round is the review this one is: one more after a review that left an
// important finding open for the product owner, else the first. Findings
// in the tester's Verification alone spend no round: the product owner
// does not answer them (ADR-0066), so they never put the issue to a
// person.
func round(prior *record.SpecReview) int {
	switch {
	case prior == nil || prior.Open == 0:
		return 1
	case prior.Testers():
		return prior.Round
	}
	return prior.Round + 1
}

// queue is what a spec run finds on the forge: the specs it reads, at most
// specs-per-run, in the backlog's order; the comments putting to a person
// those whose rounds are spent, which ask no agent and take no place; and
// what the run says: the issues passed over for a record that does not
// read, the rounds spent, the specs left for the next run.
type queue struct {
	read    []Spec
	stops   []intent.Intention
	stopped []string // what the summary says of each issue put to a person
	rest    []string // the specs left for the next run
	said    []verdict.Finding
}

// specOnForge is a spec run's first step on the forge: the issues that
// wait, read as specs; none, nothing asked; only issues whose rounds are
// spent, a question to a person on each and no agent. The issues passed
// over for a record that does not read are said, whatever the run does
// next.
func specOnForge(runDir, repo string, s Settings) (queue, int, bool) {
	var q queue
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil {
		return q, fail(fmt.Errorf("the issues to read: the forge: %v", err)), false
	}
	b, ok := f.(forge.Backlog)
	if f == nil || !ok {
		return q, final(runDir, Review{Subject: "spec", Status: verdict.Pass, Summary: "no forge: no refined issue to read",
			Findings: []verdict.Finding{{Rule: "no-forge", Level: "warn", Message: "on " + gardening + ", the reviewer reads the issues the product owner refined; " + forge.Missing}}}), false
	}
	ws, unread, err := waitingSpecs(repo, b)
	if errors.Is(err, forge.ErrUnreachable) {
		fmt.Fprintln(os.Stderr, err)
		return q, exitExternal, false
	}
	if err != nil {
		return q, fail(err), false
	}
	if len(ws) == 0 {
		return q, final(runDir, Review{Subject: "spec", Status: verdict.Pass, Summary: "no refined issue waits on a spec review", Findings: unread}), false
	}
	q.said = unread
	var stoppedAt []string
	for _, w := range ws {
		n := round(w.prior)
		where := fmt.Sprintf("#%d", w.issue.ID)
		switch {
		case n > s.SpecRounds:
			// The rounds spent: a person decides, the reviewer stops (#128).
			rec := *w.prior
			rec.Stopped = true
			stoppedAt = append(stoppedAt, where)
			q.stopped = append(q.stopped, fmt.Sprintf("%s: %d important %s still open after %d rounds: put to a person, not read again", where, rec.Open, wording.Plural(rec.Open, "finding", "findings"), rec.Round))
			q.said = append(q.said, verdict.Finding{Rule: "spec-rounds-spent", Where: where, Level: "warn",
				Message: fmt.Sprintf("its spec answered %d times, %d important %s still open: a question for a person, on the issue; ready stays held until they decide", rec.Round, rec.Open, wording.Plural(rec.Open, "finding", "findings"))})
			if s.ForgeWrites {
				// The question first: the apply stops at a failure, so no stop is recorded unasked.
				q.stops = append(q.stops, intent.Intention{Kind: "comment", Value: map[string]any{"issue": w.issue.ID, "body": askComment(f, b, repo, w, rec)}},
					intent.Intention{Kind: "comment", Value: map[string]any{"issue": w.issue.ID, "sticky": record.SpecKey, "body": stopComment(w, rec, s.SpecRounds)}})
			}
		case len(q.read) < s.SpecsPerRun:
			q.read = append(q.read, Spec{Path: where, Title: strings.TrimSpace(w.issue.Title), Text: w.issue.Body, Issue: w.issue.ID,
				Digest: record.BodyDigest(w.issue.Body), Round: n, Prior: w.prior, Mine: w.mine, Before: w.before})
		default:
			q.rest = append(q.rest, where)
		}
	}
	if n := len(q.rest); n > 0 {
		// Left as they are: the next run takes the queue again in the
		// backlog's order, so these come first unless one is put before.
		q.said = append(q.said, verdict.Finding{Rule: "spec-waits", Level: "warn",
			Message: fmt.Sprintf("%d more %s on a review, read first at the next run (specs-per-run %d): %s", n, wording.Plural(n, "spec waits", "specs wait"), s.SpecsPerRun, strings.Join(q.rest, ", "))})
	}
	if len(q.read) > 0 {
		return q, 0, true
	}
	// Only questions to a person: no agent asked.
	if len(q.stops) > 0 {
		if err := intent.Write(filepath.Join(runDir, "in", "fallback.yaml"), q.stops); err != nil {
			return q, fail(err), false
		}
	}
	v := Review{Subject: "spec", Spec: strings.Join(stoppedAt, ", "), Status: verdict.Pass, Summary: strings.Join(q.stopped, "; "), Findings: q.said}
	if err := writeJSON(filepath.Join(runDir, "in", "review.json"), v); err != nil {
		return q, fail(err), false
	}
	return q, 0, false
}

// settleSpecs settles each spec a run read on the forge apart, as if alone:
// its verdict, its comment and its record (#433). A spec none of whose
// lenses got an answer, the agent gone or the run's tokens spent before
// it, is not read: nothing written on it, its record as it was, said, and
// read first at the next run. The run's verdict holds every spec's
// findings, each where it lies.
func settleSpecs(runDir, repo string, s Settings, run state) int {
	fallback := slices.Clone(run.Stops)
	v := Review{Subject: "spec", Findings: slices.Clone(run.Advisories), Complete: true}
	var vs []Review
	var paths, notRead []string
	for _, sub := range run.Specs {
		var c candidates
		if err := jsonfile.Read(filepath.Join(runDir, "in", candidatesFile(sub)), &c); err != nil {
			return fail(err)
		}
		if why := noAnswer(runDir, sub); why != "" {
			v.Complete = false
			notRead = append(notRead, sub.Spec.Path)
			v.Findings = append(v.Findings, verdict.Finding{Rule: "spec-not-read", Where: sub.Spec.Path, Level: "warn",
				Message: "not read: " + why + "; nothing written on it, read first at the next run"})
			continue
		}
		sv, fb, err := settled(runDir, repo, s, sub, c)
		if err != nil {
			return fail(err)
		}
		vs, paths, fallback = append(vs, sv), append(paths, sv.Spec), append(fallback, fb...)
		for _, f := range sv.Findings {
			if f.Where == "" {
				f.Where = sv.Spec // a lens failed, a finding dropped: on this spec
			}
			v.Findings = append(v.Findings, f)
		}
		v.Change, v.Questions = append(v.Change, sv.Change...), append(v.Questions, sv.Questions...)
		v.Calls = append(v.Calls, sv.Calls...)
		for _, l := range sv.Lenses {
			if !slices.Contains(v.Lenses, l) {
				v.Lenses = append(v.Lenses, l)
			}
		}
		v.Complete = v.Complete && sv.Complete
	}
	v.Spec = strings.Join(paths, ", ")
	v.Status = status(v.Findings)
	v.Summary = specsSummary(run, vs, notRead, v, s)
	if err := intent.Write(filepath.Join(runDir, "in", "fallback.yaml"), fallback); err != nil {
		return fail(err)
	}
	if err := writeJSON(filepath.Join(runDir, "in", "review.json"), v); err != nil {
		return fail(err)
	}
	return 0
}

// waitingQuestions says, of a run the agent could not be reached for, that
// its questions to a person wait: an outside failure applies nothing of
// the run, though they need no agent. Their record asks them again at the
// next run.
func waitingQuestions(v *Review) {
	var at []string
	for i, f := range v.Findings {
		if f.Rule == "spec-rounds-spent" {
			at = append(at, f.Where)
			v.Findings[i].Message = "its question to a person waits for the next run: the agent could not be reached, and nothing of this run is written; ready stays held"
		}
	}
	if len(at) > 0 {
		v.Summary += fmt.Sprintf("; the %s to a person %s for the next run (%s)", wording.Plural(len(at), "question", "questions"), wording.Plural(len(at), "waits", "wait"), strings.Join(at, ", "))
	}
}

// noAnswer says why none of a spec's lenses got an answer for want of the
// agent: it could not be reached, or the run spent its tokens before them;
// "" when one answered, or failed otherwise (its answer did not read).
func noAnswer(runDir string, st state) string {
	why := ""
	for _, l := range st.Lenses {
		data, err := os.ReadFile(filepath.Join(lensDir(runDir, st, l), "unanswered"))
		if err != nil {
			return ""
		}
		kind, said, _ := strings.Cut(strings.TrimSpace(string(data)), ": ")
		if kind != "spent" && kind != "unavailable" {
			return ""
		}
		why = strings.TrimPrefix(said, "not asked: ")
	}
	return why
}

// specsSummary is what a run reading specs on the forge says: one spec
// read, as when it is alone; several, each in a few words, then the lenses
// and the tokens of them all; then the specs not read, those put to a
// person, those left for the next run.
func specsSummary(run state, vs []Review, notRead []string, v Review, s Settings) string {
	var b strings.Builder
	switch {
	case len(run.Specs) == 1 && len(vs) == 1:
		b.WriteString(vs[0].Summary)
	case len(vs) == 0:
		b.WriteString("no spec read")
	default:
		var each []string
		for _, sv := range vs {
			line := "no finding"
			if n := len(sv.Change); n > 0 {
				line = fmt.Sprintf("%d %s", n, wording.Plural(n, "finding", "findings"))
			}
			if n := len(sv.Questions); n > 0 {
				line += fmt.Sprintf(", %d %s for a person", n, wording.Plural(n, "question", "questions"))
			}
			if !sv.Complete {
				line += ", not read whole"
			}
			each = append(each, sv.Spec+": "+line)
		}
		fmt.Fprintf(&b, "%d %s read (%s); lenses: %s%s", len(vs), wording.Plural(len(vs), "spec", "specs"), strings.Join(each, "; "), strings.Join(v.Lenses, ", "), tokensLine(v.Calls, s.AIMaxTokens))
	}
	if n := len(notRead); n > 0 {
		fmt.Fprintf(&b, "; %d not read, the agent asking nothing more: %s", n, strings.Join(notRead, ", "))
	}
	return b.String() + afterSpecs(run)
}

// afterSpecs is what a summary says after the specs read: those put to a
// person, those left for the next run.
func afterSpecs(run state) string {
	var b strings.Builder
	for _, l := range run.Stopped {
		b.WriteString("; " + l)
	}
	if n := len(run.Waits); n > 0 {
		fmt.Fprintf(&b, "; %d more %s for the next run", n, wording.Plural(n, "waits", "wait"))
	}
	return b.String()
}

// specRecord is what the comment on the issue records of this review: the
// body read, its round, the important findings open and the sections they
// lie in. A review not whole leaves the record as it was, its body unread:
// the spec is read again at the next run, the rounds counted as before.
func specRecord(st state, v Review) record.SpecReview {
	sp := st.Spec
	r := record.SpecReview{Body: sp.Digest, Round: sp.Round}
	for _, g := range v.Change {
		ms := members(g)
		if !slices.ContainsFunc(ms, func(f Finding) bool { return f.Severity == "important" }) {
			continue
		}
		r.Open++
		_, at, _ := strings.Cut(g.Where, ":")
		line, _ := strconv.Atoi(at)
		if name := record.SectionAt(sp.Text, line); name != "" && !slices.Contains(r.In, name) {
			r.In = append(r.In, name)
		}
	}
	if !v.Complete {
		r = record.SpecReview{}
		if sp.Prior != nil {
			r = *sp.Prior
		}
		r.Body = ""
	}
	r.Over = ""
	return r
}

// overRecord is the record r of a review not whole for a lens not asked,
// its prompt over the reviewer's context budget (#2296): that body marked,
// so neither the line nor the reviewer asks again on it in vain.
func overRecord(r record.SpecReview, st state, over bool) record.SpecReview {
	if over && r.Body == "" && st.Spec != nil {
		r.Over = st.Spec.Digest
	}
	return r
}

// specComment is the one comment the issue gets, edited at each review:
// what holds it from ready and who answers each section a finding lies in,
// the findings, the questions, the record. mine are the sections the
// product owner may rewrite; the others are a person's (#847).
func specComment(v Review, r record.SpecReview, rounds int, mine []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**workline reviewer**, its spec — %s.\n\n", v.Summary)
	switch {
	case r.Body == "" && r.Over != "":
		b.WriteString("**Spec review not asked, over budget**: the reviewer's prompt for this spec is over its context budget, so its spec review could not be asked; it is not asked again on the same text, and ready waits. " +
			"What unblocks it: a smaller issue (fewer or shorter files in its " + worktext.Name(worktext.Scope) + "), a split into several issues, or a larger budget for the reviewer (its model's context); " +
			"then edit the issue, or delete this comment, and the reviewer reads it again. A person may also accept it as it reads with `" + record.LabelAccepted + "`.\n\n")
	case r.Body == "":
		b.WriteString("Not read whole: the reviewer reads it again at the next run; ready waits.\n\n")
	case r.Open > 0 && r.Testers():
		// In the tester's Verification alone (ADR-0066): nothing held.
		fmt.Fprintf(&b, "**Holds nothing**: %d important %s open, round %d of %d. %s\n\n",
			r.Open, wording.Plural(r.Open, "finding", "findings"), r.Round, rounds, whoAnswers(r.In, mine))
	case r.Open > 0:
		fmt.Fprintf(&b, "**Holds it from ready**: %d important %s open, round %d of %d. %s\n\n",
			r.Open, wording.Plural(r.Open, "finding", "findings"), r.Round, rounds, whoAnswers(r.In, mine))
	default:
		b.WriteString("No important finding open: the product owner may move it to ready.\n\n")
	}
	// The issues passed over for a record that does not read are the run's
	// to say, never this issue's.
	v.Findings = slices.DeleteFunc(slices.Clone(v.Findings), func(f verdict.Finding) bool { return f.Rule == record.SpecRecordUnread })
	b.WriteString(findingsTable(v, "No finding on the spec.", nil))
	if len(v.Questions) > 0 {
		b.WriteString("**Questions for a person**\n\nNot defects, not judged: choices the spec leaves to a person; a reply here is enough, they hold nothing.\n\n")
		for _, q := range v.Questions {
			fmt.Fprintf(&b, "- `%s` (%s): %s On: “%s”\n", q.Where, q.Lens, wording.OneLineCut(q.Decision, 300), wording.OneLineCut(q.Cause.Quote, 200))
		}
		b.WriteString("\n")
	}
	b.WriteString("The reviewer never edits the issue nor moves it: the product owner answers, a person decides.\n\n")
	b.WriteString(r.String())
	return b.String()
}

// whoAnswers says who acts on the findings open, section by section: the
// product owner rewrites at its next refine what is its own, the Scope
// always; a Need or a Validation a person wrote is theirs, the product
// owner asks them and never rewrites it (ADR-0060); the Verification is
// the tester's, answered as it writes the tests (ADR-0066).
func whoAnswers(in, mine []string) string {
	var own, theirs, testers []string
	for _, n := range in {
		named := n
		if n == record.SpecTop {
			named = "its text on top"
		}
		switch {
		case n == record.SpecTop && slices.Contains(mine, n):
			own = append(own, named)
		case n == record.SpecTop:
			theirs = append(theirs, named)
		case worktext.Testers(worktext.MeaningOf(n)):
			testers = append(testers, n)
		case worktext.MeaningOf(n) != "" && slices.ContainsFunc(mine, func(m string) bool { return worktext.MeaningOf(m) == worktext.MeaningOf(n) }):
			own = append(own, n)
		default:
			theirs = append(theirs, n)
		}
	}
	var b strings.Builder
	if len(in) == 0 {
		b.WriteString("The product owner answers at its next refine. ")
	}
	for _, names := range [][]string{own, theirs} {
		// A sentence opens on them: the engine's words capitalized, a
		// heading kept as the person wrote it.
		if len(names) > 0 && names[0] == "its text on top" {
			names[0] = "Its text on top"
		}
	}
	if len(own) > 0 {
		fmt.Fprintf(&b, "%s, the product owner's: it rewrites %s at its next refine. ", strings.Join(own, ", "), wording.Plural(len(own), "it", "them"))
	}
	if len(theirs) > 0 {
		fmt.Fprintf(&b, "%s, a person's: the product owner never rewrites %s and asks its reporter; a person answers, editing %s, or accepts the issue as it reads with `%s`. ",
			strings.Join(theirs, ", "), wording.Plural(len(theirs), "it", "them"), wording.Plural(len(theirs), "it", "them"), record.LabelAccepted)
	}
	if len(testers) > 0 {
		fmt.Fprintf(&b, "%s, the tester's: it answers %s as it writes the tests, before ready, and holds nothing back. ", strings.Join(testers, ", "), wording.Plural(len(testers), "it", "them"))
	}
	if len(own)+len(theirs) == 0 && len(testers) > 0 {
		return strings.TrimSpace(b.String())
	}
	b.WriteString("The reviewer then reads the spec again.")
	if len(theirs) == 0 {
		fmt.Fprintf(&b, " A person may accept the issue as it reads with `%s`.", record.LabelAccepted)
	}
	return b.String()
}

// stopComment is the comment once the rounds are spent: a question to a
// person, the last review's findings kept under it.
func stopComment(w waiting, r record.SpecReview, rounds int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**workline reviewer**, its spec — %d important %s still open after %d rounds between the product owner and the reviewer.\n\n",
		r.Open, wording.Plural(r.Open, "finding", "findings"), r.Round)
	fmt.Fprintf(&b, "**Question for a person**: is the spec good enough to build? Accept it as it reads with `%s`; or settle the findings below yourself, editing the spec, then set `%s`; or delete this comment to give the product owner and the reviewer %d rounds more. Until then the reviewer does not read it again, and it is not moved to ready.\n\n",
		record.LabelAccepted, record.LabelReady, rounds)
	if prev := lastFindings(w.before); prev != "" {
		fmt.Fprintf(&b, "The last review (round %d):\n\n%s\n\n", r.Round, prev)
	}
	b.WriteString(r.String())
	return b.String()
}

// askComment is a stopped spec's question in a new comment, one a forge mails, unlike an edit (#2352).
// It names whom forge.Whom gives (#2477): the issue's author when a person,
// else the first owner CODEOWNERS of repo names for `.workline/`, else
// "A person"; never a bot.
func askComment(f forge.Forge, b forge.Backlog, repo string, w waiting, r record.SpecReview) string {
	notes, _ := b.Notes(forge.Target{Kind: "issue", ID: w.issue.ID})
	link := "the reviewer's comment above"
	if i := slices.IndexFunc(notes, func(n forge.Note) bool { return strings.Contains(n.Body, record.SpecMarker) }); i >= 0 && forge.CommentLink(f, w.issue.ID, notes[i].ID) != "" {
		link = "[the reviewer's comment](" + forge.CommentLink(f, w.issue.ID, notes[i].ID) + ")"
	}
	who := "A person"
	if login := forge.Whom(f, repo, w.issue.ID); login != "" {
		who = "@" + login
	}
	return fmt.Sprintf("%s, **Question for a person**: is the spec good enough to build? %d important %s still open after %d rounds, in %s. Accept it as it reads with `%s`; or settle the findings yourself, editing the spec, then set `%s`.",
		who, r.Open, wording.Plural(r.Open, "finding", "findings"), r.Round, link, record.LabelAccepted, record.LabelReady)
}

// lastFindings is a review comment's findings and questions, its lead, its
// closing line and its record left out.
func lastFindings(comment string) string {
	var kept []string
	for _, l := range strings.Split(comment, "\n") {
		switch {
		case strings.HasPrefix(l, "**workline reviewer**"), strings.HasPrefix(l, "**Holds it from ready**"), strings.HasPrefix(l, "**Holds nothing**"),
			strings.HasPrefix(l, "No important finding open"), strings.HasPrefix(l, "Not read whole"),
			strings.HasPrefix(l, "The reviewer never"), strings.Contains(l, "<!-- workline:"):
			continue
		}
		kept = append(kept, l)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}
