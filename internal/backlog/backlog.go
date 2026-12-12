// Package backlog decides what becomes of a role's acts on a project's
// issues (docs/spec/backlog-acts.md): each is checked against the code and
// the forge, then done, proposed to a person, or dropped. Closing is the
// first act built.
package backlog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// State is what the engine knows of an issue, kept in one comment on it.
type State struct {
	Sources   []string `yaml:"sources"`
	Confirmed string   `yaml:"confirmed"`
	Judged    string   `yaml:"judged,omitempty"`   // the commit the role last read it at
	Comments  int      `yaml:"comments,omitempty"` // people's comments when it was last read
	Body      string   `yaml:"body,omitempty"`     // a digest of its body, when the role last read or wrote it
	Priority  int      `yaml:"priority,omitempty"` // the priority the role last set: another on the issue is a person's
	Effort    int      `yaml:"effort,omitempty"`   // the effort the role set, once: another on the issue is a person's (ADR-0040); HiddenLevel, one never shown
	Title     string   `yaml:"title,omitempty"`    // the title the role last set: another on the issue is a person's
	Split     []int    `yaml:"split,omitempty"`    // the children the role split it into: it is not split again
	// After are the blockers the role's split set on each child, among
	// its siblings: the role's own links, taken off once a blocker closes
	// (ADR-0028).
	After map[int][]int `yaml:"after,flow,omitempty"`
	Kept  []string      `yaml:"kept,omitempty"` // the evidence an announcement as obsolete rested on, kept open: not announced again for it
	// Sections are its Need and Scope as last read or written (Basis): a
	// person's change to them touches the issues built on it (ADR-0032).
	Sections map[string]string `yaml:"sections,omitempty"`
	// Wrote are the sections the role wrote, each the digest of its text:
	// another text there is a person's (SectionDigest). Answered is the
	// review of its spec the role was last given, by the digest of the
	// body that review read (#128): a review restarting at round 1 is
	// another review, never taken for one answered. Revised are the
	// sections it was given to rewrite then (Revisable): one the rule
	// gives it since is read again once (Unrevised, ADR-0060).
	Wrote    map[string]string `yaml:"wrote,omitempty"`
	Answered string            `yaml:"answered,omitempty"`
	Revised  []string          `yaml:"revised,flow,omitempty"`
	// Dropped is the digest of the body whose Scope rewrite the engine
	// dropped whole, no line of it valid (#1355): the line wakes the role
	// again on it, once.
	Dropped string `yaml:"dropped,omitempty"`
	// Plain is the digest of the description the role rewrote in plain
	// words (ADR-0038, amended): another text there is a person's.
	Plain string `yaml:"plain,omitempty"`
	// Deleted are the sections the role wrote that a person took out of
	// the body: a "no" for each, never written again (ADR-0038).
	Deleted []string `yaml:"deleted,flow,omitempty"`
	// What the role holds on this issue, in place of a report (ADR-0038):
	// the acts it proposes here; those it did alone a person may undo;
	// those a person undid — proposed here from then on —; what it did,
	// each with its day; the kind of act it closed it with, should it open
	// again.
	Proposed []Pending `yaml:"proposed,omitempty"`
	Done     []Done    `yaml:"done,omitempty"`
	Undone   []Undo    `yaml:"undone,omitempty"`
	Did      []Did     `yaml:"did,omitempty"`
	Closed   string    `yaml:"closed,omitempty"`
	// Label is the label the role put on it while it waits on a person
	// (workline:proposed); Aside, the body's digest when a person took it
	// off: nothing proposed until the issue changes.
	Label string `yaml:"label,omitempty"`
	Aside string `yaml:"aside,omitempty"`
	// Heard are the comments of its reporter and the project's people the
	// role read; Revisions, the times it revised its drafts for them.
	Heard *int `yaml:"heard,omitempty"`
	// HeardLast is the id of the last counted comment read: which ones
	// were read, not only how many (a comment deleted, a new one written).
	HeardLast string `yaml:"heard-last,omitempty"`
	Revisions int    `yaml:"revisions,omitempty"`
	// Rules is the role's way of reading an issue when it last read it
	// (Reading): an issue it left with nothing is read again once they
	// change.
	Rules int `yaml:"rules,omitempty"`
	// Left is who wrote last when the role left the issue to a person,
	// its proposal revised as often as allowed: said on the issue while
	// it waits on them (ADR-0059, decision 1).
	Left string `yaml:"left,omitempty"`
	// Proof is the kind the role picked when the tester found no test
	// possible (ADR-0059, decision 4): the developer's proof in place of
	// a Draft, while it answers the tester's last word (ReadProof).
	Proof *Proof `yaml:"proof,omitempty"`
	// NoTest is the tester's "no test possible" the role was last given,
	// by its digest (NoTest): read once, not again until it changes.
	NoTest string `yaml:"no-test,omitempty"`
	// Retest is the tester's "no test possible" the role sent the issue
	// back to its tests unchanged for, by its key (RetestKey: the word and
	// the body it read, #1053): the tester tries again, once (Retested).
	Retest string `yaml:"retest,omitempty"`
	// Silent is why the role read the issue and wrote nothing on it,
	// though it lacks a section: said on the issue until the role acts
	// on it (ADR-0059, decision 1).
	Silent string `yaml:"silent,omitempty"`
	// Unread is the body, by its digest, whose Validation the role was
	// told to rewrite in a form the tester reads (#855): told once, not
	// again until the body changes.
	Unread string `yaml:"unread,omitempty"`
	// Assumed is the round of the question to its reporter the role took
	// an assumption on, unanswered past acts.ask.wait (ADR-0060), and
	// AssumedAt when, RFC 3339: a person's comment after it answers it.
	// Told is the round the agent was told is unanswered past the delay:
	// told once, not again until a new question.
	Assumed   int    `yaml:"assumed,omitempty"`
	AssumedAt string `yaml:"assumed-at,omitempty"`
	Told      int    `yaml:"told,omitempty"`
	// Kind is the kind label the role set, once (ADR-0039 (c)): another
	// kind on the issue, or none, is a person's, never set again.
	Kind string `yaml:"kind,omitempty"`
	// Size is the tier the role granted, once (ADR-0064, §3): its label
	// taken off is a person's, never granted again.
	Size string `yaml:"size,omitempty"`
	// SplitTests: the role predicted this bug past its normal at refine,
	// and readied it for its tests first (#1212): once the tester's
	// Draft holds them, the line asks it its split before the developer.
	SplitTests bool `yaml:"split-after-tests,omitempty"`
	// AnswerHeld is how many comments of a person who counts the issue
	// held when the role's `ready` on it was held (#1331): a person's
	// comment read in that run, nothing written into the spec. Those
	// comments stay unheard, read once more; its next `ready` is taken.
	AnswerHeld int `yaml:"answer-held,omitempty"`
	// AnswerAsked is the question the role asked again on those comments,
	// refused as asked before (#2781): the case its hold was for. Empty
	// when it was a `ready` held.
	AnswerAsked string `yaml:"answer-asked,omitempty"`
	// AskedOn is the digest of the body the role last asked its reporter
	// on, moved onto each body the line writes since: a question is open.
	AskedOn string `yaml:"asked-on,omitempty"`
	// AskedLines are the digests of that body's lines, with those each
	// write of the line added since: the words a later `ready` quotes answer
	// the question in the body only on a line outside them, one a person
	// wrote or changed since the ask (answerQuoted).
	AskedLines []string `yaml:"asked-lines,omitempty"`
}

