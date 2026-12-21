package forge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// github talks to GitHub through the gh CLI and its REST API. Issues and pull
// requests share numbers, comments and labels there, so both use the issue
// endpoints. Tried live on 2026-09-24: comment, label added (GitHub creates a
// missing label), label removed, and every write replayed without duplicates.
// Not yet tried live: OpenIssue.
type github struct {
	repo    string
	login   string           // the token's user, read once (me)
	writers map[string]bool  // who may write to the repository, read once each
	unread  map[string]error // whose rights the token could not read, asked once each
	owner   *Own             // workline's own account, read once (own)
	queues  map[string]bool  // whether a base runs a merge queue, as Guarded read it; taken by NativeQueue
}

func (g *github) api(args ...string) ([]byte, error) {
	return run(g.repo, "gh", append([]string{"api"}, args...)...)
}

// quotaFree says whether a gh call costs no quota: GitHub's rate_limit
// (docs/spec/routing.md, the API budget), read by the tick each beat (#2460), never
// counted in Calls.
func quotaFree(args []string) bool {
	return len(args) > 1 && args[0] == "api" && args[1] == "rate_limit"
}

func (g *github) Issue(id int) (*Issue, error) {
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/issues/%d", id))
	if err != nil {
		return nil, err
	}
	var v struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		Body   string `json:"body"`
		State  string `json:"state"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		Association string `json:"author_association"`
		Reason      string `json:"state_reason"`
		Milestone   *struct {
			Title string `json:"title"`
			Due   string `json:"due_on"`
		} `json:"milestone"`
		// Its values in the organisation's issue fields (ADR-0040).
		FieldValues []struct {
			Name   string `json:"issue_field_name"`
			Option *struct {
				Name string `json:"name"`
			} `json:"single_select_option"`
		} `json:"issue_field_values"`
	}
	if err := decode(out, &v); err != nil {
		return nil, err
	}
	is := &Issue{ID: v.Number, Title: v.Title, Body: v.Body, Labels: []string{}, Closed: v.State == "closed",
		Author: v.User.Login, Insider: insider(v.Association), Reason: v.Reason}
	if v.Milestone != nil {
		is.Milestone, is.MilestoneDue = v.Milestone.Title, v.Milestone.Due[:min(len(v.Milestone.Due), 10)]
	}
	for _, l := range v.Labels {
		is.Labels = append(is.Labels, l.Name)
	}
	for _, f := range v.FieldValues {
		if f.Option != nil {
			if is.Fields == nil {
				is.Fields = map[string]string{}
			}
			is.Fields[f.Name] = f.Option.Name
		}
	}
	return is, nil
}

// lines decodes the JSON values gh prints one after another, as --jq
// prints them for every page.
func lines[T any](out []byte) ([]T, error) {
	var all []T
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var v T
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("%w: unexpected answer: %v", ErrUnreachable, err)
		}
		all = append(all, v)
	}
	return all, nil
}

func (g *github) Issues() ([]Issue, error) { return g.issues("open") }

func (g *github) AllIssues() ([]Issue, error) { return g.issues("all") }

func (g *github) issues(state string, filters ...string) ([]Issue, error) {
	endpoint := "repos/{owner}/{repo}/issues?state=" + state + "&per_page=100" + strings.Join(filters, "")
	jq := ".[] | select(.pull_request == null) | {id: .number, updated: (.updated_at // \"\"), title, body: (.body // \"\"), labels: [.labels[].name], milestone: (.milestone.title // \"\"), \"milestone-due\": ((.milestone.due_on // \"\") | .[0:10]), author: .user.login, association: .author_association, closed: (.state == \"closed\"), reason: (.state_reason // \"\"), assignees: [.assignees[]?.login], blocked: (.issue_dependencies_summary.total_blocked_by // 0), subs: (.sub_issues_summary.total // 0), repo: .repository_url, fields: ([.issue_field_values[]? | select(.single_select_option != null) | {key: .issue_field_name, value: .single_select_option.name}] | from_entries)}"
	var out []byte
	var err error
	if out, err = g.pages(endpoint, jq); err != nil {
		return nil, err
	}
	found, err := lines[struct {
		Issue
		Updated     string `json:"updated"`
		Association string `json:"association"`
		Blocked     int    `json:"blocked"`
		Subs        int    `json:"subs"`
		Repo        string `json:"repo"`
	}](out)
	if err != nil {
		return nil, err
	}
	if state == "open" {
		// What moved since the last tick read again (#2443): known before
		// its waits and sub-issues are asked, kept while it did not move.
		moved := map[int]string{}
		for _, f := range found {
			moved[f.ID] = f.Updated
		}
		g.movedAt(moved)
	}
	var all []Issue
	for _, f := range found {
		f.Insider = insider(f.Association)
		if f.Blocked > 0 && state == "open" {
			// The listing says how many it waits on; only those are asked
			// which (ADR-0028).
			if f.BlockedBy, err = g.keptIDs(fmt.Sprintf("blocked-by %d", f.Blocked), f.ID, func() ([]int, error) { return g.blockedBy(f.ID) }); err != nil {
				return nil, err
			}
		}
		if f.Subs > 0 && state == "open" {
			// The listing says how many sub-issues it has; only those
			// parents are asked which (ADR-0029).
			if f.Children, err = g.keptIDs(fmt.Sprintf("sub-issues %d", f.Subs), f.ID, func() ([]int, error) { return g.subIssues(f.ID, f.Repo) }); err != nil {
				return nil, err
			}
		}
		all = append(all, f.Issue)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, err
}

// pages reads a listing whole, --jq applied to each page: conditionally,
// page by page, when on (#1762); else gh following the pages.
func (g *github) pages(endpoint, jq string) ([]byte, error) {
	if !conditional {
		return g.api("--paginate", endpoint, "--jq", jq)
	}
	var out []byte
	for page := 1; ; page++ {
		body, next, err := g.listing(endpoint+"&page="+strconv.Itoa(page), jq)
		if err != nil {
			return nil, err
		}
		out = append(out, body...)
		if !next {
			return out, nil
		}
	}
}

// ClosedPage lists one page of the closed issues, the last updated first:
// one call, its pull requests left out.
func (g *github) ClosedPage(n int) ([]Issue, bool, error) {
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/issues?state=closed&sort=updated&direction=desc&per_page=%d&page=%d", ClosedPageSize, n),
		"--jq", ".[] | {id: .number, title, body: (.body // \"\"), labels: [.labels[].name], author: .user.login, reason: (.state_reason // \"\"), pr: (.pull_request != null)}")
	if err != nil {
		return nil, false, err
	}
	found, err := lines[struct {
		Issue
		PR bool `json:"pr"`
	}](out)
	if err != nil {
		return nil, false, err
	}
	var all []Issue
	for _, f := range found {
		if !f.PR {
			f.Closed = true
			all = append(all, f.Issue)
		}
	}
	return all, len(found) == ClosedPageSize, nil
}

// keptIDs is issue id's list of kind, its blockers or sub-issues, read
// by read: read incrementally (#2443), the list kept is used while the
// issue did not move, the count the listing gives in kind unchanged.
func (g *github) keptIDs(kind string, id int, read func() ([]int, error)) ([]int, error) {
	if out, ok := g.keptRead(kind, id); ok {
		var ids []int
		if json.Unmarshal(out, &ids) == nil {
			return ids, nil
		}
	}
	ids, err := read()
	if err != nil {
		return nil, err
	}
	if out, err := json.Marshal(ids); err == nil {
		g.keepRead(kind, id, out)
	}
	return ids, nil
}

// subIssues lists a parent's sub-issues, open or closed, by number; with
// repo (its repository_url), only those of the same repository — GitHub
// allows a sub-issue from another, whose number means another issue here.
func (g *github) subIssues(parent int, repo string) ([]int, error) {
	filter := ".[].number"
	if repo != "" {
		filter = fmt.Sprintf(".[] | select(.repository_url == %q) | .number", repo)
	}
	out, err := g.api("--paginate", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/sub_issues?per_page=100", parent), "--jq", filter)
	if err != nil {
		return nil, err
	}
	var ids []int
	for _, f := range strings.Fields(string(out)) {
		if n, err := strconv.Atoi(f); err == nil {
			ids = append(ids, n)
		}
	}
	return ids, nil
}

// closersQuery asks what closed an issue last: GitHub's ClosedEvent names
// its closer, the pull request merged or the commit pushed.
const closersQuery = `query($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) { issue(number: $number) { timelineItems(itemTypes: [CLOSED_EVENT], last: 1) { nodes { ... on ClosedEvent { closer { __typename ... on PullRequest { number title body } ... on Commit { abbreviatedOid message } } } } } } } }`

// Closers reads the closer of the issue's last closing: one GraphQL call.
// An issue closed by hand has none.
func (g *github) Closers(id int) ([]Closer, error) {
	out, err := g.api("graphql", "-f", "query="+closersQuery, "-F", "owner={owner}", "-F", "name={repo}", "-F", fmt.Sprintf("number=%d", id))
	if err != nil {
		return nil, err
	}
	var v struct {
		Data struct {
			Repository struct {
				Issue struct {
					Timeline struct {
						Nodes []struct {
							Closer *struct {
								Type    string `json:"__typename"`
								Number  int    `json:"number"`
								Title   string `json:"title"`
								Body    string `json:"body"`
								Oid     string `json:"abbreviatedOid"`
								Message string `json:"message"`
							} `json:"closer"`
						} `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"issue"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := decode(out, &v); err != nil {
		return nil, err
	}
	var all []Closer
	for _, n := range v.Data.Repository.Issue.Timeline.Nodes {
		switch c := n.Closer; {
		case c == nil:
		case c.Type == "PullRequest":
			all = append(all, Closer{Kind: "pull-request", Ref: fmt.Sprintf("#%d", c.Number), Text: strings.TrimSpace(c.Title + "\n\n" + c.Body)})
		case c.Type == "Commit":
			all = append(all, Closer{Kind: "commit", Ref: c.Oid, Text: c.Message})
		}
	}
	return all, nil
}

