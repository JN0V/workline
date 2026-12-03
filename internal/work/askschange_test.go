package work

import (
	"slices"
	"testing"
)

// A Scope's line asks the files it is led by to change when a sentence
// after its colon starts with a verb of change, or it is marked New:; one
// marked Read:, naming a file alone or in other words, only names it
// (#2483).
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
		// A verb governs the files its line is led by, not every word of it.
		"- `lib.sh`: add mul; the CI in `.github/workflows/ci.yml` runs it.": {"lib.sh"},
		"- `w.go`: the tester's task, near `writeReading`. Add the files.":   {"w.go"},
		"- Change `.github/workflows/ci.yml` to run it; see `README.md`.":    {".github/workflows/ci.yml"},
		// A verb sentence naming its own files asks those, not the lead's.
		"- `a.go`: see it. Also create `b.go`.":                    {"b.go"},
		"- `w.go`: near `writeReading`. Add them, with `Guarded`.": {"w.go"},
		// A bullet wrapped over several lines is read as one.
		"- `ci.yml`:\n  change it to run the tests":        {"ci.yml"},
		"- Read: `ci.yml`, where\n  the tests are written": nil,
		"- `a.go`: the reader.\n- `b.go`: drop it.":        {"b.go"},
		// A verb not in the imperative at a sentence's start only tells.
		"- `.github/workflows/ci.yml`: where the tests are written.": nil,
		"- `.github/workflows/ci.yml`: fixes are applied there.":     nil,
		"- `.github/workflows/ci.yml`: the step moved here.":         nil,
	} {
		if got := AsksChange(scope); !slices.Equal(got, want) {
			t.Errorf("AsksChange(%q) = %q, want %q", scope, got, want)
		}
	}
}
