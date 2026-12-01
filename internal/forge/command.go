package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// command is a forge plugged by a command, the way a `cmd:` agent is: for a
// forge workline does not speak natively (Gitea, Forgejo, Bitbucket…). Each
// operation is one run of the command through sh -c, in the repository: one
// JSON request on its input, one JSON answer on its output
// (docs/spec/forge-command.md). An exit other than 0 is a forge unreachable;
// an answer {"error": "…"} a refusal. The command keeps each write
// idempotent, as the interface says.
type command struct {
	repo, script string
}

// commandTimeout bounds one operation: a forge that does not answer in time
// is unreachable, never waited for forever.
const commandTimeout = 2 * time.Minute

// waitDelay bounds the wait for a command's output after its timeout: a
// child that still holds it does not hold the run.
const waitDelay = time.Second

// call runs one operation with its arguments and decodes the answer into v.
func (c *command) call(op string, args map[string]any, v any) error {
	req := map[string]any{"operation": op}
	for k, x := range args {
		req[k] = x
	}
	var in bytes.Buffer
	enc := json.NewEncoder(&in)
	enc.SetEscapeHTML(false) // a marker stays <!-- … -->, as written
	if err := enc.Encode(req); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", c.script)
	cmd.Dir = c.repo
	cmd.Env = append(os.Environ(), "WORKLINE_FORGE_OPERATION="+op)
	cmd.Stdin = &in
	inGroup(cmd)
	cmd.WaitDelay = waitDelay
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := finished(ctx, cmd.Run()); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w: the forge command did not answer %s within %s", ErrUnreachable, op, commandTimeout)
		}
		return fmt.Errorf("%w: the forge command failed on %s: %s", ErrUnreachable, op, lastLine(errOut.String()+out.String()))
	}
	answer := bytes.TrimSpace(out.Bytes())
	if len(answer) == 0 {
		answer = []byte("{}")
	}
	var refused struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(answer, &refused); err != nil {
		return fmt.Errorf("%w: the forge command answered %s with no JSON object: %v", ErrUnreachable, op, err)
	}
	if refused.Error != "" {
		return fmt.Errorf("the forge refused %s: %s", op, refused.Error)
	}
	if v == nil {
		return nil
	}
	return decode(answer, v)
}

// Probe states of a forge command, as CheckCommand reports them.
const (
	ProbeReachable = "reachable" // it answered the `ping` operation, or another, with JSON
	ProbeMissing   = "missing"   // not found, or not executable
	ProbeFailing   = "failing"   // it ran and exited other than 0, or timed out, or answered no JSON
	ProbeRefused   = "refused"   // it answered {"error": …} to `ping`
)

// probeTimeout bounds the doctor's look at a forge command.
// A variable so a test can shorten it.
var probeTimeout = 20 * time.Second

// CheckCommand looks at a forge command (the text after `cmd:`) without
// writing anything: it runs the `ping` operation, in repo, as every
// operation is run. A command that does not know `ping` and answers an error
// for it still runs and answers, so it is reachable as far as can be told;
// a sample command answers `ping` after reading its URL and token. The
// detail is the words to show: the command's last line on a failure.
func CheckCommand(repo, script string) (state, detail string) {
	script = strings.TrimSpace(script)
	if script == "" {
		return ProbeMissing, "the command is empty"
	}
	first := strings.Fields(script)[0]
	looked := !strings.ContainsAny(first, "=$`'\"(;&|<>")
	if looked { // a plain word: look it up
		if strings.Contains(first, "/") {
			p := first
			if !filepath.IsAbs(p) {
				p = filepath.Join(repo, p)
			}
			if fi, err := os.Stat(p); err != nil {
				return ProbeMissing, first + " does not exist"
			} else if fi.IsDir() || fi.Mode().Perm()&0o111 == 0 {
				return ProbeMissing, first + " is not executable"
			}
		} else if _, err := exec.LookPath(first); err != nil {
			return ProbeMissing, first + " is not on the PATH"
		}
	}
	var in bytes.Buffer
	in.WriteString(`{"operation":"ping"}` + "\n")
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "WORKLINE_FORGE_OPERATION=ping")
	cmd.Stdin = &in
	inGroup(cmd)
	cmd.WaitDelay = waitDelay
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := finished(ctx, cmd.Run()); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ProbeFailing, fmt.Sprintf("it did not answer within %s", probeTimeout)
		}
		said := lastLine(errOut.String() + out.String())
		var ee *exec.ExitError
		// Exit 126/127 says "missing" only where the first word could not be
		// looked up above (a shell expression); a command found, then exiting
		// so for its own reasons, is failing.
		if errors.As(err, &ee) && !looked && (ee.ExitCode() == 127 || ee.ExitCode() == 126) {
			if said == "" {
				said = "it could not be run"
			}
			return ProbeMissing, said
		}
		if said == "" {
			said = err.Error()
		}
		return ProbeFailing, said
	}
	answer := bytes.TrimSpace(out.Bytes())
	if len(answer) == 0 {
		return ProbeReachable, ""
	}
	var a struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(answer, &a); err != nil {
		return ProbeFailing, "it answered no JSON object"
	}
	if a.Error != "" && !strings.Contains(a.Error, "unknown operation") {
		return ProbeRefused, a.Error
	}
	return ProbeReachable, ""
}

