package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// tickBeat runs `workline tick` on a temporary repository and returns what
// the beat printed on stdout and on stderr. With no spec, the forge is a
// simulated one holding ten Ready issues and the job token's budget as
// given (none when nil); else the spec is the forge's name (GitHub, its gh
// a stub on PATH).
func tickBeat(t *testing.T, budget *forge.FakeBudget, spec string) (stdout, stderr string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	if spec == "" {
		var s forge.FakeState
		for i := 1; i <= 10; i++ {
			s.Issues = append(s.Issues, forge.FakeItem{ID: i, Title: "x", Labels: []string{"workline:ready"}})
		}
		s.Budget = budget
		data, _ := json.Marshal(s)
		path := filepath.Join(t.TempDir(), "forge.json")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		spec = "fake:" + path
	}
	var code int
	stderr, _ = captureStderr(t, func() int {
		stdout, code = captureStdout(t, func() int {
			return dispatch([]string{"tick", "--repo", repo, "--forge", spec})
		})
		return code
	})
	if code != 0 {
		t.Fatalf("workline tick: exit %d, stderr %q", code, stderr)
	}
	return stdout, stderr
}

// quotaLineOf is the line of the beat's stderr that says the job token's
// quota: the one naming all of want, but not a held job's line, nor the
// line counting the GitHub calls.
func quotaLineOf(stderr string, want ...string) string {
	for _, l := range strings.Split(stderr, "\n") {
		if strings.Contains(l, "held: the job token has") || strings.Contains(l, "GitHub calls") {
			continue
		}
		ok := strings.Contains(strings.ToLower(l), "quota")
		for _, w := range want {
			ok = ok && strings.Contains(l, w)
		}
		if ok {
			return l
		}
	}
	return ""
}

// Both said
//
// Given the forge says the job token's calls left and its reset,
// When a beat runs,
// Then its log says the calls left, the limit and the reset time.
func TestBeatSaysTheQuotaLeftAndItsReset(t *testing.T) {
	before := time.Now()
	_, stderr := tickBeat(t, &forge.FakeBudget{Resource: "core", Remaining: 4120, Limit: 5000, ResetIn: 3600}, "")
	after := time.Now()
	line := quotaLineOf(stderr, "4120", "5000")
	if line == "" {
		t.Fatalf("no line saying the quota's 4120 calls left of 5000; stderr %q", stderr)
	}
	m := regexp.MustCompile(`(\d{4}-\d{2}-\d{2})[ T](\d{2}:\d{2})`).FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("quota line %q says no reset time (want a UTC date and time)", line)
	}
	reset, err := time.Parse("2006-01-02 15:04", m[1]+" "+m[2])
	if err != nil {
		t.Fatal(err)
	}
	if reset.Before(before.Add(time.Hour).Truncate(time.Minute)) || reset.After(after.Add(time.Hour)) {
		t.Errorf("quota line %q: reset %s, want an hour from now (%s to %s)", line, reset, before, after)
	}
}

// Nothing said
//
// Given the forge says neither,
// When a beat runs,
// Then its log says the quota is unknown, and the beat lists what is due as usual.
func TestBeatSaysTheQuotaUnknown(t *testing.T) {
	stdout, stderr := tickBeat(t, nil, "")
	if quotaLineOf(stderr, "unknown") == "" {
		t.Errorf("no line saying the quota is unknown; stderr %q", stderr)
	}
	if !strings.Contains(stdout, "reconcile") {
		t.Errorf("the beat lists %q, want the reconcile due as usual", stdout)
	}
}

// One reading
//
// Given the job token under 30% left,
// When a beat holds a heavy timed job,
// Then the calls left in the hold's line and in the beat's quota line are the same.
//
// The gh stub answers rate_limit with one call less left at each read and
// counts the reads: the two lines must carry the first reading's number,
// and the beat must read once. Over 30% left, no job is held, and the
// quota line is there all the same.
func TestBeatQuotaLineAndHoldShareOneReading(t *testing.T) {
	stub := "#!/bin/sh\n" + `case "$*" in
*rate_limit*)
	echo x >> "$QUOTA_READS"
	n=$(wc -l < "$QUOTA_READS")
	echo "{\"resource\":\"core\",\"remaining\":$((QUOTA_FIRST - n + 1)),\"limit\":1000,\"reset\":1793539440}"
	;;
esac
`
	for _, c := range []struct {
		name string
		left int
		held bool
	}{{"under 30%", 250, true}, {"over 30%", 900, false}} {
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
		reads := filepath.Join(t.TempDir(), "reads")
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("QUOTA_READS", reads)
		t.Setenv("QUOTA_FIRST", strconv.Itoa(c.left))
		_, stderr := tickBeat(t, nil, "github")
		data, _ := os.ReadFile(reads)
		if count := strings.Count(string(data), "\n"); count != 1 {
			t.Errorf("%s: rate_limit read %d times in one beat, want once", c.name, count)
		}
		n := strconv.Itoa(c.left)
		if line := quotaLineOf(stderr); !regexp.MustCompile(`\b`+n+`\b`).MatchString(line) {
			t.Errorf("%s: quota line %q does not say %s calls left; stderr %q", c.name, line, n, stderr)
		}
		hold := regexp.MustCompile(`held: the job token has (\d+) of its`).FindStringSubmatch(stderr)
		switch {
		case c.held && (hold == nil || hold[1] != n):
			t.Errorf("%s: hold line says %v, want %s calls left; stderr %q", c.name, hold, n, stderr)
		case !c.held && hold != nil:
			t.Errorf("%s: a job held with %s of 1000 left: %q", c.name, n, stderr)
		}
	}
}

// The docs match
//
// Given a person reading how a beat reports the quota,
// When they read the tick's page,
// Then it shows the line the beat prints, as printed.
func TestTickPageShowsTheQuotaLineAsPrinted(t *testing.T) {
	_, stderr := tickBeat(t, &forge.FakeBudget{Resource: "core", Remaining: 4120, Limit: 5000, ResetIn: 3600}, "")
	printed := quotaLineOf(stderr, "4120")
	if printed == "" {
		t.Fatalf("the beat prints no quota line; stderr %q", stderr)
	}
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "tick.md"))
	if err != nil {
		t.Fatal(err)
	}
	digits := regexp.MustCompile(`\d+`)
	shape := digits.ReplaceAllString(strings.TrimSpace(printed), "#")
	for _, l := range strings.Split(string(page), "\n") {
		if strings.Contains(digits.ReplaceAllString(l, "#"), shape) {
			return
		}
	}
	t.Errorf("docs/tick.md shows no line shaped as the printed %q", printed)
}
