package forge

// The open issues, of any label or bearing one, one page: a role's
// `issues` input
// (the inputs a role may declare: §2 "Inputs, from a short fixed list"
// of the decision record docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md).
// Read only.

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
)

// LabeledPageSize is how many issues a page of OpenLabeled holds at most.
const LabeledPageSize = 100

// Labeled is a forge that lists its open issues bearing a label, one page.
type Labeled interface {
	// OpenLabeled lists the open issues bearing label, of any label or
	// none when label is "", merge requests left out, LabeledPageSize at
	// most, each with its number, title and labels: one call, the rest
	// not read.
	OpenLabeled(label string) ([]Issue, error)
}

var _ = []Labeled{&github{}, &gitlab{}, &Fake{}}

// ErrNoLabeled: the forge lists no issues by label (a forge kept in this
// clone, a command's).
var ErrNoLabeled = errors.New("this forge lists no issues by label")

// OpenLabeled is f's open issues bearing label, one page, or ErrNoLabeled.
// With label "", the open issues of any label or none: a forge that lists
// no page of them (one kept in this clone, a command's) gives its open
// issues, by number, the first LabeledPageSize, each with its number,
// title and labels, so every forge lists the same issues (#2633).
func OpenLabeled(f Forge, label string) ([]Issue, error) {
	if f == nil {
		return nil, ErrNoLabeled
	}
	if l, ok := f.(Labeled); ok {
		return l.OpenLabeled(label)
	}
	b, ok := f.(Backlog)
	if !ok || label != "" {
		return nil, ErrNoLabeled
	}
	open, err := b.Issues()
	if err != nil {
		return nil, err
	}
	out := make([]Issue, 0, len(open))
	for _, is := range open {
		if !is.Closed {
			out = append(out, Issue{ID: is.ID, Title: is.Title, Labels: is.Labels})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out[:min(len(out), LabeledPageSize)], nil
}

// labelFilter is the query's filter on label: none for "", any label.
func labelFilter(label string) string {
	if label == "" {
		return ""
	}
	return "&labels=" + url.QueryEscape(label)
}

// OpenLabeled: the file's open issues bearing label (any, for ""), by
// number, the first page.
func (f *Fake) OpenLabeled(label string) ([]Issue, error) {
	s, err := f.load()
	if err != nil {
		return nil, err
	}
	var out []Issue
	for _, it := range s.Issues {
		if !it.Closed && (label == "" || slices.Contains(it.Labels, label)) {
			out = append(out, Issue{ID: it.ID, Title: it.Title, Labels: it.Labels})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out[:min(len(out), LabeledPageSize)], nil
}

// OpenLabeled reads the first page of the open issues bearing label (any,
// for ""); the pull requests GitHub lists among them are left out.
func (g *github) OpenLabeled(label string) ([]Issue, error) {
	out, _, err := g.listing(fmt.Sprintf("repos/{owner}/{repo}/issues?state=open%s&per_page=%d", labelFilter(label), LabeledPageSize),
		".[] | select(.pull_request == null) | {id: .number, title, labels: [.labels[].name]}")
	if err != nil {
		return nil, err
	}
	return lines[Issue](out)
}

// OpenLabeled reads the first page of the open issues bearing label (any,
// for "").
func (g *gitlab) OpenLabeled(label string) ([]Issue, error) {
	out, err := g.api(fmt.Sprintf("projects/:id/issues?state=opened%s&order_by=created_at&sort=desc&per_page=%d", labelFilter(label), LabeledPageSize))
	if err != nil {
		return nil, err
	}
	found, err := pages[struct {
		IID    int      `json:"iid"`
		Title  string   `json:"title"`
		Labels []string `json:"labels"`
	}](out)
	if err != nil {
		return nil, err
	}
	all := make([]Issue, 0, len(found))
	for _, f := range found {
		all = append(all, Issue{ID: f.IID, Title: f.Title, Labels: f.Labels})
	}
	return all, nil
}
