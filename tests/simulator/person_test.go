package simulator

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
)

// personAnswer is the person's answer to a question.
const personAnswer = "The first one, as the title says."

// owner is the scripted person: the project's, who may push and merge.
const owner = "JN0V"

// person is how the scripted person answers what the line puts to
// them on an issue: after late ticks of waiting, or never (silent). A
// pull request's yes comes at once, whatever they are. A seed draws one
// (personOf); a trace with no seed has one who answers at once, unless
// its case is the person who never comes.
type person struct {
	late   int
	silent bool
}

func (p person) String() string {
	if p.silent {
		return "silent"
	}
	return strconv.Itoa(p.late)
}

// parsePerson reads what String writes.
func parsePerson(v string) person {
	if v == "silent" {
		return person{silent: true}
	}
	n, _ := strconv.Atoi(v)
	return person{late: n}
}

// personOf draws a seeded run's person from its seed, apart from its
// script's outcomes: at once, a tick or two late, or silent, one in four
// each.
func personOf(seed int64) person {
	switch n := rand.New(rand.NewSource(^seed)).Intn(4); n {
	case 3:
		return person{silent: true}
	default:
		return person{late: n}
	}
}

// between is what happens between two ticks, at: the person, then the
// project's merge path as CI runs it — the merge request's line judges
// its head and keeps its verdict, `workline follow` weighs the yes and
// the verdict under the project's merge policy and turns auto-merge on —,
// then the forge merges what auto-merge is on for. It returns what each
// did, for the log.
func (w *world) between(t *testing.T, at time.Time, waits map[int]string) []string {
	did := w.person(t, at.Add(-period/4), waits)
	did = append(did, w.follow(t, at)...)
	return append(did, w.forgeMerges(t, at)...)
}

// person is the scripted person on the forge, at at: the course to V1
// wants one issue carried to a merge on a scripted label (phase 3 of
// docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md).
// Each open pull request out of draft that closes an issue (`Closes #n`)
// gets their yes, the label `workline:accepted`, at once whatever the
// draw: one whose issue is blocked waits, its round not over. On an issue, they answer what the
// line puts to a person, once it has waited late ticks — never when
// silent: the product owner's question to the reporter, a comment; its
// drafts, all the issue lacks, their yes, `workline:accepted`; the
// line's word that the issue waits on its reporter (waits, the tick's),
// a comment, once a wait. A blocked issue is left as it is.
func (w *world) person(t *testing.T, at time.Time, waits map[int]string) []string {
	s := w.state(t)
	var did []string
	for i := range s.MergeRequests {
		mr := &s.MergeRequests[i]
		if mr.Closed || mr.Draft || mr.Branch == "" || slices.ContainsFunc(mr.Labels, isAccepted) || !w.closesReady(s, *mr) {
			continue
		}
		yes(mr, at)
		did = append(did, fmt.Sprintf("!%d accepted", mr.ID))
	}
	f := &forge.Fake{Path: w.forge, Repo: w.repo}
	for i := range s.Issues {
		is := &s.Issues[i]
		if is.Closed || w.who.silent {
			continue
		}
		asked, drafts := w.putToAPerson(t, f, is.ID)
		// A wait answered once is answered again only once the product
		// owner read the issue since: the line asks it again.
		wait := waits[is.ID] + "\x00" + strconv.Itoa(w.reads(is.ID))
		reporter := waits[is.ID] != "" && w.told[is.ID] != wait && !slices.Contains(is.Labels, "workline:blocked")
		if !asked && !drafts && !reporter {
			delete(w.waited, is.ID)
			continue
		}
		if w.waited[is.ID] < w.who.late {
			w.waited[is.ID]++
			continue
		}
		delete(w.waited, is.ID)
		switch {
		case asked, !drafts && reporter:
			author := cmp.Or(is.Author, owner)
			is.Comments = append(is.Comments, forge.FakeComment{Body: personAnswer, Author: author, Insider: true,
				Created: at.Format(time.RFC3339)})
			did = append(did, fmt.Sprintf("#%d answered", is.ID))
			if reporter {
				w.told[is.ID] = wait
			}
		case drafts:
			yes(is, at)
			if is.Labeled == nil {
				is.Labeled = map[string]string{}
			}
			is.Labeled[forge.AcceptedLabels[0]] = at.Format(time.RFC3339)
			did = append(did, fmt.Sprintf("#%d accepted", is.ID))
		}
	}
	if len(did) > 0 {
		w.save(t, s)
	}
	return did
}

