package steer

import (
	"strings"
	"testing"
)

// The right person
// Given a CODEOWNERS whose optional section `^[Optional]` also covers the settings,
// When the owners of the settings are read,
// Then an optional section's owner is never named; with only an optional owner, nobody is.
func TestOwnersOfLeavesOptionalSectionsOut(t *testing.T) {
	c := ParseCodeowners("CODEOWNERS", []byte("^[Optional] @opt\n/.workline/\n[Settings] @lead\n/.workline/\n"))
	if got := c.OwnersOf(".workline/config.yaml"); strings.Join(got, " ") != "@lead" {
		t.Errorf("OwnersOf(.workline/config.yaml) = %q, want @lead alone", got)
	}
	only := ParseCodeowners("CODEOWNERS", []byte("^[Optional] @opt\n/.workline/\n"))
	if got := only.OwnersOf(".workline/config.yaml"); len(got) != 0 {
		t.Errorf("with an optional owner alone, OwnersOf names %q, want nobody", got)
	}
}
