package main_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"

	documentalist "github.com/JN0V/workline/roles/documentalist/code"
)

// routingPages lists the pages docs/spec/routing-*.md, as paths from the
// repository's root: the old page's topics, at least two.
func routingPages(t *testing.T) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(userRepo, "docs", "spec", "routing-*.md"))
	sort.Strings(files)
	var pages []string
	for _, f := range files {
		pages = append(pages, "docs/spec/"+filepath.Base(f))
	}
	if len(pages) < 2 {
		t.Fatalf("docs/spec/routing-*.md: %d pages, want at least two (one per topic of the old routing page)", len(pages))
	}
	return pages
}

// routingOldChecked is the `checked` commit the unsplit page carried.
const routingOldChecked = "56278a72f"

// Each page has its own sources
//
// Given docs/spec/routing.md kept as a short index that links to the pages
// docs/spec/routing-*.md (one page per topic of the old page, at least two),
// When I read the `sources` line in the front matter of each routing-*.md
// page,
// Then each lists at least one path, and none lists all four of
// internal/line, internal/routing, internal/work and defaults/routing.yaml.
func TestRoutingPagesOwnSources(t *testing.T) {
	pages := routingPages(t)
	index, err := os.ReadFile(filepath.Join(userRepo, "docs", "spec", "routing.md"))
	if err != nil {
		t.Fatal(err)
	}
	four := []string{"internal/line", "internal/routing", "internal/work", "defaults/routing.yaml"}
	for _, page := range pages {
		if !strings.Contains(string(index), filepath.Base(page)) {
			t.Errorf("docs/spec/routing.md does not link to %s", page)
		}
		sources, has, _ := userPageRead(t, page)
		if !has || len(sources) == 0 {
			t.Errorf("%s: `sources` is missing or lists no path", page)
			continue
		}
		found := map[string]bool{}
		for _, s := range sources {
			p, _, _ := strings.Cut(s, "#")
			p = strings.TrimSuffix(p, "/")
			if slices.Contains(four, p) {
				found[p] = true
			}
		}
		if len(found) == len(four) {
			t.Errorf("%s: `sources` lists all four of the old page's sources (%v): it has no sources of its own", page, sources)
		}
	}
}

