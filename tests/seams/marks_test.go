package seams

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Seam 6, a mark's writer against its readers: every mark the engine or
// a role writes on the forge, `<!-- workline:<key> -->` in a comment or
// a body, is read back somewhere, by the code that looks for it or by
// the forge call it keys (a comment edited in place, a call said once).
// A mark written and never read is state nobody uses. The marks are
// listed from the code itself: each forge.Marker and forge.CallMarker
// call, and each literal holding `<!-- workline:`.
func TestEachMarkWrittenIsRead(t *testing.T) {
	marks := readMarks(t, "../../internal", "../../roles", "../../cmd")
	if len(marks) < 20 {
		t.Fatalf("%d marks found in the code: the listing reads too little", len(marks))
	}
	var keys []string
	for k := range marks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	// A mark is read where its key is, or a key it starts with or that
	// starts with it: `sticky=<role>/<key>` is read as any `sticky=`.
	read := func(k string) bool {
		return slices.ContainsFunc(keys, func(o string) bool {
			return (strings.HasPrefix(k, o) || strings.HasPrefix(o, k)) && len(marks[o].read)+len(marks[o].keyed) > 0
		})
	}
	for _, k := range keys {
		m := marks[k]
		t.Logf("%-34s written %d, read %d, a forge call's key %d", k, len(m.written), len(m.read), len(m.keyed))
		if len(m.written) > 0 && !read(k) {
			t.Errorf("the mark `<!-- workline:%s` is written (%s) and never read back", k, strings.Join(m.written, ", "))
		}
	}
}

// mark is where one mark is written into a text, read, or given to a
// forge call as its key, each as file:line.
type mark struct{ written, read, keyed []string }

// The calls a mark is given to, by their name: readers look for it in
// what the forge holds; keyed writes find their own earlier comment,
// call or issue by it; the others put it in a text.
var (
	readers = regexp.MustCompile(`^(Last|Each|QuoteMeta|Contains|HasPrefix|HasSuffix|Index|LastIndex|Cut|CutPrefix|CutSuffix|Count|Split|SplitN|TrimPrefix|TrimSuffix|ReplaceAll|MustCompile|ClosedWith|EqualFold|Fields)$|^(Read|Parse|Find|Has|Is|Strip|Without)`)
	keyers  = regexp.MustCompile(`^(Sticky|Call|KeepOwn|OpenIssue|CloseMergeRequest|Comment)$`)
	texters  = regexp.MustCompile(`^(Sprintf|Fprintf|Sprint|Fprint|Fprintln|WriteString|Join|Errorf)$`)
)

// markKey is the key a literal starts a mark with, as far as it is
// written out: `sticky=developer` of "sticky=developer/"+key.
func markKey(s string) string {
	if i := strings.IndexAny(s, " %>\"\\`([|"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRight(s, "=/:-")
}

// literal is the string literal an expression starts with, "" when it
// starts with none.
func literal(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		}
	case *ast.BinaryExpr:
		return literal(x.X)
	case *ast.ParenExpr:
		return literal(x.X)
	case *ast.CallExpr:
		if name(x.Fun) == "Sprintf" && len(x.Args) > 0 {
			return literal(x.Args[0])
		}
	}
	return "", false
}

// name is the name a call calls: f of f(…) and of x.f(…).
func name(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	}
	return ""
}

// use is one place a mark stands: its key, the nodes around it from the
// file down, and the function it is in, nil at the package's level.
type use struct {
	key   string
	stack []ast.Node
	fn    *ast.FuncDecl
	file  *ast.File
}

