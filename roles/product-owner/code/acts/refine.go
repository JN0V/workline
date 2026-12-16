package acts

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// checkRefining checks a refine, a ready or an ask against the issue as it
// is: what refining would add, whether it is ready, whether its reporter
// was asked already.
func (p *Plan) checkRefining(f forge.Backlog, repo, role string, c *record.Proposal) (rule, why string) {
	is, ok := p.issues[c.Issue]
	switch {
	case c.Do != "refine" && c.Do != "ready" && c.Do != "ask":
		return "", ""
	case !ok:
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	}
	switch c.Do {
	case "refine":
		if c.Scope != "" || len(c.Sources) > 0 {
			// A Scope names the files or folders it touches: given as
			// sources, or else read from its text. One that names none the
			// commit holds is left out, the rest of the refine written —
			// never all of it dropped for its Scope.
			// The files the developer asked its Scope widened with, for a
			// blocked issue (#921): one its pull request adds is not in the
			// default branch yet, and is kept all the same (#1061).
			asked, err := p.scopeAskOf(f, is)
			if err != nil {
				return "no-state", err.Error()
			}
			// The new test files the developer kept beside the Scope
			// (ADR-0063, §9): folded into it, on its branch only yet.
			kept, err := p.scopeKeptOf(f, is, c)
			if err != nil {
				return "no-state", err.Error()
			}
			onBranch := append(slices.Clone(asked), kept...)
			if len(c.Sources) == 0 {
				c.Sources = PathsIn(repo, c.Scope)
				for _, m := range record.PathLike.FindAllString(c.Scope, -1) {
					// A path the Scope names whole, never a part of one.
					if a := record.RepoPath(m); slices.Contains(onBranch, a) && !slices.Contains(c.Sources, a) {
						c.Sources = append(c.Sources, a)
					}
				}
			}
			for _, k := range kept {
				if !slices.Contains(c.Sources, k) {
					c.Sources = append(c.Sources, k)
				}
			}
			var bad []string // each path the Scope names that the repository lacks
			for _, s := range c.Sources {
				if path, _, _ := strings.Cut(s, "#"); !InCommit(repo, path) && !slices.Contains(onBranch, path) && !slices.Contains(bad, path) {
					bad = append(bad, path)
				}
			}
			// Each path the Scope writes, the developer's bounds (ADR-0065,
			// change 2): a file or folder the commit holds, a glob matching
			// one, or a new file on a line `New:`.
			// A path the repository ignores is one a build writes, a value
			// in the Scope, never a file to change (#1411).
			unfound := worktext.Unfound(c.Scope, append(Tracked(repo), onBranch...))
			ignored := Ignored(repo, unfound)
			for _, u := range unfound {
				if !slices.Contains(ignored, u) && !slices.Contains(bad, u) {
					bad = append(bad, u)
				}
			}
			if len(bad) > 0 {
				// Only the lines naming a path the repository lacks are
				// left out; the others are written (#1355).
				var keep []string
				for _, l := range strings.Split(c.Scope, "\n") {
					if !slices.ContainsFunc(bad, func(b string) bool { return namesPath(l, b) }) {
						keep = append(keep, l)
					}
				}
				rest := strings.TrimSpace(strings.Join(keep, "\n"))
				c.Sources = slices.DeleteFunc(c.Sources, func(s string) bool {
					path, _, _ := strings.Cut(s, "#")
					return slices.Contains(bad, path)
				})
				// A widening asked for (#1061) is kept only with every file
				// asked: the Scope that did not widen is dropped whole.
				widened := !slices.ContainsFunc(asked, func(a string) bool { return !strings.Contains(rest, a) })
				// A bad path the lines kept still name (glued to a name
				// character, or normalised) leaves the Scope whole to drop.
				stillNamed := slices.ContainsFunc(bad, func(b string) bool { return namesPath(rest, b) || strings.Contains(rest, b) })
				if rest != "" && widened && !stillNamed && (len(c.Sources) > 0 || worktext.MarksNew(rest)) {
					c.Scope = rest
					c.ScopeDropped = bad
					for _, b := range bad {
						p.Findings = append(p.Findings, verdict.Finding{Rule: "scope-line-dropped", Level: "info", Where: c.Where(),
							Message: fmt.Sprintf("its %s line naming `%s` was left out: not in the repository; the other lines are written", worktext.Name(worktext.Scope), b)})
					}
					bad = nil
				}
			}
			switch {
			case len(c.Sources) == 0 && len(bad) == 0 && !worktext.MarksNew(c.Scope):
				p.Findings = append(p.Findings, verdict.Finding{Rule: "scope-without-files", Level: "info", Where: c.Where(),
					Message: fmt.Sprintf("could not tell which files #%d is about, so its %[2]s was left out: add a %[2]s naming them, or leave it", c.Issue, worktext.Name(worktext.Scope))})
			case len(bad) > 0:
				p.Findings = append(p.Findings, verdict.Finding{Rule: "scope-without-files", Level: "info", Where: c.Where(),
					Message: fmt.Sprintf("its %[1]s named %[2]s, which the repository does not hold, so it was left out: name a path it holds, a glob matching one, or a new file on a line `New:`", worktext.Name(worktext.Scope), strings.Join(bad, ", "))})
			}
			if len(c.Sources) == 0 && !worktext.MarksNew(c.Scope) || len(bad) > 0 {
				c.Scope, c.Sources = "", nil
				if p.scopeLost == nil {
					p.scopeLost = map[int]bool{}
				}
				p.scopeLost[c.Issue] = true
				if len(asked) > 0 {
					// Its widening dropped: an unblock beside it would send
					// it back on a Scope that did not change (#1061).
					if p.widenDropped == nil {
						p.widenDropped = map[int][]string{}
					}
					p.widenDropped[c.Issue] = asked
				}
			} else {
				delete(p.widenDropped, c.Issue) // a later widening kept: the unblock stands
			}
			if st := p.ledger.States[c.Issue]; len(c.Sources) > maxSources && (st == nil || len(st.Sources) == 0) {
				// Kept as its sources, its state naming none: said where the
				// person reads the refine, the files left out never read
				// again for it, by this role nor the next.
				p.Findings = append(p.Findings, verdict.Finding{Rule: "sources-cut", Level: "warn", Where: c.Where(),
					Message: fmt.Sprintf("its %s names %d files; the first %d are kept as the code its runs read: %s; left out: %s",
						worktext.Name(worktext.Scope), len(c.Sources), maxSources, strings.Join(c.Sources[:maxSources], ", "), strings.Join(c.Sources[maxSources:], ", "))})
				c.SourcesLeft = slices.Clone(c.Sources[maxSources:])
			}
			c.Sources = c.Sources[:min(len(c.Sources), maxSources)]
		}
		unread := p.scopeUnread(repo, *c)
		if unread != "" {
			// A Scope from code not read is a guess, wide enough to hold
			// the issue behind an unrelated claim (#970): its paths kept
			// as the code to read, the rest of the refine written.
			c.Scope = ""
		}
		if err := p.readable(f, repo, c); err != nil {
			return "no-state", err.Error()
		}
		// An outsider's issue is theirs (ADR-0021): the refined text is
		// proposed to its reporter in a comment until they, or a person of
		// the project, agree. A role's finding is the line's own draft; a
		// bot's issue the project's, never addressed to the bot (#429).
		c.ToReporter = c.Agreed == "" && Outsider(is) && !record.Accepted(is)
		// Answering the reviewer's findings on its spec (#128): the role
		// rewrites the sections they lie in it may rewrite (Revisable).
		c.Revise, c.Refused = nil, nil
		if f != nil {
			comments, err := f.Comments(forge.Target{Kind: "issue", ID: c.Issue})
			if err != nil {
				return "no-state", err.Error()
			}
			st, _, _ := record.ReadState(comments, role)
			// A section the role wrote and a person deleted is their "no"
			// for it: never written again (ADR-0038).
			c.Refused = record.DeletedSections(st, is.Body)
			if p.config.SpecReview && !c.ToReporter {
				c.Revise = record.Revisable(is, st, record.SpecOpen(is, comments))
			}
			for _, m := range []worktext.Meaning{worktext.Need, worktext.Validation} {
				// A section its writer marked `Draft:` (#1019): the role's
				// to rewrite, unless a person accepted it.
				if h := worktext.ByMeaning(is.Body)[m].Heading; record.MarkedDraft(is.Body, m) && !record.Accepted(is) && !c.ToReporter && !slices.Contains(c.Revise, h) {
					c.Revise = append(c.Revise, h)
				}
			}
			if s := worktext.ByMeaning(is.Body)[worktext.Scope]; worktext.Guessed(s.Text) && !c.ToReporter && !slices.Contains(c.Revise, s.Heading) {
				// A Scope its writer marked a guess (#970), the role's at
				// every level (ADR-0060): rewritten once its code is read
				// (#1126), never held back as drafted already.
				c.Revise = append(c.Revise, s.Heading)
			}
			if unread, own := record.ScenariosUnread(is, st); unread && own && p.config.Tester && !c.ToReporter {
				// Its own Validation, no test could name a scenario of:
				// rewritten in the form the tester reads (#855).
				if v := worktext.ByMeaning(is.Body)[worktext.Validation].Heading; !slices.Contains(c.Revise, v) {
					c.Revise = append(c.Revise, v)
				}
			}
			if record.NoTestStands(is, comments, role) && !c.ToReporter {
				// The tester found no test possible on this text (#1053):
				// the sections a test is written from, those the role may
				// rewrite, rewritten so one can be — never held back as
				// drafted already. A person's Validation is asked of them.
				for _, m := range []worktext.Meaning{worktext.Verification, worktext.Validation, worktext.Scope} {
					if h := worktext.ByMeaning(is.Body)[m].Heading; h != "" && record.Rewritable(is, st, m) && !slices.Contains(c.Revise, h) {
						c.Revise = append(c.Revise, h)
					}
				}
			}
			if p.Answers[c.Issue] != nil && !c.ToReporter {
				// A person's comment on its proposal: the role rewrites
				// its own sections, never a person's (ADR-0038).
				for _, name := range Own(is, st) {
					if !slices.Contains(c.Revise, name) {
						c.Revise = append(c.Revise, name)
					}
				}
			}
			if p.ledger != nil && len(record.Unheard(st, p.ledger.Notes[c.Issue], is)) > 0 && !c.ToReporter {
				// A person's comment it reads now, an answer to the
				// reviewer's question among them (#1331): what it settles
				// goes into the Scope, the role's at every level
				// (ADR-0060): the tester and the developer build from the
				// body, never from its comments.
				if s := worktext.ByMeaning(is.Body)[worktext.Scope].Heading; s != "" && !slices.Contains(c.Revise, s) {
					c.Revise = append(c.Revise, s)
				}
			}
			if (slices.Contains(is.Labels, record.LabelBlocked) || slices.Contains(is.Labels, record.LabelToRefine)) && len(record.ScopeAsked(comments)) > 0 && !c.ToReporter {
				// The developer blocked it, or sent it back to refine, to
				// ask for files outside its Scope (#921, ADR-0063 §9): the
				// Scope, the role's at every level (ADR-0060), rewritten
				// to widen it.
				if s := worktext.ByMeaning(is.Body)[worktext.Scope].Heading; s != "" && !slices.Contains(c.Revise, s) {
					c.Revise = append(c.Revise, s)
				}
			}
			if p.sizeAsked(c.Issue) && !c.ToReporter {
				// Asked on its size (ADR-0064, step 3): the Scope, the
				// role's at every level, rewritten to narrow it (#1193).
				if s := worktext.ByMeaning(is.Body)[worktext.Scope].Heading; s != "" && !slices.Contains(c.Revise, s) {
					c.Revise = append(c.Revise, s)
				}
			}
			p.plain(is, st, c)
			p.repeats(is, st, c)
		}
		if c.ToReporter {
			c.Correct = nil // the whole refine is proposed to them already
		} else {
			c.Correct = corrections(is.Body, *c)
		}
		if c.Ticked != "" {
			// A person's yes to the correction proposed: written over the
			// section, as they agreed.
			for _, h := range c.Correct {
				if !slices.Contains(c.Revise, h) {
					c.Revise = append(c.Revise, h)
				}
			}
		}
		_, added, kept := Refine(is.Body, *c, role)
		c.Added = added
		kept = slices.DeleteFunc(kept, func(h string) bool { return slices.Contains(c.Correct, h) })
		if len(added) == 0 && len(c.Correct) == 0 && unread != "" {
			// Its Scope alone, left out: nothing keeps its paths. The
			// agent names them with a sources, no line quoted.
			return "scope-unread", fmt.Sprintf("nothing written: no code of #%d was given in this run, so its %s would be a guess. Name the code it is about with `sources`: its %[2]s is written from that code at the next run", c.Issue, worktext.Name(worktext.Scope))
		}
		if unread != "" {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "scope-unread", Level: "info", Where: c.Where(), Message: unread})
		}
		if len(added) == 0 && len(c.Correct) == 0 {
			if len(c.Repeated) > 0 {
				return "nothing-to-refine", "nothing written: the " + strings.Join(c.Repeated, ", ") + " it drafted repeats the text above it, left out"
			}
			return "nothing-to-refine", "nothing written: the sections it drafted are in the issue already, never rewritten"
		}
		if len(kept) > 0 {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "section-kept", Where: c.Where(),
				Message: "already in the body, left as it is: " + strings.Join(kept, ", ")})
		}
	case "ready":
		c.Assumed, c.Written, c.Retested = nil, "", ""
		if slices.Contains(is.Labels, record.StateLabel("doing")) {
			// The line is building it: one state label, never a second.
			return "developing", fmt.Sprintf("not moved to ready: #%d is developing", c.Issue)
		}
		// A person's yes, or their body written since the role read it,
		// answers it; never the role's own refine of this run.
		st, answered := p.ledger.States[c.Issue], record.Accepted(is)
		answered = answered || st != nil && st.Body != "" && st.Body != record.BodyDigest(is.Body) && !p.refining[c.Issue]
		_, open := record.Unanswered(p.ledger.Notes[c.Issue], role, is)
		if open && !answered && p.askedNow[c.Issue] == 0 && p.config.Wait.For(is).Never {
			// Its own question, answered as the role reads it: the ready
			// quotes the answer, found again in a person's comment since
			// the ask, or on a line of the body a person wrote or changed
			// since (answerQuoted). Silence is never a yes (#2218).
			answered = p.answerQuoted(is, st, c.Quote)
		}
		if (open && !answered || p.askedNow[c.Issue] > 0) && p.config.Wait.For(is).Never {
			return "not-ready", fmt.Sprintf("not moved to ready: #%d's question waits for a person's answer; a ready that quotes it, `quote: {issue, text}`, is taken once those words are in a person's comment since the ask, or on a line of the body a person wrote or changed since", c.Issue)
		}
		if l := p.config.Untestable; l != "" && slices.Contains(is.Labels, l) {
			return "not-ready", fmt.Sprintf("not moved to ready: #%d carries %s, the label of an issue the line cannot test; a person removes it to let it go on", c.Issue, l)
		}
		if missing := record.NotReady(is, p.ledger.States[c.Issue], record.Accepted(is)); len(missing) > 0 {
			// Drafts no person accepted, past the level's delay: taken as
			// assumptions, the issue goes on (ADR-0060).
			names, written, later := p.assumable(f, is, p.ledger.States[c.Issue])
			if len(names) == 0 {
				return "not-ready", "not moved to ready: " + strings.Join(missing, "; ") + later
			}
			c.Assumed, c.Written = names, written
		}
		if rule, why := p.answerUnwritten(is, c); rule != "" {
			return rule, why
		}
		if c.Proof != nil && !c.Retest {
			return p.checkProof(f, c)
		}
		if rule, why := p.checkNoTest(f, role, is, c); rule != "" {
			return rule, why
		}
		if c.TooBig {
			if why := p.splitAfterTests(is, *c); why != "" {
				c.TooBig = false // readied all the same, no split asked after its tests
				p.Findings = append(p.Findings, verdict.Finding{Rule: "too-big-ready-dropped", Level: "info", Where: c.Where(),
					Message: "`too-big` left out of its `ready`: " + why})
			}
		}
	case "ask":
		if strings.TrimSpace(c.Questions) == "" {
			return "ask-empty", "nothing asked: the question was empty"
		}
	}
	return "", ""
}

