package runner

import (
	"os"
	"path/filepath"
	"testing"
)

// The second reader's note opens on its verdict, its clause list below
// (#3166): `NO OBJECTION` then the list objects to nothing and is no
// note of another kind; `OBJECTION:` then the list is the objection whole.
func TestReaderAnswerVerdictThenClauses(t *testing.T) {
	for _, c := range []struct {
		name, note, objection string
	}{
		{"no objection", "NO OBJECTION\n      Lost event, TestLostEvent:\n      - delivered: count >= 1\n      - that listener: the same subscriber", ""},
		{"objection", "OBJECTION:\n      Lost event, TestLostEvent: with its reason has no assertion\n      - with its reason: none", "OBJECTION:\nLost event, TestLostEvent: with its reason has no assertion\n- with its reason: none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "intentions.yaml")
			if err := os.WriteFile(path, []byte("- note: |\n      "+c.note+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			objection, other, unread := readerAnswer(path)
			if objection != c.objection || other != "" || unread != "" {
				t.Errorf("objection %q, other %q, unread %q; want objection %q", objection, other, unread, c.objection)
			}
		})
	}
}
