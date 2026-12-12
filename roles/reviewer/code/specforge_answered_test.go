package reviewer

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// specRound is one read of issue 1's spec as the line does it: the spec the
// local forge hands the reviewer, the findings the lens raised settled, and
// the comment the reviewer writes on the issue.
func specRound(t *testing.T, repo string, s Settings, found []Finding) (state, Review, string) {
	t.Helper()
	q, _, ok := specOnForge(t.TempDir(), repo, s)
	if !ok || len(q.read) != 1 {
		t.Fatalf("the reviewer reads %d specs (asked: %v), want issue 1's alone", len(q.read), ok)
	}
	sp := q.read[0]
	st := state{Head: "h", From: "h", Base: "h", Lenses: []string{"scenarios"}, Spec: &sp}
	v, fallback, err := settled(t.TempDir(), repo, s, st, candidates{Related: found})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range fallback {
		if m, isMap := in.Value.(map[string]any); isMap && in.Kind == "comment" && m["sticky"] == record.SpecKey {
			body, _ := m["body"].(string)
			return st, v, body
		}
	}
	t.Fatalf("the review writes no comment on the spec: %v", fallback)
	return st, v, ""
}

// Answer read as settled:
// Given a reviewer's finding on a scenario, answered by a person and
// written into the spec (in its Scope),
// When the reviewer reads it again and its lens raises the same finding
// (same scenario name, same lens),
// Then it does not hold for that finding: no important finding open, the
// issue held no more.
func TestAnswerWrittenIntoTheScopeSettlesTheFinding(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	// The local forge refuses every write in CI: a CI runner's own variables
	// never decide this test.
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("CI", "")
	t.Setenv("GITLAB_CI", "")
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	t.Setenv("WORKLINE_FORGE", "local")
	t.Setenv("WORKLINE_EVENT", "issue")
	t.Setenv("WORKLINE_TARGET", "issue:1")

	validation := "## Validation\n\n- **Two by three:** Given 2 and 3, When multiplied, Then 6.\n- **Empty list:** Given nothing, When multiplied, Then 1.\n\n"
	head := "## Need\n\nA calculator multiplies.\n\n## Verification\n\nThe product is right.\n\n"
	before := head + validation + "## Scope\n\ncalc/calc.go\n"
	after := head + validation + "## Scope\n\ncalc/calc.go\n\nTwo by three: only whole numbers are multiplied, a failing case is not asked here.\n"

	l := &forge.Local{Repo: repo}
	if id, err := l.Open("Mean", before, nil); err != nil || id != 1 {
		t.Fatalf("open issue: %d, %v", id, err)
	}
	s := Settings{SpecsPerRun: 5, SpecRounds: 3, ForgeWrites: true}
	finding := Finding{Lens: "scenarios", Severity: "important",
		Title: "Scenario “Two by three” names no failing case", Why: "it states only the happy path",
		Cause: Quote{Path: "#1", Quote: "**Two by three:** Given 2 and 3, When multiplied, Then 6."},
		Where: "#1:11", Related: true}

	// The first review holds it.
	st1, v1, first := specRound(t, repo, s, []Finding{finding})
	if open := specRecord(st1, v1).Open; open != 1 {
		t.Fatalf("the first review leaves %d important findings open, want 1", open)
	}
	if err := l.Sticky(forge.Target{Kind: "issue", ID: 1}, first, record.SpecMarker, true); err != nil {
		t.Fatal(err)
	}

	// A person answers it in the Scope.
	if err := l.SetBody(1, after); err != nil {
		t.Fatal(err)
	}

	// The reviewer reads it again; its lens raises the same finding.
	st2, v2, second := specRound(t, repo, s, []Finding{finding})
	if open := specRecord(st2, v2).Open; open != 0 {
		t.Errorf("the answer written in the Scope leaves %d important findings open, want 0", open)
	}
	if strings.Contains(second, "Holds it from ready") {
		t.Errorf("the comment still holds the issue from ready:\n%s", second)
	}
	is, err := l.Issue(1)
	if err != nil {
		t.Fatal(err)
	}
	if rule, why := record.SpecHold(*is, []string{second + "\n\n" + record.SpecMarker}); rule != "" {
		t.Errorf("the spec still holds the issue: %s: %s", rule, why)
	}
}

