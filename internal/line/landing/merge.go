package landing

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/checks/steer"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/role"
)

// The merge policy (docs/adr/0042-the-engine-merges-by-the-projects-policy.md): `workline follow` turns the forge's own
// auto-merge on for the merge requests a person accepted, their head's
// verdict passed. The forge merges each once its own head is green,
// checking its own rules, none waiting for another; of those it holds
// behind, ownQueue's head alone is updated; no agent called.

// HeadVerdict is the line's verdict on a merge request's head, written by
// the proposing job (`workline route --verdict`), kept by the job that
// writes (`workline follow --verdict`).
type HeadVerdict struct {
	Head     string            `json:"head"`
	Status   string            `json:"status"`
	Steps    []StepStatus      `json:"steps,omitempty"`
	Findings []verdict.Finding `json:"findings,omitempty"`
}

// StepStatus is a step of the line, and how it ended; Findings, those of
// its findings that block, when it did not pass.
type StepStatus struct {
	Name     string            `json:"name"`
	Status   string            `json:"status"`
	Findings []verdict.Finding `json:"findings,omitempty"`
}

// Blocking is the findings of fs that block: no level, or block.
func Blocking(fs []verdict.Finding) []verdict.Finding {
	var out []verdict.Finding
	for _, f := range fs {
		if f.Level == "" || f.Level == "block" {
			out = append(out, f)
		}
	}
	return out
}

// verdictMarker marks the comment saying the line's verdict on a merge
// request's head, edited at each head.
const verdictMarker = "line-verdict"

// Said at most, a step's findings and a finding's message, in runes.
const (
	saidFindings = 10
	saidMessage  = 600
)

// SayVerdict says the line's verdict on its head on merge request id,
// where a person reads it (#1327): blocked, each step that blocked, its
// findings, each saying what lifts it, and what a person can do. Kept in
// one comment edited at each head; a pass is said there only once a block
// was, so a merge request the line passed carries no comment of it.
func SayVerdict(f forge.Forge, id int, v HeadVerdict) error {
	t := forge.Target{Kind: "merge-request", ID: id}
	marker := forge.Marker(verdictMarker)
	if v.Status == verdict.Pass {
		return f.Sticky(t, fmt.Sprintf("**The line passed** on its head (`%s`): no step blocks it.", runner.Short(v.Head)), marker, false)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**The line blocks this head** (`%s`): it does not merge, a person's yes neither, until the line passes on a new head.\n", runner.Short(v.Head))
	// Each step that did not pass, its findings: a passing step's
	// findings with no level (a doc suspect) block nothing.
	said := false
	for _, s := range v.Steps {
		if s.Status == verdict.Pass {
			continue
		}
		said = true
		fmt.Fprintf(&b, "\n- **%s**: %s", s.Name, s.Status)
		sayFindings(&b, s.Findings)
	}
	if !said {
		fmt.Fprintf(&b, "\n- %s", v.red())
	}
	fmt.Fprintf(&b, "\n\n**What a person can do**: mend what each finding says in a new commit, then run the line again on it "+
		"(`workline route merge-request --target merge-request:%d`); a finding that does not fit is answered where its message says "+
		"(an objection on the tester's line, a reply to the reviewer).", id)
	return f.Sticky(t, b.String(), marker, true)
}

// sayFindings adds fs to b, a bullet each, saidFindings at most.
func sayFindings(b *strings.Builder, fs []verdict.Finding) {
	for i, fd := range fs {
		if i == saidFindings {
			fmt.Fprintf(b, "\n  - and %d more, in the line's output", len(fs)-i)
			return
		}
		where := ""
		if fd.Where != "" {
			where = " on `" + fd.Where + "`"
		}
		fmt.Fprintf(b, "\n  - `%s`%s: %s", fd.Rule, where, clipSaid(fd.Message))
	}
}

// clipSaid is s on one line, cut to saidMessage runes.
func clipSaid(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > saidMessage {
		return string(r[:saidMessage]) + "…"
	}
	return s
}

// WriteVerdict writes a head's verdict to file, as JSON.
func WriteVerdict(file string, v HeadVerdict) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

// shortReview are the findings saying a step that needed an agent's
// judgement had none, or not whole: no agent, a lens unanswered, the
// tokens spent. A pass with one is no pass for the merge policy: "an agent
// really answered where the project sets one" (docs/adr/0042-the-engine-merges-by-the-projects-policy.md).
var shortReview = []string{"not-reviewed", "lens-failed", "review-not-whole"}

// short says why the review of a head that passed falls short, "" when it
// does not: the first of shortReview it holds, so a review not whole is
// named alone only when no agent was missing nor failed.
func (v *HeadVerdict) short() string {
	for _, rule := range shortReview {
		for _, f := range v.Findings {
			if f.Rule == rule {
				return fmt.Sprintf("%s(%s): %s", shortSaid, f.Rule, firstSentence(f.Message))
			}
		}
	}
	return ""
}

// shortRules are the rules of shortReview the verdict holds, in that
// order: kept with the verdict, so a person's reading takes a review not
// whole only when it is the one short rule (#1107).
func (v *HeadVerdict) shortRules() []string {
	var rules []string
	for _, rule := range shortReview {
		if slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == rule }) {
			rules = append(rules, rule)
		}
	}
	return rules
}

// blockRules are the rules of the findings that block, kept with a red
// verdict so a later run reads its cause from them, not from its text.
func (v *HeadVerdict) blockRules() []string {
	var rules []string
	for _, f := range v.Findings {
		if (f.Level == "" || f.Level == "block") && !slices.Contains(rules, f.Rule) {
			rules = append(rules, f.Rule)
		}
	}
	return rules
}

// shortSaid opens why a review falls short.
const shortSaid = "its review falls short "

// keptWhy is why as the forge keeps it, the short rules first between
// brackets, "[lens-failed,review-not-whole] its review falls short…":
// first, so a description cut to the forge's length still holds them.
// readRules reads them back; none from a verdict an earlier workline
// kept, whose text named its first short rule only.
func keptWhy(rules []string, why string) string {
	if len(rules) == 0 {
		return why
	}
	return "[" + strings.Join(rules, ",") + "] " + why
}

func readRules(kept string) (rules []string, why string) {
	if !strings.HasPrefix(kept, "[") {
		return nil, kept
	}
	list, why, ok := strings.Cut(kept[1:], "] ")
	if !ok || list == "" {
		return nil, kept
	}
	return strings.Split(list, ","), why
}

// notWhole is a review with a part of the change no agent read, never
// one short for the change's size: the one short review a person's own
// reading takes (#1107).
const notWhole = "review-not-whole"

// waits says why the review of a head that passed is still to come, a
// draft's (verdict.WaitsForReady), "" when it is not.
func (v *HeadVerdict) waits() string {
	for _, f := range v.Findings {
		if f.Rule == verdict.WaitsForReady {
			return "a draft: the rules and gates passed, the AI review waits for it to be marked ready"
		}
	}
	return ""
}

// red says why a head's verdict did not pass.
func (v *HeadVerdict) red() string {
	var rules []string
	for _, f := range v.Findings {
		if (f.Level == "" || f.Level == "block") && !slices.Contains(rules, f.Rule) {
			rules = append(rules, f.Rule)
		}
	}
	var steps []string
	for _, s := range v.Steps {
		if s.Status != verdict.Pass {
			steps = append(steps, s.Name+" "+s.Status)
		}
	}
	why := fmt.Sprintf("the line's verdict on its head is %s", v.Status)
	if len(steps) > 0 {
		why += " (" + strings.Join(steps, ", ") + ")"
	}
	if len(rules) > 0 {
		why += ": " + strings.Join(rules, ", ")
	}
	return why
}

// The classes of a head's verdict, as the policy reads it.
const (
	verdictPass  = "pass"
	verdictShort = "short" // passed, a review short of its agent
	verdictWaits = "waits" // passed, a draft's: the AI review to come once ready
	verdictRed   = "red"
)

// class is the verdict's class for the policy, and why.
func (v *HeadVerdict) class() (string, string) {
	switch {
	case v.Status != verdict.Pass:
		return verdictRed, v.red()
	case v.waits() != "":
		return verdictWaits, v.waits()
	case v.short() != "":
		return verdictShort, v.short()
	}
	return verdictPass, "the line passed, every agent's review whole"
}

func firstSentence(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

// kept is a head's verdict in hand: its class and why, and the rules
// that made its review short, none when unknown.
type kept struct {
	class, why string
	rules      []string
}

// keepVerdict keeps the verdict the file holds on its head where only the
// token `follow` holds writes it (GitHub: the status workline/verdict, by
// the App; a writer's own status is never read), and has it in hand for
// this run: the pipeline that judged the head reads it there (GitLab).
func keepVerdict(m forge.Merger, file string, hand map[string]kept) (verdict.Finding, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return verdict.Finding{}, fmt.Errorf("the verdict to keep: %w", err)
	}
	var v HeadVerdict
	if err := json.Unmarshal(data, &v); err != nil || v.Head == "" || v.Status == "" {
		return verdict.Finding{}, fmt.Errorf("the verdict to keep, %s: no head and status in it (%v)", file, err)
	}
	return keepHead(m, v, hand)
}

// KeepVerdict keeps the line's verdict on its head where m keeps it: the
// local forge's line keeps its own as it runs, no file between (#1322).
func KeepVerdict(m forge.Merger, v HeadVerdict) (verdict.Finding, error) {
	return keepHead(m, v, map[string]kept{})
}