// reporterWaits are the issues a tick's runs said wait on their
// reporter (state-waits), each with what the line said: what the
// scripted person, its reporter, answers in a comment.
func reporterWaits(runs ...*states.Result) map[int]string {
	waits := map[int]string{}
	for _, r := range runs {
		if r == nil {
			continue
		}
		for _, f := range r.Findings {
			if id, err := strconv.Atoi(strings.TrimPrefix(f.Where, "#")); err == nil && f.Rule == "state-waits" && strings.HasPrefix(f.Message, "waits on its reporter") {
				waits[id] = f.Message
			}
		}
	}
	return waits
}

// reads counts the product owner's calls on issue id so far.
func (w *world) reads(id int) int {
	n := 0
	for _, c := range w.agent.calls {
		if c.Role == "product-owner" && c.Issue == id {
			n++
		}
	}
	return n
}

// yes is the person's label `workline:accepted` on it, at.
func yes(it *forge.FakeItem, at time.Time) {
	it.Labels = append(it.Labels, forge.AcceptedLabels[0])
	it.LabelEvents = append(it.LabelEvents, forge.LabelEvent{Label: forge.AcceptedLabels[0], Added: true, Writer: true,
		Note: forge.Note{Author: owner, Insider: true, Created: at.Format(time.RFC3339)}})
}

// putToAPerson reads, as the product owner does, what issue id puts to
// a person: its question to the reporter with no answer (asked); its
// drafts, all it lacks, with no person's yes (drafts).
func (w *world) putToAPerson(t *testing.T, f *forge.Fake, id int) (asked, drafts bool) {
	is, err := f.Issue(id)
	if err != nil {
		t.Fatal(err)
	}
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(is.Labels, "workline:blocked") {
		return false, false
	}
	if _, open := record.Unanswered(notes, record.Keeper, *is); open {
		return true, false
	}
	st, _, _ := record.ReadState(forge.Bodies(notes), record.Keeper)
	return false, !record.Readied(*is) && record.OnlyDrafts(*is, st)
}

func isAccepted(l string) bool { return slices.Contains(forge.AcceptedLabels, l) }

// closesReady says whether mr closes an issue, none of them blocked.
func (w *world) closesReady(s forge.FakeState, mr forge.FakeItem) bool {
	closing := closes.FindAllStringSubmatch(mr.Body, -1)
	return len(closing) > 0 && !slices.ContainsFunc(closing, func(m []string) bool {
		id, _ := strconv.Atoi(m[1])
		is := issueOf(s, id)
		return is != nil && slices.Contains(is.Labels, "workline:blocked")
	})
}

// follow is CI's merge path at at, for each open pull request a person
// accepted: the line of the event `merge-request` on its head, its
// verdict written (`workline route --verdict`), then `workline follow
// --verdict` with the project's merge policy. The steps the project
// routes on `merge-request` judge it, on a checkout of its head: the
// reviewer's one reader (#2760), its verdict kept by this same path. The
// reviewer's step must pass (the sim's reviewer answers clean), and a
// passed head arms auto-merge.
func (w *world) follow(t *testing.T, at time.Time) []string {
	_ = os.Setenv(clock.Fixed, at.Format(time.RFC3339))
	defer func() { _ = os.Unsetenv(clock.Fixed) }()
	defer agent.Hook("sim", w.agent)()
	pc, err := role.LoadProjectConfig(w.repo)
	if err != nil || pc.Merge == nil {
		t.Fatalf("the project's merge policy: %v", err)
	}
	if err := gitIn(w.repo, "fetch", "-q", "origin"); err != nil {
		t.Fatal(err)
	}
	var did []string
	for _, mr := range w.state(t).MergeRequests {
		if mr.Closed || mr.Draft || mr.Branch == "" || !slices.ContainsFunc(mr.Labels, isAccepted) {
			continue
		}
		base, head := w.rev(t, "origin/main"), w.rev(t, "origin/"+mr.Branch)
		// CI runs it on a checkout of the head: on main's tree, a step
		// reading the change's files would read them as deleted.
		if err := gitIn(w.repo, "checkout", "-q", "--detach", head); err != nil {
			t.Fatal(err)
		}
		res := states.RunWith("merge-request", runner.Options{Repo: w.repo, RolesDir: w.roles, AI: "hook:sim", Forge: "fake:" + w.forge,
			Target: &forge.Target{Kind: "merge-request", ID: mr.ID}, Branch: mr.Branch,
			Inputs: map[string]string{"range": base + ".." + head}}, &states.Gates{})
		if err := gitIn(w.repo, "checkout", "-q", "main"); err != nil {
			t.Fatal(err)
		}
		v := res.HeadVerdict(head)
		// The reviewer is on the line and answers clean: its step that
		// does not pass on an accepted head is the line's, never a pass
		// nothing reads (principle 12).
		if st := reviewerOn(v); slices.Contains(w.cfg.Events["merge-request"], "reviewer") && st != string(verdict.Pass) {
			t.Fatalf("the reviewer's step on the accepted !%d at %.7s: %q, want pass: %s %+v", mr.ID, head, st, res.Summary, v.Findings)
		}
		file := filepath.Join(w.agent.work, fmt.Sprintf("verdict-%d.json", mr.ID))
		if err := landing.WriteVerdict(file, v); err != nil {
			t.Fatal(err)
		}
		var states []string
		for _, st := range w.cfg.States {
			states = append(states, st.Label)
		}
		f := landing.Follow(landing.FollowOptions{Repo: w.repo, Forge: "fake:" + w.forge, Base: "main", RolesDir: w.roles,
			Merge: pc.Merge.Autonomy, Alone: pc.Merge.Alone, Verdict: file, States: states,
			Reviewer: slices.Contains(w.cfg.Events["merge-request"], "reviewer")})
		if f.Status != verdict.Pass {
			t.Fatalf("follow on !%d: %s (%s) %+v", mr.ID, f.Status, f.Summary, f.Findings)
		}
		// A person's yes on a head the line passed arms auto-merge: the
		// forge then merges it (forgeMerges).
		if v.Status == verdict.Pass && !w.requestOf(t, mr.ID).AutoMerge {
			t.Fatalf("!%d accepted, its head %.7s passed, auto-merge still off: %s", mr.ID, head, f.Summary)
		}
		did = append(did, fmt.Sprintf("!%d judged %s, followed: %s", mr.ID, res.Status, f.Summary))
	}
	return did
}

