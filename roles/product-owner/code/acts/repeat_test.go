package acts

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/verdict"
)

// Three of workline's own issues as a night of the role left them on
// 2026-10-11 (their edit history), and the two examples kept in the
// worked examples of ADR-0039: each draft that said again what is above
// it was past the old 40, each example kept is under it; none is a
// near copy, past 90, the default since the product owner judges what it reads.
func TestRepeatedOnRealIssues(t *testing.T) {
	const (
		top103  = "On Linux without brew or cargo, `workline setup` cannot install lychee, the link checker. It only names the lychee page. Wanted: fetch lychee's release binary, pinned."
		need103 = "A Linux user without brew or cargo needs `workline setup` to install lychee for them, so link checks work without manual steps."
		ex103   = "On a Linux machine with neither brew nor cargo, `workline setup` prints the lychee page and stops. The user installs it by hand."
		top104  = "On macOS, `config.yaml` and the global hooks are read from Go's config folder, `~/Library/Application Support/workline`. Your own role facets are looked for in `~/.config/workline/roles/`. A user must know two folders. Wanted: one folder for all, or both named in the docs.\n\n<details><summary>For the builder</summary>\n\nSee `docs/usage.md` and `.workline/config.yaml`.\n\n</details>"
		need104 = "A macOS user needs one config folder for settings, hooks and facets, so they do not look in two places."
		ex104   = "A macOS user puts a facet in `~/Library/Application Support/workline` next to `config.yaml`. It is not found, because facets are read from `~/.config/workline/roles/`."
		top111  = "The removal rule reads English and French glue and fact words, but its count and limit words are still English only. A line like \"1 200 lignes\" is not read."
		need111 = "A French-language project needs the count and limit words read in French too, so its docs are checked like English ones."
		ex111   = "A French doc says \"1 200 lignes\". The `count-off` check does not read it, while \"1,200 lines\" is read."
		// The worked examples' (roles/product-owner/docs/proposed-headings.md).
		problemFeature = "Accountants closing a month cannot export it as one file: the export\ntakes one day at a time."
		exFeature      = "Closing September 2026: `shopctl export --day 2026-09-01`, then 29 more\ndays, 30 CSV files pasted into one sheet, two hours."
		problemBug     = "Users who exclude a folder with a trailing slash still upload all of it."
		stepsBug       = "1. Run `snapsync push --exclude node_modules/ ~/projects/site`.\n2. Read the last line of output.\n\n- **Expected behavior:** about 40 files; `node_modules` skipped.\n- **Actual behavior:** `uploaded 18412 files (1.2 GB) in 9m02s`.\n- **Version:** 2.3.1, Linux, every time."
	)
	for _, c := range []struct {
		name         string
		draft, above string
		want         int
	}{
		{"#103's Need, in its text on top", need103, top103, 60},
		{"#104's Need, in its text on top", need104, top104, 64},
		{"#111's Need, in its text on top", need111, top111, 50},
		{"#103's Example, in all above", ex103, top103 + "\n\n" + need103, 53},
		{"#104's Example, in all above", ex104, top104 + "\n\n" + need104, 69},
		{"#111's Example, in all above", ex111, top111 + "\n\n" + need111, 55},
		{"a feature's Example kept", exFeature, problemFeature, 17},
		{"a bug's steps kept", stepsBug, problemBug, 3},
	} {
		if got := Repeated(c.draft, c.above); got != c.want {
			t.Errorf("%s: %d%%, want %d%%", c.name, got, c.want)
		}
	}
}

func TestRepeatedReadsWords(t *testing.T) {
	for _, c := range []struct {
		name         string
		draft, above string
		want         int
	}{
		{"no word", "<!-- workline:draft -->", "Anything.", 0},
		{"common words only", "It is the one.", "Nothing here.", 0},
		{"case and marks aside", "<!-- workline:draft -->\n\nExports LOSE rows.", "exports lose rows", 100},
		{"code read as words", "`WriteRows` stops early.", "WriteRows stops", 67},
		{"each word once", "rows rows rows lost", "rows", 50},
		{"a fold's tags are no words", "<details><summary>Cause</summary>loop</details>", "cause loop", 100},
	} {
		if got := Repeated(c.draft, c.above); got != c.want {
			t.Errorf("%s: %d%%, want %d%%", c.name, got, c.want)
		}
	}
}

// The setting reads 90 when not set, as the engine wrote it else (it
// says a count out of its range); one that does not read, an error,
// never a default (principle 12).
func TestRepeatedPercentSetting(t *testing.T) {
	if c, err := ReadConfig(map[string]any{}); err != nil || c.RepeatedPercent != RepeatedPercentWeighAt {
		t.Fatalf("not set: %d, %v", c.RepeatedPercent, err)
	}
	if c, err := ReadConfig(map[string]any{"repeated-percent-weigh-at": 100}); err != nil || c.RepeatedPercent != 100 {
		t.Fatalf("100: %d, %v", c.RepeatedPercent, err)
	}
	if _, err := ReadConfig(map[string]any{"repeated-percent-weigh-at": "half"}); err == nil {
		t.Error("half: read")
	}
}

