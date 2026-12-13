package devmark

import (
	"fmt"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// The merge of the developer's pull request (ADR-0054, step 7): at
// `normal`, only a fix merges by the policy, once every gate passes and
// its bug was reproduced, by the tester's test red on the base
// (ADR-0060); a feature or a task waits for a person's yes (#937). The
// kind is its issue's, as the forge's labels say it (ADR-0039), never
// the agent's say.

// IssueKind is the kind its labels give an issue, and the label that
// told it (record.KindOf): a feature over a fix over a task, on the safe
// side; "" when none says it.
func IssueKind(labels []string) (kind, label string) {
	k, l := record.KindOf(labels)
	switch k {
	case record.KindBug:
		return KindFix, l
	case record.KindFeature:
		return KindFeature, l
	case record.KindTask:
		return KindTask, l
	}
	return "", ""
}

// Merge is what the merge policy reads of a developer's pull request.
type Merge struct {
	Issue int    // the issue its record names
	Kind  string // the issue's kind; "" when no label says it
	Label string // the label that told the kind
	// Open are the reviewer's findings on it that block, or warn and are
	// Important, as its comment says them now: a nit holds nothing.
	Open []string
	// Why it is not read as the developer's, or not whole: "" when it is.
	Why string
	// Reproduced: its code starts from the tester's Draft, whose
	// acceptance tests the tester proved red on the base before opening it
	// (ADR-0055): a bug shown before it is fixed (ADR-0060). The record
	// names the Draft's commit and its tests; the branch's commits say
	// the rest (the merge policy checks one is the tester's).
	Reproduced bool
	// Milestone is the issue's milestone, "" for none: a feature merging
	// at `enterprising` goes into one, its release candidate (ADR-0060).
	Milestone string
	// ReviewedAt is the head the reviewer's summary comment names, its
	// verdict's (forge.At); "" when no summary, or one naming none.
	ReviewedAt string
	// Owed: that summary holds its rules only, every lens still owed: no
	// lens read the change yet.
	Owed bool
	// Summary is that comment, its record in it: what the reviewer read,
	// by commit and patch id, for a head rebased since (#1254).
	Summary string
	// Kept is the head on which the judge said a task keeps the
	// behaviour, as that summary says it; "" when none did.
	Kept string
}

// Unreviewed says why no reviewer's verdict reads head, the pull
// request's: none on it, one on another commit, or one whose lenses are
// still owed; "" when the reviewer read head. With the developer's files
// no longer fenced by the Scope, the review is what reads a file beyond
// it: no change merges unread (ADR-0065, change 2).
func (m Merge) Unreviewed(head string) string {
	return m.Review().Unreviewed(head)
}

// Review is what the reviewer's summary on the pull request says, as
// ReadMerge read it.
func (m Merge) Review() Review {
	return Review{Open: m.Open, ReviewedAt: m.ReviewedAt, Owed: m.Owed, Summary: m.Summary, Kept: m.Kept}
}

// Review is what the merge policy reads of the reviewer's summary on a
// pull request, workline's own comment: the findings it holds open, the
// head it names, whether its lenses are still owed, the comment itself.
type Review struct {
	Open       []string // findings that block, or warn and are Important
	ReviewedAt string   // the head its verdict names; "" none
	Owed       bool     // its rules only, every lens still owed
	Summary    string   // the comment, its record in it
	Kept       string   // the head a judge said a task keeps the behaviour on
	// Why it cannot be read: edited by another, or a record that does
	// not parse; "" when it can, or when there is none.
	Why string
}

// ReadReview reads the reviewer's summary among a pull request's
// comments workline kept: never read as no finding open when it cannot
// be read (#705); the lenses that warn, read apart, hold nothing.
func ReadReview(kept forge.Kept) Review {
	var r Review
	for _, marker := range ReviewerMarkers {
		c, whole := kept.Last(marker)
		switch {
		case c == "":
			continue
		case !whole:
			return Review{Why: "the reviewer's comment on it was edited by another: its findings cannot be read"}
		}
		if why := RecordUnread(c); why != "" {
			return Review{Why: "the reviewer's findings on it cannot be read: " + why}
		}
		if marker != ReviewerMarkers[0] {
			continue // the lenses that warn, read apart: never the verdict, never a hold
		}
		asked, _ := ReviewRows(c)
		for _, x := range asked {
			r.Open = append(r.Open, fmt.Sprintf("%s %s `%s`: %s", x.Holds, x.Lens, x.Where, x.Text))
		}
		if at := ReviewerAt.FindStringSubmatch(c); at != nil {
			r.ReviewedAt = at[1]
		}
		if k := ReviewerKept.FindStringSubmatch(c); k != nil && k[1] == k[2] {
			r.Kept = k[1]
		}
		r.Owed, r.Summary = ReviewerOwed.MatchString(c), c
	}
	return r
}

// Unreviewed says why no reviewer's verdict reads head, "" when it does.
func (r Review) Unreviewed(head string) string {
	switch {
	case r.ReviewedAt == "":
		return "no reviewer's verdict is on it"
	case r.ReviewedAt != head:
		return fmt.Sprintf("the reviewer's verdict is on %s, not on its head %s", ShortSHA(r.ReviewedAt), ShortSHA(head))
	case r.Owed:
		return fmt.Sprintf("the reviewer's lenses have not read its head %s yet: only its rules ran", ShortSHA(head))
	}
	return ""
}

// WaitsForAYes says its kind waits for a person's yes: a feature or a
// task, at `enterprising` a yes on its milestone's release candidate.
// Only a fix merges alone (ADR-0060, #937).
// A task merges alone too where the project lets it, once it shows no
// behaviour changed (the engine's code.go).
func (m Merge) WaitsForAYes() bool {
	return m.Kind == KindFeature || m.Kind == KindTask
}

// Says says the pull request for a person: whose code, for which issue,
// of which kind and why.
func (m Merge) Says() string {
	if m.Kind == "" {
		return fmt.Sprintf("the developer's code for #%d, of no kind its labels say", m.Issue)
	}
	return fmt.Sprintf("the developer's code for #%d, a %s: its issue labelled `%s`", m.Issue, m.Kind, m.Label)
}

// ReadMerge reads a developer's pull request for the merge: its record,
// workline's own comment on it, the issue it names and that issue's kind,
// and the reviewer's findings still open on it.
func ReadMerge(f forge.Forge, mr forge.MergeRequest) (Merge, error) {
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		return Merge{}, err
	}
	body, whole := kept.Last(forge.Marker("sticky=developer/" + RecordKey))
	a, read := ReadAct(body)
	switch {
	case !whole || !read || a.Act != "code":
		return Merge{Why: "the developer's record on it, workline's own comment, cannot be read"}, nil
	case a.Issue == 0 || a.Issue != BranchIssue(mr.Branch):
		return Merge{Why: fmt.Sprintf("the developer's record on it names #%d, not its branch's issue", a.Issue)}, nil
	case a.Handed:
		return Merge{Issue: a.Issue, Why: "the developer handed it to a person past its last review round"}, nil
	}
	m := Merge{Issue: a.Issue, Reproduced: a.From != "" && len(a.Acceptance) > 0}
	is, err := f.Issue(a.Issue)
	if err != nil {
		// One pull request's issue gone, or unreadable, holds that one
		// only: the follow run goes on with the others.
		m.Why = fmt.Sprintf("#%d, the issue it closes, cannot be read: %v", a.Issue, err)
		return m, nil
	}
	m.Kind, m.Label = IssueKind(is.Labels)
	m.Milestone = is.Milestone
	r := ReadReview(kept)
	if r.Why != "" {
		m.Why = r.Why
		return m, nil
	}
	m.Open, m.ReviewedAt, m.Owed, m.Summary, m.Kept = r.Open, r.ReviewedAt, r.Owed, r.Summary, r.Kept
	return m, nil
}

