package developer

import (
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/contract"
)

// pick is pickWaiting with no issue waiting on a person, for the tests.
func pick(issues []forge.Issue, mrs []forge.MergeRequest, s Settings, only int, testsFirst bool, letGo map[int]bool, proofs map[int]record.Proof, files []string, changed contract.Diffs, freed map[int]bool) (id int, passed []devmark.Passed) {
	return pickWaiting(issues, mrs, s, only, testsFirst, letGo, proofs, files, changed, freed, nil)
}
