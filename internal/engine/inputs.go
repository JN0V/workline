package engine

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/role"
	"github.com/JN0V/workline/internal/wake"
)

// The caps of what the shared pre reads for a role's agent, in bytes: a
// text past its cap is cut, and the cut is said (in/cuts).
const (
	textCap = 20000 // an issue's or merge request's text, one comment
	diffCap = 60000 // a diff
	logCap  = 20000 // the messages of a range

	commentsCap = 60000 // all the comments of a target together

	issuesCap = 3000    // the open issues, of any label, a line each
	runsCap   = textCap // the run records of the last forge.RunsWindow
	wakeCap   = textCap // the wake script's latest output
	sampleCap = textCap // the last weekly sample's results
)

// sampleTitle is the weekly sample's issue, where each week's results are
// a comment carrying its marker (internal/sample, IssueTitle: that
// package imports this one, so its name is said again here).
const sampleTitle = "workline: the weekly sample of every role's acts"

// sampleWeek marks a week's results among the sample issue's comments.
var sampleWeek = regexp.MustCompile(`<!-- workline:sample:(\d{4}-W\d{2}) -->`)

// capText cuts text to cap bytes, on a line, and says the cut.
func capText(name, text string, limit int, cuts *[]string) string {
	if len(text) <= limit {
		return text
	}
	cut := text[:limit]
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i+1]
	} else {
		for len(cut) > 0 && !utf8.RuneStart(text[len(cut)]) {
			cut = cut[:len(cut)-1]
		}
	}
	*cuts = append(*cuts, fmt.Sprintf("%s cut from %d to %d bytes, the inputs' cap", name, len(text), len(cut)))
	return cut + "\n[cut]\n"
}

// readInputs is what the role's `inputs` give its agent in its task, and the
// cuts it made. An input the forge or git does not give is an error naming it.
func readInputs(r *role.Role, env []string) (string, []string, error) {
	var out strings.Builder
	var cuts []string
	repo := envValue(env, "WORKLINE_REPO")
	rng := envValue(env, "WORKLINE_RANGE")
	diffOf := ""  // the range whose diff is already in the input
	logRng := rng // the range of the commit list: two dots when derived, the merge request's own commits
	if slices.Contains(r.Inputs, "target") {
		text, base, branch, err := readTarget(env, &cuts)
		if err != nil {
			return "", nil, fmt.Errorf("input target not read: %w", err)
		}
		out.WriteString(text)
		if base != "" && rng == "" {
			ref := mergeRequestBranch(repo, branch)
			rng = base + "..." + ref
			logRng = base + ".." + ref
		}
		if base != "" {
			d, err := rangeDiff(repo, rng, &cuts)
			if err != nil {
				return "", nil, fmt.Errorf("input target not read: %w", err)
			}
			out.WriteString("\n## Diff\n\n```diff\n" + d + "\n```\n")
			diffOf = rng
		}
	}
	if slices.Contains(r.Inputs, "commits") {
		if rng == "" {
			return "", nil, errors.New("input commits not read: the run has no range")
		}
		msgs, err := Git(repo, nil, "log", "--reverse", "--format=commit %h%n%B", logRng)
		if err != nil {
			return "", nil, fmt.Errorf("input commits not read: %w", err)
		}
		out.WriteString("\n## Commits\n\n" + capText("commit messages", msgs, logCap, &cuts) + "\n")
		if diffOf != rng { // the target's diff, when it is this one, is not given twice
			d, err := rangeDiff(repo, rng, &cuts)
			if err != nil {
				return "", nil, fmt.Errorf("input commits not read: %w", err)
			}
			out.WriteString("\n## Diff\n\n```diff\n" + d + "\n```\n")
		}
	}
	// The line's own records, read on the forge: the runs and the issues
	// first, then the wake and the sample. The inputs a role may declare:
	// §2 "Inputs, from a short fixed list" of the decision record
	// docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md.
	for _, in := range []struct {
		name, heading string
		limit         int
		read          func(forge.Forge) (string, error)
	}{
		{"runs", "Runs of the last 7 days", runsCap, func(f forge.Forge) (string, error) { return readRuns(f, RunsDir(repo)) }},
		{"issues", "Open issues", issuesCap, readIssues},
		{"wake", "The wake's latest output", wakeCap, readWake},
		{"sample", "The last weekly sample's results", sampleCap, readSample},
	} {
		if !slices.Contains(r.Inputs, in.name) {
			continue
		}
		f, err := forge.Open(envValue(env, "WORKLINE_FORGE"), repo)
		if err == nil && f == nil && in.name != "runs" { // the runs: this machine's own records (readRuns)
			err = errors.New(forge.Missing)
		}
		var text string
		if err == nil {
			text, err = in.read(f)
		}
		if err != nil {
			return "", nil, fmt.Errorf("input %s not read: %w", in.name, err)
		}
		out.WriteString("\n## " + in.heading + "\n\n" + capText(in.name, text, in.limit, &cuts) + "\n")
	}
	return out.String(), cuts, nil
}

