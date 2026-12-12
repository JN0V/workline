package tests

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/roles/developer/code"
)

// Base red, with the tester's own runner (#2487), lib.fine always green:
// given lib.broken red on main and lib.ok green with the change, the
// proof is green, lib.broken red on the base too; given the change
// turning lib.ok red, lib.ok is its own, red.
func TestProveSortsTheBasesReds(t *testing.T) {
	roles, err := filepath.Abs("../roles")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_ROLES_DIR", roles)
	script := `r=$(sh lib.sh)
if [ "$r" = ok ]; then c='<testcase classname="lib" name="ok"/>'; else c='<testcase classname="lib" name="ok"><failure message="no"/></testcase>'; fi
printf '<testsuite name="lib">%s<testcase classname="lib" name="fine"/><testcase classname="lib" name="broken"><failure message="x"/></testcase></testsuite>\n' "$c" > "$1"
exit 1
`
	repo := proofRepo(t, map[string]string{
		"lib.sh":                "echo ok\n",
		"run-tests.sh":          script,
		".workline/config.yaml": "roles:\n  tester:\n    settings:\n      test-command: \"sh run-tests.sh {report}\"\n",
	})
	p, c := developer.Prove(repo, "", lib("ok "), nil, nil, developer.Settings{ProofSeconds: 60})
	if p.Result != devmark.Green || len(p.Red) != 0 || !slices.Equal(p.OnBase, []string{"lib.broken"}) || c != nil {
		t.Errorf("base red: proof = %+v, cap = %+v; want green, lib.broken red on the base", p, c)
	}
	p, _ = developer.Prove(repo, "", lib("no"), nil, nil, developer.Settings{ProofSeconds: 60})
	if p.Result != devmark.Red || !slices.Equal(p.Red, []string{"lib.ok"}) || !slices.Equal(p.OnBase, []string{"lib.broken"}) {
		t.Errorf("own red: proof = %+v; want red, lib.ok its own, lib.broken on the base", p)
	}
}
