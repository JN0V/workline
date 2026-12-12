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
	"":                        "base",
	"internal/base/clock":     "base",
	"internal/base/gitrange":  "base",
	"internal/base/intent":    "base",
	"internal/base/pathglob":  "base",
	"internal/base/scale":     "base",
	"internal/base/verdict":   "base",
	"internal/base/whys":      "base",
	"internal/kit/reviewmark": "base",
	"internal/tools":          "base",

	"internal/forge": "forge",

	"internal/codenav":       "checks",
	"internal/gate":          "checks",
	"internal/kit/commitmsg": "checks",
	"internal/kit/testdef":   "checks",
	"internal/linters":       "checks",
	"internal/linters/gen":   "checks",
	"internal/packs":         "checks",
	"internal/steer":         "checks",

	"internal/agent":         "runner",
	"internal/contract":      "runner",
	"internal/engine":        "runner",
	"internal/judge":         "runner",
	"internal/kit/codepick":  "runner",
	"internal/kit/judgemark": "runner",
	"internal/kit/worktree":  "runner",
	"internal/report":        "runner",
	"internal/role":          "runner",
	"internal/rolefs":        "runner",

	"internal/backlog":         "line/issue",
	"internal/kit/devmark":     "line/issue",
	"internal/kit/docmark":     "line/issue",
	"internal/kit/inspectmark": "line/issue",
	"internal/kit/testmark":    "line/issue",
	"internal/work":            "line/issue",

	"internal/line":    "line/states",
	"internal/routing": "line/states",
	"internal/stall":   "line/states",
	"internal/tick":    "line/states",
	"internal/wake":    "line/states",

	"internal/line/landing":         "line/landing",
	"internal/line/landing/release": "line/landing",

	"internal/doctor": "machine",
	"internal/hooks":  "machine",
	"internal/review": "machine",
	"internal/setup":  "machine",

	"internal/sample": "roles/auditor",
}

// layerFileUnit places the files bound for another unit than their
// package's: the engine's landing files and its half of the product
// owner's acts.
var layerFileUnit = map[string]string{
	"internal/engine/annotate.go":   "line/landing",
	"internal/engine/candidate.go":  "line/landing",
	"internal/engine/code.go":       "line/landing",
	"internal/engine/demote.go":     "line/landing",
	"internal/engine/done.go":       "line/landing",
	"internal/engine/follow.go":     "line/landing",
	"internal/engine/lostchecks.go": "line/landing",
	"internal/engine/merge.go":      "line/landing",
	"internal/engine/queue.go":      "line/landing",
	"internal/engine/refused.go":    "line/landing",
	"internal/engine/routine.go":    "line/landing",
	"internal/engine/settle.go":     "line/landing",
	"internal/engine/uptodate.go":   "line/landing",

	"internal/engine/backlog.go": "roles/product-owner",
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
	"internal/contract": true,
	"internal/role":     true,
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
	"internal/agent (runner) -> internal/work (line/issue)",
	"internal/contract (runner) -> internal/kit/devmark (line/issue)",
	"internal/contract (runner) -> internal/kit/docmark (line/issue)",
	"internal/engine (runner) -> internal/backlog (line/issue)",
	"internal/engine (runner) -> internal/line/landing/release (line/landing)",
	"internal/engine (runner) -> internal/routing (line/states)",
	"internal/engine (runner) -> internal/wake (line/states)",
	"internal/kit/codepick (runner) -> internal/work (line/issue)",
	"internal/report (runner) -> internal/line (line/states)",
	"internal/report (runner) -> internal/sample (roles/auditor)",

	// Checks import the runner; forge imports checks.
	"internal/forge (forge) -> internal/steer (checks)",
	"internal/gate (checks) -> internal/agent (runner)",
	"internal/gate (checks) -> internal/role (runner)",
	"internal/kit/commitmsg (checks) -> internal/role (runner)",

	// The line's states and its landing import each other.
	"internal/line (line/states) -> internal/line/landing (line/landing)",
	"internal/line (line/states) -> internal/line/landing/release (line/landing)",

	// Roles import the runner beyond its contract: its agent, engine,
	// judge and kits.
	"internal/sample (roles/auditor) -> internal/agent (runner)",
	"internal/sample (roles/auditor) -> internal/engine (runner)",
	"internal/sample (roles/auditor) -> internal/judge (runner)",
	"internal/sample (roles/auditor) -> internal/kit/judgemark (runner)",
	"internal/sample (roles/auditor) -> internal/kit/worktree (runner)",
	"roles/developer/code (roles/developer) -> internal/agent (runner)",
	"roles/developer/code (roles/developer) -> internal/kit/worktree (runner)",
	"roles/documentalist/code (roles/documentalist) -> internal/agent (runner)",
	"roles/documentalist/code (roles/documentalist) -> internal/kit/worktree (runner)",
	"roles/product-owner/code (roles/product-owner) -> internal/agent (runner)",
	"roles/product-owner/code (roles/product-owner) -> internal/engine (runner)",
	"roles/product-owner/code (roles/product-owner) -> internal/kit/codepick (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/agent (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/kit/codepick (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/kit/judgemark (runner)",
	"roles/reviewer/code (roles/reviewer) -> internal/kit/worktree (runner)",
	"roles/tester/code (roles/tester) -> internal/agent (runner)",
	"roles/tester/code (roles/tester) -> internal/kit/codepick (runner)",
	"roles/tester/code (roles/tester) -> internal/kit/judgemark (runner)",
	"roles/tester/code (roles/tester) -> internal/kit/worktree (runner)",

	// Roles read the line's states or its landing.
	"internal/engine (roles/product-owner) -> internal/routing (line/states)",
	"internal/sample (roles/auditor) -> internal/line (line/states)",
	"internal/sample (roles/auditor) -> internal/line/landing (line/landing)",
	"roles/developer/code (roles/developer) -> internal/line (line/states)",
	"roles/developer/code (roles/developer) -> internal/routing (line/states)",
	"roles/documentalist/code (roles/documentalist) -> internal/line/landing (line/landing)",
	"roles/product-owner/code (roles/product-owner) -> internal/line (line/states)",
	"roles/product-owner/code (roles/product-owner) -> internal/routing (line/states)",
	"roles/reviewer/code (roles/reviewer) -> internal/line/landing (line/landing)",
	"roles/tester/code (roles/tester) -> internal/routing (line/states)",
}