// trailQuery asks an issue's timeline for its labels set and what names
// it: a pull request linked by hand (ConnectedEvent) or naming it
// (CrossReferencedEvent), a commit naming it (ReferencedEvent), each with
// when (docs/research/product-owner.md, "What is next, and what is stuck"):
// a hundred events a page after $endCursor, gh following the pages.
var trailQuery = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) { repository(owner: $owner, name: $name) { issue(number: $number) { ` + fmt.Sprintf(trailFields, ", after: $endCursor") + ` } } }`

// trailFields is what trailQuery asks of an issue, oldest first, its %s
// where the page starts.
const trailFields = `timelineItems(itemTypes: [LABELED_EVENT, CONNECTED_EVENT, CROSS_REFERENCED_EVENT, REFERENCED_EVENT], first: 100%s) { pageInfo { hasNextPage endCursor } nodes { __typename ... on LabeledEvent { createdAt label { name } } ... on ConnectedEvent { createdAt subject { __typename ... on PullRequest { number } } } ... on CrossReferencedEvent { createdAt isCrossRepository source { __typename ... on PullRequest { number repository { nameWithOwner } } } } ... on ReferencedEvent { createdAt commit { abbreviatedOid } } } }`

// trailsAtOnce: the most issues one GraphQL call reads the timeline of
// (#2443): a hundred events each, well under GitHub's node limit.
const trailsAtOnce = 100

// Trail reads an issue's timeline events of those kinds, every page: one
// GraphQL call a hundred. The report says from them what is stuck: an issue ready
// for days with nothing started since it got the label, the decision
// recorded in
// docs/adr/0031-the-report-opens-with-what-is-next-and-what-is-stuck.md.
// Read incrementally (#2443), the timeline kept is used while the issue
// did not move; else those of every open issue that moved are read with
// it, one call.
func (g *github) Trail(id int, label string) (Trail, error) {
	if out, ok := g.keptRead("trail", id); ok {
		return trailOf(out, label)
	}
	if ids := g.unkept("trail", id); len(ids) > 1 {
		if out, ok := g.trails(ids[:min(len(ids), trailsAtOnce)]); ok {
			return trailOf(out, label)
		}
	}
	out, err := g.api("graphql", "--paginate", "-f", "query="+trailQuery, "-F", "owner={owner}", "-F", "name={repo}", "-F", fmt.Sprintf("number=%d", id))
	if err != nil {
		return Trail{}, err
	}
	g.keepRead("trail", id, out)
	return trailOf(out, label)
}

// trails reads the timelines of ids in one GraphQL call, each issue under
// its own alias, a page each, and keeps each as trailQuery's answer
// would be (#2443): ids[0]'s answer, and whether the call was answered.
// One that failed keeps nothing, each read again on its own. An issue
// with more than a page has the rest read then, from where its page
// ended, every page, and kept with it; one whose rest fails is not kept,
// read again on its own.
func (g *github) trails(ids []int) ([]byte, bool) {
	q := "query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) {"
	for _, id := range ids {
		q += fmt.Sprintf(" i%d: issue(number: %d) { %s }", id, id, fmt.Sprintf(trailFields, ""))
	}
	q += " } }"
	out, err := g.api("graphql", "-f", "query="+q, "-F", "owner={owner}", "-F", "name={repo}")
	if err != nil {
		return nil, false
	}
	var v struct {
		Data struct {
			Repository map[string]json.RawMessage `json:"repository"`
		} `json:"data"`
	}
	if json.Unmarshal(out, &v) != nil {
		return nil, false
	}
	var first []byte
	for i, id := range ids {
		issue := v.Data.Repository[fmt.Sprintf("i%d", id)]
		if len(issue) == 0 {
			issue = json.RawMessage("null") // an answer saying no timeline: as one asked alone
		}
		one, err := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]json.RawMessage{"issue": issue}}})
		if err != nil {
			return nil, false
		}
		var more struct {
			Timeline struct {
				Page pageInfo `json:"pageInfo"`
			} `json:"timelineItems"`
		}
		if json.Unmarshal(issue, &more) == nil && more.Timeline.Page.HasNextPage {
			rest, err := g.api("graphql", "--paginate", "-f", "query="+trailQuery, "-F", "owner={owner}", "-F", "name={repo}",
				"-F", fmt.Sprintf("number=%d", id), "-f", "endCursor="+more.Timeline.Page.EndCursor)
			if err != nil {
				continue
			}
			one = append(append(one, '\n'), rest...)
		}
		g.keepRead("trail", id, one)
		if i == 0 {
			first = one
		}
	}
	return first, first != nil
}

// trailOf reads trailQuery's answer, every page of it, the label's
// events of label.
func trailOf(out []byte, label string) (Trail, error) {
	type pr struct {
		Type       string `json:"__typename"`
		Number     int    `json:"number"`
		Repository struct {
			Name string `json:"nameWithOwner"`
		} `json:"repository"`
	}
	type answer struct {
		Data struct {
			Repository struct {
				Issue struct {
					Timeline struct {
						Nodes []struct {
							Type      string `json:"__typename"`
							CreatedAt string `json:"createdAt"`
							Cross     bool   `json:"isCrossRepository"`
							Label     *struct {
								Name string `json:"name"`
							} `json:"label"`
							Subject *pr `json:"subject"`
							Source  *pr `json:"source"`
							Commit  *struct {
								Oid string `json:"abbreviatedOid"`
							} `json:"commit"`
						} `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"issue"`
			} `json:"repository"`
		} `json:"data"`
	}
	pages, err := lines[answer](out)
	if err != nil {
		return Trail{}, err
	}
	var t Trail
	for _, v := range pages {
		for _, n := range v.Data.Repository.Issue.Timeline.Nodes {
			switch {
			case n.Type == "LabeledEvent" && n.Label != nil && (n.Label.Name == label || slices.Contains(AcceptedLabels, n.Label.Name)):
				if n.Label.Name == label {
					t.Labeled = n.CreatedAt
				}
				if slices.Contains(AcceptedLabels, n.Label.Name) {
					t.Accepted = n.CreatedAt
				}
			case n.Subject != nil && n.Subject.Type == "PullRequest":
				t.Links = append(t.Links, Link{Kind: "pull-request", Ref: fmt.Sprintf("#%d", n.Subject.Number), At: n.CreatedAt})
			case n.Source != nil && n.Source.Type == "PullRequest":
				ref := fmt.Sprintf("#%d", n.Source.Number)
				if n.Cross {
					ref = n.Source.Repository.Name + ref // another repository's, never taken for this one's
				}
				t.Links = append(t.Links, Link{Kind: "pull-request", Ref: ref, At: n.CreatedAt})
			case n.Commit != nil:
				t.Links = append(t.Links, Link{Kind: "commit", Ref: n.Commit.Oid, At: n.CreatedAt})
			}
		}
	}
	return t, nil
}

// versionsQuery asks an issue's edit history: each edit's `diff` holds
// the whole body as that edit left it, the newest first, the body it was
// opened with last; an edit deleted holds none (checked on workline's
// issues, 2026-10-17). A hundred a page, gh following the pages.
const versionsQuery = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) { repository(owner: $owner, name: $name) { issue(number: $number) { userContentEdits(first: 100, after: $endCursor) { nodes { diff } pageInfo { hasNextPage endCursor } } } } }`

