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
