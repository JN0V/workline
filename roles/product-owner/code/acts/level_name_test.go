package acts

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestNoActDecidedOnTheLevelsName: what a level holds back is read from
// the role's settings (role.yaml, `levels.autonomy`), where a person sees
// and changes it; the role's code never decides on the level's name.
func TestNoActDecidedOnTheLevelsName(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, pos := range onTheLevelsName(f) {
			t.Errorf("%s: an act decided on the level's name: read its mode from the role's settings", fset.Position(pos))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The check sees a level's name compared, switched on, passed to a call
// or keying a map; the level said to the agent, levelSays, is no act.
func TestOnTheLevelsName(t *testing.T) {
	for src, want := range map[string]bool{
		`if cfg.Level == record.Cautious {}`:                true,
		`if "cautious" != cfg.Level {}`:                     true,
		`switch cfg.Level { case record.Normal: }`:          true,
		`if slices.Contains(held, record.Cautious) {}`:      true,
		`m := held[record.Enterprising]; _ = m`:             true,
		`m := held[p.config.Level]; _ = m`:                  true,
		`s := levelSays[cfg.Level]; _ = s`:                  false,
		`if slices.Contains(AutonomyLevels, s) {}`:          false,
		`c := record.Config{Level: record.Cautious}; _ = c`: false,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\nfunc f() {\n"+src+"\n}\n", 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(onTheLevelsName(f)) > 0; got != want {
			t.Errorf("%s: seen %v, want %v", src, got, want)
		}
	}
}

// onTheLevelsName lists where f decides on a level's name.
func onTheLevelsName(f *ast.File) []token.Pos {
	isLevel := func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.BasicLit:
			s, err := strconv.Unquote(x.Value)
			return x.Kind == token.STRING && err == nil && slices.Contains(AutonomyLevels, s)
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			return ok && id.Name == "record" && slices.Contains([]string{"Cautious", "Normal", "Enterprising"}, x.Sel.Name)
		}
		return false
	}
	var out []token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		var used []ast.Expr
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				used = []ast.Expr{x.X, x.Y}
			}
		case *ast.CaseClause:
			used = x.List
		case *ast.CallExpr:
			used = x.Args
		case *ast.IndexExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == "levelSays" {
				break
			}
			if s, ok := x.Index.(*ast.SelectorExpr); ok && s.Sel.Name == "Level" {
				out = append(out, n.Pos())
				return true
			}
			used = []ast.Expr{x.Index}
		}
		if slices.ContainsFunc(used, isLevel) {
			out = append(out, n.Pos())
		}
		return true
	})
	return out
}
