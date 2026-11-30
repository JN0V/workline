package documentalist

import "testing"

const anchorSrc = `package auth

// Renamed was once called Old.
const note = "Hidden is not declared here"

type Store struct{ Field int }

func (s *Store) Get() int {
	Local := 1
	return Local + s.Field
}

func Open() {}
`

// Anchor where defined
//
// Given a doc source `file.go#Name` whose `Name` is not declared in that
// file (only in a comment, a string, a field, a local variable, or as a
// method of another name),
// When the part is looked up as the docs check does,
// Then it is not found; a name declared is found.
func TestGoAnchorNeedsADeclaration(t *testing.T) {
	for _, anchor := range []string{"Renamed", "Old", "Hidden", "Field", "Local", "Get", "Store.Open", "Store.Field", "Missing"} {
		if text, found, err := partOf("auth.go", anchorSrc, anchor); found || err != nil {
			t.Errorf("%s: found %v, err %v, text %q; want not found", anchor, found, err, text)
		}
	}
	for _, anchor := range []string{"note", "Store", "Store.Get", "Open"} {
		if _, found, err := partOf("auth.go", anchorSrc, anchor); !found || err != nil {
			t.Errorf("%s: found %v, err %v; want found", anchor, found, err)
		}
	}
}
