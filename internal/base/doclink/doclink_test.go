package doclink

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
		if got := URL(NoBypass); got != "https://github.com/JN0V/workline/blob/"+want+"/docs/merge-policy.md#nobody-bypasses-main" {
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

// No code but the table's names a page at main: every printed link goes
// through it, read at the binary's release.
func TestNoLinkAtMainOutsideTheTable(t *testing.T) {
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
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for i, l := range strings.Split(string(data), "\n") {
				if strings.Contains(l, "blob/main/docs") || strings.Contains(l, "blob/main/roles") {
					t.Errorf("%s:%d names a page at main: go through doclink.URL", p, i+1)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