// DraftLine opens a drafted section: the marker alone, which a reader does
// not see. The role's one comment says the section is a draft and how to
// make it yours: workline:accepted, or an edit (ADR-0038). An issue an
// earlier engine drafted holds a visible line too; read the same.
func DraftLine(role string) string { return record.DraftMarker }

// Refine is an issue's body with the sections it lacks written: one there
// but empty (an issue form's "_No response_") filled in place, one missing
// added where the Layout puts it among those there, after the text, which
// stays as it is — a thematic break between the person's part and the
// builder's; added and kept name the sections written and those already
// there, left alone. A role's text on top (c.Lift, checked before) leaves
// the top as the Need draft is written: Description among added; what it
// folded there — a cause, its fix — goes to the end of the last builder's
// section written, kept on top when none is (#841).
func Refine(body string, c record.Proposal, role string) (string, []string, []string) {
	have := worktext.ByMeaning(body)
	body, footer := worktext.Footer(body) // a section added goes above the body's footer
	body = strings.TrimRight(body, " \r\n")
	type write struct {
		m           worktext.Meaning
		name, text  string
		ok, revised bool
	}
	var writes []write
	var kept []string
	for _, m := range record.Layout() {
		text := record.Inert(strings.TrimSpace(c.Text(m))) // no quick action run on GitLab when the body is written
		if text == "" || worktext.Has(c.Refused, m) || worktext.Testers(m) && role != TesterRole {
			// The Verification is the tester's to write (ADR-0066): one
			// another role gives is left out.
			continue
		}
		if record.DraftedMeaning(m) {
			text = DraftLine(role) + "\n\n" + text
		}
		// A section there is written under its heading in the body; one
		// missing, under the heading the table writes.
		old, ok := have[m]
		name := worktext.Name(m)
		if ok {
			name = old.Heading
		}
		// The Scope is the role's at every level, even one a person wrote
		// (docs/adr/0060-the-person-is-on-the-loop.md, §2): written to
		// answer the reviewer, or to add to it what the issue settles,
		// each line a person wrote kept word for word (#2512).
		revise := worktext.Has(c.Revise, m) || m == worktext.Scope && keepsLines(old.Text, text)
		revised := ok && strings.TrimSpace(old.Text) != "" && revise && record.Squeeze(StripDrafts(old.Text)) != record.Squeeze(StripDrafts(text))
		if ok && strings.TrimSpace(old.Text) != "" && !revised {
			kept = append(kept, name)
			continue
		}
		writes = append(writes, write{m, name, text, ok, revised})
	}
	below := -1 // the last builder's section written: what the top folded goes there
	for i, w := range writes {
		if record.Builder(w.m) {
			below = i
		}
	}
	var added []string
	for i, w := range writes {
		if w.m == worktext.Need && c.Lift && record.DescriptionOf(body) != "" {
			// Its text on top, a role's, is this draft now: said once.
			if folded := Folded(body); folded != "" && below >= 0 {
				writes[below].text += "\n\n" + folded
			}
			body = withoutTop(body, below < 0)
			added = append(added, record.DescriptionName)
		}
		switch {
		case w.revised:
			body = fill(body, w.name, writes[i].text) // the role's own, rewritten to answer the reviewer (#128)
		case w.ok:
			body = fill(body, w.name, writes[i].text)
		default:
			body = insert(body, w.m, writes[i].text)
		}
		added = append(added, w.name)
	}
	if len(added) == 0 {
		return worktext.WithFooter(body, footer), added, kept
	}
	if f := strings.TrimSpace(footer); worktext.Break(f) && slices.ContainsFunc(added, isBuilder) {
		footer = "" // a break alone after the person's part: the one put above the builder's
	}
	return worktext.WithFooter(withBreak(body), footer), added, kept
}

