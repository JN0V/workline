package tests

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The inventory of the sentences the engine writes for a person to read
// (docs/adr/0078, its second decision): found by reading the code, never listed by hand.
//
// A function writes to the forge when its body builds an intention, a
// finding or a verdict, calls one of the forge's writing methods or
// record.Said, or builds a map with a "body". Every function it calls
// that returns text is a writer too, and so on; a package's constant or
// variable a writer names is its text as well. Each string of at least
// visibleWords words in a writer is one template, but an error's text, a
// regexp and a flag's help.

// visibleWords is how many words make a string a sentence to class.
const visibleWords = 4

// visibleClasses are what a listed template may be: a judgement stated in
// a role's name, a question put to a role or a person. A mechanical fact
// is not listed.
var visibleClasses = []string{"judgement", "question"}

// visibleSinkTypes are the composite types whose text reaches a person: an
// intention applied on the forge, a finding and a verdict in a check's
// summary.
var visibleSinkTypes = map[string]bool{"Intention": true, "Finding": true, "Verdict": true}

// visibleSinkCalls are the calls that write on the forge, by their name.
var visibleSinkCalls = map[string]bool{
	"Said": true, "Comment": true, "Sticky": true, "Renew": true, "OpenIssue": true, "KeepIssue": true,
	"SetBody": true, "SetTitle": true, "OpenMergeRequest": true, "CloseMergeRequest": true,
	"DescribeMergeRequest": true, "RetitleMergeRequest": true,
}

// visibleSkipCalls are the calls whose strings no person reads on the
// forge: an error's text (the job's log), a regexp, a flag's help.
var visibleSkipCalls = map[string]bool{
	"errors.New": true, "fmt.Errorf": true, "regexp.MustCompile": true, "regexp.Compile": true,
	"fs.String": true, "fs.Bool": true, "fs.Int": true, "fs.Var": true, "exec.Command": true,
}

// visibleSeeds are writers the call graph does not reach, each with how
// its text reaches a person. The graph follows a method by its name in
// the caller's folder only: following one by name into every imported
// package as well adds some 60 functions that merely share a name
// (Comment, Guarded, Body…), and telling them apart needs the types. So
// the few reached that way before the issue's record left backlog
// (#1211, M7b) are named here; a seed renamed, moved or gone fails the
// test. The repository's check passes them; a sample tree passes none.
type visibleSeed struct{ file, name string }

var visibleSeeds = []visibleSeed{
	// The line of an act kept in record.Did, which the role's comment
	// lists (linkComments links its Below). It was reached through
	// record.State's method wrote, of the same name, then in backlog;
	// the graph follows calls, not a text kept in a field.
	{"roles/product-owner/code/acts/undo.go", "wrote"},
	// The why of an older proof, kept in record.Symptom: the product
	// owner sets it through cfg.Symptom, a function in a field.
	{"roles/product-owner/code/acts/parent.go", "SymptomSince"},
	// What an issue spent against its normal, in the product owner's
	// size question: it reads it through contract.SpentSaid, a function
	// in a variable the engine's command sets.
	{"internal/line/states/backstop.go", "SpentSaid"},
	// What a round is told of a test red on the merge of its base, kept
	// in devmark.Asked's Detail, which roundTask writes into its task.
	{"roles/developer/code/conflict.go", "mergeReds"},
}

var visibleWord = regexp.MustCompile(`[A-Za-z][a-z']+`)

// visibleEntry is one template: where it is written, and its text.
type visibleEntry struct {
	File, Func, Text string
}

func (e visibleEntry) key() string {
	return e.File + "\t" + e.Func + "\t" + strconv.Quote(e.Text)
}

// visibleDecl is a function, or a package's constant or variable.
type visibleDecl struct {
	file, name string
	node       ast.Node
	text       bool              // a function returning text
	sink       bool              // a function writing to the forge
	imports    map[string]string // a file's import names to their folders
}

