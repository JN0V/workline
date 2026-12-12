package developer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// A try, an unproven scenario and its reason, and a hold's note are each
// shown on one line after a lead: one opening with a fence keeps none,
// so it opens no block below its lead. Each expected text written out.
func TestOneLineTextsKeepNoFence(t *testing.T) {
	run := t.TempDir()
	if err := os.MkdirAll(filepath.Join(run, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if u := triedWrite(run, []byte("- \"```sh\"\n")); len(u) != 0 {
		t.Fatalf("unread: %v", u)
	}
	if got := triedIn(run); len(got) != 1 || got[0] != "\\```sh" {
		t.Errorf("a try: %q", got)
	}
	if got := unprovenLines([]testmark.Unproven{{Scenario: "```sh", Why: "~~~\n# x"}}); len(got) != 1 || got[0] != "- **\\```sh**: \\~~~ # x" {
		t.Errorf("an unproven scenario: %q", got)
	}
	out := holdFor(t.TempDir(), devmark.Act{Issue: 3}, round{MR: 1}, "why", "next", []string{"```sh\n# x"}, nil)
	body, _ := out[1].Value.(map[string]any)["body"].(string)
	if !strings.Contains(body, "\nIts note:\n\n- \\```sh # x\n") || strings.Contains(body, "\n```") {
		t.Errorf("a hold's note:\n%s", body)
	}
}
