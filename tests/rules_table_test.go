package tests

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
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
// A rule code is found in non-test Go, two ways, and nowhere else:
//
//   - the value of a `Rule:` field in a composite literal, when it is a
//     string literal or a package-level string constant (`RuleHeld`,
//     `verdict.NeedsCode`); a variable or a field passed on (`Rule: rule`,
//     `Rule: f.Rule`) carries a code decided elsewhere and is not a site;
//   - the first result, a string literal, of a `return` in a function whose
//     first result is named `rule` (the backlog's `check…` functions,
//     `(rule, why string)`).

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
	consts := map[string]map[string]string{}
	for _, pf := range files {
		dir := path.Dir(pf.rel)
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
						if consts[dir] == nil {
							consts[dir] = map[string]string{}
						}
						consts[dir][name.Name] = s
					}
				}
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
		add := func(e ast.Expr) {
			if code, ok := value(e); ok && ruleCodeShape.MatchString(code) {
				found[ruleSite{code, pf.rel}] = true
			}
		}
		ast.Inspect(pf.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && k.Name == "Rule" {
					add(n.Value)
				}
			case *ast.FuncDecl:
				if namedRule(n.Type) && n.Body != nil {
					ruleReturns(n.Body, add)
				}
			}
			return true
		})
	}
	return found, nil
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
			if len(n.Results) > 1 {
				if _, ok := stringLit(n.Results[0]); ok {
					add(n.Results[0])
				}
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

// ruleRow is one line of the table.
type ruleRow struct {
	line             int
	code, role, file string
}

// readRulesTable reads the table's lines; a comment or a blank line is none.
func readRulesTable(data string) ([]ruleRow, []string) {
	var rows []ruleRow
	var defects []string
	for i, l := range strings.Split(data, "\n") {
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 3 || f[0] == "" || f[1] == "" || f[2] == "" {
			defects = append(defects, fmt.Sprintf("line %d: want code, role and file, tab-separated: %q", i+1, l))
			continue
		}
		rows = append(rows, ruleRow{i + 1, f[0], f[1], f[2]})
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
		head = append(head, l)
	}
	rows, _ := readRulesTable(data)
	role := map[ruleSite]string{}
	for _, r := range rows {
		if found[ruleSite{r.code, r.file}] {
			role[ruleSite{r.code, r.file}] = r.role
		}
	}
	var sites []ruleSite
	for s := range found {
		sites = append(sites, s)
		if role[s] == "" {
			role[s] = ruleRole(s.file)
		}
	}
	sort.Slice(sites, func(i, j int) bool {
		if sites[i].file != sites[j].file {
			return sites[i].file < sites[j].file
		}
		return sites[i].code < sites[j].code
	})
	var b strings.Builder
	for _, l := range head {
		b.WriteString(l + "\n")
	}
	for _, s := range sites {
		fmt.Fprintf(&b, "%s\t%s\t%s\n", s.code, role[s], s.file)
	}
	return b.String()
}

// ruleRole seeds a new line's role from its file, as the inventory groups
// them: roles/<name>/ is the role's, the backlog, work and the engine's
// backlog.go the product owner's, the rest of the line and the engine the
// engine's; any other package is named by its directory under internal/
// or by cmd.
func ruleRole(file string) string {
	parts := strings.Split(file, "/")
	switch {
	case file == "internal/engine/backlog.go":
		return "product-owner"
	case len(parts) > 2 && parts[0] == "roles":
		return parts[1]
	case len(parts) > 2 && parts[0] == "internal":
		switch parts[1] {
		case "backlog", "work":
			return "product-owner"
		case "line", "engine":
			return "engine"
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
`,
		"internal/backlog/check_test.go": "package backlog\n\nvar _ = struct{ Rule string }{Rule: \"in-a-test\"}\n",
	})
}

const rulesSampleTable = `# code	role	file
no-state	product-owner	internal/backlog/check.go
needs-code	engine	internal/line/hold.go
release-base-red	engine	internal/line/hold.go
release-held	engine	internal/line/hold.go
`

// Given a tree whose table lists its four rule codes, When it is checked,
// Then it passes, and no literal outside the two forms is read as a code.
func TestRulesTableFindsEachForm(t *testing.T) {
	found, err := ruleSites(rulesSample(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 4 {
		t.Errorf("found %v, want the 4 codes of the table", found)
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
	if !strings.HasPrefix(got, "# code\trole\tfile\n") || !strings.Contains(got, "needs-code\ttester\t") || !strings.Contains(got, "no-state\tproduct-owner\t") || strings.Contains(got, "gone") {
		t.Errorf("write gave:\n%s", got)
	}
}
