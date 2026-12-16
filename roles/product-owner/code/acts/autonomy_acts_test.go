package acts

import (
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
