package tests

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const modulePath = "github.com/JN0V/workline"

// checkImports scans every Go file under internal/ and roles/ of root,
// test files included, and returns one line per import that breaks the
// roles' separation: the core importing a role's code, or a role
// importing another role's.
func checkImports(root string) ([]string, error) {
	var found []string
	rolesPrefix := modulePath + "/roles"
	for _, top := range []string{"internal", "roles"} {
		dir := filepath.Join(root, top)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == dir {
					return nil // folder absent from this tree
				}
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			role := ""
			if top == "roles" {
				parts := strings.Split(rel, "/")
				if len(parts) == 2 {
					return nil // roles/builtin.go: the list of the compiled-in roles, no role's code
				}
				role = parts[1]
			}
			for _, spec := range file.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return fmt.Errorf("%s: %w", rel, err)
				}
				if imp != rolesPrefix && !strings.HasPrefix(imp, rolesPrefix+"/") {
					continue
				}
				if top == "internal" {
					found = append(found, fmt.Sprintf("%s: the core imports %s", rel, imp))
					continue
				}
				rest := strings.TrimPrefix(strings.TrimPrefix(imp, rolesPrefix), "/")
				other, _, _ := strings.Cut(rest, "/")
				if other != "" && other != role {
					found = append(found, fmt.Sprintf("%s: role %s imports role %s (%s)", rel, role, other, imp))
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(found)
	return found, nil
}

// layerUnit places each package under internal/ in its unit of structure
// v2 (docs/research/course-to-v1-2026-12/08-structure-v2-and-tests.md, §4).
// The module's root package, the embedded roles and skills, is base.
// A package missing from the table fails the check: a new package is
// placed when it is written.
var layerUnit = map[string]string{
	"":                         "base",
	"internal/base/clock":      "base",
	"internal/base/gitrange":   "base",
	"internal/base/inputname":  "base",
	"internal/base/intent":     "base",
	"internal/base/pathglob":   "base",
	"internal/base/proc":       "base",
	"internal/base/scale":      "base",
	"internal/base/verdict":    "base",
	"internal/base/whys":       "base",
	"internal/base/worktext":   "base",
	"internal/base/reviewmark": "base",
	"internal/base/tools":      "base",

	"internal/forge": "forge",

	"internal/checks/codenav":     "checks",
	"internal/checks/gate":        "checks",
	"internal/checks/commitmsg":   "checks",
	"internal/checks/testdef":     "checks",
	"internal/checks/linters":     "checks",
	"internal/checks/linters/gen": "checks",
	"internal/checks/packs":       "checks",
	"internal/checks/steer":       "checks",

	"internal/runner/agent":     "runner",
	"internal/runner/contract":  "runner",
	"internal/runner/judge":     "runner",
	"internal/runner/codepick":  "runner",
	"internal/runner/judgemark": "runner",
	"internal/runner/worktree":  "runner",
	"internal/runner/report":    "runner",
	"internal/runner/role":      "runner",
	"internal/runner/rolefs":    "runner",
	"internal/runner":           "runner",

	"internal/backlog":                "line/issue",
	"internal/line/issue/devmark":     "line/issue",
	"internal/line/issue/docmark":     "line/issue",
	"internal/line/issue/inspectmark": "line/issue",
	"internal/line/issue/record":      "line/issue",
	"internal/line/issue/testmark":    "line/issue",
	"internal/line/issue/work":        "line/issue",

	"internal/line/states":         "line/states",
	"internal/line/states/routing": "line/states",
	"internal/line/states/stall":   "line/states",
	"internal/line/states/tick":    "line/states",
	"internal/line/states/wake":    "line/states",

	"internal/line/landing":         "line/landing",
	"internal/line/landing/release": "line/landing",

	"internal/machine/doctor": "machine",
	"internal/machine/hooks":  "machine",
	"internal/machine/review": "machine",
	"internal/machine/setup":  "machine",

	"internal/sample": "roles/auditor",
}

// layerFileUnit places the files bound for another unit than their
// package's: the engine's half of the product owner's acts.
var layerFileUnit = map[string]string{
	"internal/runner/backlog.go": "roles/product-owner",
}

// layerRank orders the core's units: a unit imports only units of a
// lower rank. Units of one rank do not import each other, but checks
// may import forge.
var layerRank = map[string]int{
	"base":         0,
	"forge":        1,
	"checks":       1,
	"runner":       2,
	"line/issue":   3,
	"line/states":  4,
	"line/landing": 4,
	"machine":      5,
}

// runnerContract lists the runner's packages a role may import: its
// contract. The maintainer's decision of 2026-12-10: every other
// role -> runner edge stays in layersPending until a move takes it out.
var runnerContract = map[string]bool{
	"internal/runner/contract": true,
	"internal/runner/role":     true,
}

// layerAllows says whether a file of unit from may import package pkg,
// of unit to. A role imports base, forge, checks, line/issue and the
// runner's contract only. No core unit imports a role.
func layerAllows(from, to, pkg string) bool {
	if from == to {
		return true
	}
	if strings.HasPrefix(to, "roles/") {
		return false
	}
	if strings.HasPrefix(from, "roles/") {
		switch to {
		case "base", "forge", "checks", "line/issue":
			return true
		case "runner":
			return runnerContract[pkg]
		}
		return false
	}
	if from == "checks" && to == "forge" {
		return true
	}
	return layerRank[to] < layerRank[from]
}

// layerOf returns the unit of a file, rel its path from the root, in
// package dir.
func layerOf(dir, rel string) (string, bool) {
	if unit, ok := layerFileUnit[rel]; ok {
		return unit, true
	}
	if strings.HasPrefix(dir, "roles/") {
		parts := strings.Split(dir, "/")
		return "roles/" + parts[1], true
	}
	unit, ok := layerUnit[dir]
	return unit, ok
}

// checkLayers scans the Go files under internal/ and roles/ of root,
// test files left out, and returns one line per package edge going the
// wrong way in the layer table, each once: "from (unit) -> to (unit)".
// An import of a role is left to checkImports. A package with no unit is
// returned as a line of its own.
func checkLayers(root string) ([]string, error) {
	seen := map[string]bool{}
	add := func(line string) { seen[line] = true }
	for _, top := range []string{"internal", "roles"} {
		dir := filepath.Join(root, top)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == dir {
					return nil // folder absent from this tree
				}
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			pkg := filepath.ToSlash(filepath.Dir(rel))
			if pkg == "roles" {
				return nil // roles/builtin.go: the list of the compiled-in roles, as cmd/
			}
			from, ok := layerOf(pkg, rel)
			if !ok {
				add(fmt.Sprintf("%s: no unit in the layer table", pkg))
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			for _, spec := range file.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return fmt.Errorf("%s: %w", rel, err)
				}
				if imp != modulePath && !strings.HasPrefix(imp, modulePath+"/") {
					continue
				}
				to := strings.TrimPrefix(strings.TrimPrefix(imp, modulePath), "/")
				if to == "roles" || strings.HasPrefix(to, "roles/") {
					continue // checkImports
				}
				unit, ok := layerUnit[to]
				if !ok {
					add(fmt.Sprintf("%s: no unit in the layer table", to))
					continue
				}
				if !layerAllows(from, unit, to) {
					add(fmt.Sprintf("%s (%s) -> %s (%s)", pkg, from, to, unit))
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	found := make([]string, 0, len(seen))
	for line := range seen {
		found = append(found, line)
	}
	sort.Strings(found)
	return found, nil
}

// layersPending lists the wrong-way imports of today, one per package
// edge. A move takes its lines out; nothing is added.
var layersPending = []string{
	// The runner reads the issue's record and the line's states.
	"internal/runner/contract (runner) -> internal/line/issue/devmark (line/issue)",
	"internal/runner/contract (runner) -> internal/line/issue/docmark (line/issue)",
	"internal/runner (runner) -> internal/backlog (line/issue)",
	"internal/runner (runner) -> internal/line/issue/record (line/issue)",
	"internal/runner (runner) -> internal/line/landing/release (line/landing)",
	"internal/runner (runner) -> internal/line/states/routing (line/states)",
	"internal/runner (runner) -> internal/line/states/wake (line/states)",
	"internal/runner/report (runner) -> internal/line/states (line/states)",
	"internal/runner/report (runner) -> internal/sample (roles/auditor)",

	// Checks import the runner; forge imports checks.
	"internal/forge (forge) -> internal/checks/steer (checks)",
	"internal/checks/gate (checks) -> internal/runner/role (runner)",
	"internal/checks/commitmsg (checks) -> internal/runner/role (runner)",

	// The line's states and its landing import each other.
	"internal/line/states (line/states) -> internal/line/landing (line/landing)",
	"internal/line/states (line/states) -> internal/line/landing/release (line/landing)",

	// Roles import the runner beyond its contract: its agent, engine,
	// judge and kits.
	"internal/sample (roles/auditor) -> internal/runner/agent (runner)",
	"internal/sample (roles/auditor) -> internal/runner (runner)",
	"internal/sample (roles/auditor) -> internal/runner/judge (runner)",
	"internal/sample (roles/auditor) -> internal/runner/judgemark (runner)",
	"internal/sample (roles/auditor) -> internal/runner/worktree (runner)",
	"roles/developer/code (roles/developer) -> internal/runner/agent (runner)",
	"roles/developer/code (roles/developer) -> internal/runner/worktree (runner)",
	"roles/documentalist/code (roles/documentalist) -> internal/runner/agent (runner)",
	"roles/documentalist/code (roles/documentalist) -> internal/runner/worktree (runner)",
	"roles/product-owner/code (roles/product-owner) -> internal/runner/agent (runner)",
	"roles/product-owner/code (roles/product-owner) -> internal/runner/codepick (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/runner/agent (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/runner/codepick (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/runner/judgemark (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/runner/worktree (runner)",
	"roles/tester/code (roles/tester) -> internal/runner/agent (runner)",
	"roles/tester/code (roles/tester) -> internal/runner/codepick (runner)",
	"roles/tester/code (roles/tester) -> internal/runner/judgemark (runner)",
	"roles/tester/code (roles/tester) -> internal/runner/worktree (runner)",

	// Roles read the line's states or its landing.
	"internal/runner (roles/product-owner) -> internal/line/states/routing (line/states)",
	"internal/sample (roles/auditor) -> internal/line/states (line/states)",
	"internal/sample (roles/auditor) -> internal/line/landing (line/landing)",
	"roles/developer/code (roles/developer) -> internal/line/states (line/states)",
	"roles/developer/code (roles/developer) -> internal/line/states/routing (line/states)",
	"roles/documentalist/code (roles/documentalist) -> internal/line/landing (line/landing)",
	"roles/product-owner/code (roles/product-owner) -> internal/line/states (line/states)",
	"roles/product-owner/code (roles/product-owner) -> internal/line/states/routing (line/states)",
	"roles/reviewer/code (roles/reviewer) -> internal/line/landing (line/landing)",
	"roles/tester/code (roles/tester) -> internal/line/states/routing (line/states)",
}
