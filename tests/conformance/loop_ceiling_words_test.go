package conformance

import (
	"os"
	"strings"
	"testing"
)

// commentAbove is the run of `#` comment lines just above the first line
// holding marker, joined.
func commentAbove(t *testing.T, lines []string, marker string) string {
	t.Helper()
	for i, l := range lines {
		if !strings.Contains(l, marker) {
			continue
		}
		var block []string
		for j := i - 1; j >= 0 && strings.HasPrefix(strings.TrimSpace(lines[j]), "#"); j-- {
			block = append([]string{strings.TrimSpace(lines[j])}, block...)
		}
		return strings.Join(block, "\n")
	}
	t.Fatalf("the template has no line holding %q", marker)
	return ""
}

// The template states no local measure
// Given the loop template,
// When a user reads it,
// Then the ceiling line names the documented limit (1,000) and says how
// to see the real one in the loop's log, and neither ceiling comment
// states a measured 5,000.
func TestLoopTemplateStatesNoLocalMeasure(t *testing.T) {
	data, err := os.ReadFile("../../defaults/ci/github/workline-loop.yml")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	beat := commentAbove(t, lines, "BEAT_SECONDS: ${{")
	quota := commentAbove(t, lines, `sed 's/^/  /' "$RUNNER_TEMP/tick.err"`)
	for _, c := range []struct{ where, text string }{{"the beat's ceiling line", beat}, {"the quota's comment", quota}} {
		if strings.Contains(c.text, "5,000") {
			t.Errorf("%s states a measured 5,000:\n%s", c.where, c.text)
		}
	}
	if !strings.Contains(beat, "1,000") {
		t.Errorf("the beat's ceiling line does not name the documented limit, 1,000:\n%s", beat)
	}
	if !strings.Contains(beat, "log") {
		t.Errorf("the beat's ceiling line does not say to read the real limit in the loop's log:\n%s", beat)
	}
}
