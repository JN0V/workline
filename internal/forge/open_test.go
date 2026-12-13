package forge

import (
	"strings"
	"testing"
)

// A forge plugged by a command is gone (ADR-0078 §10): a configuration
// that still names one is refused, the error naming what to set instead,
// never opened as no forge.
func TestOpenRefusesTheCommandForge(t *testing.T) {
	for _, spec := range []string{"cmd:./forgejo.sh", "cmd:"} {
		f, err := Open(spec, t.TempDir())
		if err == nil || f != nil {
			t.Fatalf("Open(%q) = %v, %v; want refused", spec, f, err)
		}
		for _, w := range []string{spec, "removed", "github", "gitlab", "local"} {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("Open(%q): the error should name %q: %v", spec, w, err)
			}
		}
	}
}
