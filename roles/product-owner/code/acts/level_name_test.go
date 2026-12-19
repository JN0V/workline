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
// and changes it; the role's code never compares the level's name.
func TestNoActDecidedOnTheLevelsName(t *testing.T) {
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
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var compared []ast.Expr
			switch x := n.(type) {
			case *ast.BinaryExpr:
				if x.Op == token.EQL || x.Op == token.NEQ {
					compared = []ast.Expr{x.X, x.Y}
				}
			case *ast.CaseClause:
				compared = x.List
			}
			if slices.ContainsFunc(compared, isLevel) {
				t.Errorf("%s: an act decided on the level's name: read its mode from the role's settings", fset.Position(n.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