func keepHead(m forge.Merger, v HeadVerdict, hand map[string]kept) (verdict.Finding, error) {
	class, why := v.class()
	var rules []string
	switch class {
	case verdictShort:
		rules = v.shortRules()
	case verdictRed:
		rules = v.blockRules()
	}
	if err := m.KeepVerdict(v.Head, class, keptWhy(rules, why)); err != nil {
		return verdict.Finding{}, err
	}
	hand[v.Head] = kept{class, why, rules}
	return verdict.Finding{Rule: "verdict-kept", Where: runner.Short(v.Head),
		Message: fmt.Sprintf("the line's verdict on %s: %s, %s", runner.Short(v.Head), class, why)}, nil
}

// verdictOf is the verdict on head: in hand, else as the forge keeps it;
// "" none.
func verdictOf(m forge.Merger, hand map[string]kept, head string) (kept, error) {
	if k, ok := hand[head]; ok {
		return k, nil
	}
	class, why, err := m.Verdict(head)
	rules, why := readRules(why)
	return kept{class, why, rules}, err
}

// accepted says whether a label is a person's yes, `workline:accepted`
// as GitHub spells it, `workline::accepted` as GitLab's scoped labels;
// `workline:accepted-whole` is one too.
func accepted(label string) bool {
	return plainAccepted(label) || acceptedWhole(label)
}

// The label of a person's yes who also read the change whole themselves:
// it takes a review not whole (#1107). Apart from `workline:accepted`, so
// a saved filter putting that one in bulk never takes a review short.
const (
	labelAcceptedWhole  = "workline:accepted-whole"
	scopedAcceptedWhole = "workline::accepted-whole"
	acceptedWholeSays   = "A person's yes to merge, who read the pull request whole: it takes a review not whole"
)

// acceptedWholeLabel is the label as the forge's list holds it: scoped on
// GitLab, as `workline::accepted`, whose place it takes there.
func acceptedWholeLabel(f any) string {
	if forge.ScopedLabels(f) {
		return scopedAcceptedWhole
	}
	return labelAcceptedWhole
}

// plainAccepted is `workline:accepted` alone, either spelling.
func plainAccepted(label string) bool {
	return record.Accepted(forge.Issue{Labels: []string{label}})
}

func acceptedWhole(label string) bool {
	return label == labelAcceptedWhole || label == scopedAcceptedWhole
}

// theYes is the last time one of the labels is told by `is` was put by
// someone who may push and merge — GitHub's write access, GitLab's
// Developer —, of those on now; nil when none is on now by such a hand —
// put by another, or taken off since —; ignored, who put one then. Each
// label goes by its own events: one taken off leaves another on.
func theYes(events []forge.LabelEvent, is func(string) bool) (yes, ignored *forge.LabelEvent) {
	on, by := map[string]int{}, map[string]int{}
	for i, e := range events {
		switch {
		case !is(e.Label):
		case !e.Added:
			delete(on, e.Label)
			delete(by, e.Label)
		case e.Writer && !e.Bot && e.Author != "":
			on[e.Label] = i
			delete(by, e.Label)
		default:
			if _, ok := on[e.Label]; !ok {
				by[e.Label] = i
			}
		}
	}
	last := func(at map[string]int) *forge.LabelEvent {
		i := -1
		for _, j := range at {
			i = max(i, j)
		}
		if i < 0 {
			return nil
		}
		return &events[i]
	}
	if yes = last(on); yes != nil {
		return yes, nil
	}
	return nil, last(by)
}

// takenOff is when a yes label was last taken off, and which, "" when
// none was, or one was put again since.
func takenOff(events []forge.LabelEvent) (at, label string) {
	for _, e := range events {
		if accepted(e.Label) {
			at, label = map[bool]string{true: "", false: e.Created}[e.Added], e.Label
		}
	}
	return at, label
}

// later says whether the time a is after b, both RFC 3339 as forges give
// them; compared as written when one does not read.
func later(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	if errA != nil || errB != nil {
		return a > b
	}
	return ta.After(tb)
}

// plus is an RFC 3339 time d later; as written when it does not read.
func plus(at string, d time.Duration) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.Add(d).Format(time.RFC3339Nano)
}

// OwnCommit names the role of a commit workline made, "" when it is none.
// Its trailer is not taken on trust — anyone can write one: a merge is
// workline's only when it merges base, or a commit of base's history, and
// its tree is exactly what workline's own merge of its two parents gives
// (OwnMerge); another commit, only when it changes doc pages alone
// (docPage) and no code role (codeRoles) made it. Else it is judged as a
// person's.
func OwnCommit(repo, commit, base string) string {
	out, err := runner.Git(repo, nil, "log", "-1", "--format=%P%x1f%(trailers:key="+runner.OwnTrailer+",valueonly,separator=%x2c)", commit)
	if err != nil {
		return ""
	}
	parents, role, _ := strings.Cut(out, "\x1f")
	if role = runner.MadeBy(role); role == "" {
		return ""
	}
	switch len(strings.Fields(parents)) {
	case 2:
		if !OwnMerge(repo, commit, base) {
			return ""
		}
	case 1:
		if slices.ContainsFunc(strings.Split(role, ","), func(r string) bool { return slices.Contains(codeRoles, strings.TrimSpace(r)) }) {
			return "" // a code role's commit is code, whatever files it changes
		}
		files, err := gitcmd.Paths(repo, "diff-tree", "--no-commit-id", "--name-only", "-r", commit)
		if err != nil || len(files) == 0 {
			return ""
		}
		for _, f := range files {
			if !docPage(f) {
				return ""
			}
		}
	default:
		return ""
	}
	return role
}

// docPage says whether a path is a doc page the roles write: Markdown, not
// under a tool's folder (.workline, .github, .claude, .cursor), not a file
// that steers agents (AGENTS.md, CLAUDE.md…), and in a role's folder only
// a page for people (rolePage), never a facet the engine gives the agent.
func docPage(path string) bool {
	lower := strings.ToLower(path)
	if !strings.HasSuffix(lower, ".md") {
		return false
	}
	parts := strings.Split(lower, "/")
	for i, p := range parts[:len(parts)-1] {
		switch p {
		case ".workline", ".github", ".claude", ".cursor":
			return false
		case "roles":
			if !rolePage(parts[i+1:]) {
				return false
			}
		}
	}
	return !steer.Agent(lower)
}

// rolePage says whether a path in a role's folder, `roles/<name>/…`, is
// one of its pages for people, never loaded for an agent (the role
// contract's layout): its README.md, a page under its docs/. Its facets —
// persona, knowledge, instruction, policy, lenses, criteria, skills — are not.
func rolePage(rest []string) bool {
	return len(rest) == 2 && rest[1] == "readme.md" || len(rest) > 2 && rest[1] == "docs"
}

// OwnMerge says whether a merge commit is a clean merge of the base, the
// developer's with no agent asked, or BringChecksBack's: its second
// parent base, or in base's history — the base merged in, never another
// branch —, merged into its first, workline's own lines settled
// (docs/adr/0041-workline-settles-its-own-lines-when-the-base-moves.md), and nothing else: its tree exactly the one that merge gives.
func OwnMerge(repo, commit, base string) bool {
	out, err := runner.Git(repo, nil, "rev-list", "--parents", "-n", "1", commit)
	parts := strings.Fields(out)
	if err != nil || len(parts) != 3 || base == "" || !runner.IsAncestor(repo, parts[2], base) {
		return false
	}
	tree, _, theirs, err := settleTree(repo, parts[1], parts[2], func(string) bool { return true })
	if err != nil || len(theirs) > 0 {
		return false
	}
	own, err := runner.Git(repo, nil, "rev-parse", commit+"^{tree}")
	return err == nil && own == tree
}

// ownRecord says whether a commit changes, against its one parent, only
// lines workline writes in the docs (docs/adr/0041-workline-settles-its-own-lines-when-the-base-moves.md): a header's checked,
// judged, judged-in-parts or verified, and derived blocks reading what
// their commands give at the commit (regenerated). A doc's text, another
// header key, a file added, removed, made executable or no doc's: not.
func ownRecord(repo, commit string, isDoc func(string) bool, regenerated func(commit string, docs []string) bool) bool {
	out, err := runner.Git(repo, nil, "rev-list", "--parents", "-n", "1", commit)
	parent := strings.Fields(out)
	if err != nil || len(parent) != 2 || isDoc == nil {
		return false
	}
	// Each change, `:mode mode id id status` then its path.
	raw, err := runner.Git(repo, nil, "diff", "--raw", "--no-renames", "--no-abbrev", "-z", parent[1], commit)
	parts := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	if err != nil || raw == "" || len(parts)%2 != 0 {
		return false
	}
	var blocks []string
	for i := 0; i < len(parts); i += 2 {
		f, file := strings.Fields(parts[i]), parts[i+1]
		if len(f) != 5 || f[4] != "M" || f[0] != ":"+f[1] || !regular(f[1]) || !isDoc(file) {
			return false
		}
		was, ok1 := blob(repo, parent[1], file)
		now, ok2 := blob(repo, commit, file)
		switch {
		case !ok1 || !ok2:
			return false
		case unworked(was) == unworked(now):
		case underived(unworked(was)) == underived(unworked(now)):
			blocks = append(blocks, file)
		default:
			return false
		}
	}
	return len(blocks) == 0 || regenerated != nil && regenerated(commit, blocks)
}

// ownRebuild says whether tip is covered rebuilt on the base by `follow`
// (docs/adr/0034-the-release-fix-follows-its-base.md): one commit on a commit of base's history, its tree exactly
// the change of covered redone on it.
func ownRebuild(repo, covered, tip, base string) bool {
	out, err := runner.Git(repo, nil, "rev-list", "--parents", "-n", "1", tip)
	parts := strings.Fields(out)
	if err != nil || len(parts) != 2 || !runner.IsAncestor(repo, parts[1], base) {
		return false
	}
	tree, clashes, err := redo(repo, parts[1], covered)
	if err != nil || len(clashes) > 0 {
		return false
	}
	own, err := runner.Git(repo, nil, "rev-parse", tip+"^{tree}")
	return err == nil && own == tree
}