// personVisible lists every template under root's cmd, internal and
// roles, sorted, following seeds as writers too.
func personVisible(root string, seeds []visibleSeed) ([]visibleEntry, error) {
	decls := map[string][]*visibleDecl{} // by folder, then name
	byName := func(dir, name string) []*visibleDecl {
		var out []*visibleDecl
		for _, d := range decls[dir] {
			if d.name == name {
				out = append(out, d)
			}
		}
		return out
	}
	for _, top := range []string{"cmd", "internal", "roles"} {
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
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			folder := filepath.ToSlash(filepath.Dir(rel))
			imports := map[string]string{}
			for _, spec := range file.Imports {
				imp, _ := strconv.Unquote(spec.Path.Value)
				if !strings.HasPrefix(imp, modulePath+"/") {
					continue
				}
				name := imp[strings.LastIndex(imp, "/")+1:]
				if spec.Name != nil {
					name = spec.Name.Name
				}
				imports[name] = strings.TrimPrefix(imp, modulePath+"/")
			}
			for _, decl := range file.Decls {
				switch x := decl.(type) {
				case *ast.FuncDecl:
					if x.Body == nil {
						continue
					}
					decls[folder] = append(decls[folder], &visibleDecl{file: rel, name: x.Name.Name, node: x,
						text: returnsText(x.Type), sink: writesToForge(x.Body), imports: imports})
				case *ast.GenDecl:
					for _, spec := range x.Specs {
						if v, ok := spec.(*ast.ValueSpec); ok {
							for _, n := range v.Names {
								decls[folder] = append(decls[folder], &visibleDecl{file: rel, name: n.Name, node: v, imports: imports})
							}
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	// What a writer names is written too: the functions returning text it
	// calls (a method by its name, in its package), the constants and variables it reads.
	seen := map[*visibleDecl]bool{}
	var queue []*visibleDecl
	add := func(d *visibleDecl) {
		if !seen[d] {
			seen[d] = true
			queue = append(queue, d)
		}
	}
	for _, l := range decls {
		for _, d := range l {
			if d.sink {
				add(d)
			}
		}
	}
	for _, s := range seeds {
		found := false
		for _, d := range byName(filepath.Dir(s.file), s.name) {
			if d.file == s.file {
				add(d)
				found = true
			}
		}
		if found {
			continue
		}
		if !slices.ContainsFunc(decls[filepath.Dir(s.file)], func(d *visibleDecl) bool { return d.file == s.file }) {
			return nil, fmt.Errorf("visibleSeeds: the seed {%s, %s} names a file that is gone (moved or renamed?); fix the seed to where %s now lives, or drop it", s.file, s.name, s.name)
		}
		return nil, fmt.Errorf("visibleSeeds: %s has no %s; fix the seed to follow it, or drop it", s.file, s.name)
	}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		folder := filepath.ToSlash(filepath.Dir(d.file))
		called := map[*ast.Ident]bool{}
		follow := func(o *visibleDecl, call bool) {
			if _, fn := o.node.(*ast.FuncDecl); !fn || call && o.text {
				add(o)
			}
		}
		ast.Inspect(d.node, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				switch f := x.Fun.(type) {
				case *ast.Ident:
					called[f] = true
				case *ast.SelectorExpr:
					called[f.Sel] = true
				}
			case *ast.Ident:
				for _, o := range byName(folder, x.Name) {
					follow(o, called[x])
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && d.imports[pkg.Name] != "" {
					for _, o := range byName(d.imports[pkg.Name], x.Sel.Name) {
						follow(o, called[x.Sel])
					}
					return false
				}
			}
			return true
		})
	}
	set := map[string]visibleEntry{}
	for d := range seen {
		name := d.name
		if _, fn := d.node.(*ast.FuncDecl); !fn {
			name = "(package)"
		}
		for _, text := range templates(d.node) {
			e := visibleEntry{File: d.file, Func: name, Text: text}
			set[e.key()] = e
		}
	}
	out := make([]visibleEntry, 0, len(set))
	for _, e := range set {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key() < out[j].key() })
	return out, nil
}

// returnsText says a function returns text, or what carries it to the
// forge: a string, strings, an intention, a finding, a verdict, a map.
func returnsText(t *ast.FuncType) bool {
	if t.Results == nil {
		return false
	}
	found := false
	for _, r := range t.Results.List {
		ast.Inspect(r.Type, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Ident:
				found = found || x.Name == "string" || visibleSinkTypes[x.Name]
			case *ast.MapType:
				found = true
			}
			return true
		})
	}
	return found
}