// Versions reads the bodies an issue had, from its whole edit history:
// one GraphQL call a hundred edits (ADR-0046).
func (g *github) Versions(id int) ([]string, error) {
	out, err := g.api("graphql", "--paginate", "-f", "query="+versionsQuery, "-F", "owner={owner}", "-F", "name={repo}", "-F", fmt.Sprintf("number=%d", id))
	if err != nil {
		return nil, err
	}
	pages, err := lines[struct {
		Data struct {
			Repository struct {
				Issue struct {
					Edits struct {
						Nodes []struct {
							Diff *string `json:"diff"`
						} `json:"nodes"`
					} `json:"userContentEdits"`
				} `json:"issue"`
			} `json:"repository"`
		} `json:"data"`
	}](out)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, p := range pages {
		for _, n := range p.Data.Repository.Issue.Edits.Nodes {
			if n.Diff != nil {
				all = append(all, *n.Diff)
			}
		}
	}
	return all, nil
}

// insider says whether GitHub's author_association gives write access:
// the owner, a member of the organisation, a collaborator.
func insider(association string) bool {
	return association == "OWNER" || association == "MEMBER" || association == "COLLABORATOR"
}

func (g *github) EnsureLabel(name, color, description string) error {
	_, err := g.api("repos/{owner}/{repo}/labels/" + url.PathEscape(name))
	if !errors.Is(err, errNotFound) {
		return err
	}
	_, err = g.api("-X", "POST", "repos/{owner}/{repo}/labels", "-f", "name="+name, "-f", "color="+color, "-f", "description="+description)
	return err
}