// releaseRebuild says why a release tool's rebuilt head, tip, is no more of
// what a person accepted on covered, "" when the yes holds: the rebuild is
// one commit on the base, adding only what the line merged by policy (a
// merged pull request with no person's yes label), its tree the covered
// head's change redone but for the files the release tool's own commit
// changed (its version and changelog). What cannot be read is unknown, and
// needs a yes.
func releaseRebuild(f forge.Forge, o FollowOptions, covered, tip, baseTip string) string {
	repo := o.Repo
	out, err := runner.Git(repo, nil, "rev-list", "--parents", "-n", "1", tip)
	parts := strings.Fields(out)
	if err != nil || len(parts) != 2 || !runner.IsAncestor(repo, parts[1], baseTip) {
		return "it is not one commit on the base"
	}
	parent := parts[1]
	from, err := runner.Git(repo, nil, "merge-base", parent, covered)
	if err != nil {
		return "its base could not be read"
	}
	own := map[string]bool{}
	names, err := runner.Git(repo, nil, "diff", "--name-only", "-z", from, covered)
	if err != nil {
		return "the release tool's files could not be read"
	}
	for _, n := range strings.Split(names, "\x00") {
		if n != "" {
			own[n] = true
		}
	}
	tree, clashes, err := redo(repo, parent, covered)
	switch {
	case err != nil:
		return "the covered change could not be redone on its base"
	case len(clashes) > 0:
		return "`" + clashes[0] + "` no longer applies on its base"
	}
	diff, err := runner.Git(repo, nil, "diff-tree", "-r", "--name-only", "--no-renames", "-z", tree, tip+"^{tree}")
	if err != nil {
		return "its tree could not be compared"
	}
	for _, n := range strings.Split(diff, "\x00") {
		if n != "" && !own[n] {
			return "it changed `" + n + "`, no file of the release tool's own"
		}
	}
	added, err := runner.Git(repo, nil, "rev-list", "--reverse", from+".."+parent)
	if err != nil {
		return "what it added could not be read"
	}
	commits := strings.Fields(added)
	if len(commits) == 0 {
		return ""
	}
	var all []forge.MergeRequest
	if merged, ok := f.(forge.Merged); ok {
		since := time.Now().AddDate(-1, 0, 0)
		if at, err := runner.Git(repo, nil, "log", "-1", "--format=%cI", from); err == nil {
			if t, err := parseTime(at); err == nil {
				since = t.AddDate(0, 0, -1)
			}
		}
		if all, err = merged.MergedSince(since); err != nil {
			all = nil
		}
	}
	by := map[string]forge.MergeRequest{}
	for _, m := range all {
		if m.MergedAs == "" {
			continue
		}
		by[m.MergedAs] = m
		if ps, err := runner.Git(repo, nil, "rev-list", "--parents", "-n", "1", m.MergedAs); err == nil && len(strings.Fields(ps)) == 3 {
			if inner, err := runner.Git(repo, nil, "rev-list", m.MergedAs+"^1.."+m.MergedAs); err == nil {
				for _, c := range strings.Fields(inner) {
					if _, ok := by[c]; !ok {
						by[c] = m
					}
				}
			}
		}
	}
	for _, c := range commits {
		m, ok := by[c]
		switch {
		case !ok:
			return "it added " + commitSaid(repo, c) + ", no merged pull request of it known: it needs a yes"
		case slices.ContainsFunc(m.Labels, accepted):
			return "it added " + commitSaid(repo, c) + ", merged with a person's yes: it needs one"
		case taskAdded(f, m):
			return "it added " + commitSaid(repo, c) + ", a feature or a task: it needs a yes, whatever its labels"
		}
	}
	return ""
}

// releasePushers says why the pushes after the yes are not the release
// tool's own, "" when each is by its App (the pull request's author): a
// rebuild a person pushed keeps no yes, whatever its files. Who pushed is
// the forge's word; none named is not known.
func releasePushers(st forge.MergeState, yes, app string) string {
	if app == "" || len(st.Pushers) != len(st.Pushes) {
		return "who pushed it is not known: it needs a yes"
	}
	for i, p := range st.Pushes {
		if later(p.At, yes) && st.Pushers[i] != app {
			who := "a hand the forge does not name"
			if st.Pushers[i] != "" {
				who = "" + st.Pushers[i]
			}
			return "it was pushed by " + who + ", not the release tool's App"
		}
	}
	return ""
}

// taskAdded says whether a merged pull request is of a feature or a task:
// by the kind of the issue it closes when that says one, else by its title.
// (line imports engine, so the closed issue is read here.)
func taskAdded(f forge.Forge, m forge.MergeRequest) bool {
	known := false
	for _, n := range ClosedIssues(m) {
		is, err := f.Issue(n)
		if err != nil || is == nil {
			continue
		}
		if kind, _ := record.KindOf(is.Labels); kind != "" {
			if kind == record.KindFeature || kind == record.KindTask {
				return true
			}
			known = true
		}
	}
	if known {
		return false
	}
	return featureOrTask(m.Title)
}

// ClosedIssues are the issues a merge request is for: those its text
// closes or is part of, else the one its developer or tester branch
// names, none when none.
func ClosedIssues(m forge.MergeRequest) []int {
	if ids := forge.For("", m.Title, m.Body); len(ids) > 0 {
		return ids
	}
	if n := max(devmark.BranchIssue(m.Branch), testmark.BranchIssue(m.Branch)); n > 0 {
		return []int{n}
	}
	return nil
}

// featureOrTask says whether a title, a conventional commit's, is of a
// feature (`feat`) or a task (`task`): a change that needs a person's yes
// whatever labels its merge request carried.
func featureOrTask(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	i := strings.IndexAny(t, ":(!")
	if i <= 0 {
		return false
	}
	switch t[:i] {
	case "feat", "feature", "task":
		return true
	}
	return false
}

// pushedAfterAt says what was pushed to a merge request after the yes given
// at yes, "" nothing but workline's own: the yes covers the head it was
// given on, as approvals reset on a push (docs/adr/0042-the-engine-merges-by-the-projects-policy.md). The head it was given
// on is the last pushed before it, as the forge says; a forge that does
// not say leaves the commits' own dates, past base. workline's own is
// checked by its tree, never taken on its trailer: `follow`'s update
// (OwnMerge, ownRebuild), or a commit changing only the lines workline
// writes in the docs (ownRecord), as a merge of the base settles them.
// It gives the commit that was pushed too ("" when none is one commit).
func pushedAfterAt(f forge.Forge, o FollowOptions, branch, author string, st forge.MergeState, yes, baseTip, tip string) (string, string, error) {
	repo := o.Repo
	own := func(c string) bool {
		if ownTrailer(repo, c) == "" {
			return false // a person's commit is a person's
		}
		return OwnMerge(repo, c, baseTip) || ownRecord(repo, c, o.IsDoc, func(at string, docs []string) bool { return regenerates(o, at, docs) })
	}
	covered := ""
	for _, p := range st.Pushes {
		if !later(p.At, yes) {
			covered = p.Head
		}
	}
	// Labelled as it was opened: GitLab dates its first version a moment
	// after the label put with it.
	if covered == "" && len(st.Pushes) > 0 && !later(st.Pushes[0].At, plus(yes, time.Minute)) {
		covered = st.Pushes[0].Head
	}
	if covered != "" {
		if covered == tip {
			return "", "", nil
		}
		if _, err := runner.Git(repo, nil, "cat-file", "-e", covered+"^{commit}"); err != nil {
			_, _ = runner.Git(repo, nil, "fetch", "-q", "origin", covered) // gone from the branch, maybe still on the forge
		}
		if !runner.IsAncestor(repo, covered, tip) {
			if strings.HasPrefix(branch, "workline/") && ownRebuild(repo, covered, tip, baseTip) {
				return "", "", nil
			}
			said := fmt.Sprintf("its branch was rewritten (%s, over %s)", runner.Short(tip), runner.Short(covered))
			if o.Release != nil && o.Release(branch) {
				why := releasePushers(st, yes, author)
				if why == "" {
					why = releaseRebuild(f, o, covered, tip, baseTip)
				}
				if why == "" {
					return "", "", nil
				}
				said += ", " + why
			}
			return said, "", nil
		}
		// The base's commits a merge of it brings are no push to judge.
		out, err := runner.Git(repo, nil, "rev-list", "--reverse", covered+".."+tip, "^"+baseTip)
		if err != nil {
			return "", "", err
		}
		for _, c := range strings.Fields(out) {
			if !own(c) {
				return commitSaid(repo, c) + " was pushed", c, nil
			}
		}
		return "", "", nil
	}
	out, err := runner.Git(repo, nil, "log", "--reverse", "--format=%H%x1f%cI", baseTip+".."+tip)
	if err != nil {
		return "", "", err
	}
	for _, l := range strings.Split(out, "\n") {
		c, at, ok := strings.Cut(l, "\x1f")
		if ok && later(at, yes) && !own(c) {
			return commitSaid(repo, c) + " was committed", c, nil
		}
	}
	return "", "", nil
}

// ownTrailer is the role a commit's trailer names, "".
func ownTrailer(repo, c string) string {
	by, _ := runner.Git(repo, nil, "log", "-1", "--format=%(trailers:key="+runner.OwnTrailer+",valueonly,separator=%x2c)", c)
	return runner.MadeBy(by)
}

// commitSaid names a commit by its short id and subject.
func commitSaid(repo, c string) string {
	subject, _ := runner.Git(repo, nil, "log", "-1", "--format=%s", c)
	return fmt.Sprintf("%s (%q)", runner.Short(c), subject)
}

