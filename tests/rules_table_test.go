package tests

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The rules table (docs/adr/0078, phase 4): every rule code the engine and
// the roles decide, its role, and the file that decides it. A move edits the
// file column in the same pull request; a rule cut removes its line; a rule
// added adds one. The count per role is `cut -f2 tests/rules.tsv | sort | uniq -c`.
//
// A rule code is found in non-test Go as a string literal or a
// package-level string constant (`RuleHeld`, `verdict.NeedsCode`), and
// nowhere else:
//
//   - the value of a `Rule:` or `rule:` field in a composite literal;
//   - assigned to `rule` or to a field `x.rule`/`x.Rule` (`rule, then :=
//     "merge-red", …`); a `map[…]string{…}[k]` gives each of its values;
//   - the first result of a `return` in a function whose first result is
//     named rule (the backlog's `check…` functions, `(rule, why string)`),
//     or in a function named rule;
//   - the `rule` argument of a helper that puts its parameter rule in a
//     rule field, or hands it to such a helper: a function, a method (of
//     any package, called on a value: `o.Finding(rule, …)`), a
//     func literal in a variable (`refuse := func(rule, where, msg
//     string)`), or a func-typed parameter or field (`say func(rule,
//     level, msg string)`). A helper that only reads its rule (`toldOf`)
//     decides nothing.
//
// A variable or a field passed on (`Rule: f.Rule`, `Rule: g.Lens`) carries a
// code decided elsewhere and is not a site. A code built at run time, a
// literal and a value joined by `+`, is listed in the table's header with
// `*` where the run fills it in.

// rulesTableFile is the table, beside this test.
const rulesTableFile = "rules.tsv"

// rulesModule is the module path imports are resolved against.
const rulesModule = "github.com/JN0V/workline"

