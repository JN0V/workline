package backlog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// LabelTriage marks an issue a role opened on a finding of its own, until a
// person or the product owner takes it (ADR-0018, "Opening issues, for every
// role").
const LabelTriage = "needs-triage"

// Keeper is the role whose state comment an opened issue is given: the
// product owner reads it from its next run, as any other issue.
const Keeper = "product-owner"

// TesterRole is the role that writes an issue's Verification, from its
// acceptance tests, as a human tester writes the test plan (ADR-0066).
const TesterRole = "tester"

// Outcomes of an opening.
const (
	Opened     = "opened"      // a new issue
	StillOpen  = "open"        // an open issue holds the subject: nothing written
	Settled    = "settled"     // closed as not planned or as a duplicate: a person's no, nothing written
	FoundAgain = "found-again" // closed otherwise, the subject found again: said once on it, not reopened
	Capped     = "capped"      // new, past the run's cap: not opened, found again at a later run
)

// Opening is a subject a role opens an issue for.
type Opening struct {
	Role    string   // the role that found it, named in the issue
	Key     string   // the marker's key: issue=<subject>, or import=<a file's text>
	Also    []string // older keys the same subject was opened under
	Title   string
	Body    string
	From    string   // where it was opened from, said after "Opened": " from `ROADMAP.md`"
	Sources []string // the code it is about, for the keeper's state
	Commit  string   // the commit it was seen at
	Triage  bool     // a role's finding: labelled needs-triage, capped, said once when found after it was closed
	Wrote   []string // the sections the role wrote in its body, recorded in the keeper's state (#128)
	Quiet   bool     // where it came from hidden from a reader, kept for the engine: an import, a person's words
	// Found says where the role found it, for a person: "while reviewing
	// ccffcb2, outside that change"; the line it ends with is then "Found
	// by the … role …".
	Found string
}

// said is the line an opened issue ends with: "Opened from … by the …
// role.", or "Found by the … role …" where it says where it was found;
// hidden, for a quiet one, read back all the same (Imported).
func (op Opening) said() string {
	switch {
	case op.Quiet:
		return forge.Marker(fmt.Sprintf("opened%s by the %s role", op.From, op.Role))
	case op.Found != "":
		return fmt.Sprintf("Found by the %s role %s.", op.Role, strings.TrimSuffix(strings.TrimSpace(op.Found), "."))
	}
	return fmt.Sprintf("Opened%s by the %s role.", op.From, op.Role)
}

// Openings is the one way every role opens an issue (ADR-0018): a stable
// key per subject, hidden in the issue's body; the issues open and closed
// looked in, once a run; no AI. A subject an issue holds is never opened
// again: open, it is left as it is; closed as not planned or as a
// duplicate, it is a person's no, left as it is; closed otherwise, it is
// said once on it that it was found again, and it stays closed.
type Openings struct {
	Max    int // a run's findings opened as issues, at most; the rest Capped
	opened int
	f      forge.Forge
	b      forge.Backlog
	issues []forge.Issue // read on the first opening, kept up to date by the run's own
}

// NewOpenings prepares a run's openings on f, at most max findings opened.
func NewOpenings(f forge.Forge, max int) (*Openings, error) {
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil, errors.New("this forge cannot list issues, to open one only once")
	}
	return &Openings{f: f, b: b, Max: max}, nil
}

// holder is the issue holding one of keys: an open one first.
func (o *Openings) holder(keys []string) (*forge.Issue, error) {
	if o.issues == nil {
		all, err := o.b.AllIssues()
		if err != nil {
			return nil, err
		}
		o.issues = append([]forge.Issue{}, all...)
	}
	var closed *forge.Issue
	for i, is := range o.issues {
		if !slices.ContainsFunc(keys, func(k string) bool { return strings.Contains(is.Body, forge.Marker(k)) }) {
			continue
		}
		if !is.Closed {
			return &o.issues[i], nil
		}
		if closed == nil {
			closed = &o.issues[i]
		}
	}
	return closed, nil
}

