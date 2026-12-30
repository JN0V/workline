package runner

// What the runner does with issues for every role: an issue a role found
// opened through the one way, an order's effort split off before the
// apply, and what a backlog role's run says of the issues in its summary.

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/role"
)

// openings is the run's one way to open an issue (record.Openings), made
// on the first one; the role's issues-max, a guard against a flood of
// issues, caps its findings opened, each one left named.
func (a *applier) openings() (*record.Openings, error) {
	if a.opens == nil {
		max := role.IssuesMax
		switch n := a.settings["issues-max"].(type) {
		case int:
			max = n
		case float64:
			max = int(n)
		}
		o, err := record.NewOpenings(a.forge, max)
		if err != nil {
			return nil, err
		}
		a.opens = o
	}
	return a.opens, nil
}

// openIssue opens an issue a role found outside its task, once, through
// the one way every role opens one (docs/adr/0018-the-product-owner.md). Its subject is keyed by the
// engine, never by the agent: the line of code it quotes (`at`), found
// again here, or else its title.
func (a *applier) openIssue(title, body string, m map[string]any) error {
	o, err := a.openings()
	if err != nil {
		return err
	}
	head, err := Git(a.repo, nil, "rev-parse", "--short", "HEAD")
	if err != nil {
		return err
	}
	found, _ := m["found"].(string) // where the role found it, said in the line the issue ends with
	op := record.Opening{Role: a.role, Title: title, Body: body, Key: record.TitleKey(title), Sources: strs(m["sources"]), Commit: head, Triage: true, Found: found}
	if at, ok := m["at"].(map[string]any); ok {
		path, _ := at["path"].(string)
		text, _ := at["text"].(string)
		if _, _, original, found := record.Locate(a.repo, path, text); found {
			line, _, _ := strings.Cut(original, "\n")
			op.Key = record.CodeKey(path, line)
			if !slices.Contains(op.Sources, path) {
				op.Sources = append(op.Sources, path)
			}
		} else {
			// Keyed by its title instead: another role finding the same
			// line would not meet it, so it is said.
			a.findings = append(a.findings, verdict.Finding{Rule: "issue-quote-not-found", Level: "warn", Where: path,
				Message: fmt.Sprintf("%q: the line it quotes is not found in %s; keyed by its title, a duplicate on that line not seen", title, path)})
		}
	}
	outcome, id, err := o.Open(op)
	if err != nil {
		return err
	}
	switch outcome {
	case record.Capped:
		a.capped = append(a.capped, title)
	case record.SameTitle:
		a.findings = append(a.findings, verdict.Finding{Rule: "issue-same-title", Level: "warn", Where: fmt.Sprintf("#%d", id),
			Message: fmt.Sprintf("%q: #%d, open, already has this title; not opened, nothing written on it", title, id)})
	case record.Settled, record.FoundAgain:
		a.findings = append(a.findings, verdict.Finding{Rule: "issue-closed", Level: "warn", Where: fmt.Sprintf("#%d", id),
			Message: fmt.Sprintf("%q: #%d, closed, holds this subject; not opened again (%s)", title, id, map[string]string{
				record.Settled: "closed as not planned or as a duplicate: nothing written", record.FoundAgain: "said once on it that it was found again"}[outcome])})
	}
	return nil
}

// splitEffort splits an order carrying an effort in two acts, each with
// its own mode, cap and undo (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md): the order, if it sets a priority,
// and an effort. The agent proposes one intention, `order: {issue,
// priority, effort, why}`; an effort said by name reads as its level.
func splitEffort(in []intent.Intention) []intent.Intention {
	var out []intent.Intention
	for _, i := range in {
		m, ok := i.Value.(map[string]any)
		e, has := m["effort"]
		if i.Kind != "order" || !ok || !has || e == nil {
			out = append(out, i)
			continue
		}
		level := 0 // none read: refused as no level (effort-level)
		switch v := e.(type) {
		case int:
			level = v
		case float64:
			if v == float64(int(v)) {
				level = int(v) // 1.9 is no level, never cut to 1
			}
		case string:
			if l, ok := scale.Effort.Word(v); ok {
				level = l
			} else {
				level, _ = strconv.Atoi(v)
			}
		}
		eff := map[string]any{"issue": m["issue"], "effort": level, "why": m["why"]}
		for _, k := range []string{"ticked", "own", "reason"} {
			if v, ok := m[k]; ok {
				eff[k] = v
			}
		}
		if m["priority"] != nil {
			order := map[string]any{}
			for k, v := range m {
				if k != "effort" {
					order[k] = v
				}
			}
			out = append(out, intent.Intention{Kind: "order", Value: order})
		}
		out = append(out, intent.Intention{Kind: "effort", Value: eff})
	}
	return out
}

