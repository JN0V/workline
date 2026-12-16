package steer

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/pathglob"
)

// Where each forge looks for CODEOWNERS, in the order it documents as its
// own practice: the engine reads the first found, so it holds what the
// forge enforces.
var (
	githubPlaces = []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"}
	gitlabPlaces = []string{"CODEOWNERS", "docs/CODEOWNERS", ".gitlab/CODEOWNERS"}
)

// CodeownersPlaces are every place a forge looks for CODEOWNERS, GitHub's
// first: a file at any of them is always held (IsCodeowners).
var CodeownersPlaces = []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS", ".gitlab/CODEOWNERS"}

// PlacesOf is where the forge the repository runs on reads CODEOWNERS, in
// its order: GitLab's when the pipeline is GitLab's or origin's host is a GitLab
// one (its name starting with "gitlab"), else GitHub's.
func PlacesOf(repo string) []string {
	if os.Getenv("GITLAB_CI") == "true" {
		return gitlabPlaces
	}
	if out, err := exec.Command("git", "-C", repo, "remote", "get-url", "origin").Output(); err == nil &&
		strings.HasPrefix(OriginHost(string(out)), "gitlab") {
		return gitlabPlaces
	}
	return githubPlaces
}

// OriginHost is the lowercase host of a remote URL (https://, ssh:// or
// scp-like git@host:path), without user, port or path: only the host says the
// forge, never an owner or repository name.
func OriginHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "://"); i >= 0 {
		raw = raw[i+3:]
		raw, _, _ = strings.Cut(raw, "/")
	} else {
		raw, _, _ = strings.Cut(raw, ":")
	}
	if i := strings.LastIndex(raw, "@"); i >= 0 {
		raw = raw[i+1:]
	}
	raw, _, _ = strings.Cut(raw, ":")
	return strings.ToLower(raw)
}

// Codeowners is a CODEOWNERS file, read as GitHub and GitLab read it.
type Codeowners struct {
	// Path is where it was read.
	Path string
	// Unread is the first line read past, "" none: an exclusion
	// (`!pattern`), never taken to unlist a path, or a section header
	// that cannot be read, its rules then a section of their own.
	Unread   string
	rules    []coRule
	optional map[int]bool
}

// coRule is a CODEOWNERS rule: its pattern, its section, whether it
// names an owner (its own, or its section's default ones).
type coRule struct {
	pattern string
	section int
	owned   bool
	owners  []string // the owners it names, its section's defaults when it names none
	line    int      // its line in the file, from 1
	text    string   // the line as written, its comment cut
}

// everyFile are the shortest patterns that take every file wherever it
// is, as GitHub and GitLab read them: codeownersMatch's fast path.
var everyFile = []string{"*", "**", "/**"}

// probes are paths nobody writes, at the root and below it, a dot file
// among them: a pattern that holds them all holds every file
// (CatchAll), `/*` and `**/*` as well as `*`. Two names share no
// character, so a pattern on a part of one name (`*-*`, `*e`) misses
// the other.
var probes = []string{"zz-probe", ".zz-probe", "zz-probe/zz-probe.x", "zz-probe/.zz-probe/zz-probe", "0", ".0", "0/0"}

var sectionHeader = regexp.MustCompile(`^\^?\[[^\]]*\](\[\d+\])?\s*(.*)$`)

// ParseCodeowners reads a CODEOWNERS file's text, read at p.
func ParseCodeowners(p string, data []byte) *Codeowners {
	c := &Codeowners{Path: p, optional: map[int]bool{}}
	unread := func(why string) {
		if c.Unread == "" {
			c.Unread = why
		}
	}
	section, defaults, n := 0, []string(nil), 0
	for l := range strings.Lines(string(data)) {
		n++
		l = strings.TrimSpace(l)
		switch {
		case l == "" || strings.HasPrefix(l, "#"):
			continue
		case strings.HasPrefix(l, "!"):
			unread("excludes paths (`!`)")
			continue
		case strings.HasPrefix(l, "[") || strings.HasPrefix(l, "^["):
			section++
			c.optional[section] = strings.HasPrefix(l, "^")
			m := sectionHeader.FindStringSubmatch(l)
			if m == nil {
				unread("holds a section header that cannot be read: " + l)
				defaults = nil
				continue
			}
			defaults = strings.Fields(cutComment(" " + m[2]))
			continue
		}
		f := strings.Fields(cutComment(l))
		owners := f[1:]
		if len(owners) == 0 {
			owners = defaults
		}
		c.rules = append(c.rules, coRule{pattern: f[0], section: section, owned: len(owners) > 0, owners: owners,
			line: n, text: strings.Join(f, " ")})
	}
	return c
}