// ruleCodeShape is what a rule code looks like.
var ruleCodeShape = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Given the repository's code, When its rule codes are found, Then each
// (code, file) has one line in the table, and each line's file still holds
// its code.
func TestRulesTable(t *testing.T) {
	found, err := ruleSites("..")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("WORKLINE_RULES") == "write" {
		data, _ := os.ReadFile(rulesTableFile)
		if err := os.WriteFile(rulesTableFile, []byte(writeRulesTable(found, string(data))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(rulesTableFile)
	if err != nil {
		t.Fatal(err)
	}
	if defects := checkRulesTable(found, string(data)); len(defects) > 0 {
		t.Errorf("%s: %d defects; a rule code added, cut or moved changes its line (WORKLINE_RULES=write go test -run TestRulesTable ./tests/ seeds new lines):\n%s",
			rulesTableFile, len(defects), strings.Join(defects, "\n"))
	}
}

// ruleSite is one rule code decided in one file.
type ruleSite struct{ code, file string }

// ruleSites finds every (code, file) of the Go code under root, the tests
// and testdata aside. Files are slash paths relative to root.
func ruleSites(root string) (map[ruleSite]bool, error) {
	type parsed struct {
		rel  string
		file *ast.File
	}
	var files []parsed
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			name := d.Name()
			if rel != "." && (strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor" || rel == "tests") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files = append(files, parsed{rel, f})
		return nil
	})
	if err != nil {
		return nil, err
	}
	// consts: a package's directory, then a constant's name, to its value.
	// takes: a package's directory, then a function's name, to the place of
	// its parameter named rule: a function, a method, a func literal held
	// in a variable, or a func-typed parameter or field (`say func(rule,
	// level, msg string)`).
	consts := map[string]map[string]string{}
	takes := map[string]map[string]int{}
	type helper struct {
		dir, name string
		at        int
		body      *ast.BlockStmt
		method    bool
	}
	var helpers []helper
	for _, pf := range files {
		dir := path.Dir(pf.rel)
		if consts[dir] == nil {
			consts[dir], takes[dir] = map[string]string{}, map[string]int{}
		}
		for _, decl := range pf.file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					if s, ok := stringLit(vs.Values[i]); ok {
						consts[dir][name.Name] = s
					}
				}
			}
		}
		ast.Inspect(pf.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if i := ruleParam(n.Type); i >= 0 && n.Body != nil {
					helpers = append(helpers, helper{dir, n.Name.Name, i, n.Body, n.Recv != nil})
				}
			case *ast.Field:
				// A func-typed parameter or field has no body: what it is
				// given is said (`say func(rule, level, msg string)`).
				if ft, ok := n.Type.(*ast.FuncType); ok {
					if i := ruleParam(ft); i >= 0 {
						for _, name := range n.Names {
							takes[dir][name.Name] = i
						}
					}
				}
			case *ast.AssignStmt:
				for i, r := range n.Rhs {
					if fl, ok := r.(*ast.FuncLit); ok && len(n.Lhs) == len(n.Rhs) {
						if id, ok := n.Lhs[i].(*ast.Ident); ok {
							if p := ruleParam(fl.Type); p >= 0 {
								helpers = append(helpers, helper{dir, id.Name, p, fl.Body, false})
							}
						}
					}
				}
			}
			return true
		})
	}
	// A helper takes a rule when its parameter rule is put in a rule field,
	// or handed to a helper that does; one that only reads it (`toldOf`,
	// `sized`) decides nothing.
	// methods: a method that takes a rule, by its name, for a call on a
	// value of another package (`o.Finding("subject-length", …)`).
	methods := map[string]int{}
	for more := true; more; {
		more = false
		for _, h := range helpers {
			if _, ok := takes[h.dir][h.name]; ok {
				continue
			}
			known := maps.Clone(methods)
			maps.Copy(known, takes[h.dir])
			if passesRule(h.body, known) {
				takes[h.dir][h.name] = h.at
				if h.method {
					methods[h.name] = h.at
				}
				more = true
			}
		}
	}
	found := map[ruleSite]bool{}
	for _, pf := range files {
		dir := path.Dir(pf.rel)
		imports := map[string]string{} // name in the file to the package's directory
		for _, im := range pf.file.Imports {
			ip, _ := strconv.Unquote(im.Path.Value)
			if !strings.HasPrefix(ip, rulesModule+"/") {
				continue
			}
			name := path.Base(ip)
			if im.Name != nil {
				name = im.Name.Name
			}
			imports[name] = strings.TrimPrefix(ip, rulesModule+"/")
		}
		value := func(e ast.Expr) (string, bool) {
			switch v := e.(type) {
			case *ast.Ident:
				s, ok := consts[dir][v.Name]
				return s, ok
			case *ast.SelectorExpr:
				x, ok := v.X.(*ast.Ident)
				if !ok {
					return "", false
				}
				s, ok := consts[imports[x.Name]][v.Sel.Name]
				return s, ok && imports[x.Name] != ""
			}
			return stringLit(e)
		}
		var add func(e ast.Expr)
		add = func(e ast.Expr) {
			switch v := e.(type) {
			case *ast.BinaryExpr:
				// "too-large-to-" + kind: built at run time, said in the
				// table's header.
				if v.Op != token.ADD {
					return
				}
				if prefix, ok := value(v.X); ok && ruleCodeShape.MatchString(prefix+"x") {
					found[ruleSite{prefix + "*", pf.rel}] = true
				} else if suffix, ok := value(v.Y); ok && ruleCodeShape.MatchString("x"+suffix) {
					found[ruleSite{"*" + suffix, pf.rel}] = true
				}
				return
			case *ast.IndexExpr:
				// map[string]string{a: "verdict-red", …}[class]
				if cl, ok := v.X.(*ast.CompositeLit); ok {
					for _, el := range cl.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							add(kv.Value)
						}
					}
				}
				return
			}
			if code, ok := value(e); ok && ruleCodeShape.MatchString(code) {
				found[ruleSite{code, pf.rel}] = true
			}
		}
		ast.Inspect(pf.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && isRuleName(k.Name) {
					add(n.Value)
				}
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for i, l := range n.Lhs {
						if isRuleName(assigned(l)) {
							add(n.Rhs[i])
						}
					}
				}
			case *ast.ValueSpec:
				for i, name := range n.Names {
					if isRuleName(name.Name) && i < len(n.Values) {
						add(n.Values[i])
					}
				}
			case *ast.CallExpr:
				var at int
				var ok bool
				switch f := n.Fun.(type) {
				case *ast.Ident:
					at, ok = takes[dir][f.Name]
				case *ast.SelectorExpr:
					if x, isPkg := f.X.(*ast.Ident); isPkg && imports[x.Name] != "" {
						at, ok = takes[imports[x.Name]][f.Sel.Name]
					} else if at, ok = takes[dir][f.Sel.Name]; !ok {
						at, ok = methods[f.Sel.Name]
					}
				}
				if ok && at < len(n.Args) {
					add(n.Args[at])
				}
			case *ast.FuncDecl:
				if (namedRule(n.Type) || n.Name.Name == "rule") && n.Body != nil {
					ruleReturns(n.Body, add)
				}
			}
			return true
		})
	}
	return found, nil
}

