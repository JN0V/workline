package role

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/count"
)

// SizeFactorEnv is the variable the engine gives a role's scripts when
// the issue it runs on has a size tier (ADR-0064, §3): what the tier
// multiplies every size target by. A step that measures a prompt against
// the context budget itself multiplies the budget by it (SizeFactor).
const SizeFactorEnv = "WORKLINE_SIZE_FACTOR"

// TieredSettings are the settings a size tier multiplies: what a run may
// spend, how much code it is given at once, and the size past which a
// change's size is questioned.
var TieredSettings = []string{"ai-max-tokens", "code-lines-max", "code-bytes-max", "size-indicator-lines"}

// SizeFactor is the factor the engine gave this process's run: 1 when
// none, or one that does not read.
func SizeFactor() int {
	n, err := strconv.Atoi(os.Getenv(SizeFactorEnv))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// Tiered is settings with each of TieredSettings set above 0 multiplied
// by factor; settings itself when factor is 1 or less.
func Tiered(settings map[string]any, factor int) map[string]any {
	if factor <= 1 {
		return settings
	}
	out := make(map[string]any, len(settings))
	for k, v := range settings {
		out[k] = v
	}
	for _, k := range TieredSettings {
		switch v := settings[k].(type) {
		case int:
			if v > 0 {
				out[k] = v * factor
			}
		case float64:
			if v > 0 {
				out[k] = v * float64(factor)
			}
		}
	}
	return out
}

// tiersAgree says why a count's `tier` and TieredSettings disagree. The
// engine multiplies TieredSettings alone (Tiered), so a count says `tier`
// exactly when it is one of them, or in/settings.json, read with the
// factor applied, would not hold what its declaration says.
func tiersAgree(counts map[string]count.Decl) error {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		switch tiered := slices.Contains(TieredSettings, name); {
		case counts[name].Tier && !tiered:
			return fmt.Errorf("count %s: tier, but a size tier multiplies only %s", name, strings.Join(TieredSettings, ", "))
		case !counts[name].Tier && tiered:
			return fmt.Errorf("count %s: a size tier multiplies it, say tier: true", name)
		}
	}
	return nil
}
