package simulator

import "testing"

// TestSeedsReaderErrsAfterProgress: Given SIM_TRACE=trial-37 and
// SIM_SCRIPT="progress,machine-error,progress,machine-error", When the
// seeds test runs (go test -count=1 -run TestSeeds ./tests/simulator/),
// Then it passes: the tester's second reader erring after the tester's
// own progress does not hold the issue to a machine error (check i3).
func TestSeedsReaderErrsAfterProgress(t *testing.T) {
	t.Setenv("SIM_TRACE", "trial-37")
	t.Setenv("SIM_SCRIPT", "progress,machine-error,progress,machine-error")
	t.Setenv("SIM_SEED", "")
	t.Run("TestSeeds", func(t *testing.T) {
		TestSeeds(t)
	})
}