// isRuleName says whether a field or variable holds a rule code.
func isRuleName(name string) bool { return name == "Rule" || name == "rule" }

// assigned is the name an assignment writes: `rule` or `x.rule`.
func assigned(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return v.Sel.Name
	}
	return ""
}

// passesRule says whether body puts the identifier rule in a rule field
// (`Rule: rule`, `f.rule = rule`) or hands it to a helper of takes.
func passesRule(body *ast.BlockStmt, takes map[string]int) bool {
	isRule := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && id.Name == "rule"
	}
	passes := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.KeyValueExpr:
			if k, ok := n.Key.(*ast.Ident); ok && isRuleName(k.Name) && isRule(n.Value) {
				passes = true
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i, l := range n.Lhs {
					if _, sel := l.(*ast.SelectorExpr); sel && isRuleName(assigned(l)) && isRule(n.Rhs[i]) {
						passes = true
					}
				}
			}
		case *ast.CallExpr:
			name := ""
			switch f := n.Fun.(type) {
			case *ast.Ident:
				name = f.Name
			case *ast.SelectorExpr:
				name = f.Sel.Name
			}
			if at, ok := takes[name]; ok && at < len(n.Args) && isRule(n.Args[at]) {
				passes = true
			}
		}
		return !passes
	})
	return passes
}

// ruleParam is the place of a function's parameter named rule, or -1.
func ruleParam(ft *ast.FuncType) int {
	i := 0
	for _, f := range ft.Params.List {
		if len(f.Names) == 0 {
			i++
			continue
		}
		for _, name := range f.Names {
			if name.Name == "rule" {
				return i
			}
			i++
		}
	}
	return -1
}

// namedRule says whether a function's first result is named rule.
func namedRule(ft *ast.FuncType) bool {
	if ft.Results == nil || len(ft.Results.List) == 0 || len(ft.Results.List[0].Names) == 0 {
		return false
	}
	return ft.Results.List[0].Names[0].Name == "rule"
}

// ruleReturns passes the first result of each return of body to add, the
// returns of nested function literals aside.
func ruleReturns(body *ast.BlockStmt, add func(ast.Expr)) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) > 0 {
				add(n.Results[0])
			}
		}
		return true
	})
}

// stringLit is the value of a string literal.
func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// ruleRow is one line of the table; a code built at run time (`*` where
// the run fills it in) is listed in the header, `#\t<code>\t<file>`, with
// no role.
type ruleRow struct {
	line             int
	code, role, file string
	built            bool
}

// builtRow is the header's form of a code built at run time.
const builtRow = "#\t"