// cutComment cuts a rule line at its first unescaped `#` that follows a
// blank: what follows is a comment, never an owner.
func cutComment(l string) string {
	for i := 1; i < len(l); i++ {
		if l[i] == '#' && (l[i-1] == ' ' || l[i-1] == '\t') && (i < 2 || l[i-2] != '\\') {
			return l[:i]
		}
	}
	return l
}

// Owns says whether a file has an owner: in each section, the last rule
// that matches it decides. Required, an owner whose approval is
// required: not only in an optional section (`^[…]`).
func (c *Codeowners) Owns(file string) (owned, required bool) {
	return c.owns(file, func(pattern, f string) bool { return codeownersMatch(pattern, f) })
}

// Holds says whether a file has an owner, a rule naming a folder with
// no trailing `/` taking everything under it too, as GitHub reads it
// (gitignore's rules): the engine's guard reads a pattern the widest
// way a forge does, holding more, never less.
func (c *Codeowners) Holds(file string) bool {
	owned, _ := c.owns(file, widestMatch)
	return owned
}

// widestMatch says whether a pattern takes the file or one of its
// folders, the widest way a forge reads it (Holds).
func widestMatch(pattern, file string) bool {
	for p := path.Clean(file); p != "." && p != "/"; p = path.Dir(p) {
		if codeownersMatch(pattern, p) {
			return true
		}
	}
	return false
}

// OwnersOf are the owners the file has, read the widest way as Holds
// reads it: in each section, the last rule that matches it names them;
// the sections in order, each owner once. An optional section's (`^[…]`)
// owners are left out: their approval is not required, so they are
// nobody a call names.
func (c *Codeowners) OwnersOf(file string) []string {
	last := map[int][]string{}
	for _, r := range c.rules {
		if widestMatch(r.pattern, file) {
			last[r.section] = r.owners
		}
	}
	var out []string
	for s := 0; s <= len(c.optional); s++ {
		if c.optional[s] {
			continue
		}
		for _, o := range last[s] {
			if !slices.Contains(out, o) {
				out = append(out, o)
			}
		}
	}
	return out
}

// CatchAll names the rule that gives every file an owner, "" when none
// does: a pattern that holds every file as Holds reads it (`*` or `/*`,
// say) and names an owner, no later rule of its section naming none.
// Every path is then held: nothing merges by the policy alone, nor is
// the developer's.
func (c *Codeowners) CatchAll() string {
	for i, r := range c.rules {
		if !r.owned || slices.ContainsFunc(probes, func(p string) bool { return !widestMatch(r.pattern, p) }) {
			continue
		}
		if !slices.ContainsFunc(c.rules[i+1:], func(l coRule) bool { return l.section == r.section && !l.owned }) {
			return fmt.Sprintf("line %d of %s, `%s`", r.line, c.Path, r.text)
		}
	}
	return ""
}

func (c *Codeowners) owns(file string, match func(pattern, file string) bool) (owned, required bool) {
	last := map[int]bool{} // by section, the last matching rule's owner
	for _, r := range c.rules {
		if match(r.pattern, file) {
			last[r.section] = r.owned
		}
	}
	for s, o := range last {
		owned = owned || o
		required = required || o && !c.optional[s]
	}
	return owned, required
}

// codeownersMatch says whether a CODEOWNERS pattern takes the file: a
// leading `/` anchors it at the root, a trailing `/` takes a folder's
// files, a name without `/` matches at any depth, `*` and `**` glob as
// pathglob reads them.
func codeownersMatch(pattern, file string) bool {
	if slices.Contains(everyFile, pattern) {
		return true
	}
	anchored := strings.HasPrefix(pattern, "/")
	p := strings.TrimPrefix(pattern, "/")
	if strings.HasSuffix(p, "/") {
		p += "**"
	}
	if !anchored && !strings.Contains(strings.TrimSuffix(p, "/**"), "/") {
		p = "**/" + p
	}
	return pathglob.Match(p, file)
}
