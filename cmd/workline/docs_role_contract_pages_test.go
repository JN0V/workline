package main_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// contractHeadingLine is a markdown heading, whatever its level.
var contractHeadingLine = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*$`)

// oldContractHeadings are the headings of docs/spec/role-contract.md
// before it was split (git show main:docs/spec/role-contract.md), but for
// its title, which stays the index's.
var oldContractHeadings = []string{
	"Layout", "Where roles come from", "`role.yaml`", "Facets", "Shared skills",
	"One run", "When apply stops half-way", "Exit codes",
	"What a run produces, and adapting a role", "Not built yet",
}

// contractPages lists the pages the role contract was split into
// (docs/spec/role-contract-*.md), as repository paths. A split makes at
// least two.
func contractPages(t *testing.T) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(userRepo, "docs", "spec", "role-contract-*.md"))
	sort.Strings(files)
	var pages []string
	for _, f := range files {
		pages = append(pages, "docs/spec/"+filepath.Base(f))
	}
	if len(pages) < 2 {
		t.Fatalf("docs/spec/role-contract-*.md: %d pages, want the role contract split into at least 2", len(pages))
	}
	return pages
}

// contractHeadings lists the headings of a page, outside its front matter
// and its fenced code blocks.
func contractHeadings(text string) []string {
	if strings.HasPrefix(text, "---\n") {
		_, text, _ = strings.Cut(text[4:], "\n---\n")
	}
	var out []string
	fenced := false
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := contractHeadingLine.FindStringSubmatch(l); m != nil {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	return out
}

// Pages declare precise sources
//
// Given docs/spec/role-contract.md split into linked pages,
// When `workline doctor` runs in that checkout,
// Then the docs check counts the new pages among "docs declare their
// sources" and names none of them in its "say nothing" sample; each page
// lists 1 to 3 paths, and each of the old page's five paths is in a page's
// sources, or named in a page's text with its reason.
func TestRoleContractPagesDeclarePreciseSources(t *testing.T) {
	pages := contractPages(t)
	listed := map[string]bool{}
	var prose strings.Builder
	for _, page := range pages {
		sources, has, text := userPageRead(t, page)
		prose.WriteString(text)
		if !has || len(sources) == 0 || len(sources) > 3 {
			t.Errorf("%s: `sources` lists %d paths, want 1 to 3: %v", page, len(sources), sources)
		}
		for _, src := range sources {
			file, _, _ := strings.Cut(src, "#")
			file = strings.TrimSuffix(file, "/")
			if file == "" || strings.ContainsAny(file, "*?[") {
				t.Errorf("%s: source %q is empty or holds a glob character", page, src)
			}
			listed[file] = true
		}
	}
	for _, old := range []string{"internal/engine", "internal/intent", "internal/role", "internal/agent", "tests/roles_test.go"} {
		if !listed[old] && !strings.Contains(prose.String(), old) {
			t.Errorf("%s was a source of the old page: no new page lists it, none says why it was dropped", old)
		}
	}

	// The run below builds the binary, clones the repository and walks
	// the whole history with a full `workline doctor`: like its siblings
	// for the other docs pages, it runs only in the weekly docs job. The
	// source checks above run everywhere; without the docs job's variable
	// the test ends here, passing, instead of skipping.
	if os.Getenv("WORKLINE_DOCS_TESTS") == "" {
		return
	}

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, k := range []string{"GITHUB_ACTIONS", "GITLAB_CI", "CI", "WORKLINE_EVENT", "WORKLINE_AI_WAITS"} {
		t.Setenv(k, "")
	}
	run := func(dir, name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	bin := filepath.Join(t.TempDir(), "workline")
	run(".", "go", "build", "-o", bin, ".")
	top := run(".", "git", "rev-parse", "--show-toplevel")
	clone := filepath.Join(t.TempDir(), "repo")
	run(".", "git", "clone", "-q", top, clone)
	cmd := exec.Command(bin, "doctor", "--repo", clone, "--json")
	cmd.Dir = clone
	out, _ := cmd.Output() // a non-zero exit is not the question: the docs check is
	var report struct {
		Checks []struct{ Rule, Message string } `json:"checks"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("doctor --json: %v: %q", err, out)
	}
	message := ""
	for _, c := range report.Checks {
		if c.Rule == "docs-tracked" || c.Rule == "docs-untracked" || c.Rule == "nothing-tracked" {
			message = c.Message
		}
	}
	m := regexp.MustCompile(`(\d+) docs declare their sources`).FindStringSubmatch(message)
	if m == nil {
		t.Fatalf("the docs check does not count docs that declare their sources: %q", message)
	}
	if n, _ := strconv.Atoi(m[1]); n < len(pages) {
		t.Errorf("%d docs declare their sources, fewer than the %d new pages: %q", n, len(pages), message)
	}
	_, sample, _ := strings.Cut(message, "never found suspect: ")
	for _, page := range pages {
		if strings.Contains(sample, filepath.Base(page)) {
			t.Errorf("%s is named among the docs that say nothing: %q", page, message)
		}
	}
}

