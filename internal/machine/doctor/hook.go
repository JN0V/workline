package doctor

import (
	"fmt"
	"slices"

	"github.com/JN0V/workline/internal/base/doclink"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/role"
)

// hookDoc is where a person reads how GitLab's issue webhook starts the line.
func hookDoc() string { return doclink.URL(doclink.GitLabHook) }

// IssueHookOf is the forge whose issue webhook starts the line of states
// (ADR-0059, decision 8): GitLab's, when a role of the line is routed;
// nil else. setup creates the hook through it, the doctor reads it.
func IssueHookOf(repo, spec string) forge.IssueHook {
	cfg, err := role.LoadProjectConfig(repo)
	if err != nil {
		return nil
	}
	line, err := routing.Load(repo)
	if err != nil {
		return nil
	}
	return issueHookOf(repo, spec, cfg, line)
}

// IssueNotes says whether the issue webhook fires on note events too: the
// reviewer reads a spec in refine's run (routed on issue), and its comment
// wakes the product owner at once (#846); the product owner routed on
// issue reads a person's answer to a block or a draft at once (#1414).
// Else a comment wakes nothing, and each would start a pipeline for
// nothing.
func IssueNotes(repo string) bool {
	line, err := routing.Load(repo)
	return err == nil && issueNotes(line)
}

func issueNotes(line *routing.Config) bool {
	return line != nil && (slices.Contains(line.Events["issue"], "reviewer") || slices.Contains(line.Events["issue"], "product-owner"))
}

func issueHookOf(repo, spec string, cfg *role.ProjectConfig, line *routing.Config) forge.IssueHook {
	if !routesRole(line, "product-owner") && !routesRole(line, "tester") && !routesRole(line, "developer") {
		return nil
	}
	if spec == "" {
		spec = cfg.Forge
	}
	if spec == "" && onGitLab(repo) {
		spec = "gitlab"
	}
	if spec != "gitlab" {
		return nil
	}
	f, err := forge.Open(spec, repo)
	if err != nil {
		return nil
	}
	h, _ := f.(forge.IssueHook)
	return h
}

// issueHook says whether GitLab's issue webhook starts the line at once:
// the hook to the project's own trigger URL, its issue events on (and its
// note events, IssueNotes), not disabled, on the default branch, and
// workline's trigger token. Read
// only; a token that may not read them (a Maintainer's may) is said.
func issueHook(r *Report, o Options, cfg *role.ProjectConfig, line *routing.Config) {
	h := issueHookOf(o.Repo, o.Forge, cfg, line)
	if h == nil {
		return
	}
	setup := "workline setup --yes   # with a Maintainer's token: the webhook and its trigger token (" + hookDoc() + ")"
	s, err := h.IssueHook()
	switch {
	case err != nil:
		r.add(Check{Area: "repository", Rule: "issue-hook-unread", Level: Warn,
			Message: "could not read whether GitLab's issue webhook starts the line: " + forge.Said(err) + "; reading the project's webhooks needs a Maintainer's token",
			Fix:     setup})
	case !s.Found:
		r.add(Check{Area: "repository", Rule: "issue-hook-missing", Level: Warn,
			Message: "no webhook starts a pipeline on an issue's label: the hourly reconciler alone moves the line",
			Fix:     setup})
	case !s.IssueEvents:
		r.add(Check{Area: "repository", Rule: "issue-hook-off", Level: Warn,
			Message: "the webhook to the project's trigger URL does not fire on issue events: the hourly reconciler alone moves the line",
			Fix:     setup})
	case s.Alert == "disabled" || s.Alert == "temporarily_disabled":
		r.add(Check{Area: "repository", Rule: "issue-hook-disabled", Level: Warn,
			Message: fmt.Sprintf("GitLab %s the issue webhook after its calls failed: the hourly reconciler alone moves the line", map[bool]string{true: "disabled", false: "paused"}[s.Alert == "disabled"]),
			Fix:     "Settings → Webhooks: read its recent events, fix the cause, then Enable (" + hookDoc() + ")"})
	case s.Default == "":
		r.add(Check{Area: "repository", Rule: "issue-hook-no-branch", Level: Warn,
			Message: "the project has no default branch yet: the issue webhook starts no pipeline",
			Fix:     "push the default branch, then `workline doctor` again"})
	case s.Ref != s.Default:
		r.add(Check{Area: "repository", Rule: "issue-hook-ref", Where: s.Ref, Level: Warn,
			Message: fmt.Sprintf("the issue webhook starts pipelines on %q, not on the default branch %s: the job workline:issue runs on the default branch only", s.Ref, s.Default),
			Fix:     "Settings → Webhooks: its URL's /ref/<branch>/, the default branch (" + hookDoc() + ")"})
	case !s.NoteEvents && issueNotes(line):
		r.add(Check{Area: "repository", Rule: "issue-hook-notes-off", Level: Warn,
			Message: "the issue webhook does not fire on note events: a comment on an issue — the reviewer's on a spec, a person's answer — wakes the product owner only at the hourly reconcile",
			Fix:     setup})
	case !s.Trigger:
		r.add(Check{Area: "repository", Rule: "issue-hook", Level: Note,
			Message: fmt.Sprintf("GitLab's issue webhook starts the line at once, on %s; its trigger token is not one workline created, so whether it still exists is not checked", s.Ref)})
	default:
		r.add(Check{Area: "repository", Rule: "issue-hook", Level: OK,
			Message: fmt.Sprintf("GitLab's issue webhook starts the line at once, on %s, with workline's trigger token", s.Ref)})
	}
}
