package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// No dead code (docs/adr/0078, §5): deadcode (golang.org/x/tools/cmd/deadcode)
// lists the functions no main package of the module reaches, and the list
// is the table deadcode-kept.tsv, beside this test.
//
// Its roots are the main packages alone, not the tests: a function only a
// test reaches is dead in the shipped binary. One reached by its own
// package's tests moves into them; one another package's tests call (a
// test hook) is kept, with why, in the table.
//
// It runs once for each system the release builds (.goreleaser.yaml), with
// every workline_* build tag on (the engines the conformance cases build,
// `engine-tags`): a function live in one of those engines only is live.
// A function is dead when every system that builds its file reports it: one
// in a file of one system (`_windows.go`, `//go:build !windows`) is judged
// on the systems that build it.
//
// test.yml installs deadcode, pinned, and sets WORKLINE_DEADCODE=required:
// there, a deadcode missing fails. Elsewhere it is skipped, said.

// deadcodeKeptFile is the table, beside this test.
const deadcodeKeptFile = "deadcode-kept.tsv"

// deadcodeSystems are the systems the release builds.
var deadcodeSystems = []string{"linux", "darwin", "windows"}

// Given the module's main packages, When deadcode lists what they do not
// reach, Then each function listed has its line in the table, and each
// line's function is still listed.
func TestDeadcode(t *testing.T) {
	bin := deadcodeBin(t)
	kept, err := readDeadcodeKept(deadcodeKeptFile)
	if err != nil {
		t.Fatal(err)
	}
	tags, err := worklineBuildTags("..")
	if err != nil {
		t.Fatal(err)
	}
	dead, err := deadFuncs(bin, "..", rulesModule, deadcodeSystems, tags)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range dead {
		if _, ok := kept[f]; !ok {
			t.Errorf("%s: no main package reaches it; delete it, move it into the tests that call it, or keep it in tests/%s with why", f, deadcodeKeptFile)
		}
	}
	for f := range kept {
		if !slices.Contains(dead, f) {
			t.Errorf("%s: kept in tests/%s, but deadcode no longer reports it; remove its line", f, deadcodeKeptFile)
		}
	}
}

// Given a module whose dead functions sit in a file built on windows only,
// in a file built everywhere but windows, and in a file built everywhere,
// and a function live on windows only, When its dead functions are
// listed, Then the three dead ones are, and the one live on windows is
// not.
func TestDeadcodeFilesOfOneSystem(t *testing.T) {
	bin := deadcodeBin(t)
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.21\n",
		"main.go":       "package main\n\nfunc main() { live() }\n\nfunc live() {}\n\nfunc sharedDead() {}\n\nfunc usedOnWindows() {}\n",
		"os_windows.go": "package main\n\nfunc init() { usedOnWindows() }\n\nfunc windowsDead() {}\n",
		"os_unix.go":    "//go:build !windows\n\npackage main\n\nfunc unixDead() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := deadFuncs(bin, dir, "example.com/m", deadcodeSystems, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"example.com/m.sharedDead", "example.com/m.unixDead", "example.com/m.windowsDead"}
	if !slices.Equal(got, want) {
		t.Errorf("dead functions %q, want %q", got, want)
	}
}

// deadcodeBin is deadcode on PATH; the test is skipped, said, without it,
// or fails where WORKLINE_DEADCODE=required (test.yml).
func deadcodeBin(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("deadcode")
	if err != nil {
		if os.Getenv("WORKLINE_DEADCODE") == "required" {
			t.Fatal("deadcode is not on PATH, and WORKLINE_DEADCODE=required: test.yml installs it")
		}
		t.Skip("deadcode is not on PATH: go install golang.org/x/tools/cmd/deadcode@v0.54.0 (the version test.yml pins)")
	}
	return bin
}

// deadFuncs lists, sorted, the functions of the module in dir that no main
// package reaches, each as its package path under module, a dot, and its
// name. A function is dead when every system that builds its file reports
// it: one in a file of one system is judged on that system alone, one in
// a file every system builds on all of them.
func deadFuncs(bin, dir, module string, systems, tags []string) ([]string, error) {
	type fn struct{ file, name string }
	reports := map[fn]int{}   // the systems that report it
	files := map[string]int{} // the systems that build each file
	for _, goos := range systems {
		env := append(os.Environ(), "GOOS="+goos, "GOWORK=off")
		list := exec.Command("go", "list", "-tags="+strings.Join(tags, ","),
			`-f={{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}`, "./...")
		list.Dir, list.Env = dir, env
		out, err := run(list)
		if err != nil {
			return nil, fmt.Errorf("go list on %s: %v", goos, err)
		}
		for _, f := range strings.Fields(string(out)) {
			files[f]++
		}
		dc := exec.Command(bin, "-json", "-tags="+strings.Join(tags, ","), "./...")
		dc.Dir, dc.Env = dir, env
		if out, err = run(dc); err != nil {
			return nil, fmt.Errorf("deadcode on %s: %v", goos, err)
		}
		var pkgs []struct {
			Path  string
			Funcs []struct {
				Name     string
				Position struct{ File string }
			}
		}
		if err := json.Unmarshal(out, &pkgs); err != nil {
			return nil, fmt.Errorf("deadcode on %s: %v", goos, err)
		}
		for _, p := range pkgs {
			for _, f := range p.Funcs {
				file := f.Position.File
				if !filepath.IsAbs(file) {
					file = filepath.Join(dir, file)
				}
				abs, err := filepath.Abs(file)
				if err != nil {
					return nil, err
				}
				name := strings.TrimPrefix(p.Path, module+"/") + "." + f.Name
				reports[fn{abs, name}]++
			}
		}
	}
	var dead []string
	for f, n := range reports {
		if n == files[f.file] && !slices.Contains(dead, f.name) {
			dead = append(dead, f.name)
		}
	}
	slices.Sort(dead)
	return dead, nil
}

// run is cmd's output; its error names what it said on stderr.
func run(cmd *exec.Cmd) ([]byte, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%v\n%s", err, stderr.String())
	}
	return out, nil
}

// readDeadcodeKept reads the table: each function and why it is kept.
func readDeadcodeKept(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	kept := map[string]string{}
	for i, l := range strings.Split(string(data), "\n") {
		n := i + 1
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		fn, why, ok := strings.Cut(l, "\t")
		if !ok || strings.TrimSpace(why) == "" {
			return nil, fmt.Errorf("%s:%d: want a function, a tab, and why it is kept", path, n)
		}
		if _, dup := kept[fn]; dup {
			return nil, fmt.Errorf("%s:%d: %s listed twice", path, n, fn)
		}
		kept[fn] = why
	}
	return kept, nil
}

// worklineBuildTagRe is a build tag of workline's own engines.
var worklineBuildTagRe = regexp.MustCompile(`\bworkline_[a-z0-9_]+\b`)

// worklineBuildTags are the workline_* build tags the module's non-test
// files are built under, sorted.
func worklineBuildTags(root string) ([]string, error) {
	var tags []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, l := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(l, "package ") {
				break
			}
			if strings.HasPrefix(l, "//go:build ") {
				for _, tag := range worklineBuildTagRe.FindAllString(l, -1) {
					if !slices.Contains(tags, tag) {
						tags = append(tags, tag)
					}
				}
			}
		}
		return nil
	})
	slices.Sort(tags)
	return tags, err
}
