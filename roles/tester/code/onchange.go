package tester

// The project's tests on a change not committed yet: what the developer
// proves its code with before its pull request opens (ADR-0054, step 3),
// the same test command and report as the tester's checks.

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/contract"
)

// OnChange runs the project's test command once on rev, the patches laid on
// it, in a fresh tree (fresh.go), stopped past deadline when one is set. A finding
// when it did not run whole: a setting missing, a patch that does not
// apply, no report read, or the deadline passed (rule proof-over-time).
// A scope naming `{packages}` runs on the touched folders alone. Each of
// the tester's test-gates is set: a test it gated runs and is judged; any
// other skip stays red (#2600).
func OnChange(repo, rev string, patches []intent.Intention, s Settings, deadline time.Time, scope contract.TestScope) (contract.TestOutcome, *verdict.Finding) {
	if v := unset(s); v != nil {
		return contract.TestOutcome{}, &v.Findings[0]
	}
	tree, at, done, f := freshTree(repo, rev)
	if f != nil {
		return contract.TestOutcome{}, f
	}
	defer done()
	if v, err := layPatches(tree, patches); err != nil {
		return contract.TestOutcome{}, &verdict.Finding{Rule: "check-error", Where: "test", Message: err.Error()}
	} else if v != nil {
		return contract.TestOutcome{}, &v.Findings[0]
	}
	s.deadline, s.gated = deadline, true // the tester's gated tests run, judged (#2600)
	var pkgs []string
	if strings.Contains(scope.Command, "{packages}") {
		if pkgs = Packages(tree, scope.Files, s.Paths, s.ModuleFiles); len(pkgs) > 0 {
			args := strings.Join(pkgs, " ")
			if run := caseGroups(scope.Files, pkgs); run != "" {
				args += " -run '" + run + "'"
			}
			s.Command = strings.ReplaceAll(scope.Command, "{packages}", args)
		}
	}
	s.Command = strings.ReplaceAll(s.Command, "{test}", scope.Test)
	var o contract.TestOutcome
	for i := 1; i <= max(1, scope.Runs); i++ {
		r, f := runIn(tree, s, "on the change")
		if f != nil {
			return o, f
		}
		o = contract.TestOutcome{Exit: r.failure, At: at, Packages: pkgs, Runs: i}
		for id, res := range r.results {
			if res == passed {
				o.Passed = append(o.Passed, id)
			} else {
				o.Red = append(o.Red, id)
			}
		}
		slices.Sort(o.Passed)
		slices.Sort(o.Red)
		if !o.Green() {
			o.Missing = MissingTools(r.output)
		}
		if o.Exit != "" {
			// Its lines as told picks them, as many as a reason holds, its
			// folder taken off: no run on the base to tell what is new
			// beside (#3165).
			o.Exit += ": " + told(unrooted(r.output, rootsOf(tree)), "")
		}
		if _, ok := o.Passes(scope.Test); !o.Green() || scope.Test != "" && !ok {
			break
		}
	}
	return o, nil
}

