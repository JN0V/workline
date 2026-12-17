package forge

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// main's tip as GitHub files it: the runs a push started count, with
// other apps' checks and the commit statuses; a schedule's, an issue's
// or a workflow_run's suite, filed under the default branch's tip, never
// does, nor workline's own status, nor a suite with no run (ADR-0051).
func TestGitHubTip(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n*graphql*) printf '%s\\n' \"$TIP\" ;;\n*) echo main ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	g := &github{repo: t.TempDir()}
	suite := func(event, name, status, conclusion string) string {
		run := `null`
		if event != "" {
			run = `{"event":"` + event + `"}`
		}
		return `{"workflowRun":` + run + `,"checkRuns":{"nodes":[{"__typename":"CheckRun","name":"` + name + `","status":"` + status + `","conclusion":"` + conclusion + `"}]}}`
	}
	tip := func(suites, statuses string) string {
		return `{"data":{"repository":{"ref":{"target":{"oid":"abc1234def","checkSuites":{"nodes":[` + suites +
			`,{"status":"QUEUED","conclusion":null,"app":{"slug":"workline-app"},"workflowRun":null,"checkRuns":{"nodes":[]}}]},"status":{"contexts":[` + statuses + `]}}}}}}`
	}
	for _, c := range []struct {
		name, tip, state string
		failing, pending []string
	}{
		{"green", tip(suite("push", "test", "COMPLETED", "SUCCESS"), ``), "success", nil, nil},
		{"a schedule's red run left out", tip(suite("push", "test", "COMPLETED", "SUCCESS")+","+suite("schedule", "gardening", "COMPLETED", "FAILURE")+","+suite("issues", "again", "IN_PROGRESS", ""), ``), "success", nil, nil},
		{"a push's red run", tip(suite("push", "test", "COMPLETED", "FAILURE")+","+suite("push", "workline", "COMPLETED", "SUCCESS"), ``), "failure", []string{"test"}, nil},
		{"another app's run, not done", tip(suite("", "ci/external", "IN_PROGRESS", ""), ``), "pending", nil, []string{"ci/external"}},
		{"a status red, workline's own left out", tip(suite("push", "test", "COMPLETED", "SUCCESS"), `{"__typename":"StatusContext","context":"ci/legacy","state":"FAILURE"},{"__typename":"StatusContext","context":"workline/accepted","state":"PENDING"}`), "failure", []string{"ci/legacy"}, nil},
		{"a push's run cancelled passed over", tip(suite("push", "follow", "COMPLETED", "CANCELLED")+","+suite("workflow_run", "follow", "COMPLETED", "SUCCESS")+","+suite("push", "test", "COMPLETED", "SUCCESS"), ``), "success", nil, nil},
		{"none", tip(suite("workflow_run", "workline apply", "COMPLETED", "SUCCESS"), ``), "", nil, nil},
		{"a workflow that could not start", tip(`{"status":"COMPLETED","conclusion":"FAILURE","app":{"slug":"github-actions"},"workflowRun":{"event":"push","workflow":{"name":".github/workflows/test.yml"}},"checkRuns":{"nodes":[]}}`+","+suite("push", "workline", "COMPLETED", "SUCCESS"), ``), "failure", []string{".github/workflows/test.yml"}, nil},
	} {
		t.Setenv("TIP", c.tip)
		got, err := g.Tip("")
		if err != nil || got.State != c.state || got.Branch != "main" || got.Commit != "abc1234def" ||
			!slices.Equal(got.Failing, c.failing) || !slices.Equal(got.Pending, c.pending) {
			t.Errorf("%s: %+v, %v; want %s, failing %v, pending %v", c.name, got, err, c.state, c.failing, c.pending)
		}
	}
}

// A commit's check suites past a page, and a suite's check runs past a
// page, are each read to their last page: a red run on a later page
// still makes the tip red, and the project's checks hold it.
func TestGitHubChecksPastAPage(t *testing.T) {
	bin := t.TempDir()
	green := func(from, to int) string {
		var b []string
		for i := from; i <= to; i++ {
			b = append(b, `{"__typename":"CheckRun","name":"t`+strconv.Itoa(i)+`","status":"COMPLETED","conclusion":"SUCCESS","databaseId":`+strconv.Itoa(i)+`}`)
		}
		return strings.Join(b, ",")
	}
	suite := func(id string, runs string, next bool) string {
		page := `{"hasNextPage":false}`
		if next {
			page = `{"hasNextPage":true,"endCursor":"r1"}`
		}
		return `{"id":"` + id + `","status":"COMPLETED","conclusion":"SUCCESS","workflowRun":{"event":"push","workflow":{"name":"ci"}},"checkRuns":{"pageInfo":` + page + `,"nodes":[` + runs + `]}}`
	}
	first := `{"pageInfo":{"hasNextPage":true,"endCursor":"s1"},"nodes":[` + suite("S1", green(1, 100), true) + `]}`
	second := `{"pageInfo":{"hasNextPage":false},"nodes":[` + suite("S2", green(201, 201), false) + `]}`
	more := `{"data":{"node":{"checkRuns":{"pageInfo":{"hasNextPage":false},"nodes":[` + green(101, 101) +
		`,{"__typename":"CheckRun","name":"late","status":"COMPLETED","conclusion":"FAILURE","databaseId":102}]}}}}`
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []struct{ name, wrap string }{
		{"tip", `{"data":{"repository":{"ref":{"target":{"oid":"abc","checkSuites":%s,"status":null}}}}}`},
		{"head", `{"data":{"repository":{"object":{"checkSuites":%s,"status":null}}}}`},
	} {
		write(q.name, fmt.Sprintf(q.wrap, first)+"\n"+fmt.Sprintf(q.wrap, second))
	}
	write("more", more)
	script := "#!/bin/sh\nd=" + bin + "\ncase \"$*\" in\n" +
		"*--paginate*CheckSuite*id=S1*endCursor=r1*) cat $d/more ;;\n" +
		"*--paginate*ref=refs/heads/main*) cat $d/tip ;;\n" +
		"*--paginate*oid=abc*) cat $d/head ;;\n" +
		"*) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	g := &github{repo: t.TempDir()}
	tip, err := g.Tip("main")
	if err != nil || tip.State != "failure" || !slices.Equal(tip.Failing, []string{"late"}) {
		t.Errorf("Tip = %+v, %v: want red, for the run past the suite's first page", tip, err)
	}
	checks, err := g.ProjectChecks("abc")
	if err != nil || len(checks) != 103 || checks[101].Name != "late" || checks[102].Name != "t201" {
		t.Errorf("ProjectChecks = %d checks, %v: want 103, the suite's past its page and the second page's suite", len(checks), err)
	}
}
