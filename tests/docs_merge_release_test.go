package tests

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/docmark"
	"go.yaml.in/yaml/v3"
)

// mergeReleasePages are the six user pages on the merge policy and its
// queue, release holds, the weekly sample and the release.
var mergeReleasePages = []string{
	"engine/merge-policy", "release-holds", "weekly-sample",
	"merge-queue-commands", "release", "release-candidate",
}

// suspectLine is how `workline docs` lists a doc made suspect.
var suspectLine = regexp.MustCompile(`(?m)^\s*suspect (docs/[^:\s]+\.md):`)

// mergeReleaseHeader is a page's `sources`, its `checked`, and its body
// (the text after its header).
func mergeReleaseHeader(t *testing.T, page string) (sources []string, checked, body string) {
	t.Helper()
	text := readText(t, "../docs/"+page+".md")
	meta, n := docmark.Header(text)
	var h struct {
		Sources []string  `yaml:"sources"`
		Checked yaml.Node `yaml:"checked"`
	}
	if err := yaml.Unmarshal([]byte(meta), &h); err != nil {
		t.Fatalf("docs/%s.md: header: %v", page, err)
	}
	return h.Sources, h.Checked.Value, strings.Join(strings.Split(text, "\n")[n:], "\n")
}

// mergeReleaseWorkspace builds the engine from this tree and clones this
// repository, git isolated from the machine. With move, the six pages'
// `checked` name the clone's HEAD, in one commit on top of it. It returns
// the binary, the clone, that HEAD, a git runner in the clone and a
// runner of `workline docs --ai none --since <rev>` in the clone.
func mergeReleaseWorkspace(t *testing.T, move bool) (bin, dir, base string, git func(args ...string) string, docs func(since string) string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "Tester")
	t.Setenv("GIT_AUTHOR_EMAIL", "tester@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Tester")
	t.Setenv("GIT_COMMITTER_EMAIL", "tester@example.com")
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	bin = filepath.Join(t.TempDir(), "workline")
	build := exec.Command("go", "build", "-o", bin, "./cmd/workline")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	dir = filepath.Join(t.TempDir(), "repo")
	if out, err := exec.Command("git", "clone", "-q", root, dir).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	git = func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	docs = func(since string) string {
		t.Helper()
		cmd := exec.Command(bin, "docs", "--ai", "none", "--since", since)
		cmd.Dir = dir
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	base = git("rev-parse", "HEAD")
	if move {
		key := regexp.MustCompile(`(?m)^checked:.*$`)
		for _, p := range mergeReleasePages {
			file := filepath.Join(dir, "docs", p+".md")
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			loc := key.FindIndex(data)
			if loc == nil {
				t.Fatalf("docs/%s.md has no `checked`", p)
			}
			moved := string(data[:loc[0]]) + "checked: " + base + string(data[loc[1]:])
			if err := os.WriteFile(file, []byte(moved), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "docs")
		git("commit", "-q", "-m", "docs: move checked")
	}
	return bin, dir, base, git, docs
}

func suspectPages(out string) map[string]bool {
	found := map[string]bool{}
	for _, m := range suspectLine.FindAllStringSubmatch(out, -1) {
		found[m[1]] = true
	}
	return found
}

// Scenario: The pages not suspect
// Given the six pages, each with the commit its `checked` names,
// When `workline docs --ai none` runs on the commits since the oldest of them,
// Then none of the six is listed as suspect.
func TestMergeReleasePagesNotSuspect(t *testing.T) {
	docsTestsOnly(t)
	_, _, _, git, docs := mergeReleaseWorkspace(t, false)
	shas := []string{"merge-base", "--octopus"}
	for _, p := range mergeReleasePages {
		_, checked, _ := mergeReleaseHeader(t, p)
		shas = append(shas, git("rev-parse", "--verify", checked+"^{commit}"))
	}
	out := docs(git(shas...))
	listed := suspectPages(out)
	for _, p := range mergeReleasePages {
		if listed["docs/"+p+".md"] {
			t.Errorf("docs/%s.md is listed as suspect", p)
		}
	}
	if t.Failed() {
		t.Logf("workline docs said:\n%s", out)
	}
}

// Scenario: Narrow sources, related change
// Given docs/engine/merge-policy.md checked at a commit, When the next
// commit changes the queue's budget in defaults/routing.yaml, or how many of
// the base's commits are read for reverts in the code that applies the
// policy, Then the page is listed as suspect.
func TestNarrowSourcesRelatedChange(t *testing.T) {
	_, dir, base, git, docs := mergeReleaseWorkspace(t, true)
	for _, c := range []struct{ file, from, to, what string }{
		{"defaults/routing.yaml", "\n  queue: 60 ", "\n  queue: 90 ", "the queue's budget"},
		{"internal/line/landing/demote.go", "\trevertWindow = 100\n", "\trevertWindow = 200\n", "the revert window"},
	} {
		file := filepath.Join(dir, filepath.FromSlash(c.file))
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		changed := strings.Replace(string(data), c.from, c.to, 1)
		if changed == string(data) {
			t.Fatalf("%s: %s is not as the test expects", c.file, c.what)
		}
		if err := os.WriteFile(file, []byte(changed), 0o644); err != nil {
			t.Fatal(err)
		}
		git("commit", "-q", "-am", "change "+c.what)
		out := docs(base)
		if !suspectPages(out)["docs/engine/merge-policy.md"] {
			t.Errorf("docs/engine/merge-policy.md is not listed as suspect after %s changed:\n%s", c.what, out)
		}
		git("reset", "-q", "--hard", "HEAD~1")
	}
}

// unnamedCode are the pages whose Go `file#symbol` sources the text need
// not name: a page of rules says them in its reader's words, never the
// code's. A change to such a part still makes the page suspect when a line
// it removes holds a name or a value the page writes; the symbol must still
// be declared in its file.
var unnamedCode = map[string]bool{"engine/merge-policy": true}

// declares says whether a Go file declares name at its top level: a
// function, a method, a type, a constant or a variable.
func declares(t *testing.T, file, name string) bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == name {
				return true
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					if s.Name.Name == name {
						return true
					}
				case *ast.ValueSpec:
					for _, id := range s.Names {
						if id.Name == name {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// Scenario: Sources are narrow and named
// Given each of the six pages, When I read its `sources` header, Then every
// entry is a file path or a `file#symbol` (no folder), and its file name or
// symbol name appears in the page's text, but a Go symbol on a page of
// unnamedCode, which its file declares.
func TestMergeReleaseSourcesNarrowAndNamed(t *testing.T) {
	docsTestsOnly(t)
	for _, p := range mergeReleasePages {
		sources, _, body := mergeReleaseHeader(t, p)
		if len(sources) == 0 {
			t.Errorf("docs/%s.md declares no sources", p)
		}
		for _, s := range sources {
			file, sym, hasSym := strings.Cut(s, "#")
			info, err := os.Stat(filepath.Join("..", filepath.FromSlash(file)))
			if err != nil || info.IsDir() || strings.HasSuffix(file, "/") {
				t.Errorf("docs/%s.md: source %q is no file path (a folder, or missing)", p, s)
				continue
			}
			named := strings.Contains(body, path.Base(file))
			if hasSym && sym != "" {
				last := sym[strings.LastIndex(sym, ".")+1:]
				named = named || strings.Contains(body, sym) || strings.Contains(body, last)
				if !named && unnamedCode[p] && strings.HasSuffix(file, ".go") {
					if named = declares(t, "../"+file, last); !named {
						t.Errorf("docs/%s.md: source %q: %s declares no %s", p, s, file, last)
						continue
					}
				}
			}
			if !named {
				t.Errorf("docs/%s.md: source %q: neither its file name nor its symbol appears in the page", p, s)
			}
		}
	}
}
