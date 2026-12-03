package developer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/devmark"
)

// embedTitle opens, from a tester's Draft, the pull request of a task whose
// only change besides its test is the file `changed`, in a Go project whose
// assets/assets.go embeds assets/pages/*.md and whose assets/tpl/tpl.go
// embeds the directory assets/tpl/guides; it returns the title. The project
// also holds Markdown files no pattern matches: README.md, assets/NOTES.md
// and a page under docs/.
func embedTitle(t *testing.T, changed string) string {
	t.Helper()
	greenTests(t)
	repo := gitRepo(t, map[string]string{
		"assets/assets.go":                "package assets\n\nimport \"embed\"\n\n//go:embed pages/*.md\nvar Pages embed.FS\n",
		"assets/pages/help.md":            "help\n",
		"assets/tpl/tpl.go":               "package tpl\n\nimport \"embed\"\n\n//go:embed guides\nvar Guides embed.FS\n",
		"assets/tpl/guides/deep/intro.md": "intro\n",
		"assets/NOTES.md":                 "notes\n",
		"README.md":                       "readme\n",
		"docs/guide.md":                   "guide\n",
	})
	base := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, repo, "checkout", "-q", "-b", "workline/tester/issue-3")
	if err := os.WriteFile(filepath.Join(repo, "assets", "assets_test.go"), []byte("package assets\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(repo, filepath.FromSlash(changed))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("changed by the task\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "the Draft, made green by a person")
	draft := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, repo, "checkout", "-q", "main")

	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON := func(name string, v any) {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, "in", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON("settings.json", map[string]any{})
	writeJSON(pickFile, devmark.Act{Act: "code", Issue: 3, At: base, From: draft, Acceptance: []string{"assets/assets_test.go"}})
	writeJSON(boundsFile, Bounds{Issue: 3, Kind: devmark.KindTask, Scope: []string{changed}})

	if code := Post(runDir, repo); code != 0 {
		t.Fatalf("Post exited %d", code)
	}
	return titleOf(t, runDir)
}

// Shipped Markdown
// Given a Go project whose `//go:embed` pattern matches a Markdown file,
// When a task edits only that file,
// Then its pull request's title is typed `fix`, with no setting to declare it.
// The patterns are read by Go's rules: a `*` matches a name the project
// does not list, and a directory pattern matches a file nested in it.
func TestTaskOnAnEmbeddedMarkdownFileIsTypedFix(t *testing.T) {
	for _, changed := range []string{
		"assets/pages/help.md",
		"assets/pages/other.md",
		"assets/tpl/guides/deep/intro.md",
	} {
		if title := embedTitle(t, changed); !strings.HasPrefix(title, "fix") {
			t.Errorf("title of a task that edits the embedded Markdown file %s: %q, want a fix", changed, title)
		}
	}
}

// Plain docs
// Given the same project,
// When a task edits only a page under `docs/`,
// Then its title stays `chore`.
// A Markdown file outside docs/ that no pattern matches stays a chore too:
// a file is shipped because a pattern matches it, not for being near one.
func TestTaskOnAPlainDocsPageStaysChore(t *testing.T) {
	for _, changed := range []string{
		"docs/guide.md",
		"assets/NOTES.md",
		"README.md",
	} {
		if title := embedTitle(t, changed); !strings.HasPrefix(title, "chore") {
			t.Errorf("title of a task that edits the Markdown file %s, matched by no pattern: %q, want a chore", changed, title)
		}
	}
}
