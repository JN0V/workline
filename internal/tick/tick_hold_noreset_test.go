package tick

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// noReset is a forge whose budget says no reset time (GitLab's answer
// without RateLimit-Reset).
type noReset struct {
	*forge.Fake
}

func (noReset) Budget() (forge.Budget, error) {
	return forge.Budget{Resource: "api", Remaining: 250, Limit: 1000}, nil
}

// A hold on a budget saying no reset time prints none, never 1970 (#2534).
func TestHoldSaysNoResetTimeWhenNoneSent(t *testing.T) {
	r := &Result{}
	hold := budgetHold(Options{Forge: noReset{&forge.Fake{}}}, r)
	if strings.Contains(hold, "1970") || !strings.Contains(hold, "the forge said no reset time") {
		t.Errorf("hold %q, want the forge said no reset time", hold)
	}
}
