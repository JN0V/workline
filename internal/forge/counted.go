package forge

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Change is a merge request as the line's counts read it (#2679): when
// it was opened and closed, what its author said of it, the comments on
// it and when each head was pushed.
type Change struct {
	MergeRequest
	Created  string // when it was opened, RFC 3339
	Closed   string // when it was merged or closed, RFC 3339; "" while open
	Merged   bool
	Comments []Note // oldest first
	Pushes   []Push // its heads, oldest first; At alone is read
}

// Counted is a forge the wake reads its counts from (#2679): the merge
// requests opened, merged or closed at since or after, whatever their
// state now. GitHub and the simulated forge.
type Counted interface {
	Changes(since time.Time) ([]Change, error)
}

var _ = []Counted{&github{}, &Fake{}}

// PartOf says whether a change's text opens on `Part of #n`: a change
// toward an issue that closes it not.
func PartOf(text string) bool { return partOf.MatchString(text) }

// Person says whether a note's author is a person: neither a bot, an
// app, nor workline's own account.
func (n Note) Person() bool { return !n.Bot && n.App == "" && !n.Own && n.Author != "" }

// Changes lists the file's merge requests opened (`created`), merged
// (`merged-at`) or closed (`closed-at`) at since or after.
func (f *Fake) Changes(since time.Time) ([]Change, error) {
	s, err := f.load()
	if err != nil {
		return nil, err
	}
	var out []Change
	for _, m := range s.MergeRequests {
		c := Change{MergeRequest: MergeRequest{ID: m.ID, Branch: m.Branch, Base: m.Base, Here: !m.Fork, Title: m.Title, Body: m.Body, Author: m.Author, Bot: m.Bot, Labels: m.Labels},
			Created: stamp(m.Created), Merged: m.Merged}
		switch {
		case m.Merged:
			c.Closed = stamp(m.MergedAt)
		case m.Closed:
			c.Closed = stamp(m.ClosedAt)
		}
		if !touched(since, c.Created, c.Closed) {
			continue
		}
		for _, n := range m.Comments {
			c.Comments = append(c.Comments, Note(n))
		}
		for _, p := range m.Pushes {
			c.Pushes = append(c.Pushes, Push{Head: f.resolve(p.Head), At: stamp(p.At)})
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// stamp is a time the file gives, RFC 3339 or YYYY-MM-DD, as RFC 3339;
// "" when none.
func stamp(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return ""
}

// touched: opened or closed at since or after.
func touched(since time.Time, at ...string) bool {
	for _, s := range at {
		if t, err := time.Parse(time.RFC3339, s); err == nil && !t.Before(since) {
			return true
		}
	}
	return false
}

// changesQuery reads 50 pull requests a page, the last updated first,
// each with its last 100 comments and 100 commits, and whether earlier
// ones are left: a commit's date stands for its push, GitHub keeping no
// push time a token reads.
const changesQuery = `query($owner: String!, $name: String!, $after: String) { repository(owner: $owner, name: $name) {
  pullRequests(first: 50, after: $after, orderBy: {field: UPDATED_AT, direction: DESC}) {
    pageInfo { hasNextPage endCursor }
    nodes { number headRefName baseRefName isCrossRepository title body createdAt closedAt mergedAt merged updatedAt
      author { __typename login }
      comments(last: 100) { pageInfo { hasPreviousPage } nodes { createdAt author { __typename login } } }
      commits(last: 100) { pageInfo { hasPreviousPage } nodes { commit { oid committedDate } } } } } } }`

// changeNotesQuery and changeCommitsQuery read every comment, every
// commit, of a pull request with more than changesQuery's, a hundred a
// page, gh following the pages.
const (
	changeNotesQuery   = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { comments(first: 100, after: $endCursor) { pageInfo { hasNextPage endCursor } nodes { createdAt author { __typename login } } } } } }`
	changeCommitsQuery = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { commits(first: 100, after: $endCursor) { pageInfo { hasNextPage endCursor } nodes { commit { oid committedDate } } } } } }`
)

// changesPages guards Changes against a runaway read: 2,000 pull
// requests updated since. Past it, the read stops and says so (ErrCut).
const changesPages = 40

// changeAuthor is who wrote a pull request or a comment, as GraphQL says.
type changeAuthor struct {
	Type  string `json:"__typename"`
	Login string `json:"login"`
}

// changeNotes is a page of a pull request's comments.
type changeNotes struct {
	Page struct {
		Earlier bool `json:"hasPreviousPage"`
	} `json:"pageInfo"`
	Nodes []struct {
		Created string        `json:"createdAt"`
		Author  *changeAuthor `json:"author"`
	} `json:"nodes"`
}

// changeCommits is a page of a pull request's commits.
type changeCommits struct {
	Page struct {
		Earlier bool `json:"hasPreviousPage"`
	} `json:"pageInfo"`
	Nodes []struct {
		Commit struct {
			Oid  string `json:"oid"`
			Date string `json:"committedDate"`
		} `json:"commit"`
	} `json:"nodes"`
}

// Changes reads the pull requests updated at since or after, in any
// state, and keeps those opened or closed then, each with every comment
// and commit. Past changesPages, it stops and says so, with what it read.
func (g *github) Changes(since time.Time) ([]Change, error) {
	type author = changeAuthor
	type pull struct {
		Number  int           `json:"number"`
		Branch  string        `json:"headRefName"`
		Base    string        `json:"baseRefName"`
		Fork    bool          `json:"isCrossRepository"`
		Title   string        `json:"title"`
		Body    string        `json:"body"`
		Created string        `json:"createdAt"`
		Closed  *string       `json:"closedAt"`
		Merged  bool          `json:"merged"`
		Updated string        `json:"updatedAt"`
		Author  *author       `json:"author"`
		Notes   changeNotes   `json:"comments"`
		Commits changeCommits `json:"commits"`
	}
	bot := func(a *author) bool {
		return a == nil || a.Type == "Bot" || strings.HasSuffix(a.Login, "[bot]")
	}
	var out []Change
	after := ""
	read := 0
	for range changesPages {
		args := []string{"graphql", "-f", "query=" + changesQuery, "-F", "owner={owner}", "-F", "name={repo}"}
		if after != "" {
			args = append(args, "-f", "after="+after)
		}
		data, err := g.api(args...)
		if err != nil {
			return out, err
		}
		var v struct {
			Data struct {
				Repository struct {
					Pulls struct {
						Page struct {
							Next   bool   `json:"hasNextPage"`
							Cursor string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []json.RawMessage `json:"nodes"`
					} `json:"pullRequests"`
				} `json:"repository"`
			} `json:"data"`
		}
		if err := decode(data, &v); err != nil {
			return out, err
		}
		older := false
		for _, raw := range v.Data.Repository.Pulls.Nodes {
			read++
			var p pull
			if json.Unmarshal(raw, &p) != nil {
				continue
			}
			if t, err := time.Parse(time.RFC3339, p.Updated); err == nil && t.Before(since) {
				older = true
				break
			}
			c := Change{MergeRequest: MergeRequest{ID: p.Number, Branch: p.Branch, Base: p.Base, Here: !p.Fork, Title: p.Title, Body: p.Body, Bot: bot(p.Author)},
				Created: p.Created, Merged: p.Merged}
			if p.Author != nil {
				c.Author = p.Author.Login
			}
			if p.Closed != nil {
				c.Closed = *p.Closed
			}
			if !touched(since, c.Created, c.Closed) {
				continue
			}
			notes, commits := []changeNotes{p.Notes}, []changeCommits{p.Commits}
			if p.Notes.Page.Earlier {
				if notes, err = changePages[changeNotes](g, changeNotesQuery, p.Number, "comments"); err != nil {
					return out, err
				}
			}
			if p.Commits.Page.Earlier {
				if commits, err = changePages[changeCommits](g, changeCommitsQuery, p.Number, "commits"); err != nil {
					return out, err
				}
			}
			for _, page := range notes {
				for _, n := range page.Nodes {
					note := Note{Created: n.Created, Bot: bot(n.Author)}
					if n.Author != nil {
						note.Author = n.Author.Login
					}
					c.Comments = append(c.Comments, note)
				}
			}
			for _, page := range commits {
				for _, h := range page.Nodes {
					c.Pushes = append(c.Pushes, Push{Head: h.Commit.Oid, At: h.Commit.Date})
				}
			}
			out = append(out, c)
		}
		page := v.Data.Repository.Pulls.Page
		if older || !page.Next {
			sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
			return out, nil
		}
		after = page.Cursor
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, cut(read, "pull requests updated since "+since.UTC().Format(time.RFC3339))
}

// changePages reads every page of pull request number's connection
// field (comments or commits) with query, oldest first.
func changePages[T any](g *github, query string, number int, field string) ([]T, error) {
	data, err := g.api("graphql", "--paginate", "-f", "query="+query, "-F", "owner={owner}", "-F", "name={repo}", "-F", fmt.Sprintf("number=%d", number))
	if err != nil {
		return nil, err
	}
	answers, err := lines[struct {
		Data struct {
			Repository struct {
				PullRequest map[string]json.RawMessage `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}](data)
	if err != nil {
		return nil, err
	}
	var all []T
	for _, a := range answers {
		var page T
		if err := decode(a.Data.Repository.PullRequest[field], &page); err != nil {
			return nil, err
		}
		all = append(all, page)
	}
	return all, nil
}
