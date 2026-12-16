package runner

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/gitrange"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/wake"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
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
// a comment carrying its marker (roles/auditor/code, IssueTitle: that
// package imports this one, so its name is said again here).
const sampleTitle = "workline: the weekly sample of every role's acts"

// sampleWeek marks a week's results among the sample issue's comments.
var sampleWeek = regexp.MustCompile(`<!-- workline:sample:(\d{4}-W\d{2}) -->`)

// cut is what an input's cap left out: said to the agent in its task, and
// to the person in the run's verdict, with where the rest lies.
type cut struct {
	said string // what was cut, from what size to what
	rest string // what was left out and how to read it: a path, a command, a range
	// files are the files whose diff was left out, the first maybe in
	// part; head, the commit they stand at, a reader's tree (sharedPre).
	files  []string
	partly bool // the first file's diff is given in part
	head   string
	gone   map[string]bool // files the range deletes: not in the head's tree
}

// String is the cut as the run's verdict says it.
func (c cut) String() string { return c.said + "; left out: " + c.rest }

// cutText cuts text to limit bytes, on a line, and tells whether it cut.
func cutText(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	cut := text[:limit]
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i+1]
	} else {
		for len(cut) > 0 && !utf8.RuneStart(text[len(cut)]) {
			cut = cut[:len(cut)-1]
		}
	}
	return cut, true
}

// capText cuts text to cap bytes, on a line, and says the cut and rest,
// where what it left out lies.
func capText(name, text string, limit int, rest string, cuts *[]cut) string {
	kept, cutOff := cutText(text, limit)
	if !cutOff {
		return text
	}
	*cuts = append(*cuts, cut{said: fmt.Sprintf("%s cut from %d to %d bytes, the inputs' cap", name, len(text), len(kept)), rest: rest})
	return kept + "\n[cut]\n"
}

// readInputs is what the role's `inputs` give its agent in its task, and the
// cuts it made. An input the forge or git does not give is an error naming it.
func readInputs(r *role.Role, env []string) (string, []cut, error) {
	var out strings.Builder
	var cuts []cut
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
		out.WriteString("\n## Commits\n\n" + capText("commit messages", msgs, logCap, "the messages of the newest commits: `git log --reverse "+logRng+"` reads them all", &cuts) + "\n")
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
		rest          string
	}{
		{"runs", "Runs of the last 7 days", runsCap, readRuns, "the oldest runs, on the forge's page of the workflows' runs"},
		{"issues", "Open issues", issuesCap, readIssues, "the oldest open issues, on the forge's list of open issues"},
		{"wake", "The wake's latest output", wakeCap, readWake, fmt.Sprintf("the end of the wake's output, the body of the open issue %q on the forge", wake.Title)},
		{"sample", "The last weekly sample's results", sampleCap, readSample, fmt.Sprintf("the end of the week's results, its comment on the open issue %q on the forge", sampleTitle)},
	} {
		if !slices.Contains(r.Inputs, in.name) {
			continue
		}
		f, err := forge.Open(envValue(env, "WORKLINE_FORGE"), repo)
		if err == nil && f == nil {
			err = errors.New(forge.Missing)
		}
		var text string
		if err == nil {
			text, err = in.read(f)
		}
		if err != nil {
			return "", nil, fmt.Errorf("input %s not read: %w", in.name, err)
		}
		out.WriteString("\n## " + in.heading + "\n\n" + capText(in.name, text, in.limit, in.rest, &cuts) + "\n")
	}
	return out.String(), cuts, nil
}