// requestOf is the pull request id as the forge holds it now.
func (w *world) requestOf(t *testing.T, id int) forge.FakeItem {
	for _, mr := range w.state(t).MergeRequests {
		if mr.ID == id {
			return mr
		}
	}
	t.Fatalf("no !%d on the forge", id)
	return forge.FakeItem{}
}

// reviewerOn is the reviewer's step in a verdict, its status; "" when
// it did not run.
func reviewerOn(v landing.HeadVerdict) string {
	for _, s := range v.Steps {
		if s.Name == "reviewer" {
			return string(s.Status)
		}
	}
	return ""
}

// rev is a revision of the simulator's repository as a commit.
func (w *world) rev(t *testing.T, name string) string {
	cmd := exec.Command("git", "-C", w.repo, "rev-parse", "--verify", name+"^{commit}")
	cmd.Env = simEnv()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse %s: %v", name, err)
	}
	return strings.TrimSpace(string(out))
}

// forgeMerges is the forge on its own, at at: each open pull request
// whose auto-merge is on, no check failed, is merged into main, its
// branch from origin, and the issues it closes (`Closes #n`) closed, as
// GitHub does.
func (w *world) forgeMerges(t *testing.T, at time.Time) []string {
	s := w.state(t)
	var did []string
	for i := range s.MergeRequests {
		mr := &s.MergeRequests[i]
		if mr.Closed || mr.Draft || !mr.AutoMerge || mr.Checks == "failure" || mr.Branch == "" {
			continue
		}
		for _, args := range [][]string{
			{"fetch", "-q", "origin", "refs/heads/" + mr.Branch},
			{"checkout", "-q", "main"},
			{"merge", "-q", "--no-ff", "--no-verify", "-m", fmt.Sprintf("Merge !%d", mr.ID), "FETCH_HEAD"},
			{"push", "-q", "--no-verify", "origin", "main"},
		} {
			if err := gitIn(w.repo, args...); err != nil {
				t.Fatalf("the forge's merge of !%d: %v", mr.ID, err)
			}
		}
		mr.Closed, mr.Merged, mr.AutoMerge = true, true, false
		mr.MergedAt, mr.MergedAs = at.Format(time.RFC3339), w.rev(t, "HEAD")
		did = append(did, fmt.Sprintf("!%d merged", mr.ID))
		for _, m := range closes.FindAllStringSubmatch(mr.Body, -1) {
			id, _ := strconv.Atoi(m[1])
			if is := issueOf(s, id); is != nil && !is.Closed {
				is.Closed, is.Reason = true, "completed"
				is.ClosedBy = append(is.ClosedBy, forge.Closer{Kind: "pull-request", Ref: fmt.Sprintf("#%d", mr.ID), Text: mr.Title})
				did = append(did, fmt.Sprintf("#%d closed", id))
			}
		}
	}
	if len(did) > 0 {
		w.save(t, s)
	}
	return did
}

func (w *world) save(t *testing.T, s forge.FakeState) {
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.forge, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
