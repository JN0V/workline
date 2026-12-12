package tests

import (
	"strings"
	"testing"
)

const (
	agentPkg    = "github.com/JN0V/workline/internal/runner/agent"
	contractPkg = "github.com/JN0V/workline/internal/runner/contract"
	routingPkg  = "github.com/JN0V/workline/internal/line/states/routing"
	clockPkg    = "github.com/JN0V/workline/internal/base/clock"
)

// Given workline's own tree, When the layer check scans it, Then it
// finds exactly the wrong-way imports of layersPending: a new one fails,
// and so does one gone but still listed.
func TestLayersHoldOnTheRepository(t *testing.T) {
	found, err := checkLayers("..")
	if err != nil {
		t.Fatal(err)
	}
	pending := map[string]bool{}
	for _, line := range layersPending {
		if pending[line] {
			t.Errorf("listed twice in layersPending: %s", line)
		}
		pending[line] = true
	}
	now := map[string]bool{}
	for _, line := range found {
		now[line] = true
		if !pending[line] {
			t.Errorf("a new wrong-way import: %s", line)
		}
	}
	for _, line := range layersPending {
		if !now[line] {
			t.Errorf("gone, take it out of layersPending: %s", line)
		}
	}
}

// Given internal/base/clock, in base, importing internal/runner/agent, in the
// runner, When the layer check scans it, Then it names the edge and both
// units.
func TestLayersBaseImportsTheRunner(t *testing.T) {
	root := sampleTree(t, map[string]string{
		"internal/base/clock/x.go": goFile("clock", agentPkg),
	})
	found, err := checkLayers(root)
	if err != nil {
		t.Fatal(err)
	}
	want := "internal/base/clock (base) -> internal/runner/agent (runner)"
	if len(found) != 1 || found[0] != want {
		t.Errorf("want %q, got %q", want, found)
	}
}

// Given a role's code importing internal/runner/contract, the runner's
// contract, When the layer check scans it, Then it passes.
func TestLayersARoleMayImportTheContract(t *testing.T) {
	root := sampleTree(t, map[string]string{
		"roles/developer/code/a.go": goFile("code", contractPkg),
	})
	found, err := checkLayers(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Errorf("want none, got %q", found)
	}
}

// Given a role's code importing internal/runner/agent, in the runner but not
// its contract, When the layer check scans it, Then it fails.
func TestLayersARoleImportsTheRunnerBeyondItsContract(t *testing.T) {
	root := sampleTree(t, map[string]string{
		"roles/developer/code/a.go": goFile("code", agentPkg),
	})
	found, err := checkLayers(root)
	if err != nil {
		t.Fatal(err)
	}
	want := "roles/developer/code (roles/developer) -> internal/runner/agent (runner)"
	if len(found) != 1 || found[0] != want {
		t.Errorf("want %q, got %q", want, found)
	}
}

// Given a role's code importing internal/routing, in line/states, When
// the layer check scans it, Then it fails.
func TestLayersARoleImportsTheStates(t *testing.T) {
	root := sampleTree(t, map[string]string{
		"roles/tester/code/a.go": goFile("code", routingPkg),
	})
	found, err := checkLayers(root)
	if err != nil {
		t.Fatal(err)
	}
	want := "roles/tester/code (roles/tester) -> internal/line/states/routing (line/states)"
	if len(found) != 1 || found[0] != want {
		t.Errorf("want %q, got %q", want, found)
	}
}

// Given internal/runner/backlog.go, bound for roles/product-owner,
// importing internal/routing, and internal/runner/x.go, in the runner,
// importing it too, When the layer check scans them, Then each file is
// judged by its own unit.
func TestLayersAFileBoundElsewhere(t *testing.T) {
	root := sampleTree(t, map[string]string{
		"internal/runner/backlog.go": goFile("runner", routingPkg),
		"internal/runner/x.go":       goFile("runner", routingPkg),
	})
	found, err := checkLayers(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"internal/runner (roles/product-owner) -> internal/line/states/routing (line/states)",
		"internal/runner (runner) -> internal/line/states/routing (line/states)",
	}
	if strings.Join(found, "\n") != strings.Join(want, "\n") {
		t.Errorf("want %q, got %q", want, found)
	}
}

// Given a package missing from the table, When the layer check scans it,
// Then it fails, naming the package.
func TestLayersAPackageWithNoUnit(t *testing.T) {
	root := sampleTree(t, map[string]string{
		"internal/fresh/x.go": goFile("fresh", clockPkg),
	})
	found, err := checkLayers(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || !strings.Contains(found[0], "internal/fresh") {
		t.Errorf("want internal/fresh named, got %q", found)
	}
}

// Given the wrong-way import only in a test file, When the layer check
// scans it, Then it passes: the table is about what the build links.
func TestLayersTestFilesLeftOut(t *testing.T) {
	root := sampleTree(t, map[string]string{
		"internal/base/clock/x_test.go": goFile("clock", agentPkg),
	})
	found, err := checkLayers(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Errorf("want none, got %q", found)
	}
}