// FeatureMilestone puts a feature made ready in the next open milestone
// when the project's merge is `enterprising` (docs/adr/0060-the-person-is-on-the-loop.md): its release
// candidate is what a person tries. One in a milestone already stays
// there; a milestone that cannot be set is said, the ready kept.
func (a *applier) FeatureMilestone(is forge.Issue) {
	if kind, _ := record.KindOf(is.Labels); kind != record.KindFeature || is.Milestone != "" {
		return
	}
	pc, err := role.LoadProjectConfig(a.repo)
	if err != nil || pc.Merge == nil || pc.Merge.Autonomy != MergeEnterprising {
		return
	}
	where := fmt.Sprintf("#%d", is.ID)
	title, err := FeatureMilestone(a.forge, a.repo, is.ID)
	if err != nil {
		a.findings = append(a.findings, verdict.Finding{Rule: "milestone-not-set", Level: "warn", Where: where,
			Message: "a feature, at `merge: {autonomy: enterprising}`, but it could not be put in a milestone, its release candidate's: " + forge.Said(err)})
		return
	}
	a.findings = append(a.findings, verdict.Finding{Rule: "milestone-set", Where: where,
		Message: fmt.Sprintf("a feature, put in milestone %s: its release candidate is tried before the version ships", title)})
}

// isBacklogAct says whether an intention of kind is an act on the
// backlog, which the run's plan decides (planActs).
func isBacklogAct(kind string) bool {
	acts := contract.BuiltinActs()
	return acts != nil && slices.Contains(acts.Kinds, kind)
}

// keepsBacklog says whether role r keeps a backlog: it proposes acts on it.
func keepsBacklog(r *role.Role) bool { return slices.ContainsFunc(r.Intentions, isBacklogAct) }

// planActs decides what becomes of the run's acts on the backlog, in the
// plan of the role that keeps it (contract.Acts). Nil when the run
// proposes none, or no role keeps a backlog.
func planActs(f forge.Forge, r *role.Role, settings map[string]any, st runState, runDir string, intents []intent.Intention) (contract.ActsPlan, error) {
	acts := contract.BuiltinActs()
	if acts == nil {
		return nil, nil
	}
	// The agent's notes, as a person reads them.
	var notes []string
	for _, in := range intents {
		if in.Kind == "note" {
			notes = append(notes, noteText(in.Value))
		}
	}
	return acts.Plan(contract.PlanFrom{Forge: f, Role: r.Name, Keeps: keepsBacklog(r), Settings: settings, Counts: r.Counts, Repo: st.Repo, RunDir: runDir,
		Target: st.Target, Intents: intents, Notes: notes, Models: st.Models, Unasked: st.Unasked})
}

// planAhead decides a run's acts on the backlog when it is judged and not
// applied (NoApply), reading the forge only: the plan is kept in the run
// folder, so the job that applies does what the judge's summary says. A
// forge that cannot be read is said; the apply decides then.
func planAhead(r *role.Role, settings map[string]any, st runState, runDir string, intents []intent.Intention, res *Result) error {
	f, err := forge.Open(st.Forge, st.Repo)
	if err != nil {
		return err
	}
	plan, err := planActs(f, r, settings, st, runDir, intents)
	if errors.Is(err, forge.ErrUnreachable) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "plan-unread", Level: "warn",
			Message: "the backlog could not be read to say what will be done and proposed (" + err.Error() + "): the job that applies decides it"})
		return nil
	}
	if err != nil || plan == nil {
		return err
	}
	res.Findings = append(res.Findings, plan.Findings()...)
	return nil
}

// onIssues says what a backlog role's run leaves for people on the issues,
// counted by issue as the summary groups them (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md): done alone,
// done as a person accepted, proposed, set aside — never the writes it
// takes, its state comments among them. A run whose agent was not asked
// says so first, never "nothing to do" (#427).
func onIssues(fs []verdict.Finding, ahead, unasked bool) string {
	if slices.ContainsFunc(fs, func(f verdict.Finding) bool { return f.Rule == "plan-unread" }) {
		return "what it does on the issues is decided when applied"
	}
	count := func(rule string) int {
		seen := map[string]bool{}
		for _, f := range fs {
			if f.Rule == rule && f.Where != "" {
				seen[f.Where] = true
			}
		}
		return len(seen)
	}
	says := []struct{ rule, done, ahead string }{
		{"done", "done alone", "to do alone"},
		{"done-as-accepted", "done as a person accepted", "to do as a person accepted"},
		{"proposed", "proposed to a person", "to propose to a person"},
		{"set-aside", "set aside by a person", "set aside by a person"},
	}
	var parts []string
	for _, s := range says {
		if n := count(s.rule); n > 0 {
			what := s.done
			if ahead {
				what = s.ahead
			}
			parts = append(parts, fmt.Sprintf("%d %s", n, what))
		}
	}
	switch {
	case unasked && len(parts) == 0:
		return "the agent was not asked: no issue read"
	case unasked:
		return "the agent was not asked, no issue read; issues: " + strings.Join(parts, ", ")
	case len(parts) == 0 && ahead:
		return "nothing to do on the issues"
	case len(parts) == 0:
		return "nothing done on the issues"
	}
	return "issues: " + strings.Join(parts, ", ")
}

// links gives the job's summary the forge's addresses: each issue's page,
// the saved filter of what waits on a person (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md).
func links(f forge.Forge, res *Result) {
	if f == nil || res.Issues != "" {
		return
	}
	res.Issues = forge.IssuePages(f)
	res.Waiting = forge.LabelFilter(f, record.ProposedLabel(f))
}
