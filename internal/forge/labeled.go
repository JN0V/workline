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
	"strconv"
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
// With label "", the open issues of any label or none, the newest page:
// a forge that lists no page of them (one kept in this clone, a
// command's) gives its open issues of the highest numbers, the last
// LabeledPageSize, each with its number, title and labels, so every forge
// lists the same issues, the newest, as GitHub and GitLab do (#2633).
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
	return newestPage(out), nil
}

// newestPage is the LabeledPageSize issues of the highest numbers, the
// newest, newest first: the page GitHub and GitLab give with no label.
func newestPage(all []Issue) []Issue {
	sort.Slice(all, func(i, j int) bool { return all[i].ID > all[j].ID })
	return all[:min(len(all), LabeledPageSize)]
}

// labelFilter is the query's filter on label: none for "", any label.
func labelFilter(label string) string {
	if label == "" {
		return ""
	}
	return "&labels=" + url.QueryEscape(label)
}

// OpenLabeled: the file's open issues bearing label, by number, the first
// page; with label "", those of any label or none, the newest page, as
// GitHub and GitLab list them.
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
	if label == "" {
		return newestPage(out), nil
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out[:min(len(out), LabeledPageSize)], nil
}

// OpenLabeled reads the newest open issues bearing label (any, for ""),
// LabeledPageSize at most. GitHub lists pull requests among its issues,
// left out by the jq after each page is cut: the pages are read on until
// a page's worth of issues is found or none follows, so many open pull
// requests never hide an open issue a page holds room for.
func (g *github) OpenLabeled(label string) ([]Issue, error) {
	endpoint := fmt.Sprintf("repos/{owner}/{repo}/issues?state=open%s&sort=created&direction=desc&per_page=%d", labelFilter(label), LabeledPageSize)
	var all []Issue
	for page := 1; ; page++ {
		out, next, err := g.listing(endpoint+"&page="+strconv.Itoa(page),
			".[] | select(.pull_request == null) | {id: .number, title, labels: [.labels[].name]}")
		if err != nil {
			return nil, err
		}
		found, err := lines[Issue](out)
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
		if len(all) >= LabeledPageSize || !next {
			return all[:min(len(all), LabeledPageSize)], nil
		}
	}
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