// readRulesTable reads the table's lines; a comment or a blank line is none.
func readRulesTable(data string) ([]ruleRow, []string) {
	var rows []ruleRow
	var defects []string
	for i, l := range strings.Split(data, "\n") {
		if strings.HasPrefix(l, builtRow) {
			f := strings.Split(strings.TrimPrefix(l, builtRow), "\t")
			if len(f) != 2 || !strings.Contains(f[0], "*") || f[1] == "" {
				defects = append(defects, fmt.Sprintf("line %d: a code built at run time wants `#\\t<code with *>\\t<file>`: %q", i+1, l))
				continue
			}
			rows = append(rows, ruleRow{i + 1, f[0], "", f[1], true})
			continue
		}
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 3 || f[0] == "" || f[1] == "" || f[2] == "" {
			defects = append(defects, fmt.Sprintf("line %d: want code, role and file, tab-separated: %q", i+1, l))
			continue
		}
		if strings.Contains(f[0], "*") {
			defects = append(defects, fmt.Sprintf("line %d: %s is built at run time: list it in the header, `#\\t%s\\t%s`", i+1, f[0], f[0], f[2]))
			continue
		}
		rows = append(rows, ruleRow{i + 1, f[0], f[1], f[2], false})
	}
	return rows, defects
}

// checkRulesTable lists what differs between the code and the table.
func checkRulesTable(found map[ruleSite]bool, data string) []string {
	rows, defects := readRulesTable(data)
	listed := map[ruleSite]int{}
	for _, r := range rows {
		s := ruleSite{r.code, r.file}
		if at, ok := listed[s]; ok {
			defects = append(defects, fmt.Sprintf("line %d: %s in %s is listed already at line %d", r.line, r.code, r.file, at))
			continue
		}
		listed[s] = r.line
		if !found[s] {
			defects = append(defects, fmt.Sprintf("line %d: %s is not decided in %s: fix the file, or remove the line if the rule is cut", r.line, r.code, r.file))
		}
	}
	var missing []string
	for s := range found {
		if _, ok := listed[s]; !ok {
			if strings.Contains(s.code, "*") {
				missing = append(missing, fmt.Sprintf("%s in %s, built at run time, is not in the header: add `#\\t%s\\t%s`", s.code, s.file, s.code, s.file))
				continue
			}
			missing = append(missing, fmt.Sprintf("%s in %s has no line: add `%s\\t%s\\t%s`", s.code, s.file, s.code, ruleRole(s.file), s.file))
		}
	}
	sort.Strings(missing)
	return append(defects, missing...)
}

// writeRulesTable keeps the table's lines still true and adds a line, with
// its seeded role, for each site the table lacks; sorted by file, then code.
func writeRulesTable(found map[ruleSite]bool, data string) string {
	var head []string
	for _, l := range strings.Split(data, "\n") {
		if !strings.HasPrefix(l, "#") {
			break
		}
		if !strings.HasPrefix(l, builtRow) {
			head = append(head, l)
		}
	}
	rows, _ := readRulesTable(data)
	role := map[ruleSite]string{}
	for _, r := range rows {
		if found[ruleSite{r.code, r.file}] {
			role[ruleSite{r.code, r.file}] = r.role
		}
	}
	var sites, built []ruleSite
	for s := range found {
		if strings.Contains(s.code, "*") {
			built = append(built, s)
			continue
		}
		sites = append(sites, s)
		if role[s] == "" {
			role[s] = ruleRole(s.file)
		}
	}
	for _, l := range [][]ruleSite{sites, built} {
		sort.Slice(l, func(i, j int) bool {
			if l[i].file != l[j].file {
				return l[i].file < l[j].file
			}
			return l[i].code < l[j].code
		})
	}
	var b strings.Builder
	for _, l := range head {
		b.WriteString(l + "\n")
	}
	for _, s := range built {
		fmt.Fprintf(&b, "%s%s\t%s\n", builtRow, s.code, s.file)
	}
	for _, s := range sites {
		fmt.Fprintf(&b, "%s\t%s\t%s\n", s.code, role[s], s.file)
	}
	return b.String()
}