// Each page carries a fresh check line
//
// Given the split pages,
// When I read the front matter of each,
// Then each has `checked:` set to the commit of the split change (a commit
// of this history, no longer the old page's) and a `verified:` line.
func TestRoutingPagesFreshCheck(t *testing.T) {
	pages := routingPages(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, page := range pages {
		fields, _ := roleFront(t, page)
		checked := fields["checked"]
		if checked == "" {
			t.Errorf("%s: no `checked` in its front matter", page)
		} else if strings.HasPrefix(routingOldChecked, checked) || strings.HasPrefix(checked, routingOldChecked) {
			t.Errorf("%s: `checked: %s` is the old page's commit, not the split change's", page, checked)
		} else if err := exec.Command("git", "-C", userRepo, "rev-parse", "--verify", "-q", checked+"^{commit}").Run(); err != nil {
			t.Errorf("%s: `checked: %s` is no commit of this repository", page, checked)
		}
		if strings.TrimSpace(fields["verified"]) == "" {
			t.Errorf("%s: no `verified` line in its front matter", page)
		}
	}
}

// Sources can fail the check
//
// Given one split page,
// When I change a file listed in its `sources` and run
// `workline docs --ai none`,
// Then that page is listed as suspect and the others whose sources are
// untouched are not.
//
// A page already suspect before the change (a source changed on the main
// branch since its `checked`) is no result of the change: the check runs
// once before the change, after a harmless edit to a file no routing page
// lists, and only a page that turns suspect with the change counts.
func TestRoutingSourcesCanFailTheCheck(t *testing.T) {
	pages := routingPages(t)
	sources := map[string][]string{}
	for _, p := range pages {
		sources[p], _, _ = userPageRead(t, p)
	}
	covers := func(src, file string) bool {
		p, _, _ := strings.Cut(src, "#")
		p = strings.TrimSuffix(p, "/")
		return file == p || strings.HasPrefix(file, p+"/")
	}
	type candidate struct {
		page, file, sym string
		untouched       []string
	}
	var cands []candidate
	for _, p := range pages {
		for _, src := range sources[p] {
			rel, s, _ := strings.Cut(src, "#")
			rel = strings.TrimSuffix(rel, "/")
			info, err := os.Stat(filepath.Join(userRepo, rel))
			if err != nil {
				continue
			}
			f := rel
			if info.IsDir() {
				f = ""
				gos, _ := filepath.Glob(filepath.Join(userRepo, rel, "*.go"))
				sort.Strings(gos)
				for _, g := range gos {
					if !strings.HasSuffix(g, "_test.go") {
						f = rel + "/" + filepath.Base(g)
						break
					}
				}
				if f == "" {
					continue
				}
			}
			var others []string
			for _, o := range pages {
				if o == p {
					continue
				}
				touched := false
				for _, so := range sources[o] {
					touched = touched || covers(so, f)
				}
				if !touched {
					others = append(others, o)
				}
			}
			if len(others) > 0 {
				cands = append(cands, candidate{p, f, s, others})
			}
		}
	}
	if len(cands) == 0 {
		t.Fatalf("no source of any routing page is untouched by another page's sources: %v", sources)
	}
	// Before the change: the pages already suspect, after a harmless edit to a
	// file that no routing page lists.
	neutral := ""
	for _, f := range []string{"README.md", "go.mod", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(userRepo, f)); err != nil {
			continue
		}
		listed := false
		for _, p := range pages {
			for _, s := range sources[p] {
				listed = listed || covers(s, f)
			}
		}
		if !listed {
			neutral = f
			break
		}
	}
	if neutral == "" {
		t.Fatalf("no file among README.md, go.mod and LICENSE is free of the routing pages' sources, for the check before the change")
	}
	before := map[string]bool{}
	baseOut := roleDocsRun(t, neutral, func(src string) string {
		if strings.HasSuffix(neutral, ".md") {
			return src + "\n<!-- touched -->\n"
		}
		return src + "\n# touched\n"
	})
	for _, m := range userSuspect.FindAllStringSubmatch(baseOut, -1) {
		before[m[1]] = true
	}
	var pick *candidate
	for i := range cands {
		if !before[cands[i].page] {
			pick = &cands[i]
			break
		}
	}
	if pick == nil {
		t.Fatalf("every routing page with a source of its own is already suspect before any change, so a change cannot show it:\n%s", baseOut)
	}
	page, file, sym, untouched := pick.page, pick.file, pick.sym, pick.untouched
	out := roleDocsRun(t, file, func(src string) string {
		if sym != "" {
			parts := strings.Split(sym, ".")
			re := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?` + regexp.QuoteMeta(parts[len(parts)-1]) + `\([^\n]*\{\n`)
			if loc := re.FindStringIndex(src); loc != nil {
				return src[:loc[1]] + "\t_ = 0\n" + src[loc[1]:]
			}
		}
		if strings.HasSuffix(file, ".go") {
			return src + "\nvar _ = 0\n"
		}
		return src + "\n# touched\n"
	})
	suspect := map[string]bool{}
	for _, m := range userSuspect.FindAllStringSubmatch(out, -1) {
		suspect[m[1]] = true
	}
	if !suspect[page] {
		t.Errorf("%s is not listed as suspect after a change to %s, one of its sources:\n%s", page, file, out)
	}
	for _, o := range untouched {
		if suspect[o] && !before[o] {
			t.Errorf("%s is listed as suspect after the change, though its sources do not hold %s and it was not suspect before:\n%s", o, file, out)
		}
	}
}

// No page is left untracked
//
// Given the split pages,
// When `workline doctor` runs (its docs-untracked warning is the docs
// coverage of the documentalist: the docs declaring no sources),
// Then no docs/spec/routing-*.md page is among the docs it says nothing of;
// each is among the docs that declare their sources, so
// `workline docs --ai none` lists none as untracked either.
func TestRoutingPagesNoneUntracked(t *testing.T) {
	pages := routingPages(t)
	repo, err := filepath.Abs(userRepo)
	if err != nil {
		t.Fatal(err)
	}
	tracked, _, untracked, err := documentalist.Coverage(repo, []string{"docs/**", "*.md"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		if slices.Contains(untracked, p) {
			t.Errorf("%s is untracked: it declares no `sources`", p)
		}
		if !slices.Contains(tracked, p) {
			t.Errorf("%s is not among the docs that declare their sources", p)
		}
	}
}

// Links hold
//
// Given the Markdown files under docs/ and README.md that link to sections
// of docs/spec/routing.md,
// When the links are followed,
// Then no link is broken: each link to a moved section points to the page
// that now holds it, and links to the index page still resolve.
func TestRoutingLinksHold(t *testing.T) {
	routingPages(t)
	var files []string
	_ = filepath.WalkDir(filepath.Join(userRepo, "docs"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
			files = append(files, p)
		}
		return nil
	})
	files = append(files, filepath.Join(userRepo, "README.md"))
	slug := func(h string) string {
		var b strings.Builder
		for _, r := range strings.ToLower(strings.TrimSpace(h)) {
			switch {
			case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
				b.WriteRune(r)
			case r == ' ':
				b.WriteByte('-')
			}
		}
		return b.String()
	}
	heading := regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*$`)
	explicit := regexp.MustCompile(`(?:id|name)="([^"]+)"`)
	anchors := map[string]map[string]bool{}
	anchorsOf := func(file string) (map[string]bool, bool) {
		if a, ok := anchors[file]; ok {
			return a, true
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, false
		}
		a, fenced := map[string]bool{}, false
		for _, l := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "```") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			if m := heading.FindStringSubmatch(l); m != nil {
				a[slug(m[1])] = true
			}
			for _, m := range explicit.FindAllStringSubmatch(l, -1) {
				a[m[1]] = true
			}
		}
		anchors[file] = a
		return a, true
	}
	link := regexp.MustCompile(`\]\(([^)\s]*)\)`)
	routing := regexp.MustCompile(`^docs/spec/routing(-[a-z0-9-]+)?\.md$`)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		rel, _ := filepath.Rel(userRepo, file)
		rel = filepath.ToSlash(rel)
		fenced := false
		for _, l := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "```") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			for _, m := range link.FindAllStringSubmatch(l, -1) {
				target, anchor, _ := strings.Cut(m[1], "#")
				if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				resolved := rel
				if target != "" {
					resolved = path.Join(path.Dir(rel), target)
				}
				if !routing.MatchString(resolved) {
					continue
				}
				known, ok := anchorsOf(filepath.Join(userRepo, filepath.FromSlash(resolved)))
				if !ok {
					t.Errorf("%s: the link %q points to %s, which does not exist", rel, m[1], resolved)
					continue
				}
				if anchor != "" && !known[anchor] {
					t.Errorf("%s: the link %q points to %s, which holds no section %q (moved to the page that holds it?)", rel, m[1], resolved, anchor)
				}
			}
		}
	}
}
