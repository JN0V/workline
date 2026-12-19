package forge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// gitlab talks to GitLab's REST API itself, with nothing to install: on
// gitlab.com or an instance of one's own, in CI or on a machine. Tried on
// gitlab.com (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/documentalist/docs/tried.md).
type gitlab struct {
	repo                  string
	base, project, header string // the API's root, the project's id, how the token goes
	token                 string
	members               map[string]int // the project's members, direct and inherited, and their access level; read once
	membersRefused        error          // the token may not list them (ErrAuthorsUnknown): not asked again
	bots                  map[int]bool   // whether a user is a bot, by id, as the users API says; read once each
	named                 []string       // the project's `gitlab: {bots}`; read once
	namedRead             bool
	self                  *string // the bot's own token's user (selfBot), read once; "" none
	owner                 *Own    // workline's own account, read once (own)
	budget                *Budget // the RateLimit-* headers of the last answer saying them (Budget)
}

// botNamed says whether username is a bot by its name — a project or group
// access token's user — or one the project names in `gitlab: {bots: […]}`
// (.workline/config.yaml): a service account, an account made for the line
// (#552). The config is checked when the engine loads it; one unread here
// names none.
func (g *gitlab) botNamed(username string) bool {
	if botName.MatchString(username) {
		return true
	}
	if !g.namedRead {
		g.namedRead = true
		var c struct {
			GitLab struct {
				Bots []string `yaml:"bots"`
			} `yaml:"gitlab"`
		}
		if data, err := os.ReadFile(filepath.Join(g.repo, ".workline", "config.yaml")); err == nil && yaml.Unmarshal(data, &c) == nil {
			g.named = c.GitLab.Bots
		}
	}
	return username != "" && slices.Contains(g.named, username)
}

// selfBot says whether username is the user of the token in use when that
// token is the bot's own, WORKLINE_GITLAB_TOKEN (the template's applying
// jobs), as GitLab says (GET /user), read once. Asked only of an author
// nothing else tells: with a person's token as the bot's, the last resort
// ADR-0023 allows, that person's word would count for nothing.
func (g *gitlab) selfBot(username string) bool {
	if g.self == nil {
		self := ""
		if bot := os.Getenv("WORKLINE_GITLAB_TOKEN"); bot != "" && g.connect() == nil && g.token == bot {
			if out, err := g.api("user"); err == nil {
				var u struct {
					Username string `json:"username"`
				}
				if decode(out, &u) == nil {
					self = u.Username
				}
			}
		}
		g.self = &self
	}
	return username != "" && username == *g.self
}

// planner is GitLab's access level from which a member counts as a person
// of the project (Issue.Insider): Planner (15), Reporter, Developer,
// Maintainer, Owner — who may set a label, so accept a draft with
// workline:accepted, as GitHub's owner, member or collaborator. A Guest
// (10) or a Minimal Access member (5) is outside, as anyone not a member.
const planner = 15

// developer is GitLab's access level from which a member may push and
// merge: a yes the merge policy acts on (ADR-0042), where a Planner's or a
// Reporter's label is only a person of the project's.
const developer = 30

// botName matches the users of project and group access tokens:
// project_<id>_bot_<random>, group_<id>_bot_<random> (GitLab's naming).
var botName = regexp.MustCompile(`^(project|group)_\d+_bot(_|$)`)

// GitLabBotName says whether username is a project's or a group's access
// token user by its name alone, as a webhook's event names it: the
// engine's own writes come from one (#1414).
func GitLabBotName(username string) bool { return botName.MatchString(username) }

// insider says whether username is a person of the project. The members
// are read once a run: a token that may not list them (401, 403: the
// job's own) fails loud with ErrAuthorsUnknown rather than taking every
// reporter for an outsider, and is not asked again.
func (g *gitlab) insider(username string) (bool, error) {
	if g.membersRefused != nil {
		return false, g.membersRefused
	}
	if g.members == nil {
		out, err := g.api("--paginate", "projects/:id/members/all?per_page=100")
		if errors.Is(err, errForbidden) || errors.As(err, new(deniedRead)) {
			g.membersRefused = fmt.Errorf("%w: the token may not list the project's members (%w)", ErrAuthorsUnknown, err)
			return false, g.membersRefused
		}
		if err != nil {
			return false, fmt.Errorf("reading the project's members, to tell who is of the project: %w", err)
		}
		all, err := pages[struct {
			Username string `json:"username"`
			Level    int    `json:"access_level"`
			State    string `json:"state"`
		}](out)
		if err != nil {
			return false, err
		}
		g.members = map[string]int{}
		for _, m := range all {
			if m.State == "" || m.State == "active" {
				g.members[m.Username] = max(g.members[m.Username], m.Level)
			}
		}
	}
	return username != "" && g.members[username] >= planner, nil
}

// connect finds the instance, the project and the token: what CI gives
// (CI_API_V4_URL, CI_PROJECT_ID), else GITLAB_HOST and the repository's
// remote; the token in GITLAB_TOKEN, else glab's if it is set up (its OAuth
// login's as a Bearer token), else the job's own, which may read but not
// write.
func (g *gitlab) connect() error {
	if g.base != "" {
		return nil
	}
	remoteAPI, remoteProject, _ := fromRemote(gitRemote(g.repo))
	g.base = strings.TrimSuffix(os.Getenv("CI_API_V4_URL"), "/")
	if g.base == "" {
		if h := strings.TrimSuffix(os.Getenv("GITLAB_HOST"), "/"); h != "" {
			if !strings.Contains(h, "://") {
				h = "https://" + h
			}
			g.base = h + "/api/v4"
		} else {
			g.base = remoteAPI
		}
	}
	switch {
	case os.Getenv("CI_PROJECT_ID") != "":
		g.project = os.Getenv("CI_PROJECT_ID")
	case os.Getenv("CI_PROJECT_PATH") != "":
		g.project = url.PathEscape(os.Getenv("CI_PROJECT_PATH"))
	default:
		g.project = remoteProject
	}
	if g.base == "" || g.project == "" {
		return fmt.Errorf("%w: no GitLab project here: no CI_API_V4_URL and CI_PROJECT_ID, and no remote naming one", ErrUnreachable)
	}
	g.header, g.token = "PRIVATE-TOKEN", os.Getenv("GITLAB_TOKEN")
	if g.token == "" {
		if u, err := url.Parse(g.base); err == nil {
			if out, err := exec.Command("glab", "config", "get", "token", "--host", u.Host).Output(); err == nil {
				g.token = strings.TrimSpace(string(out))
				// glab's web login holds an OAuth token: GitLab takes it as
				// a Bearer token only; a personal one goes as PRIVATE-TOKEN.
				if o, err := exec.Command("glab", "config", "get", "is_oauth2", "--host", u.Host).Output(); err == nil && strings.TrimSpace(string(o)) == "true" {
					g.header = "Authorization"
				}
			}
		}
	}
	if g.token == "" && os.Getenv("CI_JOB_TOKEN") != "" {
		g.header, g.token = "JOB-TOKEN", os.Getenv("CI_JOB_TOKEN")
	}
	if g.token == "" {
		return fmt.Errorf("%w: no GitLab token: set GITLAB_TOKEN", ErrUnreachable)
	}
	return nil
}