// ruleRole seeds a new line's role from its file, as the inventory groups
// them: roles/<name>/ is the role's; the backlog, the issue's record and
// work the product owner's; the commands' report the report's; the rest
// of the line and the runner the engine's; the machine's packages the
// doctor's; base and the checks born in the kit (commitmsg, testdef) the
// kit's; any other check is named by its directory under
// internal/checks, any other package by its directory under internal/,
// or by cmd.
func ruleRole(file string) string {
	parts := strings.Split(file, "/")
	sub := func(i int) string { // the folder at depth i, or "" for a file
		if len(parts) > i+1 {
			return parts[i]
		}
		return ""
	}
	switch {
	case len(parts) > 2 && parts[0] == "roles":
		return parts[1]
	case len(parts) > 3 && parts[0] == "cmd" && parts[2] == "report":
		return "report"
	case len(parts) > 2 && parts[0] == "internal":
		switch parts[1] {
		case "backlog":
			return "product-owner"
		case "line":
			if sub(2) == "issue" && (sub(3) == "record" || sub(3) == "work") {
				return "product-owner"
			}
			return "engine"
		case "runner":
			return "engine"
		case "machine":
			return "doctor"
		case "base":
			return "kit"
		case "checks":
			switch sub(2) {
			case "commitmsg", "testdef":
				return "kit"
			case "":
				return "checks"
			}
			return parts[2]
		}
		return parts[1]
	}
	return parts[0]
}

// rulesSample is a tree with a rule code in each form the finder reads, and
// forms it must not read.
func rulesSample(t *testing.T, extra string) string {
	t.Helper()
	return sampleTree(t, map[string]string{
		"internal/kit/verdict/v.go": "package verdict\n\nconst NeedsCode = \"needs-code\"\n",
		"internal/line/hold.go": `package line

import "github.com/JN0V/workline/internal/kit/verdict"

type Finding struct{ Rule, Message string }

const RuleHeld = "release-held"

func hold(f Finding) []Finding {
	return []Finding{{Rule: "release-base-red"}, {Rule: RuleHeld}, {Rule: verdict.NeedsCode}, {Rule: f.Rule}}
}
` + extra,
		"internal/backlog/check.go": `package backlog

func check(n int) (rule, why string) {
	if n < 0 {
		return "no-state", "not an open issue"
	}
	f := func() (string, string) { return "not-a-rule", "" }
	_, _ = f()
	return "", ""
}

func other() (string, string) { return "not-a-rule-either", "" }

const Unwritten = "answer-unwritten"

func held() (rule, why string) { return Unwritten, "held" }
`,
		"internal/line/forms.go": `package line

type verdictOf struct{ rule, why string }

func say(rule, msg string) { _ = Finding{Rule: rule, Message: msg} }

func told(rule string) bool { return rule != "" }

type follow struct{ warn func(rule, level, msg string) }

func (f follow) rule(n int) string {
	if n > 0 {
		return "rule-method"
	}
	return ""
}

func forms(n int, f follow) {
	_ = verdictOf{rule: "lower-field"}
	var v verdictOf
	v.rule = "field-set"
	rule, why := "var-set", "the why"
	rule = map[int]string{0: "map-red", 1: "map-short"}[n]
	var other = "not-a-rule"
	say("helper-said", why)
	f.warn("field-func-said", "warn", why)
	refuse := func(rule, where string) { say(rule, where) }
	refuse("lit-refused", "here")
	_ = told("only-read")
	_ = Finding{Rule: "built-" + other}
	_ = Finding{Rule: other + "-built"}
	_, _ = rule, f.rule(n)
}
`,
		"internal/backlog/check_test.go": "package backlog\n\nvar _ = struct{ Rule string }{Rule: \"in-a-test\"}\n",
	})
}

const rulesSampleTable = `# code	role	file
#	built-*	internal/line/forms.go
#	*-built	internal/line/forms.go
answer-unwritten	product-owner	internal/backlog/check.go
no-state	product-owner	internal/backlog/check.go
field-func-said	engine	internal/line/forms.go
field-set	engine	internal/line/forms.go
helper-said	engine	internal/line/forms.go
lit-refused	engine	internal/line/forms.go
lower-field	engine	internal/line/forms.go
map-red	engine	internal/line/forms.go
map-short	engine	internal/line/forms.go
rule-method	engine	internal/line/forms.go
var-set	engine	internal/line/forms.go
needs-code	engine	internal/line/hold.go
release-base-red	engine	internal/line/hold.go
release-held	engine	internal/line/hold.go
`