// A project's moved share is read, from YAML or JSON: 50 set is 50, never
// the default fifth; one that does not read, an error. The old name is
// said gone.
func TestMovedPercentSetting(t *testing.T) {
	if c, err := ReadConfig(map[string]any{}); err != nil || c.MovedPercent != MovedPercent {
		t.Fatalf("not set: %d, %v", c.MovedPercent, err)
	}
	for _, v := range []any{50, 50.0} {
		if c, err := ReadConfig(map[string]any{"moved-percent-weigh-at": v}); err != nil || c.MovedPercent != 50 {
			t.Errorf("%v: %d, %v", v, c.MovedPercent, err)
		}
	}
	for _, v := range []any{2.5, "half"} {
		if _, err := ReadConfig(map[string]any{"moved-percent-weigh-at": v}); err == nil {
			t.Errorf("%v: read", v)
		}
	}
	if c, err := ReadConfig(map[string]any{"moved-percent-max": 50.0}); err != nil || c.MovedPercent != 50 || !slices.Contains(c.Renamed, "moved-percent-max") || len(c.Gone) > 0 {
		t.Errorf("the old name alone: %d, renamed %v, gone %v, %v", c.MovedPercent, c.Renamed, c.Gone, err)
	}
	if c, _ := ReadConfig(map[string]any{"moved-percent-max": 50.0, "moved-percent-weigh-at": 30}); c.MovedPercent != 30 || !slices.Contains(c.Gone, "moved-percent-max") || len(c.Renamed) > 0 {
		t.Errorf("the old name beside the new: %d, renamed %v, gone %v", c.MovedPercent, c.Renamed, c.Gone)
	}
	if c, _ := ReadConfig(map[string]any{"moved-percent-max": 50.0, "moved-percent-weigh-at": 20.0, projectSet: map[string]any{"moved-percent-max": 50.0}}); c.MovedPercent != 50 || !slices.Contains(c.Renamed, "moved-percent-max") {
		t.Errorf("the old name alone, the role's default beside it: %d, renamed %v, gone %v", c.MovedPercent, c.Renamed, c.Gone)
	}
	if c, _ := ReadConfig(map[string]any{"proposals-max": 4}); c.ProposalsWeighAt != ProposalsWeighAt || !slices.Contains(c.Gone, "proposals-max") {
		t.Errorf("another old name: %d, gone %v", c.ProposalsWeighAt, c.Gone)
	}
	if c, _ := ReadConfig(map[string]any{"acts": map[string]any{"ready": map[string]any{"mode": "act", "max": 3.0}}}); !slices.Contains(c.Gone, "acts.ready.max") || c.Acts["ready"].WeighAt != 0 {
		t.Errorf("an act's max: gone %v, weigh-at %d", c.Gone, c.Acts["ready"].WeighAt)
	}
}

// Given moved-percent-max set alone, out of moved-percent-weigh-at's
// range 1 to 100 percent, When it is bounded by that declaration, Then
// it runs with the low below the range and 100 past it, said in the
// engine's sentence under the old name; within the range, nothing said;
// the new name set, nothing bounded here: the engine did.
func TestMovedPercentOldNameBounded(t *testing.T) {
	decls := map[string]count.Decl{"moved-percent-weigh-at": {Kind: count.Indicator, Unit: count.Share, Range: []int{1, 100}, Past: "weighed"}}
	for _, c := range []struct {
		set  any
		run  int
		said string
	}{
		{150, 100, "moved-percent-max: 150 is out of its range, 1 to 100 percent; run with 100, a share being 100 percent at most"},
		{0, 1, "moved-percent-max: 0 is out of its range, 1 to 100 percent; run with 1, the least it runs with"},
		{50.0, 50, ""},
	} {
		cfg, err := ReadConfig(map[string]any{"moved-percent-max": c.set})
		if err != nil {
			t.Fatal(err)
		}
		said, err := BoundRenamed(&cfg, decls)
		if err != nil || cfg.MovedPercent != c.run {
			t.Errorf("%v: runs with %d, %v; want %d", c.set, cfg.MovedPercent, err, c.run)
		}
		want := []verdict.Finding{}
		if c.said != "" {
			want = append(want, verdict.Finding{Rule: count.Rule, Level: "warn", Where: "moved-percent-max", Message: c.said})
		}
		if !slices.Equal(said, want) && len(said)+len(want) > 0 {
			t.Errorf("%v: said %+v, want %+v", c.set, said, want)
		}
	}
	cfg, _ := ReadConfig(map[string]any{"moved-percent-weigh-at": 150})
	if said, err := BoundRenamed(&cfg, decls); err != nil || len(said) != 0 || cfg.MovedPercent != 150 {
		t.Errorf("the new name: %d, said %+v, %v", cfg.MovedPercent, said, err)
	}
}