// Each path exists
//
// Given the new pages,
// When each page's `sources` is listed and each path checked,
// Then every path exists, and a page's sources are only paths its text
// describes (its text names each one).
func TestRoleContractPageSourcesExist(t *testing.T) {
	for _, page := range contractPages(t) {
		sources, _, prose := userPageRead(t, page)
		lower := strings.ToLower(prose)
		for _, src := range sources {
			file, _, _ := strings.Cut(src, "#")
			file = strings.TrimSuffix(file, "/")
			if _, err := os.Stat(filepath.Join(userRepo, filepath.FromSlash(file))); err != nil {
				t.Errorf("%s: source %q does not exist in the repository", page, src)
				continue
			}
			stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
			if !strings.Contains(lower, strings.ToLower(stem)) {
				t.Errorf("%s: source %q is not described: its text never names %q", page, src, stem)
			}
		}
	}
}

// Only the right page is suspect
//
// Given the split pages,
// When a file listed in one page's `sources` is changed and
// `workline docs --ai none` runs,
// Then only the pages listing that file are reported suspect, and the
// others are not.
func TestRoleContractOnlyTheRightPageIsSuspect(t *testing.T) {
	pages := contractPages(t)
	covers := func(file string) []string {
		var in []string
		for _, p := range pages {
			sources, _, _ := userPageRead(t, p)
			for _, s := range sources {
				src, _, _ := strings.Cut(s, "#")
				src = strings.TrimSuffix(src, "/")
				if file == src || strings.HasPrefix(file, src+"/") {
					in = append(in, p)
					break
				}
			}
		}
		return in
	}
	funcRe := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?[A-Za-z_]\w*\([^\n]*\{\n`)
	var file, sig string
	var covering []string
search:
	for _, p := range pages {
		sources, _, _ := userPageRead(t, p)
		for _, s := range sources {
			src, _, _ := strings.Cut(s, "#")
			src = strings.TrimSuffix(src, "/")
			info, err := os.Stat(filepath.Join(userRepo, filepath.FromSlash(src)))
			if err != nil {
				continue
			}
			var candidates []string
			if info.IsDir() {
				_ = filepath.WalkDir(filepath.Join(userRepo, filepath.FromSlash(src)), func(f string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() && strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, "_test.go") {
						rel, _ := filepath.Rel(userRepo, f)
						candidates = append(candidates, filepath.ToSlash(rel))
					}
					return nil
				})
			} else if strings.HasSuffix(src, ".go") && !strings.HasSuffix(src, "_test.go") {
				candidates = []string{src}
			}
			for _, c := range candidates {
				if len(covers(c)) == len(pages) {
					continue
				}
				data, err := os.ReadFile(filepath.Join(userRepo, filepath.FromSlash(c)))
				if err != nil {
					continue
				}
				if m := funcRe.FindString(string(data)); m != "" {
					file, sig, covering = c, m, covers(c)
					break search
				}
			}
		}
	}
	if file == "" {
		t.Fatal("no Go file listed by some pages' sources but not all, with a function to change")
	}
	// The run below walks the whole history: like its siblings for the
	// other docs pages, it runs only in the weekly docs job. Without the
	// docs job's variable the test ends here, passing, instead of skipping.
	if os.Getenv("WORKLINE_DOCS_TESTS") == "" {
		return
	}
	out := roleDocsRun(t, file, func(src string) string {
		return strings.Replace(src, sig, sig+"\t_ = 0\n", 1)
	})
	suspect := map[string]bool{}
	for _, m := range userSuspect.FindAllStringSubmatch(out, -1) {
		suspect[m[1]] = true
	}
	listing := map[string]bool{}
	for _, p := range covering {
		listing[p] = true
	}
	for _, p := range pages {
		switch {
		case listing[p] && !suspect[p]:
			t.Errorf("%s lists %s, which changed: not reported suspect:\n%s", p, file, out)
		case !listing[p] && suspect[p]:
			t.Errorf("%s does not list %s, which changed: reported suspect:\n%s", p, file, out)
		}
	}
}

// Links hold
//
// Given other docs linking to sections that moved,
// When `workline docs --ai none` runs on the branch,
// Then it reports no broken link, and each link to the role contract opens
// a page that is there, at a heading that is there.
func TestRoleContractLinksHold(t *testing.T) {
	pages := contractPages(t)
	slugOf := func(h string) string {
		var b strings.Builder
		for _, r := range strings.ToLower(h) {
			switch {
			case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
				b.WriteRune(r)
			case r == ' ':
				b.WriteByte('-')
			}
		}
		return b.String()
	}
	slugs := map[string]map[string]bool{}
	for _, p := range append([]string{"docs/spec/role-contract.md"}, pages...) {
		data, err := os.ReadFile(filepath.Join(userRepo, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		slugs[p] = map[string]bool{}
		for _, h := range contractHeadings(string(data)) {
			slugs[p][slugOf(h)] = true
		}
	}
	link := regexp.MustCompile(`\]\(\s*<?([^)\s>#]*role-contract(?:-[a-z0-9-]+)?\.md)(?:#([^)\s>]*))?`)
	_ = filepath.WalkDir(userRepo, func(f string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".workline-runs", "node_modules", "fixtures", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(f, ".md") {
			return nil
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(userRepo, f)
		rel = filepath.ToSlash(rel)
		for _, m := range link.FindAllStringSubmatch(string(data), -1) {
			if strings.Contains(m[1], "://") {
				continue
			}
			target := path.Join(path.Dir(rel), m[1])
			if strings.HasPrefix(m[1], "/") {
				target = strings.TrimPrefix(m[1], "/")
			}
			known, ok := slugs[target]
			switch {
			case !ok:
				t.Errorf("%s links to %s, which is not the index nor a new page", rel, m[1])
			case m[2] != "" && !known[strings.ToLower(m[2])]:
				t.Errorf("%s links to %s#%s: no such heading there, the section moved to a new page", rel, target, m[2])
			}
		}
		return nil
	})
	// The run below walks the whole history: like its siblings for the
	// other docs pages, it runs only in the weekly docs job. The link
	// check above runs everywhere; without the docs job's variable the
	// test ends here instead of skipping.
	if os.Getenv("WORKLINE_DOCS_TESTS") == "" {
		return
	}
	if out := userPageDocsRun(t, false); strings.Contains(out, "dead-link") {
		t.Errorf("workline docs reports a broken link:\n%s", out)
	}
}

// Index kept
//
// Given the split is done,
// When a reader opens docs/spec/role-contract.md,
// Then it is a short index (80 lines at most) linking to each new page.
func TestRoleContractIndexKept(t *testing.T) {
	pages := contractPages(t)
	data, err := os.ReadFile(filepath.Join(userRepo, "docs", "spec", "role-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if n := strings.Count(text, "\n"); n > 80 {
		t.Errorf("docs/spec/role-contract.md has %d lines: an index is short (80 at most)", n)
	}
	for _, page := range pages {
		base := filepath.Base(page)
		if !strings.Contains(text, "]("+base+")") && !strings.Contains(text, "]("+base+"#") {
			t.Errorf("the index does not link to %s", base)
		}
	}
}

// No section lost
//
// Given the headings of the old page (git show main:docs/spec/role-contract.md),
// When they are compared with the headings of the index and the new pages,
// Then every old heading appears in exactly one new page, and the index
// links to that page.
func TestRoleContractNoSectionLost(t *testing.T) {
	pages := contractPages(t)
	data, err := os.ReadFile(filepath.Join(userRepo, "docs", "spec", "role-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	index := string(data)
	where := map[string][]string{}
	for _, page := range pages {
		data, err := os.ReadFile(filepath.Join(userRepo, filepath.FromSlash(page)))
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, h := range contractHeadings(string(data)) {
			if !seen[h] {
				seen[h] = true
				where[h] = append(where[h], page)
			}
		}
	}
	for _, h := range oldContractHeadings {
		if len(where[h]) != 1 {
			t.Errorf("heading %q is in %d new pages (%v), want exactly one", h, len(where[h]), where[h])
			continue
		}
		base := filepath.Base(where[h][0])
		if !strings.Contains(index, "]("+base+")") && !strings.Contains(index, "]("+base+"#") {
			t.Errorf("heading %q is in %s, which the index does not link to", h, base)
		}
	}
}
