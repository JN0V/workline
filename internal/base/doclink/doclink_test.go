package doclink

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// root is the repository's root, from this package's folder.
const root = "../../.."

// Every key the table holds names a file that exists, and its anchor a
// heading of that file or an id it declares: a page moved or a heading
// reworded fails here, not in a person's browser.
func TestEveryKeyResolves(t *testing.T) {
	entries := map[string]string{}
	for k, p := range pages {
		entries[string(k)] = p
	}
	for _, r := range roles {
		entries["role:"+r] = "roles/" + r + "/README.md"
	}
	for k, p := range entries {
		file, anchor, _ := strings.Cut(p, "#")
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Errorf("%s: %s: %v", k, file, err)
			continue
		}
		if anchor != "" && !anchors(string(data))[anchor] {
			t.Errorf("%s: %s has no heading nor id %q", k, file, anchor)
		}
	}
}

// A key a message names points to the row that says it: the message
// prints the key's name, the page's line at the anchor names it too.
func TestThePageNamesTheKey(t *testing.T) {
	for k, name := range map[Key]string{WaitBudgets: "`routing.budgets`"} {
		file, anchor, _ := strings.Cut(pages[k], "#")
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, l := range strings.Split(string(data), "\n") {
			if strings.Contains(l, `<a id="`+anchor+`"`) {
				found = strings.Contains(l, name)
				break
			}
		}
		if !found {
			t.Errorf("%s: %s's line at #%s does not name %s", k, file, anchor, name)
		}
	}
}

// Every key declared is in the table: a constant with no page would print
// the help page in its place.
func TestEveryKeyDeclaredIsInTheTable(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "doclink.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, s := range g.Specs {
			v := s.(*ast.ValueSpec)
			if id, ok := v.Type.(*ast.Ident); !ok || id.Name != "Key" {
				continue
			}
			for i, n := range v.Names {
				k, _ := strconv.Unquote(v.Values[i].(*ast.BasicLit).Value)
				if _, ok := pages[Key(k)]; !ok {
					t.Errorf("%s (%q) is not in the table", n.Name, k)
				}
			}
		}
	}
}

// heading is a Markdown heading; id an anchor a page declares.
var (
	heading = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+?)[ \t]*#*[ \t]*$`)
	id      = regexp.MustCompile(`<a (?:id|name)="([^"]+)"`)
	notSlug = regexp.MustCompile(`[^\p{L}\p{N}_\- ]`)
)

// anchors are the anchors a page holds, as GitHub spells them: a
// heading lowercased, its punctuation dropped, its spaces hyphens, a
// repeat numbered; and each id declared. Fenced code is no heading.
func anchors(page string) map[string]bool {
	out := map[string]bool{}
	var prose strings.Builder
	fenced := false
	for _, l := range strings.Split(page, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
			continue
		}
		if !fenced {
			prose.WriteString(l + "\n")
		}
	}
	seen := map[string]int{}
	for _, m := range heading.FindAllStringSubmatch(prose.String(), -1) {
		s := strings.ToLower(m[1])
		s = notSlug.ReplaceAllString(s, "")
		s = strings.ReplaceAll(s, " ", "-")
		if n := seen[s]; n > 0 {
			out[s+"-"+strconv.Itoa(n)] = true
		} else {
			out[s] = true
		}
		seen[s]++
	}
	for _, m := range id.FindAllStringSubmatch(page, -1) {
		out[m[1]] = true
	}
	return out
}

// The anchors are spelled as the forge spells them.
func TestAnchors(t *testing.T) {
	got := anchors("# Nobody bypasses `main`\n## 2. The variables\n```\n# not a heading\n```\n## Public repositories and pull_request_target\n## Set up\n## Set up\n<a id=\"kept\"></a>\n")
	for _, w := range []string{"nobody-bypasses-main", "2-the-variables", "public-repositories-and-pull_request_target", "set-up", "set-up-1", "kept"} {
		if !got[w] {
			t.Errorf("no anchor %q in %v", w, got)
		}
	}
	if got["not-a-heading"] {
		t.Error("a line of fenced code read as a heading")
	}
}

// A link is read at the binary's release, at main for a build that is
// none.
func TestURL(t *testing.T) {
	defer func(v string) { Version = v }(Version)
	for v, want := range map[string]string{
		"":                                     "main",
		"(devel)":                              "main",
		"v1.4.0":                               "v1.4.0",
		"v1.4.0-rc.1":                          "v1.4.0-rc.1",
		"v1.4.1-0.20261216101500-abcdef123456": "main",
		"v1.4.0+dirty":                         "main",
		"v0.0.0-SNAPSHOT-abc1234":              "main",
	} {
		Version = v
		if got := URL(NoBypass); got != "https://github.com/JN0V/workline/blob/"+want+"/docs/engine/merge-policy.md#nobody-bypasses-main" {
			t.Errorf("%q: %s", v, got)
		}
	}
	Version = "v1.4.0"
	if got := Role("tester"); got != "https://github.com/JN0V/workline/blob/v1.4.0/roles/tester/README.md" {
		t.Errorf("tester: %s", got)
	}
	if got := Role("judge") + Role("my-own"); got != "" {
		t.Errorf("a role with no page: %q", got)
	}
	if got := URL("gone"); got != "https://github.com/JN0V/workline/blob/v1.4.0/docs/usage.md" {
		t.Errorf("a key not in the table: %s", got)
	}
}