// inLine is a merge request accepted into the base: it merges once its
// own head is green, or waits for its verdict.
type inLine struct {
	where string
	// up brings it up to date with the base when it conflicts, or, clean
	// asked, when it merges clean (upToDate): acted, not merged now.
	up func(clean bool, due string) (bool, error)
	// failed: up said it behind, its developer's round failed at its head.
	failed bool
	// behind says, of a request whose verdict blocks, that its branch is
	// behind the base, merging nothing into it (saysBehind).
	behind      func(due string) (said string, acted bool, err error)
	mr          forge.MergeRequest
	st          forge.MergeState
	ready, held bool // behind its base: weighed to merge, or held otherwise (ownQueue)
}

// upToDate is e.up, none on a request weighed without it.
func (e *inLine) upToDate(clean bool, due string) (bool, error) {
	if e == nil || e.up == nil {
		return false, nil
	}
	return e.up(clean, due)
}

// mergePolicy runs the project's merge policy on the merge requests into
// o.Base, says what it did of each, and sums it up for the run's summary.
func mergePolicy(f forge.Forge, o FollowOptions, local bool, res *runner.Result, hand map[string]kept) (string, error) {
	sum := "merge policy (" + o.Merge + ")"
	m, ok := f.(forge.Merger)
	if !ok {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-unsupported", Level: "warn",
			Message: "this forge has no auto-merge workline can turn on: nothing turned on"})
		return sum + ": the forge has no auto-merge", nil
	}
	if why := forge.MergeToken(f); why != "" {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-token", Level: "warn",
			Message: why + ": nothing turned on"})
		return sum + ": nothing turned on, the token's merges would start no pipeline", nil
	}
	// A yes covers the head it was given on: the forge must hold it there
	// (GitHub: a required status a new head lacks), not a race with the
	// next run.
	why, err := m.Guarded(o.Base)
	switch {
	case errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err):
		return "", err
	case err != nil:
		why = "whether a push after a yes is held could not be read: " + forge.Said(err)
	}
	if why != "" {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-unguarded", Level: "warn",
			Message: why + ": nothing turned on"})
		return sum + ": nothing turned on, a push after a yes would not be held", nil
	}
	// The labels in the forge's list, for a person to put: the yes, in
	// bulk, from a saved filter (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md); the yes of who read it whole,
	// one by one (#1107).
	if b, ok := f.(forge.Backlog); ok {
		for _, l := range [][3]string{
			{record.AcceptedLabel(f), "0e8a16", record.AcceptedSays},
			{acceptedWholeLabel(f), "0b5d1e", acceptedWholeSays},
			{record.LabelSizeLarge, record.SizeColor, record.TierSays(record.TierLarge)},
			{record.LabelSizeXLarge, record.SizeColor, record.TierSays(record.TierXLarge)},
		} {
			err := b.EnsureLabel(l[0], l[1], l[2])
			switch {
			case errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err):
				return "", err
			case err != nil:
				res.Findings = append(res.Findings, verdict.Finding{Rule: "label-not-made", Level: "warn",
					Message: fmt.Sprintf("the label %s could not be made in the forge's list, for a person to put: %v", l[0], err)})
			}
		}
	}
	// Where the policy lists a kind: the App workline's own work comes
	// from, the pages agents read, the kinds that merge alone, those
	// waiting for a person's yes again since a revert or a refused
	// release candidate.
	var n *normal
	if kinds := (&role.Merge{Autonomy: o.Merge, Alone: o.Alone}).Kinds(); len(kinds) > 0 {
		tip, err := remoteTip(o.Repo, o.Base)
		if local {
			tip, err = runner.Git(o.Repo, nil, "rev-parse", "--verify", "refs/heads/"+o.Base)
		}
		if err != nil {
			return "", err
		}
		n = &normal{alone: kinds, local: local}
		if n.app, n.committer, err = forge.App(f); err != nil {
			if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
				return "", err
			}
			n.app = ""
		}
		if n.app == "" {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-app-unknown", Level: "warn",
				Message: "where the merge policy lists a kind, the token is no App's — a person's, or the forge does not say whose —: nothing is taken for workline's own work, every merge request waits for a person's yes"})
		} else {
			if n.steers, err = steer.Files(o.Repo, tip); err != nil {
				return "", err
			}
			if n.demoted, err = demotions(f, o, tip, n.app, local, res); err != nil {
				return "", err
			}
		}
		sum = "merge policy (" + o.Merge + "; " + alone(n) + ")"
	}
	open, err := f.ListMergeRequests()
	if err != nil {
		return "", err
	}
	var line []*inLine
	acts := map[string]int{}
	for _, mr := range open {
		switch {
		case mr.Base != o.Base:
			continue
		case !slices.ContainsFunc(mr.Labels, accepted) && !mr.AutoMerge && !routineCandidate(o, n, mr) && !contributorCandidate(o, n, mr):
			switch {
			case n != nil && o.Release != nil && o.Release(mr.Branch):
				res.Findings = append(res.Findings, verdict.Finding{Rule: "waits-for-a-yes", Where: forge.MergeRef(f, mr.ID),
					Message: "the release tool's: merging it is the decision to release, never made with no person's yes; the label `workline:accepted`"})
			case !mr.Here:
				res.Findings = append(res.Findings, verdict.Finding{Rule: "waits-for-a-yes", Where: forge.MergeRef(f, mr.ID),
					Message: "from a fork: never merged without a person's yes; the label `workline:accepted`"})
			case strings.HasPrefix(mr.Branch, "workline/") && devmark.BranchIssue(mr.Branch) == 0:
				// The line's, not weighed: no role reads a comment on it,
				// so one that waits is said here (#3296).
				if err := heldUnread(f, m, mr, res); err != nil {
					return "", err
				}
			}
			continue
		}
		before := len(res.Findings)
		e, err := weigh(f, m, o, local, mr, res, hand, n)
		if err != nil {
			return "", err
		}
		for _, x := range res.Findings[before:] {
			acts[x.Rule]++
		}
		if e != nil {
			line = append(line, e)
		}
	}
	var names []string
	for _, e := range line {
		if !e.held {
			names = append(names, e.where)
		}
	}
	if len(names) == 0 {
		sum += fmt.Sprintf(": none accepted into %s", o.Base)
	} else {
		sum += fmt.Sprintf(": accepted into %s, %s: each merges once its own head is green", o.Base, strings.Join(names, ", "))
	}
	if n := acts["auto-merge-on"]; n > 0 {
		sum += fmt.Sprintf("; auto-merge turned on for %d", n)
	}
	if n := acts["merged-at-once"]; n > 0 {
		sum += fmt.Sprintf("; %d merged at once", n)
	}
	q := slices.DeleteFunc(slices.Clone(line), func(e *inLine) bool { return !e.st.AutoMerge || !e.st.Behind && !queueUpdated(o, e) })
	if nq, ok := f.(forge.NativeQueue); ok && len(q) > 0 {
		// The forge's own queue or train holds them: a push to one queued
		// there drops it (#2659); workline's own queue stands aside, said once.
		native, err := nq.NativeQueue(o.Base)
		switch {
		case errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err):
			return "", err
		case err != nil:
			res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-state-unread", Level: "warn",
				Message: fmt.Sprintf("whether %s runs the forge's own merge queue or merge train could not be read: workline's own queue updates none of the %d held behind it this run: %s", o.Base, len(q), forge.Said(err))})
			return sum + fmt.Sprintf("; whether %s runs the forge's own merge queue or train is unread: none held behind it updated", o.Base), nil
		case native:
			return sum + fmt.Sprintf("; %s runs the forge's own merge queue or train: workline updates none held behind it", o.Base), nil
		}
	}
	return ownQueue(f, o, res, q, sum)
}

// queueUpdated tells the head the queue updated, no longer behind, its own
// checks running: its tip workline's merge of the base into its branch. It
// keeps its place in ownQueue while they run, so the next is not updated
// before it merges.
func queueUpdated(o FollowOptions, e *inLine) bool {
	if e.st.Behind || e.st.Checks != "pending" || e.st.Head == "" || !e.mr.Here || !strings.HasPrefix(e.mr.Branch, devmark.Branch) {
		return false
	}
	out, err := runner.Git(o.Repo, nil, "log", "-1", "--format=%P%n%s", e.st.Head)
	parents, subject, _ := strings.Cut(out, "\n")
	if err != nil || len(strings.Fields(parents)) != 2 || subject != fmt.Sprintf("Merge branch '%s' into %s", o.Base, e.mr.Branch) {
		return false
	}
	e.ready = true
	return true
}

