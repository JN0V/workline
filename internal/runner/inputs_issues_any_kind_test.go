package runner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner/role"
)

// issuesTask is what a role declaring `issues` is given, on the run's env.
func issuesTask(t *testing.T, env []string) (string, []string) {
	t.Helper()
	out, cuts, err := readInputs(&role.Role{Inputs: []string{"issues"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	return out, cutLines(cuts)
}

// cutLines are cuts as the run's verdict says them.
func cutLines(cuts []cut) []string {
	var out []string
	for _, c := range cuts {
		out = append(out, c.String())
	}
	return out
}

// issueLinesOf is the lines of a task that list an issue: `- #<n> ...`.
func issueLinesOf(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "- #") {
			lines = append(lines, l)
		}
	}
	return lines
}

// Non-bug seen
// Given an open issue labelled `enhancement` on a loop,
// When a role declaring `issues` runs and finds that loop,
// Then its task lists that issue and the role comments on it rather than opening another.
func TestInputsIssuesNonBugSeen(t *testing.T) {
	env, _ := lineInputsEnv(t, forge.FakeState{Issues: []forge.FakeItem{
		{ID: 8, Title: "Loop wants a retry", Labels: []string{"enhancement"}, Comments: []forge.FakeComment{}},
		{ID: 9, Title: "Loop wants a retry, closed", Labels: []string{"enhancement"}, Closed: true, Comments: []forge.FakeComment{}},
		{ID: 10, Title: "Loop docs stale", Labels: []string{"docs"}, Comments: []forge.FakeComment{}},
		{ID: 11, Title: "Loop unlabelled", Labels: []string{}, Comments: []forge.FakeComment{}},
		{ID: 12, Title: "Loop two labels", Labels: []string{"question", "help wanted"}, Comments: []forge.FakeComment{}},
	}})
	out, _ := issuesTask(t, env)
	lineOf := func(title string) string {
		for _, l := range issueLinesOf(out) {
			if strings.Contains(l, title) {
				return l
			}
		}
		return ""
	}
	line := lineOf("Loop wants a retry")
	if line == "" {
		t.Fatalf("the task lacks the open enhancement issue: %q", out)
	}
	for _, want := range []string{"#8", "enhancement"} {
		if !strings.Contains(line, want) {
			t.Errorf("the issue's line lacks %q: %q", want, line)
		}
	}
	// Of any kind: a label other than enhancement, no label at all, two
	// labels none of them bug.
	for _, c := range []struct{ title, id string }{
		{"Loop docs stale", "#10"},
		{"Loop unlabelled", "#11"},
		{"Loop two labels", "#12"},
	} {
		if l := lineOf(c.title); l == "" || !strings.Contains(l, c.id) {
			t.Errorf("the task lacks the open issue %q (%s): %q", c.title, c.id, out)
		}
	}
	if strings.Contains(out, "closed") {
		t.Errorf("the task holds a closed issue: %q", out)
	}
}

// Bug still seen
// Given an open issue labelled `bug`,
// When a role declaring `issues` runs,
// Then its task still lists it.
func TestInputsIssuesBugStillSeen(t *testing.T) {
	env, _ := lineInputsEnv(t, forge.FakeState{Issues: []forge.FakeItem{
		bugIssue(17, "Crash on save"),
		{ID: 18, Title: "Loop wants a retry", Labels: []string{"enhancement"}, Comments: []forge.FakeComment{}},
	}})
	out, _ := issuesTask(t, env)
	line := ""
	for _, l := range issueLinesOf(out) {
		if strings.Contains(l, "Crash on save") {
			line = l
		}
	}
	if line == "" || !strings.Contains(line, "#17") || !strings.Contains(line, "bug") {
		t.Errorf("the task lacks the open bug issue's line: %q", out)
	}
}

// Cut said
// Given more open issues than the input's cap,
// When the role runs,
// Then the cut is said in its task, never hidden.
func TestInputsIssuesCutSaid(t *testing.T) {
	var many []forge.FakeItem
	for i := 1; i <= 50; i++ {
		many = append(many, forge.FakeItem{
			ID:       i,
			Title:    fmt.Sprintf("capissue %02d %s", i, strings.Repeat("x", 60)),
			Labels:   []string{"enhancement"},
			Comments: []forge.FakeComment{},
		})
	}
	env, _ := lineInputsEnv(t, forge.FakeState{Issues: many})
	out, cuts := issuesTask(t, env)
	m := regexp.MustCompile(`issues cut from (\d+) to (\d+) bytes`).FindStringSubmatch(strings.Join(cuts, "\n"))
	if m == nil {
		t.Fatalf("the cut is not said as `issues cut from N to M bytes`: %v; task: %q", cuts, out)
	}
	before, _ := strconv.Atoi(m[1])
	after, _ := strconv.Atoi(m[2])
	if after > 3000 || after <= 2900 || before <= 3000 {
		t.Errorf("cut from %d to %d bytes: want the text cut to just under 3000", before, after)
	}
	if !strings.Contains(out, "\n\n[cut]\n") {
		t.Errorf("the task does not end its issues on a whole line, then [cut]: %q", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "capissue") && !strings.Contains(l, strings.Repeat("x", 60)) {
			t.Errorf("a line of the task is cut through: %q", l)
		}
	}
}

// Any forge
// Given the same open issues on GitHub, on GitLab and on a local forge,
// When the role runs,
// Then its task lists the same issues.
func TestInputsIssuesOnAnyForge(t *testing.T) {
	type found struct {
		id     int
		title  string
		labels []string
	}
	issues := []found{
		{1, "Crash on save", []string{"bug"}},
		{2, "Loop wants a retry", []string{"enhancement"}},
		{3, "Docs page stale", []string{"docs"}},
		{4, "Unlabelled thing", nil},
		{5, "Two labels no bug", []string{"question", "help wanted"}},
	}
	quoted := func(f found) string {
		if len(f.labels) == 0 {
			return ""
		}
		return fmt.Sprintf(`"%s"`, strings.Join(f.labels, `","`))
	}

	// The reference: the simulated forge.
	var items []forge.FakeItem
	for _, is := range issues {
		items = append(items, forge.FakeItem{ID: is.id, Title: is.title, Labels: is.labels, Comments: []forge.FakeComment{}})
	}
	env, _ := lineInputsEnv(t, forge.FakeState{Issues: items})
	repo := envValue(env, "WORKLINE_REPO")
	out, _ := issuesTask(t, env)
	want := issueLinesOf(out)
	if len(want) != len(issues) {
		t.Fatalf("the simulated forge's task lists %d issues, want all %d open issues: %q", len(want), len(issues), out)
	}
	check := func(name, task string) {
		t.Helper()
		got := issueLinesOf(task)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: the task lists\n%s\nwant the same issues as the simulated forge's:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	// GitHub: a gh answering the listing as the jq of the call would shape
	// it: every open issue to a call with no label asked, only the bug
	// issues to the label bug, none to any other label.
	var ghAll, ghBug []string
	for _, is := range issues {
		l := "'" + fmt.Sprintf(`{"id":%d,"title":"%s","labels":[%s]}`, is.id, is.title, quoted(is)) + "'"
		ghAll = append(ghAll, l)
		if slices.Contains(is.labels, "bug") {
			ghBug = append(ghBug, l)
		}
	}
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n*labels=bug*) printf '%s\\n' " + strings.Join(ghBug, " ") +
		" ;;\n*labels=*) ;;\n*issues*) printf '%s\\n' " + strings.Join(ghAll, " ") + " ;;\n*) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, _ = issuesTask(t, []string{"WORKLINE_REPO=" + repo, "WORKLINE_FORGE=github"})
	check("GitHub", out)

	// GitLab: a server answering the project's issues: every open one to a
	// call with no label asked, only the bug ones to the label bug, none to
	// any other label; an empty list to any other call.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.EscapedPath(), "/issues") {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		asked := r.URL.Query().Get("labels")
		var parts []string
		for _, is := range issues {
			if asked != "" && (asked != "bug" || !slices.Contains(is.labels, "bug")) {
				continue
			}
			parts = append(parts, fmt.Sprintf(`{"iid":%d,"title":"%s","labels":[%s],"state":"opened","author":{"username":"a"}}`, is.id, is.title, quoted(is)))
		}
		_, _ = w.Write([]byte("[" + strings.Join(parts, ",") + "]"))
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	out, _ = issuesTask(t, []string{"WORKLINE_REPO=" + repo, "WORKLINE_FORGE=gitlab"})
	check("GitLab", out)

	// The local forge, kept in the clone (its writes are refused in CI).
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	local := &forge.Local{Repo: repo}
	for _, is := range issues {
		if _, err := local.Open(is.title, "body", is.labels); err != nil {
			t.Fatal(err)
		}
	}
	out, _ = issuesTask(t, []string{"WORKLINE_REPO=" + repo, "WORKLINE_FORGE=local"})
	check("the local forge", out)
}
