package reviewer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// whomQuestion is the question a stopped spec puts to a person, as the
// reviewer proposes it: issue 1, opened by author, its spec's rounds spent,
// on a simulated forge, the repository's CODEOWNERS being owners.
func whomQuestion(t *testing.T, author, owners string) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	if owners != "" {
		if err := os.WriteFile(filepath.Join(repo, "CODEOWNERS"), []byte(owners), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := "## Need\n\nA calculator multiplies.\n\n## Validation\n\n- **Two by three:** Given 2 and 3, When multiplied, Then 6.\n\n## Verification\n\nThe product is right.\n\n## Scope\n\ncalc/calc.go\n"
	rec := record.SpecReview{Body: "aaaaaaaaaaaa", Round: 3, Open: 1, In: []string{"Validation"}}
	data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{
		ID: 1, Title: "Mean", Body: body, Author: author, Labels: []string{},
		Comments: []forge.FakeComment{{Body: "**workline reviewer**, its spec\n\n" + rec.String() + "\n\n" + record.SpecMarker}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_FORGE", "fake:"+path)
	t.Setenv("WORKLINE_EVENT", "issue")
	t.Setenv("WORKLINE_TARGET", "issue:1")
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	q, _, _ := specOnForge(runDir, repo, Settings{SpecsPerRun: 5, SpecRounds: 3, ForgeWrites: true})
	if len(q.stops) != 2 {
		t.Fatalf("the stop proposes %d comments, want the question and the edit: %v", len(q.stops), q.stops)
	}
	first, _ := q.stops[0].Value.(map[string]any)
	ask, _ := first["body"].(string)
	return ask
}

// Bot author:
// Given an issue opened by the line's bot,
// When its spec review stops and asks a person,
// Then the question names the person CODEOWNERS names for the line's
// settings (`@dana`, as forge.Whom gives), not the bot.
func TestSpecQuestionOfABotsIssueNamesTheSettingsOwner(t *testing.T) {
	owners := "* @everyone\n/.workline/ @dana @erin\n"
	for _, bot := range []string{"workline-bot", "renovate[bot]"} {
		got := whomQuestion(t, bot, owners)
		if !strings.HasPrefix(got, "@dana, **Question for a person**") {
			t.Errorf("an issue opened by %s: the question opens:\n%s", bot, got)
		}
		if strings.Contains(got, "@"+bot) {
			t.Errorf("an issue opened by %s: the question names the bot:\n%s", bot, got)
		}
	}
	// Nobody owns the settings: the question opens on "A person", never on
	// the bot nor a bare "@".
	got := whomQuestion(t, "renovate[bot]", "")
	if !strings.HasPrefix(got, "A person, **Question for a person**") {
		t.Errorf("a bot's issue, no owner named: the question opens:\n%s", got)
	}
}

// Person author:
// Given an issue opened by a person,
// When the spec review asks,
// Then it still names that person, not the owner CODEOWNERS names.
func TestSpecQuestionOfAPersonsIssueNamesThemStill(t *testing.T) {
	got := whomQuestion(t, "ann", "/.workline/ @dana\n")
	if !strings.HasPrefix(got, "@ann, **Question for a person**") {
		t.Errorf("an issue opened by a person: the question opens:\n%s", got)
	}
	if strings.Contains(got, "@dana") {
		t.Errorf("an issue opened by a person names the settings' owner:\n%s", got)
	}
}