// ownQueue is workline's merge queue where the forge has none (mergePolicy reads it), those held behind by priority then auto-merge
// time: only its head, held by nothing, is merged up to date, or kept 30 min while pending; sum, said of each.
func ownQueue(f forge.Forge, o FollowOptions, res *runner.Result, q []*inLine, sum string) (_ string, err error) {
	rank, said, head, pos := map[*inLine]int{}, map[string]string{"merge-conflict": "a conflict with " + o.Base, "held-by-conversations": "an open conversation", "persons-comment-open": "a person's comment unanswered", "checks-red": "a red check"}, false, 1
	for _, e := range q {
		for _, id := range ClosedIssues(e.mr) {
			if is, err := f.Issue(id); err == nil && record.Priority(*is) > 0 {
				rank[e] = min(cmp.Or(rank[e], 1<<30), record.Priority(*is))
			}
		}
	}
	slices.SortStableFunc(q, func(a, b *inLine) int {
		return cmp.Or(cmp.Or(rank[a], 1<<30)-cmp.Or(rank[b], 1<<30), strings.Compare(plus(a.st.AutoMergeAt, 0), plus(b.st.AutoMergeAt, 0)))
	})
	for _, e := range q {
		why := map[bool]string{false: "passed over: held"}[e.ready]
		for _, x := range res.Findings {
			why = cmp.Or(map[bool]string{true: "passed over: " + said[x.Rule]}[x.Where == e.where && said[x.Rule] != ""], why)
		}
		switch {
		case why != "":
		case !e.mr.Here || !strings.HasPrefix(e.mr.Branch, devmark.Branch):
			why = "passed over: a person's branch"
		case head:
			pos, why = pos+1, fmt.Sprintf("queued, position %d", pos+1)
		case e.st.Checks == "pending": // kept 30 min from its update, its tip made; kept while that time is unread
			at, unread := runner.Git(o.Repo, nil, "log", "-1", "--format=%cI", e.st.Head)
			head = unread != nil || later(plus(at, 30*time.Minute), clock.Now().Format(time.RFC3339))
			why = map[bool]string{true: "head of the queue, its checks pending since " + cmp.Or(at, "a time unread"), false: "passed over: checks pending past 30 min"}[head]
		default:
			before := len(res.Findings)
			_, up := e.upToDate(true, "its auto-merge on since "+e.st.AutoMergeAt)
			head, err = !e.failed && slices.ContainsFunc(res.Findings[before:], func(x verdict.Finding) bool { return x.Rule == "merge-refused" }), errors.Join(err, up)
			why = map[bool]string{true: "head of the queue, said behind " + o.Base + " for its developer to bring up to date", false: "passed over: not said behind " + o.Base}[head]
			for _, x := range res.Findings[before:] { // a conflict: passed over, said why
				why = cmp.Or(map[bool]string{true: "passed over: " + said[x.Rule]}[!head && said[x.Rule] != ""], why)
			}
			if e.failed { // said behind, but its developer's round failed at this head: a person's
				why = "passed over: its developer's round failed to bring it up to date"
			}
		}
		sum += "; " + e.where + ": " + why
	}
	return sum, err
}

// weigh reads one merge request into the base, accepted or its auto-merge
// on, does what the policy says of it — auto-merge on or off, the yes held
// on its head (Accept) or taken back — and says it; it returns it when it
// is accepted.
func weigh(f forge.Forge, m forge.Merger, o FollowOptions, local bool, mr forge.MergeRequest, res *runner.Result, hand map[string]kept, n *normal) (out *inLine, err error) {
	where := forge.MergeRef(f, mr.ID)
	say := func(rule, level, msg string) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: rule, Level: level, Where: where, Message: msg})
	}
	st, err := m.MergeState(mr)
	if err != nil {
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return nil, err
		}
		say("merge-state-unread", "warn", "its state could not be read, left as it is: "+forge.Said(err))
		return nil, nil
	}
	if st.Closed {
		return nil, nil // closed since it was listed: left alone
	}
	baseTip, tip, err := headTips(o.Repo, o.Base, mr, local)
	switch {
	case err != nil && mr.Here:
		return nil, err
	case err != nil:
		say("merge-state-unread", "warn", fmt.Sprintf("from a fork, its head could not be read, left as it is: %v", err))
		return nil, nil
	case tip == "":
		return nil, nil // its branch is gone
	}
	if mr.Here && strings.HasPrefix(mr.Branch, devmark.Branch) && runner.IsAncestor(o.Repo, baseTip, tip) {
		sayCurrent(f, mr, o.Base, tip, baseTip, say) // said behind before, its head holds the base now
	}
	e := &inLine{where: where, mr: mr, st: st}
	defer func() { // held behind, auto-merge on: in ownQueue, passed over
		if out == nil && err == nil && st.Behind && st.AutoMerge {
			out, e.held = e, true
		}
	}()
	e.up = func(clean bool, due string) (acted bool, err error) {
		acted, e.failed, err = upToDate(f, o, local, mr, baseTip, tip, say, clean, due)
		return acted, err
	}
	e.behind = func(due string) (string, bool, error) {
		return saysBehind(f, o, mr, baseTip, tip, say, due)
	}
	turnedOff := false
	off := func() error {
		if !st.AutoMerge || turnedOff {
			return nil
		}
		_, err := m.AutoMerge(mr, tip, false)
		turnedOff = err == nil
		return err
	}
	// takeBack turns auto-merge off and marks the head not accepted.
	takeBack := func(why string) error {
		if err := off(); err != nil {
			return err
		}
		return m.Accept(tip, false, why)
	}
	// A person's comment on it with no answer holds the merge, whatever
	// the policy says (#1358); their own yes, put after it, answers it.
	open, err := personsCommentOpen(f, mr.ID, st.Labels)
	if err != nil {
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return nil, err
		}
		// Unread, a comment may wait: hold, as for one that waits.
		if st.AutoMerge && st.AutoMergeBot {
			if err := off(); err != nil {
				return nil, err
			}
		}
		say("comments-unread", "warn", "its comments could not be read, so a person's may wait: nothing merges, auto-merge stays off: "+forge.Said(err))
		return nil, nil
	}
	hold := func() (*inLine, error) {
		if st.AutoMerge && st.AutoMergeBot {
			if err := off(); err != nil {
				return nil, err
			}
		}
		return nil, sayHeld(f, mr, open, say)
	}
	// At `normal`, workline's own routine merge request, or a
	// contributor's where the project lets it, no person's yes given:
	// weighed by what it is (routine.go, contributor.go).
	routine := routineCandidate(o, n, mr) || contributorCandidate(o, n, mr)
	w := weighed{mr: mr, st: st, baseTip: baseTip, tip: tip, e: e, say: say, takeBack: takeBack}
	labelled := slices.ContainsFunc(mr.Labels, accepted)
	yes, ignored := theYes(st.Labels, accepted)
	// The yes of a person who also read the change whole themselves, and
	// the plain one: each covers the head it was given on.
	whole, wholeIgnored := theYes(st.Labels, acceptedWhole)
	plain, _ := theYes(st.Labels, plainAccepted)
	// A person's yes is weighed on its head before the hold: one a push
	// made stale is taken off first, so their yes put again is a new one
	// that answers their comment.
	if open != "" && (!labelled || yes == nil || st.Draft) {
		return hold()
	}
	switch {
	case !labelled:
		// Auto-merge on, no label. Turned on while the label was on, the
		// label taken off since: it goes off, the veto by the label. By a
		// person: their own yes, weighed as the label's. By another bot (a
		// dependency bot's own auto-merge): left to it.
		if taken, label := takenOff(st.Labels); taken != "" && st.AutoMergeAt != "" && !later(st.AutoMergeAt, taken) {
			if err := takeBack("the label was taken off"); err != nil {
				return nil, err
			}
			say("auto-merge-off", "", fmt.Sprintf("the label `%s` was taken off since auto-merge was turned on: auto-merge turned off", label))
			return nil, nil
		}
		if st.AutoMergeBot || st.AutoMergeBy == "" {
			if routine {
				return weighRoutine(f, m, o, w, n, hand)
			}
			return nil, nil
		}
		yes = &forge.LabelEvent{Writer: true, Note: forge.Note{Author: st.AutoMergeBy, Created: st.AutoMergeAt}}
		plain, whole = yes, nil
	case yes == nil:
		label, who := mr.Labels[slices.IndexFunc(mr.Labels, accepted)], "a hand the forge does not name"
		if ignored != nil {
			label = ignored.Label
			if ignored.Author != "" {
				who = "" + ignored.Author
			}
		}
		if routine {
			say("label-ignored", "warn", fmt.Sprintf("labelled `%s` by %s, who may not push nor merge here: no yes, weighed as workline's own", label, who))
			return weighRoutine(f, m, o, w, n, hand)
		}
		say("label-ignored", "warn", fmt.Sprintf("labelled `%s` by %s, who may not push nor merge here: no yes, nothing turned on", label, who))
		return nil, nil
	}
	if whole == nil && wholeIgnored != nil {
		who := "a hand the forge does not name"
		if wholeIgnored.Author != "" {
			who = "" + wholeIgnored.Author
		}
		say("label-ignored", "warn", fmt.Sprintf("labelled `%s` by %s, who may not push nor merge here: no reading, only %s's yes counts", wholeIgnored.Label, who, yes.Author))
	}
	by := "" + yes.Author
	if st.Draft {
		// The veto by Draft: auto-merge on goes off, and stays off once
		// it is ready until the label is put again.
		if st.AutoMerge {
			if err := takeBack("marked a draft"); err != nil {
				return nil, err
			}
			say("draft", "", fmt.Sprintf("accepted by %s, then marked a draft: auto-merge turned off, until the label is put again", by))
			return nil, nil
		}
		say("draft", "", fmt.Sprintf("accepted by %s, but a draft: nothing turned on until it is marked ready", by))
		return nil, nil
	}
	// Each yes covers the head it was given on, weighed on its own: a
	// stale one is taken off alone while another covers the head (#1107).
	var stale []*forge.LabelEvent
	pushed, pushedC := "", ""
	for _, g := range []*forge.LabelEvent{plain, whole} {
		if g == nil {
			continue
		}
		p, pc, err := pushedAfterAt(f, o, mr.Branch, mr.Author, st, g.Created, baseTip, tip)
		if err != nil {
			return nil, err
		}
		if p != "" {
			stale, pushed, pushedC = append(stale, g), p, pc
		}
	}
	t := forge.Target{Kind: "merge-request", ID: mr.ID}
	if len(stale) == 1 && plain != nil && whole != nil {
		old, fresh := stale[0], whole
		if old == whole {
			fresh, whole = plain, nil
		}
		var labels []string
		for _, l := range mr.Labels {
			if accepted(l) && acceptedWhole(l) == acceptedWhole(old.Label) {
				labels = append(labels, l)
			}
		}
		if err := f.Label(t, nil, labels); err != nil {
			return nil, err
		}
		body := fmt.Sprintf("**workline took `%s` off**: %s after %s put it, on %s. A yes covers the head it was given on. `%s`, put by %s since, covers the head as it is now (%s).",
			old.Label, pushed, old.Author, old.Created, fresh.Label, fresh.Author, runner.Short(tip))
		if err := forge.Call(f, t, person(f, old.Author), body, forge.Marker("merge-reset="+tip+"/"+old.Label), ""); err != nil {
			return nil, err
		}
		say("accepted-reset", "warn", fmt.Sprintf("%s after %s put `%s`: that label taken off, said in a comment; `%s`, put since, covers its head", pushed, old.Author, old.Label, fresh.Label))
		yes, by = fresh, fresh.Author
	} else if len(stale) > 0 {
		if err := takeBack(pushed + " after the yes: put the label again"); err != nil {
			return nil, err
		}
		var labels []string
		for _, l := range mr.Labels {
			if accepted(l) {
				labels = append(labels, l)
			}
		}
		if len(labels) > 0 {
			if err := f.Label(t, nil, labels); err != nil {
				return nil, err
			}
		}
		took, again := "`"+strings.Join(labels, "`, `")+"`", "Put the label again"
		if len(labels) == 0 { // the person's own auto-merge, their yes
			took, again = "auto-merge", "Turn auto-merge on again"
		}
		body := fmt.Sprintf("**workline took %s off**: %s after %s accepted this merge request, on %s. A yes covers the head it was given on, so its auto-merge is off. %s to accept the head as it is now (%s).",
			took, pushed, by, yes.Created, again, runner.Short(tip))
		body += settlementDiff(o.Repo, pushedC)
		// A call, naming the person whose yes it was: only they give it again (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
		if err := forge.Call(f, t, person(f, yes.Author), body, forge.Marker("merge-reset="+tip), ""); err != nil {
			return nil, err
		}
		say("accepted-reset", "warn", fmt.Sprintf("%s after %s accepted it: the yes and auto-merge taken off, said in a comment", pushed, by))
		if open != "" {
			return hold()
		}
		return nil, nil
	}
	if open != "" {
		return hold()
	}
	if !st.AutoMerge && st.AutoMergeAt != "" && later(st.AutoMergeAt, yes.Created) {
		if err := m.Accept(tip, false, "auto-merge turned off since: put the label again"); err != nil {
			return nil, err
		}
		say("vetoed", "", fmt.Sprintf("auto-merge was turned on after %s's yes, and off since: left off until the label is put again", by))
		return nil, nil
	}
	if st.ChecksUnread != "" {
		say("checks-unread", "warn", "its head's checks could not be read, only the line's verdict counts: "+st.ChecksUnread)
	}
	if st.Checks == "failure" {
		say("checks-red", "warn", fmt.Sprintf("accepted by %s, but a check failed on its head (%s): auto-merge left as it is", by, runner.Short(tip)))
		return nil, nil
	}
	if !mr.Here {
		// A fork's run is the fork's to write: no verdict of it is kept,
		// none read. The person's yes on its head, and its checks all
		// green — its own judge's among them —, are what it goes by (#1043).
		// Its run is the workflow its head holds: one that changes what
		// those checks run, or what steers agents, could turn them green by
		// itself, so the line never arms it; a person merges it by hand.
		if files := forkGuarded(o.Repo, baseTip, tip); files != "" {
			why := "from a fork, it changes what its own checks run or what steers agents (" + files + "): the line never merges it, a person may by hand"
			if st.AutoMerge && st.AutoMergeBot {
				if err := off(); err != nil {
					return nil, err
				}
			}
			if err := m.Accept(tip, false, why); err != nil {
				return nil, err
			}
			say("fork-gate-files", "warn", fmt.Sprintf("accepted by %s, but %s", by, why))
			return nil, nil
		}
		if st.Checks != "success" {
			say("fork-checks-pending", "", fmt.Sprintf("accepted by %s; from a fork, it waits for every check on its head (%s) to pass: no verdict of a fork's run is kept", by, runner.Short(tip)))
			return e, nil
		}
		say("fork-yes", "", fmt.Sprintf("from a fork: the line kept no verdict of its run and read no review of it; %s's yes on its head carries it, its checks all green", by))
		return armed(f, m, o.Repo, mr, tip, st, e, say, by, "its checks passed")
	}
	v, err := verdictOf(m, hand, tip)
	if err != nil {
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return nil, err
		}
		say("verdict-unread", "warn", fmt.Sprintf("accepted by %s; its head's verdict could not be read: %s", by, forge.Said(err)))
		return nil, nil
	}
	ours := st.AutoMerge && st.AutoMergeBot && !later(yes.Created, st.AutoMergeAt)
	switch v.class {
	case "":
		say("verdict-missing", "", fmt.Sprintf("accepted by %s; no verdict of the line on its head (%s) yet: it waits for it", by, runner.Short(tip)))
		return e, nil
	case verdictWaits: // marked ready, the run on ready not done yet
		say("review-to-come", "", fmt.Sprintf("accepted by %s; its head's (%s) verdict is the draft's, %s: it waits for the run on ready", by, runner.Short(tip), v.why))
		return e, nil
	case verdictRed, verdictShort:
		notRead := v.class == verdictShort && slices.Equal(v.rules, []string{notWhole})
		if notRead && whole != nil {
			// A person read it whole: their reading takes the review the
			// reviewer could not make whole, never a check (#1107).
			read := fmt.Sprintf("read whole by %s (%s)", whole.Author, notWhole)
			say("review-read-whole", "warn", fmt.Sprintf("its review is not whole, a part of the change no agent read; `%s`: %s, whose reading stands for the reviewer's", whole.Label, read))
			return armed(f, m, o.Repo, mr, tip, st, e, say, by, read)
		}
		rule := map[string]string{verdictRed: "verdict-red", verdictShort: "review-short"}[v.class]
		then := "auto-merge stays off"
		switch {
		case ours:
			if err := off(); err != nil {
				return nil, err
			}
			then = "auto-merge turned off"
		case st.AutoMerge:
			then = by + "'s auto-merge left on, held by the yes not given"
		}
		switch {
		case notRead:
			then += fmt.Sprintf("; a person who read it whole puts `%s`", acceptedWholeLabel(f))
		case whole != nil && v.class == verdictShort && v.rules == nil:
			then += fmt.Sprintf("; `%s` takes a review whose one short rule is %s, which this verdict, kept by an earlier workline, does not tell: run the line again on its head", whole.Label, notWhole)
		}
		if err := m.Accept(tip, false, v.why); err != nil {
			return nil, err
		}
		say(rule, "warn", fmt.Sprintf("accepted by %s, but %s; %s", by, v.why, then))
		return nil, nil
	}
	if err := resolveAccepted(f, mr, tip, st, yes, say); err != nil {
		return nil, err
	}
	return armed(f, m, o.Repo, mr, tip, st, e, say, by, "its head's verdict passed")
}