// MergeSaid is how the merge policy decided on a developer's pull request,
// from workline's own record on it, for the auditor (ADR-0046): merged
// with no person's yes, its kind and why, or held for one; "" when the
// policy left no record: a person's yes then.
func MergeSaid(f forge.Forge, id int) (string, error) {
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: id})
	if err != nil {
		return "", err
	}
	for _, marker := range []string{"merged-alone=code", "merge-alone=code", "merge-waits=" + KindFeature, "merge-waits=" + KindTask, "merge-waits=" + Unreproduced, "merge-waits=" + Unreviewed, "merge-waits=findings"} {
		if body, whole := kept.Last(forge.Marker(marker)); body != "" && whole {
			said, _, _ := strings.Cut(body, "\n")
			return strings.TrimSpace(said), nil
		}
	}
	return "", nil
}

// WaitsSaid opens the comment that says a developer's pull request waits
// for a person's yes (merge-waits=feature or task); FreedSaid is what that
// comment adds once nothing else is left on it: no reviewer finding open
// (#2589).
const (
	WaitsSaid = "**Waiting for a person's yes**"
	FreedSaid = "**Its files are free meanwhile**: while it waits only for a person's yes, every check on its head green and no reviewer's finding open, it holds none of its files: other issues may be built on its files meanwhile. The one that merges second has its base merged in first by the merge round, and merges only green. A check red, a reviewer's finding open or a person's comment on it holds its files again from the developer's next pick."
)