// Given a tree whose table lists its rule codes, one of each form, When it
// is checked, Then it passes, and no literal outside the forms is read as
// a code (a helper that only reads its rule, a variable not named rule).
func TestRulesTableFindsEachForm(t *testing.T) {
	found, err := ruleSites(rulesSample(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 16 {
		t.Errorf("found %v, want the 16 codes of the table", found)
	}
	if d := checkRulesTable(found, rulesSampleTable); len(d) > 0 {
		t.Errorf("defects on a true table: %v", d)
	}
}

// Given a rule code added in the code, When the table has no line for it,
// Then the check fails and names the code, its file and a seeded line.
func TestRulesTableFailsOnACodeWithoutALine(t *testing.T) {
	found, err := ruleSites(rulesSample(t, "\nvar added = Finding{Rule: \"brand-new\"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	d := checkRulesTable(found, rulesSampleTable)
	if len(d) != 1 || !strings.Contains(d[0], "brand-new in internal/line/hold.go has no line") {
		t.Errorf("defects %v, want brand-new named as missing", d)
	}
}

// Given a line pointing to a file that does not decide its code, When it is
// checked, Then the check fails on that line and on the site left unlisted.
func TestRulesTableFailsOnAWrongFile(t *testing.T) {
	found, err := ruleSites(rulesSample(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	table := strings.Replace(rulesSampleTable, "no-state\tproduct-owner\tinternal/backlog/check.go", "no-state\tproduct-owner\tinternal/backlog/backlog.go", 1)
	d := checkRulesTable(found, table)
	if len(d) != 2 || !strings.Contains(d[0], "no-state is not decided in internal/backlog/backlog.go") || !strings.Contains(d[1], "no-state in internal/backlog/check.go has no line") {
		t.Errorf("defects %v, want the wrong file and the unlisted site", d)
	}
}

// Given a table line listed twice or short of a column, When it is
// checked, Then each is a defect.
func TestRulesTableFailsOnABadLine(t *testing.T) {
	found, err := ruleSites(rulesSample(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	d := checkRulesTable(found, rulesSampleTable+"release-held\tengine\tinternal/line/hold.go\nno-role\tinternal/line/hold.go\n")
	if len(d) != 2 {
		t.Errorf("defects %v, want a duplicate and a short line", d)
	}
}

// Given a code built at run time, When the header does not list it, or
// lists it as a line, Then the check fails and names the header line to add.
func TestRulesTableFailsOnABuiltCodeUnlisted(t *testing.T) {
	found, err := ruleSites(rulesSample(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	table := strings.Replace(rulesSampleTable, "#\tbuilt-*\tinternal/line/forms.go\n", "built-*\tengine\tinternal/line/forms.go\n", 1)
	d := checkRulesTable(found, table)
	if len(d) != 2 || !strings.Contains(d[0], "built at run time: list it in the header") || !strings.Contains(d[1], "built-* in internal/line/forms.go, built at run time, is not in the header: add `#\\tbuilt-*\\tinternal/line/forms.go`") {
		t.Errorf("defects %v, want the line refused and the header line named", d)
	}
}

// Given a table with a stale line and a site unlisted, When it is
// rewritten, Then the stale line goes, the site gets its seeded role, and a
// role a person set stays.
func TestRulesTableWrite(t *testing.T) {
	found, err := ruleSites(rulesSample(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	table := strings.Replace(rulesSampleTable, "no-state\tproduct-owner\tinternal/backlog/check.go\n", "gone\tengine\tinternal/line/hold.go\n", 1)
	table = strings.Replace(table, "needs-code\tengine", "needs-code\ttester", 1)
	got := writeRulesTable(found, table)
	if d := checkRulesTable(found, got); len(d) > 0 {
		t.Errorf("defects after a write: %v\n%s", d, got)
	}
	if !strings.HasPrefix(got, "# code\trole\tfile\n#\t*-built\t") || !strings.Contains(got, "needs-code\ttester\t") || !strings.Contains(got, "no-state\tproduct-owner\t") || strings.Contains(got, "gone") {
		t.Errorf("write gave:\n%s", got)
	}
}