// Open opens the issue for op once, and says what became of it, with the
// issue holding it.
func (o *Openings) Open(op Opening) (string, int, error) {
	if op.Key == "" || op.Role == "" {
		return "", 0, errors.New("an issue a role opens needs its key and its role")
	}
	is, err := o.holder(append([]string{op.Key}, op.Also...))
	if err != nil {
		return "", 0, err
	}
	switch {
	case is != nil && !is.Closed:
		// A run stopped between opening it and giving it its label and
		// state is resumed here: what is missing is written, once.
		if !strings.Contains(is.Body, op.said()) && !strings.Contains(is.Body, "Opened"+op.From+" by the "+op.Role+" role.") && !strings.Contains(is.Body, "Found by the "+op.Role+" role ") {
			return StillOpen, is.ID, nil
		}
		t := forge.Target{Kind: "issue", ID: is.ID}
		comments, err := o.b.Comments(t)
		if err != nil || slices.ContainsFunc(comments, func(c string) bool { return strings.Contains(c, StateMarker(Keeper)) }) {
			return StillOpen, is.ID, err
		}
		return StillOpen, is.ID, o.finish(t, op, is.Body)
	case is != nil && (is.Reason == "not_planned" || is.Reason == "duplicate" || !op.Triage):
		return Settled, is.ID, nil
	case is != nil:
		// Closed as done, or for a reason the forge does not say: the
		// subject is back, a regression perhaps. Said once there, for a
		// person to reopen; a role never reopens one.
		t := forge.Target{Kind: "issue", ID: is.ID}
		// A call: a person decides, and only a new comment mails them (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
		say := fmt.Sprintf("Found again by the %s role at %s. Left closed: reopen it if it is back; this is said once.", op.Role, op.Commit)
		who := ""
		if forge.Person(o.f, is.Author) {
			who = is.Author
		}
		return FoundAgain, is.ID, forge.Call(o.f, t, who, say, forge.Marker("found-again"), "")
	case op.Triage && o.opened >= o.Max:
		return Capped, 0, nil
	}
	body := strings.TrimRight(op.Body, "\n") + "\n\n" + op.said()
	if op.Triage {
		// A finding of the role's own, which the product owner reads as
		// that role's draft (OpenedBy); an item imported from a file is
		// a person's words, and is not marked so.
		body += "\n\n" + forge.Marker("opened-by="+op.Role)
	}
	id, err := o.f.OpenIssue(strings.TrimSpace(op.Title), body, forge.Marker(op.Key))
	if err != nil {
		return "", 0, err
	}
	if op.Triage {
		o.opened++
	}
	o.issues = append(o.issues, forge.Issue{ID: id, Title: op.Title, Body: body + "\n\n" + forge.Marker(op.Key)})
	return Opened, id, o.finish(forge.Target{Kind: "issue", ID: id}, op, body+"\n\n"+forge.Marker(op.Key))
}

// finish gives an issue just opened its label, for a finding, and the
// keeper's state: written last, so a run stopped before is completed when
// resumed (Open).
func (o *Openings) finish(t forge.Target, op Opening, body string) error {
	if op.Triage {
		if err := o.b.EnsureLabel(LabelTriage, "ededed", "Opened by a workline role: a person or the product owner takes it from here"); err != nil {
			return err
		}
		if err := o.f.Label(t, []string{LabelTriage}, nil); err != nil {
			return err
		}
	}
	st := State{Sources: op.Sources, Confirmed: op.Commit}
	wrote := op.Wrote
	if opener.MatchString(body) && DescriptionOf(body) != "" {
		// Its description, as the role opened it: rewritten in plain words
		// while it reads so, a person's once edited (ADR-0038, amended).
		wrote = append(slices.Clone(wrote), DescriptionName)
	}
	for _, name := range wrote {
		st.SetWrote(name, SectionDigest(body, name))
	}
	return o.f.Sticky(t, FormatState(st), StateMarker(Keeper), true)
}

// ByPerson says whether a person opened an issue: not through Openings
// (no key of a finding or an import on a line of its own in its body, as
// Openings writes it — one quoted or inside a sentence is a person's text)
// and not by a bot — a GitHub app's `[bot]` login, a GitLab project or
// group bot. A person's new issue is read before an import's catch-up
// (ADR-0018, amended).
func ByPerson(is forge.Issue) bool {
	return !openedKey.MatchString(is.Body) && !Bot(is.Author)
}

// Outsider says whether an issue is its reporter's, someone without
// write access (ADR-0018): neither a person of the project's nor a bot's
// — the project's, nobody there to ask (#429), a split's children and a
// role's findings the line's own App opened among them. A role's marker
// counts only with a bot as its author, as a person's description reads
// (plain.go): anyone may type it in an issue. GitHub Actions' own bot
// counts only with that marker, a role's finding opened through the one
// way (ADR-0018): a workflow may open an issue holding an outsider's text.
func Outsider(is forge.Issue) bool {
	if is.Insider || !Bot(is.Author) {
		return !is.Insider
	}
	return is.Author == actionsBot && OpenedBy(is.Body) == ""
}

