package acts

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	roleyaml "github.com/JN0V/workline/internal/runner/role" // its role.yaml read: the name role is a variable here
)

// splitAfterTests says why a ready's `too-big` does not hold on is, ""
// when it does (#1212): a bug the run was told to size in refine, which
// may be split, its tests not yet written. Readied so, it goes to its
// tests, and the line asks its split once they are.
func (p *Plan) splitAfterTests(is forge.Issue, c record.Proposal) string {
	if kind, _ := record.KindOf(is.Labels); kind != record.KindBug || p.config.Tested == nil {
		return "only a bug goes to its tests before its split, where the line runs the tester"
	}
	if c.Issue != p.config.Sized || !slices.Contains(is.Labels, record.LabelToRefine) {
		return fmt.Sprintf("#%d's size was not asked in this run, in refine", c.Issue)
	}
	if SplitOff(p.config) {
		return "this project allows no splits"
	}
	if record.ParentOfPart(is.Body) > 0 {
		return "a part of a split is never split again"
	}
	tested, err := p.config.Tested(c.Issue)
	switch {
	case err != nil:
		return "the tester's Drafts could not be read (" + err.Error() + ")"
	case tested:
		return "its tests are written already: split it now, or grant it"
	}
	return ""
}

// SplitChildren is the default of `split-children`, about how many
// children a split makes: past it, the split is kept, said with the
// agent's reason (a count is an indicator, never a refusal on its own).
const SplitChildren = 6

// titleChars is the longest title a forge takes, an issue's or a
// milestone's: GitLab's 255, GitHub's issue 256. Past it the act cannot
// land: it is dropped, the agent told to reword it.
const titleChars = 255

// TitleChars and MilestoneChars are the defaults of `title-chars` and
// `milestone-chars`, about how long an issue's title and a milestone's
// read well: past them, the act is kept, said with the agent's reason.
const TitleChars, MilestoneChars = 120, 60

// titleRefused is said of a title that cannot land: empty, of several
// lines, or past what a forge takes.
var titleRefused = fmt.Sprintf("a title is one line, %d characters at most, what a forge takes: reword it shorter", titleChars)

// past checks value against the count name runs with, at, as role.yaml
// declares it (role.CountOf on record.Config.Counts): past it, the act is
// noted, said in the count's sentence with the agent's reason once the
// act passes its checks (Decide); never dropped on the count, whatever
// its mode or a cap then makes of it. of says what was counted where the
// act's issue does not.
func (p *Plan) past(c *record.Proposal, rule, name string, at, value int, of string) {
	if o, past := roleyaml.CountOf(p.config.Counts, record.Keeper, name).Over(at, value); past {
		o.Of = of
		p.pastSaid = append(p.pastSaid, o.Finding(rule, c.Where(), count.Kept(c.Why), ""))
	}
}

// pastTitle checks a title against the count name, its characters.
func (p *Plan) pastTitle(c *record.Proposal, rule, name, title string, at int) {
	p.past(c, rule, name, at, utf8.RuneCountInString(title), fmt.Sprintf("in %q", title))
}

