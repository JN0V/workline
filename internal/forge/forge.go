// Package forge applies what reaches a forge — comments, labels, issues,
// merge requests — on GitHub, GitLab, or a simulated forge for the tests. Every
// write is idempotent, so a run interrupted half-way can be resumed.
package forge

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/pathglob"
)

// Target is what a comment or a label goes on.
type Target struct {
	Kind string `json:"kind" yaml:"kind"` // "issue" or "merge-request"
	ID   int    `json:"id" yaml:"id"`
}

func (t Target) String() string { return fmt.Sprintf("%s #%d", t.Kind, t.ID) }

// NotPlanned, as Close's dup, closes an issue as not planned: a person's
// yes to the role's proposal that it is not worth doing.
const NotPlanned = -1

// Issue is what the line reads from a work item.
type Issue struct {
	ID        int      `json:"id"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Labels    []string `json:"labels"`
	Closed    bool     `json:"closed,omitempty"`
	Reason    string   `json:"reason,omitempty"`    // why it was closed, when the forge says: completed, not_planned, duplicate
	Milestone string   `json:"milestone,omitempty"` // the title of the milestone it is in, if any
	// MilestoneDue is its milestone's due date, YYYY-MM-DD, when it has
	// one: the backlog's order ranks milestones by it (Milestone).
	MilestoneDue string `json:"milestone-due,omitempty"`
	Author       string `json:"author,omitempty"`  // who opened it
	Insider      bool   `json:"insider,omitempty"` // its author is a person of the project (GitHub: owner, member, collaborator; GitLab: Planner or above); false when the forge does not say
	// BlockedBy are the issues it waits on in the forge's own relation
	// (GitHub's dependencies, GitLab's is_blocked_by), open or closed, as
	// Issues gives them; a line in its body says the rest (ADR-0028).
	BlockedBy []int `json:"blocked-by,omitempty"`
	// Children are its sub-issues in the forge's own relation (GitHub's
	// sub-issues, GitLab's tasks), open or closed, as Issues gives them; a
	// task list under "## Sub-issues" in its body says the rest (ADR-0029).
	Children []int `json:"children,omitempty"`
	// Fields are its values in the forge's single-select issue fields,
	// by the field's name — GitHub's Priority and Effort (ADR-0040) —, as
	// the token reads them: a value it may not see is absent.
	Fields map[string]string `json:"fields,omitempty"`
	// Weight is its GitLab weight, a whole number (Premium, Ultimate,
	// ADR-0040); nil when it has none, or the forge keeps none.
	Weight *int `json:"weight,omitempty"`
	// Assignees are the logins it is assigned to: a person's claim, which
	// keeps it from the developer (ADR-0054).
	Assignees []string `json:"assignees,omitempty"`
}

// Field is a single-select issue field of the forge (ADR-0040): its id,
// name and options, as its owner arranged them, and whether its values
// are public; GitHub's are an organisation's.
type Field struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Options []string `json:"options"`
	Public  bool     `json:"public,omitempty"`
}

// Fields is what a forge says of its issue fields: each single-select
// one; whether the repository is public; and, for a value visible to the
// organisation's members only, whether this token reads it — Blind says
// why not, "" when it does.
type Fields struct {
	List   []Field
	Public bool
	Blind  string
}

// IssueFields reads f's single-select issue fields; none, with no error,
// on a forge or a repository that has none (a GitHub user's).
func IssueFields(f any) (Fields, error) {
	if l, ok := f.(interface{ issueFields() (Fields, error) }); ok {
		return l.issueFields()
	}
	return Fields{}, nil
}

// SetField sets an issue's value in a single-select field, by the
// option's name; a forge without fields answers an error.
func SetField(f any, issue int, field Field, option string) error {
	if s, ok := f.(interface {
		setField(issue int, field Field, option string) error
	}); ok {
		return s.setField(issue, field, option)
	}
	return fmt.Errorf("this forge keeps no issue fields: %s not set on #%d", field.Name, issue)
}

// Weights says whether f keeps a weight on issues: GitLab Premium and
// Ultimate do, their issues' payloads carrying a `weight` key, Free's
// none (ADR-0040); false, with no error, on a forge that has none.
func Weights(f any) (bool, error) {
	if w, ok := f.(interface{ weights() (bool, error) }); ok {
		return w.weights()
	}
	return false, nil
}

// SetWeight sets an issue's weight, read back: a forge that keeps none,
// or does not keep the one sent, answers an error.
func SetWeight(f any, issue, weight int) error {
	if s, ok := f.(interface{ setWeight(issue, weight int) error }); ok {
		return s.setWeight(issue, weight)
	}
	return fmt.Errorf("this forge keeps no weight: none set on #%d", issue)
}

// Milestone is an open milestone: its title, and its due date when it has
// one, YYYY-MM-DD — what the backlog's order ranks milestones by first,
// the title after (docs/spec/backlog-acts.md, "Ordering").
type Milestone struct {
	Title string `json:"title"`
	Due   string `json:"due,omitempty"`
}

// Milestoned is a forge that lists an open milestone's issues, open and
// closed, and closes a milestone: the release candidate's (ADR-0060).
// GitHub, GitLab and the simulated forge.
type Milestoned interface {
	MilestoneIssues(title string) ([]Issue, error)
	CloseMilestone(title string) error
}

var _ = []Milestoned{&github{}, &gitlab{}, &Fake{}}

// Closer is what closed an issue, as the forge links it: a pull or merge
// request merged, or a commit, with its text — the evidence a parent's
// report quotes (ADR-0029).
type Closer struct {
	Kind string `json:"kind"`           // pull-request (a GitHub pull request, a GitLab merge request) or commit
	Ref  string `json:"ref"`            // how the forge names it: "#20", "!7", a short commit
	Text string `json:"text,omitempty"` // its title and description, or the commit's message
}

// ClosedPager is a forge that lists its closed issues a page at a time,
// the last updated first: a reader wanting the latest only stops paging
// (ADR-0064). GitHub, GitLab and the simulated forge are; the others are
// read whole (AllIssues).
type ClosedPager interface {
	// ClosedPage lists page n, from 1, of the closed issues, merge
	// requests left out, the last updated first; more says a page follows.
	ClosedPage(n int) (issues []Issue, more bool, err error)
}

// ClosedPageSize is how many issues a page of ClosedPage holds at most.
const ClosedPageSize = 100

// Note is a comment with who wrote it: what a reply decides counts only
// from the right people (ADR-0021).
type Note struct {
	Body    string `json:"body"`
	Author  string `json:"author,omitempty"`  // who wrote it; "" when the forge does not say
	Insider bool   `json:"insider,omitempty"` // its author is a person of the project, as Issue.Insider
	Bot     bool   `json:"bot,omitempty"`     // its author is a bot: a token's user, an app
	Created string `json:"created,omitempty"` // when it was written, RFC 3339 or YYYY-MM-DD; "" when the forge does not say
	// ID is the forge's own id of the comment, to put a reaction on it
	// (React); "" when the forge does not say.
	ID string `json:"id,omitempty"`
	// App is the GitHub App that wrote it, by its id; "" when none did,
	// or the forge does not say. Own is the local forge's word that
	// workline wrote it, its mark on it: the other forges tell by its
	// author (OwnAccount).
	App string `json:"app,omitempty"`
	Own bool   `json:"own,omitempty"`
	// Editor is who last edited it, when not its author: a record read
	// from it could hold what they wrote (ADR-0051, cut 5); "" when none
	// did, or the forge does not say.
	Editor string `json:"editor,omitempty"`
}

// LabelEvent is a label set on an issue, or taken off, with who did it
// and when (ADR-0038): Author, Insider and Bot as a Note's; Created, when.
type LabelEvent struct {
	Label string `json:"label"`
	Added bool   `json:"added,omitempty"` // set; false: taken off
	// Writer: who did it may push and merge — GitHub's write, maintain or
	// admin; GitLab's Developer or above —, the merge policy's yes
	// (ADR-0042); Insider, a person of the project, is wider on GitLab.
	Writer bool `json:"writer,omitempty"`
	Note
}

// Eyes is the reaction the role puts on a comment it read: 👀, as the
// forges name it.
const Eyes = "eyes"

// Trail is what a forge says of an open issue since it got a label: when
// it last got it, and the pull or merge requests and commits that name
// the issue, each with when — what started it, or nothing (ADR-0031).
type Trail struct {
	Labeled string `json:"labeled,omitempty"` // when it last got the label, RFC 3339 or YYYY-MM-DD; "" when the forge does not say
	Links   []Link `json:"links,omitempty"`
	// Accepted: when it last got a person's yes, workline:accepted, read
	// in the same call; "" when it has none, or the forge does not say.
	Accepted string `json:"accepted,omitempty"`
}

// AcceptedLabels are a person's yes, in both spellings (the backlog's).
var AcceptedLabels = []string{"workline:accepted", "workline::accepted"}

// Link is a pull or merge request, or a commit, naming an issue.
type Link struct {
	Kind string `json:"kind"`         // pull-request (a GitHub pull request, a GitLab merge request) or commit
	Ref  string `json:"ref"`          // how the forge names it: "#20", "!7", a short commit
	At   string `json:"at,omitempty"` // when it named the issue, RFC 3339 or YYYY-MM-DD
}

// Bodies is the text of each note, in order.
func Bodies(notes []Note) []string {
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		out = append(out, n.Body)
	}
	return out
}

// Forge is what the engine needs from one.
type Forge interface {
	Issue(id int) (*Issue, error)
	// Comment posts body on t unless a comment carrying marker is already there.
	Comment(t Target, body, marker string) error
	// Sticky keeps one comment carrying marker on t, edited to body on each
	// run instead of a new one each time; with create false, it only edits
	// one already there.
	Sticky(t Target, body, marker string, create bool) error
	// Label adds and removes labels; adding one already there changes nothing.
	Label(t Target, add, remove []string) error
	// OpenIssue creates an issue, or comments on an open one with the same title.
	OpenIssue(title, body, marker string) (int, error)
	// KeepIssue rewrites the body of the open issue with this title, or opens
	// it when there is none and create is true: one issue, kept in place.
	KeepIssue(title, body string, create bool) (int, error)
	// OpenMergeRequest opens a merge request from branch into base, a
	// draft when draft is true, or updates the title and body of the one
	// already open from branch, its draft state as it is.
	OpenMergeRequest(branch, base, title, body string, draft bool) (int, error)
	// OpenMergeRequests lists the branches of the open merge requests whose
	// branch starts with prefix, sorted.
	OpenMergeRequests(prefix string) ([]string, error)
	// CloseMergeRequest closes the open merge request from branch, saying
	// why in a comment carrying marker, posted once; with none open from
	// branch, it changes nothing. The branch stays.
	CloseMergeRequest(branch, body, marker string) error
	// MergeRequest says where a merge request comes from and goes.
	MergeRequest(id int) (MergeRequest, error)
	// ListMergeRequests lists the open merge requests, by number, each with
	// where it comes from and goes, and who opened it: what `workline
	// follow` needs to merge a base into a person's (ADR-0041).
	ListMergeRequests() ([]MergeRequest, error)
}