// resolveAccepted resolves the reviewer's own warnings still open on a
// head a person accepted, its verdict passed, where the base requires
// every conversation resolved (#2194): their yes takes the findings left
// in them, said in each before it is resolved. Only a warning posted
// before the yes: a block is never taken by a yes, and one posted after
// it was not seen. One another person spoke in, or the yes's author
// after it, stays theirs.
func resolveAccepted(f forge.Forge, mr forge.MergeRequest, tip string, st forge.MergeState, yes *forge.LabelEvent, say func(rule, level, msg string)) error {
	th, ok := f.(forge.Threaded)
	r, resolves := f.(forge.Resolver)
	rules, read := f.(forge.ConversationRules)
	if !ok || !resolves || !read || yes == nil || yes.Created == "" {
		return nil
	}
	by := yes.Author
	unread := func(err error) error {
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return err
		}
		say("thread-not-resolved", "warn", fmt.Sprintf("accepted by %s, its head's verdict passed, but the reviewer's conversations on its lines could not be read, none resolved: %s", by, forge.Said(err)))
		return nil
	}
	threads, err := th.Threads(mr.ID)
	if err != nil {
		return unread(err)
	}
	// A warning of the reviewer's, posted at or before the yes; a
	// person's word in it the yes's author's, given at or before it.
	var open []forge.Thread
	for _, t := range threads {
		if t.Resolved || len(t.Comments) == 0 {
			continue
		}
		first := t.Comments[0]
		if !strings.HasPrefix(strings.TrimSpace(first.Body), "**workline reviewer** · warns ·") || len(forge.LineKeys(first.Body)) == 0 ||
			first.Created == "" || later(first.Created, yes.Created) {
			continue
		}
		open = append(open, t)
	}
	if len(open) == 0 {
		return nil
	}
	if c, err := rules.Conversations(mr.Base); err != nil || !c.Required {
		return nil // they hold nothing, or that is unread: heldByConversations says it
	}
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		return unread(err)
	}
	marker := forge.Marker("accepted-open=" + runner.Short(tip))
	var ids []string
	for _, t := range open {
		if !kept.Wrote(t.Comments[0]) {
			continue
		}
		if slices.ContainsFunc(t.Comments[1:], func(n forge.Note) bool {
			return !kept.Wrote(n) && !n.Bot && strings.TrimSpace(n.Body) != "" &&
				(n.Author != yes.Author || n.Created == "" || later(n.Created, yes.Created))
		}) {
			continue // a person's word in it the yes does not cover: theirs
		}
		if !slices.ContainsFunc(t.Comments, func(n forge.Note) bool { return strings.Contains(n.Body, marker) }) {
			body := fmt.Sprintf("**Resolved on %s's yes**: %s accepted this pull request on its head %s, the line's verdict passed, with this warning open. Their yes takes it.", by, by, runner.Short(tip))
			if err := th.Reply(mr.ID, t.ID, body+"\n\n"+marker); err != nil {
				return unread(err)
			}
		}
		ids = append(ids, t.ID)
	}
	if len(ids) == 0 {
		return nil
	}
	if err := r.Resolve(mr.ID, ids); err != nil {
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return err
		}
		say("thread-not-resolved", "warn", fmt.Sprintf("accepted by %s, its head's verdict passed, but the forge refused to resolve the reviewer's %d conversations on its lines: %s", by, len(ids), forge.Said(err)))
		return nil
	}
	noun := "conversations"
	if len(ids) == 1 {
		noun = "conversation"
	}
	say("accepted-threads-resolved", "", fmt.Sprintf("accepted by %s, its head's verdict passed: the reviewer's %d open %s on its lines resolved, the yes taking their findings", by, len(ids), noun))
	return nil
}

