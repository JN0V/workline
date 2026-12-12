package backlog

import (
	"fmt"
	"github.com/JN0V/workline/internal/line/issue/record"
	"slices"
	"strings"
)

// checkSize checks a size act: before the issue's state is read (st
// nil), `large` alone — `x-large` is a person's answer —, on an open
// issue whose tier is lower; once read, that the role never granted it
// before: a person who took the label off decided.
func (p *Plan) checkSize(c *record.Proposal, st *record.State) (rule, why string) {
	is, ok := p.issues[c.Issue]
	switch {
	case !ok || c.Issue == p.Report:
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	case st != nil && st.Size != "":
		return "size-once", fmt.Sprintf("the role granted it `%s` once already: never again; a person's removal stands", record.TierLabel(st.Size))
	case st != nil:
		return "", ""
	}
	c.Tier = strings.ToLower(strings.TrimSpace(c.Tier))
	switch {
	case c.Tier == record.TierXLarge:
		return "size-person", "`x-large` is a person's answer, never the role's: grant `large`, or leave the issue blocked for a person"
	case c.Tier != record.TierLarge:
		return "size-unknown", fmt.Sprintf("`%s` is no tier the role grants: `%s`", c.Tier, record.TierLarge)
	case record.SizeTier(is.Labels) != "":
		return "size-kept", fmt.Sprintf("its label `%s` says its tier already: a tier only goes up, and past `%s` a person's", record.TierLabel(record.SizeTier(is.Labels)), record.TierLarge)
	}
	return "", ""
}

// SplitOff says whether the project turned `split` off itself, writing
// its mode, not by the role's default: no split then, even past an
// issue's size (ADR-0064, §3). A `split: {max: 3}` alone writes no mode.
func SplitOff(c record.Config) bool {
	s, ok := c.Acts["split"]
	return ok && s.Mode == record.Off && slices.Contains(c.ModeSet, "split")
}