func readMarks(t *testing.T, dirs ...string) map[string]*mark {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			files = append(files, f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// walk gives every node of the files with the nodes around it.
	walk := func(visit func(f *ast.File, fn *ast.FuncDecl, stack []ast.Node, n ast.Node)) {
		for _, f := range files {
			var stack []ast.Node
			var fn *ast.FuncDecl
			ast.Inspect(f, func(n ast.Node) bool {
				if n == nil {
					if _, ok := stack[len(stack)-1].(*ast.FuncDecl); ok {
						fn = nil
					}
					stack = stack[:len(stack)-1]
					return true
				}
				if d, ok := n.(*ast.FuncDecl); ok {
					fn = d
				}
				visit(f, fn, stack, n)
				stack = append(stack, n)
				return true
			})
		}
	}
	marks := map[string]*mark{}
	at := func(n ast.Node) string {
		p := fset.Position(n.Pos())
		return fmt.Sprintf("%s:%d", strings.TrimPrefix(p.Filename, "../../"), p.Line)
	}
	// place says what the code around a mark, or around a name holding
	// it, does with it: "read", "keyed", "written", or the name it is
	// given ("held"), kept in holder.
	var place func(u use, n ast.Node, depth int)
	holders := map[string][]use{} // a name holding a mark: "pkg-level name" or "func/name"
	place = func(u use, n ast.Node, depth int) {
		m := marks[u.key]
		if m == nil {
			m = &mark{}
			marks[u.key] = m
		}
		inner := n
		for i := len(u.stack) - 1; i >= 0; i-- {
			switch x := u.stack[i].(type) {
			case *ast.CallExpr:
				switch fn := name(x.Fun); {
				case fn == "Marker" || fn == "CallMarker" || x.Fun == inner:
				case fn == "Sprintf" && len(x.Args) > 0 && x.Args[0] == inner: // the mark, its values filled in
				case readers.MatchString(fn):
					m.read = append(m.read, at(n))
					return
				case keyers.MatchString(fn):
					m.keyed = append(m.keyed, at(n))
					return
				case texters.MatchString(fn):
					m.written = append(m.written, at(n))
					return
				}
			case *ast.BinaryExpr:
				if x.Op == token.EQL || x.Op == token.NEQ {
					m.read = append(m.read, at(n))
					return
				}
				if x.Op == token.ADD && x.X != inner { // after a text: put in it
					m.written = append(m.written, at(n))
					return
				}
			case *ast.AssignStmt:
				if x.Tok == token.ADD_ASSIGN {
					m.written = append(m.written, at(n))
					return
				}
				if id, ok := x.Lhs[0].(*ast.Ident); ok && len(x.Lhs) == 1 && u.fn != nil && depth < 3 {
					holders[u.file.Name.Name+"."+u.fn.Name.Name+"/"+id.Name] = append(holders[u.file.Name.Name+"."+u.fn.Name.Name+"/"+id.Name], use{key: u.key})
				}
				return
			case *ast.ValueSpec:
				for _, id := range x.Names {
					h := u.file.Name.Name + "." + id.Name
					if u.fn != nil {
						h = u.file.Name.Name + "." + u.fn.Name.Name + "/" + id.Name
					}
					if depth < 3 {
						holders[h] = append(holders[h], use{key: u.key})
					}
				}
				return
			case *ast.ReturnStmt:
				if u.fn != nil && depth < 3 {
					holders[u.file.Name.Name+"."+u.fn.Name.Name] = append(holders[u.file.Name.Name+"."+u.fn.Name.Name], use{key: u.key})
				}
				return
			case *ast.CaseClause, *ast.SwitchStmt:
				m.read = append(m.read, at(n))
				return
			}
			inner = u.stack[i]
		}
	}
	walk(func(f *ast.File, fn *ast.FuncDecl, stack []ast.Node, n ast.Node) {
		switch x := n.(type) {
		case *ast.CallExpr:
			if called := name(x.Fun); (called == "Marker" || called == "CallMarker") && len(x.Args) == 1 {
				if s, ok := literal(x.Args[0]); ok && markKey(s) != "" {
					key := markKey(s)
					if name(x.Fun) == "CallMarker" {
						key = "call=" + key
					}
					place(use{key: key, stack: stack, fn: fn, file: f}, n, 0)
				}
			}
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return
			}
			s, err := strconv.Unquote(x.Value)
			if _, after, ok := strings.Cut(s, "<!-- workline:"); err == nil && ok && markKey(after) != "" {
				place(use{key: markKey(after), stack: stack, fn: fn, file: f}, n, 0)
			}
		}
	})
	// The names holding a mark, followed to where they are used, a name
	// given a name again too.
	for depth := 1; depth <= 3; depth++ {
		held := holders
		holders = map[string][]use{}
		walk(func(f *ast.File, fn *ast.FuncDecl, stack []ast.Node, n ast.Node) {
			id, ok := n.(*ast.Ident)
			if !ok || len(stack) == 0 {
				return
			}
			switch p := stack[len(stack)-1].(type) {
			case *ast.ValueSpec:
				if slices.Contains(p.Names, id) {
					return
				}
			case *ast.AssignStmt:
				if slices.ContainsFunc(p.Lhs, func(e ast.Expr) bool { return e == ast.Expr(id) }) {
					return
				}
			case *ast.FuncDecl:
				return
			}
			// Its package's name, or the one it is qualified with; a
			// qualified name stands for its whole selector.
			us, up := held[f.Name.Name+"."+id.Name], stack
			if sel, ok := stack[len(stack)-1].(*ast.SelectorExpr); ok {
				if sel.Sel != id {
					return
				}
				us, up = held[name(sel.X)+"."+id.Name], stack[:len(stack)-1]
			} else if fn != nil {
				us = append(slices.Clone(us), held[f.Name.Name+"."+fn.Name.Name+"/"+id.Name]...)
			}
			for _, u := range us {
				place(use{key: u.key, stack: up, fn: fn, file: f}, n, depth)
			}
		})
	}
	return marks
}
