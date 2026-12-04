package forge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A head's checks summed up, workline's own statuses left out: a verdict
// kept failing, or a yes not given, is no check of the change (ADR-0042).
func TestSumChecks(t *testing.T) {
	for _, c := range []struct {
		name string
		all  []checkContext
		want string
	}{
		{"none", nil, ""},
		{"green", []checkContext{{Type: "CheckRun", Status: "COMPLETED", Conclusion: "SUCCESS"}, {Type: "StatusContext", Context: "ci", State: "SUCCESS"}}, "success"},
		{"one runs", []checkContext{{Type: "CheckRun", Status: "COMPLETED", Conclusion: "SUCCESS"}, {Type: "CheckRun", Status: "IN_PROGRESS"}}, "pending"},
		{"one failed", []checkContext{{Type: "CheckRun", Status: "IN_PROGRESS"}, {Type: "CheckRun", Status: "COMPLETED", Conclusion: "FAILURE"}}, "failure"},
		{"workline's own left out", []checkContext{{Type: "CheckRun", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Type: "StatusContext", Context: VerdictStatus, State: "FAILURE"}, {Type: "StatusContext", Context: Accepted, State: "FAILURE"}}, "success"},
		{"cancelled beside a pass", []checkContext{{Type: "CheckRun", Name: "follow", Status: "COMPLETED", Conclusion: "CANCELLED"},
			{Type: "CheckRun", Name: "follow", Status: "COMPLETED", Conclusion: "SUCCESS"}}, "success"},
		{"cancelled beside a newer run", []checkContext{{Type: "CheckRun", Name: "judge", Status: "COMPLETED", Conclusion: "CANCELLED"},
			{Type: "CheckRun", Name: "judge", Status: "IN_PROGRESS"}}, "pending"},
		{"only cancelled", []checkContext{{Type: "CheckRun", Name: "judge", Status: "COMPLETED", Conclusion: "CANCELLED"},
			{Type: "CheckRun", Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"}}, "pending"},
		// #2122: the line's own run, cancelled, is no check of the change.
		{"own follow only cancelled", []checkContext{{Type: "CheckRun", Name: "follow", Status: "COMPLETED", Conclusion: "CANCELLED"},
			{Type: "CheckRun", Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"}}, "success"},
		// #2195: the line's own follow failed is no check of the change; the
		// change's own failed check still is, and a job named follow of
		// another workflow too.
		{"own follow failed", []checkContext{wf(checkContext{Type: "CheckRun", Name: "follow", Status: "COMPLETED", Conclusion: "FAILURE"}, "workline merge"),
			{Type: "CheckRun", Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"}}, "success"},
		{"own follow failed beside a red test", []checkContext{wf(checkContext{Type: "CheckRun", Name: "follow", Status: "COMPLETED", Conclusion: "FAILURE"}, "workline apply"),
			{Type: "CheckRun", Name: "test", Status: "COMPLETED", Conclusion: "FAILURE"}}, "failure"},
		{"another workflow's follow failed", []checkContext{wf(checkContext{Type: "CheckRun", Name: "follow", Status: "COMPLETED", Conclusion: "FAILURE"}, "deploy"),
			{Type: "CheckRun", Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"}}, "failure"},
		{"own follow green, re-run failed", []checkContext{wf(checkContext{Type: "CheckRun", Name: "follow", ID: 7, Status: "COMPLETED", Conclusion: "SUCCESS"}, "workline merge"),
			wf(checkContext{Type: "CheckRun", Name: "follow", ID: 9, Status: "COMPLETED", Conclusion: "FAILURE"}, "workline merge")}, ""},
		{"cancelled beside a failure", []checkContext{{Type: "CheckRun", Name: "test", Status: "COMPLETED", Conclusion: "CANCELLED"},
			{Type: "CheckRun", Name: "test", Status: "COMPLETED", Conclusion: "FAILURE"}}, "failure"},
		// #1031: each check by its latest run, GitHub's ids telling which,
		// whatever order the rollup lists them in.
		{"failed, re-run green", []checkContext{{Type: "CheckRun", Name: "follow", ID: 9, Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Type: "CheckRun", Name: "follow", ID: 7, Status: "COMPLETED", Conclusion: "FAILURE"}}, "success"},
		{"green, re-run failed", []checkContext{{Type: "CheckRun", Name: "test", ID: 9, Status: "COMPLETED", Conclusion: "FAILURE"},
			{Type: "CheckRun", Name: "test", ID: 7, Status: "COMPLETED", Conclusion: "SUCCESS"}}, "failure"},
		{"failed, re-run running", []checkContext{{Type: "CheckRun", Name: "test", ID: 7, Status: "COMPLETED", Conclusion: "FAILURE"},
			{Type: "CheckRun", Name: "test", ID: 9, Status: "QUEUED"}}, "pending"},
		{"failed, cancelled, re-run green", []checkContext{{Type: "CheckRun", Name: "follow", ID: 5, Status: "COMPLETED", Conclusion: "FAILURE"},
			{Type: "CheckRun", Name: "follow", ID: 9, Status: "COMPLETED", Conclusion: "CANCELLED"},
			{Type: "CheckRun", Name: "follow", ID: 7, Status: "COMPLETED", Conclusion: "SUCCESS"}}, "success"},
	} {
		if got := sumChecks(c.all); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// wf names the workflow that ran a check run.
func wf(c checkContext, workflow string) checkContext {
	c.Suite.Run = &struct {
		Workflow struct {
			Name string `json:"name"`
		} `json:"workflow"`
	}{}
	c.Suite.Run.Workflow.Name = workflow
	return c
}

// An error GitHub's GraphQL API answered, as gh prints it today, is the
// forge's refusal (#2195); a failure of the call is not.
func TestGraphQLRefusal(t *testing.T) {
	for _, c := range []struct {
		name    string
		call    ghCall
		refused bool
	}{
		{"auto-merge not allowed", ghCall{msg: "gh: Auto merge is not allowed for this repository", failed: true, code: 200}, true},
		{"older gh", ghCall{msg: "GraphQL: Pull request is in clean status (enablePullRequestAutoMerge)", failed: true}, true},
		{"rate limited", ghCall{msg: "gh: API rate limit exceeded for installation", failed: true, code: 200}, false},
		{"server error", ghCall{msg: "gh: Something went wrong (HTTP 502)", failed: true, code: 502}, false},
		{"transport", ghCall{msg: "Post \"https://api.github.com/graphql\": dial tcp: i/o timeout", failed: true}, false},
	} {
		err := graphqlRefusal(c.call.err("gh", "api", ""))
		if refusal(err) != c.refused {
			t.Errorf("%s: %v, refused %v, want %v", c.name, err, refusal(err), c.refused)
		}
		if !strings.Contains(err.Error(), strings.TrimPrefix(c.call.msg, "gh: ")) {
			t.Errorf("%s: %q does not say what gh said", c.name, err)
		}
	}
}

// A cancelled run is no result (#377), read on GitHub's own answers of
// 2026-10-14: #366's head 67195fb, its `follow` only cancelled — the
// forge cancelled the runs a newer label's replaced —, reads as green (#2122;
// pending before), never red; #349's head, `follow` cancelled beside two that passed,
// reads as green.
func TestSumChecksLive(t *testing.T) {
	for _, c := range []struct{ head, nodes, want string }{
		{"67195fb", `[{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"CANCELLED"},
			{"__typename":"CheckRun","name":"test","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"CheckRun","name":"judge","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"CheckRun","name":"findings","status":"COMPLETED","conclusion":"SKIPPED"},
			{"__typename":"CheckRun","name":"workline","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"StatusContext","context":"workline/verdict","state":"SUCCESS"}]`, "success"}, // #2122: was pending
		{"5261d7f", `[{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"CANCELLED"},
			{"__typename":"CheckRun","name":"test","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"CheckRun","name":"judge","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"CheckRun","name":"findings","status":"COMPLETED","conclusion":"SKIPPED"},
			{"__typename":"CheckRun","name":"workline","status":"COMPLETED","conclusion":"SUCCESS"},
			{"__typename":"StatusContext","context":"workline/accepted","state":"SUCCESS"},
			{"__typename":"StatusContext","context":"workline/verdict","state":"SUCCESS"}]`, "success"},
		// #1031, read on 2026-11-04: #1025's head, a `follow` failed on a
		// GitHub 502 and re-run green, listed first: green.
		{"f286b2f", `[{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"FAILURE","databaseId":126541559775},
			{"__typename":"CheckRun","name":"gates","status":"COMPLETED","conclusion":"CANCELLED","databaseId":126536090186},
			{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"CANCELLED","databaseId":126549614317},
			{"__typename":"CheckRun","name":"warn","status":"COMPLETED","conclusion":"CANCELLED","databaseId":126536087805},
			{"__typename":"CheckRun","name":"workline bounds","status":"COMPLETED","conclusion":"SKIPPED","databaseId":126536133421},
			{"__typename":"CheckRun","name":"test","status":"COMPLETED","conclusion":"SUCCESS","databaseId":126536087073},
			{"__typename":"CheckRun","name":"gates","status":"COMPLETED","conclusion":"SUCCESS","databaseId":126536405282},
			{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"SUCCESS","databaseId":126549644484},
			{"__typename":"CheckRun","name":"follow","status":"COMPLETED","conclusion":"SUCCESS","databaseId":126557526125},
			{"__typename":"CheckRun","name":"warn","status":"COMPLETED","conclusion":"SUCCESS","databaseId":126536716167},
			{"__typename":"CheckRun","name":"judge","status":"COMPLETED","conclusion":"CANCELLED","databaseId":126536404963},
			{"__typename":"CheckRun","name":"judge","status":"COMPLETED","conclusion":"SUCCESS","databaseId":126536741629},
			{"__typename":"CheckRun","name":"workline","status":"COMPLETED","conclusion":"SUCCESS","databaseId":126537357293},
			{"__typename":"StatusContext","context":"workline/accepted","state":"SUCCESS"},
			{"__typename":"StatusContext","context":"workline/verdict","state":"SUCCESS"}]`, "success"},
	} {
		var nodes []checkContext
		if err := json.Unmarshal([]byte(c.nodes), &nodes); err != nil {
			t.Fatal(err)
		}
		if got := sumChecks(nodes); got != c.want {
			t.Errorf("%s: %q, want %q", c.head, got, c.want)
		}
	}
}

// The base holds a yes only when it requires workline/accepted from the
// App itself: unpinned, or the App unknown, any token setting statuses
// could give a yes (ADR-0042).
func TestGitHubGuarded(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n*rules/branches*) printf '%s\\n' \"$RULES\" ;;\n*) ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	g := &github{repo: t.TempDir()}
	for _, c := range []struct {
		rules, app, want string
	}{
		{`{"context":"workline/accepted","app":"12"}`, "12", ""},
		{`{"context":"workline/accepted","app":""}`, "12", "from any source"},
		{`{"context":"workline/accepted","app":"12"}`, "", "id is not known"},
		{`{"context":"workline/accepted","app":"99"}`, "12", "from another app"},
		{`{"context":"test","app":""}`, "12", "does not require the status workline/accepted"},
	} {
		t.Setenv("RULES", c.rules)
		t.Setenv("WORKLINE_APP_ID", c.app)
		why, err := g.Guarded("main")
		if err != nil || (c.want == "") != (why == "") || !strings.Contains(why, c.want) {
			t.Errorf("rules %s: %q, %v; want %q", c.rules, why, err, c.want)
		}
	}
}

// Who may bypass the default branch is read from each ruleset on it,
// once each though GitHub lists it a rule (ADR-0068 §6).
func TestGitHubBypass(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$*\" in\n" +
		"*rules/branches/main*) printf '7\\n7\\n8\\n' ;;\n" +
		"*rulesets/7*) echo '{\"id\":7,\"name\":\"main\",\"url\":\"https://github.com/o/r/rules/7\",\"can-bypass\":\"never\"}' ;;\n" +
		"*rulesets/8*) echo '{\"id\":8,\"name\":\"tags\",\"url\":\"\",\"can-bypass\":\"pull_requests_only\"}' ;;\n" +
		"*default_branch*) echo main ;;\n*) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	branch, sets, err := (&github{repo: t.TempDir()}).Bypass("")
	calls, _ := os.ReadFile(log)
	if err != nil || branch != "main" || len(sets) != 2 || sets[0].CanBypass != "never" || sets[1].ID != 8 || sets[1].CanBypass != "pull_requests_only" ||
		strings.Count(string(calls), "rulesets/7") != 1 {
		t.Errorf("%q %+v, %v; calls:\n%s", branch, sets, err, calls)
	}
}

// A merge queue's group takes the yes the head queued holds (ADR-0050):
// the App's own status on it, the newest first; one set by anyone else is
// filtered out by the query, as GitHub's own filter would.
func TestGitHubAcceptedOn(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$*\" in\n*commits/c0ffee/statuses*) printf '%s\\n' \"$STATUSES\" ;;\n*) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WORKLINE_APP", "workline-app")
	g := &github{repo: t.TempDir()}
	for _, c := range []struct {
		statuses string
		yes      bool
		why      string
	}{
		{`{"state":"success","description":"accepted by dana"}`, true, ""},
		{"{\"state\":\"failure\",\"description\":\"pushed after the yes\"}\n{\"state\":\"success\",\"description\":\"accepted by dana\"}", false, "pushed after the yes"},
		{"", false, ""},
	} {
		os.Remove(log)
		t.Setenv("STATUSES", c.statuses)
		yes, why, err := g.AcceptedOn("c0ffee")
		calls, _ := os.ReadFile(log)
		if err != nil || yes != c.yes || why != c.why || !strings.Contains(string(calls), `"workline/accepted" and .creator.login == "workline-app[bot]"`) {
			t.Errorf("statuses %q: %v %q, %v; want %v %q; calls:\n%s", c.statuses, yes, why, err, c.yes, c.why, calls)
		}
	}
}

// GitHub turns no auto-merge on for a pull request it could merge now, a
// check it does not require still running ("unstable status", as on
// workline#341): it is merged at once, at the head checked.
func TestGitHubAutoMergeMergesWhatItCouldMergeNow(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$*\" in\n" +
		"*enablePullRequestAutoMerge*) echo \"gh: Pull request Pull request is in $STATE status\" >&2; exit 1 ;;\n" +
		"*squashMergeAllowed*) printf '%s\\n' '{\"data\":{\"repository\":{\"squashMergeAllowed\":true,\"viewerDefaultMergeMethod\":\"SQUASH\",\"pullRequest\":{\"id\":\"PR_1\"}}}}' ;;\n" +
		"*) ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	g := &github{repo: t.TempDir()}
	for _, state := range []string{"clean", "unstable", "has_hooks"} {
		os.Remove(log)
		t.Setenv("STATE", state)
		merged, err := g.AutoMerge(MergeRequest{ID: 341}, "abc123", true)
		calls, _ := os.ReadFile(log)
		if err != nil || !merged || !strings.Contains(string(calls), "pulls/341/merge") || !strings.Contains(string(calls), "sha=abc123") {
			t.Errorf("%s status: merged %v, %v; calls:\n%s", state, merged, err, calls)
		}
	}
	t.Setenv("STATE", "blocked")
	os.Remove(log)
	if merged, err := g.AutoMerge(MergeRequest{ID: 341}, "abc123", true); merged || err == nil {
		t.Errorf("blocked status: merged %v, %v; want an error, no merge", merged, err)
	}
}

// A pull request GitHub says it would merge now (mergeStateStatus) is
// merged at once, at the head checked, no auto-merge asked: one whose
// auto-merge is on but whose event GitHub missed never merges otherwise
// (#993). One still blocked gets auto-merge, as before.
func TestGitHubAutoMergeMergesWhatItSaysItWouldMerge(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$*\" in\n" +
		"*enablePullRequestAutoMerge*) ;;\n" +
		"*squashMergeAllowed*) printf '{\"data\":{\"repository\":{\"squashMergeAllowed\":true,\"viewerDefaultMergeMethod\":\"SQUASH\",\"pullRequest\":{\"id\":\"PR_1\",\"mergeStateStatus\":\"%s\"}}}}\\n' \"$STATE\" ;;\n" +
		"*) ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	g := &github{repo: t.TempDir()}
	for _, c := range []struct {
		state  string
		merged bool
	}{{"CLEAN", true}, {"UNSTABLE", true}, {"HAS_HOOKS", true}, {"BLOCKED", false}, {"BEHIND", false}, {"UNKNOWN", false}} {
		_ = os.Remove(log)
		t.Setenv("STATE", c.state)
		merged, err := g.AutoMerge(MergeRequest{ID: 985}, "abc123", true)
		calls, _ := os.ReadFile(log)
		direct := strings.Contains(string(calls), "pulls/985/merge") && strings.Contains(string(calls), "sha=abc123") && strings.Contains(string(calls), "merge_method=squash")
		asked := strings.Contains(string(calls), "enablePullRequestAutoMerge")
		if err != nil || merged != c.merged || direct != c.merged || asked == c.merged {
			t.Errorf("%s: merged %v, %v; want merged %v; calls:\n%s", c.state, merged, err, c.merged, calls)
		}
	}
}

// Guarded's read of rules/branches/<base> says whether the base runs a
// merge queue: NativeQueue takes it, with no call of its own; the next
// asks again (#2659).
func TestGitHubNativeQueueTakesGuardedsRead(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$*\" in\n*rules/branches*) printf '%s\\n' \"$RULES\" ;;\n*) ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WORKLINE_APP_ID", "12")
	t.Setenv("RULES", "{\"context\":\"workline/accepted\",\"app\":\"12\"}\n{\"queue\":true}")
	g := &github{repo: t.TempDir()}
	if why, err := g.Guarded("main"); err != nil || why != "" {
		t.Fatalf("Guarded: %q, %v", why, err)
	}
	before, _ := os.ReadFile(log)
	if q, err := g.NativeQueue("main"); err != nil || !q {
		t.Errorf("NativeQueue after Guarded: %v, %v; want a queue", q, err)
	}
	if after, _ := os.ReadFile(log); string(after) != string(before) {
		t.Errorf("NativeQueue called the forge again:\n%s", after[len(before):])
	}
	t.Setenv("RULES", `{"context":"workline/accepted","app":"12"}`)
	if _, err := g.Guarded("main"); err != nil {
		t.Fatal(err)
	}
	if q, err := g.NativeQueue("main"); err != nil || q {
		t.Errorf("NativeQueue, no merge_queue rule: %v, %v; want none", q, err)
	}
}