// WithVerification is a body with text as its Verification, the tester's:
// added where it is missing or empty, its own or the product owner's
// (TestersToWrite) rewritten; a person's is kept word for word, and
// changed is false.
func WithVerification(body, text string, po *record.State) (out string, changed bool) {
	if !record.TestersToWrite(body, po) {
		return body, false
	}
	old := worktext.ByMeaning(body)[worktext.Verification]
	c := record.Proposal{Verification: record.TesterMarker + "\n\n" + strings.TrimSpace(text)}
	if strings.TrimSpace(old.Text) != "" {
		c.Revise = []string{old.Heading}
	}
	out, added, _ := Refine(body, c, TesterRole)
	return out, len(added) > 0
}

// TesterRole is the role that writes an issue's Verification, from its
// acceptance tests, as a human tester writes the test plan (ADR-0066).
const TesterRole = "tester"

// keepsLines says whether text holds each line of old that is not blank,
// as a line of its own, word for word: what it changes is only added.
func keepsLines(old, text string) bool {
	have := map[string]bool{}
	for _, l := range strings.Split(StripDrafts(text), "\n") {
		have[record.Squeeze(l)] = true
	}
	for _, l := range strings.Split(StripDrafts(old), "\n") {
		if t := record.Squeeze(l); t != "" && !have[t] {
			return false
		}
	}
	return true
}