// readRuns is the run records of every workflow started in the
// forge.RunsWindow before the run's own time, newest first, a line each,
// with the fresh tokens its agent calls spent (#2634), as the runs folder
// base records them (Tallies). No forge set (a person's machine): the runs
// are this machine's own records, an error when they cannot be read, never
// said to be no run; a forge that lists no CI runs (the local
// forge, a command's) stays an error, ErrNoRuns.
func readRuns(f forge.Forge, base string) (string, error) {
	now := clock.Now()
	tallies, err := Tallies(base)
	if f == nil {
		if err != nil { // the records are the runs: unreachable, never "no run"
			return "", fmt.Errorf("this machine's run records in %s not reachable: %w", base, err)
		}
		return localRuns(tallies, now), nil
	}
	if err != nil {
		tallies = nil // not reachable: every forge run's tokens not known
	}
	runs, err := forge.RunsBack(f, now)
	if err != nil {
		return "", err
	}
	if len(runs) == 0 {
		return "No run in the last 7 days.\n", nil
	}
	spent := runTokens(runs, tallies, now)
	var b strings.Builder
	for i, r := range runs {
		end := r.Status
		if r.Status == "completed" {
			end = "failed"
			if r.Success {
				end = "succeeded"
			}
		}
		fmt.Fprintf(&b, "- %s (%s): %s, started %s", r.Name, r.Workflow, end, r.Started)
		if r.Updated != "" {
			fmt.Fprintf(&b, ", updated %s", r.Updated)
		}
		b.WriteString(", " + tokensSaid(spent[i]) + "\n")
	}
	return b.String(), nil
}

// runTokens is the fresh tokens each forge run spent, -1 where not known.
// No key joins a forge run to a tally: a tally is a run's when it started
// within that run's time, from its start to its last update (now, while
// it goes). A tally within several runs' times is none's for sure: those
// runs' tokens are not known, never a guess; a run no tally with an agent
// call falls in, not known either.
func runTokens(runs []forge.Run, tallies []RunTally, now time.Time) []int {
	type span struct{ from, to time.Time }
	spans := make([]*span, len(runs))
	for i, r := range runs {
		from, err := time.Parse(time.RFC3339, r.Started)
		if err != nil {
			continue
		}
		to := now
		if u, err := time.Parse(time.RFC3339, r.Updated); err == nil && r.Updated != "" {
			to = u
		}
		spans[i] = &span{from, to}
	}
	spent := make([]int, len(runs))
	known := make([]bool, len(runs))
	shared := make([]bool, len(runs))
	for _, t := range tallies {
		at := t.Started()
		if at.IsZero() || t.Calls == 0 {
			continue
		}
		var in []int
		for i, s := range spans {
			if s != nil && !at.Before(s.from) && !at.After(s.to) {
				in = append(in, i)
			}
		}
		if len(in) > 1 {
			for _, i := range in {
				shared[i] = true
			}
			continue
		}
		for _, i := range in {
			spent[i] += t.Fresh
			known[i] = true
		}
	}
	for i := range spent {
		if !known[i] || shared[i] {
			spent[i] = -1
		}
	}
	return spent
}

