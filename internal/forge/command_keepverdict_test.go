package forge

import (
	"errors"
	"testing"
)

// A command that does not know keep-verdict keeps no verdict: read as not
// supported, not a failure (#2241); another refusal stays one.
func TestCommandKeepVerdictUnknownIsNotKept(t *testing.T) {
	c := &command{repo: t.TempDir(), script: `cat >/dev/null; echo '{"error":"unknown operation keep-verdict"}'`}
	if err := c.KeepVerdict("abc", "pass", "ok"); !errors.Is(err, ErrVerdictNotKept) {
		t.Fatalf("err = %v, want ErrVerdictNotKept", err)
	}
	c = &command{repo: t.TempDir(), script: `cat >/dev/null; echo '{"error":"no token"}'`}
	if err := c.KeepVerdict("abc", "pass", "ok"); err == nil || errors.Is(err, ErrVerdictNotKept) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	c = &command{repo: t.TempDir(), script: `cat >/dev/null; echo '{}'`}
	if err := c.KeepVerdict("abc", "pass", "ok"); err != nil {
		t.Fatalf("err = %v, want kept", err)
	}
}