// forkGuarded names the files a fork's change touches, past base, that
// its own run cannot be trusted with — a gate's or CI's, one that steers
// agents —, the rules read at base, at most three then a count; "" none.
// A change that cannot be read names itself.
func forkGuarded(repo, base, tip string) string {
	files, err := gitcmd.Paths(repo, "diff", "--name-only", "--no-renames", base+"..."+tip)
	if err != nil {
		return "its change could not be read"
	}
	rule := contract.BuiltinCode().Guarded(repo, base)
	var hit []string
	for _, p := range files {
		if rule(p) != "" {
			hit = append(hit, p)
		}
	}
	if len(hit) > 3 {
		return fmt.Sprintf("%s and %d more", strings.Join(hit[:3], ", "), len(hit)-3)
	}
	return strings.Join(hit, ", ")
}

// armed holds the yes on a head that passed (passed says how), then turns
// auto-merge on, or merges it now when the forge would.
func armed(f forge.Forge, m forge.Merger, repo string, mr forge.MergeRequest, tip string, st forge.MergeState, e *inLine, say func(rule, level, msg string), by, passed string) (*inLine, error) {
	if err := m.Accept(tip, true, "accepted by "+by+", "+passed); err != nil {
		return nil, err
	}
	if st.AutoMerge {
		return stalled(f, m, repo, mr, tip, st, e, say, fmt.Sprintf("accepted by %s, %s", by, passed))
	}
	if acted, err := e.upToDate(false, "a person's yes on it"); acted || err != nil {
		return nil, err // in conflict with the base: a merge round, not a merge (docs/adr/0067-a-role-request-behind-main-merges-main-in.md)
	}
	merged, err := m.AutoMerge(mr, tip, true)
	switch {
	case errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err):
		return nil, err
	case err != nil:
		say("auto-merge-refused", "warn", fmt.Sprintf("accepted by %s, %s, but the forge refused to turn auto-merge on: %s", by, passed, forge.Said(err)))
		sayRefused(f, mr, tip, "a person's yes on it", err, say)
		return nil, nil
	case merged:
		say("merged-at-once", "", fmt.Sprintf("accepted by %s, %s: merged at once, the forge's rules met already", by, passed))
		sayUnrefused(f, mr, tip, true, say)
		return nil, nil
	}
	say("auto-merge-on", "", fmt.Sprintf("accepted by %s, %s: auto-merge turned on, the forge merges it once its checks pass", by, passed))
	sayUnrefused(f, mr, tip, false, say)
	// Its checks green, the forge not merging it at once: the run that
	// arms it says what holds it, not a later one that may never come (#1417).
	return e, heldByConversations(m, repo, mr, tip, st, say, fmt.Sprintf("accepted by %s, %s", by, passed))
}

// stalled weighs a merge request the policy merges whose auto-merge is on
// already: left to the forge while its rules are not met, merged now once
// the forge says it would merge it. GitHub's auto-merge acts on an event —
// a check ending, a push — and never again once it missed one (#993);
// GitLab's merges once the head's pipeline succeeds, the same now. A merge
// the forge refuses leaves auto-merge on, for the next run.
func stalled(f forge.Forge, m forge.Merger, repo string, mr forge.MergeRequest, tip string, st forge.MergeState, e *inLine, say func(rule, level, msg string), who string) (*inLine, error) {
	if !st.Mergeable {
		// Behind its base, held by the forge: a conflict said for a merge round; else up to date at ownQueue's head.
		e.ready = st.Behind && (st.Checks == "success" || st.Checks == "pending")
		if acted, err := e.upToDate(false, "its auto-merge on since "+st.AutoMergeAt); acted || err != nil {
			return e, err
		}
		if st.Behind && st.Checks != "success" {
			say("behind-not-updated", "", fmt.Sprintf("%s; behind %s and held by the forge, but not updated: its checks are not all green (%s)", who, mr.Base, st.Checks))
		}
		return e, heldByConversations(m, repo, mr, tip, st, say, who)
	}
	merged, err := m.AutoMerge(mr, tip, true)
	switch {
	case errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err):
		return nil, err
	case err != nil:
		say("merge-refused", "warn", fmt.Sprintf("%s; auto-merge on since %s, the forge's rules met, but it refused to merge it now: %s; auto-merge left on", who, st.AutoMergeAt, forge.Said(err)))
		sayRefused(f, mr, tip, "its auto-merge on since "+st.AutoMergeAt, err, say)
		return e, nil
	case merged:
		say("merged-at-once", "", fmt.Sprintf("%s; auto-merge on since %s, but the forge had not merged it, its rules met: merged now", who, st.AutoMergeAt))
		sayUnrefused(f, mr, tip, true, say)
		return nil, nil
	}
	return e, nil
}

// person is login when a person a call may name, else "": a bot, or
// workline's own account, is named by no mention.
func person(f forge.Forge, login string) string {
	if forge.Person(f, login) {
		return login
	}
	return ""
}

// heldByConversations says what holds a merge request the forge does not
// merge, its auto-merge on and its checks green, when conversations on its
// lines are not resolved and its base requires each resolved (#1039):
// each one's place and link, in the run's findings and once a wait on the
// merge request itself, where a person looks. The reviewer resolves its
// own once the code answers them; a person's, or one a person spoke in,
// stays theirs. A base whose rule cannot be read is said as one that may
// require them; a forge that lists no conversation says nothing.
func heldByConversations(m forge.Merger, repo string, mr forge.MergeRequest, tip string, st forge.MergeState, say func(rule, level, msg string), who string) error {
	th, ok := m.(forge.Threaded)
	if !ok || st.Draft || st.Checks != "success" {
		return nil
	}
	base := mr.Base
	if base == "" {
		base = "the base"
	}
	rule := fmt.Sprintf("if %s requires every conversation resolved", base)
	if r, ok := m.(forge.ConversationRules); ok {
		c, err := r.Conversations(mr.Base)
		switch {
		case err == nil && c.Required:
			rule = fmt.Sprintf("%s requires every conversation resolved", base)
		case err == nil && c.Unread == "":
			return nil // they hold nothing
		}
	}
	threads, err := th.Threads(mr.ID)
	if err != nil {
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return err
		}
		say("conversations-unread", "warn", fmt.Sprintf("%s; auto-merge on, its checks green, but the forge does not merge it, and its conversations on lines could not be read: %s", who, forge.Said(err)))
		return nil
	}
	var open []string
	for _, t := range threads {
		if t.Resolved {
			continue
		}
		place := fmt.Sprintf("`%s:%d`", t.Path, t.Line)
		if t.URL != "" {
			place = fmt.Sprintf("[%s:%d](%s)", t.Path, t.Line, t.URL)
		}
		if len(t.Comments) > 0 && t.Comments[0].Author != "" {
			place += " by " + t.Comments[0].Author
		}
		open = append(open, place)
	}
	if len(open) == 0 {
		return nil
	}
	noun, verb := "conversations", "hold"
	if len(open) == 1 {
		noun, verb = "conversation", "holds"
	}
	held := fmt.Sprintf("%d %s on its lines not resolved", len(open), noun)
	say("held-by-conversations", "warn", fmt.Sprintf("%s; auto-merge on, its checks green, but the forge does not merge it: %s %s it, %s: %s", who, held, verb, rule, strings.Join(open, ", ")))
	f, ok := m.(forge.Forge)
	if !ok {
		return nil
	}
	body := fmt.Sprintf("**Held by %s**: its checks are green and auto-merge is on, but %s. The reviewer resolves its own once the code answers them; a person resolves the rest, or answers in them:\n\n- %s",
		held, rule, strings.Join(open, "\n- "))
	// A call: a person resolves them, and only a new comment mails them (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
	whom := person(f, mr.Author)
	if ids := forge.For("", mr.Title, mr.Body); len(ids) > 0 {
		if w := forge.Whom(f, repo, ids[0]); w != "" {
			whom = w
		}
	}
	// Once a wait, not once a head: a push mails nobody again (#2550).
	t := forge.Target{Kind: "merge-request", ID: mr.ID}
	marker, err := waitCallMarker(f, t, "held-by-conversations")
	if err == nil && marker != "" {
		err = forge.Call(f, t, whom, body, marker, "")
	}
	if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
		return err
	}
	if err != nil {
		say("held-not-said", "warn", "could not say on it what holds it: "+forge.Said(err))
	}
	return nil
}

