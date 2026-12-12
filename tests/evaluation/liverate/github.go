package main

// The GitHub reader, through the `gh` command and its login: another
// forge is another reader of the same changes and readies (rate.go), and
// of the line's facts (line.go).

import (
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/testmark"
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
		on := map[string]bool{}    // the labels the line put, still on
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

const openedQuery = `query($q: String!, $after: String) {
  search(query: $q, type: ISSUE, first: 100, after: $after) {
    pageInfo { hasNextPage endCursor }
    nodes { ... on PullRequest { number headRefName createdAt body } }
  }
}`

// githubOpened reads the line's changes in repo opened since that day.
func githubOpened(repo string, since time.Time) ([]opened, error) {
	q := fmt.Sprintf("repo:%s is:pr created:>=%s head:workline/", repo, since.Format(time.DateOnly))
	nodes, err := search(openedQuery, q)
	if err != nil {
		return nil, err
	}
	return readOpened(nodes)
}

// readOpened reads a search's pull requests as changes opened, those on
// no role's branch left out.
func readOpened(nodes []json.RawMessage) ([]opened, error) {
	var out []opened
	for _, n := range nodes {
		var pr struct {
			Head      string    `json:"headRefName"`
			CreatedAt time.Time `json:"createdAt"`
			Body      string    `json:"body"`
		}
		if err := json.Unmarshal(n, &pr); err != nil {
			return nil, err
		}
		rest, ok := strings.CutPrefix(pr.Head, "workline/")
		role, _, branch := strings.Cut(rest, "/")
		if !ok || !branch {
			continue
		}
		out = append(out, opened{Role: role, At: pr.CreatedAt, PartOf: forge.PartOf(pr.Body)})
	}
	return out, nil
}

const blocksQuery = `query($q: String!, $after: String) {
  search(query: $q, type: ISSUE, first: 50, after: $after) {
    pageInfo { hasNextPage endCursor }
    nodes { ... on Issue {
      number
      timelineItems(last: 100, itemTypes: [LABELED_EVENT, ISSUE_COMMENT]) {
        nodes {
          __typename
          ... on LabeledEvent { createdAt label { name } actor { __typename login } }
          ... on IssueComment { createdAt author { __typename login } }
        }
      }
    } }
  }
}`

// githubBlocks reads the issues of repo that moved since that day, and
// each time a bot set the blocked label on one.
func githubBlocks(repo string, since time.Time, blocked string) ([]block, error) {
	q := fmt.Sprintf("repo:%s is:issue updated:>=%s", repo, since.Format(time.DateOnly))
	nodes, err := search(blocksQuery, q)
	if err != nil {
		return nil, err
	}
	return readBlocks(nodes, blocked)
}

// readBlocks reads each block a bot set, and whether a person commented
// on the issue since the block before it.
func readBlocks(nodes []json.RawMessage, blocked string) ([]block, error) {
	var out []block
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
					Actor  *actor `json:"actor"`
					Author *actor `json:"author"`
				} `json:"nodes"`
			} `json:"timelineItems"`
		}
		if err := json.Unmarshal(n, &is); err != nil {
			return nil, err
		}
		before, answered := false, false
		for _, e := range is.Timeline.Nodes {
			switch {
			case e.Type == "IssueComment" && e.Author.person():
				answered = before
			case e.Type == "LabeledEvent" && e.Label.Name == blocked:
				if !e.Actor.person() {
					out = append(out, block{Number: is.Number, At: e.CreatedAt, Again: answered})
				}
				before, answered = true, false
			}
		}
	}
	return out, nil
}

const answersQuery = `query($q: String!, $after: String) {
  search(query: $q, type: ISSUE, first: 20, after: $after) {
    pageInfo { hasNextPage endCursor }
    nodes { ... on PullRequest {
      reviewThreads(first: 50) { nodes { comments(first: 50) { nodes { createdAt body } } } }
    } }
  }
}`

// githubAnswers reads the tester's answers to objections on its Drafts
// in repo that moved since that day.
func githubAnswers(repo string, since time.Time) ([]answer, error) {
	q := fmt.Sprintf("repo:%s is:pr updated:>=%s head:workline/tester/", repo, since.Format(time.DateOnly))
	nodes, err := search(answersQuery, q)
	if err != nil {
		return nil, err
	}
	return readAnswers(nodes)
}

// testersRefused opens the reply the line writes when it refuses the
// tester's answer at apply (roles/tester/code/objection.go).
const testersRefused = "**The tester's answer is refused**"

// readAnswers reads the tester's answers in the threads on its Drafts:
// landed, a test kept or rewritten, as its reply's record says; not, an
// answer the line refused or one saying it lacks code. A settle, a block
// or a person asked is no answer here.
func readAnswers(nodes []json.RawMessage) ([]answer, error) {
	var out []answer
	for _, n := range nodes {
		var pr struct {
			Threads struct {
				Nodes []struct {
					Comments struct {
						Nodes []struct {
							CreatedAt time.Time `json:"createdAt"`
							Body      string    `json:"body"`
						} `json:"nodes"`
					} `json:"comments"`
				} `json:"nodes"`
			} `json:"reviewThreads"`
		}
		if err := json.Unmarshal(n, &pr); err != nil {
			return nil, err
		}
		for _, th := range pr.Threads.Nodes {
			for _, c := range th.Comments.Nodes {
				if !testmark.IsAnswered(c.Body) {
					continue
				}
				first, _, _ := strings.Cut(strings.TrimSpace(c.Body), "\n")
				refused := strings.HasPrefix(first, testmark.RefusedWord) || strings.HasPrefix(first, testersRefused)
				a, ok := testmark.ReadAnswered(c.Body)
				switch {
				case refused:
					out = append(out, answer{At: c.CreatedAt})
				case ok:
					out = append(out, answer{At: c.CreatedAt, Landed: a.Act != testmark.LacksCode})
				}
			}
		}
	}
	return out, nil
}
