package backlog

import (
	"fmt"
	"strings"
)

// checkSize checks a size act: before the issue's state is read (st
// nil), `large` alone — `x-large` is a person's answer —, on an open
// issue whose tier is lower; once read, that the role never granted it
// before: a person who took the label off decided.
func (p *Plan) checkSize(c *Proposal, st *State) (rule, why string) {
	is, ok := p.issues[c.Issue]
	switch {
	case !ok || c.Issue == p.Report:
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	case st != nil && st.Size != "":
		return "size-once", fmt.Sprintf("the role granted it `%s` once already: never again; a person's removal stands", TierLabel(st.Size))
	case st != nil:
		return "", ""
	}
	c.Tier = strings.ToLower(strings.TrimSpace(c.Tier))
	switch {
	case c.Tier == TierXLarge:
		return "size-person", "`x-large` is a person's answer, never the role's: grant `large`, or leave the issue blocked for a person"
	case c.Tier != TierLarge:
		return "size-unknown", fmt.Sprintf("`%s` is no tier the role grants: `%s`", c.Tier, TierLarge)
	case SizeTier(is.Labels) != "":
		return "size-kept", fmt.Sprintf("its label `%s` says its tier already: a tier only goes up, and past `%s` a person's", TierLabel(SizeTier(is.Labels)), TierLarge)
	}
	return "", ""
}
