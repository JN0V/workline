package judgepick

import "testing"

func TestIndependence(t *testing.T) {
	author := []string{"claude-haiku-4-5"}
	for spec, want := range map[string]string{"cmd:x": "provider", "claude:opus": "model", "claude:haiku": "context"} {
		answered := map[string]string{"cmd:x": "any", "claude:opus": "claude-opus-5-5", "claude:haiku": "claude-haiku-4-5"}[spec]
		if got := Independence(spec, answered, "claude", author); got != want {
			t.Errorf("%s answered by %s: independence %s, want %s", spec, answered, got, want)
		}
	}
}

func TestPick(t *testing.T) {
	for author, want := range map[string]string{"claude-opus-5-5": "claude:sonnet", "claude-sonnet-5": "claude:opus", "claude-haiku-4-5": "claude:opus"} {
		if got := Pick("claude", author); got != want {
			t.Errorf("Pick after %s = %s, want %s", author, got, want)
		}
	}
	if got := Pick("cmd:my-agent", "any"); got != "cmd:my-agent" {
		t.Errorf("another agent judges itself, in a context of its own: got %s", got)
	}
}