// api calls the REST API as `glab api` would, the subset this forge uses:
// [--paginate] [-X METHOD] path [-f field=value]…, `:id` in the path the
// project. Paginated, the pages' arrays follow one another.
func (g *gitlab) api(args ...string) ([]byte, error) {
	if err := g.connect(); err != nil {
		return nil, err
	}
	method, path, paginate := "GET", "", false
	form := url.Values{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--paginate":
			paginate = true
		case "-X":
			i++
			method = args[i]
		case "-f":
			i++
			k, v, _ := strings.Cut(args[i], "=")
			form.Add(k, v)
		default:
			path = args[i]
		}
	}
	next := g.base + "/" + strings.Replace(path, ":id", g.project, 1)
	var body []byte
	var contentType string
	if len(form) > 0 {
		body, contentType = []byte(form.Encode()), "application/x-www-form-urlencoded"
	}
	var all []byte
	for next != "" {
		a, err := g.send(method, next, contentType, body, method == "GET")
		if err != nil {
			return nil, err
		}
		data := strings.TrimSpace(string(a.data))
		switch {
		case a.code == http.StatusNotFound:
			return nil, fmt.Errorf("%w: %s %s", errNotFound, method, path)
		case a.code == http.StatusForbidden, a.code == http.StatusUnauthorized && method != "GET":
			return nil, fmt.Errorf("%w: GitLab %s %s: %s %s (the token's role or scope does not allow it)", errForbidden, method, path, a.status, data)
		case a.code == http.StatusBadRequest, a.code == http.StatusUnprocessableEntity,
			// The merge API's: a merge request it cannot merge, nor set to
			// (405, 406), a head that moved (409).
			a.code == http.StatusMethodNotAllowed, a.code == http.StatusNotAcceptable, a.code == http.StatusConflict:
			return nil, fmt.Errorf("%w: GitLab %s %s: %s %s", errRefused, method, path, a.status, data)
		case a.code >= 300:
			err := fmt.Errorf("%w: GitLab %s %s: %s %s%s", ErrUnreachable, method, path, a.status, data, aside(a.note))
			if a.code == http.StatusUnauthorized {
				err = deniedRead{err}
			}
			return nil, err
		}
		all = append(all, a.data...)
		page := a.header.Get("X-Next-Page")
		if !paginate || page == "" {
			break
		}
		u, _ := url.Parse(next)
		q := u.Query()
		q.Set("page", page)
		u.RawQuery = q.Encode()
		next = u.String()
	}
	return all, nil
}

// deniedRead marks a read GitLab answered 401: a token it does not take
// there, as the job's own on the project's members (#552). It reads as
// the call's error, the forge out of reach, as before.
type deniedRead struct{ error }

func (d deniedRead) Unwrap() error { return d.error }

