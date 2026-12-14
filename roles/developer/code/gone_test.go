package developer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A project still setting claim-label is told the claim is the line's
// doing label, never silently given another.
func TestClaimLabelSaidGone(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "in", "settings.json"), []byte(`{"claim-label": "workline:doing", "claim-hours": 24}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := goneSaid(dir)
	if len(got) != 1 || got[0].Rule != "setting-gone" || !strings.HasPrefix(got[0].Message, "claim-label is no longer read: the claim is the line's doing label, workline:developing") {
		t.Errorf("claim-label not said gone: %+v", got)
	}
}
