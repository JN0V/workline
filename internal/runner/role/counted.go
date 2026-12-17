package role

import (
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/JN0V/workline/internal/base/count"
)

// declared are the counts each role declares, by WORKLINE_ROLES_DIR and
// role name, read once a process: the declarations, or why none read.
var declared sync.Map

// counts is a role's declarations as Counted read them, or why it could
// not.
type counts struct {
	decls map[string]count.Decl
	why   error
}

// unread are the counts Counted said it could not read, once each a
// process; saidTo is where it says so.
var (
	unread sync.Map
	saidTo io.Writer = os.Stderr
)

// Counted is the declaration of the count name the role declares in its
// role.yaml, read through WORKLINE_ROLES_DIR as a role's process reads
// its own, its Name set: for a role's code to check a value against it
// (count.Decl.Over). A role.yaml that does not read (a unit test, no
// roles folder) or declares no such count gives name alone, its far the
// default and no unit, and says so on stderr once a process: a finding
// said without its unit is never silent.
func Counted(roleName, name string) count.Decl {
	dir := os.Getenv("WORKLINE_ROLES_DIR")
	key := dir + "\x00" + roleName
	c, ok := declared.Load(key)
	if !ok {
		var read counts
		if r, err := Load(dir, roleName); err != nil {
			read.why = err
		} else {
			read.decls = r.Counts
		}
		c, _ = declared.LoadOrStore(key, read)
	}
	read := c.(counts)
	return named(key, roleName, name, read)
}

// CountOf is Counted on decls, the role's declarations the caller holds
// already: the engine's, which reads role.yaml from its own roles folder
// and runs a role's acts in its process (record.Config.Counts). The same
// lookup, said the same way where decls declare no count name.
func CountOf(decls map[string]count.Decl, roleName, name string) count.Decl {
	return named("\x00"+roleName, roleName, name, counts{decls: decls})
}

// named is the count name in read, its Name set; none there, name alone,
// said on stderr once a process for key and name.
func named(key, roleName, name string, read counts) count.Decl {
	d, found := read.decls[name]
	if !found {
		why := fmt.Sprintf("its role.yaml declares no count %s", name)
		if read.why != nil {
			why = read.why.Error()
		}
		if _, said := unread.LoadOrStore(key+"\x00"+name, true); !said {
			_, _ = fmt.Fprintf(saidTo, "workline: %s: the count %s is said with no unit: %s\n", roleName, name, why)
		}
	}
	d.Name = name
	return d
}