// Backlog is what a role acting on a project's issues needs from its forge
// (docs/spec/backlog-acts.md). Every forge workline speaks has it.
type Backlog interface {
	// Issues lists the open issues, merge requests left out, by number,
	// each with the issues it waits on in the forge's own relation.
	Issues() ([]Issue, error)
	// AllIssues lists the issues open and closed, merge requests left out,
	// by number: a subject a role found is looked for in both (OpenOnce).
	AllIssues() ([]Issue, error)
	// Comments lists the comments on t, oldest first.
	Comments(t Target) ([]string, error)
	// Notes lists the comments on t with their authors, oldest first, as
	// Comments does; with ErrAuthorsUnknown, they are read, none taken for
	// a person of the project.
	Notes(t Target) ([]Note, error)
	// Close closes an issue: as a duplicate of dup when dup > 0, as not
	// planned when dup is NotPlanned (a forge that keeps no reason closes
	// it), else as completed. Closing one already closed changes nothing.
	Close(id, dup int) error
	// Milestones lists the open milestones, with their due dates.
	Milestones() ([]Milestone, error)
	// SetMilestone puts an issue in the open milestone with this title,
	// creating it when there is none.
	SetMilestone(id int, title string) error
	// SetBody rewrites an issue's body.
	SetBody(id int, body string) error
	// SetTitle renames an issue.
	SetTitle(id int, title string) error
	// AddSubIssue makes child a sub-issue of parent where the forge has
	// sub-issues, and says so; false on a forge that has none, the child
	// then listed in the parent's body by the caller. Adding one already
	// there changes nothing.
	AddSubIssue(parent, child int) (bool, error)
	// AddBlocker records that id waits on blocker in the forge's own
	// relation, and says so; false on a forge that has none — the caller
	// then writes a line in the body (ADR-0028). Adding one already there
	// changes nothing.
	AddBlocker(id, blocker int) (bool, error)
	// RemoveBlocker takes blocker off what id waits on in the forge's own
	// relation; one not there, or a forge without the relation, changes
	// nothing. Only the role's own links are taken off (ADR-0028).
	RemoveBlocker(id, blocker int) error
	// Closers lists what closed an issue, as the forge links it: the pull
	// or merge request, or the commit; nil when the forge does not say.
	Closers(id int) ([]Closer, error)
	// Trail says when an open issue last got a label, and what pull or
	// merge requests and commits name it; an empty Labeled when the
	// forge does not say (ADR-0031).
	Trail(id int, label string) (Trail, error)
	// EnsureLabel creates a label when the project has none of that name,
	// so a person finds it in the forge's list to set.
	EnsureLabel(name, color, description string) error
	// LabelEvents lists the labels set on an issue and taken off, oldest
	// first, with who did each and when; nil when the forge does not say
	// (ADR-0038).
	LabelEvents(id int) ([]LabelEvent, error)
	// React puts a reaction (Eyes) on a comment of an issue, by the note's
	// ID; one there already changes nothing, nor does a forge without
	// reactions (ADR-0038).
	React(id int, note, emoji string) error
}