// projectLabels lists the repository's labels.
func (g *github) projectLabels() ([]string, error) {
	out, err := g.api("--paginate", "repos/{owner}/{repo}/labels?per_page=100", "--jq", ".[] | {name}")
	if err != nil {
		return nil, err
	}
	all, err := lines[struct {
		Name string `json:"name"`
	}](out)
	var names []string
	for _, l := range all {
		names = append(names, l.Name)
	}
	return names, err
}

func (g *github) SetBody(id int, body string) error {
	_, err := g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/issues/%d", id), "-f", "body="+body)
	return err
}

func (g *github) SetTitle(id int, title string) error {
	_, err := g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/issues/%d", id), "-f", "title="+title)
	return err
}

// AddSubIssue links child under parent with GitHub's sub-issues, which
// take the child's id, not its number; one already linked is left.
func (g *github) AddSubIssue(parent, child int) (bool, error) {
	have, err := g.subIssues(parent, "")
	if err != nil {
		return false, err
	}
	if slices.Contains(have, child) {
		return true, nil
	}
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/issues/%d", child), "--jq", ".id")
	if err != nil {
		return false, err
	}
	_, err = g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/sub_issues", parent), "-F", "sub_issue_id="+strings.TrimSpace(string(out)))
	return err == nil, err
}