// isBuilder says whether a section, by its heading, is of the builder's part.
func isBuilder(name string) bool { return record.Builder(worktext.MeaningOf(name)) }

// insert adds a section where the layout puts it: after the nearest one
// before it in the body — above the break when it is the person's —, else
// before the nearest one after it, else after the body's text; at the
// level of the heading it goes by.
func insert(body string, m worktext.Meaning, text string) string {
	lines := strings.Split(body, "\n")
	at := map[worktext.Meaning]int{} // the line of each section of the layout, the last when written twice
	for i, l := range lines {
		if h, ok := worktext.Heading(l); ok && worktext.MeaningOf(h) != "" {
			at[worktext.MeaningOf(h)] = i
		}
	}
	name := worktext.Name(m)
	section := func(i int) string { // at the level of heading i; "## " beside a bold label
		if !strings.HasPrefix(lines[i], "#") {
			return "## " + name + "\n\n" + text
		}
		return lines[i][:strings.Index(lines[i], " ")+1] + name + "\n\n" + text
	}
	order := record.Layout()
	k := slices.Index(order, m)
	for _, before := range slices.Backward(order[:k]) {
		i, ok := at[before]
		if !ok {
			continue
		}
		next := i + 1
		for next < len(lines) {
			if _, ok := worktext.Heading(lines[next]); ok || strings.HasPrefix(lines[next], "# ") {
				break
			}
			next++
		}
		if b := breakAbove(lines, next); b >= 0 && !record.Builder(m) {
			next = b
		}
		return splice(lines, next, section(i))
	}
	for _, after := range order[k+1:] {
		i, ok := at[after]
		if !ok {
			continue
		}
		to := i
		if b := breakAbove(lines, i); b >= 0 && !record.Builder(m) {
			to = b
		}
		return splice(lines, to, section(i))
	}
	return body + "\n\n## " + name + "\n\n" + text
}

