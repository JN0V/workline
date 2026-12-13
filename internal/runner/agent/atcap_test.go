package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
)

// A call resumed at its turn cap is told to answer with its own kinds:
// the tester's second reader a note, never tests as patches (review of
// the lot A-C, finding 2).
func TestAnswerAtCapNamesTheCallsKinds(t *testing.T) {
	dir := t.TempDir()
	got := filepath.Join(dir, "stdin")
	bin := filepath.Join(dir, "claude")
	script := "#!/bin/sh\ncat > '" + got + "'\nprintf '%s' '{\"type\":\"result\",\"result\":\"- note: NO OBJECTION\",\"is_error\":false}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	system := filepath.Join(dir, "system.md")
	if err := os.WriteFile(system, []byte("Read."), 0o644); err != nil {
		t.Fatal(err)
	}
	reader := &role.Role{Name: "tester", Intentions: []string{"note"}}
	var call Call
	answer, err := answerAtCap(context.Background(), bin, system, dir, "s-1", Request{Role: reader, MaxTurns: 40}, &call)
	if err != nil || answer != "- note: NO OBJECTION" {
		t.Fatalf("answer %q, %v", answer, err)
	}
	told, _ := os.ReadFile(got)
	if !strings.Contains(string(told), "`note`") || strings.Contains(string(told), "patches") || strings.Contains(string(told), "covers") {
		t.Errorf("a reader at its cap told to answer other than with a note: %q", told)
	}
}