// blockedBy lists the issues id waits on, open or closed, in GitHub's
// issue dependencies.
func (g *github) blockedBy(id int) ([]int, error) {
	out, err := g.api("--paginate", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocked_by?per_page=100", id), "--jq", ".[].number")
	if err != nil {
		return nil, err
	}
	var ids []int
	for _, f := range strings.Fields(string(out)) {
		if n, err := strconv.Atoi(f); err == nil {
			ids = append(ids, n)
		}
	}
	return ids, nil
}

// AddBlocker records that id is blocked by blocker in GitHub's issue
// dependencies, which take the blocker's id, not its number; one already
// there is left. A GitHub without them (an older server) answers 404: the
// body says it instead (ADR-0028).
func (g *github) AddBlocker(id, blocker int) (bool, error) {
	have, err := g.blockedBy(id)
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if slices.Contains(have, blocker) {
		return true, nil
	}
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/issues/%d", blocker), "--jq", ".id")
	if err != nil {
		return false, err
	}
	_, err = g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocked_by", id), "-F", "issue_id="+strings.TrimSpace(string(out)))
	return err == nil, err
}

// RemoveBlocker takes blocker off id's issue dependencies, by the
// blocker's id; one not there, or a GitHub without them, is left.
func (g *github) RemoveBlocker(id, blocker int) error {
	have, err := g.blockedBy(id)
	if errors.Is(err, errNotFound) {
		return nil
	}
	if err != nil || !slices.Contains(have, blocker) {
		return err
	}
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/issues/%d", blocker), "--jq", ".id")
	if err != nil {
		return err
	}
	_, err = g.api("-X", "DELETE", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocked_by/%s", id, strings.TrimSpace(string(out))))
	return err
}

func (g *github) Comments(t Target) ([]string, error) {
	notes, err := g.Notes(t)
	return Bodies(notes), err
}

// Notes reads each comment's author and their author_association, as an
// issue's; an app's comment (a user of type Bot) is a bot's, and names
// the App (performed_via_github_app).
//
// Read incrementally (#2443), an open issue's comments kept are used
// while it did not move; an open pull request's the same, by the pull
// requests' listing (pullsMovedAt).
func (g *github) Notes(t Target) ([]Note, error) {
	out, kept := []byte(nil), false
	keeps := t.Kind == "issue" || t.Kind == "merge-request"
	if keeps {
		out, kept = g.keptRead(keptKind("notes", t), t.ID)
	}
	if !kept {
		var err error
		endpoint := fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments?per_page=100", t.ID)
		jq := ".[] | {body: (.body // \"\"), author: .user.login, association: .author_association, bot: (.user.type == \"Bot\"), created: .created_at, id: (.id | tostring), app: (.performed_via_github_app.id // \"\" | tostring)}"
		if incremental && keeps {
			// Read again when it moved or its kept read aged: with its
			// last ETag, a 304 Not Modified costing no quota (#2443).
			out, err = g.pages(endpoint, jq)
		} else {
			out, err = g.api("--paginate", endpoint, "--jq", jq)
		}
		if err != nil {
			return nil, err
		}
		if keeps {
			g.keepRead(keptKind("notes", t), t.ID, out)
		}
	}
	found, err := lines[struct {
		Note
		Association string `json:"association"`
	}](out)
	notes := make([]Note, 0, len(found))
	for _, f := range found {
		f.Note.Insider = insider(f.Association)
		notes = append(notes, f.Note)
	}
	return notes, err
}

// editorsQuery lists an issue's or a pull request's comments, a hundred a
// page: who wrote each and who last edited it, which GitHub's REST API
// does not say.
const editorsQuery = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) { repository(owner: $owner, name: $name) { %s(number: $number) { comments(first: 100, after: $endCursor) { pageInfo { hasNextPage endCursor } nodes { databaseId author { login } editor { login } } } } } }`

// editors are who last edited t's comments, by the comment's id, those
// their author edited last, or none did, left out (ReadKept). GitHub lets
// one who may write edit another's comment.
//
// Read incrementally, an open issue's or pull request's kept are used
// while it did not move, as its comments are (Notes).
func (g *github) editors(t Target) (map[string]string, error) {
	kind := "issue"
	if t.Kind == "merge-request" {
		kind = "pullRequest"
	}
	out, kept := g.keptRead(keptKind("editors", t), t.ID)
	if !kept {
		var err error
		if out, err = g.editorsRead(t, kind); err != nil {
			return nil, err
		}
		g.keepRead(keptKind("editors", t), t.ID, out)
	}
	found, err := lines[struct {
		ID     string `json:"id"`
		Editor string `json:"editor"`
	}](out)
	if err != nil {
		return nil, err
	}
	by := map[string]string{}
	for _, e := range found {
		by[e.ID] = e.Editor
	}
	return by, nil
}

// editorsRead reads who last edited t's comments from the forge, kind
// its GraphQL name.
func (g *github) editorsRead(t Target, kind string) ([]byte, error) {
	return g.api("graphql", "--paginate", "-f", "query="+fmt.Sprintf(editorsQuery, kind), "-F", "owner={owner}", "-F", "name={repo}", "-F", fmt.Sprintf("number=%d", t.ID),
		"--jq", fmt.Sprintf(`.data.repository.%s.comments.nodes[] | select(.editor != null and .editor.login != (.author.login // "")) | {id: (.databaseId | tostring), editor: .editor.login}`, kind))
}

// Close closes with GitHub's own reason; a duplicate's original is named by
// the engine's comment, "Duplicate of #n", which GitHub links.
func (g *github) Close(id, dup int) error {
	reason := "completed"
	switch {
	case dup > 0:
		reason = "duplicate"
	case dup == NotPlanned:
		reason = "not_planned"
	}
	_, err := g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/issues/%d", id), "-f", "state=closed", "-f", "state_reason="+reason)
	return err
}

func (g *github) hasComment(id int, marker string) (bool, error) {
	out, err := g.api("--paginate", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", id), "--jq", ".[].body")
	if err != nil {
		return false, err
	}
	return strings.Contains(string(out), marker), nil
}

func (g *github) Comment(t Target, body, marker string) error {
	if found, err := g.hasComment(t.ID, marker); err != nil || found {
		return err
	}
	_, err := g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", t.ID), "-f", "body="+body+"\n\n"+marker)
	return err
}

func (g *github) Sticky(t Target, body, marker string, create bool) error {
	return g.sticky(t, body, marker, create, nil)
}

// stickyOwn edits the last comment carrying marker that workline's own
// account wrote (KeepOwn); never another's, which GitHub lets one who
// may write edit too, and which stays theirs.
func (g *github) stickyOwn(t Target, body, marker string, create bool) error {
	own, err := g.own()
	if err != nil {
		return err
	}
	return g.sticky(t, body, marker, create, &own)
}

// sticky edits the last comment carrying marker, the last own wrote when
// own is given: with only others' carrying it, its own is posted after
// them, as on GitLab.
func (g *github) sticky(t Target, body, marker string, create bool, own *Own) error {
	out, err := g.api("--paginate", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", t.ID),
		"--jq", fmt.Sprintf(".[] | select(.body | contains(%q)) | {id, body, author: .user.login, app: (.performed_via_github_app.id // \"\" | tostring)}", marker))
	if err != nil {
		return err
	}
	found, err := lines[struct {
		ID     int64  `json:"id"`
		Body   string `json:"body"`
		Author string `json:"author"`
		App    string `json:"app"`
	}](out)
	if err != nil {
		return err
	}
	for i := len(found) - 1; i >= 0; i-- {
		if own != nil && !own.Wrote(Note{Author: found[i].Author, App: found[i].App}) {
			create = true
			continue
		}
		last := found[i] // the one read, as GitLab's (backlog's readBlock)
		if last.Body == body+"\n\n"+marker {
			return nil // as it is already: not edited again
		}
		_, err = g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/issues/comments/%d", last.ID), "-f", "body="+body+"\n\n"+marker)
		return err
	}
	if !create {
		return nil
	}
	_, err = g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", t.ID), "-f", "body="+body+"\n\n"+marker)
	return err
}

// Renew posts the comment anew, under the token's account, then deletes
// the ones carrying marker before it: GitHub mails an issue's subscribers
// for a new comment, never for an edit (Renewer).
func (g *github) Renew(t Target, body, marker string) error {
	out, err := g.api("--paginate", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", t.ID),
		"--jq", fmt.Sprintf(".[] | select(.body | contains(%q)) | .id", marker))
	if err != nil {
		return err
	}
	if _, err := g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", t.ID), "-f", "body="+body+"\n\n"+marker); err != nil {
		return err
	}
	for _, id := range strings.Fields(string(out)) {
		if _, err := g.api("-X", "DELETE", "repos/{owner}/{repo}/issues/comments/"+id); err != nil && !errors.Is(err, errNotFound) {
			return err
		}
	}
	return nil
}

func (g *github) Label(t Target, add, remove []string) error {
	if len(add) > 0 {
		args := []string{"-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/labels", t.ID)}
		// labels[]= builds a JSON array from gh 2.21.0: the floor docs/install.md says.
		for _, l := range add {
			args = append(args, "-f", "labels[]="+l)
		}
		if _, err := g.api(args...); err != nil {
			return err
		}
	}
	for _, l := range remove {
		if _, err := g.api("-X", "DELETE", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/labels/%s", t.ID, l)); err != nil && !errors.Is(err, errNotFound) {
			return err
		}
	}
	return nil
}

func (g *github) OpenIssue(title, body, marker string) (int, error) {
	out, err := g.api("--paginate", "repos/{owner}/{repo}/issues?state=open&per_page=100", "--jq", ".[] | select(.pull_request == null) | [.number, .title] | @tsv")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		num, t, ok := strings.Cut(line, "\t")
		if ok && t == title {
			var id int
			fmt.Sscan(num, &id)
			return id, g.Comment(Target{Kind: "issue", ID: id}, body, marker)
		}
	}
	out, err = g.api("-X", "POST", "repos/{owner}/{repo}/issues", "-f", "title="+title, "-f", "body="+body+"\n\n"+marker, "--jq", ".number")
	if err != nil {
		return 0, err
	}
	var id int
	fmt.Sscan(strings.TrimSpace(string(out)), &id)
	return id, nil
}

// openPulls lists the open pull requests as number and head branch.
func (g *github) openPulls() (map[string]int, error) {
	list, err := g.openPullList()
	if err != nil {
		return nil, err
	}
	pulls := map[string]int{}
	for _, p := range list {
		pulls[p.branch] = p.id
	}
	return pulls, nil
}

// branchPull is an open pull request: its number, its head branch, and
// whether that branch is in this repository (here), not in a fork.
type branchPull struct {
	id     int
	branch string
	here   bool
}

