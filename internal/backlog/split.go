package backlog

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// splitAfterTests says why a ready's `too-big` does not hold on is, ""
// when it does (#1212): a bug the run was told to size in refine, which
// may be split, its tests not yet written. Readied so, it goes to its
// tests, and the line asks its split once they are.
func (p *Plan) splitAfterTests(is forge.Issue, c Proposal) string {
	if kind, _ := KindOf(is.Labels); kind != KindBug || p.config.Tested == nil {
		return "only a bug goes to its tests before its split, where the line runs the tester"
	}
	if c.Issue != p.config.Sized || !slices.Contains(is.Labels, LabelToRefine) {
		return fmt.Sprintf("#%d's size was not asked in this run, in refine", c.Issue)
	}
	if p.config.SplitOff() {
		return "this project allows no splits"
	}
	if ParentOfPart(is.Body) > 0 {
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

// maxChildren bounds the children of one split.
const maxChildren = 6

// checkSplitRename checks a split or a rename against the issue as it is
// (ADR-0022): a title of one line, a child with its four sections and the
// files its scope names.
func (p *Plan) checkSplitRename(repo string, c *Proposal) (rule, why string) {
	if c.Do != "split" && c.Do != "rename" {
		return "", ""
	}
	is, ok := p.issues[c.Issue]
	if !ok {
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	}
	if c.Do == "rename" {
		c.Before = is.Title
		switch t := strings.TrimSpace(c.Title); {
		case !oneLine(t):
			return "rename-title", "a title is one line, 120 characters at most"
		case t == strings.TrimSpace(is.Title):
			return "title-same", "it has this title already"
		}
		return "", ""
	}
	if c.TooBig && (c.Issue != p.config.Sized || !p.config.SizeAsked && !slices.Contains(is.Labels, LabelToRefine)) {
		// Past its size only where the run was told to judge it (ADR-0064,
		// §2): the issue the event names, asked on its size or in refine.
		return "too-big-unasked", fmt.Sprintf("#%d's size was not asked in this run: `too-big` holds only on the issue the line woke the role on, asked on its size or predicted in refine; `split` keeps its mode", c.Issue)
	}
	if !c.TooBig && p.asked[c.Issue] && p.config.SplitOff() {
		// A person asked a split, and the project set `split` off itself.
		return "split-off", fmt.Sprintf("a person asked a split of #%d, and this project set `split` off itself: no split; its text is left as it is", c.Issue)
	}
	if c.TooBig && p.config.SplitOff() {
		// The project turned split off itself: never on for a size
		// (ADR-0064, §3, the panel of 2026-11-08).
		return "split-off", fmt.Sprintf("this project set `split` off itself: no split, even past its size; grant #%d `size` `%s`, or leave it to a person", c.Issue, TierLarge)
	}
	if parent := ParentOfPart(is.Body); c.TooBig && parent > 0 {
		// Split depth 1 (ADR-0064, §4): a part may be granted a size,
		// never split again for it.
		return "split-depth", fmt.Sprintf("it is a part of #%d already: a part is never split for its size; grant it `size` `%s`, or leave it to a person", parent, TierLarge)
	}
	if kind, _ := KindOf(is.Labels); kind == KindBug && p.config.Tested != nil && c.Ticked == "" && !p.sizeAsked(c.Issue) {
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
	if len(c.Into) < 2 || len(c.Into) > maxChildren {
		return "split-size", fmt.Sprintf("a split makes 2 to %d issues", maxChildren)
	}
	keys := map[string]bool{}
	for i, ch := range c.Into {
		if !oneLine(strings.TrimSpace(ch.Title)) {
			return "split-title", "each child's title is one line, 120 characters at most"
		}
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
		if len(ch.Sources) == 0 || len(ch.Sources) > maxSources {
			return "sources-unknown", fmt.Sprintf("not split: the part %q names no file of the repository (1 to %d) for its %s", ch.Title, maxSources, worktext.Name(worktext.Scope))
		}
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

func oneLine(t string) bool {
	return t != "" && utf8.RuneCountInString(t) <= 120 && !strings.Contains(t, "\n")
}

func IssueList(ids []int) string {
	var out []string
	for _, id := range ids {
		out = append(out, fmt.Sprintf("#%d", id))
	}
	return strings.Join(out, ", ")
}

// SplitKey is the marker key of a split's child: its parent and its
// title, so a split run again finds the children it opened.
func SplitKey(parent int, title string) string {
	return fmt.Sprintf("split=%d/%s", parent, strings.TrimPrefix(TitleKey(title), "issue=title#"))
}

// ChildBody is a split's child's body: a line naming its parent, then its
// four sections, the need and how it is accepted as drafts; and the
// headings it wrote, for its state.
func ChildBody(parent int, ch Child, role string) (string, []string) {
	body, added, _ := Refine(fmt.Sprintf("Part of #%d.", parent), Proposal{Need: ch.Need, Verification: ch.Verification, Validation: ch.Validation, Scope: ch.Scope}, role)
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