// localRuns is the runs this machine's records hold, started in the
// forge.RunsWindow before now, newest first, a line each: its id, its
// role, its start, its fresh tokens.
func localRuns(tallies []RunTally, now time.Time) string {
	since := now.Add(-forge.RunsWindow)
	var kept []RunTally
	for _, t := range tallies {
		if at := t.Started(); !at.IsZero() && !at.Before(since) && !at.After(now) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		return "No run in the last 7 days.\n"
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Started().After(kept[j].Started()) })
	var b strings.Builder
	for _, t := range kept {
		spent := -1
		if t.Calls > 0 {
			spent = t.Fresh
		}
		fmt.Fprintf(&b, "- %s (%s): started %s, %s\n", t.Run, t.Role, t.Started().UTC().Format(time.RFC3339), tokensSaid(spent))
	}
	return b.String()
}

// tokensSaid says n fresh tokens, its thousands grouped; below 0, not
// known: a run with no agent call recorded is never said to spend 0.
func tokensSaid(n int) string {
	if n < 0 {
		return "tokens not known"
	}
	digits := strconv.Itoa(n)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String() + " tokens"
}

// readIssues is the open issues, of any label or none, the newest page at
// most, newest first, a line each: number, title, labels. Newest first so
// the input's cap, which cuts from the end, leaves out the oldest, never the
// newest a role most needs before it opens another. Of any kind, not only
// bugs, so a role about to open an issue sees one on the same subject
// (#2633); the inputs
// a role may declare: §2 "Inputs, from a short fixed list" of the decision
// record docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md.
func readIssues(f forge.Forge) (string, error) {
	issues, err := forge.OpenLabeled(f, "")
	if err != nil {
		return "", err
	}
	if len(issues) == 0 {
		return "No open issue.\n", nil
	}
	// Each forge gives its page in its own order: one order, so the same
	// issues read the same on any forge (#2633).
	sort.Slice(issues, func(i, j int) bool { return issues[i].ID > issues[j].ID })
	var b strings.Builder
	for _, is := range issues {
		fmt.Fprintf(&b, "- #%d %s [%s]\n", is.ID, is.Title, strings.Join(is.Labels, ", "))
	}
	return b.String(), nil
}

// openIssue is the body and number of the open issue titled title: where
// the wake and the weekly sample keep their output.
func openIssue(f forge.Forge, title string) (*forge.Issue, error) {
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil, errors.New("the forge does not list its issues")
	}
	open, err := b.Issues()
	if err != nil {
		return nil, err
	}
	for i := range open {
		if open[i].Title == title {
			return &open[i], nil
		}
	}
	return nil, nil
}

// readWake is the wake script's latest output: the body of its open issue,
// as it last wrote it. None open: never written.
func readWake(f forge.Forge) (string, error) {
	is, err := openIssue(f, wake.Title)
	if err != nil {
		return "", err
	}
	if is == nil {
		return "", fmt.Errorf("no open issue %q: the wake never wrote its output", wake.Title)
	}
	return is.Body, nil
}

