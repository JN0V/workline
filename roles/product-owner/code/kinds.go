package productowner

// The kind's light read (#878): an open issue no kind label tells, that
// the run does not read in full, is read for its kind alone — its title
// and its whole body, a few a run, many in one agent call. Without
// it, an issue read before the kind act existed keeps no kind until it
// changes, and a bug's fix waits for a person. A later full read may
// correct the role's own guess, never a person's.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/roles/product-owner/code/acts"
)

const (
	// kindTask names, in in/task-kind, a run that reads kinds alone: the
	// agent reads its own short instruction (model.tasks.kind).
	kindTask = "kind"
)

// unkinded says whether an issue is one a light read may label: no kind
// label tells it, and the role never set one — a person's change or
// removal stands (ADR-0039 (c)).
func unkinded(is forge.Issue, st *record.State) bool {
	k, _ := record.KindOf(is.Labels)
	return k == "" && (st == nil || st.Kind == "")
}

// kindMode is the kind act's mode and cap in this run, the kinds a person
// undid proposed.
func kindMode(cfg record.Config, demoted []string) (mode string, max int) {
	for _, m := range acts.Modes(cfg, demoted) {
		if m.Kind == kindTask {
			return m.Mode, m.Max
		}
	}
	return record.Off, 0
}

// lightKinds are the issues read for their kind alone, those nearest a
// merge first, then in the backlog's order, as many as the kind act's cap leaves once the issues read in full
// with no kind are counted; none when the act is off, or proposes while
// the issues waiting on a person are at proposals-max.
func lightKinds(candidates []forge.Issue, full []due, mode string, max int, waiting bool) []forge.Issue {
	if mode == record.Off || mode == record.Propose && waiting {
		return nil
	}
	read := map[int]bool{}
	for _, d := range full {
		read[d.is.ID] = true
		if unkinded(d.is, d.st) {
			max-- // the full read proposes its kind: the same cap
		}
	}
	list := slices.DeleteFunc(slices.Clone(candidates), func(is forge.Issue) bool { return read[is.ID] })
	if max <= 0 || len(list) == 0 {
		return nil
	}
	record.Order(list)
	// A merge waits on the kind (ADR-0060, decision 4): the issues a
	// developer is on first, then those ready, then the rest.
	slices.SortStableFunc(list, func(a, b forge.Issue) int { return nearMerge(b) - nearMerge(a) })
	return list[:min(max, len(list))]
}

// claimLabel is the developer's claim, its default (developer's
// claim-label): a pull request may wait on the issue's kind.
const claimLabel = "workline:developing"

// nearMerge says how near an issue is to a merge that waits on its kind:
// 2 a developer is on it, 1 ready or at its tests, 0 otherwise.
func nearMerge(is forge.Issue) int {
	switch {
	case slices.Contains(is.Labels, claimLabel):
		return 2
	case slices.Contains(is.Labels, record.LabelReady), slices.Contains(is.Labels, record.LabelNeedsTests):
		return 1
	}
	return 0
}

// kindAsked is the line a full read gives an issue no kind label tells,
// naming it: an answer may otherwise give it none (#895); or one whose
// label is still the role's own `task` guess, to correct. None while the
// kind act is off.
func kindAsked(is forge.Issue, st *record.State, mode string) string {
	if k, l := record.KindOf(is.Labels); mode != record.Off && l != "" && k == record.KindTask && st != nil && strings.EqualFold(l, st.Kind) {
		return fmt.Sprintf("Kind: `%s`, the role's own guess — propose `kind` on #%d only if the whole issue shows another.\n", k, is.ID)
	}
	if mode == record.Off || !unkinded(is, st) {
		return ""
	}
	return fmt.Sprintf("Kind: none yet — propose `kind` on #%d: bug, feature or task, and why.\n", is.ID)
}

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// kindSection gives the issues read for their kind alone: each title and
// its whole body as a full read gives it, its HTML comments left out.
func kindSection(list []forge.Issue) string {
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("# Issues read for their kind alone\n\n")
	b.WriteString("No kind label tells these, and they are not read in full in this run: by their title and body, propose `kind` on each — bug, feature or task —, with `full: true` on one that asks more than a kind, and nothing else on them.\n\n")
	for _, is := range list {
		body := strings.TrimSpace(htmlComment.ReplaceAllString(is.Body, ""))
		if body == "" {
			body = "(no body)"
		}
		fmt.Fprintf(&b, "## #%d %s\n\n%s\n\n", is.ID, is.Title, clip(body, bodyWholeMax))
	}
	return b.String()
}

// kindIntro opens a task that reads kinds alone.
func kindIntro(commit string, n int) string {
	return fmt.Sprintf("The run is on commit %s. Open issues to label with their kind: %d.\n\n", commit, n)
}
