package forge

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// fakeBot is who the simulated forge says turned auto-merge on for
// workline: its token's user.
const fakeBot = "workline-bot"

// mergeToken: as the file says, a job's own token or not.
func (f *Fake) mergeToken() string {
	if s, err := f.load(); err == nil && s.JobToken {
		return "the job's own token: a merge it makes starts no pipeline on the base"
	}
	return ""
}

// MergedSince lists the merge requests the file says merged at since or
// after (`merged-at`), each with the commit it became (`merged-as`, a
// revision of the repository) and its head under refs/pull/<id>/head, as
// GitHub keeps them.
func (f *Fake) MergedSince(since time.Time) ([]MergeRequest, error) {
	s, err := f.load()
	if err != nil {
		return nil, err
	}
	var out []MergeRequest
	for _, m := range s.MergeRequests {
		at, err := time.Parse(time.RFC3339, m.MergedAt)
		if err != nil {
			if at, err = time.Parse(time.DateOnly, m.MergedAt); err != nil {
				continue
			}
		}
		if at.Before(since) {
			continue
		}
		as := ""
		if m.MergedAs != "" {
			sha, err := exec.Command("git", "-C", f.Repo, "rev-parse", "--verify", "-q", m.MergedAs+"^{commit}").Output()
			if err != nil {
				return nil, fmt.Errorf("the simulated forge's merged-as %q is no revision of the repository", m.MergedAs)
			}
			as = strings.TrimSpace(string(sha))
		}
		out = append(out, MergeRequest{ID: m.ID, Branch: m.Branch, Base: m.Base, Here: !m.Fork, Title: m.Title, Author: m.Author, Bot: m.Bot, Labels: m.Labels,
			Head: fmt.Sprintf("refs/pull/%d/head", m.ID), MergedAs: as, MergedAt: at.UTC().Format(time.RFC3339), HeadSHA: f.resolve(m.MergedHead)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// MergeState reads a merge request's state as the file holds it, its head
// and its pushes' heads resolved in the repository: the branch's tip on
// origin, a fork's under refs/pull/<id>/head.
func (f *Fake) MergeState(mr MergeRequest) (MergeState, error) {
	s, err := f.load()
	if err != nil {
		return MergeState{}, err
	}
	it, err := s.item(Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		return MergeState{}, err
	}
	ref := "refs/heads/" + it.Branch
	if it.Fork {
		ref = fmt.Sprintf("refs/pull/%d/head", it.ID)
	}
	out, _ := exec.Command("git", "-C", f.Repo, "ls-remote", "origin", ref).Output()
	head, _, _ := strings.Cut(string(out), "\t")
	st := MergeState{Head: strings.TrimSpace(head), Closed: it.Closed, Draft: it.Draft, AutoMerge: it.AutoMerge, AutoMergeAt: it.AutoMergeAt,
		Checks: it.Checks, Labels: it.LabelEvents, Mergeable: it.Clean, Behind: it.Behind}
	if it.CheckRuns != nil {
		st.Checks = sumRuns(headRuns(it.CheckRuns))
	}
	if !it.AutoMerge {
		st.AutoMergeOffBy = it.AutoMergeOffBy
	}
	if it.AutoMerge {
		st.AutoMergeBy = it.AutoMergeBy // an app's is named <app>[bot], as on GitHub
		st.AutoMergeBot = it.AutoMergeBy == fakeBot || strings.HasSuffix(it.AutoMergeBy, "[bot]")
	}
	for _, p := range it.Pushes {
		h, err := exec.Command("git", "-C", f.Repo, "rev-parse", "--verify", "-q", p.Head+"^{commit}").Output()
		if err != nil {
			return MergeState{}, fmt.Errorf("the simulated forge's push %q is no revision of the repository", p.Head)
		}
		st.Pushes = append(st.Pushes, Push{Head: strings.TrimSpace(string(h)), At: p.At})
		st.Pushers = append(st.Pushers, p.By)
	}
	return st, nil
}

// Guarded: as the file says (`unguarded`).
func (f *Fake) Guarded(base string) (string, error) {
	s, err := f.load()
	if err != nil {
		return "", err
	}
	return s.Unguarded, nil
}

// NativeQueue: the file says whether its bases run the forge's own merge
// queue (merge-queue).
func (f *Fake) NativeQueue(base string) (bool, error) {
	s, err := f.load()
	if err != nil {
		return false, err
	}
	return s.MergeQueue, nil
}

// Bypass reads the rulesets the file puts on the branch; its default
// branch is main.
func (f *Fake) Bypass(branch string) (string, []Ruleset, error) {
	s, err := f.load()
	if err != nil {
		return "", nil, err
	}
	if branch == "" {
		branch = "main"
	}
	if s.RulesetsUnread != "" {
		return branch, nil, fmt.Errorf("%w: %s", ErrUnreachable, s.RulesetsUnread)
	}
	var sets []Ruleset
	for _, r := range s.Rulesets {
		if r.Branch == branch {
			sets = append(sets, r.Ruleset)
		}
	}
	return branch, sets, nil
}

// resolve is a revision of the repository as a commit, "" when it is none.
func (f *Fake) resolve(rev string) string {
	out, err := exec.Command("git", "-C", f.Repo, "rev-parse", "--verify", "-q", rev+"^{commit}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ownStatus is the last status of that name on head set by workline's
// token's user; one another set is never read.
func (f *Fake) ownStatus(head, name string) (FakeStatus, bool, error) {
	s, err := f.load()
	if err != nil {
		return FakeStatus{}, false, err
	}
	for i := len(s.Statuses) - 1; i >= 0; i-- {
		if st := s.Statuses[i]; st.Name == name && st.By == fakeBot && f.resolve(st.Commit) == head {
			return st, true, nil
		}
	}
	return FakeStatus{}, false, nil
}

func (f *Fake) setStatus(head, name, state, description string) error {
	return f.write(func(s *FakeState) error {
		s.Statuses = append(s.Statuses, FakeStatus{Commit: head, Name: name, State: state, Description: statusText(description), By: fakeBot})
		return nil
	})
}

// KeepVerdict keeps the verdict as GitHub does, a status by the token: a
// release held for its docs, a draft's review to come, pending.
func (f *Fake) KeepVerdict(head, class, why string) error {
	state := map[string]string{"pass": "success", "held": "pending", "waits": "pending"}[class]
	if state == "" {
		state = "failure"
	}
	return f.setStatus(head, VerdictStatus, state, verdictText(class, why))
}

// Verdict reads back the verdict the token kept on head.
func (f *Fake) Verdict(head string) (string, string, error) {
	st, ok, err := f.ownStatus(head, VerdictStatus)
	if err != nil || !ok {
		return "", "", err
	}
	class, why := readVerdict(st.Description)
	return class, why, nil
}

// Accept sets workline/accepted on head, as GitHub does.
func (f *Fake) Accept(head string, ok bool, why string) error {
	return f.setStatus(head, Accepted, map[bool]string{true: "success", false: "failure"}[ok], why)
}

// AcceptedOn reads back the yes the token set on head, a revision here.
func (f *Fake) AcceptedOn(head string) (bool, string, error) {
	st, ok, err := f.ownStatus(f.resolve(head), Accepted)
	switch {
	case err != nil || !ok:
		return false, "", err
	case st.State == "success":
		return true, "", nil
	}
	return false, st.Description, nil
}

// AutoMerge turns auto-merge on, now, as workline's token's user, or off;
// one Clean is merged at once instead, its auto-merge on or not. A draft is refused, as GitHub
// refuses it.
func (f *Fake) AutoMerge(mr MergeRequest, head string, on bool) (bool, error) {
	merged := false
	err := f.write(func(s *FakeState) error {
		it, err := s.item(Target{Kind: "merge-request", ID: mr.ID})
		if err != nil {
			return err
		}
		switch {
		case !on:
			it.AutoMerge, it.AutoMergeBy, it.AutoMergeOffBy = false, "", fakeBot
		case it.Draft:
			return fmt.Errorf("%w: the simulated forge turns no auto-merge on for a draft", errRefused)
		case it.Clean:
			it.Closed, it.Merged, merged = true, true, true
		default:
			it.AutoMerge, it.AutoMergeBy, it.AutoMergeAt = true, fakeBot, time.Now().UTC().Format(time.RFC3339)
		}
		return nil
	})
	return merged, err
}
