package developer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/intent"
	"github.com/JN0V/workline/internal/kit/devmark"
	"github.com/JN0V/workline/internal/kit/verdict"
)

// roundAnswering runs the review round 2 of issue 3, its Asked one code
// finding, its agent answering with the closing notes given and no
// change of the code. It says the intentions the round wrote, the pull
// request's description it wrote, and the record it left.
func roundAnswering(t *testing.T, b Bounds, notes ...string) (out []intent.Intention, description string, after devmark.Act) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n", "tests/test_mul.sh": "#!/bin/sh\necho ok\n"})
	before := devmark.Act{Act: "code", Issue: 3, Round: 1}
	r := round{MR: 5, Branch: "workline/developer/3", At: "HEAD", Record: before,
		Asked: []devmark.Asked{{Key: "correctness|src/lib.go|wrong", Lens: "correctness", Where: "src/lib.go:1", Holds: "blocks", Text: "wrong"}}}
	b.Issue = 3
	b.Scope = []string{"src/lib.go"}
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, v := range map[string]any{roundFile: r, boundsFile: b} {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, "in", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var said []intent.Intention
	for _, n := range notes {
		said = append(said, intent.Intention{Kind: "note", Value: n})
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), said); err != nil {
		t.Fatal(err)
	}
	if code := reviewPost(runDir, repo, Settings{Rounds: 3}); code != 0 {
		t.Fatalf("reviewPost exited %d", code)
	}
	if v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml")); err != nil || v.Status != verdict.Pass {
		t.Fatalf("the round's verdict: %+v, %v", v, err)
	}
	out, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml")); err == nil {
		description = string(data)
	}
	after = before
	for _, in := range out {
		m, ok := in.Value.(map[string]any)
		if !ok || in.Kind != "comment" || m["sticky"] != devmark.RecordKey {
			continue
		}
		body, _ := m["body"].(string)
		a, read := devmark.ReadAct(body)
		if !read {
			t.Fatalf("the record the round wrote does not read:\n%s", body)
		}
		after = a
	}
	return out, description, after
}

// spoken is every text an intention holds, its values' strings, a line
// each.
func spoken(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []any:
		var parts []string
		for _, e := range x {
			parts = append(parts, spoken(e))
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			parts = append(parts, spoken(x[k]))
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// A frozen test goes to the tester
// Given an ask that needs a change to the tester's frozen test,
// When the developer's round ends,
// Then the tester is asked on the pull request with the change wanted,
// and the developer's part goes on.
func TestAskOnAFrozenTestGoesToTheTester(t *testing.T) {
	ask := "Not done: the frozen test `tests/test_mul.sh` must also check a product of zero; I may not change it."
	b := Bounds{Draft: 7, Head: "HEAD", Frozen: map[string]int{"tests/test_mul.sh": 3}}

	out, _, after := roundAnswering(t, b, ask)

	asked := false
	for _, in := range out {
		m, ok := in.Value.(map[string]any)
		if in.Kind == "comment" && ok && fmt.Sprint(m["merge-request"]) == "7" && strings.Contains(spoken(in.Value), "a product of zero") {
			asked = true
		}
	}
	if !asked {
		t.Errorf("no comment on the tester's Draft !7 carries the change wanted; the round wrote %d intentions", len(out))
	}
	if after.Round != 2 {
		t.Errorf("the record after the round: round %d, want 2: the developer's part goes on", after.Round)
	}
}

// An issue goes to the product owner
// Given an ask to open a follow-up issue,
// When the round ends,
// Then the product owner opens it (or says why not) and it is linked on
// the pull request.
func TestAskForAFollowUpIssueGoesToTheProductOwner(t *testing.T) {
	ask := "Not done: open a follow-up issue to cache the parsed config."

	out, _, _ := roundAnswering(t, Bounds{}, ask)

	asked := false
	for _, in := range out {
		text := spoken(in.Value)
		if in.Kind == "comment" && strings.Contains(text, "cache the parsed config") && strings.Contains(strings.ToLower(text), "product owner") {
			asked = true
		}
	}
	if !asked {
		t.Errorf("nothing the round wrote asks the product owner for the follow-up issue; it wrote %d intentions", len(out))
	}
}

// The rest goes to a person, called
// Given closing words "port this to `.github/`",
// When the round ends,
// Then the person is called once with that ask, and the pull request
// says it waits for it.
func TestAskTheDeveloperCannotDoCallsAPersonOnce(t *testing.T) {
	ask := "port this to `.github/`"

	out, description, _ := roundAnswering(t, Bounds{}, "Not done: "+ask)

	calls, all := 0, description
	for _, in := range out {
		text := spoken(in.Value)
		all += "\n" + text
		if in.Kind != "comment" || !strings.Contains(text, ask) {
			continue
		}
		// A call is a comment of its own, never a sticky one edited in place.
		if m, ok := in.Value.(map[string]any); !ok || m["sticky"] == nil {
			calls++
		}
	}
	if calls != 1 {
		t.Errorf("the person is called %d times with %q, want once", calls, ask)
	}
	if !strings.Contains(strings.ToLower(all), "waits for") {
		t.Errorf("the pull request does not say it waits for the person:\n%s", all)
	}
}

// Nothing left silent
// Given an ask in the closing words that the round did not do,
// When the round ends,
// Then the pull request lists it under one of these three owners: tester,
// product owner, person. There is no fourth.
func TestAskNotDoneIsListedUnderAnOwner(t *testing.T) {
	ask := "rename the CI job"
	hidden := regexp.MustCompile(`(?s)<!--.*?-->`)

	out, _, _ := roundAnswering(t, Bounds{}, "Not done: "+ask)

	listed := false
	for _, in := range out {
		m, ok := in.Value.(map[string]any)
		if in.Kind != "comment" || !ok {
			continue
		}
		body, _ := m["body"].(string)
		lines := strings.Split(hidden.ReplaceAllString(body, ""), "\n")
		for i, line := range lines {
			if !strings.Contains(line, ask) {
				continue
			}
			// Under its owner: its own line names it, or the line heading the
			// list it is an item of does.
			near := strings.ToLower(line)
			j := i - 1
			for j >= 0 && (strings.TrimSpace(lines[j]) == "" || strings.HasPrefix(strings.TrimSpace(lines[j]), "- ")) {
				j--
			}
			if j >= 0 {
				near += "\n" + strings.ToLower(lines[j])
			}
			for _, owner := range []string{"tester", "product owner", "person"} {
				if strings.Contains(near, owner) {
					listed = true
				}
			}
		}
	}
	if !listed {
		t.Errorf("the ask %q is listed under none of the tester, the product owner, a person", ask)
	}
}