// breakAbove is the line of the thematic break just above line i, blank
// lines between, or -1.
func breakAbove(lines []string, i int) int {
	for j := i - 1; j >= 0; j-- {
		switch {
		case strings.TrimSpace(lines[j]) == "":
			continue
		case worktext.Break(lines[j]) && j > 0 && strings.TrimSpace(lines[j-1]) == "":
			return j
		}
		return -1
	}
	return -1
}

// splice puts a section at line i of a body, blank lines around it.
func splice(lines []string, i int, section string) string {
	head := strings.TrimRight(strings.Join(lines[:i], "\n"), " \r\n")
	tail := strings.TrimLeft(strings.Join(lines[i:], "\n"), " \r\n")
	if tail != "" {
		tail = "\n\n" + tail
	}
	return head + "\n\n" + section + tail
}

// withBreak puts a thematic break between the person's part of a body and
// the builder's, when each section of the one comes before each of the
// other and none is between them.
func withBreak(body string) string {
	lines := strings.Split(body, "\n")
	person, builders := -1, -1
	for i, l := range lines {
		h, ok := worktext.Heading(l)
		switch {
		case !ok || worktext.MeaningOf(h) == "":
		case isBuilder(h) && builders < 0:
			builders = i
		case !isBuilder(h) && builders >= 0:
			return body // the person's part and the builder's mixed: left as they are
		case !isBuilder(h):
			person = i
		}
	}
	if person < 0 || builders < 0 || breakAbove(lines, builders) > person {
		return body
	}
	return splice(lines, builders, "---")
}

