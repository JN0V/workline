package main

import (
	"os"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line"
)

// The apply job's `workline apply --from-merge-request` waits for the
// forge's rate as the pull request's run did (#2377); another apply, a
// person's, keeps the minute.
func TestApplyFromMergeRequestWaitsForTheRate(t *testing.T) {
	t.Setenv(forge.RateWaitEnv, "")
	if code := applyCmd([]string{"--head", "abc"}); code != 64 || os.Getenv(forge.RateWaitEnv) != "" {
		t.Errorf("no --from-merge-request: code %d, %s=%q; want 64, unset", code, forge.RateWaitEnv, os.Getenv(forge.RateWaitEnv))
	}
	// No --head: refused after the wait is set, before any call.
	if code := applyCmd([]string{"--from-merge-request", "5"}); code != 64 {
		t.Errorf("--from-merge-request without --head: code %d; want 64", code)
	}
	if got := os.Getenv(forge.RateWaitEnv); got != line.BudgetWaitMax.String() {
		t.Errorf("--from-merge-request: %s=%q; want %s", forge.RateWaitEnv, got, line.BudgetWaitMax)
	}
}