// What a string of the code may not hold outside the table, each with
// what to do instead. Comments are not strings: they may cite anything.
var outside = []struct {
	re   *regexp.Regexp
	says string
}{
	{regexp.MustCompile(`JN0V/workline/(?:blob|tree)/`), "a link to workline's repository: go through doclink.URL or doclink.File"},
	{regexp.MustCompile(`(?:^|[^\w/.])((?:docs|roles/[a-z-]+/docs)/[\w./-]+\.md|roles/[a-z-]+/README\.md)`), "a page's path, which a person's repository does not hold: link it with doclink.URL"},
	{regexp.MustCompile(`ADR-\d{4}`), "a record's number, which a person cannot open: say the point, or link the user page that says it"},
	{regexp.MustCompile(`\(#\d+\)|JN0V/workline/issues/`), "an issue of workline's cited, which a person need not open: say the point so the sentence stands alone"},
}

// examples are paths the code shows an agent as an example, no page of
// workline's.
var examples = []string{"docs/ROADMAP.md", "docs/example.md", "docs/guide.md", "docs/tech/auth.md"}

// names are strings the code compares with what a forge holds, never
// printed, each kept whole: the trigger token's name an older engine gave.
var names = []string{"workline: the issue webhook (ADR-0059)"}

// No string of the code, but the table's, links workline's repository,
// names one of its pages or cites a record: every link a person reads
// goes through the table, read at the binary's release.
func TestEveryLinkGoesThroughTheTable(t *testing.T) {
	for _, dir := range []string{"cmd", "internal", "roles"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || filepath.Base(p) == "doclink.go" {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				for _, m := range said(lit.Value) {
					t.Errorf("%s: %s", fset.Position(lit.Pos()), m)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// said is what a string literal holds that only the table may.
func said(lit string) []string {
	s, err := strconv.Unquote(lit)
	if err != nil {
		s = lit
	}
	if slices.Contains(names, s) {
		return nil
	}
	var out []string
	for _, o := range outside {
		for _, m := range o.re.FindAllStringSubmatch(s, -1) {
			if len(m) > 1 && slices.Contains(examples, m[1]) {
				continue
			}
			out = append(out, strings.TrimSpace(m[0])+": "+o.says)
		}
	}
	return out
}

// The test catches each spelling a link or a citation took before the
// table; an issue's number outside a citation is left to the prompts.
func TestSaid(t *testing.T) {
	for lit, want := range map[string]int{
		`"see https://github.com/JN0V/workline/blob/main/docs/usage.md"`: 1,
		`"…/JN0V/workline/tree/"`:                                        1,
		`"copy it (docs/ci-gitlab.md)"`:                                  1,
		"`# docs/packs.md`":                                              1,
		`"docs/packs.md"`:                                                1,
		`"its settings: roles/tester/README.md"`:                         1,
		`"roles/developer/docs/bounds.md#a"`:                             1,
		`"the review is on the pull request (ADR-0011)"`:                 1,
		`"ADR %s: ` + "`%s`" + `"`:                                       0,
		`"quote: {path: \"docs/ROADMAP.md\"}"`:                           0,
		`"../docs/x.md, the project's own"`:                              0,
		`"task.md"`:                                                      0,
		`"review this spec file, not the code (#128)"`:                   1,
		`"see https://github.com/JN0V/workline/issues/128"`:              1,
		`"closes #14, after #13"`:                                        0,
		`" (#NNNNN)"`:                                                    0,
		`"workline: the issue webhook (ADR-0059)"`:                       0,
		`"workline: the issue webhook (ADR-0059) and more"`:              1,
	} {
		if got := said(lit); len(got) != want {
			t.Errorf("%s: %d said, want %d: %v", lit, len(got), want, got)
		}
	}
}

// templateLink is a link a CI template prints to workline's repository;
// release, the version release-please bumps on a line it marks: the first,
// a release candidate's suffix included (v1.0.0-rc.1).
var (
	templateLink = regexp.MustCompile(`https://github\.com/JN0V/workline/blob/([^/]+)/([\w./-]+)(?:#([\w-]+))?`)
	release      = regexp.MustCompile(`v\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?`)
	templatePath = regexp.MustCompile(`(?:^|[^\w/.])docs/[\w./-]+\.md`)
)

// marker is what has release-please bump a line's version.
const marker = "x-release-please-version"

// A CI template prints a page of workline's as a link at the release it
// pins, bumped with its pin: a path alone means nothing in a person's
// repository, a link at main may not match the release they run.
func TestTemplatesLinkTheirRelease(t *testing.T) {
	err := filepath.WalkDir(filepath.Join(root, "defaults", "ci"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		pin := ""
		for i, l := range strings.Split(string(data), "\n") {
			bumped := ""
			if strings.Contains(l, marker) {
				bumped = release.FindString(l)
			}
			if v := bumped; v != "" {
				if pin == "" {
					pin = v
				}
				if v != pin {
					t.Errorf("%s:%d: bumped to %s, its pin %s", p, i+1, v, pin)
				}
			}
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				continue // a comment, for whoever reads the template
			}
			code, _, _ := strings.Cut(l, " # ")
			if templatePath.MatchString(templateLink.ReplaceAllString(code, "")) {
				t.Errorf("%s:%d prints a page's path: print its link at the release, marked x-release-please-version", p, i+1)
			}
			for _, m := range templateLink.FindAllStringSubmatch(l, -1) {
				if m[1] != bumped {
					t.Errorf("%s:%d links %s, not bumped with its pin: mark the line "+marker+", the link its first version", p, i+1, m[0])
				}
				if pin != "" && m[1] != pin {
					t.Errorf("%s:%d links %s at %s, its pin %s", p, i+1, m[2], m[1], pin)
				}
				page, err := os.ReadFile(filepath.Join(root, m[2]))
				if err != nil {
					t.Errorf("%s:%d links %s: %v", p, i+1, m[2], err)
				} else if m[3] != "" && !anchors(string(page))[m[3]] {
					t.Errorf("%s:%d links %s, which has no heading nor id %q", p, i+1, m[2], m[3])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