// ScopedLabels says whether f's labels are scoped, `key::value`, as
// GitLab's: the product owner's own labels are named so there (ADR-0038).
func ScopedLabels(f any) bool {
	s, ok := f.(interface{ scopedLabels() bool })
	return ok && s.scopedLabels()
}

// ProjectLabels lists the names of f's labels — a project's, and those
// its groups give it —, where ADR-0040's detection finds the families an
// axis is kept in. A forge that does not list them answers the labels on
// the open issues given.
func ProjectLabels(f any, open []Issue) ([]string, error) {
	if l, ok := f.(interface{ projectLabels() ([]string, error) }); ok {
		return l.projectLabels()
	}
	var out []string
	for _, is := range open {
		for _, l := range is.Labels {
			if !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	return out, nil
}

// EnsureRankedLabel creates a label as EnsureLabel does, ranked where the
// forge ranks labels — GitLab's prioritized labels, its "Label priority"
// sort listing rank 1 first (ADR-0040) —; unranked elsewhere, or for a
// rank of 0. A label there already is left as it is.
func EnsureRankedLabel(b Backlog, name, color, description string, rank int) error {
	if r, ok := b.(interface {
		ensureRanked(name, color, description string, rank int) error
	}); ok && rank > 0 {
		return r.ensureRanked(name, color, description, rank)
	}
	return b.EnsureLabel(name, color, description)
}

// LabelFilter is the address of f's open issues bearing label, a person's
// saved filter; "" when the forge has no such page.
func LabelFilter(f any, label string) string {
	if l, ok := f.(interface{ labelFilter(string) string }); ok {
		return l.labelFilter(label)
	}
	return ""
}

// IssuePages is the address of f's issues, an issue's number after it
// making its page: the job's summary links each issue it names
// (ADR-0038); "" when the forge has no such page.
func IssuePages(f any) string {
	if l, ok := f.(interface{ issuePages() string }); ok {
		return l.issuePages()
	}
	return ""
}

// CommentLink is the address of a comment on an issue, by the forge's id
// of it (Note.ID): the product owner's comment on the issue links to the
// question it asked there; "" when the forge has no such address.
func CommentLink(f any, issue int, id string) string {
	l, ok := f.(interface{ commentAnchor(string) string })
	if !ok || id == "" {
		return ""
	}
	pages := IssuePages(f)
	if pages == "" {
		return ""
	}
	return fmt.Sprintf("%s%d%s", pages, issue, l.commentAnchor(id))
}

// FilePages is the address of f's files on the default branch, a file's
// path after it making its page: the product owner links the decisions and
// docs its drafts cite; "" when the forge has no such page.
func FilePages(f any) string {
	if l, ok := f.(interface{ filePages() string }); ok {
		return l.filePages()
	}
	return ""
}

// MergeRequest is where a merge request comes from and where it goes.
type MergeRequest struct {
	ID     int    // its number; 0 when the forge does not say
	Branch string // the branch it comes from
	Base   string // the branch it goes into; "" when the forge does not say
	Here   bool   // the branch lives in this repository, not in a fork
	Title  string // what its author calls it
	Body   string // what its author says of it: testimony for a review (ADR-0020)
	Author string // who opened it; "" when the forge does not say
	Bot    bool   // opened by a bot: an app, a token's user
	// Head is the ref this repository keeps its head under, for one from a
	// fork (GitHub's refs/pull/<n>/head); "" when the forge keeps none.
	Head string
	// Labels, Draft and AutoMerge are what ListMergeRequests reads of it
	// for the merge policy (ADR-0042): its labels, whether it is a draft,
	// whether the forge's auto-merge is on.
	Labels    []string
	Draft     bool
	AutoMerge bool
	// MergedAs and MergedAt are what MergedSince reads of one merged: the
	// commit it became on its base — the squash, the merge commit, the last
	// rebased — and when, RFC 3339.
	MergedAs string
	MergedAt string
	// HeadSHA is the commit its head was at when it merged, as MergedSince
	// reads it: where workline/accepted was set; "" when the forge does
	// not say.
	HeadSHA string
}

// Squash is how a merge request lands on its base when the forge squashes
// it (ADR-0051): its title, or its one commit's subject, becomes the
// subject of a commit on the base, Suffix after it.
type Squash struct {
	On bool `json:"on"` // the forge's settings let it squash the merge request
	// Only: the forge lands a merge request by squash and no other way, its
	// message quoting none of the branch's commits: they never reach the
	// base, only the squash's subject.
	Only bool `json:"only,omitempty"`
	// LoneCommit: with one commit, the squash takes that commit's subject,
	// not the title (GitHub's "default to commit or pull request title").
	LoneCommit bool   `json:"lone-commit,omitempty"`
	Suffix     string `json:"suffix,omitempty"` // what the forge adds: GitHub's " (#N)"
}

// TitleMax is the longest title workline gives a merge request it opens:
// a squash lands it on the base with the forge's " (#N)", within the
// committer's 72, room left for a number of five digits (ADR-0051).
const TitleMax = 72 - len(" (#NNNNN)")

// Squasher is a forge that says how it would squash a merge request.
type Squasher interface {
	Squash(id int) (Squash, error)
}

// Readied is a forge that marks a draft merge request ready for review:
// the developer's Draft once every project check at its head is green
// (#969). One ready already is left as it is.
type Readied interface {
	MarkReady(id int) error
}

// GitHub, GitLab, the local and the simulated forge mark a draft ready.
var _ = []Readied{&github{}, &gitlab{}, &Local{}, &Fake{}}

// Retitled is a forge that renames a merge request: the developer's, when
// a round changes the type of what it ships (#2208). A draft stays one.
type Retitled interface {
	RetitleMergeRequest(id int, title string) error
}

var _ = []Retitled{&github{}, &gitlab{}, &Local{}, &Fake{}}

// Described is a forge that rewrites a merge request's description: the
// developer's, at each round's end, so it says what is true at its head
// (#2572). Its live description is MergeRequest's Body.
type Described interface {
	DescribeMergeRequest(id int, body string) error
}

var _ = []Described{&github{}, &gitlab{}, &Local{}, &Fake{}}

// Reaction is a reaction a person put on a comment: its emoji, as GitHub
// names it (+1, -1; GitLab's thumbsup and thumbsdown read so), and who.
type Reaction struct {
	Emoji  string `json:"emoji"`
	Author string `json:"author"`
	// Writer: who gave it may push and merge — GitHub's write, maintain
	// or admin; GitLab's Developer or above.
	Writer bool `json:"writer,omitempty"`
	Bot    bool `json:"bot,omitempty"`
}

// Reacted is a forge that says the reactions on an issue's comment: the
// maintainer's agreement with a week of the sample is one (ADR-0046).
type Reacted interface {
	// Reactions lists the reactions on an issue's comment, by the
	// comment's id (Note.ID).
	Reactions(issue int, note string) ([]Reaction, error)
}

// Merged is a forge that lists the merge requests merged: the weekly
// sample reads each one's head, which a squash leaves off the base, and
// the reviewer's summary on it (ADR-0046). GitHub, GitLab and the
// simulated forge list them.
type Merged interface {
	// MergedSince lists the merge requests merged at since or after, by
	// number, each with the commit it became and the ref its head is kept
	// under.
	MergedSince(since time.Time) ([]MergeRequest, error)
}

// Renewer is a forge that posts a sticky comment anew, last on its issue,
// and deletes the ones carrying its marker before: a new comment mails
// whoever follows the issue, an edit nobody (ADR-0038, amended). The new
// one is posted first, so the state is never lost between the two; one
// the token may not delete (GitLab: another user's note) is left, and the
// last carrying the marker is the one read.
type Renewer interface {
	Renew(t Target, body, marker string) error
}

// GitHub, GitLab and the simulated forge renew a comment; the others edit
// it in place.
var _ = []Renewer{&github{}, &gitlab{}, &Fake{}}

// Edited is a forge that keeps an issue's earlier bodies, GitHub's edit
// history: the weekly sample reads there the text the product owner read,
// once the body changed since (ADR-0046). GitLab's API keeps none.
type Edited interface {
	// Versions lists the bodies an issue had, newest first, as its edit
	// history keeps them; none when it was never edited.
	Versions(id int) ([]string, error)
}

// botBranches are the branches of the merge requests the dependency bots
// open, which rebuild them themselves, and stop once someone else
// commits: left to them whoever their token's user is (ADR-0041).
var botBranches = []string{"dependabot/**", "renovate/**"}

// ByBot says whether a merge request is a bot's: opened by one, or from a
// dependency bot's branch.
func (m MergeRequest) ByBot() bool {
	return m.Bot || pathglob.Any(botBranches, m.Branch)
}

// ErrUnreachable marks a forge that did not answer: the run is blocked by
// something outside the role.
var ErrUnreachable = errors.New("forge unreachable")

// ErrCut marks a list a guard against a runaway read stopped before its
// end: its words say how many were read, and that the rest was not.
// What was read is given with it.
var ErrCut = errors.New("a read stopped before the end of its list")

// cut is ErrCut, having read n what.
func cut(n int, what string) error {
	return fmt.Errorf("%w: %d %s read, then the guard against a runaway read stopped it: the rest was not read", ErrCut, n, what)
}

// ErrAuthorsUnknown marks comments read without knowing which authors are
// of the project: on GitLab, a token that may not list the project's
// members, as the job's own (#552). Notes returns the comments with it,
// each author kept, a bot told by its name, none taken for a person of
// the project. A caller that acts on a person's word fails on it, as
// before; one that can do with a bot's reads them, and says so.
var ErrAuthorsUnknown = errors.New("who is of the project could not be read")

// Open returns the forge named by spec: "github", "gitlab", "local" (kept in
// the clone), "fake:<file>", or "" / "none" for no forge: what needs one is
// refused, and says so. "cmd:<command>", the forge plugged by a command, is
// gone (ADR-0078 §10): it is refused with what to use instead.
func Open(spec, repo string) (Forge, error) {
	switch {
	case spec == "" || spec == "none":
		return nil, nil
	case spec == "github":
		return &github{repo: repo}, nil
	case spec == "gitlab":
		return &gitlab{repo: repo}, nil
	case spec == "local":
		return &Local{Repo: repo}, nil
	case strings.HasPrefix(spec, "cmd:"):
		return nil, fmt.Errorf("forge %q: the forge plugged by a command was removed; set `forge:` to github, gitlab or local (kept in this clone), or none", spec)
	case strings.HasPrefix(spec, "fake:"):
		return &Fake{Path: strings.TrimPrefix(spec, "fake:"), Repo: repo}, nil
	}
	return nil, fmt.Errorf("unknown forge %q (github, gitlab, local, fake:<file>, none)", spec)
}

// Missing says what to do when a write needs a forge and the project has none.
const Missing = "set `forge:` in .workline/config.yaml or pass --forge: github, gitlab, or `forge: local` to keep it in this clone"

// KeepsBranches says whether f's merge requests come from local branches:
// nothing is pushed to a remote, nor fetched from one.
func KeepsBranches(f Forge) bool {
	_, ok := f.(interface{ keepsBranches() })
	return ok
}

// Marker is the hidden text that makes a comment findable again.
func Marker(key string) string { return "<!-- workline:" + key + " -->" }

// Unmarked is a text quoted into a comment, a check's log for one, with
// every hidden mark it holds broken by a zero-width space: shown the same,
// never found as a mark. A log of workline's own tests quotes its marks,
// and a reader would take the quote for the line's record or a role's
// state, or edit the comment as its own (#925). Unmarked twice, a text
// stays the same.
func Unmarked(text string) string { return strings.ReplaceAll(text, "<!--", "<!-\u200b-") }

// Every forge workline speaks keeps a backlog; GitHub, GitLab and the
// simulated forge take comments on a merge request's lines, and list the
// merge requests merged; GitHub and the simulated forge keep an issue's
// earlier bodies.
var (
	_ = []Backlog{&github{}, &gitlab{}, &Local{}, &Fake{}}
	_ = []LineReviewer{&github{}, &gitlab{}, &Fake{}}
	_ = []Merged{&github{}, &gitlab{}, &Fake{}}
	_ = []Reacted{&github{}, &gitlab{}, &Fake{}}
	_ = []Edited{&github{}, &Fake{}}
)