// openPullList lists the open pull requests, a line each: number, head
// branch, and "false" for a fork's head (its repository gone included).
func (g *github) openPullList() ([]branchPull, error) {
	out, err := g.api("--paginate", "repos/{owner}/{repo}/pulls?state=open&per_page=100", "--jq",
		".[] | [.number, .head.ref, ((.head.repo.full_name // \"\") == .base.repo.full_name)] | @tsv")
	if err != nil {
		return nil, err
	}
	var pulls []branchPull
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if num, rest, ok := strings.Cut(line, "\t"); ok {
			branch, where, _ := strings.Cut(rest, "\t")
			var id int
			fmt.Sscan(num, &id)
			pulls = append(pulls, branchPull{id, branch, where != "false"})
		}
	}
	return pulls, nil
}

func (g *github) OpenMergeRequest(branch, base, title, body string, draft bool) (int, error) {
	pulls, err := g.openPulls()
	if err != nil {
		return 0, err
	}
	if id, ok := pulls[branch]; ok {
		_, err := g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", id), "-f", "title="+title, "-f", "body="+body)
		return id, err
	}
	out, err := g.api("-X", "POST", "repos/{owner}/{repo}/pulls", "-f", "title="+title, "-f", "head="+branch, "-f", "base="+base, "-f", "body="+body, "-F", fmt.Sprintf("draft=%t", draft), "--jq", ".number")
	if err != nil {
		return 0, err
	}
	var id int
	fmt.Sscan(strings.TrimSpace(string(out)), &id)
	return id, nil
}

