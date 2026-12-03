package work

import (
	"slices"
	"testing"
)

// A Scope's line asks its files to change when its plain words hold a
// verb of change, or it is marked New:; one marked Read:, naming a file
// alone or in other words, only names it (#2483).
func TestAsksChange(t *testing.T) {
	for scope, want := range map[string][]string{
		"- `.github/workflows/ci.yml`: change it to run the multiplication test.": {".github/workflows/ci.yml"},
		"- `a.go` and `b.go`: drop the heartbeat job.":                            {"a.go", "b.go"},
		"- New: `x/y.go`, the reader.":                                            {"x/y.go"},
		"- `x.go:12`: update the default.":                                        {"x.go"},
		"- Read: `.github/workflows/ci.yml`, where the tests run.":                nil,
		"- Read: `merge.go`, where it is changed.":                                nil,
		"- the tests run in `.github/workflows/ci.yml`.":                          nil,
		"- `.github/workflows/ci.yml` is where CI runs the tests.":                nil,
		"- `.github/workflows/ci.yml`":                                            nil,
		"- `lib.sh`: a `mul` function beside `add`.":                              nil, // `add` a name, not a verb
		"- `tests/fixtures.go`: its fixtures.":                                    nil,
	} {
		if got := AsksChange(scope); !slices.Equal(got, want) {
			t.Errorf("AsksChange(%q) = %q, want %q", scope, got, want)
		}
	}
}