// Question lost if the second comment fails (review of #2352):
// Given a spec whose rounds are spent,
// When the reviewer stops,
// Then the new comment asking a person comes before the edit that marks the
// spec stopped: an apply that fails between the two leaves the record
// unstopped, and the next run asks again, never a stopped spec unasked.
func TestSpecStopAsksBeforeItRecordsTheStop(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("CI", "")
	t.Setenv("GITLAB_CI", "")
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	t.Setenv("WORKLINE_FORGE", "local")
	t.Setenv("WORKLINE_EVENT", "issue")
	t.Setenv("WORKLINE_TARGET", "issue:1")
	l := &forge.Local{Repo: repo}
	body := "## Need\n\nA calculator multiplies.\n\n## Validation\n\n- **Two by three:** Given 2 and 3, When multiplied, Then 6.\n\n## Verification\n\nThe product is right.\n\n## Scope\n\ncalc/calc.go\n"
	if id, err := l.Open("Mean", body, nil); err != nil || id != 1 {
		t.Fatalf("open issue: %d, %v", id, err)
	}
	rec := record.SpecReview{Body: "aaaaaaaaaaaa", Round: 3, Open: 1, In: []string{"Validation"}}
	if err := l.Sticky(forge.Target{Kind: "issue", ID: 1}, "**workline reviewer**, its spec\n\n"+rec.String(), record.SpecMarker, true); err != nil {
		t.Fatal(err)
	}
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	q, _, _ := specOnForge(runDir, repo, Settings{SpecsPerRun: 5, SpecRounds: 3, ForgeWrites: true})
	if len(q.stops) != 2 {
		t.Fatalf("the stop proposes %d comments, want the question and the edit: %v", len(q.stops), q.stops)
	}
	first, _ := q.stops[0].Value.(map[string]any)
	second, _ := q.stops[1].Value.(map[string]any)
	if _, sticky := first["sticky"]; sticky {
		t.Errorf("the edit marking the spec stopped comes first: a failed question after it is never asked again")
	}
	if second["sticky"] != record.SpecKey {
		t.Errorf("the second proposal is not the edit of the spec comment: %v", second)
	}
}

// No bare @ (review of #2352, round 3), never a bot (#2477):
// Given a stopped spec whose issue has no person the forge tells as author,
// When the reviewer asks a person,
// Then its question names the issue's author when a person, else the first
// owner CODEOWNERS names for `.workline/`, else opens on "A person", never
// on a bare "@" nor a bot.
func TestSpecQuestionWithoutAuthorSaysAPerson(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	r := record.SpecReview{Round: 5, Open: 2}
	l := &forge.Local{Repo: t.TempDir()}
	if got := askComment(l, l, "", waiting{issue: forge.Issue{ID: 1}}, r); !strings.HasPrefix(got, "A person, **Question for a person**") {
		t.Errorf("without an author, the question opens:\n%s", got)
	}
	repo := t.TempDir()
	fake := func(author string) *forge.Fake {
		data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{ID: 1, Title: "Mean", Author: author, Labels: []string{}}}})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "forge.json")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return &forge.Fake{Path: path, Repo: repo}
	}
	w := waiting{issue: forge.Issue{ID: 1}}
	if f := fake("ann"); !strings.HasPrefix(askComment(f, f, repo, w, r), "@ann, ") {
		t.Errorf("with an author, the question does not name them:\n%s", askComment(f, f, repo, w, r))
	}
	if f := fake("workline-jn0v[bot]"); !strings.HasPrefix(askComment(f, f, repo, w, r), "A person, **Question for a person**") {
		t.Errorf("a bot's issue, no owner named: the question opens:\n%s", askComment(f, f, repo, w, r))
	}
	if err := os.WriteFile(filepath.Join(repo, "CODEOWNERS"), []byte("/.workline/ @dana\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := fake("workline-jn0v[bot]")
	got := askComment(f, f, repo, w, r)
	if !strings.HasPrefix(got, "@dana, **Question for a person**") || strings.Contains(got, "[bot]") {
		t.Errorf("a bot's issue: the question does not name the settings' owner:\n%s", got)
	}
}
