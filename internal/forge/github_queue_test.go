package forge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A base has the forge's own queue when a rule of type merge_queue is on it,
// read in the call Guarded makes, rules/branches/<base>: a ruleset without
// one, or none, is no queue, and a read that fails is an error, never a no.
// gh is replaced by a script that answers as gh would: the recorded rules
// through the --jq filter the code passes, by jq when the machine has it.
func TestGitHubNativeQueue(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\n" +
		"case \"$*\" in *rules/branches/main*) ;; *) exit 1 ;; esac\n" +
		"[ -z \"$RULES_ERR\" ] || { echo \"$RULES_ERR\" >&2; exit 1; }\n" +
		"f=; p=; for a in \"$@\"; do [ \"$p\" = --jq ] && f=$a; p=$a; done\n" +
		"if [ -z \"$f\" ]; then printf '%s\\n' \"$RULES\"\n" +
		"elif command -v jq >/dev/null 2>&1; then printf '%s' \"$RULES\" | jq -r \"$f\"\n" +
		"else printf '%s\\n' \"$ANSWER\"; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	g := &github{repo: t.TempDir()}
	for _, c := range []struct {
		name, rules, answer, fail string
		queue, errs               bool
	}{
		{"a merge_queue rule", `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}},{"type":"merge_queue","parameters":{"merge_method":"SQUASH"}}]`, "true", "", true, false},
		{"other rules only", `[{"type":"pull_request","parameters":{"required_review_thread_resolution":true}},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]`, "false", "", false, false},
		{"no rule", `[]`, "false", "", false, false},
		{"a read refused", `[]`, "false", "gh: Resource not accessible by integration (HTTP 403)", false, true},
	} {
		_ = os.Remove(log)
		t.Setenv("RULES", c.rules)
		t.Setenv("ANSWER", c.answer)
		t.Setenv("RULES_ERR", c.fail)
		got, err := g.NativeQueue("main")
		calls, _ := os.ReadFile(log)
		if (err != nil) != c.errs || got != c.queue || !strings.Contains(string(calls), "rules/branches/main") {
			t.Errorf("%s: %v, %v; want %v, error %v; calls:\n%s", c.name, got, err, c.queue, c.errs, calls)
		}
		for _, l := range strings.Split(strings.TrimSpace(string(calls)), "\n") {
			if !strings.Contains(l, "rules/branches/main") {
				t.Errorf("%s: a call other than rules/branches/main: %s", c.name, l)
			}
		}
	}
}