// checkSplitRename checks a split or a rename against the issue as it is
// (ADR-0022): a title of one line, a child with its four sections and the
// files its scope names.
func (p *Plan) checkSplitRename(repo string, c *record.Proposal) (rule, why string) {
	if c.Do != "split" && c.Do != "rename" {
		return "", ""
	}
	is, ok := p.issues[c.Issue]
	if !ok {
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	}
	if c.Do == "rename" {
		c.Before = is.Title
		t := strings.TrimSpace(c.Title)
		switch {
		case !oneLine(t):
			return "rename-title", titleRefused
		case t == strings.TrimSpace(is.Title):
			return "title-same", "it has this title already"
		}
		p.pastTitle(c, "rename-title", "title-chars", t, p.config.TitleChars)
		return "", ""
	}
	if c.TooBig && (c.Issue != p.config.Sized || !p.config.SizeAsked && !slices.Contains(is.Labels, record.LabelToRefine)) {
		// Past its size only where the run was told to judge it (ADR-0064,
		// §2): the issue the event names, asked on its size or in refine.
		return "too-big-unasked", fmt.Sprintf("#%d's size was not asked in this run: `too-big` holds only on the issue the line woke the role on, asked on its size or predicted in refine; `split` keeps its mode", c.Issue)
	}
	if !c.TooBig && p.asked[c.Issue] && SplitOff(p.config) {
		// A person asked a split, and the project set `split` off itself.
		return "split-off", fmt.Sprintf("a person asked a split of #%d, and this project set `split` off itself: no split; its text is left as it is", c.Issue)
	}
	if c.TooBig && SplitOff(p.config) {
		// The project turned split off itself: never on for a size
		// (ADR-0064, §3, the panel of 2026-11-08).
		return "split-off", fmt.Sprintf("this project set `split` off itself: no split, even past its size; grant #%d `size` `%s`, or leave it to a person", c.Issue, record.TierLarge)
	}
	if parent := record.ParentOfPart(is.Body); c.TooBig && parent > 0 {
		// Split depth 1 (ADR-0064, §4): a part may be granted a size,
		// never split again for it.
		return "split-depth", fmt.Sprintf("it is a part of #%d already: a part is never split for its size; grant it `size` `%s`, or leave it to a person", parent, record.TierLarge)
	}
	if kind, _ := record.KindOf(is.Labels); kind == record.KindBug && p.config.Tested != nil && c.Ticked == "" && !p.sizeAsked(c.Issue) {
		// A bug goes to its tests first (#1212): the tester writes the
		// reporter's symptom as a red test on its Draft, then it is
		// split; at its closing, that test is run on the default branch.
		// Blocked and asked on its size, it may be split with none: the
		// tester's own run crossed it, and each part gets its tests.
		tested, err := p.config.Tested(c.Issue)
		switch {
		case err != nil:
			return "bug-tests-unread", fmt.Sprintf("#%d is a bug, split once its reproduction test is written, and the tester's Drafts could not be read (%v): not split", c.Issue, err)
		case !tested:
			return "bug-tests-first", fmt.Sprintf("#%d is a bug: it is split once the tester wrote its reproduction test, on its Draft; `ready` it with `too-big: true`: it goes to its tests, and the line asks its split once they are written", c.Issue)
		}
	}
	if len(c.Into) < 2 {
		return "split-size", "a split makes 2 issues or more"
	}
	p.past(c, "split-size", "split-children", p.config.SplitChildren, len(c.Into), "")
	keys := map[string]bool{}
	for i, ch := range c.Into {
		if !oneLine(strings.TrimSpace(ch.Title)) {
			return "split-title", "each child's " + titleRefused
		}
		p.pastTitle(c, "split-title", "title-chars", strings.TrimSpace(ch.Title), p.config.TitleChars)
		if key := SplitKey(c.Issue, ch.Title); keys[key] {
			return "split-title", fmt.Sprintf("%q: two children have this title; each is a need of its own", ch.Title)
		} else {
			keys[key] = true
		}
		for _, sec := range []struct {
			field worktext.Meaning
			text  string
		}{{worktext.Need, ch.Need}, {worktext.Validation, ch.Validation}, {worktext.Scope, ch.Scope}} {
			if strings.TrimSpace(sec.text) == "" {
				return "split-sections", fmt.Sprintf("%q has no %s: each child has its %s, %s and %s", ch.Title, sec.field, worktext.Name(worktext.Need), worktext.Name(worktext.Validation), worktext.Name(worktext.Scope))
			}
		}
		if len(ch.Sources) == 0 {
			return "sources-unknown", fmt.Sprintf("not split: the part %q names no file of the repository for its %s", ch.Title, worktext.Name(worktext.Scope))
		}
		p.past(c, "sources-unknown", "sources-named", p.config.SourcesNamed, len(ch.Sources), fmt.Sprintf("in the part %q", ch.Title))
		for _, k := range ch.After {
			if k < 1 || k > len(c.Into) || k == i+1 {
				return "split-after", fmt.Sprintf("%q: `after` names the other children it waits on, by their place in the split, 1 to %d", ch.Title, len(c.Into))
			}
		}
		for _, s := range ch.Sources {
			path, _, _ := strings.Cut(s, "#")
			if out, err := exec.Command("git", "-C", repo, "cat-file", "-t", "HEAD:"+path).Output(); path == "" || err != nil || strings.TrimSpace(string(out)) != "blob" {
				return "sources-unknown", fmt.Sprintf("not split: %q, named for a part, is not in the repository", path)
			}
		}
	}
	edges := map[int][]int{}
	for i, ch := range c.Into {
		edges[i+1] = ch.After
	}
	for i := range c.Into {
		for _, k := range c.Into[i].After {
			if reaches(edges, k, i+1) {
				return "split-after", fmt.Sprintf("%q and %q wait on each other: a cycle", c.Into[i].Title, c.Into[k-1].Title)
			}
		}
	}
	return "", ""
}

