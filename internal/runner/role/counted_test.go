package role

import (
	"path/filepath"
	"runtime"
	"testing"
)

// Given the tester's role.yaml, which declares curator-removals in
// tests, When its declaration is asked, Then it is read with its name
// and unit; a count it does not declare is its name alone.
func TestCountedReadsTheRolesDeclaration(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	t.Setenv("WORKLINE_ROLES_DIR", filepath.Join(filepath.Dir(here), "..", "..", "..", "roles"))
	if d := Counted("tester", "curator-removals"); d.Name != "curator-removals" || d.Unit != "tests" {
		t.Errorf("read %+v", d)
	}
	if d := Counted("tester", "no-such-count"); d.Name != "no-such-count" || d.Unit != "" {
		t.Errorf("an undeclared count read %+v", d)
	}
}