// writesToForge says a function's body holds one of the sinks.
func writesToForge(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			found = found || visibleSinkTypes[lastName(x.Type)]
			for _, el := range x.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if k, ok := kv.Key.(*ast.BasicLit); ok && k.Value == `"body"` {
						found = true
					}
				}
			}
		case *ast.CallExpr:
			found = found || visibleSinkCalls[lastName(x.Fun)]
		}
		return !found
	})
	return found
}

// lastName is the last name of a type or a called function: Said of
// record.Said, Intention of []intent.Intention.
func lastName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.ArrayType:
		return lastName(x.Elt)
	case *ast.StarExpr:
		return lastName(x.X)
	}
	return ""
}

// calledName is a call's function as written: fmt.Errorf, errors.New.
func calledName(c *ast.CallExpr) string {
	if s, ok := c.Fun.(*ast.SelectorExpr); ok {
		if x, ok := s.X.(*ast.Ident); ok {
			return x.Name + "." + s.Sel.Name
		}
	}
	return ""
}

// templates are the sentences under a node: each string of visibleWords
// words or more, outside the calls no person reads.
func templates(node ast.Node) []string {
	var out []string
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if visibleSkipCalls[calledName(x)] {
				return false
			}
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return true
			}
			if s, err := strconv.Unquote(x.Value); err == nil && len(visibleWord.FindAllString(s, -1)) >= visibleWords {
				out = append(out, s)
			}
		}
		return true
	})
	return out
}

// readInventory reads the classification file: the judgement count it
// records, and each template's class by its key.
func readInventory(data string) (recorded int, classes map[string]string, err error) {
	classes = map[string]string{}
	recorded = -1
	for i, line := range strings.Split(strings.TrimRight(data, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "# judgements: "):
			if recorded, err = strconv.Atoi(strings.TrimPrefix(line, "# judgements: ")); err != nil {
				return 0, nil, fmt.Errorf("line %d: %w", i+1, err)
			}
		case line == "" || strings.HasPrefix(line, "#"):
		default:
			class, key, ok := strings.Cut(line, "\t")
			if !ok || strings.Count(key, "\t") != 2 {
				return 0, nil, fmt.Errorf("line %d: want class, file, function and text, tab-separated", i+1)
			}
			classes[key] = class
		}
	}
	if recorded < 0 {
		return 0, nil, fmt.Errorf("no `# judgements: <n>` line")
	}
	return recorded, classes, nil
}

// checkInventory compares the templates found with the classification
// file, and returns one line per defect: a class unknown, a line for a
// template no longer written, a judgement count that differs from the one
// recorded. A template not listed is a fact: no defect.
func checkInventory(found []visibleEntry, data string) ([]string, error) {
	recorded, classes, err := readInventory(data)
	if err != nil {
		return nil, err
	}
	var defects []string
	judgements := 0
	keys := map[string]bool{}
	for _, e := range found {
		keys[e.key()] = true
		switch class := classes[e.key()]; class {
		case "", "question":
		case "judgement":
			judgements++
		default:
			defects = append(defects, fmt.Sprintf("class %q is none of %s: %s, %s: %q", class, strings.Join(visibleClasses, ", "), e.File, e.Func, e.Text))
		}
	}
	var gone []string
	for key, class := range classes {
		if keys[key] {
			continue
		}
		advice := "delete its line"
		if class == "judgement" {
			advice = "if it was reworded, list its new wording as a judgement; if it is gone, delete its line"
		}
		gone = append(gone, "no longer written, "+advice+": "+strings.ReplaceAll(key, "\t", ", "))
	}
	sort.Strings(gone)
	defects = append(defects, gone...)
	switch {
	case judgements > recorded:
		defects = append(defects, fmt.Sprintf("%d judgements, above the %d recorded: the count only goes down; say the fact, or put the question to the role", judgements, recorded))
	case judgements < recorded:
		defects = append(defects, fmt.Sprintf("%d judgements, under the %d recorded: list a reworded judgement's new wording, or lower `# judgements:` to %d", judgements, recorded, judgements))
	}
	return defects, nil
}

