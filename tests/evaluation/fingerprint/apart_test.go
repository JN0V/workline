package fingerprint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// roundApart says how the round tooling's files, left out of the harness
// part, could change a held-out run: they compile into the harness's test
// binary, so an init, a TestMain or a package variable there, a method on
// a type they do not declare, or one of their names used by another
// harness file, would reach every case while its fingerprint stayed the
// same. Empty when nothing can.
func roundApart(dir string) ([]string, error) {
	fset := token.NewFileSet()
	var problems []string
	own := map[string]bool{}
	alias := map[string]string{} // a type alias the round tooling declares, to the type it names
	type method struct{ file, name, recv string }
	var methods []method
	for name := range roundTooling {
		f, err := parser.ParseFile(fset, filepath.Join(dir, filepath.Base(name)), nil, parser.SkipObjectResolution)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil {
					// A method: its type, below, is what another file would
					// name; on a harness type, it changes that type itself.
					if len(d.Recv.List) > 0 {
						methods = append(methods, method{name, d.Name.Name, recvType(d.Recv.List[0].Type)})
					}
					continue
				}
				if n := d.Name.Name; n == "init" || n == "TestMain" {
					problems = append(problems, name+": declares "+n+", which runs before every held-out case")
				}
				own[d.Name.Name] = true
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					switch sp := sp.(type) {
					case *ast.ValueSpec:
						for _, n := range sp.Names {
							if d.Tok == token.VAR {
								problems = append(problems, name+": declares the package variable "+n.Name+", which a harness function could read")
							}
							own[n.Name] = true
						}
					case *ast.TypeSpec:
						own[sp.Name.Name] = true
						if sp.Assign.IsValid() {
							alias[sp.Name.Name] = recvType(sp.Type)
						}
					}
				}
			}
		}
	}
	for _, m := range methods {
		// An alias is another name for its type: a method through it is
		// declared on that type.
		for hops := 0; hops < len(alias); hops++ {
			to, ok := alias[m.recv]
			if !ok {
				break
			}
			m.recv = to
		}
		if _, still := alias[m.recv]; still || !own[m.recv] {
			problems = append(problems, m.file+": declares the method "+m.name+" on "+m.recv+", a harness type, which changes it in every held-out case")
		}
	}
	others, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	for _, path := range others {
		rel := "tests/evaluation/" + filepath.Base(path)
		if roundTooling[rel] {
			continue
		}
		// Parsed with its names resolved: what a file does not declare
		// itself is left unresolved, another file's package-level name
		// among them.
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, err
		}
		var used []string
		for _, id := range f.Unresolved {
			if own[id.Name] && !slices.Contains(used, id.Name) {
				used = append(used, id.Name)
			}
		}
		if len(used) > 0 {
			problems = append(problems, rel+" uses the round tooling's "+strings.Join(used, ", "))
		}
	}
	return problems, nil
}

// recvType is the name of a method receiver's type: T, *T, T[P] or (T).
func recvType(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// TestRoundToolingApart: the round tooling, out of the fingerprint, is
// apart from every held-out run (the owner's decision of 2026-12-14).
func TestRoundToolingApart(t *testing.T) {
	problems, err := roundApart(filepath.Join("..")) // tests/evaluation
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Errorf("%s: move it out of round_test.go, or put round_test.go back in the harness part", p)
	}
}

// TestRoundApartCatches: Given a round_test.go with an init, a TestMain,
// a package variable, a function another harness file calls, and methods
// on harness types, When the guard reads them, Then it names each; a
// method on the round's own type, and a harness file's own local name that
// only looks like one of the round's, are not named.
func TestRoundApartCatches(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"round_test.go": "package evaluation\n\nimport \"testing\"\n\nvar roundArm = \"x\"\n\ntype chain struct{}\n\n" +
			"func init() {}\n\nfunc TestMain(m *testing.M) {}\n\nfunc runCalls(dir string) int { return 0 }\n\nfunc (c *chain) runFor() {}\n\n" +
			"func (f finding) MarshalJSON() ([]byte, error) { return []byte(\"{}\"), nil }\n\nfunc (s *stub) reset() {}\n\n" +
			"type rf = finding\n\nfunc (rf) String() string { return \"\" }\n\ntype ch = chain\n\nfunc (c *ch) done() {}\n",
		"eval_test.go":   "package evaluation\n\ntype finding struct{}\n\nfunc play() int { return runCalls(\"x\") }\n",
		"replay_test.go": "package evaluation\n\nfunc other() { chain := 1; _ = chain }\n\nfunc (s *stub) runFor() {}\n\ntype stub struct{}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := roundApart(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"tests/evaluation/round_test.go: declares the package variable roundArm, which a harness function could read",
		"tests/evaluation/round_test.go: declares init, which runs before every held-out case",
		"tests/evaluation/round_test.go: declares TestMain, which runs before every held-out case",
		"tests/evaluation/eval_test.go uses the round tooling's runCalls",
		"tests/evaluation/round_test.go: declares the method MarshalJSON on finding, a harness type, which changes it in every held-out case",
		"tests/evaluation/round_test.go: declares the method reset on stub, a harness type, which changes it in every held-out case",
		"tests/evaluation/round_test.go: declares the method String on finding, a harness type, which changes it in every held-out case",
	}
	slices.Sort(problems)
	slices.Sort(want)
	if !slices.Equal(problems, want) {
		t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(problems, "\n"), strings.Join(want, "\n"))
	}
}