// readBlock decodes the fenced YAML block of the comment carrying marker
// into v: the last, when another user's left behind could not be edited
// (GitLab: a note is its author's). found is false when no comment carries
// it; err when it does not read.
func readBlock(comments []string, marker string, v any) (found bool, err error) {
	for i := len(comments) - 1; i >= 0; i-- {
		c := comments[i]
		if !strings.Contains(c, marker) {
			continue
		}
		text, ok := YAMLBlock(c)
		if !ok {
			return true, fmt.Errorf("no YAML block")
		}
		dec := yaml.NewDecoder(strings.NewReader(text))
		dec.KnownFields(true)
		return true, dec.Decode(v)
	}
	return false, nil
}

// ReadState reads an issue's state from its comments.
func ReadState(comments []string, role string) (*State, bool, error) {
	var s State
	found, err := readBlock(comments, StateMarker(role), &s)
	if found && err == nil && s.Confirmed == "" {
		err = fmt.Errorf("no commit it was confirmed at")
	}
	return &s, found, err
}

// FormatState is the body of an issue's state comment, its marker left to
// the forge's Sticky.
func FormatState(s State) string {
	data, _ := yaml.Marshal(struct {
		Sources   []string          `yaml:"sources,flow"`
		Confirmed string            `yaml:"confirmed"`
		Judged    string            `yaml:"judged,omitempty"`
		Comments  int               `yaml:"comments,omitempty"`
		Body      string            `yaml:"body,omitempty"`
		Priority  int               `yaml:"priority,omitempty"`
		Effort    int               `yaml:"effort,omitempty"`
		Title     string            `yaml:"title,omitempty"`
		Split     []int             `yaml:"split,flow,omitempty"`
		After     map[int][]int     `yaml:"after,flow,omitempty"`
		Kept      []string          `yaml:"kept,flow,omitempty"`
		Sections  map[string]string `yaml:"sections,omitempty"`
		Wrote     map[string]string `yaml:"wrote,omitempty"`
		Answered  string            `yaml:"answered,omitempty"`
		Revised   []string          `yaml:"revised,flow,omitempty"`
		Plain     string            `yaml:"plain,omitempty"`
		Deleted   []string          `yaml:"deleted,flow,omitempty"`
		Proposed  []Pending         `yaml:"proposed,omitempty"`
		Done      []Done            `yaml:"done,omitempty"`
		Undone    []Undo            `yaml:"undone,omitempty"`
		Did       []Did             `yaml:"did,omitempty"`
		Closed    string            `yaml:"closed,omitempty"`
		Label     string            `yaml:"label,omitempty"`
		Aside     string            `yaml:"aside,omitempty"`
		Heard     *int              `yaml:"heard,omitempty"`
		HeardLast string            `yaml:"heard-last,omitempty"`
		Revisions int               `yaml:"revisions,omitempty"`
		Rules     int               `yaml:"rules,omitempty"`
		Left      string            `yaml:"left,omitempty"`
		Proof     *Proof            `yaml:"proof,omitempty"`
		NoTest    string            `yaml:"no-test,omitempty"`
		Retest    string            `yaml:"retest,omitempty"`
		Silent    string            `yaml:"silent,omitempty"`
		Unread    string            `yaml:"unread,omitempty"`
		Assumed   int               `yaml:"assumed,omitempty"`
		AssumedAt string            `yaml:"assumed-at,omitempty"`
		Told      int               `yaml:"told,omitempty"`
		Kind      string            `yaml:"kind,omitempty"`
		Size      string            `yaml:"size,omitempty"`
		SplitTest bool              `yaml:"split-after-tests,omitempty"`
		Held      int               `yaml:"answer-held,omitempty"`
		HeldAsk   string            `yaml:"answer-asked,omitempty"`
		Dropped   string            `yaml:"dropped,omitempty"`
		AskedOn   string            `yaml:"asked-on,omitempty"`
		AskedL    []string          `yaml:"asked-lines,flow,omitempty"`
	}{s.Sources, s.Confirmed, s.Judged, s.Comments, s.Body, s.Priority, s.Effort, s.Title, s.Split, s.After, s.Kept, s.Sections, s.Wrote, s.Answered, s.Revised, s.Plain, s.Deleted,
		s.Proposed, s.Done, s.Undone, s.Did, s.Closed, s.Label, s.Aside, s.Heard, s.HeardLast, s.Revisions, s.Rules, s.Left, s.Proof, s.NoTest, s.Retest, s.Silent, s.Unread,
		s.Assumed, s.AssumedAt, s.Told, s.Kind, s.Size, s.SplitTests, s.AnswerHeld, s.AnswerAsked, s.Dropped, s.AskedOn, s.AskedLines})
	// The record is kept out of sight, in an HTML comment (#548): a forge
	// mails what a comment shows, and a person reads there only what the
	// role tells them, never its record.
	block := hidden(recordTitle, string(data))
	say := s.Say()
	if say == "" {
		return "What workline knows of this issue is kept in this comment, out of sight; edited by the engine, not by hand.\n\n" + block
	}
	return Inert(strings.ReplaceAll(say, "```", "'''")) + "\n\n" + block
}

