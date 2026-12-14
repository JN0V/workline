package steer

import (
	"strings"
	"testing"
)

// The owners CODEOWNERS names for a file: the last rule matching it in each
// section, a folder's rule taking its files, a section's default owners
// for a rule naming none.
func TestOwnersOf(t *testing.T) {
	c := ParseCodeowners("CODEOWNERS", []byte("* @all\n/.workline/ @ops\n[Settings] @lead\n/.workline/config.yaml\n/docs/ @writer\n"))
	if got := c.OwnersOf(".workline/config.yaml"); strings.Join(got, " ") != "@ops @lead" {
		t.Errorf("OwnersOf(.workline/config.yaml) = %q, want @ops then the section's default @lead", got)
	}
	if got := c.OwnersOf("src/a.go"); strings.Join(got, " ") != "@all" {
		t.Errorf("OwnersOf(src/a.go) = %q, want @all", got)
	}
	if got := ParseCodeowners("CODEOWNERS", nil).OwnersOf(".workline/config.yaml"); len(got) != 0 {
		t.Errorf("an empty CODEOWNERS names %q", got)
	}
}

// A CODEOWNERS pattern read as the forge reads it: `*` within one folder,
// `**` any folders, the text before `**` a glob too.
func TestCodeownersMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, file string
		want          bool
	}{
		{"apps/*/**", "apps/web/src/main.go", true},
		{"/apps/*/", "apps/web/x/y.go", true},
		{"src/*/test/**", "src/core/test/a_test.go", true},
		{"apps/*/**", "lib/web/main.go", false},
		{"apps/", "lib/apps/x.go", true},
		{"*.md", "a/b/README.md", true},
		{"/docs/", "docs/a/b.md", true},
		{"/docs/", "x/docs/b.md", false},
		{"docs/*.md", "docs/a/b.md", false},
		{"docs/**/*.md", "docs/a/b.md", true},
		{"src/**/token.go", "src/token.go", true},
		{"a**b/x", "a/c/b/x", false},
	} {
		if got := codeownersMatch(c.pattern, c.file); got != c.want {
			t.Errorf("codeownersMatch(%q, %q) = %v, want %v", c.pattern, c.file, got, c.want)
		}
	}
}