func (g *github) OpenMergeRequests(prefix string) ([]string, error) {
	pulls, err := g.openPulls()
	if err != nil {
		return nil, err
	}
	var out []string
	for branch := range pulls {
		if strings.HasPrefix(branch, prefix) {
			out = append(out, branch)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (g *github) CloseMergeRequest(branch, body, marker string) error {
	pulls, err := g.openPullList()
	if err != nil {
		return err
	}
	// The pull request closed, and whether its branch is this repository's,
	// which another open pull request of this repository may still use: a
	// fork's same-named branch is another branch.
	id, here, others := 0, false, false
	for _, p := range pulls {
		if p.branch != branch {
			continue
		}
		if id == 0 {
			id, here = p.id, p.here
		} else if p.here {
			others = true
		}
	}
	if id == 0 {
		return nil
	}
	if err := g.Comment(Target{Kind: "merge-request", ID: id}, body, marker); err != nil {
		return err
	}
	if _, err = g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", id), "-f", "state=closed"); err != nil {
		return err
	}
	if here && !others && OwnBranch(branch) {
		// GitHub deletes a branch on merge only, never on a close; a
		// fork's pull request leaves this repository's branches alone.
		// Best effort: the pull request is closed already, a branch left is harmless.
		_, _ = g.api("-X", "DELETE", "repos/{owner}/{repo}/git/refs/heads/"+branch)
	}
	return nil
}

// OwnBranch tells a branch the line made: the only one it deletes.
func OwnBranch(branch string) bool { return strings.HasPrefix(branch, "workline/") }

func (g *github) MergeRequest(id int) (MergeRequest, error) {
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", id))
	if err != nil {
		return MergeRequest{}, err
	}
	var pr struct {
		Title string `json:"title"`
		Body  string `json:"body"`
		Draft bool   `json:"draft"`
		Head  struct {
			Ref  string `json:"ref"`
			Repo struct {
				Name string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
		Base struct {
			Ref  string `json:"ref"`
			Repo struct {
				Name string `json:"full_name"`
			} `json:"repo"`
		} `json:"base"`
	}
	if err := decode(out, &pr); err != nil {
		return MergeRequest{}, fmt.Errorf("pull request %d: %w", id, err)
	}
	return MergeRequest{ID: id, Branch: pr.Head.Ref, Base: pr.Base.Ref, Here: pr.Head.Repo.Name == pr.Base.Repo.Name, Title: pr.Title, Body: pr.Body, Draft: pr.Draft}, nil
}

// MarkReady marks a draft pull request ready for review, GitHub's
// GraphQL mutation (REST has none); one ready already is left.
func (g *github) MarkReady(id int) error {
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", id))
	if err != nil {
		return err
	}
	var pr struct {
		Node  string `json:"node_id"`
		Draft bool   `json:"draft"`
	}
	if err := decode(out, &pr); err != nil {
		return fmt.Errorf("pull request %d: %w", id, err)
	}
	if !pr.Draft {
		return nil
	}
	_, err = g.api("graphql", "-f", "query=mutation($id: ID!) { markPullRequestReadyForReview(input: {pullRequestId: $id}) { pullRequest { isDraft } } }", "-f", "id="+pr.Node)
	return err
}

// Squash reads whether the repository allows squash merging, and which
// subject GitHub gives the squash: the title, or a lone commit's subject.
// GitHub adds " (#N)" after it. Squash is the only way when merge commits
// and rebase merging are both off, and the squash's body does not take the
// branch's commit messages.
func (g *github) Squash(id int) (Squash, error) {
	out, err := g.api("graphql", "-f", "query=query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { squashMergeAllowed squashMergeCommitTitle mergeCommitAllowed rebaseMergeAllowed squashMergeCommitMessage } }",
		"-F", "owner={owner}", "-F", "name={repo}")
	if err != nil {
		return Squash{}, err
	}
	var v struct {
		Data struct {
			Repository struct {
				Allowed bool   `json:"squashMergeAllowed"`
				Title   string `json:"squashMergeCommitTitle"`
				Merge   bool   `json:"mergeCommitAllowed"`
				Rebase  bool   `json:"rebaseMergeAllowed"`
				Body    string `json:"squashMergeCommitMessage"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := decode(out, &v); err != nil {
		return Squash{}, err
	}
	r := v.Data.Repository
	return Squash{On: r.Allowed, Only: r.Allowed && !r.Merge && !r.Rebase && (r.Body == "PR_BODY" || r.Body == "BLANK"), LoneCommit: r.Title == "COMMIT_OR_PR_TITLE", Suffix: fmt.Sprintf(" (#%d)", id)}, nil
}

// ListMergeRequests reads each open pull request: one from a fork, or
// whose fork is gone, is not here; an app's (a user of type Bot) is a
// bot's. GitHub keeps every head under refs/pull/<n>/head. Read
// incrementally, when each last changed is kept (pullsMovedAt).
func (g *github) ListMergeRequests() ([]MergeRequest, error) {
	out, err := g.pages("repos/{owner}/{repo}/pulls?state=open&per_page=100",
		`.[] | {id: .number, updated: (.updated_at // ""), branch: .head.ref, base: .base.ref, here: ((.head.repo.full_name // "") == .base.repo.full_name), author: .user.login, bot: (.user.type == "Bot"), title: .title, body: (.body // ""), labels: [.labels[].name], draft: (.draft // false), auto: (.auto_merge != null), head: (.head.sha // "")}`)
	if err != nil {
		return nil, err
	}
	found, err := lines[struct {
		ID     int      `json:"id"`
		Branch string   `json:"branch"`
		Base   string   `json:"base"`
		Here   bool     `json:"here"`
		Author string   `json:"author"`
		Bot    bool     `json:"bot"`
		Title  string   `json:"title"`
		Body   string   `json:"body"`
		Labels []string `json:"labels"`
		Draft  bool     `json:"draft"`
		Auto   bool     `json:"auto"`
		Moved  string   `json:"updated"`
		SHA    string   `json:"head"`
	}](out)
	if err != nil {
		return nil, err
	}
	moved, heads := map[int]string{}, map[string]string{}
	for _, p := range found {
		moved[p.ID] = p.Moved
		if p.Here {
			heads[p.Branch] = p.SHA
		}
	}
	pullsMovedAt(g.repo, moved)
	pullHeadsAt(g.repo, heads)
	var all []MergeRequest
	for _, p := range found {
		all = append(all, MergeRequest{ID: p.ID, Branch: p.Branch, Base: p.Base, Here: p.Here, Title: p.Title, Body: p.Body,
			Author: p.Author, Bot: p.Bot, Head: fmt.Sprintf("refs/pull/%d/head", p.ID), Labels: p.Labels, Draft: p.Draft, AutoMerge: p.Auto})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, nil
}

// MergedSince reads the closed pull requests, the last updated first, page
// by page until one was last updated before since: one merged since was
// updated since. Each merged one is kept with merge_commit_sha, the commit
// it became on its base, and its head under refs/pull/<n>/head, which
// GitHub keeps after a squash.
func (g *github) MergedSince(since time.Time) ([]MergeRequest, error) {
	type pull struct {
		ID      int      `json:"id"`
		Merged  string   `json:"merged"`
		As      string   `json:"as"`
		Updated string   `json:"updated"`
		Branch  string   `json:"branch"`
		Base    string   `json:"base"`
		Here    bool     `json:"here"`
		Title   string   `json:"title"`
		Author  string   `json:"author"`
		Bot     bool     `json:"bot"`
		HeadSHA string   `json:"head"`
		Labels  []string `json:"labels"`
	}
	var all []MergeRequest
	for page := 1; ; page++ {
		out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/pulls?state=closed&sort=updated&direction=desc&per_page=100&page=%d", page), "--jq",
			`.[] | {id: .number, merged: (.merged_at // ""), as: (.merge_commit_sha // ""), updated: .updated_at, branch: .head.ref, base: .base.ref, here: ((.head.repo.full_name // "") == .base.repo.full_name), title: .title, author: .user.login, bot: (.user.type == "Bot"), head: (.head.sha // ""), labels: [.labels[].name]}`)
		if err != nil {
			return nil, err
		}
		found, err := lines[pull](out)
		if err != nil {
			return nil, err
		}
		for _, p := range found {
			if at, err := time.Parse(time.RFC3339, p.Merged); err == nil && !at.Before(since) {
				all = append(all, MergeRequest{ID: p.ID, Branch: p.Branch, Base: p.Base, Here: p.Here, Title: p.Title, Author: p.Author, Bot: p.Bot,
					Head: fmt.Sprintf("refs/pull/%d/head", p.ID), MergedAs: p.As, MergedAt: p.Merged, HeadSHA: p.HeadSHA, Labels: p.Labels})
			}
		}
		if len(found) < 100 {
			break
		}
		if at, err := time.Parse(time.RFC3339, found[len(found)-1].Updated); err == nil && at.Before(since) {
			break
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, nil
}

func (g *github) KeepIssue(title, body string, create bool) (int, error) {
	out, err := g.api("--paginate", "repos/{owner}/{repo}/issues?state=open&per_page=100", "--jq", ".[] | select(.pull_request == null) | [.number, .title] | @tsv")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if num, t, ok := strings.Cut(line, "\t"); ok && t == title {
			var id int
			fmt.Sscan(num, &id)
			_, err := g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/issues/%d", id), "-f", "body="+body)
			return id, err
		}
	}
	if !create {
		return 0, nil
	}
	out, err = g.api("-X", "POST", "repos/{owner}/{repo}/issues", "-f", "title="+title, "-f", "body="+body, "--jq", ".number")
	if err != nil {
		return 0, err
	}
	var id int
	fmt.Sscan(strings.TrimSpace(string(out)), &id)
	return id, nil
}

// milestoneNumbers maps the open milestones' titles to their numbers.
func (g *github) milestoneNumbers() (map[string]int, error) {
	all, err := g.milestones()
	m := map[string]int{}
	for _, x := range all {
		m[x.Title] = x.Number
	}
	return m, err
}

type githubMilestone struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Due    string `json:"due"`
}

// milestones lists the open milestones, each due on a day or not.
func (g *github) milestones() ([]githubMilestone, error) {
	out, err := g.api("--paginate", "repos/{owner}/{repo}/milestones?state=open&per_page=100", "--jq", `.[] | {number, title, due: ((.due_on // "") | .[0:10])}`)
	if err != nil {
		return nil, err
	}
	return lines[githubMilestone](out)
}

func (g *github) Milestones() ([]Milestone, error) {
	all, err := g.milestones()
	var out []Milestone
	for _, x := range all {
		out = append(out, Milestone{Title: x.Title, Due: x.Due})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, err
}

func (g *github) SetMilestone(id int, title string) error {
	m, err := g.milestoneNumbers()
	if err != nil {
		return err
	}
	n, ok := m[title]
	if !ok {
		out, err := g.api("-X", "POST", "repos/{owner}/{repo}/milestones", "-f", "title="+title, "--jq", ".number")
		if err != nil {
			return err
		}
		fmt.Sscan(strings.TrimSpace(string(out)), &n)
	}
	_, err = g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/issues/%d", id), "-F", fmt.Sprintf("milestone=%d", n))
	return err
}

// MilestoneIssues lists the issues of the open milestone with this
// title, open and closed; none when there is no such milestone open.
func (g *github) MilestoneIssues(title string) ([]Issue, error) {
	m, err := g.milestoneNumbers()
	if err != nil {
		return nil, err
	}
	n, ok := m[title]
	if !ok {
		return nil, nil
	}
	return g.issues("all", fmt.Sprintf("&milestone=%d", n))
}

// CloseMilestone closes the open milestone with this title; none open,
// it changes nothing.
func (g *github) CloseMilestone(title string) error {
	m, err := g.milestoneNumbers()
	if err != nil {
		return err
	}
	n, ok := m[title]
	if !ok {
		return nil
	}
	_, err = g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/milestones/%d", n), "-f", "state=closed")
	return err
}

// LabelEvents reads the issue's events, labeled and unlabeled, each with
// its actor: an app's (a user of type Bot) is a bot's; a person's write
// access read once each, as a commenter's (ADR-0038).
//
// Read incrementally (#2443), an open issue's label events kept, their
// actors' access read, are used while it did not move: a label put on or
// taken off moves it.
func (g *github) LabelEvents(id int) ([]LabelEvent, error) {
	if out, ok := g.keptRead("label-events", id); ok {
		var events []LabelEvent
		if json.Unmarshal(out, &events) == nil {
			return events, nil
		}
	}
	events, err := g.labelEvents(id)
	if err != nil {
		return nil, err
	}
	if out, err := json.Marshal(events); err == nil && !slices.ContainsFunc(events, func(e LabelEvent) bool { return e.Author == "" && !e.Bot }) {
		g.keepRead("label-events", id, out) // one whose author is unknown, its access unread, is read again
	}
	return events, nil
}

// labelEvents reads the issue's label events from the forge.
func (g *github) labelEvents(id int) ([]LabelEvent, error) {
	out, err := g.api("--paginate", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/events?per_page=100", id),
		"--jq", `.[] | select(.event == "labeled" or .event == "unlabeled") | {label: .label.name, added: (.event == "labeled"), author: (.actor.login // ""), bot: (.actor.type == "Bot"), created: .created_at}`)
	if err != nil {
		return nil, err
	}
	events, err := lines[LabelEvent](out)
	if err != nil {
		return nil, err
	}
	for i := range events {
		if e := &events[i]; e.Author != "" && !e.Bot {
			if e.Insider, err = g.writer(e.Author); err != nil {
				e.Author = "" // who it was is not known: never taken for a person's
			}
			e.Writer = e.Insider
		}
	}
	return events, nil
}

// React puts a reaction on an issue's comment; GitHub answers 200 for one
// there already.
func (g *github) React(id int, note, emoji string) error {
	if note == "" {
		return nil
	}
	_, err := g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/comments/%s/reactions", note), "-f", "content="+emoji)
	return err
}

// Reactions reads a comment's reactions, each person's rights asked once.
func (g *github) Reactions(issue int, note string) ([]Reaction, error) {
	out, err := g.api("--paginate", fmt.Sprintf("repos/{owner}/{repo}/issues/comments/%s/reactions?per_page=100", note),
		"--jq", `.[] | {emoji: .content, author: (.user.login // ""), bot: (.user.type == "Bot")}`)
	if err != nil {
		return nil, err
	}
	found, err := lines[Reaction](out)
	if err != nil {
		return nil, err
	}
	for i := range found {
		if r := &found[i]; r.Author != "" && !r.Bot {
			if r.Writer, err = g.writer(r.Author); err != nil {
				return nil, err
			}
		}
	}
	return found, nil
}

// labelFilter is the repository's issue list filtered on the label.
func (g *github) labelFilter(label string) string {
	out, err := g.api("repos/{owner}/{repo}", "--jq", ".html_url")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out)) + "/issues?q=" + url.QueryEscape(fmt.Sprintf("is:open label:%q", label))
}

// issuePages is the address of the repository's issues.
func (g *github) issuePages() string {
	out, err := g.api("repos/{owner}/{repo}", "--jq", ".html_url")
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return ""
	}
	return strings.TrimSpace(string(out)) + "/issues/"
}

// commentAnchor is a comment's place on its issue's page.
func (g *github) commentAnchor(id string) string { return "#issuecomment-" + id }

// filePages is the address of the repository's files, on its default
// branch (HEAD).
func (g *github) filePages() string {
	if p := g.issuePages(); p != "" {
		return strings.TrimSuffix(p, "issues/") + "blob/HEAD/"
	}
	return ""
}

// writer says whether login may write to the repository: a person of the
// project, as an author association of owner, member or collaborator.
func (g *github) writer(login string) (bool, error) {
	if g.writers == nil {
		g.writers = map[string]bool{}
	}
	if w, ok := g.writers[login]; ok {
		return w, nil
	}
	if err := g.unread[login]; err != nil {
		return false, err
	}
	out, err := g.api("repos/{owner}/{repo}/collaborators/"+url.PathEscape(login)+"/permission", "--jq", ".permission")
	if errors.Is(err, errNotFound) {
		out, err = nil, nil
	}
	if err != nil {
		if g.unread == nil {
			g.unread = map[string]error{}
		}
		g.unread[login] = err
		return false, err
	}
	p := strings.TrimSpace(string(out))
	g.writers[login] = p == "admin" || p == "maintain" || p == "write"
	return g.writers[login], nil
}

// DescribeMergeRequest rewrites a pull request's description.
func (g *github) DescribeMergeRequest(id int, body string) error {
	_, err := g.api("-X", "PATCH", fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", id), "-f", "body="+body)
	return err
}

// RetitleMergeRequest renames a pull request: its issue's title, on GitHub.
func (g *github) RetitleMergeRequest(id int, title string) error {
	return g.SetTitle(id, title)
}

// assign adds login to the issue's assignees (Assign).
func (g *github) assign(id int, login string) error {
	_, err := g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/assignees", id), "-f", "assignees[]="+login)
	return err
}