// Packages are the folders of files that hold tests, `./`-prefixed and
// sorted: each file's own folder, else the nearest above it holding a
// file a test pattern names (`**/*_test.go`; not `tests/**`, which names
// a folder). A file with none above it adds none: no test to run there.
//
// modules, the tester's module-files, set: the build modules instead
// (#1176), as Gradle or Maven take them: the nearest folder above each
// file holding a file one of them names (`build.gradle.kts`, `pom.xml`,
// `*.csproj`). A file of the root module (`build.gradle.kts`,
// `gradle/libs.versions.toml`) reaches every module: none, the whole
// suite runs; with a build file at the root, so does a file outside any
// other module (`docs/x.md`). With none there, such a file adds none.
func Packages(tree string, files, patterns, modules []string) []string {
	if len(modules) > 0 {
		return buildModules(tree, files, modules)
	}
	var named []string
	for _, p := range patterns {
		if path.Base(p) != "**" {
			named = append(named, p)
		}
	}
	holds := map[string]bool{}
	tests := func(dir string) bool {
		if h, ok := holds[dir]; ok {
			return h
		}
		entries, _ := os.ReadDir(filepath.Join(tree, filepath.FromSlash(dir)))
		for _, e := range entries {
			if !e.IsDir() && pathglob.Any(named, path.Join(dir, e.Name())) {
				holds[dir] = true
				return true
			}
		}
		holds[dir] = false
		return false
	}
	var out []string
	for _, f := range files {
		for dir := path.Dir(path.Clean(f)); ; dir = path.Dir(dir) {
			if tests(dir) {
				out = append(out, pkgArg(dir))
				break
			}
			if dir == "." || dir == "/" {
				break
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// buildModules are the folders below the root nearest each file that
// hold a file names matches by its base name, `./`-prefixed and sorted;
// none when a file's nearest is the root.
func buildModules(tree string, files, names []string) []string {
	holds := map[string]bool{}
	module := func(dir string) bool {
		if h, ok := holds[dir]; ok {
			return h
		}
		entries, _ := os.ReadDir(filepath.Join(tree, filepath.FromSlash(dir)))
		holds[dir] = slices.ContainsFunc(entries, func(e os.DirEntry) bool {
			return !e.IsDir() && slices.ContainsFunc(names, func(n string) bool {
				ok, _ := path.Match(n, e.Name())
				return ok
			})
		})
		return holds[dir]
	}
	var out []string
	for _, f := range files {
		for dir := path.Dir(path.Clean(f)); ; dir = path.Dir(dir) {
			if dir == "." || dir == "/" {
				if module(".") {
					return nil // the root build reaches every module: the whole suite
				}
				break
			}
			if module(dir) {
				out = append(out, pkgArg(dir))
				break
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// pkgArg is a folder as a test command takes it: `./internal/x`, `.`.
func pkgArg(dir string) string {
	if dir == "." {
		return "."
	}
	return "./" + dir
}

// conformancePkg and conformanceTest: the folder holding the conformance
// cases (`cases/<group>/<case>.yaml`) and the test that runs each as a
// subtest named `<group>/<case>`.
const (
	conformancePkg  = "tests/conformance"
	conformanceTest = "TestConformance"
)

// caseGroups is the `-run` pattern for the conformance groups the files
// touch, "" unless every file is a case of the one package run: a change
// to anything else runs the package whole (the test job runs all cases).
func caseGroups(files, pkgs []string) string {
	if len(pkgs) != 1 || pkgs[0] != "./"+conformancePkg || len(files) == 0 {
		return ""
	}
	var groups []string
	for _, f := range files {
		rest, ok := strings.CutPrefix(path.Clean(f), conformancePkg+"/cases/")
		group, name, found := strings.Cut(rest, "/")
		if !ok || !found || name == "" || group == "" || !validGroup(group) {
			return ""
		}
		groups = append(groups, group)
	}
	slices.Sort(groups)
	groups = slices.Compact(groups)
	return "^" + conformanceTest + "$/^(" + strings.Join(groups, "|") + ")$"
}

// validGroup: a folder name safe in a regexp and a shell quote.
func validGroup(g string) bool {
	for _, r := range g {
		if !groupRune(r) {
			return false
		}
	}
	return true
}

// groupRune: a letter, a digit, '-' or '_'.
func groupRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
}

// A tool a test needs, missing where the tests ran (#760): the developer's
// proof on a runner without gitleaks turned ten of the committer's cases
// red, a red that named no tool. The test command's output says it the
// way the shell, Go's exec or the tool's own caller does; the proof names
// it, so a red that comes from the environment reads as one. A name the
// proof's own PATH finds is not missing: a test that merely prints such a
// message names nothing. The shell says the same of a function the code
// lacks: a name not found, a tool or not.

var missingPatterns = []*regexp.Regexp{
	regexp.MustCompile(`exec: "([^"\s]+)": executable file not found in \$PATH`), // Go
	regexp.MustCompile(`(?m)(?:^|\s)([\w.+-]+): command not found`),              // bash
	regexp.MustCompile(`(?m)(?:^|\s)\S*: (?:line )?\d+: ([\w.+-]+): not found`),  // dash: "x.sh: 1: name: not found"
	// workline's own, a finding's message: "warn gitleaks is not installed,"
	// or "Message:gitleaks is not installed"; never "package x is not installed".
	regexp.MustCompile(`(?m)(?:^|\swarn\s+|:\s*|["'])([\w.+-]+) is not installed\b`),
}

// MissingTools are the names a test command's output says were not
// found, and that the PATH of the process running it does not find
// either, each once, sorted: none when it says none.
func MissingTools(output string) []string {
	var out []string
	for _, re := range missingPatterns {
		for _, m := range re.FindAllStringSubmatch(output, -1) {
			if _, err := exec.LookPath(m[1]); err != nil {
				out = append(out, m[1])
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
