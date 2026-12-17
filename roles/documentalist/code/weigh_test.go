package documentalist

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/runner/role"
)

// Given the documentalist's role.yaml and a project setting
// budgets.growth-percent to 300, When the count is read and a fix grows
// a doc of 2 lines to 8 (300 percent) then to 9 (350 percent), Then it
// runs with 300, nothing said: a growth is no share, 100 is not its
// ceiling; the first fix is within it, the second past it, said.
func TestGrowthPercentRunsAbove100(t *testing.T) {
	t.Setenv("WORKLINE_ROLES_DIR", "../..")
	r, err := role.Load("../..", "documentalist")
	if err != nil {
		t.Fatal(err)
	}
	const name = "budgets.growth-percent"
	decls := map[string]count.Decl{name: r.Counts[name]}
	s, err := count.Load(decls, map[string]any{"budgets": map[string]any{"growth-percent": 300}}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Int(name); v != 300 || len(s.Said()) != 0 {
		t.Fatalf("runs with %d, said %v; want 300, nothing said", v, s.Said())
	}
	was := map[string]string{"docs/a.md": "# A\nOne.\n"}
	for _, c := range []struct {
		lines int
		said  string
	}{
		{7, ""},
		{8, "budgets.growth-percent: 350 percent grown (7 lines added to 2), past about 300; kept, the agent gave no reason"},
	} {
		now := map[string]string{"docs/a.md": "# A\n" + strings.Repeat("One.\n", c.lines)}
		var w weighing
		if err := grown(&w, was, now, nil, 300, false); err != nil {
			t.Fatal(err)
		}
		var said string
		if len(w.said) > 0 {
			said = w.said[0].Message
		}
		if c.said == "" && said != "" || !strings.HasPrefix(said, c.said) {
			t.Errorf("%d lines: said %q, want it to start %q", c.lines, said, c.said)
		}
	}
}