// readRuns is the run records of every workflow started in the
// forge.RunsWindow before the run's own time, newest first, a line each.
func readRuns(f forge.Forge) (string, error) {
	runs, err := forge.RunsBack(f, clock.Now())
	if err != nil {
		return "", err
	}
	if len(runs) == 0 {
		return "No run in the last 7 days.\n", nil
	}
	var b strings.Builder
	for _, r := range runs {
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
		b.WriteString("\n")
	}
	return b.String(), nil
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

// rangeDiff is the diff of rng, cut at its cap: the cut names the files
// left out, the range's head they stand at and the command that reads them.
func rangeDiff(repo, rng string, cuts *[]cut) (string, error) {
	d, err := gitRaw(repo, "diff", "--no-color", "--no-ext-diff", rng)
	if err != nil {
		return "", err
	}
	kept, cutOff := cutText(d, diffCap)
	if !cutOff {
		return d, nil
	}
	c := cut{said: fmt.Sprintf("diff cut from %d to %d bytes, the inputs' cap", len(d), len(kept)), head: gitrange.Head(rng)}
	// The files from the one the cut falls in: each starts at its
	// `diff --git` line.
	for at := 0; at < len(d); {
		next := strings.Index(d[at:], "\ndiff --git ")
		end := len(d)
		if next >= 0 {
			end = at + next + 1
		}
		if end > len(kept) {
			f := diffPath(d[at:end])
			c.files = append(c.files, f)
			if deleted(d[at:end]) {
				if c.gone == nil {
					c.gone = map[string]bool{}
				}
				c.gone[f] = true
			}
		}
		at = end
	}
	c.partly = !strings.HasPrefix(d[len(kept):], "diff --git ")
	first := "`" + c.files[0] + "`"
	if c.partly {
		first += " (cut)"
	}
	c.rest = fmt.Sprintf("the diff of %d %s, from %s on; `git diff %s -- <path>` reads a file's diff", len(c.files), wording.Plural(len(c.files), "file", "files"), first, rng)
	*cuts = append(*cuts, c)
	return kept + "\n[cut]\n", nil
}

// deleted says a file's part of a diff deletes it: its header, before
// its first hunk, says `deleted file mode`.
func deleted(part string) bool {
	for _, l := range strings.Split(part, "\n")[1:] {
		switch {
		case strings.HasPrefix(l, "deleted file mode "):
			return true
		case strings.HasPrefix(l, "--- "), strings.HasPrefix(l, "@@"), strings.HasPrefix(l, "Binary files "):
			return false
		}
	}
	return false
}

// diffPath is the path a file's part of a diff is about, as its
// `diff --git a/<old> b/<new>` line names it: the new one.
func diffPath(part string) string {
	h, _, _ := strings.Cut(part, "\n")
	h = strings.TrimPrefix(h, "diff --git ")
	if _, p, ok := strings.Cut(h, " b/"); ok {
		return p
	}
	if _, p, ok := strings.Cut(h, ` "b/`); ok { // a path git quotes
		return strings.TrimSuffix(p, `"`)
	}
	return h
}

// readTarget reads the issue or merge request the run is on; base and branch
// are those of a merge request.
func readTarget(env []string, cuts *[]cut) (text, base, branch string, err error) {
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
	fmt.Fprintf(&b, "\n## %s\n\n# %s\n\n%s\n\nLabels: %s\n", t, title, capText("target text", body, textCap, "the end of "+t.String()+"'s text, on the forge", cuts), strings.Join(labels, ", "))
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
		*cuts = append(*cuts, cut{said: fmt.Sprintf("target comments: the %d oldest of %d left out, the inputs' cap of %d bytes", start, len(comments), commentsCap),
			rest: fmt.Sprintf("the %d oldest comments of %s, on the forge", start, t)})
		fmt.Fprintf(&b, "\n[%d older comments left out]\n", start)
	}
	for _, c := range comments[start:] {
		b.WriteString("\n### Comment\n\n" + capText("target comment", c, textCap, "the end of this comment, on "+t.String()+" on the forge", cuts) + "\n")
	}
	return b.String(), base, branch, nil
}

// readsRest says the agent ai reads what cut c left out: files at a
// range's head, in a read tree, by an agent that reads files.
func readsRest(c cut, ai string) bool {
	return c.head != "" && agent.ReadsFiles(ai)
}

// leftOut is the task's part on what the inputs' caps left out: each cut,
// where its rest lies, and whether the agent ai reads it.
func leftOut(cuts []cut, ai string) string {
	if len(cuts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## Left out\n\nPast their caps, these inputs were cut; what was left out, and where it lies:\n\n")
	reads, not := false, false
	for _, c := range cuts {
		fmt.Fprintf(&b, "- %s: %s\n", c.said, c.rest)
		for i, f := range c.files {
			var marks []string
			if i == 0 && c.partly {
				marks = append(marks, "cut")
			}
			if c.gone[f] {
				marks = append(marks, "deleted by the range: not in the head's tree, its diff alone reads it")
			}
			mark := ""
			if len(marks) > 0 {
				mark = " (" + strings.Join(marks, "; ") + ")"
			}
			fmt.Fprintf(&b, "  - `%s`%s\n", f, mark)
		}
		if readsRest(c, ai) {
			reads = true
		} else {
			not = true
		}
	}
	if reads {
		b.WriteString("\nThe files left out lie in your working directory, a checkout of the range's head, which Read, Glob and Grep read: when your judgement needs one, read it there, and say in your answer what you read.\n")
	}
	switch {
	case not && reads:
		b.WriteString("\nThe other inputs left out you cannot read: judge from what you were given, and say in your answer that your judgement did not see them.\n")
	case not:
		b.WriteString("\nYou cannot read what was left out: judge from what you were given, and say in your answer that your judgement did not see it.\n")
	}
	return b.String()
}

// sayInputCuts records the cuts the inputs made in the run's in/cuts,
// each with where its rest lies and, when an agent ai judges without it,
// that its judgement did not see the rest.
func sayInputCuts(runDir string, cuts []cut, ai string) error {
	for _, c := range cuts {
		said := c.String()
		switch {
		case ai == "" || ai == "none" || readsRest(c, ai):
		case agent.ReadsFiles(ai):
			said += "; the agent cannot read it: its judgement did not see the rest"
		default:
			said += "; the agent reads no file: its judgement did not see the rest"
		}
		if err := verdict.SayCut(runDir, said); err != nil {
			return err
		}
	}
	return nil
}