// fill writes text under the heading of an empty section, in place.
func fill(body, name, text string) string {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if h, ok := worktext.Heading(l); !ok || h != name {
			continue
		}
		end := i + 1
		for end < len(lines) {
			if _, ok := worktext.Heading(lines[end]); ok || strings.HasPrefix(lines[end], "# ") {
				break
			}
			end++
		}
		tail := ""
		if end < len(lines) {
			tail = "\n\n" + strings.Join(lines[end:], "\n")
		}
		if !strings.HasPrefix(l, "#") {
			// A bold label, its old text maybe on its line: a heading now.
			lines[i] = "## " + name
		}
		return strings.Join(lines[:i+1], "\n") + "\n\n" + text + tail
	}
	return body
}

// StripDrafts takes the draft lines out of a body: the drafts are a
// person's once accepted.
func StripDrafts(body string) string {
	var out []string
	lines := strings.Split(body, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.Contains(lines[i], record.DraftMarker) {
			if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "" {
				i++ // and the blank line after it
			}
			continue
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

// refined says on the issue, in one line, what a refine did to its body:
// the sections added, those it rewrote, its description
// rewritten in plain words, and where the text before is — the forge's edit history, which no forge links to.
// A Verification or Scope a person wrote, rewritten, is in that history too
// (ADR-0060): never quoted here.
func refined(c record.Proposal) string {
	var added, changed []string
	var said []string
	for _, n := range c.Added {
		name := n
		if n == record.DescriptionName {
			said = append(said, fmt.Sprintf("Rewrote: the text on top as the %s, in plain words.", worktext.Name(worktext.Need)))
			continue
		}
		if record.Drafted(n) {
			name += " (draft)"
		}
		if worktext.Has(c.Revise, worktext.MeaningOf(n)) {
			changed = append(changed, name)
		} else {
			added = append(added, name)
		}
	}
	list := func(names []string) string {
		if len(names) == 0 {
			return "—"
		}
		return strings.Join(names, ", ")
	}
	if len(added) > 0 || len(changed) > 0 || len(said) == 0 {
		said = append([]string{fmt.Sprintf("Added: %s. Changed: %s.", list(added), list(changed))}, said...)
	}
	said = append(said, record.NotWritten(c)...)
	for _, d := range c.ScopeDropped {
		said = append(said, fmt.Sprintf("Dropped: the %s line naming `%s`, not in the repository.", worktext.Name(worktext.Scope), d))
	}
	if len(c.SourcesLeft) > 0 {
		said = append(said, fmt.Sprintf("Not read for it again: `%s`, past the first %d files its %s names, kept as the code its runs read.",
			strings.Join(c.SourcesLeft, "`, `"), maxSources, worktext.Name(worktext.Scope)))
	}
	if c.CloseDropped {
		said = append(said, "Not proposed: a close of it as done, "+closeBesideRefine+".")
	}
	return strings.Join(said, " ") + " See the issue's edit history."
}

// ScenariosUnreadTask tells the agent, on an issue whose Validation no
// test can name, how it answers: a `refine` rewriting the Validation
// when it is its own, which the spec reviewer reads; a proposal of its
// scenarios otherwise, left for the person's yes. Nothing holds a ready
// on it: a person's prose goes to its tests as written, the tester
// naming its scenarios.
func ScenariosUnreadTask(own bool) string {
	s := "I" + record.ScenariosNoneSilent[1:] + ": rewrite it so a test names each. The form: each scenario a bullet " + worktext.ScenarioForm + ". "
	if own {
		return s + "It is yours to rewrite: answer with a `refine` giving its whole new " + worktext.Name(worktext.Validation) + " in that form, its meaning unchanged.\n"
	}
	return s + "It is a person's, never written over: propose its scenarios — a `refine` giving its whole " + worktext.Name(worktext.Validation) +
		" in that form, from their words, with `correct: [validation]`. It is proposed for their yes, theirs kept until then.\n"
}

// A correction the role proposes on a section of the person's part:
// where the repository settles what a person wrote wrong, or a
// person's Validation names no scenario the tester reads, the role gives
// the corrected text in a `refine`, naming it in `correct`. It is never
// written over theirs (section-kept): it is proposed on the issue, and a
// person's yes (workline:accepted) writes it.

// correctable are the meanings of the person's part a correction may be
// proposed on: the Scope is the role's own to rewrite, the Verification
// the tester's.
var correctable = []worktext.Meaning{worktext.Need, worktext.Example, worktext.Steps, worktext.Validation}

// corrections are the sections c names in Correct, by meaning or heading,
// that body holds with text and c gives another text for: what it
// proposes to correct, by heading.
func corrections(body string, c record.Proposal) []string {
	have := worktext.ByMeaning(body)
	var out []string
	for _, m := range correctable {
		if !slices.ContainsFunc(c.Correct, func(n string) bool {
			n = strings.TrimSpace(n)
			return worktext.Meaning(strings.ToLower(n)) == m || worktext.MeaningOf(n) == m
		}) {
			continue
		}
		old, ok := have[m]
		text := strings.TrimSpace(c.Text(m))
		if !ok || strings.TrimSpace(old.Text) == "" || text == "" || record.Squeeze(StripDrafts(old.Text)) == record.Squeeze(text) {
			continue
		}
		out = append(out, old.Heading)
	}
	return out
}

// splitCorrection splits a refine into what it writes now, facts, and the
// correction it proposes, corr: the sections c.Correct names, their text
// alone.
func splitCorrection(body string, c record.Proposal, role string) (facts, corr record.Proposal) {
	facts = c
	corr = record.Proposal{Do: "refine", Issue: c.Issue, Why: c.Why, Correct: slices.Clone(c.Correct), Added: slices.Clone(c.Correct)}
	for _, h := range c.Correct {
		m := worktext.MeaningOf(h)
		corr.SetText(m, c.Text(m))
		facts.SetText(m, "")
	}
	facts.Correct = nil
	_, facts.Added, _ = Refine(body, facts, role)
	return facts, corr
}

// Own are the sections of a body the role rewrites to answer a person's
// comment on its proposal (ADR-0038): those with text it may rewrite
// (Rewritable).
func Own(is forge.Issue, st *record.State) []string {
	have := worktext.ByMeaning(is.Body)
	var out []string
	for _, m := range record.Layout() {
		if s, ok := have[m]; ok && strings.TrimSpace(s.Text) != "" && record.Rewritable(is, st, m) {
			out = append(out, s.Heading)
		}
	}
	return out
}
