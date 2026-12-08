package evaluation

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A held-out case of a role that reads the forge (the developer, the
// product owner) is given the forge as it stood at S, the start of the
// run that made the act (heldout.md, "The forge at S"): every comment
// created before S, in its version at S, with its id on the forge;
// nothing created after.

// givenComment is a comment as a case holds it. ID is the forge's: the
// product owner's state names the last comment it read by it
// (`heard-last`), and the fake forge's own, its place, is not found
// there (#2785).
type givenComment struct{ Body, Created, ID string }

// givenItems are the issues and merge requests of a case's forge, each
// with its comments, by "issue:N" or "merge-request:N".
func givenItems(c *caseFile) map[string][]givenComment {
	out := map[string][]givenComment{}
	for _, kind := range []string{"issues", "merge-requests"} {
		list, _ := c.Given.Forge[kind].([]any)
		for _, x := range list {
			item, _ := x.(map[string]any)
			key := fmt.Sprintf("%s:%v", strings.TrimSuffix(kind, "s"), item["id"])
			out[key] = []givenComment{}
			coms, _ := item["comments"].([]any)
			for _, y := range coms {
				switch v := y.(type) {
				case string:
					out[key] = append(out[key], givenComment{Body: v})
				case map[string]any:
					body, _ := v["body"].(string)
					created, _ := v["created"].(string)
					id, _ := v["id"].(string)
					out[key] = append(out[key], givenComment{Body: body, Created: created, ID: id})
				}
			}
		}
	}
	return out
}

// runStart is when a run started, read from its id (20261203T145844.…).
func runStart(id string) (string, error) {
	if len(id) < 15 {
		return "", fmt.Errorf("run id %q", id)
	}
	t, err := time.Parse("20060102T150405", id[:15])
	if err != nil {
		return "", err
	}
	return t.UTC().Format(time.RFC3339), nil
}

// forgeRead: the held-out cases of a role that reads the forge.
func forgeRead(c *caseFile) bool {
	return c.Run.Role == "developer" || c.Run.Role == "product-owner"
}

// TestHeldOutGivenBeforeStart: each such case names S, its run's start
// when the act names its run, and holds no comment created at or after S,
// nor one without its id.
func TestHeldOutGivenBeforeStart(t *testing.T) {
	refs := loadReferences(t)
	files, _ := filepath.Glob("heldout/*/*.yaml")
	sort.Strings(files)
	for _, f := range files {
		c, err := readHeldOut(f, refs)
		if err != nil {
			t.Fatal(err)
		}
		if !forgeRead(&c) {
			continue
		}
		p := c.Provenance
		if p == nil || p.Start == "" {
			t.Errorf("%s: no provenance.start, the S its given stands at", c.Case)
			continue
		}
		if p.Run != "" {
			if s, err := runStart(p.Run); err != nil || s != p.Start {
				t.Errorf("%s: start %s is not its run %s's start (%s, %v)", c.Case, p.Start, p.Run, s, err)
			}
		}
		if p.Start > p.At {
			t.Errorf("%s: start %s after the act at %s", c.Case, p.Start, p.At)
		}
		for key, coms := range givenItems(&c) {
			for _, x := range coms {
				if x.Created == "" || x.Created >= p.Start {
					t.Errorf("%s: %s holds a comment created %q, not before S %s: %.80q", c.Case, key, x.Created, p.Start, x.Body)
				}
				if x.ID == "" {
					t.Errorf("%s: %s holds a comment created %q with no id, its id on the forge", c.Case, key, x.Created)
				}
			}
		}
	}
}

// TestHeldOutGivenAtStart reads each case's issues and merge requests on
// the forge and asks that the case holds their comments as they stood at
// S: the same comments, each in its version then (GitHub's edit history),
// with its id.
// It reads GitHub with `gh`: run only when WORKLINE_HELDOUT_FORGE is set.
// Its log is the cases' table: case, S, its run, the comments given.
func TestHeldOutGivenAtStart(t *testing.T) {
	if os.Getenv("WORKLINE_HELDOUT_FORGE") == "" {
		t.Skip("set WORKLINE_HELDOUT_FORGE: it reads the cases' forge on GitHub")
	}
	refs := loadReferences(t)
	files, _ := filepath.Glob("heldout/*/*.yaml")
	sort.Strings(files)
	for _, f := range files {
		c, err := readHeldOut(f, refs)
		if err != nil {
			t.Fatal(err)
		}
		if !forgeRead(&c) || c.Provenance == nil {
			continue
		}
		t.Run(c.Case, func(t *testing.T) {
			s, repo := c.Provenance.Start, c.Given.Clone.Repo
			total := 0
			keys := []string{}
			for key, given := range givenItems(&c) {
				keys = append(keys, key)
				_, n, _ := strings.Cut(key, ":")
				want, err := commentsAt(repo, n, s)
				if err != nil {
					t.Fatal(err)
				}
				total += len(given)
				if len(given) != len(want) {
					t.Errorf("%s: %d comments given, %d on the forge at %s", key, len(given), len(want), s)
					continue
				}
				for i := range want {
					if given[i].Created != want[i].Created || given[i].Body != want[i].Body || given[i].ID != want[i].ID {
						t.Errorf("%s: comment %d (%s) differs from its version at %s", key, i+1, want[i].Created, s)
					}
				}
			}
			threads := 0
			for n, given := range givenThreads(&c) {
				want, err := threadsAt(repo, n, s)
				if err != nil {
					t.Fatal(err)
				}
				threads += len(given)
				if !slices.EqualFunc(given, want, slices.Equal[[]givenComment]) {
					t.Errorf("merge-request:%d: %d review threads given, %d on the forge at %s, or a comment of theirs differs", n, len(given), len(want), s)
				}
			}
			sort.Strings(keys)
			run := c.Provenance.Run
			if run == "" {
				run = "none named: the last write before the act"
			}
			t.Logf("| %s | %s | %s | %d comments on %s, %d review threads |", c.Case, s, run, total, strings.Join(keys, ", "), threads)
		})
	}
}

// commentsAt are an issue's or a pull request's comments created before
// s, each in its version at s.
func commentsAt(repo, n, s string) ([]givenComment, error) {
	raw, err := exec.Command("gh", "api", "--paginate", "--slurp", "repos/"+repo+"/issues/"+n+"/comments").Output()
	if err != nil {
		return nil, fmt.Errorf("gh api: %v", err)
	}
	var pages [][]struct {
		ID      int64  `json:"id"`
		NodeID  string `json:"node_id"`
		Body    string `json:"body"`
		Created string `json:"created_at"`
		Updated string `json:"updated_at"`
	}
	if err := json.Unmarshal(raw, &pages); err != nil {
		return nil, err
	}
	var out []givenComment
	for _, page := range pages {
		for _, c := range page {
			if c.Created >= s {
				continue
			}
			body := c.Body
			if c.Updated >= s {
				if body, err = versionAt(c.NodeID, c.Body, s); err != nil {
					return nil, err
				}
			}
			out = append(out, givenComment{Body: body, Created: c.Created, ID: strconv.FormatInt(c.ID, 10)})
		}
	}
	return out, nil
}

// versionAt is a comment's body at s: its last edit before s, from its
// edit history, or its body when it was never edited.
func versionAt(node, body, s string) (string, error) {
	q := `query($id:ID!){node(id:$id){... on Comment{userContentEdits(first:100){nodes{editedAt diff}}}}}`
	raw, err := exec.Command("gh", "api", "graphql", "-f", "query="+q, "-f", "id="+node).Output()
	if err != nil {
		return "", fmt.Errorf("gh api graphql: %v", err)
	}
	var r struct {
		Data struct {
			Node struct {
				UserContentEdits struct {
					Nodes []struct {
						EditedAt string  `json:"editedAt"`
						Diff     *string `json:"diff"`
					} `json:"nodes"`
				} `json:"userContentEdits"`
			} `json:"node"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", err
	}
	best, at, edited := "", "", false
	for _, e := range r.Data.Node.UserContentEdits.Nodes {
		if e.Diff == nil {
			continue
		}
		edited = true
		if e.EditedAt < s && e.EditedAt > at {
			best, at = *e.Diff, e.EditedAt
		}
	}
	if !edited {
		return body, nil
	}
	if at == "" {
		return "", fmt.Errorf("comment %s: no version before %s", node, s)
	}
	return best, nil
}

// givenThreads are a case's review threads, by merge request: each its
// first comment and the replies under it, oldest first.
func givenThreads(c *caseFile) map[int][][]givenComment {
	out := map[int][][]givenComment{}
	list, _ := c.Given.Forge["merge-requests"].([]any)
	for _, x := range list {
		item, _ := x.(map[string]any)
		n, _ := item["id"].(int)
		out[n] = [][]givenComment{}
		ths, _ := item["threads"].([]any)
		for _, y := range ths {
			th, _ := y.(map[string]any)
			replies, _ := th["replies"].([]any)
			var coms []givenComment
			for _, z := range append([]any{th}, replies...) {
				m, _ := z.(map[string]any)
				body, _ := m["body"].(string)
				created, _ := m["created"].(string)
				coms = append(coms, givenComment{Body: body, Created: created})
			}
			out[n] = append(out[n], coms)
		}
	}
	return out
}

// threadsAt are a pull request's review threads begun before s, each
// with its comments created before s, in their version at s.
func threadsAt(repo string, n int, s string) ([][]givenComment, error) {
	owner, name, _ := strings.Cut(repo, "/")
	q := `query($owner:String!,$name:String!,$n:Int!){repository(owner:$owner,name:$name){pullRequest(number:$n){reviewThreads(first:100){nodes{comments(first:100){nodes{id body createdAt lastEditedAt}}}}}}}`
	raw, err := exec.Command("gh", "api", "graphql", "-f", "query="+q, "-f", "owner="+owner, "-f", "name="+name, "-F", fmt.Sprintf("n=%d", n)).Output()
	if err != nil {
		return nil, fmt.Errorf("gh api graphql: %v", err)
	}
	var r struct {
		Data struct {
			Repository struct {
				PullRequest struct {
					ReviewThreads struct {
						Nodes []struct {
							Comments struct {
								Nodes []struct {
									ID, Body, CreatedAt string
									LastEditedAt        *string
								}
							}
						}
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	var out [][]givenComment
	for _, th := range r.Data.Repository.PullRequest.ReviewThreads.Nodes {
		var coms []givenComment
		for _, c := range th.Comments.Nodes {
			if c.CreatedAt >= s {
				continue
			}
			body := c.Body
			if c.LastEditedAt != nil {
				if body, err = versionAt(c.ID, c.Body, s); err != nil {
					return nil, err
				}
			}
			coms = append(coms, givenComment{Body: body, Created: c.CreatedAt})
		}
		if len(coms) > 0 {
			out = append(out, coms)
		}
	}
	return out, nil
}
