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
// call, and each literal holding `<!-- workline:`; then each is followed
// through the names, struct fields and parameters it is given to.
//
// What it cannot tell: calls and struct fields are known by name, not
// by type, so two structs sharing a field name share its marks, and a
// function of another package that shares a reader's name counts as one;
// a mark handed to a function value, or to a call of a package outside
// this repository the lists do not name, is said "not followed" and
// fails, to be added to the lists by hand.
func TestSeam6_EachMarkWrittenIsRead(t *testing.T) {
	marks := readMarks(t, "../../internal", "../../roles", "../../cmd")
	if len(marks) < 20 {
		t.Fatalf("%d marks found in the code: the listing reads too little", len(marks))
	}
	for _, k := range sortedKeys(marks) {
		m := marks[k]
		t.Logf("%-34s written %d, read %d, a forge call's key %d, not followed %d", k, len(m.written), len(m.read), len(m.keyed), len(m.lost))
	}
	for _, why := range unread(marks) {
		t.Error(why)
	}
}

// The listing catches what it is for: a mark put in a comment's body, one
// that reaches its only use through a struct field or a helper's
// parameter, one whose key only starts like a key that is read; and it
// keeps a mark that is read through the same paths.
func TestSeam6_ListingCatchesPlantedMarks(t *testing.T) {
	const src = `package planted

func marks(f Forge, t Target, kept Kept) {
	// In a comment's body, keyed by another mark: written, never read.
	_ = f.Comment(t, "said\n"+Marker("planted-in-body"), Marker("sticky=planted/key"))
	// Through a struct field, to a comment's body.
	n := note{mark: Marker("planted-in-field")}
	_ = f.Comment(t, "said\n"+n.mark, Marker("sticky=planted/key"))
	// Through a helper's parameter, to a text.
	say(f, t, Marker("planted-in-helper"))
	// A key that only starts like one that is read.
	_ = f.Comment(t, "said <!-- workline:attic -->", Marker("sticky=planted/key"))
	_, _ = kept.Last(Marker("at head=" + "1"))
	// Read back, through a field and through a helper.
	r := seen{tag: Marker("kept-in-field")}
	_ = f.Comment(t, "said\n"+Marker("kept-in-field"), "")
	_, _ = kept.Last(r.tag)
	_ = f.Comment(t, "said\n"+Marker("kept-in-helper"), "")
	look(kept, Marker("kept-in-helper"))
}

type note struct{ mark string }

type seen struct{ tag string }

func say(f Forge, t Target, mark string) { _ = f.Comment(t, "said\n"+mark, "") }

func look(kept Kept, mark string) { _, _ = kept.Last(mark) }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "planted.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	marks := follow(fset, []*ast.File{f})
	got := strings.Join(unread(marks), "\n")
	for _, k := range []string{"planted-in-body", "planted-in-field", "planted-in-helper", "attic"} {
		if !strings.Contains(got, "workline:"+k+"`") {
			t.Errorf("the planted mark %q, written and never read, is not caught:\n%s", k, got)
		}
	}
	for _, k := range []string{"kept-in-field", "kept-in-helper", "sticky=planted/key", "at"} {
		if strings.Contains(got, "workline:"+k+"`") {
			t.Errorf("the mark %q is read back, yet said unread:\n%s", k, got)
		}
	}
}

// unread says each mark written and never read back, and each one the
// listing lost track of.
func unread(marks map[string]*mark) []string {
	keys := sortedKeys(marks)
	// A mark is read where its key is, or a key it extends or that
	// extends it at a separator: `sticky=<role>/<key>` is read as any
	// `sticky`, never `attic` as `at`.
	extends := func(long, short string) bool {
		return long == short || strings.HasPrefix(long, short) && strings.ContainsRune("=/:", rune(long[len(short)]))
	}
	read := func(k string) bool {
		return slices.ContainsFunc(keys, func(o string) bool {
			return (extends(k, o) || extends(o, k)) && len(marks[o].read)+len(marks[o].keyed) > 0
		})
	}
	var out []string
	for _, k := range keys {
		m := marks[k]
		switch {
		case len(m.written) > 0 && !read(k):
			out = append(out, fmt.Sprintf("the mark `<!-- workline:%s` is written (%s) and never read back", k, strings.Join(m.written, ", ")))
		case len(m.lost) > 0 && !read(k):
			out = append(out, fmt.Sprintf("the mark `<!-- workline:%s` is not followed to a reader (%s): name the call it is given to in this test's lists", k, strings.Join(m.lost, ", ")))
		}
	}
	return out
}