// gitRemote is the URL of the repository's origin, or "".
func gitRemote(repo string) string {
	out, err := exec.Command("git", "-C", repo, "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// fromRemote reads a remote's URL — https, ssh:// or scp-like — as the API
// of its instance, over https, and the project's path, escaped. An ssh port
// is not the API's.
func fromRemote(remote string) (api, project string, ok bool) {
	var host, p string
	switch {
	case strings.Contains(remote, "://"):
		u, err := url.Parse(remote)
		if err != nil {
			return "", "", false
		}
		host, p = u.Host, u.Path
		if u.Scheme == "ssh" {
			host = u.Hostname()
		}
	case strings.Contains(remote, ":"):
		at := strings.LastIndex(remote, "@")
		host, p, _ = strings.Cut(remote[at+1:], ":")
	default:
		return "", "", false
	}
	p = strings.TrimSuffix(strings.Trim(p, "/"), ".git")
	if host == "" || p == "" {
		return "", "", false
	}
	return "https://" + host + "/api/v4", url.PathEscape(p), true
}

func path(t Target) string {
	if t.Kind == "merge-request" {
		return fmt.Sprintf("projects/:id/merge_requests/%d", t.ID)
	}
	return fmt.Sprintf("projects/:id/issues/%d", t.ID)
}

func (g *gitlab) Issue(id int) (*Issue, error) {
	out, err := g.api(path(Target{Kind: "issue", ID: id}))
	if err != nil {
		return nil, err
	}
	var v struct {
		IID         int      `json:"iid"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Labels      []string `json:"labels"`
		State       string   `json:"state"`
		Author      struct {
			Username string `json:"username"`
		} `json:"author"`
		Weight    *int `json:"weight"` // Premium's, Ultimate's
		Milestone *struct {
			Title string `json:"title"`
			Due   string `json:"due_date"`
		} `json:"milestone"`
	}
	if err := decode(out, &v); err != nil {
		return nil, err
	}
	if v.Labels == nil {
		v.Labels = []string{}
	}
	in, err := g.insider(v.Author.Username)
	is := &Issue{ID: v.IID, Title: v.Title, Body: v.Description, Labels: v.Labels, Closed: v.State == "closed",
		Author: v.Author.Username, Insider: in, Weight: v.Weight}
	if v.Milestone != nil {
		is.Milestone, is.MilestoneDue = v.Milestone.Title, v.Milestone.Due
	}
	return is, err
}

// MilestoneIssues lists the issues of the active milestone with this
// title, open and closed; none when there is no such milestone.
func (g *gitlab) MilestoneIssues(title string) ([]Issue, error) {
	m, err := g.milestoneIDs()
	if err != nil {
		return nil, err
	}
	if _, ok := m[title]; !ok {
		return nil, nil
	}
	return g.issues("all", "&milestone="+url.QueryEscape(title))
}

// CloseMilestone closes the active milestone with this title; none, it
// changes nothing.
func (g *gitlab) CloseMilestone(title string) error {
	m, err := g.milestoneIDs()
	if err != nil {
		return err
	}
	n, ok := m[title]
	if !ok {
		return nil
	}
	_, err = g.api("-X", "PUT", fmt.Sprintf("projects/:id/milestones/%d", n), "-f", "state_event=close")
	return err
}

// weights says whether the project's issues carry a weight: GitLab
// Premium's and Ultimate's payloads hold a `weight` key, null for none;
// Free's hold none (docs/research/priority-and-weight.md). A project with
// no issue keeps none yet.
func (g *gitlab) weights() (bool, error) {
	out, err := g.api("projects/:id/issues?per_page=1")
	if err != nil {
		return false, err
	}
	var v []map[string]json.RawMessage
	if err := decode(out, &v); err != nil {
		return false, err
	}
	if len(v) == 0 {
		return false, nil
	}
	_, ok := v[0]["weight"]
	return ok, nil
}

// setWeight sets an issue's weight, read back from GitLab's answer: Free
// ignores the key, its answer holding none (ADR-0040, "Writes").
func (g *gitlab) setWeight(issue, weight int) error {
	out, err := g.api("-X", "PUT", path(Target{Kind: "issue", ID: issue}), "-f", "weight="+strconv.Itoa(weight))
	if err != nil {
		return err
	}
	var v struct {
		Weight *int `json:"weight"`
	}
	if err := decode(out, &v); err != nil {
		return err
	}
	if v.Weight == nil || *v.Weight != weight {
		return fmt.Errorf("#%d: GitLab kept no weight %d (its weight is Premium's and Ultimate's)", issue, weight)
	}
	return nil
}

// pages decodes the arrays a paginated call prints, one a page.
func pages[T any](out []byte) ([]T, error) {
	var all []T
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var page []T
		if err := dec.Decode(&page); err != nil {
			return nil, fmt.Errorf("%w: unexpected answer: %v", ErrUnreachable, err)
		}
		all = append(all, page...)
	}
	return all, nil
}

func (g *gitlab) Issues() ([]Issue, error) { return g.issues("opened") }

// AllIssues: GitLab keeps no close reason; a closed issue's is left empty.
func (g *gitlab) AllIssues() ([]Issue, error) { return g.issues("all") }

// ErrRunsGap: GitLab's pipelines are not read as a role's `runs` input:
// a gap, said and not hidden, here and in docs/spec/role-contract.md.
// The inputs a role may declare: §2 "Inputs, from a short fixed list" of
// the decision record docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md.
var ErrRunsGap = errors.New("GitLab's pipelines are not read as runs: a gap of workline on GitLab")

// RunsAfter is a gap on GitLab: its pipelines are not read (ErrRunsGap).
func (g *gitlab) RunsAfter(since time.Time) ([]Run, error) { return nil, ErrRunsGap }

// ClosedPage lists one page of the closed issues, the last updated first:
// one call. GitLab keeps no close reason.
func (g *gitlab) ClosedPage(n int) ([]Issue, bool, error) {
	out, err := g.api(fmt.Sprintf("projects/:id/issues?state=closed&order_by=updated_at&sort=desc&per_page=%d&page=%d", ClosedPageSize, n))
	if err != nil {
		return nil, false, err
	}
	found, err := pages[struct {
		IID         int      `json:"iid"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Labels      []string `json:"labels"`
		Author      struct {
			Username string `json:"username"`
		} `json:"author"`
	}](out)
	if err != nil {
		return nil, false, err
	}
	var all []Issue
	for _, f := range found {
		all = append(all, Issue{ID: f.IID, Title: f.Title, Body: f.Description, Labels: f.Labels, Author: f.Author.Username, Closed: true})
	}
	return all, len(found) == ClosedPageSize, nil
}

func (g *gitlab) issues(state string, filters ...string) ([]Issue, error) {
	out, err := g.api("--paginate", "projects/:id/issues?state="+state+"&per_page=100"+strings.Join(filters, ""))
	if err != nil {
		return nil, err
	}
	found, err := pages[struct {
		IID         int      `json:"iid"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Labels      []string `json:"labels"`
		Milestone   *struct {
			Title string `json:"title"`
			Due   string `json:"due_date"`
		} `json:"milestone"`
		Author struct {
			Username string `json:"username"`
		} `json:"author"`
		State     string `json:"state"`
		Updated   string `json:"updated_at"`
		Weight    *int   `json:"weight"` // Premium's, Ultimate's
		Assignees []struct {
			Username string `json:"username"`
		} `json:"assignees"`
	}](out)
	if err == nil && state == "opened" {
		// What moved since the last tick read again (#2581): known before
		// an issue's notes and label events are asked, kept while it did
		// not move.
		moved := map[int]string{}
		for _, f := range found {
			moved[f.IID] = f.Updated
		}
		movedAt(g.repo, moved)
	}
	var all []Issue
	for _, f := range found {
		if f.Labels == nil {
			f.Labels = []string{}
		}
		// Who is of the project is not in the issue: its author's access
		// level, from the project's members.
		in, err := g.insider(f.Author.Username)
		if err != nil {
			return nil, err
		}
		is := Issue{ID: f.IID, Title: f.Title, Body: f.Description, Labels: f.Labels, Author: f.Author.Username, Insider: in, Closed: f.State == "closed", Weight: f.Weight}
		for _, a := range f.Assignees {
			is.Assignees = append(is.Assignees, a.Username)
		}
		if f.Milestone != nil {
			is.Milestone, is.MilestoneDue = f.Milestone.Title, f.Milestone.Due
		}
		all = append(all, is)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	if err != nil || state != "opened" {
		return all, err
	}
	blocked, err := g.blockedBy()
	if err != nil {
		return all, err
	}
	children, err := g.children()
	for i := range all {
		all[i].BlockedBy = blocked[all[i].ID]
		all[i].Children = children[all[i].ID]
	}
	return all, err
}

// children reads each open issue's tasks, open or closed, in the work
// items' hierarchy, in one GraphQL query a page of a hundred (ADR-0029);
// an issue with more than a hundred has the rest read on its own, page
// by page. A GitLab that answers it with errors — an instance without
// work items — has none: a parent's body lists its children.
func (g *gitlab) children() (map[int][]int, error) {
	out := map[int][]int{}
	after := ""
	for {
		var v struct {
			Project struct {
				WorkItems struct {
					Nodes []struct {
						IID     string `json:"iid"`
						Widgets []struct {
							Children *iidPage `json:"children"`
						} `json:"widgets"`
					} `json:"nodes"`
					PageInfo pageInfo `json:"pageInfo"`
				} `json:"workItems"`
			} `json:"project"`
		}
		vars := map[string]any{"p": g.projectPath()}
		if after != "" {
			vars["after"] = after
		}
		ok, err := g.graphql(`query($p: ID!, $after: String) { project(fullPath: $p) { workItems(state: opened, first: 100, after: $after) { nodes { iid widgets { ... on WorkItemWidgetHierarchy { children(first: 100) { nodes { iid } pageInfo { hasNextPage endCursor } } } } } pageInfo { hasNextPage endCursor } } } }`, vars, &v)
		if err != nil || !ok {
			return out, err
		}
		for _, n := range v.Project.WorkItems.Nodes {
			id, _ := strconv.Atoi(n.IID)
			for _, w := range n.Widgets {
				if w.Children == nil {
					continue
				}
				out[id] = append(out[id], w.Children.iids()...)
				rest, err := g.iidsAfter(childrenAfter, id, len(w.Children.Nodes), w.Children.PageInfo, func(data []byte) (iidPage, error) {
					var v struct {
						Project struct {
							WorkItems struct {
								Nodes []struct {
									Widgets []struct {
										Children *iidPage `json:"children"`
									} `json:"widgets"`
								} `json:"nodes"`
							} `json:"workItems"`
						} `json:"project"`
					}
					if err := decode(data, &v); err != nil {
						return iidPage{}, err
					}
					for _, n := range v.Project.WorkItems.Nodes {
						for _, w := range n.Widgets {
							if w.Children != nil {
								return *w.Children, nil
							}
						}
					}
					return iidPage{}, nil
				})
				out[id] = append(out[id], rest...)
				if err != nil {
					return out, err
				}
			}
		}
		if !v.Project.WorkItems.PageInfo.HasNextPage {
			return out, nil
		}
		after = v.Project.WorkItems.PageInfo.EndCursor
	}
}

// childrenAfter asks a work item's tasks past $after, a hundred a page.
const childrenAfter = `query($p: ID!, $iid: String!, $after: String) { project(fullPath: $p) { workItems(iid: $iid, first: 1) { nodes { widgets { ... on WorkItemWidgetHierarchy { children(first: 100, after: $after) { nodes { iid } pageInfo { hasNextPage endCursor } } } } } } } }`

// pageInfo is where a GraphQL page stopped: whether one follows, and
// the cursor to ask it after.
type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

// iidPage is a page of a GraphQL connection of issues or work items.
type iidPage struct {
	Nodes []struct {
		IID string `json:"iid"`
	} `json:"nodes"`
	PageInfo pageInfo `json:"pageInfo"`
}

// iids are the page's iids, as numbers.
func (p iidPage) iids() []int {
	var all []int
	for _, n := range p.Nodes {
		if id, err := strconv.Atoi(n.IID); err == nil {
			all = append(all, id)
		}
	}
	return all
}

// iidsAfter reads the rest of item iid's connection, from where a page
// stopped to its last page, read of it already: query asks it with $p,
// $iid and $after, pick finds it in the answer. A GitLab that answers no
// page more is no list ended: it is said, with how many were read, the
// rest unread.
func (g *gitlab) iidsAfter(query string, iid, read int, from pageInfo, pick func([]byte) (iidPage, error)) ([]int, error) {
	var all []int
	for at := from; at.HasNextPage; {
		var data json.RawMessage
		ok, err := g.graphql(query, map[string]any{"p": g.projectPath(), "iid": strconv.Itoa(iid), "after": at.EndCursor}, &data)
		if err == nil && !ok {
			err = fmt.Errorf("%w: GitLab answered no page past the first %d of #%d's list: the rest is not read", ErrUnreachable, read+len(all), iid)
		}
		if err != nil {
			return all, err
		}
		page, err := pick(data)
		if err != nil {
			return all, err
		}
		all = append(all, page.iids()...)
		at = page.PageInfo
	}
	return all, nil
}

// Closers reads what closed the issue last, from its state events: a
// commit pushed with a closing pattern (`source_commit`, its message read)
// or a merge request merged (`source_merge_request_id`, found among the
// merge requests closed_by lists, with its title and description). An
// issue closed by hand has none. GitLab writes no note for either: tried
// on gitlab.com, 2026-10-05.
func (g *gitlab) Closers(id int) ([]Closer, error) {
	t := Target{Kind: "issue", ID: id}
	out, err := g.api("--paginate", path(t)+"/resource_state_events?per_page=100")
	if err != nil {
		return nil, err
	}
	events, err := pages[struct {
		State  string `json:"state"`
		Commit string `json:"source_commit"`
		MR     int    `json:"source_merge_request_id"`
	}](out)
	if err != nil {
		return nil, err
	}
	commit, mr := "", 0 // the last closing's
	for _, e := range events {
		if e.State == "closed" {
			commit, mr = e.Commit, e.MR
		}
	}
	switch {
	case commit != "":
		c := Closer{Kind: "commit", Ref: commit[:min(8, len(commit))]}
		if out, err := g.api("projects/:id/repository/commits/" + commit); err == nil {
			var v struct {
				Message string `json:"message"`
			}
			if decode(out, &v) == nil {
				c.Text = v.Message
			}
		}
		return []Closer{c}, nil
	case mr != 0:
		out, err := g.api(path(t) + "/closed_by")
		if err != nil {
			return nil, err
		}
		var mrs []struct {
			ID          int    `json:"id"`
			IID         int    `json:"iid"`
			Title       string `json:"title"`
			Description string `json:"description"`
		}
		if err := decode(out, &mrs); err != nil {
			return nil, err
		}
		for _, m := range mrs {
			if m.ID == mr {
				return []Closer{{Kind: "pull-request", Ref: fmt.Sprintf("!%d", m.IID), Text: strings.TrimSpace(m.Title + "\n\n" + m.Description)}}, nil
			}
		}
	}
	return nil, nil
}

// blockedBy reads what each open issue waits on in GitLab's is_blocked_by
// links, in one GraphQL query a page of a hundred: empty on Free, where the
// links are not available (ADR-0028); an issue waiting on more than a
// hundred has the rest read on its own, page by page. A GitLab that
// answers the query with errors — an instance without the field — has
// none: the bodies say what an issue waits on.
func (g *gitlab) blockedBy() (map[int][]int, error) {
	out := map[int][]int{}
	after := ""
	for {
		var v struct {
			Project struct {
				Issues struct {
					Nodes []struct {
						IID             string  `json:"iid"`
						BlockedByIssues iidPage `json:"blockedByIssues"`
					} `json:"nodes"`
					PageInfo pageInfo `json:"pageInfo"`
				} `json:"issues"`
			} `json:"project"`
		}
		vars := map[string]any{"p": g.projectPath()}
		if after != "" {
			vars["after"] = after
		}
		ok, err := g.graphql(`query($p: ID!, $after: String) { project(fullPath: $p) { issues(state: opened, first: 100, after: $after) { nodes { iid blockedByIssues(first: 100) { nodes { iid } pageInfo { hasNextPage endCursor } } } pageInfo { hasNextPage endCursor } } } }`, vars, &v)
		if err != nil || !ok {
			return out, err
		}
		for _, n := range v.Project.Issues.Nodes {
			id, _ := strconv.Atoi(n.IID)
			out[id] = append(out[id], n.BlockedByIssues.iids()...)
			rest, err := g.iidsAfter(blockersAfter, id, len(n.BlockedByIssues.Nodes), n.BlockedByIssues.PageInfo, func(data []byte) (iidPage, error) {
				var v struct {
					Project struct {
						Issue struct {
							BlockedByIssues iidPage `json:"blockedByIssues"`
						} `json:"issue"`
					} `json:"project"`
				}
				err := decode(data, &v)
				return v.Project.Issue.BlockedByIssues, err
			})
			out[id] = append(out[id], rest...)
			if err != nil {
				// Never an issue offered first for blockers left unread.
				return out, err
			}
		}
		if !v.Project.Issues.PageInfo.HasNextPage {
			return out, nil
		}
		after = v.Project.Issues.PageInfo.EndCursor
	}
}

// blockersAfter asks what an issue waits on past $after, a hundred a page.
const blockersAfter = `query($p: ID!, $iid: String!, $after: String) { project(fullPath: $p) { issue(iid: $iid) { blockedByIssues(first: 100, after: $after) { nodes { iid } pageInfo { hasNextPage endCursor } } } } }`

// AddBlocker links id to blocker as is_blocked_by, one already there left.
// GitLab Free refuses the link type (403, "not available for current
// license"), as an instance without links does (404): false, and the body
// says it instead (ADR-0028).
func (g *gitlab) AddBlocker(id, blocker int) (bool, error) {
	out, err := g.api("--paginate", path(Target{Kind: "issue", ID: id})+"/links?per_page=100")
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	links, err := pages[struct {
		IID  int    `json:"iid"`
		Type string `json:"link_type"`
	}](out)
	if err != nil {
		return false, err
	}
	for _, l := range links {
		if l.IID == blocker && l.Type == "is_blocked_by" {
			return true, nil
		}
	}
	_, err = g.api("-X", "POST", path(Target{Kind: "issue", ID: id})+"/links", "-f", "target_project_id="+g.projectPath(),
		"-f", "target_issue_iid="+strconv.Itoa(blocker), "-f", "link_type=is_blocked_by")
	switch {
	case errors.Is(err, errNotFound), errors.Is(err, errForbidden) && strings.Contains(err.Error(), "license"):
		return false, nil
	case err != nil:
		return false, err
	}
	return true, nil
}

// RemoveBlocker deletes id's is_blocked_by link to blocker; one not
// there, or an instance without links, is left.
func (g *gitlab) RemoveBlocker(id, blocker int) error {
	out, err := g.api("--paginate", path(Target{Kind: "issue", ID: id})+"/links?per_page=100")
	if errors.Is(err, errNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	links, err := pages[struct {
		IID  int    `json:"iid"`
		Type string `json:"link_type"`
		Link int    `json:"issue_link_id"`
	}](out)
	if err != nil {
		return err
	}
	for _, l := range links {
		if l.IID == blocker && l.Type == "is_blocked_by" {
			if _, err := g.api("-X", "DELETE", path(Target{Kind: "issue", ID: id})+"/links/"+strconv.Itoa(l.Link)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Comments reads the notes' bodies alone: who wrote them is not asked,
// so a token that may not list the project's members reads them (#552).
func (g *gitlab) Comments(t Target) ([]string, error) {
	found, err := g.notes(t)
	var all []string
	for _, n := range found {
		all = append(all, n.Body)
	}
	return all, err
}

// Notes reads each note's author, of the project by their access level; a
// bot by its name, or as the project names it (botNamed). A token that may
// not list the members reads them all the same, with ErrAuthorsUnknown:
// none of the project, a bot as named, or the bot's own token's user
// (selfBot).
func (g *gitlab) Notes(t Target) ([]Note, error) {
	found, err := g.notes(t)
	if err != nil {
		return nil, err
	}
	var all []Note
	var unknown error
	for _, n := range found {
		bot := g.botNamed(n.Author.Username)
		in, err := g.insider(n.Author.Username)
		switch {
		case errors.Is(err, ErrAuthorsUnknown):
			unknown = err
			bot = bot || g.selfBot(n.Author.Username)
		case err != nil:
			return nil, err
		}
		all = append(all, Note{Body: n.Body, Author: n.Author.Username, Insider: in, Bot: bot, Created: n.Created, ID: strconv.Itoa(n.ID)})
	}
	return all, unknown
}

// gitlabNote is a note as GitLab lists it.
type gitlabNote struct {
	ID      int    `json:"id"`
	Body    string `json:"body"`
	System  bool   `json:"system"`
	Created string `json:"created_at"`
	Author  struct {
		Username string `json:"username"`
	} `json:"author"`
}

// notes lists t's notes, oldest first, GitLab's own left out ("changed
// the description", …).
func (g *gitlab) notes(t Target) ([]gitlabNote, error) {
	out, err := g.allNotes(t)
	if err != nil {
		return nil, err
	}
	found, err := pages[gitlabNote](out)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(n gitlabNote) bool { return n.System }), nil
}

// allNotes lists t's notes, oldest first, GitLab's own with them: the
// listing as GitLab pages it. Read incrementally (#2581), an open issue's
// kept is used while it did not move, and read within keptFor: its
// comments and the system notes its timeline reads, one listing.
func (g *gitlab) allNotes(t Target) ([]byte, error) {
	return g.keptListing(t, "gitlab-notes", "/notes?sort=asc&order_by=created_at&per_page=100")
}

// keptListing reads t's listing at path(t)+endpoint whole: an issue's, read
// incrementally (#2581), kept as kind while it did not move.
func (g *gitlab) keptListing(t Target, kind, endpoint string) ([]byte, error) {
	if t.Kind == "issue" {
		if out, ok := keptRead(g.repo, kind, t.ID); ok {
			return out, nil
		}
	}
	out, err := g.api("--paginate", path(t)+endpoint)
	if err != nil {
		return nil, err
	}
	if t.Kind == "issue" {
		keepRead(g.repo, kind, t.ID, out)
	}
	return out, nil
}

// editors are who last edited t's notes, by the note's id, those their
// author edited last, or none did, left out (ReadKept): GitLab's REST API
// does not say, its GraphQL does (`lastEditedBy`). A Maintainer may edit
// another's note. A token GraphQL refuses, the job's own, is an error.
func (g *gitlab) editors(t Target) (map[string]string, error) {
	kind := "issue"
	if t.Kind == "merge-request" {
		kind = "mergeRequest"
	}
	query := `query($p: ID!, $iid: String!, $after: String) { project(fullPath: $p) { item: ` + kind + `(iid: $iid) { notes(first: 100, after: $after) { nodes { id author { username } lastEditedBy { username } } pageInfo { hasNextPage endCursor } } } } }`
	by, after := map[string]string{}, ""
	for {
		var v struct {
			Project struct {
				Item struct {
					Notes struct {
						Nodes []struct {
							ID     string `json:"id"`
							Author struct {
								Username string `json:"username"`
							} `json:"author"`
							Editor *struct {
								Username string `json:"username"`
							} `json:"lastEditedBy"`
						} `json:"nodes"`
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
					} `json:"notes"`
				} `json:"item"`
			} `json:"project"`
		}
		vars := map[string]any{"p": g.projectPath(), "iid": strconv.Itoa(t.ID)}
		if after != "" {
			vars["after"] = after
		}
		ok, err := g.graphql(query, vars, &v)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("GitLab's GraphQL API did not answer who last edited the notes: a job's own token cannot ask it; give the job WORKLINE_GITLAB_TOKEN")
		}
		for _, n := range v.Project.Item.Notes.Nodes {
			if n.Editor != nil && n.Editor.Username != "" && n.Editor.Username != n.Author.Username {
				by[n.ID[strings.LastIndex(n.ID, "/")+1:]] = n.Editor.Username
			}
		}
		if !v.Project.Item.Notes.PageInfo.HasNextPage {
			return by, nil
		}
		after = v.Project.Item.Notes.PageInfo.EndCursor
	}
}

// mentioned reads GitLab's system notes naming an issue from elsewhere:
// "mentioned in commit 1a2b3c4d", "mentioned in merge request !7", with
// another project's path before the reference when it is another's —
// "group/other@1a2b3c4d", "group/other!7" —, kept in the reference so it
// is never taken for this project's.
var mentioned = regexp.MustCompile(`^mentioned in (?:(commit) (\S*?[0-9a-f]{7,40})|(merge request) (\S*?![0-9]+))$`)

// Trail reads when the issue last got the label, from its label events,
// and what names it, from its system notes: two listings (ADR-0031).
// Read incrementally (#2581), both kept are used while the issue did not
// move: the notes those its comments read.
func (g *gitlab) Trail(id int, label string) (Trail, error) {
	t := Target{Kind: "issue", ID: id}
	out, err := g.keptListing(t, "gitlab-label-events", "/resource_label_events?per_page=100")
	if err != nil {
		return Trail{}, err
	}
	events, err := pages[struct {
		Action  string `json:"action"`
		Created string `json:"created_at"`
		Label   *struct {
			Name string `json:"name"`
		} `json:"label"`
	}](out)
	if err != nil {
		return Trail{}, err
	}
	var tr Trail
	for _, e := range events {
		if e.Action == "add" && e.Label != nil && e.Label.Name == label {
			tr.Labeled = e.Created
		}
	}
	out, err = g.allNotes(t)
	if err != nil {
		return Trail{}, err
	}
	notes, err := pages[struct {
		Body    string `json:"body"`
		System  bool   `json:"system"`
		Created string `json:"created_at"`
	}](out)
	if err != nil {
		return Trail{}, err
	}
	for _, n := range notes {
		m := mentioned.FindStringSubmatch(strings.TrimSpace(n.Body))
		if !n.System || m == nil {
			continue
		}
		l := Link{Kind: "commit", Ref: m[2], At: n.Created}
		if m[3] != "" {
			l.Kind, l.Ref = "pull-request", m[4]
		}
		tr.Links = append(tr.Links, l)
	}
	return tr, nil
}

// LabelEvents reads the issue's label events, each with its user: a
// project or group access token's is a bot's; a person of the project by
// their access level (ADR-0038).
func (g *gitlab) LabelEvents(id int) ([]LabelEvent, error) {
	return g.labelEvents(Target{Kind: "issue", ID: id})
}

// labelEvents reads an issue's or a merge request's label events: an
// issue's through the listing its trail keeps (Trail), read again only
// when it moved (#2581).
func (g *gitlab) labelEvents(t Target) ([]LabelEvent, error) {
	out, err := g.keptListing(t, "gitlab-label-events", "/resource_label_events?per_page=100")
	if err != nil {
		return nil, err
	}
	found, err := pages[struct {
		Action  string `json:"action"`
		Created string `json:"created_at"`
		Label   *struct {
			Name string `json:"name"`
		} `json:"label"`
		User *struct {
			Username string `json:"username"`
		} `json:"user"`
	}](out)
	if err != nil {
		return nil, err
	}
	var events []LabelEvent
	for _, e := range found {
		if e.Label == nil {
			continue // a label deleted since
		}
		ev := LabelEvent{Label: e.Label.Name, Added: e.Action == "add", Note: Note{Created: e.Created}}
		if e.User != nil {
			ev.Author, ev.Bot = e.User.Username, g.botNamed(e.User.Username)
			if ev.Insider, err = g.insider(ev.Author); err != nil {
				return nil, err
			}
			ev.Writer = g.members[ev.Author] >= developer
		}
		events = append(events, ev)
	}
	return events, nil
}

// Reactions reads the emoji awarded to an issue's note: thumbsup and
// thumbsdown read as +1 and -1, as GitHub names them.
func (g *gitlab) Reactions(issue int, note string) ([]Reaction, error) {
	out, err := g.api("--paginate", fmt.Sprintf("%s/notes/%s/award_emoji?per_page=100", path(Target{Kind: "issue", ID: issue}), note))
	if err != nil {
		return nil, err
	}
	found, err := pages[struct {
		Name string `json:"name"`
		User struct {
			Username string `json:"username"`
		} `json:"user"`
	}](out)
	if err != nil {
		return nil, err
	}
	var all []Reaction
	for _, a := range found {
		r := Reaction{Emoji: map[string]string{"thumbsup": "+1", "thumbsdown": "-1"}[a.Name], Author: a.User.Username, Bot: g.botNamed(a.User.Username)}
		if r.Emoji == "" {
			r.Emoji = a.Name
		}
		if _, err := g.insider(r.Author); err != nil {
			return nil, err
		}
		r.Writer = g.members[r.Author] >= developer
		all = append(all, r)
	}
	return all, nil
}

// React awards an emoji to an issue's note; GitLab answers 404 "Award
// Emoji Name has already been taken" for one there already: done.
func (g *gitlab) React(id int, note, emoji string) error {
	if note == "" {
		return nil
	}
	_, err := g.api("-X", "POST", fmt.Sprintf("%s/notes/%s/award_emoji", path(Target{Kind: "issue", ID: id}), note), "-f", "name="+emoji)
	if errors.Is(err, errNotFound) {
		return nil
	}
	return err
}

// scopedLabels: GitLab's `key::value` labels (ADR-0038).
func (g *gitlab) scopedLabels() bool { return true }

// labelFilter is the project's issue list filtered on the label.
func (g *gitlab) labelFilter(label string) string {
	out, err := g.api("projects/:id")
	if err != nil {
		return ""
	}
	var p struct {
		Web string `json:"web_url"`
	}
	if json.Unmarshal(out, &p) != nil || p.Web == "" {
		return ""
	}
	return p.Web + "/-/issues?label_name[]=" + url.QueryEscape(label)
}

// issuePages is the address of the project's issues.
func (g *gitlab) issuePages() string {
	out, err := g.api("projects/:id")
	if err != nil {
		return ""
	}
	var p struct {
		Web string `json:"web_url"`
	}
	if json.Unmarshal(out, &p) != nil || p.Web == "" {
		return ""
	}
	return p.Web + "/-/issues/"
}

// commentAnchor is a note's place on its issue's page.
func (g *gitlab) commentAnchor(id string) string { return "#note_" + id }

// filePages is the address of the project's files, on its default branch
// (HEAD).
func (g *gitlab) filePages() string {
	if p := g.issuePages(); p != "" {
		return strings.TrimSuffix(p, "issues/") + "blob/HEAD/"
	}
	return ""
}

// Close closes an issue; a duplicate through GitLab's own quick action,
// which closes it and links the original.
func (g *gitlab) Close(id, dup int) error {
	t := Target{Kind: "issue", ID: id}
	if dup > 0 {
		_, err := g.api("-X", "POST", path(t)+"/notes", "-f", fmt.Sprintf("body=/duplicate #%d", dup))
		return err
	}
	_, err := g.api("-X", "PUT", path(t), "-f", "state_event=close")
	return err
}

func (g *gitlab) Comment(t Target, body, marker string) error {
	out, err := g.api("--paginate", path(t)+"/notes?per_page=100")
	if err != nil {
		return err
	}
	if strings.Contains(string(out), marker) {
		return nil
	}
	_, err = g.api("-X", "POST", path(t)+"/notes", "-f", "body="+body+"\n\n"+marker)
	return err
}

func (g *gitlab) Sticky(t Target, body, marker string, create bool) error {
	return g.sticky(t, body, marker, create, nil)
}

// stickyOwn edits the last note carrying marker that workline's own
// account wrote (KeepOwn); never another's.
func (g *gitlab) stickyOwn(t Target, body, marker string, create bool) error {
	own, err := g.own()
	if err != nil {
		return err
	}
	return g.sticky(t, body, marker, create, &own)
}

func (g *gitlab) sticky(t Target, body, marker string, create bool, own *Own) error {
	// Oldest first: GitLab lists the newest first unless asked.
	out, err := g.api("--paginate", path(t)+"/notes?sort=asc&order_by=created_at&per_page=100")
	if err != nil {
		return err
	}
	notes, err := pages[gitlabNote](out)
	if err != nil {
		return err
	}
	// The last carrying the marker, the one read (backlog's readBlock);
	// the last own wrote, when given (KeepOwn). GitLab lets only its
	// author, or a Maintainer, edit a note: one another token wrote — a
	// person's, before the project's bot took over — is left, and a new
	// one, this token's, carries the marker after it.
	for i := len(notes) - 1; i >= 0; i-- {
		if !strings.Contains(notes[i].Body, marker) {
			continue
		}
		if own != nil && !own.Wrote(Note{Author: notes[i].Author.Username}) {
			create = true
			continue
		}
		if notes[i].Body == body+"\n\n"+marker {
			return nil // as it is already: not edited again
		}
		_, err = g.api("-X", "PUT", fmt.Sprintf("%s/notes/%d", path(t), notes[i].ID), "-f", "body="+body+"\n\n"+marker)
		if !errors.Is(err, errForbidden) {
			return err
		}
		create = true
		break
	}
	if !create {
		return nil
	}
	_, err = g.api("-X", "POST", path(t)+"/notes", "-f", "body="+body+"\n\n"+marker)
	return err
}

// Renew posts the note anew, the token's, then deletes the ones carrying
// marker before it: GitLab mails an issue's participants for a new note,
// and for an edit only a user it newly mentions (Renewer). A note GitLab
// lets only its author or a Maintainer delete is left; the last one is
// read.
func (g *gitlab) Renew(t Target, body, marker string) error {
	out, err := g.api("--paginate", path(t)+"/notes?sort=asc&order_by=created_at&per_page=100")
	if err != nil {
		return err
	}
	notes, err := pages[struct {
		ID   int    `json:"id"`
		Body string `json:"body"`
	}](out)
	if err != nil {
		return err
	}
	if _, err := g.api("-X", "POST", path(t)+"/notes", "-f", "body="+body+"\n\n"+marker); err != nil {
		return err
	}
	for _, n := range notes {
		if !strings.Contains(n.Body, marker) {
			continue
		}
		if _, err := g.api("-X", "DELETE", fmt.Sprintf("%s/notes/%d", path(t), n.ID)); err != nil && !errors.Is(err, errNotFound) && !errors.Is(err, errForbidden) {
			return err
		}
	}
	return nil
}

func (g *gitlab) Label(t Target, add, remove []string) error {
	args := []string{"-X", "PUT", path(t)}
	if len(add) > 0 {
		args = append(args, "-f", "add_labels="+strings.Join(add, ","))
	}
	if len(remove) > 0 {
		args = append(args, "-f", "remove_labels="+strings.Join(remove, ","))
	}
	_, err := g.api(args...)
	return err
}

// titled is the open issue titled title, 0 for none: GitLab's search
// matches the words of a title, every page of it read for the one whose
// title is title.
func (g *gitlab) titled(title string) (int, error) {
	out, err := g.api("--paginate", "projects/:id/issues?state=opened&in=title&per_page=100&search="+url.QueryEscape(title))
	if err != nil {
		return 0, err
	}
	found, err := pages[struct {
		IID   int    `json:"iid"`
		Title string `json:"title"`
	}](out)
	if err != nil {
		return 0, err
	}
	for _, f := range found {
		if f.Title == title {
			return f.IID, nil
		}
	}
	return 0, nil
}

func (g *gitlab) OpenIssue(title, body, marker string) (int, error) {
	id, err := g.titled(title)
	if err != nil {
		return 0, err
	}
	if id != 0 {
		return id, g.Comment(Target{Kind: "issue", ID: id}, body, marker)
	}
	out, err := g.api("-X", "POST", "projects/:id/issues", "-f", "title="+title, "-f", "description="+body+"\n\n"+marker)
	if err != nil {
		return 0, err
	}
	var created struct {
		IID int `json:"iid"`
	}
	return created.IID, decode(out, &created)
}

// openMergeRequests lists the open merge requests as iid by source branch.
func (g *gitlab) openMergeRequests() (map[string]int, error) {
	list, err := g.openMergeRequestList()
	if err != nil {
		return nil, err
	}
	open := map[string]int{}
	for _, m := range list {
		open[m.branch] = m.id
	}
	return open, nil
}

func (g *gitlab) openMergeRequestList() ([]branchPull, error) {
	out, err := g.api("--paginate", "projects/:id/merge_requests?state=opened&per_page=100")
	if err != nil {
		return nil, err
	}
	type mr struct {
		IID           int    `json:"iid"`
		Source        string `json:"source_branch"`
		SourceProject int    `json:"source_project_id"`
		TargetProject int    `json:"target_project_id"`
	}
	var open []branchPull
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); { // one array a page
		var page []mr
		if err := dec.Decode(&page); err != nil {
			return nil, fmt.Errorf("%w: unexpected answer: %v", ErrUnreachable, err)
		}
		for _, m := range page {
			open = append(open, branchPull{m.IID, m.Source, m.SourceProject == m.TargetProject})
		}
	}
	return open, nil
}

func (g *gitlab) OpenMergeRequest(branch, base, title, body string, draft bool) (int, error) {
	open, err := g.openMergeRequests()
	if err != nil {
		return 0, err
	}
	if id, ok := open[branch]; ok {
		_, err := g.api("-X", "PUT", fmt.Sprintf("projects/:id/merge_requests/%d", id), "-f", "title="+title, "-f", "description="+body)
		return id, err
	}
	if draft { // GitLab's draft is a title starting "Draft:"
		title = "Draft: " + title
	}
	out, err := g.api("-X", "POST", "projects/:id/merge_requests", "-f", "source_branch="+branch, "-f", "target_branch="+base,
		"-f", "title="+title, "-f", "description="+body, "-f", "remove_source_branch=true")
	if err != nil {
		return 0, err
	}
	var created struct {
		IID int `json:"iid"`
	}
	if err := decode(out, &created); err != nil {
		return 0, err
	}
	return created.IID, nil
}

func (g *gitlab) OpenMergeRequests(prefix string) ([]string, error) {
	open, err := g.openMergeRequests()
	if err != nil {
		return nil, err
	}
	var out []string
	for branch := range open {
		if strings.HasPrefix(branch, prefix) {
			out = append(out, branch)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (g *gitlab) CloseMergeRequest(branch, body, marker string) error {
	open, err := g.openMergeRequestList()
	if err != nil {
		return err
	}
	// A fork's same-named source branch is another branch: never deleted,
	// never counted as one using this project's.
	id, here, others := 0, false, false
	for _, m := range open {
		if m.branch != branch {
			continue
		}
		if id == 0 {
			id, here = m.id, m.here
		} else if m.here {
			others = true
		}
	}
	if id == 0 {
		return nil
	}
	t := Target{Kind: "merge-request", ID: id}
	if err := g.Comment(t, body, marker); err != nil {
		return err
	}
	if _, err = g.api("-X", "PUT", path(t), "-f", "state_event=close"); err != nil {
		return err
	}
	if here && !others && OwnBranch(branch) {
		// Best effort: the merge request is closed already, a branch left is harmless.
		_, _ = g.api("-X", "DELETE", "projects/:id/repository/branches/"+url.PathEscape(branch))
	}
	return nil
}

func (g *gitlab) MergeRequest(id int) (MergeRequest, error) {
	out, err := g.api(path(Target{Kind: "merge-request", ID: id}))
	if err != nil {
		return MergeRequest{}, err
	}
	var mr struct {
		Source        string `json:"source_branch"`
		Target        string `json:"target_branch"`
		SourceProject int    `json:"source_project_id"`
		TargetProject int    `json:"target_project_id"`
		Title         string `json:"title"`
		Description   string `json:"description"`
		Draft         bool   `json:"draft"`
	}
	if err := decode(out, &mr); err != nil {
		return MergeRequest{}, err
	}
	return MergeRequest{ID: id, Branch: mr.Source, Base: mr.Target, Here: mr.SourceProject == mr.TargetProject, Title: mr.Title, Body: mr.Description, Draft: mr.Draft}, nil
}

// MarkReady marks a draft merge request ready: GitLab's draft is its
// title's prefix, taken off. One ready already is left.
func (g *gitlab) MarkReady(id int) error {
	mr, err := g.MergeRequest(id)
	if err != nil {
		return err
	}
	if !mr.Draft {
		return nil
	}
	title := draftPrefix.ReplaceAllString(mr.Title, "")
	_, err = g.api("-X", "PUT", path(Target{Kind: "merge-request", ID: id}), "-f", "title="+title)
	return err
}

// draftPrefix is what makes a GitLab merge request a draft: its title
// starting "Draft:", "[Draft]" or "(Draft)", any case.
var draftPrefix = regexp.MustCompile(`(?i)^\s*(\[draft\]|\(draft\)|draft:)\s*`)

// Squash reads the project's squash option: every one but "never" lets a
// merge request be squashed, its title the subject (GitLab's default
// template), nothing added after it. "always" squashes every merge
// request: a merge commit, if the project makes one, carries the squash,
// never the branch's commits, unless the squash's template quotes them.
func (g *gitlab) Squash(int) (Squash, error) {
	out, err := g.api("projects/:id")
	if err != nil {
		return Squash{}, err
	}
	var p struct {
		Option   string `json:"squash_option"`
		Template string `json:"squash_commit_template"`
	}
	if err := decode(out, &p); err != nil {
		return Squash{}, err
	}
	quotes := strings.Contains(p.Template, "%{all_commits}") || strings.Contains(p.Template, "%{first_commit}") ||
		strings.Contains(p.Template, "%{first_multiline_commit}")
	return Squash{On: p.Option != "never", Only: p.Option == "always" && !quotes}, nil
}

// ListMergeRequests reads each open merge request: one from another
// project is not here; a bot's is told by the users API (`bot`: a project
// or group access token's user, a service account), asked once an author
// whose name does not say it already. GitLab keeps every head under
// refs/merge-requests/<iid>/head.
func (g *gitlab) ListMergeRequests() ([]MergeRequest, error) {
	out, err := g.api("--paginate", "projects/:id/merge_requests?state=opened&per_page=100")
	if err != nil {
		return nil, err
	}
	type mr struct {
		IID           int    `json:"iid"`
		Source        string `json:"source_branch"`
		Target        string `json:"target_branch"`
		SourceProject int    `json:"source_project_id"`
		TargetProject int    `json:"target_project_id"`
		Title         string `json:"title"`
		Description   string `json:"description"`
		Author        struct {
			ID       int    `json:"id"`
			Username string `json:"username"`
		} `json:"author"`
		Labels []string `json:"labels"`
		Draft  bool     `json:"draft"`
		Auto   bool     `json:"merge_when_pipeline_succeeds"`
	}
	var all []MergeRequest
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); { // one array a page
		var page []mr
		if err := dec.Decode(&page); err != nil {
			return nil, fmt.Errorf("%w: unexpected answer: %v", ErrUnreachable, err)
		}
		for _, m := range page {
			bot := botName.MatchString(m.Author.Username)
			if !bot && m.Author.ID != 0 {
				if bot, err = g.isBot(m.Author.ID); err != nil {
					return nil, err
				}
			}
			all = append(all, MergeRequest{ID: m.IID, Branch: m.Source, Base: m.Target, Here: m.SourceProject == m.TargetProject,
				Title: m.Title, Body: m.Description, Author: m.Author.Username, Bot: bot, Head: fmt.Sprintf("refs/merge-requests/%d/head", m.IID),
				Labels: m.Labels, Draft: m.Draft, AutoMerge: m.Auto})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, nil
}

// MergedSince reads the merge requests merged, updated since (a merge
// updates one), each merged at since or after kept with the commit it
// became: its merge commit, else its squash commit, else its head, a
// fast-forward. GitLab keeps every head under refs/merge-requests/<iid>/head.
func (g *gitlab) MergedSince(since time.Time) ([]MergeRequest, error) {
	out, err := g.api("--paginate", "projects/:id/merge_requests?state=merged&updated_after="+url.QueryEscape(since.UTC().Format(time.RFC3339))+"&per_page=100")
	if err != nil {
		return nil, err
	}
	type mr struct {
		IID           int    `json:"iid"`
		Source        string `json:"source_branch"`
		Target        string `json:"target_branch"`
		SourceProject int    `json:"source_project_id"`
		TargetProject int    `json:"target_project_id"`
		Title         string `json:"title"`
		Author        struct {
			Username string `json:"username"`
		} `json:"author"`
		MergedAt string   `json:"merged_at"`
		Merge    string   `json:"merge_commit_sha"`
		Squash   string   `json:"squash_commit_sha"`
		SHA      string   `json:"sha"`
		Labels   []string `json:"labels"`
	}
	var all []MergeRequest
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); { // one array a page
		var page []mr
		if err := dec.Decode(&page); err != nil {
			return nil, fmt.Errorf("%w: unexpected answer: %v", ErrUnreachable, err)
		}
		for _, m := range page {
			at, err := time.Parse(time.RFC3339, m.MergedAt)
			if err != nil || at.Before(since) {
				continue
			}
			as := m.Merge
			for _, c := range []string{m.Squash, m.SHA} {
				if as == "" {
					as = c
				}
			}
			all = append(all, MergeRequest{ID: m.IID, Branch: m.Source, Base: m.Target, Here: m.SourceProject == m.TargetProject,
				Title: m.Title, Author: m.Author.Username, Head: fmt.Sprintf("refs/merge-requests/%d/head", m.IID), MergedAs: as, MergedAt: m.MergedAt, HeadSHA: m.SHA, Labels: m.Labels})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, nil
}

// isBot says whether a user is a bot, as the users API says (`bot`); a
// user gone (404) is none.
func (g *gitlab) isBot(id int) (bool, error) {
	if bot, ok := g.bots[id]; ok {
		return bot, nil
	}
	out, err := g.api(fmt.Sprintf("users/%d", id))
	var u struct {
		Bot bool `json:"bot"`
	}
	switch {
	case errors.Is(err, errNotFound):
	case err != nil:
		return false, err
	default:
		if err := decode(out, &u); err != nil {
			return false, err
		}
	}
	if g.bots == nil {
		g.bots = map[int]bool{}
	}
	g.bots[id] = u.Bot
	return u.Bot, nil
}

func (g *gitlab) KeepIssue(title, body string, create bool) (int, error) {
	id, err := g.titled(title)
	if err != nil {
		return 0, err
	}
	if id != 0 {
		_, err := g.api("-X", "PUT", fmt.Sprintf("projects/:id/issues/%d", id), "-f", "description="+body)
		return id, err
	}
	if !create {
		return 0, nil
	}
	out, err := g.api("-X", "POST", "projects/:id/issues", "-f", "title="+title, "-f", "description="+body)
	if err != nil {
		return 0, err
	}
	var created struct {
		IID int `json:"iid"`
	}
	return created.IID, decode(out, &created)
}

// milestoneIDs maps the active milestones' titles to their ids.
func (g *gitlab) milestoneIDs() (map[string]int, error) {
	all, err := g.milestones()
	m := map[string]int{}
	for _, x := range all {
		m[x.Title] = x.ID
	}
	return m, err
}

type gitlabMilestone struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Due   string `json:"due_date"`
}

// milestones lists the active milestones, each due on a day or not.
func (g *gitlab) milestones() ([]gitlabMilestone, error) {
	out, err := g.api("--paginate", "projects/:id/milestones?state=active&per_page=100")
	if err != nil {
		return nil, err
	}
	return pages[gitlabMilestone](out)
}

func (g *gitlab) Milestones() ([]Milestone, error) {
	all, err := g.milestones()
	var out []Milestone
	for _, x := range all {
		out = append(out, Milestone{Title: x.Title, Due: x.Due})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, err
}

func (g *gitlab) EnsureLabel(name, color, description string) error {
	return g.ensureRanked(name, color, description, 0)
}

// ensureRanked creates a label, a prioritized one when rank is above 0:
// GitLab's "Label priority" sort lists the lowest rank first (ADR-0040).
// One there already is left, its rank a person's.
func (g *gitlab) ensureRanked(name, color, description string, rank int) error {
	_, err := g.api("projects/:id/labels/" + url.PathEscape(name))
	if !errors.Is(err, errNotFound) {
		return err
	}
	args := []string{"-X", "POST", "projects/:id/labels", "-f", "name=" + name, "-f", "color=#" + color, "-f", "description=" + description}
	if rank > 0 {
		args = append(args, "-f", "priority="+strconv.Itoa(rank))
	}
	_, err = g.api(args...)
	return err
}

// projectLabels lists the project's labels, its groups' included, as
// GitLab gives them by default.
func (g *gitlab) projectLabels() ([]string, error) {
	out, err := g.api("--paginate", "projects/:id/labels?per_page=100")
	if err != nil {
		return nil, err
	}
	all, err := pages[struct {
		Name string `json:"name"`
	}](out)
	var names []string
	for _, l := range all {
		names = append(names, l.Name)
	}
	return names, err
}

func (g *gitlab) SetBody(id int, body string) error {
	_, err := g.api("-X", "PUT", path(Target{Kind: "issue", ID: id}), "-f", "description="+body)
	return err
}

func (g *gitlab) SetTitle(id int, title string) error {
	_, err := g.api("-X", "PUT", path(Target{Kind: "issue", ID: id}), "-f", "title="+title)
	return err
}

// AddSubIssue makes child a task of parent: an issue's children on GitLab
// are tasks, a work item type the REST API still lists, labels and
// comments as an issue (ADR-0022). The hierarchy is the work items'
// GraphQL API's only: the child is converted to a task, then given its
// parent. A GitLab that refuses either — an instance without work items —
// answers false, and the parent's body lists the child instead.
func (g *gitlab) AddSubIssue(parent, child int) (bool, error) {
	ids := map[int]string{}
	for _, iid := range []int{parent, child} {
		out, err := g.api(path(Target{Kind: "issue", ID: iid}))
		if err != nil {
			return false, err
		}
		var v struct {
			ID   int    `json:"id"`
			Type string `json:"issue_type"`
		}
		if err := decode(out, &v); err != nil {
			return false, err
		}
		ids[iid] = fmt.Sprintf("gid://gitlab/WorkItem/%d", v.ID)
		if iid == child && v.Type != "task" {
			// The project's Task type, then the conversion.
			var types struct {
				Project struct {
					WorkItemTypes struct {
						Nodes []struct{ ID, Name string }
					}
				}
			}
			ok, err := g.graphql(`query($p: ID!) { project(fullPath: $p) { workItemTypes(name: TASK) { nodes { id name } } } }`,
				map[string]any{"p": g.projectPath()}, &types)
			if err != nil || !ok || len(types.Project.WorkItemTypes.Nodes) == 0 {
				return false, err
			}
			var conv struct {
				WorkItemConvert struct{ Errors []string }
			}
			ok, err = g.graphql(`mutation($id: WorkItemID!, $t: WorkItemsTypeID!) { workItemConvert(input: {id: $id, workItemTypeId: $t}) { errors } }`,
				map[string]any{"id": ids[iid], "t": types.Project.WorkItemTypes.Nodes[0].ID}, &conv)
			if err != nil || !ok || len(conv.WorkItemConvert.Errors) > 0 {
				return false, err
			}
		}
	}
	var up struct {
		WorkItemUpdate struct{ Errors []string }
	}
	ok, err := g.graphql(`mutation($id: WorkItemID!, $p: WorkItemID!) { workItemUpdate(input: {id: $id, hierarchyWidget: {parentId: $p}}) { errors } }`,
		map[string]any{"id": ids[child], "p": ids[parent]}, &up)
	return err == nil && ok && len(up.WorkItemUpdate.Errors) == 0, err
}

// projectPath is the project's full path, for GraphQL, which takes no
// numeric id: CI's, else the remote's, read by connect, which its caller
// has called.
func (g *gitlab) projectPath() string {
	if p := os.Getenv("CI_PROJECT_PATH"); p != "" {
		return p
	}
	p, _ := url.PathUnescape(g.project)
	return p
}

// graphql runs one query on GitLab's GraphQL API and decodes its data into
// v; ok is false when GitLab answered with errors — a refusal, said by the
// caller's fallback — and err when it could not be reached.
func (g *gitlab) graphql(query string, vars map[string]any, v any) (bool, error) {
	if err := g.connect(); err != nil {
		return false, err
	}
	payload, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	// A query only reads, though sent as a POST, its shorthand `{…}` too;
	// a mutation, or anything else, writes.
	q := strings.TrimSpace(query)
	read := strings.HasPrefix(q, "query") || strings.HasPrefix(q, "{")
	a, err := g.send("POST", strings.TrimSuffix(g.base, "/v4")+"/graphql", "application/json", payload, read)
	if err != nil {
		return false, err
	}
	if a.code >= 300 {
		return false, fmt.Errorf("%w: GitLab GraphQL: %s %s%s", ErrUnreachable, a.status, strings.TrimSpace(string(a.data)), aside(a.note))
	}
	var answer struct {
		Data   json.RawMessage `json:"data"`
		Errors []any           `json:"errors"`
	}
	if err := decode(a.data, &answer); err != nil {
		return false, err
	}
	if len(answer.Errors) > 0 || len(answer.Data) == 0 || string(answer.Data) == "null" {
		return false, nil
	}
	return true, decode(answer.Data, v)
}

func (g *gitlab) SetMilestone(id int, title string) error {
	m, err := g.milestoneIDs()
	if err != nil {
		return err
	}
	n, ok := m[title]
	if !ok {
		out, err := g.api("-X", "POST", "projects/:id/milestones", "-f", "title="+title)
		if err != nil {
			return err
		}
		var created struct {
			ID int `json:"id"`
		}
		if err := decode(out, &created); err != nil {
			return err
		}
		n = created.ID
	}
	_, err = g.api("-X", "PUT", path(Target{Kind: "issue", ID: id}), "-f", fmt.Sprintf("milestone_id=%d", n))
	return err
}

// DescribeMergeRequest rewrites a merge request's description.
func (g *gitlab) DescribeMergeRequest(id int, body string) error {
	_, err := g.api("-X", "PUT", path(Target{Kind: "merge-request", ID: id}), "-f", "description="+body)
	return err
}

// RetitleMergeRequest renames a merge request, its Draft prefix kept.
func (g *gitlab) RetitleMergeRequest(id int, title string) error {
	mr, err := g.MergeRequest(id)
	if err != nil {
		return err
	}
	if mr.Draft {
		title = "Draft: " + draftPrefix.ReplaceAllString(title, "")
	}
	_, err = g.api("-X", "PUT", path(Target{Kind: "merge-request", ID: id}), "-f", "title="+title)
	return err
}

// assign adds login to the issue's assignees (Assign): GitLab takes them
// by user id, all of them at once, so those it has are kept.
func (g *gitlab) assign(id int, login string) error {
	out, err := g.api("users?username=" + url.QueryEscape(login))
	if err != nil {
		return err
	}
	var users []struct {
		ID int `json:"id"`
	}
	if err := decode(out, &users); err != nil {
		return err
	}
	if len(users) == 0 {
		return fmt.Errorf("%w: GitLab knows no user %q", errRefused, login)
	}
	out, err = g.api(path(Target{Kind: "issue", ID: id}))
	if err != nil {
		return err
	}
	var is struct {
		Assignees []struct {
			ID int `json:"id"`
		} `json:"assignees"`
	}
	if err := decode(out, &is); err != nil {
		return err
	}
	args := []string{"-X", "PUT", path(Target{Kind: "issue", ID: id})}
	for _, a := range is.Assignees {
		if a.ID == users[0].ID {
			return nil
		}
		args = append(args, "-f", fmt.Sprintf("assignee_ids[]=%d", a.ID))
	}
	args = append(args, "-f", fmt.Sprintf("assignee_ids[]=%d", users[0].ID))
	_, err = g.api(args...)
	return err
}