// actionsBot is the bot a GitHub workflow's own token writes as.
const actionsBot = "github-actions[bot]"

// Bot says whether an author is a bot: a GitHub app's `[bot]` login, a
// GitLab project or group bot. Nobody there answers a question (#429).
func Bot(author string) bool { return forge.Bot(author) }

// trackingTitles are the issues workline's weekly sample keeps, now and
// before (internal/sample): every role's acts, the docs' sample it was,
// the product owner's own acts.
var trackingTitles = []string{
	"workline: the weekly sample of every role's acts",
	"workline: the weekly sample of the docs vouched for",
	"workline: the weekly sample of the product owner's acts",
	"workline: the normal size of an issue",    // the line's normals
	"workline: where the line may be drifting", // the wake script's, edited after each merge
}

// keptBy is the line the engine ends an issue a role keeps in place with
// ("Docs waiting for a person"); mergeDemoted, the key of an issue holding
// the merge policy back after a revert.
// mainFindings, the key of the issue main's run after a merge keeps its
// findings in (ADR-0050);
var (
	keptBy       = regexp.MustCompile(`(?m)^Kept up to date by the [\w -]+ role\.[ \t\r]*$`)
	mergeDemoted = regexp.MustCompile(`(?m)^<!-- workline:merge-demoted=[^\n]*-->[ \t\r]*$`)
	mainFindings = regexp.MustCompile(`(?m)^<!-- workline:main-findings [^\n]*-->[ \t\r]*$`)
	// releaseDryRun, the end of the part a release's dry run keeps in it,
	// alone there before main's first run.
	releaseDryRun = regexp.MustCompile(`(?m)^<!-- workline:release-dry-run-end [^\n]*-->[ \t\r]*$`)
)

// Tracking says whether an issue is one workline keeps for its own work —
// the role's old report, the weekly sample, a role's issue kept in place,
// a demotion of the merge policy, main's findings after a merge —: never
// refined, asked about, nor proposed on, nor listed among the backlog's
// (#429). A role's finding or an import is work, not tracking.
func Tracking(is forge.Issue, role string) bool {
	return is.Title == ReportTitle(role) || slices.Contains(trackingTitles, is.Title) || keptBy.MatchString(is.Body) ||
		mergeDemoted.MatchString(is.Body) || mainFindings.MatchString(is.Body) || releaseDryRun.MatchString(is.Body)
}

var openedKey = regexp.MustCompile(`(?m)^<!-- workline:(import|issue|opened-by)=[^\n]*-->[ \t\r]*$`)

// OpenedBy is the role that opened an issue on a finding of its own
// through Openings, or "".
func OpenedBy(body string) string {
	_, rest, ok := strings.Cut(body, "<!-- workline:opened-by=")
	if !ok {
		return ""
	}
	role, _, _ := strings.Cut(rest, " -->")
	return role
}

// Finding says whether an issue is a role's finding, opened through
// Openings with its `opened-by` marker on a line of its own: neither a
// person's issue nor an import (#2632).
func Finding(is forge.Issue) bool {
	return OpenedBy(is.Body) != "" && !ByPerson(is)
}

// FindingWait is how long a role's finding the product owner never read
// waits behind a person's new issues: past it, it is read before them,
// oldest first, so it is never left behind for ever (#2632).
const FindingWait = 7 * 24 * time.Hour

// FoundSince is when a role's finding was opened: the day its keeper's
// state was written, as Openings writes it on opening; false when no
// comment of it says when.
func FoundSince(notes []forge.Note) (time.Time, bool) {
	for _, n := range notes {
		if strings.Contains(n.Body, StateMarker(Keeper)) {
			return moment(n.Created)
		}
	}
	return time.Time{}, false
}

// CodeKey is the subject of a finding on a line of code: its file and the
// line as it reads, spaces aside. Two roles finding the same line get the
// same key; the line changed, it is another subject.
func CodeKey(path, line string) string {
	sum := sha256.Sum256([]byte(path + "\n" + squeeze(line)))
	return "issue=" + path + "#" + hex.EncodeToString(sum[:])[:8]
}

// TitleKey is the subject of a finding that names no code: its title,
// spaces and case aside.
func TitleKey(title string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(squeeze(title))))
	return "issue=title#" + hex.EncodeToString(sum[:])[:8]
}