// settlementDiff is what a merge commit's author wrote to settle its
// conflicts, as a comment's text: the lines the commit's tree has over the
// tree git's own merge of its two parents gives, file by file; "" when the
// commit is no merge, or git's merge is the commit's tree.
func settlementDiff(repo, commit string) string {
	if commit == "" {
		return ""
	}
	out, err := runner.Git(repo, nil, "rev-list", "--parents", "-n", "1", commit)
	parts := strings.Fields(out)
	if err != nil || len(parts) != 3 {
		return ""
	}
	// git's own merge, its conflicts written as markers in the files.
	cmd := exec.Command("git", "-C", repo, "merge-tree", "--write-tree", "-z", "--no-messages", parts[1], parts[2])
	raw, err := cmd.Output()
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.ExitCode() != 1) {
		return ""
	}
	tree, _, _ := strings.Cut(string(raw), "\x00")
	if tree == "" {
		return ""
	}
	diff, err := runner.Git(repo, nil, "diff", "-U0", "--no-color", "--no-renames", "--no-ext-diff", tree, commit)
	if err != nil || diff == "" {
		return ""
	}
	const max = 200
	var b strings.Builder
	n := 0
	header, open := false, false
	file := ""
	// A fence longer than any run of tildes opening an added line, so no
	// line the agent wrote closes it.
	fence := "~~~"
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "+") {
			// The longest run anywhere: a closing fence may be indented.
			run, cur := 0, 0
			for _, r := range l[1:] {
				if r == '~' {
					cur++
					if cur > run {
						run = cur
					}
				} else {
					cur = 0
				}
			}
			for len(fence) <= run {
				fence += "~"
			}
		}
	}
	closeFence := func() {
		if open {
			b.WriteString(fence + "\n")
			open = false
		}
	}
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			closeFence()
			header, file = true, ""
		case header && strings.HasPrefix(l, "+++ "):
			if f := strings.TrimPrefix(l, "+++ "); f != "/dev/null" {
				file = strings.TrimPrefix(f, "b/")
			}
		case strings.HasPrefix(l, "@@"):
			header = false
		case !header && strings.HasPrefix(l, "+"):
			if n++; n > max {
				continue
			}
			if !open {
				fmt.Fprintf(&b, "\n`%s`:\n\n%s\n", file, fence)
				open = true
			}
			b.WriteString(l[1:] + "\n")
		}
	}
	closeFence()
	if n == 0 {
		return ""
	}
	if n > max {
		fmt.Fprintf(&b, "\n(%d more lines)\n", n-max)
	}
	return "\n\nWhat the agent wrote to settle the conflict, over git's own merge:\n" + b.String()
}

// commentOpenMarker keeps the comment that says a person's comment waits.
const commentOpenMarker = "person-comment-open"

// sayHeld says, in one comment kept with commentOpenMarker, that a
// person's comment holds the merge request, and what lifts the hold.
// Only the developer reads a comment, on its own merge requests; on
// any other, no role will answer it (#3296).
func sayHeld(f forge.Forge, mr forge.MergeRequest, open string, say func(rule, level, msg string)) error {
	yes := "the yes of the person who wrote it, the label `" + record.AcceptedLabel(f) + "` put after it"
	body := "**Held**: a person's comment on this merge request has no answer yet (" + open + "). It does not merge until the developer answers it, with a commit that adds the test or a reply that names the test that guards the case, or until " + yes + "."
	why := "until the developer answers it or its writer's yes is put after it"
	if devmark.BranchIssue(mr.Branch) == 0 {
		body = "**Held**: a person's comment on this merge request has no answer yet (" + open + "). No role reads comments on this merge request: none will answer it. It does not merge until " + yes + ". For a correction, open an issue that asks for it."
		why = "no role reads it: until its writer's yes is put after it"
	}
	if err := f.Sticky(forge.Target{Kind: "merge-request", ID: mr.ID}, body, forge.Marker(commentOpenMarker), true); err != nil {
		return err
	}
	say("persons-comment-open", "warn", "a person's comment ("+open+") has no answer: nothing merges, auto-merge stays off, "+why)
	return nil
}

// heldUnread says a person's comment waits on a merge request of the
// line follow does not weigh, as weigh's hold does: its comments read
// as weigh reads them, a state or comments unread said and left.
func heldUnread(f forge.Forge, m forge.Merger, mr forge.MergeRequest, res *runner.Result) error {
	say := func(rule, level, msg string) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: rule, Level: level, Where: forge.MergeRef(f, mr.ID), Message: msg})
	}
	st, err := m.MergeState(mr)
	if err == nil && !st.Closed {
		var open string
		if open, err = personsCommentOpen(f, mr.ID, st.Labels); err == nil && open != "" {
			return sayHeld(f, mr, open, say)
		}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err):
		return err
	}
	say("comments-unread", "warn", "its comments could not be read, so a person's may wait: "+forge.Said(err))
	return nil
}

// namesTest tells a reply that names a test, or a commit that adds one:
// "no" alone, or the bare word "test" or "commit", does not answer a
// person's comment. It takes an identifier: test_x, x_test, TestX, a path
// under tests/, a x.test.y file, or a commit hash.
var namesTestRe = regexp.MustCompile(`\btest_\w+|\b\w+_test\b|\bTest[A-Z]\w*|\b\w+\.(?:test|spec)\.\w+|(?:^|[\s` + "`" + `(])(?:\S*/)?tests?/\S+|\b[0-9a-f]{7,40}\b`)

// isReply tells a role's reply, a run's comment or the tester's answer,
// from the engine's statuses and the records that mention tests.
func isReply(body string) bool {
	return strings.Contains(body, "<!-- workline:run=") || strings.Contains(body, forge.Marker("tester-answer"))
}

func namesTest(body string) bool {
	for _, m := range namesTestRe.FindAllString(body, -1) {
		// A hash holds a digit: a word of letters a-f ("defaced") is not one.
		if strings.Trim(m, "0123456789abcdef") == "" && !strings.ContainsAny(m, "0123456789") {
			continue
		}
		return true
	}
	return false
}

// answeredByTheirYes tells a person's comment their own yes answered: a
// yes they put at or after it that they have not taken off themselves
// since. One a bot took off, the line on a push, still answers it: the
// new head waits for a new yes, the comment stays answered, as the
// trace an assistant writes before a yes put in the person's name.
func answeredByTheirYes(n forge.Note, labels []forge.LabelEvent) bool {
	if n.Author == "" || n.Created == "" {
		return false
	}
	// Each yes label on its own: swapping one for another keeps the yes.
	answered := map[string]bool{}
	for _, e := range labels {
		switch {
		case !accepted(e.Label):
		case e.Added && e.Writer && !e.Bot && e.Author == n.Author &&
			e.Created != "" && !later(n.Created, e.Created):
			answered[e.Label] = true
		case !e.Added && !e.Bot:
			// Taken off by a person, or by whom the forge does not say:
			// that yes no longer answers it.
			delete(answered, e.Label)
		}
	}
	return len(answered) > 0
}

// personsCommentOpen says, quoted short, the first person's comment on a
// merge request that no role has answered: a comment of the request or a
// conversation on a line, left by a person of the project. A role's own
// comment after it answers it, the line's verdict and this hold apart; so
// does the yes of the person who wrote it, put at or after it: it covers
// what they said before it, as the trace of a yes put in their name
// (answeredByTheirYes). A bot taking that yes off on a push asks for a new yes,
// it does not reopen what it answered; the person taking it off
// themselves does. "" when none waits.
func personsCommentOpen(f forge.Forge, id int, labels []forge.LabelEvent) (string, error) {
	t := forge.Target{Kind: "merge-request", ID: id}
	theirs := func(n forge.Note) bool { return answeredByTheirYes(n, labels) }
	b, ok := f.(forge.Backlog)
	var notes []forge.Note
	var err error
	if ok {
		notes, err = b.Notes(t)
	}
	if ok && err != nil && !errors.Is(err, forge.ErrAuthorsUnknown) {
		return "", err
	}
	// wrote: workline's own account wrote a comment. A comment is the
	// engine's own only when it wrote it and it holds a marker: a person's
	// quoting a marker's name is a person's (#2669). Who its own account
	// is, is read only for a comment holding a marker (forge.Engines asks
	// wrote then only); a forge that cannot say tells them by their text
	// alone, as before, and the check does not fail on it.
	var known func(forge.Note) bool
	wrote := func(n forge.Note) bool {
		if known == nil {
			known = forge.ByText
			if k, err := forge.KeptOf(f, notes); err == nil {
				known = k.Wrote
			}
		}
		return known(n)
	}
	if ok && err == nil {
		own := func(n forge.Note) bool { return n.Own || forge.Engines(wrote, n) }
		// A role's reply: a note of a run, not a status of the engine or
		// the tester's record, that names a test.
		answers := func(n forge.Note) bool {
			return own(n) && isReply(n.Body) && namesTest(n.Body)
		}
		for i, n := range notes {
			if !n.Insider || n.Bot || own(n) || strings.TrimSpace(n.Body) == "" || theirs(n) {
				continue
			}
			if !slices.ContainsFunc(notes[i+1:], answers) {
				return clipSaid(strings.TrimSpace(n.Body)), nil
			}
		}
	}
	th, ok := f.(forge.Threaded)
	if !ok {
		return "", nil
	}
	threads, err := th.Threads(id)
	if err != nil {
		return "", err
	}
	// allTheirs: every person's comment in the thread is the yes author's,
	// given at or before the yes; another person's still waits for a role.
	allTheirs := func(c forge.Thread) bool {
		for _, n := range c.Comments {
			if n.Insider && !n.Bot && !n.Own && strings.TrimSpace(n.Body) != "" &&
				!forge.Engines(wrote, n) && !theirs(n) {
				return false
			}
		}
		return true
	}
	for _, c := range threads {
		if c.Resolved || !testmark.PersonsThread(c, wrote) || allTheirs(c) {
			continue
		}
		if last := c.Comments[len(c.Comments)-1]; !isReply(last.Body) || !namesTest(last.Body) {
			return clipSaid(strings.TrimSpace(c.Comments[0].Body)), nil
		}
	}
	return "", nil
}