func sortedKeys(marks map[string]*mark) []string {
	var keys []string
	for k := range marks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// mark is where one mark is written into a text, read, given to a forge
// call as its key, or lost track of, each as file:line.
type mark struct{ written, read, keyed, lost []string }

// The calls a mark is given to, by their name: readers look for it in
// what the forge holds; a keyed write finds its own earlier comment, call
// or issue by the mark in its key's place, and writes what its other
// arguments hold; texters put it in a text; carriers hand back what they
// are given.
var (
	readers  = regexp.MustCompile(`^(Last|Each|QuoteMeta|Contains|HasPrefix|HasSuffix|Index|LastIndex|Cut|CutPrefix|CutSuffix|Count|Split|SplitN|TrimPrefix|TrimSuffix|ReplaceAll|MustCompile|ClosedWith|EqualFold|Fields)$|^(Read|Parse|Find|Has|Is|Strip|Without)`)
	keyers   = map[string][]int{"Sticky": {2}, "Call": {4, 5}, "KeepOwn": {3}, "OpenIssue": {2}, "CloseMergeRequest": {2}, "Comment": {2}}
	texters  = regexp.MustCompile(`^(Sprintf|Fprintf|Sprint|Fprint|Fprintln|WriteString|Join|Errorf|Inert)$`)
	carriers = regexp.MustCompile(`^(TrimSpace|TrimRight|TrimLeft|string|append|Clone)$`)
)

// markKey is the key a literal starts a mark with, as far as it is
// written out: `sticky=developer` of "sticky=developer/"+key.
func markKey(s string) string {
	if i := strings.IndexAny(s, " %>\"\\`([|"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRight(s, "=/:-")
}

// literal is the string literal an expression starts with.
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
	return follow(fset, files)
}

// site is one place a mark, or a name holding it, stands: the nodes
// around it from the file down, the function it is in (nil at the
// package's level) and its file.
type site struct {
	stack []ast.Node
	fn    *ast.FuncDecl
	file  *ast.File
}

// follow lists the marks of files and what the code does with each.
func follow(fset *token.FileSet, files []*ast.File) map[string]*mark {
	// walk gives every node of the files with the nodes around it.
	walk := func(visit func(s site, n ast.Node)) {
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
				visit(site{stack, fn, f}, n)
				stack = append(stack, n)
				return true
			})
		}
	}
	// The functions of the files, by name: a mark given to one is
	// followed as its parameter.
	funcs := map[string][]site{}
	walk(func(s site, n ast.Node) {
		if d, ok := n.(*ast.FuncDecl); ok {
			funcs[d.Name.Name] = append(funcs[d.Name.Name], site{fn: d, file: s.file})
		}
	})
	marks := map[string]*mark{}
	at := func(n ast.Node) string {
		p := fset.Position(n.Pos())
		return fmt.Sprintf("%s:%d", strings.TrimPrefix(p.Filename, "../../"), p.Line)
	}
	// holders are the names a mark is given: `pkg.name` at a package's
	// level or for the function returning it, `pkg.func/name` for a
	// local or a parameter, `.name` for a struct field.
	holders := map[string][]string{}
	hold := func(h, key string) {
		if !slices.Contains(holders[h], key) {
			holders[h] = append(holders[h], key)
		}
	}
	// place says what the code around a mark at n, or around a name
	// holding it, does with it.
	place := func(key string, s site, n ast.Node) {
		m := marks[key]
		if m == nil {
			m = &mark{}
			marks[key] = m
		}
		pkg := s.file.Name.Name
		local := func(id string) string {
			if s.fn == nil {
				return pkg + "." + id
			}
			return pkg + "." + s.fn.Name.Name + "/" + id
		}
		inner := n
		for i := len(s.stack) - 1; i >= 0; i-- {
			switch x := s.stack[i].(type) {
			case *ast.CallExpr:
				arg := slices.IndexFunc(x.Args, func(e ast.Expr) bool { return ast.Node(e) == inner })
				switch fn := name(x.Fun); {
				case fn == "Marker" || fn == "CallMarker" || arg < 0:
				case fn == "Sprintf" && arg == 0: // the mark, its values filled in
				case carriers.MatchString(fn):
				case readers.MatchString(fn):
					m.read = append(m.read, at(n))
					return
				case keyers[fn] != nil && slices.Contains(keyers[fn], arg):
					m.keyed = append(m.keyed, at(n))
					return
				case keyers[fn] != nil || texters.MatchString(fn):
					m.written = append(m.written, at(n))
					return
				default: // a function of the files: followed as its parameter
					found := false
					for _, d := range funcs[fn] {
						var params []string
						for _, p := range d.fn.Type.Params.List {
							for _, id := range p.Names {
								params = append(params, id.Name)
							}
						}
						if arg < len(params) {
							hold(d.file.Name.Name+"."+d.fn.Name.Name+"/"+params[arg], key)
							found = true
						}
					}
					if !found {
						m.lost = append(m.lost, at(n)+" "+fn)
					}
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
				for j, r := range x.Rhs {
					if ast.Node(r) != inner || j >= len(x.Lhs) {
						continue
					}
					switch l := x.Lhs[j].(type) {
					case *ast.Ident:
						hold(local(l.Name), key)
					case *ast.SelectorExpr:
						hold("."+l.Sel.Name, key)
					}
				}
				return
			case *ast.ValueSpec:
				for _, id := range x.Names {
					hold(local(id.Name), key)
				}
				return
			case *ast.KeyValueExpr:
				if id, ok := x.Key.(*ast.Ident); ok && x.Value == inner {
					if _, lit := s.stack[i-1].(*ast.CompositeLit); lit {
						hold("."+id.Name, key)
						return
					}
				}
			case *ast.ReturnStmt:
				if s.fn != nil {
					hold(pkg+"."+s.fn.Name.Name, key)
				}
				return
			case *ast.CaseClause, *ast.SwitchStmt:
				m.read = append(m.read, at(n))
				return
			}
			inner = s.stack[i]
		}
	}
	walk(func(s site, n ast.Node) {
		switch x := n.(type) {
		case *ast.CallExpr:
			if called := name(x.Fun); (called == "Marker" || called == "CallMarker") && len(x.Args) == 1 {
				if lit, ok := literal(x.Args[0]); ok && markKey(lit) != "" {
					key := markKey(lit)
					if called == "CallMarker" {
						key = "call=" + key
					}
					place(key, s, n)
				}
			}
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return
			}
			lit, err := strconv.Unquote(x.Value)
			if _, after, ok := strings.Cut(lit, "<!-- workline:"); err == nil && ok && markKey(after) != "" {
				place(markKey(after), s, n)
			}
		}
	})
	// The names holding a mark, followed to where they are used, a name
	// given a name again too: until no new name holds a mark.
	seen := map[string]bool{}
	for range 6 {
		held := map[string][]string{}
		for h, keys := range holders {
			for _, k := range keys {
				if !seen[h+"\x00"+k] {
					seen[h+"\x00"+k] = true
					held[h] = append(held[h], k)
				}
			}
		}
		if len(held) == 0 {
			break
		}
		walk(func(s site, n ast.Node) {
			id, ok := n.(*ast.Ident)
			if !ok || len(s.stack) == 0 {
				return
			}
			pkg, up := s.file.Name.Name, s.stack
			var keys []string
			switch p := s.stack[len(s.stack)-1].(type) {
			case *ast.ValueSpec:
				if slices.Contains(p.Names, id) {
					return
				}
			case *ast.AssignStmt:
				if slices.ContainsFunc(p.Lhs, func(e ast.Expr) bool { return e == ast.Expr(id) }) {
					return
				}
			case *ast.FuncDecl, *ast.Field, *ast.KeyValueExpr:
				if kv, ok := p.(*ast.KeyValueExpr); !ok || kv.Key == ast.Expr(id) {
					return
				}
			case *ast.SelectorExpr:
				if p.Sel != id {
					return
				}
				// A qualified name, or a field, stands for its selector.
				up = s.stack[:len(s.stack)-1]
				if len(up) > 0 {
					if a, ok := up[len(up)-1].(*ast.AssignStmt); ok && slices.ContainsFunc(a.Lhs, func(e ast.Expr) bool { return e == ast.Expr(p) }) {
						return
					}
				}
				keys = append(slices.Clone(held[name(p.X)+"."+id.Name]), held["."+id.Name]...)
				n = p
			}
			if n == ast.Node(id) {
				keys = slices.Clone(held[pkg+"."+id.Name])
				if s.fn != nil {
					keys = append(keys, held[pkg+"."+s.fn.Name.Name+"/"+id.Name]...)
				}
			}
			for _, k := range keys {
				place(k, site{up, s.fn, s.file}, n)
			}
		})
	}
	return marks
}
