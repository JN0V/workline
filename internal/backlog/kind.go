package backlog

// An issue's kind is the forge's (ADR-0039): bug, feature or task, read
// from its labels, never from an agent's say. The product owner sets one
// where none is (the `kind` act, ADR-0039 (c)); a person's correction
// holds. The kind decides who validates (ADR-0060, decision 4): a bug's
// fix merges by the policy once a test red on the base proves the bug, a
// feature waits for a person's yes at `normal`.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// KindLabel is the label the act sets for kind: the first of the
// project's names for it (`kinds`, else KindLabels) the project has, else
// the first name, which the forge creates as it labels the issue.
func KindLabel(kind string, names map[string][]string, have []string) string {
	list := names[kind]
	if len(list) == 0 {
		list = record.KindLabels[kind]
	}
	for _, n := range list {
		if slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, n) }) {
			return n
		}
	}
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

// checkKind checks a kind act: before the issue's state is read (st nil),
// a kind it knows, and the label it sets; once read, that no kind label
// tells it but the role's own `task` guess, corrected once by another
// kind: a person's label, change or removal stands.
func (p *Plan) checkKind(f forge.Backlog, c *record.Proposal, st *record.State) (rule, why string) {
	is, ok := p.issues[c.Issue]
	k, label := record.KindOf(is.Labels)
	own := ""
	if s := cmp.Or(st, p.ledger.States[c.Issue]); s != nil {
		own = s.Kind // the label the role set: its ledger's, then fresh once read
	}
	switch {
	case !ok || c.Issue == p.Report:
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	case label != "" && (!strings.EqualFold(label, own) || k != record.KindTask):
		return "kind-kept", fmt.Sprintf("its label `%s` says its kind already, a person's, corrected once or no `task` guess: never swapped", label)
	case label == "" && own != "":
		return "kind-once", fmt.Sprintf("the role set its kind once already (`%s`): a person's removal stands", own)
	case st != nil && label != "" && k == c.IssueKind:
		return "kind-same", fmt.Sprintf("its label `%s` says that kind already", label)
	case st != nil:
		return "", ""
	}
	c.IssueKind = strings.ToLower(strings.TrimSpace(c.IssueKind))
	if !slices.Contains(record.IssueKinds, c.IssueKind) {
		return "kind-unknown", fmt.Sprintf("`%s` is no kind: %s", c.IssueKind, strings.Join(record.IssueKinds, ", "))
	}
	if p.labels == nil {
		var open []forge.Issue
		for _, o := range p.issues {
			open = append(open, o)
		}
		labels, err := forge.ProjectLabels(f, open)
		if err != nil {
			// Never a default label in place of the project's own, unseen:
			// a duplicate kind label would follow (principle 12).
			return "kind-labels-unread", "the project's labels could not be listed (" + err.Error() + "): which one tells the kind is not known"
		}
		p.labels = labels
		if p.labels == nil {
			p.labels = []string{}
		}
	}
	c.KindLabel = KindLabel(c.IssueKind, p.config.Kinds, p.labels)
	return "", ""
}

// KindNames reads the `kinds` setting: each kind's labels, the first that
// exists set; none for a kind, KindLabels'.
func KindNames(settings map[string]any) map[string][]string {
	out := map[string][]string{}
	m, _ := settings["kinds"].(map[string]any)
	for _, k := range record.IssueKinds {
		l, _ := m[k].([]any)
		for _, v := range l {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				out[k] = append(out[k], strings.TrimSpace(s))
			}
		}
	}
	return out
}
