package simulator

import "testing"

// TestJudgeAskedOncePerInputAcrossTicks: Given a tester whose tests do
// not build, judged once, When the tester runs again on the same broken
// build at the next tick, after a machine error, Then the judge is not
// asked again on that input (#1875).
func TestJudgeAskedOncePerInputAcrossTicks(t *testing.T) {
	holdsUnder(t, "trial-4-fresh", pI2, []string{"progress,broken,machine-error,broken"})
	holdsUnder(t, "workline-1004", pI2, []string{"machine-error,progress,broken,waiting,broken"})
}

// TestSecondReaderAskedOncePerInputAcrossTicks: Given a tester whose
// second reader read its answer, its run then ended in a machine error,
// When the tester gives the same answer at the next tick, Then its second
// reader is not asked again on that input (#3154).
func TestSecondReaderAskedOncePerInputAcrossTicks(t *testing.T) {
	holdsUnder(t, "trial-3-fresh", pI2, []string{"progress,machine-error,broken,progress,machine-error,broken"})
}