// baseRecorded is the judgement count the inventory records at the merge
// base of HEAD with origin/main, in the repository at root; false when
// that cannot be read (no origin/main, no such file there yet). onMain
// says whether origin/main itself holds the file.
func baseRecorded(root string) (count int, ok, onMain bool) {
	onMain = exec.Command("git", "-C", root, "cat-file", "-e", "origin/main:tests/"+inventoryFile).Run() == nil
	base, err := exec.Command("git", "-C", root, "merge-base", "HEAD", "origin/main").Output()
	if err != nil {
		return 0, false, onMain
	}
	data, err := exec.Command("git", "-C", root, "show", strings.TrimSpace(string(base))+":tests/"+inventoryFile).Output()
	if err != nil {
		return 0, false, onMain
	}
	recorded, _, err := readInventory(string(data))
	return recorded, err == nil, onMain
}

// baseSkipped is what a comparison with main that could not be made
// does: a defect in CI once main holds the file, or when CI cannot tell
// whether it does (no origin/main); a log line elsewhere, or while main
// does not hold it yet.
func baseSkipped(ci, onMain, mainRead bool) (defect bool) {
	return ci && (onMain || !mainRead)
}

// inCI says whether the tests run in continuous integration: GitHub
// Actions sets GITHUB_ACTIONS, most others CI.
func inCI() bool {
	return os.Getenv("GITHUB_ACTIONS") == "true" || os.Getenv("CI") != ""
}

// mainReadable says whether origin/main names a commit at root.
func mainReadable(root string) bool {
	return exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", "origin/main^{commit}").Run() == nil
}

// raisedFromBase is the defect of a count recorded above main's: one
// change can raise both a judgement and the count beside it, never main's.
func raisedFromBase(data string, base int) string {
	recorded, _, err := readInventory(data)
	if err != nil || recorded <= base {
		return ""
	}
	return fmt.Sprintf("`# judgements:` %d, above the %d main records at the merge base: the count only goes down; say the fact, or put the question to the role", recorded, base)
}

// writeInventory is the classification file for the templates found:
// each listed in data keeps its line, one no longer written goes.
func writeInventory(found []visibleEntry, data string) string {
	_, classes, _ := readInventory(data)
	var b strings.Builder
	judgements := 0
	for _, e := range found {
		class := classes[e.key()]
		if class == "" {
			continue
		}
		if class == "judgement" {
			judgements++
		}
		b.WriteString(class + "\t" + e.key() + "\n")
	}
	return inventoryHead + fmt.Sprintf("# judgements: %d\n", judgements) + b.String()
}

// inventoryHead opens the classification file.
const inventoryHead = `# The judgements and questions the engine writes for a person to read.
# One a line: class, file, function, text, tab-separated. A class is
# judgement (a reason or a next step stated in a role's name) or
# question (put to a role or a person); a fact (what the engine
# observed) is not listed.
# tests/person_visible_test.go finds the sentences in the code and fails
# on a line no longer written; the judgement count only goes down, never
# above the one main records at the merge base. A judgement left
# unlisted is caught by review, not by the test.
# Written anew, lines no longer written dropped: WORKLINE_INVENTORY=write go test ./tests -run TestPersonVisibleInventory
`