// finished takes a command that exited 0 but left a child on its output,
// so that waitDelay expired, for a success: its answer is written, and the
// child is not its failure.
func finished(ctx context.Context, err error) error {
	if errors.Is(err, exec.ErrWaitDelay) && ctx.Err() == nil {
		return nil
	}
	return err
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

type idAnswer struct {
	ID int `json:"id"`
}

func (c *command) Issue(id int) (*Issue, error) {
	var is Issue
	if err := c.call("issue", map[string]any{"id": id}, &is); err != nil {
		return nil, err
	}
	if is.Labels == nil {
		is.Labels = []string{}
	}
	return &is, nil
}

func (c *command) Issues() ([]Issue, error) {
	var a struct {
		Issues []Issue `json:"issues"`
	}
	if err := c.call("issues", nil, &a); err != nil {
		return nil, err
	}
	var out []Issue // only the open ones, by number, whatever the command sent
	for _, is := range a.Issues {
		if !is.Closed {
			if is.Labels == nil {
				is.Labels = []string{}
			}
			out = append(out, is)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// AllIssues asks its own operation, all-issues: a command that does not
// know it refuses it, and the opening fails loud, rather than a closed
// subject being taken for one never seen.
func (c *command) AllIssues() ([]Issue, error) {
	var a struct {
		Issues []Issue `json:"issues"`
	}
	if err := c.call("all-issues", nil, &a); err != nil {
		return nil, err
	}
	for i := range a.Issues {
		if a.Issues[i].Labels == nil {
			a.Issues[i].Labels = []string{}
		}
	}
	sort.Slice(a.Issues, func(i, j int) bool { return a.Issues[i].ID < a.Issues[j].ID })
	return a.Issues, nil
}

func (c *command) Comments(t Target) ([]string, error) {
	notes, err := c.Notes(t)
	return Bodies(notes), err
}

// Notes reads the answer to comments: each comment its body alone, or
// {body, author, insider, bot, created} (docs/spec/forge-command.md).
func (c *command) Notes(t Target) ([]Note, error) {
	var a struct {
		Comments []json.RawMessage `json:"comments"`
	}
	if err := c.call("comments", map[string]any{"target": t}, &a); err != nil {
		return nil, err
	}
	notes := make([]Note, 0, len(a.Comments))
	for _, raw := range a.Comments {
		var n Note
		if err := json.Unmarshal(raw, &n.Body); err != nil {
			if err := json.Unmarshal(raw, &n); err != nil {
				return nil, fmt.Errorf("%w: comments: a comment is a text or {body, author, insider, bot, created}: %v", ErrUnreachable, err)
			}
		}
		notes = append(notes, n)
	}
	return notes, nil
}

func (c *command) Close(id, dup int) error {
	args := map[string]any{"id": id}
	if dup > 0 {
		args["duplicate-of"] = dup
	}
	return c.call("close", args, nil)
}

func (c *command) Comment(t Target, body, marker string) error {
	return c.call("comment", map[string]any{"target": t, "body": body, "marker": marker}, nil)
}

func (c *command) Sticky(t Target, body, marker string, create bool) error {
	return c.call("sticky", map[string]any{"target": t, "body": body, "marker": marker, "create": create}, nil)
}

// stickyOwn asks sticky with `own`: only a comment the token's user wrote
// is edited (KeepOwn); a command that does not read it edits the one
// holding the marker, as before.
func (c *command) stickyOwn(t Target, body, marker string, create bool) error {
	return c.call("sticky", map[string]any{"target": t, "body": body, "marker": marker, "create": create, "own": true}, nil)
}

func (c *command) Label(t Target, add, remove []string) error {
	if add == nil {
		add = []string{}
	}
	if remove == nil {
		remove = []string{}
	}
	return c.call("label", map[string]any{"target": t, "add": add, "remove": remove}, nil)
}

func (c *command) OpenIssue(title, body, marker string) (int, error) {
	var a idAnswer
	err := c.call("open-issue", map[string]any{"title": title, "body": body, "marker": marker}, &a)
	return a.ID, err
}

func (c *command) KeepIssue(title, body string, create bool) (int, error) {
	var a idAnswer
	err := c.call("keep-issue", map[string]any{"title": title, "body": body, "create": create}, &a)
	return a.ID, err
}

func (c *command) OpenMergeRequest(branch, base, title, body string, draft bool) (int, error) {
	var a idAnswer
	err := c.call("open-merge-request", map[string]any{"branch": branch, "base": base, "title": title, "body": body, "draft": draft}, &a)
	return a.ID, err
}

func (c *command) OpenMergeRequests(prefix string) ([]string, error) {
	var a struct {
		Branches []string `json:"branches"`
	}
	if err := c.call("open-merge-requests", map[string]any{"prefix": prefix}, &a); err != nil {
		return nil, err
	}
	var out []string // only the prefix's, sorted, whatever the command sent
	for _, b := range a.Branches {
		if strings.HasPrefix(b, prefix) {
			out = append(out, b)
		}
	}
	sort.Strings(out)
	return out, nil
}

// CloseMergeRequest closes the merge request open from branch; then, for a
// branch the line made (OwnBranch), one it did close, with no other open
// merge request left on it, asks delete-branch. The delete is best effort:
// the merge request is closed already, and a branch left is harmless.
func (c *command) CloseMergeRequest(branch, body, marker string) error {
	open, known := false, false
	if OwnBranch(branch) {
		open, known = c.openOn(branch)
	}
	if err := c.call("close-merge-request", map[string]any{"branch": branch, "body": body, "marker": marker}, nil); err != nil {
		return err
	}
	if !open || !known {
		return nil // none closed, or the forge did not say: the branch stays
	}
	if open, known = c.openOn(branch); known && !open {
		_ = c.call("delete-branch", map[string]any{"branch": branch}, nil)
	}
	return nil
}

// openOn tells whether a merge request is open from branch, and whether
// the forge could say.
func (c *command) openOn(branch string) (open, known bool) {
	list, err := c.OpenMergeRequests(branch)
	return slices.Contains(list, branch), err == nil
}

func (c *command) MergeRequest(id int) (MergeRequest, error) {
	var a struct {
		Branch string `json:"branch"`
		Base   string `json:"base"`
		Here   bool   `json:"here"`
		Title  string `json:"title"`
		Body   string `json:"body"`
		Draft  bool   `json:"draft"`
	}
	err := c.call("merge-request-branch", map[string]any{"id": id}, &a)
	return MergeRequest{ID: id, Branch: a.Branch, Base: a.Base, Here: a.Here, Title: a.Title, Body: a.Body, Draft: a.Draft}, err
}

// ListMergeRequests asks its own operation, merge-requests: a command
// that does not know it refuses it, and the run says so, rather than a
// person's merge request be taken for one there is none of.
func (c *command) ListMergeRequests() ([]MergeRequest, error) {
	var a struct {
		MergeRequests []struct {
			ID     int    `json:"id"`
			Branch string `json:"branch"`
			Base   string `json:"base"`
			Here   bool   `json:"here"`
			Title  string `json:"title"`
			Author string `json:"author"`
			Bot    bool   `json:"bot"`
			Head   string `json:"head"`
			// What the merge policy reads first (ADR-0042).
			Labels    []string `json:"labels"`
			Draft     bool     `json:"draft"`
			AutoMerge bool     `json:"auto-merge"`
		} `json:"merge-requests"`
	}
	if err := c.call("merge-requests", nil, &a); err != nil {
		return nil, err
	}
	var out []MergeRequest // by number, whatever the command sent
	for _, m := range a.MergeRequests {
		if m.Branch != "" {
			out = append(out, MergeRequest{ID: m.ID, Branch: m.Branch, Base: m.Base, Here: m.Here, Title: m.Title,
				Author: m.Author, Bot: m.Bot, Head: m.Head, Labels: m.Labels, Draft: m.Draft, AutoMerge: m.AutoMerge})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// MergeState asks merge-state: {head, draft, auto-merge, auto-merge-at,
// auto-merge-by, auto-merge-bot, checks, mergeable, label-events, pushes,
// pushers}
// (docs/spec/forge-command.md). A command that does not know it refuses
// it, and the merge policy says so.
func (c *command) MergeState(mr MergeRequest) (MergeState, error) {
	var st MergeState
	err := c.call("merge-state", map[string]any{"id": mr.ID, "branch": mr.Branch}, &st)
	return st, err
}

// app asks app: {}, answered {login, committer} — the bot the token
// writes as, and the name its jobs commit with; {} for a person's token.
func (c *command) app() (string, string, error) {
	var a struct {
		Login     string `json:"login"`
		Committer string `json:"committer"`
	}
	err := c.call("app", map[string]any{}, &a)
	return a.Login, a.Committer, err
}

// closing asks closing: {id}, answered {author, bot, writer} — who closed
// the issue last —, {} when it is open or the command does not say.
func (c *command) closing(id int) (LabelEvent, bool, error) {
	var e LabelEvent
	if err := c.call("closing", map[string]any{"id": id}, &e); err != nil {
		return LabelEvent{}, false, err
	}
	return e, e.Author != "", nil
}

// Guarded asks guarded: {base}, answered {why} — "" when the forge holds a
// yes to the head it was given on. A command that does not know it
// refuses it, and nothing is turned on.
func (c *command) Guarded(base string) (string, error) {
	var a struct {
		Why string `json:"why"`
	}
	err := c.call("guarded", map[string]any{"base": base}, &a)
	return a.Why, err
}

// Accept asks accept: {head, ok, why}, for a forge that marks a head
// accepted to hold a yes; {} where it marks nothing.
func (c *command) Accept(head string, ok bool, why string) error {
	return c.call("accept", map[string]any{"head": head, "ok": ok, "why": why}, nil)
}

// KeepVerdict asks keep-verdict: {head, class, why}, kept where only this
// forge's token writes it. A command that does not know it (the Forgejo
// sample) refuses it as an unknown operation: read as not supported,
// ErrVerdictNotKept, as `guarded` is (#2241).
func (c *command) KeepVerdict(head, class, why string) error {
	err := c.call("keep-verdict", map[string]any{"head": head, "class": class, "why": why}, nil)
	if err != nil && !errors.Is(err, ErrUnreachable) && strings.Contains(err.Error(), "unknown operation") {
		return fmt.Errorf("%w: %s", ErrVerdictNotKept, Said(err))
	}
	return err
}

// ErrVerdictNotKept: the forge keeps no verdict, its command not knowing
// keep-verdict; said, not a failure.
var ErrVerdictNotKept = errors.New("this forge keeps no verdict")

// Verdict asks verdict: {head}, answered {class, why}, {} when none is
// kept.
func (c *command) Verdict(head string) (string, string, error) {
	var a struct {
		Class string `json:"class"`
		Why   string `json:"why"`
	}
	if err := c.call("verdict", map[string]any{"head": head}, &a); err != nil {
		return "", "", err
	}
	class, why := readVerdict(a.Class + ": " + a.Why)
	return class, why, nil
}

// AutoMerge asks auto-merge: {id, branch, head, on}, answered {merged}
// when the forge merged it at once.
func (c *command) AutoMerge(mr MergeRequest, head string, on bool) (bool, error) {
	var a struct {
		Merged bool `json:"merged"`
	}
	err := c.call("auto-merge", map[string]any{"id": mr.ID, "branch": mr.Branch, "head": head, "on": on}, &a)
	return a.Merged, err
}

// Milestones reads each milestone as its title alone, or as {title, due}.
func (c *command) Milestones() ([]Milestone, error) {
	var a struct {
		Milestones []json.RawMessage `json:"milestones"`
	}
	if err := c.call("milestones", nil, &a); err != nil {
		return nil, err
	}
	var out []Milestone
	for _, raw := range a.Milestones {
		var m Milestone
		if err := json.Unmarshal(raw, &m.Title); err != nil {
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, fmt.Errorf("milestones: %s is neither a title nor {title, due}", raw)
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func (c *command) EnsureLabel(name, color, description string) error {
	return c.call("ensure-label", map[string]any{"name": name, "color": color, "description": description}, nil)
}

func (c *command) SetBody(id int, body string) error {
	return c.call("set-body", map[string]any{"id": id, "body": body}, nil)
}

func (c *command) SetMilestone(id int, title string) error {
	return c.call("set-milestone", map[string]any{"id": id, "milestone": title}, nil)
}

func (c *command) SetTitle(id int, title string) error {
	return c.call("set-title", map[string]any{"id": id, "title": title}, nil)
}

// AddSubIssue asks add-sub-issue: a forge without sub-issues answers
// {"native": false}, and the parent's body lists the child.
func (c *command) AddSubIssue(parent, child int) (bool, error) {
	var a struct {
		Native bool `json:"native"`
	}
	err := c.call("add-sub-issue", map[string]any{"parent": parent, "child": child}, &a)
	return a.Native, err
}

// AddBlocker asks add-blocker: a forge without the relation answers
// {"native": false}, and the body says it (ADR-0028); a refusal fails the
// act, loud, as any other operation's.
func (c *command) AddBlocker(id, blocker int) (bool, error) {
	var a struct {
		Native bool `json:"native"`
	}
	err := c.call("add-blocker", map[string]any{"id": id, "blocker": blocker}, &a)
	return a.Native, err
}

// RemoveBlocker asks remove-blocker: called only for a link the forge
// shows in its own relation, which add-blocker said native; a refusal
// fails the act, loud.
func (c *command) RemoveBlocker(id, blocker int) error {
	return c.call("remove-blocker", map[string]any{"id": id, "blocker": blocker}, nil)
}

// Closers asks closers: what closed the issue, each {kind, ref, text}
// (docs/spec/forge-command.md); a refusal is returned, and the parent's
// report says the closer was not read.
func (c *command) Closers(id int) ([]Closer, error) {
	var a struct {
		Closers []Closer `json:"closers"`
	}
	err := c.call("closers", map[string]any{"id": id}, &a)
	return a.Closers, err
}

// Trail asks trail: when the issue last got the label, and what names
// it, {labeled, links: [{kind, ref, at}]} (docs/spec/forge-command.md); a
// forge that refuses the operation does not say: an empty trail.
func (c *command) Trail(id int, label string) (Trail, error) {
	var a Trail
	err := c.call("trail", map[string]any{"id": id, "label": label}, &a)
	if err != nil && !errors.Is(err, ErrUnreachable) {
		return Trail{}, nil
	}
	return a, err
}

// LabelEvents asks label-events: the labels set on the issue and taken
// off, each {label, added, author, insider, bot, created}, oldest first
// (docs/spec/forge-command.md); a forge that refuses the operation does
// not say: nil.
func (c *command) LabelEvents(id int) ([]LabelEvent, error) {
	var a struct {
		Events []LabelEvent `json:"events"`
	}
	err := c.call("label-events", map[string]any{"id": id}, &a)
	if err != nil && !errors.Is(err, ErrUnreachable) {
		return nil, nil
	}
	return a.Events, err
}

// React asks react: a reaction on a comment, by its id
// (docs/spec/forge-command.md); a forge that refuses it has none: nothing
// done, nothing failed.
func (c *command) React(id int, note, emoji string) error {
	if note == "" {
		return nil
	}
	err := c.call("react", map[string]any{"id": id, "note": note, "emoji": emoji}, nil)
	if err != nil && !errors.Is(err, ErrUnreachable) {
		return nil
	}
	return err
}
