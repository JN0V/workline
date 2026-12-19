package acts

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// With no level read, the role proposes first: its default, cautious,
// whatever role.yaml ships; a level set is read as it is.
func TestReadConfigLevel(t *testing.T) {
	for settings, want := range map[string]string{"": record.Cautious, record.Normal: record.Normal, record.Enterprising: record.Enterprising} {
		s := map[string]any{}
		if settings != "" {
			s["autonomy"] = settings
		}
		if c, err := ReadConfig(s); err != nil || c.Level != want {
			t.Errorf("autonomy %q: got %q %v, want %q", settings, c.Level, err, want)
		}
	}
	if _, err := ReadConfig(map[string]any{"autonomy": "bold"}); err == nil {
		t.Error("an unknown level read")
	}
}

// A split past its size in a mode the role does not have stops the run,
// never dropped unsaid; one the project removed (null) is read.
func TestReadConfigTooBig(t *testing.T) {
	for _, v := range []any{record.Act, record.Propose, record.Off, nil} {
		if _, err := ReadConfig(map[string]any{"acts": map[string]any{"split": map[string]any{"too-big": v}}}); err != nil {
			t.Errorf("too-big %v: %v", v, err)
		}
	}
	for _, v := range []any{true, "", "yes", 1} {
		if _, err := ReadConfig(map[string]any{"acts": map[string]any{"split": map[string]any{"too-big": v}}}); err == nil {
			t.Errorf("too-big %v read", v)
		}
	}
}

// The task tells split on past an issue's size only where it can be:
// not with too-big off, nor with split set off by the project.
func TestSayTooBig(t *testing.T) {
	const on = "on, `too-big: true`"
	for name, c := range map[string]record.Config{
		"too-big act":     {Acts: map[string]record.Setting{"split": {Mode: record.Off, TooBig: record.Act}}},
		"too-big propose": {Acts: map[string]record.Setting{"split": {Mode: record.Off, TooBig: record.Propose}}},
		"too-big off":     {Acts: map[string]record.Setting{"split": {Mode: record.Off, TooBig: record.Off}}},
		"split set off":   {Acts: map[string]record.Setting{"split": {Mode: record.Off, TooBig: record.Act}}, ModeSet: []string{"split"}},
		"too-big removed": {Acts: map[string]record.Setting{"split": {Mode: record.Off}}},
	} {
		for _, m := range Modes(c, nil) {
			if m.Kind != "split" {
				continue
			}
			want := name != "too-big off" && name != "split set off"
			if got := strings.Contains(m.Say(), on); got != want {
				t.Errorf("%s: %q, want %q said %v", name, m.Say(), on, want)
			}
		}
	}
}