// WaitsOnlyForAYes says the developer's pull request mr waits for nothing
// but a person's yes (#2589): its "Waiting for a person's yes" comment,
// a feature's or a task's, is workline's own and its last word on it, no
// person commented since but those its developer's record lists as heard,
// answered in a round (#2670), no reviewer's finding is open on it, and every
// check on its branch's tip is green. Such a request holds none of its
// files: the issues beside it are built meanwhile, and the one merging
// second has the base merged in by the merge round, which merges a role's
// pull request behind its base with that base before it merges, a
// conflict settled as any other (docs/adr/0067-a-role-request-behind-main-
// merges-main-in.md, built in internal/engine/merge.go). Anything
// not read, or read otherwise, holds them as before: false.
func WaitsOnlyForAYes(f forge.Forge, mr forge.MergeRequest) bool {
	if f == nil || mr.ID == 0 || mr.Draft || !strings.HasPrefix(mr.Branch, Branch) {
		return false
	}
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		return false
	}
	// The comments of a person the developer answered in a round, its
	// record's heard list: those hold its files no more (#2670).
	var heard []string
	if body, whole := kept.Last(forge.Marker("sticky=developer/" + RecordKey)); whole {
		if a, read := ReadAct(body); read && a.Act == "code" {
			heard = a.Heard
		}
	}
	waits := ""
	for _, kind := range []string{KindFeature, KindTask} {
		marker := forge.Marker("merge-waits=" + kind)
		if body, whole := kept.Last(marker); body != "" {
			if !whole || kept.PersonSince(marker, heard...) {
				return false
			}
			waits = body
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(waits), WaitsSaid) {
		return false // none, or one the line edited since: its head blocked
	}
	if c, whole := kept.Last(ReviewerMarkers[0]); c != "" {
		if asked, _ := ReviewRows(c); !whole || RecordUnread(c) != "" || len(asked) > 0 {
			return false
		}
	}
	return TipGreen(f, mr.Branch)
}

// TipGreen says every check on branch's tip is green, as the forge reads
// it: the checks' half of WaitsOnlyForAYes, which the waiting comment
// reads too before it says the files are free (#2589). Not read: false.
func TipGreen(f forge.Forge, branch string) bool {
	r, ok := f.(forge.Releasing)
	if !ok {
		return false
	}
	tip, err := r.Tip(branch)
	return err == nil && tip.State == "success" && len(tip.Failing) == 0 && len(tip.Pending) == 0
}

// Holding are mrs less those that wait only for a person's yes
// (WaitsOnlyForAYes): the merge requests whose changed files hold the
// issues beside them back (#2589).
func Holding(f forge.Forge, mrs []forge.MergeRequest) []forge.MergeRequest {
	var out []forge.MergeRequest
	for _, m := range mrs {
		if !WaitsOnlyForAYes(f, m) {
			out = append(out, m)
		}
	}
	return out
}