// oneLine says whether a title can land: one line, not past what a forge
// takes.
func oneLine(t string) bool {
	return t != "" && utf8.RuneCountInString(t) <= titleChars && !strings.Contains(t, "\n")
}

// SplitKey is the marker key of a split's child: its parent and its
// title, so a split run again finds the children it opened.
func SplitKey(parent int, title string) string {
	return fmt.Sprintf("split=%d/%s", parent, strings.TrimPrefix(record.TitleKey(title), "issue=title#"))
}

// ChildBody is a split's child's body: a line naming its parent, then its
// four sections, the need and how it is accepted as drafts; and the
// headings it wrote, for its state.
func ChildBody(parent int, ch record.Child, role string) (string, []string) {
	body, added, _ := Refine(fmt.Sprintf("Part of #%d.", parent), record.Proposal{Need: ch.Need, Verification: ch.Verification, Validation: ch.Validation, Scope: ch.Scope}, role)
	return body, added
}

// SubIssuesHeading heads the task list of a parent's children, on a forge
// without sub-issues.
const SubIssuesHeading = "## Sub-issues"

// ListChildren is a parent's body with its children as a task list under
// SubIssuesHeading: added after its text, or the list already there
// rewritten.
func ListChildren(body string, ids []int) string {
	var list []string
	for _, id := range ids {
		list = append(list, fmt.Sprintf("- [ ] #%d", id))
	}
	text := strings.Join(list, "\n")
	body, footer := worktext.Footer(body)
	if _, ok := worktext.Sections(body)["Sub-issues"]; ok {
		return worktext.WithFooter(fill(body, "Sub-issues", text), footer)
	}
	return worktext.WithFooter(strings.TrimRight(body, " \r\n")+"\n\n"+SubIssuesHeading+"\n\n"+text, footer)
}

// checkSize checks a size act: before the issue's state is read (st
// nil), `large` alone — `x-large` is a person's answer —, on an open
// issue whose tier is lower; once read, that the role never granted it
// before: a person who took the label off decided.
func (p *Plan) checkSize(c *record.Proposal, st *record.State) (rule, why string) {
	is, ok := p.issues[c.Issue]
	switch {
	case !ok:
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	case st != nil && st.Size != "":
		return "size-once", fmt.Sprintf("the role granted it `%s` once already: never again; a person's removal stands", record.TierLabel(st.Size))
	case st != nil:
		return "", ""
	}
	c.Tier = strings.ToLower(strings.TrimSpace(c.Tier))
	switch {
	case c.Tier == record.TierXLarge:
		return "size-person", "`x-large` is a person's answer, never the role's: grant `large`, or leave the issue blocked for a person"
	case c.Tier != record.TierLarge:
		return "size-unknown", fmt.Sprintf("`%s` is no tier the role grants: `%s`", c.Tier, record.TierLarge)
	case record.SizeTier(is.Labels) != "":
		return "size-kept", fmt.Sprintf("its label `%s` says its tier already: a tier only goes up, and past `%s` a person's", record.TierLabel(record.SizeTier(is.Labels)), record.TierLarge)
	}
	return "", ""
}

// SplitOff says whether the project turned `split` off itself, writing
// its mode, not by the role's default: no split then, even past an
// issue's size (ADR-0064, §3). A `split: {weigh-at: 3}` alone writes no mode.
func SplitOff(c record.Config) bool {
	s, ok := c.Acts["split"]
	return ok && s.Mode == record.Off && slices.Contains(c.ModeSet, "split")
}

// RenameOff says whether the project turned `rename` off itself, writing
// its mode, not by the role's default (SplitOff).
func RenameOff(c record.Config) bool {
	s, ok := c.Acts["rename"]
	return ok && s.Mode == record.Off && slices.Contains(c.ModeSet, "rename")
}