// recordTitle heads the record in an issue's state comment.
const recordTitle = "What workline knows of this issue, edited by the engine, not by hand."

// hidden is a YAML block in an HTML comment: no forge shows it, nor mails
// it, and the engine reads it back (yamlBlock). Its fence is longer than
// any run of backticks in data, so nothing in it ends the block; what
// would end the HTML comment is escaped, and read back as it was.
func hidden(title, data string) string {
	fence := FenceFor(data)
	return "<!-- " + title + "\n" + fence + "yaml\n" + hide.Replace(data) + fence + "\n-->"
}

// hide escapes what ends an HTML comment, and the escape itself; unhide
// reads it back.
var (
	hide   = strings.NewReplacer("&", "&amp;", "-->", "--&gt;", "--!>", "--!&gt;")
	unhide = strings.NewReplacer("--&gt;", "-->", "--!&gt;", "--!>", "&amp;", "&")
)

// FenceFor is a code fence longer than any run of backticks in text: three,
// or one more than its longest run, so nothing in it closes the block.
func FenceFor(text string) string {
	n, run := 3, 0
	for _, r := range text {
		if r == '`' {
			run++
			n = max(n, run+1)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", n)
}

// yamlBlock is the text of the first YAML code block in a comment: its
// fence three backticks or more, closed by the same at a line's start.
func YAMLBlock(c string) (string, bool) {
	m := openYAML.FindStringSubmatchIndex(c)
	if m == nil {
		return "", false
	}
	fence := c[m[2]:m[3]]
	rest := c[m[1]:]
	before := strings.TrimSuffix(c[:m[0]], "\n")
	inComment := strings.HasPrefix(before[strings.LastIndex(before, "\n")+1:], "<!-- ") // hidden's
	for at := 0; ; {
		k := strings.Index(rest[at:], fence)
		if k < 0 {
			return "", false
		}
		k += at
		after := k + len(fence)
		if (k == 0 || rest[k-1] == '\n') && (after == len(rest) || rest[after] != '`') {
			if inComment {
				return unhide.Replace(rest[:k]), true
			}
			return rest[:k], true
		}
		at = after
	}
}

// openYAML opens a YAML code block: a fence of three backticks or more.
var openYAML = regexp.MustCompile("(`{3,})yaml\n")

// say is what the role's one comment on an issue tells a person, above its
// state (ADR-0038): what it did there last, what it proposes, what it
// wants from them — a few lines; "" when it has nothing to say.
func (s State) Say() string {
	var lines []string
	if n := len(s.Did); n > 0 {
		day := s.Did[n-1].Day
		var did []string
		shown := map[string]bool{}
		for _, d := range s.Did {
			if d.Day == day && d.Line != "" {
				if d.Yes != "" {
					d.Line += " Accepted by " + Bare(d.Yes) + "."
				}
				// a move said again on the same day, the same, is one move
				if bullet := "- " + d.Line; !shown[bullet] {
					shown[bullet] = true
					did = append(did, bullet)
				}
			}
		}
		if len(did) > 0 {
			lines = append(lines, fmt.Sprintf("**The product owner**, on %s:\n\n%s", day, strings.Join(did, "\n")))
		}
	}
	proposed := ForPerson(s.Proposed) // a question held for a later run is not shown
	for _, q := range proposed {
		line := q.Line
		if q.Proposal != nil {
			line = Offer(*q.Proposal)
		}
		lines = append(lines, "- **Proposes**: "+line)
	}
	for _, q := range proposed {
		if c := q.Proposal; c != nil && c.Do == "refine" && !c.ToReporter {
			lines = append(lines, fold("The sections it proposes", Drafts(*c)))
		}
	}
	switch {
	case s.Aside != "":
		lines = append(lines, "Set aside by a person: nothing more is proposed here until the issue changes.")
	case s.Label != "":
		if len(proposed) == 0 && len(s.Did) == 0 {
			var names []string
			for _, m := range Layout() {
				if name, wrote := s.wrote(m); wrote != "" && DraftedMeaning(m) {
					names = append(names, name)
				}
			}
			what := "sections of this issue"
			if len(names) > 0 {
				what = "the " + And(names) + " of this issue"
			}
			lines = append(lines, "**The product owner** drafted "+what+" from its own words: they wait on your answer.")
		}
		lines = append(lines, s.answers())
		if s.Left != "" {
			lines = append(lines, strings.TrimSpace(Said("The product owner", "leaves this issue to a person",
				fmt.Sprintf("@%s wrote on it, and its proposal was revised %d times already, as often as allowed", s.Left, s.Revisions),
				fmt.Sprintf("a person answers @%s, edits the issue or gives the answer above; the product owner proposes nothing more here until then", s.Left))))
		}
	case strings.HasPrefix(s.Silent, NoTestSilent):
		lines = append(lines, strings.TrimSpace(Said("The product owner", "leaves this issue in refine, for a person", s.Silent,
			"a person of the project names its proof in a comment, `proof: <kind> — why`, or edits its "+worktext.Name(worktext.Validation)+
				" so a test checks it; it does not go to its tests again as it stands")))
	case HeldForScenarios(s.Silent):
		lines = append(lines, strings.TrimSpace(scenariosUnreadSaid(s.Silent)))
	case s.Silent != "":
		lines = append(lines, strings.TrimSpace(Said("The product owner", "read this issue and did not refine it", s.Silent,
			"it waits on its reporter: complete it, or answer in a comment, and the product owner reads it again")))
	}
	return strings.Join(lines, "\n\n")
}

// answers is what a person may answer on an issue waiting on them: one
// gesture a line, read on every proposal (ADR-0038).
func (s State) answers() string {
	if proposed := ForPerson(s.Proposed); len(proposed) > 0 && !slices.ContainsFunc(proposed, func(q Pending) bool { return q.Proposal == nil || !q.Proposal.Advice }) {
		// Only what a person does themselves: no yes to give.
		return fmt.Sprintf("**Your answer:**\n\n- close the issue: yes\n- take `%s` off: keep it open as it is\n- comment: tell the role why not", s.Label)
	}
	list := []string{fmt.Sprintf("- label `%s`: yes, done at its next run", strings.Replace(s.Label, "proposed", "accepted", 1))}
	if s.drafts() {
		list = append(list, "- edit a draft: it is yours")
	}
	list = append(list, "- comment: it revises what it proposes", fmt.Sprintf("- take `%s` off: not now", s.Label), "- close the issue: it should not exist")
	return "**Your answer:**\n\n" + strings.Join(list, "\n")
}

// drafts says whether the role drafted on the issue, or proposes to: a
// draft is there for a person to edit.
func (s State) drafts() bool {
	for _, m := range Layout() {
		if _, wrote := s.wrote(m); wrote != "" && DraftedMeaning(m) {
			return true
		}
	}
	return slices.ContainsFunc(ForPerson(s.Proposed), func(q Pending) bool { return q.Proposal != nil && q.Proposal.Do == "refine" })
}

// drafts says the sections a refine would write, each under its name.
func Drafts(c Proposal) string {
	var b strings.Builder
	write := func(name, text string) {
		if text = strings.TrimSpace(text); text != "" {
			fmt.Fprintf(&b, "**%s**\n\n%s\n\n", name, strings.ReplaceAll(text, "```", "'''"))
		}
	}
	for _, m := range Layout() {
		if len(c.Added) == 0 || worktext.Has(c.Added, m) {
			write(Named(c.Added, m), c.Text(m))
		}
	}
	return strings.TrimSpace(b.String())
}

// Record is what the role holds on the backlog, read from each issue's
// state (Ledger) and written back to each at the end of a run (Persist):
// never kept in one place (ADR-0038).
type Record struct {
	Closed  []Closing `yaml:"closed,omitempty"`
	Wrong   []Closing `yaml:"wrong,omitempty"`        // closings found wrong: their issue open again
	Propose []string  `yaml:"propose,flow,omitempty"` // kinds of act proposed on every issue: undone too often (UndoneMax)
	// Done are the role's own acts a person may undo, other than closings:
	// a rename, a priority, a milestone, ready, a split (ADR-0026); Undone,
	// those a person undid, with what shows it.
	Done     []Done    `yaml:"done,omitempty"`
	Undone   []Undo    `yaml:"undone,omitempty"`
	Proposed []Pending `yaml:"proposed,omitempty"` // acts proposed, kept until their issue is closed, set aside or proposed again
	// Did are the acts the role did, with their day and level, for its
	// comment on each issue and the weekly sample (ADR-0033).
	Did []Did `yaml:"did,omitempty"`
}

// Pending is an act proposed to a person, on its issue.
type Pending struct {
	Issue int    `yaml:"issue,omitempty"` // left out in the issue's own state
	Act   string `yaml:"act"`
	Line  string `yaml:"line"`
	Key   string `yaml:"key,omitempty"` // an issue to open: the text it would be opened from (ImportKey)
	// Capped: proposed only because the run's cap was reached, not left to
	// a person by its mode: its issue is read again at the next run.
	Capped bool `yaml:"capped,omitempty"`
	// Proposal is what the engine would do, as decided: done as it says
	// when a person of the project labels the issue workline:accepted
	// (ADR-0038).
	Proposal *Proposal `yaml:"proposal,omitempty"`
	// Since is the day it was first proposed, YYYY-MM-DD: the job's summary
	// says it stuck past stuck-days (ADR-0031).
	Since string `yaml:"since,omitempty"`
}

// Held says whether a pending act is a question past a run's cap: the
// role's to ask at a later run, its issue read again first, never a
// person's to answer (#430). It adds no label, is not shown on the issue,
// and waits on no one.
func (q Pending) Held() bool { return q.Capped && q.Act == "ask" }

// ForPerson are the acts proposed on an issue that wait on a person: those
// held for a later run left out.
func ForPerson(proposed []Pending) []Pending {
	var out []Pending
	for _, q := range proposed {
		if !q.Held() {
			out = append(out, q)
		}
	}
	return out
}

// Closing is one issue the role closed.
type Closing struct {
	Issue int    `yaml:"issue"`
	Act   string `yaml:"act"`
	Level string `yaml:"level,omitempty"` // the autonomy level it was done at
}

// Quote is the evidence an act cites: a text in a file, or in an issue.
type Quote struct {
	Path  string `yaml:"path,omitempty"`
	Issue int    `yaml:"issue,omitempty"`
	Text  string `yaml:"text"`
}

// Proposal is an act on an issue the agent proposed: a closing, or the code it
// is about named as its sources.
type Proposal struct {
	Do          string   `yaml:"do"` // close or sources: the intention's kind
	Issue       int      `yaml:"issue"`
	Reason      string   `yaml:"reason,omitempty"`
	DuplicateOf int      `yaml:"duplicate-of,omitempty"`
	Sources     []string `yaml:"sources,omitempty"`
	Milestone   string   `yaml:"milestone,omitempty"`
	Title       string   `yaml:"title,omitempty"`           // an issue to open, or an issue's new title (rename)
	Into        []Child  `yaml:"into,omitempty"`            // the children of a split
	BlockedBy   []int    `yaml:"blocked-by,flow,omitempty"` // depend: the issues it waits on; undepend: those taken off (ADR-0028)
	// Native, the engine's: the blockers an undepend takes off the forge's
	// own relation, the rest being in the engine's line; never the agent's.
	Native []int `yaml:"native,flow,omitempty"`
	// Proof, on a ready: the kind the role picks where the tester found
	// no test possible (ADR-0059, decision 4); the issue goes to ready,
	// not back to its tests.
	Proof *Proof `yaml:"proof,omitempty"`
	// Retest, on a ready: the role sends the issue back to its tests
	// unchanged after the tester's "no test possible", the tester's
	// reason its own (#1053); Retested, the engine's: the word it answers.
	Retest   bool   `yaml:"retest,omitempty"`
	Retested string `yaml:"retested,omitempty"`
	// To, on an unblock: the state a blocked issue goes back to, the one
	// it came from or refine; Person, on a blocked: only a person can
	// lift the block (ADR-0059, amended).
	To     string `yaml:"to,omitempty"`
	Person bool   `yaml:"person,omitempty"`
	Quote  *Quote `yaml:"quote"`
	Why    string `yaml:"why"`
	// Refining: the sections written, Need and Validation as drafts, with
	// a real example of the need or a bug's steps to reproduce, drafts too,
	// never required; Added, the engine's, says which the body did not have
	// yet.
	Scope        string `yaml:"scope,omitempty"`
	Verification string `yaml:"verification,omitempty"`
	Need         string `yaml:"need,omitempty"`
	Example      string `yaml:"example,omitempty"`
	Steps        string `yaml:"steps,omitempty"`
	Validation   string `yaml:"validation,omitempty"`
	// Description, the text above its sections rewritten in plain words by
	// an earlier engine: read in a proposal kept from then, never written —
	// a role's text on top is now taken into the Need (Lift).
	Description string   `yaml:"description,omitempty"`
	Added       []string `yaml:"added,omitempty"`
	// Lift, the engine's: the issue's text on top is a role's no person
	// edited (RolesTop), taken from the top as this refine writes its Need
	// draft, the engine's lines there kept (ADR-0039, amended).
	Lift bool `yaml:"lift,omitempty"`
	// Repeated, the engine's: the drafts not written because they said
	// again what is above them (Repeated), by heading; said on the issue.
	Repeated []string `yaml:"repeated,omitempty"`
	// ScopeDropped, the engine's: the paths the Scope drafted named and
	// the repository lacks; their lines are left out, said on the issue.
	ScopeDropped []string `yaml:"scope-dropped,omitempty"`
	// CloseDropped, the engine's: a close of the same issue as done, in
	// the same run, was dropped beside this refine (#2646); said on the
	// issue.
	CloseDropped bool `yaml:"close-dropped,omitempty"`
	// Revise, the engine's: the sections with text this refine may rewrite,
	// to answer the reviewer's findings on the spec (#128) — those it may
	// rewrite (Revisable); never taken from the agent.
	Revise []string `yaml:"revise,omitempty"`
	// Refused, the engine's: the sections the role wrote that a person
	// deleted (State.Deleted), never written again (ADR-0038).
	Refused []string `yaml:"refused,omitempty"`
	// Correct, the agent's, on a refine: the sections of the person's part
	// it gives a corrected text for, by meaning; the engine
	// keeps those the body holds with another text, by heading. Proposed,
	// never written over theirs until a person says yes (correct.go).
	Correct   []string `yaml:"correct,omitempty"`
	Questions string   `yaml:"questions,omitempty"` // asking the reporter; for an outsider's refine, what it still needs
	// Assume (ADR-0060): the role's best assumption for a question left
	// unanswered past acts.ask.wait, or asked in the same run at a level
	// that goes on at once; Asked, the engine's, the day the question was
	// asked, "" in the same run. Answered, on the engine's own: who
	// answered after the assumptions, their lines marked so.
	Assumption string `yaml:"assumption,omitempty"`
	Asked      string `yaml:"asked,omitempty"`
	Answered   string `yaml:"answered,omitempty"`
	// Assumed, the engine's, on a ready: the drafts no person accepted,
	// taken as assumptions past acts.ask.wait (ADR-0060), by heading.
	// Written, the engine's: the line an assume, or such a ready, adds
	// under the issue's Assumptions.
	Assumed []string `yaml:"assumed,omitempty"`
	Written string   `yaml:"written,omitempty"`
	// The engine's, for the conversation with the reporter: the round this
	// comment would be, and whether a refine is proposed to the reporter in
	// a comment rather than written in the body (an outsider's issue).
	Round      int  `yaml:"round,omitempty"`
	ToReporter bool `yaml:"to-reporter,omitempty"`
	// LeftOut, the engine's: the questions asked before, taken out of it;
	// said once the act is decided, never when it is dropped.
	LeftOut []string `yaml:"-"`
	// Unquoted, the engine's: the sources it left out of a sources named
	// with no quote, their code given (#1151); said once it is decided.
	Unquoted []string `yaml:"-"`
	// Agreed, the engine's: who agreed in a reply to the text last proposed
	// to the reporter, which this refine writes; checked again on the forge
	// (Agreement), never taken from the agent.
	Agreed string `yaml:"agreed,omitempty"`
	Spent  bool   `yaml:"spent,omitempty"` // the rounds spent: proposed to a person
	// Hearsay, the engine's: the words it quotes are only in a comment by
	// someone outside the project — proposed, never done alone (ADR-0038).
	Hearsay bool `yaml:"hearsay,omitempty"`
	// Own, the engine's: an act pre falls back on, never the agent's.
	Own bool `yaml:"-"`
	// Ordering: the priority set (1 to 4); a milestone left because it is
	// released (From, the engine's); and, the engine's, the issue's
	// priority and milestone before the run, written in the report.
	Priority int    `yaml:"priority,omitempty"`
	From     string `yaml:"from,omitempty"`
	Before   string `yaml:"before,omitempty"`
	// Effort: the effort set (1 to 3, ADR-0040); Had, the engine's, the
	// level the act's axis held as the plan read it: one changed since is
	// a person's, and the act is dropped when applied.
	Effort int `yaml:"effort,omitempty"`
	Had    int `yaml:"had,omitempty"`
	// IssueKind: the kind set, bug, feature or task (ADR-0039 (c));
	// KindLabel, the engine's, the project's label it sets for it.
	IssueKind string `yaml:"kind,omitempty"`
	KindLabel string `yaml:"kind-label,omitempty"`
	// Full, the agent's, on a kind its light read gives: the issue asks
	// more than a kind — a triage, a question, a closing to weigh —: its
	// state loses `judged`, and it is read in full at a later run.
	Full bool `yaml:"full,omitempty"`
	// Tier: the size tier granted, large alone (ADR-0064, §3). TooBig,
	// on a split: the issue past its size, measured by a run that
	// crossed it or predicted at ready; split then turns on, off as it
	// is by default, and a part is never split again (§3, §4). On a
	// ready, a bug's predicted past it with no Draft yet: its tests
	// first, then its split asked (State.SplitTests, #1212).
	Tier   string `yaml:"tier,omitempty"`
	TooBig bool   `yaml:"too-big,omitempty"`
	// Obsolete (ADR-0024): Announced, on the engine's closing, the day of
	// the announcement it follows; Announce and Until, the engine's, that
	// this act announces rather than closes, and the day from which it may
	// close; Judge, the engine's, the second judge's yes and its level;
	// Say, on a keep, that the issue is told why.
	Announced string `yaml:"announced,omitempty"`
	Announce  bool   `yaml:"announce,omitempty"`
	Until     string `yaml:"until,omitempty"`
	Judge     string `yaml:"judge,omitempty"`
	Say       bool   `yaml:"say,omitempty"`
	// Advice, the engine's: a closing whose kind is off (close-obsolete,
	// by default), said on the issue for a person to close, never done by
	// the role nor by a yes (ADR-0038: off, the code kept).
	Advice bool `yaml:"advice,omitempty"`
	// Back and Claimed, the engine's, on an advice to close as done
	// (#2479): Back, its issue moved back to refine in the same run, so no
	// developer run picks it; Claimed, a developer on it, its claim kept.
	Back    bool `yaml:"back,omitempty"`
	Claimed bool `yaml:"claimed,omitempty"`
	// Parent, the engine's: closing a parent as completed, all its parts
	// closed (ADR-0029, amended): proposed, never done alone; a person's
	// yes (workline:accepted) closes it. No quote: its parts' comment is
	// the evidence.
	Parent bool `yaml:"parent,omitempty"`
	// Symptom, the engine's, on a bug's parent's closing: its
	// reproduction test green on the default branch, as the tester's
	// comment says it (#1212); the parent is then closed alone past
	// cautious, the test named. "" otherwise: proposed, as any parent.
	Symptom string `yaml:"symptom,omitempty"`
	// Ticked, the engine's: who ticked this proposal's box in the report, a
	// person of the project — checked again on the forge, the act done as
	// the record says, never as the intention does (ADR-0025).
	Ticked string `yaml:"ticked,omitempty"`
	// IfRefined, the engine's, on an unblock: done only beside a refine
	// of the same issue done in the run, and no unblock, blocked, close
	// nor split of the agent's on it (#1206). A blocked issue read again
	// whose text the role rewrote, deciding nothing on it, goes back to
	// refine: the read it was blocked on is gone.
	IfRefined bool `yaml:"if-refined,omitempty"`
}

// Child is one part of a split need: an issue of its own, with its
// sections (ADR-0022); its Verification the tester's (ADR-0066), a
// child's given by the product owner left out.
type Child struct {
	Title        string   `yaml:"title"`
	Need         string   `yaml:"need"`
	Verification string   `yaml:"verification"`
	Validation   string   `yaml:"validation"`
	Scope        string   `yaml:"scope"`
	Sources      []string `yaml:"sources,omitempty"`
	After        []int    `yaml:"after,flow,omitempty"` // the children it waits on, by their place in the split, from 1 (ADR-0028)
}

// Kind is the kind of act, as settings name it.
func (c Proposal) Kind() string {
	if c.Do != "close" {
		return c.Do
	}
	return "close-" + c.Reason
}

// where names the act's issue in a finding: its number, or the title of
// one to open.
func (c Proposal) Where() string {
	if c.Do == "open" {
		return c.Title
	}
	return fmt.Sprintf("#%d", c.Issue)
}

// key tells one proposal from another in the report: its issue and kind,
// or for an issue to open, the text it would be opened from.
func (c Proposal) Key() string {
	if c.Do == "open" && c.Quote != nil {
		return ImportKey(*c.Quote)
	}
	return fmt.Sprintf("%d/%s", c.Issue, c.Kind())
}

// Decision is what becomes of one act.
type Decision struct {
	Index  int      `yaml:"index"` // the intention's place in the run
	Mode   string   `yaml:"mode"`  // act, propose, or off (dropped)
	Act    Proposal `yaml:"act"`
	Capped bool     `yaml:"capped,omitempty"` // proposed only for the cap
}

// Plan is what a run does with its acts, decided once, so a resumed run
// does the same.
type Plan struct {
	Decisions []Decision        `yaml:"decisions"`
	Findings  []verdict.Finding `yaml:"findings"`
	Record    Record            `yaml:"record"`
	// Report is an earlier engine's report issue, still open: its record
	// moved to the issues, and Moved, it is closed at the end of the run
	// (ADR-0038).
	Report int  `yaml:"report,omitempty"`
	Moved  bool `yaml:"moved,omitempty"`
	// Records are the hidden lines recording this run's acts, by issue,
	// which Persist writes in the issue's state comment, with those it
	// holds already: the one comment the role keeps there.
	Records map[int][]string `yaml:"-"`
	// codeFirst are the issues this run names the code of: read at the
	// next run, their Scope written from it (#970); an ask beside it is
	// asked: what the code answers is the role's to judge, not the
	// engine's to guess.
	codeFirst map[int]bool
	// firstNamed are the sources each codeFirst issue was named this
	// run: all given by the task, its Scope written now stands (#1089).
	firstNamed map[int][]string
	// readAgain are the issues whose Scope, written at a run again for
	// the code they named, stands on the code given (scopeRead, #1433).
	readAgain map[int]bool
	// drops are the agent's acts this run dropped on each issue, each with
	// why: said on an issue nothing else refined (#951).
	drops map[int][]string
	// asked are the issues whose latest person's comment asks a split.
	asked map[int]bool
	// Visit are the open issues with a state, written back at the end of
	// the run (Persist); SetAside, those a person took workline:proposed
	// off; Answers, a person's comments read as "revise" on each.
	Visit    []int           `yaml:"visit,flow,omitempty"`
	SetAside map[int]bool    `yaml:"set-aside,omitempty"`
	Answers  map[int]*Answer `yaml:"answers,omitempty"`
	// ProposalsMax is how many issues may bear the role's label at once:
	// one more waits for room (#428).
	ProposalsMax int `yaml:"proposals-max,omitempty"`
	// Silent are the issues read and left with nothing though they lack
	// a section, each with why: said on the issue (ADR-0059, decision 1).
	Silent map[int]string `yaml:"silent,omitempty"`
	// Unaccepted are the parents a person's yes to close was dropped on,
	// a part open again (checkParent), each with why: the yes taken off,
	// said on the issue, so it never stands for a later act (#1208).
	Unaccepted map[int]string `yaml:"unaccepted,omitempty"`
	// Held are the issues whose `ready` was held for a person's comment
	// read in this run, nothing written into the spec (#1331): the
	// comments the role had heard before it, and those counted now.
	Held map[int][2]int `yaml:"held,omitempty"`
	// HeldAsk are those held for a question their reporter answered, asked
	// again (#2781), each with the question.
	HeldAsk map[int]string `yaml:"held-ask,omitempty"`
	// Elsewhere are the open issues a run woken for one issue did not
	// visit that bear the role's label (#804): counted among those
	// waiting, from the listing, their records unread.
	Elsewhere     int          `yaml:"elsewhere,omitempty"`
	open          map[int]bool // the open issues, read once
	issues        map[int]forge.Issue
	judged        map[int]Judged // the second judge's answers on the issues announced obsolete
	settings      map[string]Setting
	config        Config
	bodies        []string         // their bodies, to find an import again
	seen          map[string]bool  // the imports this run decided
	read          []int            // the issues this run read
	unread        map[int]string   // the issues a ready was held for, no scenario read: why, said on it
	scopeLost     map[int]bool     // the issues whose Scope rewrite was dropped whole, no line valid (#1355)
	widenDropped  map[int][]string // the blocked issues whose Scope widening, for the developer's ask, was dropped: the files asked
	narrowDropped map[int]bool     // the blocked issues asked on their size whose Scope narrowing was dropped: an unblock beside it would cross the same
	ledger        *Ledger          // what the role holds, read from the issues
	ticked        map[string]bool  // the proposals a person accepted this run decided, done or dropped: settled
	added         map[int][]int    // the blockers this run's depend acts add, for the next act's cycle check
	revisited     map[int]string   // the blocked issues this run decided on: unblock or blocked, one a run
	labels        []string         // the project's labels, read once, at the first kind act
	askedNow      map[int]int      // the issues this run asks a question on, each its round: an assumption at once follows it (ADR-0060)
	assumedNow    map[int]bool     // the issues this run takes an assumption on: their drafts may follow it
	hearsay       bool             // the last quote found was only in an outsider's comment
	// changedFor are the issues read again for a change to what they were
	// built on: every act on them proposed (ADR-0032).
	changedFor map[int]Change
	// What a refine's text is made readable with (readable): the forge's
	// file and issue pages, the decisions the commit holds, the issues
	// closed — each read once a run, when first needed.
	pages     *[2]string
	decisions map[int]string
	closed    map[int]bool
	// refining are the issues the agent drafts a refine on in this run.
	refining map[int]bool
	// doneAdvised are the issues this run proposes to close as done, its
	// kind off: none is moved to ready in the same run (#2479).
	doneAdvised map[int]bool
	// closeDropped are the issues whose close as done this run dropped,
	// the same run refining them (#2646).
	closeDropped map[int]bool
}

// Setting is a kind of act's mode and cap.
type Setting struct {
	Mode   string
	Max    int
	Rounds int      // asking: the times an issue's reporter is written to, then a person (ask only)
	Days   *int     // close-obsolete: the days an announcement waits; ObsoleteDays when nil
	Exempt []string // close-obsolete: labels that keep an issue from it; DefaultExempt when nil
	Drafts string   // refine: propose has Need and Validation drafts proposed, Scope and Verification written (ADR-0026)
}

// Settings reads the role's `acts` setting.
func Settings(settings map[string]any) map[string]Setting {
	out := map[string]Setting{}
	acts, _ := settings["acts"].(map[string]any)
	for kind, v := range acts {
		m, _ := v.(map[string]any)
		s := Setting{Mode: Propose}
		if mode, ok := m["mode"].(string); ok {
			s.Mode = mode
		}
		if n, ok := number(m["max"]); ok {
			s.Max = n
		}
		if n, ok := number(m["rounds"]); ok {
			s.Rounds = n
		}
		if n, ok := number(m["days"]); ok {
			s.Days = &n
		}
		if d, ok := m["drafts"].(string); ok {
			s.Drafts = d
		}
		if l, ok := m["exempt"].([]any); ok {
			s.Exempt = []string{}
			for _, v := range l {
				s.Exempt = append(s.Exempt, fmt.Sprint(v))
			}
		}
		out[kind] = s
	}
	return out
}

// number reads a setting's number, from YAML or JSON.
func number(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	}
	return 0, false
}

// markAsked reads whether a person of the project asked the split c
// proposes, and keeps it in p.asked: the split quotes their comment on the
// issue, `quote: {issue, text}`, and the engine finds those words again in
// a comment of a person of the project, never a bot's (#1726). What the
// words mean is the role's to judge; that they are there, and
// whose they are, the engine's. A failed read is an error, never "no ask".
func (p *Plan) markAsked(f forge.Backlog, c Proposal) error {
	if p.asked == nil {
		p.asked = map[int]bool{}
	}
	p.asked[c.Issue] = false
	if c.Quote == nil || c.Quote.Issue != c.Issue || strings.TrimSpace(c.Quote.Text) == "" {
		return nil
	}
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: c.Issue})
	if err != nil {
		return err
	}
	want := Squeeze(c.Quote.Text)
	p.asked[c.Issue] = slices.ContainsFunc(notes, func(n forge.Note) bool {
		return n.Insider && !n.Bot && !Bot(n.Author) && strings.Contains(Squeeze(n.Body), want)
	})
	return nil
}
