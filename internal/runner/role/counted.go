package role

import (
	"os"
	"sync"

	"github.com/JN0V/workline/internal/base/count"
)

// declared are the counts each role declares, by WORKLINE_ROLES_DIR and
// role name, read once a process.
var declared sync.Map

// Counted is the declaration of the count name the role declares in its
// role.yaml, read through WORKLINE_ROLES_DIR as a role's process reads
// its own, its Name set: for a role's code to check a value against it
// (count.Decl.Check). A role.yaml that does not read (a unit test, no
// roles folder) or declares no such count gives name alone, its far the
// default and no unit: the cases asserting a finding's unit catch it.
func Counted(roleName, name string) count.Decl {
	key := os.Getenv("WORKLINE_ROLES_DIR") + "\x00" + roleName
	decls, ok := declared.Load(key)
	if !ok {
		var m map[string]count.Decl
		if r, err := Load(os.Getenv("WORKLINE_ROLES_DIR"), roleName); err == nil {
			m = r.Counts
		}
		decls, _ = declared.LoadOrStore(key, m)
	}
	d := decls.(map[string]count.Decl)[name]
	d.Name = name
	return d
}
