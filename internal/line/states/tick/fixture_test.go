package tick

import (
	"os"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner/contract"
)

// The tick's tests run on a fixture role in place of the developer
// (docs/spec/layout.md, Tests), as the line's do: a tick that reads the
// issues (#2420) reaches the reconcile, which asks the code role what an
// open merge request holds. This one holds nothing, overlaps nothing and
// keeps a claim 24 hours.
func TestMain(m *testing.M) {
	r := contract.NewRegistry()
	r.Join("fixture-coder", contract.Role{Code: &contract.Code{
		RoundDue: func(forge.Forge, string, forge.MergeRequest) (bool, error) { return false, nil },
		Held: func([]forge.Issue, []forge.MergeRequest, string, map[int]bool, []string, contract.Diffs) map[int][]string {
			return map[int][]string{}
		},
		Overlapping: func(forge.Issue, map[int][]string, []string) (int, string) { return 0, "" },
		Changed:     func(string, bool) contract.Diffs { return nil },
		RepoFiles:   func(string) []string { return nil },
		ClaimHours:  func(map[string]any) int { return 24 },
	}})
	restore := contract.UseForTest(r)
	code := m.Run()
	restore()
	os.Exit(code)
}
