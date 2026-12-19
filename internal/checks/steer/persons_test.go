package steer

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// personsRepo is a committed repository holding a.go and, when owners is
// not empty, a CODEOWNERS of those lines.
func personsRepo(t *testing.T, owners string) string {
	t.Helper()
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	files := map[string]string{"a.go": "package a\n"}
	if owners != "" {
		files[".github/CODEOWNERS"] = owners
	}
	for p, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=T", "-c", "user.email=t@x.invalid", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, c...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	return repo
}

// A file only a person changes (#2186): a CI file, one CODEOWNERS gives an
// owner; never a file of code CODEOWNERS leaves, nor every file when its
// rule gives them all an owner.
func TestPersonsFiles(t *testing.T) {
	for _, c := range []struct {
		owners string
		file   string
		want   bool
	}{
		{"", ".github/workflows/ci.yml", true},
		{"", ".gitlab-ci.yml", true},
		{"", ".workline/config.yaml", true},
		{"", "a.go", false},
		{"", "AGENTS.md", true},
		{"/docs/ @carol\n", "docs/x.md", true},
		{"/docs/ @carol\n", "a.go", false},
		{"/docs/ @carol\n", ".github/workflows/ci.yml", true},
		{"* @carol\n", "a.go", false},
		{"* @carol\n", ".github/workflows/ci.yml", true},
		{"* @carol\n", ".github/CODEOWNERS", true},
	} {
		theirs, err := Persons(personsRepo(t, c.owners), "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		if got := theirs(c.file); got != c.want {
			t.Errorf("CODEOWNERS %q: Persons(%s) = %v, want %v", c.owners, c.file, got, c.want)
		}
	}
}
