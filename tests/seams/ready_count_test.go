package seams

import (
	"fmt"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
)

// readyWorld is a project whose Ready holds free issues the developer can
// take and waiting ones, each waiting on the claim of #100, whose pull
// request holds the file their Scope names; #200 has its tests' step
// due: the tester's, which moves it to Ready. Ready's limit is 10.
func readyWorld(t *testing.T, free, waiting int) (w *world, f *forge.Fake, spec string) {
	t.Helper()
	w = newWorld(t, "routing:\n  events: {schedule: [product-owner], issue: [product-owner, tester, developer]}\n  wip: {ready: 10}\n")
	w.write("lib/shared.go", "package lib\n")
	for i := range free {
		w.write(fmt.Sprintf("lib/free%d.go", i), "package lib\n")
	}
	w.write("lib/next.go", "package lib\n")
	w.git("add", ".")
	w.git("commit", "-q", "-m", "feat: the library")
	const branch = "workline/developer/100"
	w.git("checkout", "-q", "-b", branch)
	w.write("lib/shared.go", "package lib\n\n// Shared is taken.\nconst Shared = 1\n")
	w.git("commit", "-q", "-am", "feat: shared", "-m", "Workline-Role: developer")
	w.git("checkout", "-q", "main")
	w.git("push", "-q", "origin", "main", branch)
	w.git("fetch", "-q", "origin")

	body := func(file string) string {
		return "## Need\n\nI want it.\n\n## Scope\n\n- `" + file + "`: the change.\n"
	}
	s := forge.FakeState{
		Issues: []forge.FakeItem{
			{ID: 100, Title: "Shared", Labels: []string{"enhancement", "workline:developing"}, Body: body("lib/shared.go")},
			{ID: 200, Title: "Next", Labels: []string{"enhancement", "workline:needs-tests"}, Body: body("lib/next.go")},
		},
		MergeRequests: []forge.FakeItem{{ID: 1, Branch: branch, Base: "main", Title: "Shared", Body: "Closes #100",
			Comments: []forge.FakeComment{{Body: "**The developer**'s record of this pull request.\n\n" +
				`<!-- workline:developer-act {"act":"code","issue":100,"code":["lib/shared.go"],"proof":{"result":"green","passed":1}} -->` + "\n<!-- workline:sticky=developer/code -->"}}}},
	}
	for i := range free {
		s.Issues = append(s.Issues, forge.FakeItem{ID: 300 + i, Title: fmt.Sprint("Free ", i), Labels: []string{"enhancement", "workline:ready"}, Body: body(fmt.Sprintf("lib/free%d.go", i))})
	}
	for i := range waiting {
		s.Issues = append(s.Issues, forge.FakeItem{ID: 400 + i, Title: fmt.Sprint("Waiting ", i), Labels: []string{"enhancement", "workline:ready"}, Body: body("lib/shared.go")})
	}
	f, spec = w.fake(s)
	return w, f, spec
}

// Seam 3 is the line's gate into Ready against the tick's backlog
// trigger: both count Ready, and both must count the same issues. The
// gate (the reconciler, listing what is due) lets the tester's step start
// while Ready holds fewer issues the developer can take than its limit;
// the tick then finds a backlog run due for room.

// readyCounts asks both: whether the gate lets #200's step into Ready
// start, checked against room, and whether the tick finds a backlog run
// due. The two must agree.
func readyCounts(t *testing.T, free, waiting int, room bool) {
	t.Helper()
	w, f, spec := readyWorld(t, free, waiting)
	res := states.Run(states.ReconcileEvent, runner.Options{Repo: w.repo, RolesDir: rolesDir, AI: "none", Forge: spec,
		Inputs: map[string]string{states.ReconcileInput: "list"}})
	gate := slices.ContainsFunc(res.Findings, func(x verdict.Finding) bool { return x.Rule == "state-wakes" && x.Where == "#200" })
	if gate != room {
		t.Fatalf("the gate: #200's step into Ready starts = %v, want %v: %s (%s)", gate, room, res.Status, res.Summary)
	}
	cfg, err := routing.Load(w.repo)
	if err != nil {
		t.Fatal(err)
	}
	open, err := f.Issues()
	if err != nil {
		t.Fatal(err)
	}
	due, why, unread := states.BacklogDue(cfg, w.repo, f, open, "none")
	if unread != nil {
		t.Fatal(unread)
	}
	if due != gate {
		t.Errorf("two Ready counts: the gate finds room = %v, the tick finds a backlog run due = %v (%q)", gate, due, why)
	}
}

// The normal hand-off: Ready below its limit, every issue the
// developer's to take, the gate lets the tester's step start and the
// tick asks for a backlog run; Ready full of issues the developer can
// take, the gate holds the step and the tick asks for none.
func TestSeam3_NormalReadyIsCountedOnce(t *testing.T) {
	t.Run("7 free of 10: room", func(t *testing.T) { readyCounts(t, 7, 0, true) })
	t.Run("10 free of 10, 12 waiting on a taken claim: no room", func(t *testing.T) { readyCounts(t, 10, 12, false) })
}

// The incident (#2708): on 2026-12-03, Ready held 22 for a limit of 10,
// 15 of them waiting on a taken claim: the gate counted 7 and let more
// in, the tick counted 22 and never refilled.
func TestSeam3_IncidentReadyIsCountedOnce(t *testing.T) {
	t.Skip("red: #2708")
	readyCounts(t, 7, 15, true)
}
