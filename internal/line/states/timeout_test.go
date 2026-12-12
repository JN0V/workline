package states

import (
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// Given drafts or a question the forge does not date, at cautious
// (acts.ask.wait: never) or on a feature, when the line says what waits,
// then it says nothing is taken by silence, not the missing date (#1195).
func TestNeverSaysTheSettingUndated(t *testing.T) {
	never := record.Delay{Never: true}
	for name, said := range map[string]string{
		"drafts":   draftsWait(never, time.Time{}, false, 3),
		"question": questionWaits(never, record.Silence{}, 3),
	} {
		if !strings.Contains(said, "silence") && !strings.Contains(said, "no assumption") || strings.Contains(said, "does not") {
			t.Errorf("%s: want the wait for a person said, got %q", name, said)
		}
	}
}
