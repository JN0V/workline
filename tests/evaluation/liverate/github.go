package main

// The GitHub reader, through the `gh` command and its login: another
// forge is another reader of the same changes and readies (rate.go).

import (
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"strings"
	"time"
)

const changesQuery = `query($q: String!, $after: String) {
  search(query: $q, type: ISSUE, first: 50, after: $after) {
    pageInfo { hasNextPage endCursor }
    nodes { ... on PullRequest {
      number headRefName merged mergedAt closedAt
      comments(first: 100) { nodes { createdAt author { __typename login } } }
      commits(last: 100) { nodes { commit { committedDate status { context(name: $verdict) { state } } } } }
    } }
  }
}`

const readiesQuery = `query($q: String!, $after: String) {
  search(query: $q, type: ISSUE, first: 50, after: $after) {
    pageInfo { hasNextPage endCursor }
    nodes { ... on Issue {
      number
      timelineItems(first: 200, itemTypes: [LABELED_EVENT, UNLABELED_EVENT]) {
        nodes {
          __typename
          ... on LabeledEvent { createdAt label { name } actor { __typename login } }
          ... on UnlabeledEvent { createdAt label { name } actor { __typename login } }
        }
      }
    } }
  }
}`

type actor struct {
	Type  string `json:"__typename"`
	Login string `json:"login"`
}

// person: neither a bot nor a deleted account.
func (a *actor) person() bool {
	return a != nil && a.Type != "Bot" && a.Login != "" && !strings.HasSuffix(a.Login, "[bot]")
}

type page struct {
	Data struct {
		Search struct {
			PageInfo struct {
				HasNextPage bool   `json:"hasNextPage"`
				EndCursor   string `json:"endCursor"`
			} `json:"pageInfo"`
			Nodes []json.RawMessage `json:"nodes"`
		} `json:"search"`
	} `json:"data"`
}

// search runs a query over every page of a forge search.
func search(query, q string, vars ...string) ([]json.RawMessage, error) {
	var all []json.RawMessage
	after := ""
	for {
		args := []string{"api", "graphql", "-f", "query=" + query, "-f", "q=" + q}
		for _, v := range vars {
			args = append(args, "-f", v)
		}
		if after != "" {
			args = append(args, "-f", "after="+after)
		}
		out, err := exec.Command("gh", args...).Output()
		if err != nil {
			return nil, fmt.Errorf("gh api graphql: %v", err)
		}
		var p page
		if err := json.Unmarshal(out, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Data.Search.Nodes...)
		if !p.Data.Search.PageInfo.HasNextPage {
			return all, nil
		}
		after = p.Data.Search.PageInfo.EndCursor
	}
}

// githubChanges reads the line's changes in repo closed since that day:
// the role is the branch's, workline/<role>/.
func githubChanges(repo string, since time.Time, verdict string) ([]change, error) {
	q := fmt.Sprintf("repo:%s is:pr is:closed closed:>=%s", repo, since.Format(time.DateOnly))
	nodes, err := search(strings.Replace(changesQuery, "$verdict", `"`+verdict+`"`, 1), q)
	if err != nil {
		return nil, err
	}
	return readChanges(nodes)
}

// readChanges reads a search's pull requests as changes, those on no
// role's branch left out.
func readChanges(nodes []json.RawMessage) ([]change, error) {
	var out []change
	for _, n := range nodes {
		var pr struct {
			Number   int        `json:"number"`
			Head     string     `json:"headRefName"`
			Merged   bool       `json:"merged"`
			MergedAt *time.Time `json:"mergedAt"`
			ClosedAt *time.Time `json:"closedAt"`
			Comments struct {
				Nodes []struct {
					CreatedAt time.Time `json:"createdAt"`
					Author    *actor    `json:"author"`
				} `json:"nodes"`
			} `json:"comments"`
			Commits struct {
				Nodes []struct {
					Commit struct {
						CommittedDate time.Time `json:"committedDate"`
						Status        *struct {
							Context *struct {
								State string `json:"state"`
							} `json:"context"`
						} `json:"status"`
					} `json:"commit"`
				} `json:"nodes"`
			} `json:"commits"`
		}
		if err := json.Unmarshal(n, &pr); err != nil {
			return nil, err
		}
		rest, ok := strings.CutPrefix(pr.Head, "workline/")
		role, _, branch := strings.Cut(rest, "/")
		if !ok || !branch {
			continue
		}
		c := change{Role: role, Number: pr.Number, Merged: pr.Merged}
		if pr.ClosedAt != nil {
			c.Closed = *pr.ClosedAt
		}
		for _, cm := range pr.Comments.Nodes {
			if cm.Author.person() {
				c.Persons = append(c.Persons, cm.CreatedAt)
			}
		}
		for _, h := range pr.Commits.Nodes {
			v := ""
			if s := h.Commit.Status; s != nil && s.Context != nil {
				v = strings.ToLower(s.Context.State)
			}
			c.Commits = append(c.Commits, commit{At: h.Commit.CommittedDate, Verdict: v})
		}
		out = append(out, c)
	}
	return out, nil
}

// githubReadies reads the issues of repo that moved since that day, and
// which the line set ready.
func githubReadies(repo string, since time.Time, ready string) ([]readied, error) {
	q := fmt.Sprintf("repo:%s is:issue updated:>=%s", repo, since.Format(time.DateOnly))
	nodes, err := search(readiesQuery, q)
	if err != nil {
		return nil, err
	}
	return readReadies(nodes, ready)
}

// readReadies reads, for each issue, each time the line set the ready
// label, and whether a person then took it off, or took off a label the
// line had put before it.
func readReadies(nodes []json.RawMessage, ready string) ([]readied, error) {
	var out []readied
	for _, n := range nodes {
		var is struct {
			Number   int `json:"number"`
			Timeline struct {
				Nodes []struct {
					Type      string    `json:"__typename"`
					CreatedAt time.Time `json:"createdAt"`
					Label     struct {
						Name string `json:"name"`
					} `json:"label"`
					Actor *actor `json:"actor"`
				} `json:"nodes"`
			} `json:"timelineItems"`
		}
		if err := json.Unmarshal(n, &is); err != nil {
			return nil, err
		}
		on := map[string]bool{}   // the labels the line put, still on
		var judged map[string]bool // those on when it last set ready
		last := -1
		for _, e := range is.Timeline.Nodes {
			added, byPerson := e.Type == "LabeledEvent", e.Actor.person()
			switch {
			case added && !byPerson:
				on[e.Label.Name] = true
				if e.Label.Name == ready {
					out = append(out, readied{Number: is.Number, At: e.CreatedAt})
					last, judged = len(out)-1, maps.Clone(on)
				}
			case !added && byPerson && last >= 0 && judged[e.Label.Name]:
				out[last].Undone = true
			case !added:
				delete(on, e.Label.Name)
			}
		}
	}
	return out, nil
}