// readSample is the last weekly sample's results: the comment of the
// latest week on the sample's open issue. None: no sample drawn.
func readSample(f forge.Forge) (string, error) {
	is, err := openIssue(f, sampleTitle)
	if err != nil {
		return "", err
	}
	if is == nil {
		return "", fmt.Errorf("no open issue %q: no weekly sample drawn", sampleTitle)
	}
	b := f.(forge.Backlog) // openIssue found it through Backlog
	notes, err := b.Comments(forge.Target{Kind: "issue", ID: is.ID})
	if err != nil {
		return "", err
	}
	last, results := "", ""
	for _, n := range notes {
		if m := sampleWeek.FindStringSubmatch(n); m != nil && m[1] >= last {
			last, results = m[1], n
		}
	}
	if last == "" {
		return "", fmt.Errorf("issue #%d holds no week's results: no weekly sample drawn", is.ID)
	}
	return "Week " + last + "\n\n" + results, nil
}

// mergeRequestBranch is the ref of a merge request's branch in the checkout:
// origin/<branch> when the checkout has it (a CI checkout holds no local
// branch), else the local branch.
func mergeRequestBranch(repo, branch string) string {
	for _, ref := range []string{"origin/" + branch, branch} {
		if _, err := Git(repo, nil, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref
		}
	}
	return branch
}

func rangeDiff(repo, rng string, cuts *[]string) (string, error) {
	d, err := gitRaw(repo, "diff", "--no-color", "--no-ext-diff", rng)
	if err != nil {
		return "", err
	}
	return capText("diff", d, diffCap, cuts), nil
}

// readTarget reads the issue or merge request the run is on; base and branch
// are those of a merge request.
func readTarget(env []string, cuts *[]string) (text, base, branch string, err error) {
	spec := envValue(env, "WORKLINE_TARGET")
	if spec == "" {
		return "", "", "", errors.New("the run has no target")
	}
	var t forge.Target
	if _, err := fmt.Sscanf(strings.Replace(spec, ":", " ", 1), "%s %d", &t.Kind, &t.ID); err != nil {
		return "", "", "", fmt.Errorf("target %q: %w", spec, err)
	}
	f, err := forge.Open(envValue(env, "WORKLINE_FORGE"), envValue(env, "WORKLINE_REPO"))
	if err != nil || f == nil {
		return "", "", "", fmt.Errorf("the forge cannot be opened: %v", err)
	}
	var title, body string
	var labels []string
	if t.Kind == "merge-request" {
		mr, err := f.MergeRequest(t.ID)
		if err != nil {
			return "", "", "", err
		}
		title, body, labels, base, branch = mr.Title, mr.Body, mr.Labels, mr.Base, mr.Branch
		if base == "" {
			base = "HEAD"
		}
	} else {
		is, err := f.Issue(t.ID)
		if err != nil {
			return "", "", "", err
		}
		title, body, labels = is.Title, is.Body, is.Labels
	}
	bl, ok := f.(forge.Backlog)
	if !ok {
		return "", "", "", errors.New("the forge does not give comments")
	}
	comments, err := bl.Comments(t)
	if err != nil {
		return "", "", "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n## %s\n\n# %s\n\n%s\n\nLabels: %s\n", t, title, capText("target text", body, textCap, cuts), strings.Join(labels, ", "))
	// The newest comments are kept, up to the total budget; the older ones
	// left out are said.
	start, used := len(comments), 0
	for start > 0 {
		n := min(len(comments[start-1]), textCap)
		if used+n > commentsCap {
			break
		}
		used += n
		start--
	}
	if start > 0 {
		*cuts = append(*cuts, fmt.Sprintf("target comments: the %d oldest of %d left out, the inputs' cap of %d bytes", start, len(comments), commentsCap))
		fmt.Fprintf(&b, "\n[%d older comments left out]\n", start)
	}
	for _, c := range comments[start:] {
		b.WriteString("\n### Comment\n\n" + capText("target comment", c, textCap, cuts) + "\n")
	}
	return b.String(), base, branch, nil
}

// sayInputCuts records the cuts the inputs made in the run's in/cuts.
func sayInputCuts(runDir string, cuts []string) error {
	for _, c := range cuts {
		if err := verdict.SayCut(runDir, c); err != nil {
			return err
		}
	}
	return nil
}
