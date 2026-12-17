package documentalist

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/line/issue/docmark"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// Budgets are the size limits of the docs (roles/documentalist/role.yaml).
type Budgets struct {
	DocLines           int `json:"doc-lines"`
	SectionWords       int `json:"section-words"`
	PageWords          int `json:"page-words"` // the fewest a page a split creates holds
	FolderLines        int `json:"folder-lines"`
	RootAgentFileLines int `json:"root-agent-file-lines"`
	// GrowthPercent: a fix growing a doc past it, a share of its body,
	// is weighed; PointerWords: a pointer a split writes past it is. A
	// project setting either to null weighs none.
	GrowthPercent int `json:"growth-percent"`
	PointerWords  int `json:"pointer-words"`
}

// Duplicates says which repeated passages are worth reporting.
type Duplicates struct {
	MinWords   int     `json:"min-words"`
	Similarity float64 `json:"similarity"`
}

// rootAgentFiles are the entry points coding agents load at the root.
var rootAgentFiles = []string{"AGENTS.md", "CLAUDE.md"}

// Problem is what a hygiene check found. Key names the problem without its
// size, so the same problem is recognised before and after a patch; Size says
// how bad it is, so a patch that makes it worse is recognised too.
type Problem struct {
	Rule, Where, Message, Key string
	Size                      int
	Other                     string // a duplicate: the other doc holding the passage
	Level                     string // "warn": said, never blocking; else as its rule goes
}

// Tree is what the hygiene checks look at: the docs' contents, and every file
// the repository tracks (links may point to any of them).
type Tree struct {
	Docs  map[string]string
	Files map[string]bool
}

// exists reports whether p is a tracked file or a folder holding one.
func (t Tree) exists(p string) bool {
	if t.Files[p] || p == "." {
		return true
	}
	for f := range t.Files {
		if strings.HasPrefix(f, p+"/") {
			return true
		}
	}
	return false
}

// Hygiene runs the checks that need no git history: budgets, duplicates,
// links, and citations of superseded decisions. A budget that is not set is said, never skipped silently.
func Hygiene(t Tree, b Budgets, d Duplicates) []Problem {
	var out []Problem
	out = append(out, budgets(t, b)...)
	out = append(out, duplicates(t, d)...)
	out = append(out, links(t)...)
	out = append(out, supersededCited(t)...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Where < out[j].Where })
	return out
}

// HygieneOf is Hygiene for some docs only, those of a push (ADR-0050):
// their budgets, their links, the decisions they cite, each read against
// the whole repository. Passages written twice are looked for across every
// doc, on the merge request and when gardening, not at each push. A
// setting missing is still said: a check that could not run is not a pass.
func HygieneOf(t Tree, b Budgets, d Duplicates, docs map[string]bool) []Problem {
	var out []Problem
	for _, p := range append(append(append(budgets(t, b), duplicatesUnset(d)...), links(t)...), supersededCited(t)...) {
		where, _, _ := strings.Cut(p.Where, "#")
		in := p.Where == "" || docs[where]
		for doc := range docs {
			in = in || p.Rule == "folder-too-long" && path.Dir(doc) == where
		}
		if in {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Where < out[j].Where })
	return out
}

// line is one line of a doc, as the checks see it.
type line struct {
	n       int    // 1-based, in the whole file
	text    string // as written
	heading int    // 1-6 for a heading, else 0
	code    bool   // inside a fenced code block, or a fence itself
	fence   bool   // a fence: the line opening a block, or closing it
	lang    string // the block's language, as its opening fence names it, lowercased
}

// scan splits a doc into lines, skipping its frontmatter.
func scan(content string) []line {
	all := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	_, start := docmark.Header(content)
	var out []line
	open, lang := "", "" // the fence of the block the line is in, as worktext reads it
	for i := start; i < len(all); i++ {
		l := line{n: i + 1, text: all[i]}
		t := strings.TrimSpace(all[i])
		was := open
		open = worktext.Fenced(all[i], open)
		switch {
		case was != "":
			l.code, l.lang, l.fence = true, lang, open == ""
		case open != "":
			l.code, l.fence = true, true
			// ```yaml, ``` yaml title="x", ```{.yaml}: the first word.
			info := strings.Fields(strings.Trim(t, "`~ \t"))
			lang = ""
			if len(info) > 0 {
				lang = strings.ToLower(strings.Trim(info[0], "{}."))
			}
			l.lang = lang
		default:
			if lv := len(t) - len(strings.TrimLeft(t, "#")); lv > 0 && lv <= 6 && strings.HasPrefix(t[lv:], " ") {
				l.heading = lv
			}
		}
		out = append(out, l)
	}
	return out
}

// BodyLines is how many lines a doc holds below its header: what its
// `doc-lines` budget counts. The header records who checked the doc, it says
// nothing.
func BodyLines(content string) int { return len(scan(content)) }

// words counts the words of prose: tokens holding a letter or a digit, so
// list markers and table bars are not words.
func words(s string) int {
	n := 0
	for _, f := range strings.Fields(s) {
		if strings.IndexFunc(f, func(r rune) bool { return r > 127 || r >= '0' && r <= '9' || r|0x20 >= 'a' && r|0x20 <= 'z' }) >= 0 {
			n++
		}
	}
	return n
}

func lineCount(content string) int {
	if content == "" {
		return 0
	}
	return strings.Count(strings.TrimSuffix(content, "\n"), "\n") + 1
}

// archived says whether a doc's header declares it archived (`archived:
// 2026-10-04`): its history is left as it is, out of splitting, budgets and
// duplicate checks. Its links are still checked and still resolve.
func archived(content string) bool {
	block, n := docmark.Header(content)
	if n == 0 {
		return false
	}
	var fm struct {
		Archived yaml.Node `yaml:"archived"`
	}
	_ = yaml.Unmarshal([]byte(block), &fm)
	// Only a date or true archives; any other value (false, off, 0, a mapping…)
	// leaves the doc gardened.
	if fm.Archived.Kind != yaml.ScalarNode {
		return false
	}
	v := strings.ToLower(strings.TrimSpace(fm.Archived.Value))
	return v == "true" || archivedOn(v)
}

// archivedDate is a YAML date, optionally followed by a time (`T12:00:00Z`,
// ` 12:00`); archivedOn also rejects an impossible date such as 2026-99-99.
var archivedDate = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})(?:[t ]\s*\d{1,2}:\d{2}.*)?$`)

func archivedOn(v string) bool {
	m := archivedDate.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	_, err := time.Parse("2006-01-02", m[1])
	return err == nil
}

func budgets(t Tree, b Budgets) []Problem {
	var out []Problem
	missing := func(name string) {
		out = append(out, Problem{Rule: "setting-missing", Key: "setting-missing " + name, Level: "warn",
			Message: fmt.Sprintf("budgets.%s is not set, so this size was not checked; set it, or turn the rule off with `enforce` (said, not blocking: a size is an indicator, and none is set to weigh)", name)})
	}
	for name, v := range map[string]int{"doc-lines": b.DocLines, "section-words": b.SectionWords,
		"page-words":   b.PageWords,
		"folder-lines": b.FolderLines, "root-agent-file-lines": b.RootAgentFileLines} {
		if v <= 0 {
			missing(name)
		}
	}
	// budget is a size checked against its budget, said past it in the
	// count's sentence with the question it asks of the page.
	budget := func(name string, value, n int) count.Overrun {
		return role.Counted("documentalist", "budgets."+name).Check(value, n)
	}
	folders := map[string]int{}
	for p, content := range t.Docs {
		if archived(content) {
			continue
		}
		n := BodyLines(content)
		folders[path.Dir(p)] += n
		if o := budget("doc-lines", b.DocLines, n); b.DocLines > 0 && o.Level > count.Within {
			out = append(out, Problem{Rule: "doc-too-long", Where: p, Key: "doc-too-long " + p, Size: n,
				Message: o.Finding("doc-too-long", p, "does its reader need all of it at one time?").Message})
		}
		if b.SectionWords > 0 {
			for _, s := range sections(scan(content)) {
				if o := budget("section-words", b.SectionWords, words(s.text)); o.Level > count.Within {
					where := p
					if s.slug != "" {
						where += "#" + s.slug
					}
					out = append(out, Problem{Rule: "section-too-long", Where: where, Key: "section-too-long " + where, Size: o.Value,
						Message: o.Finding("section-too-long", where, "does its reader need the whole section here?").Message})
				}
			}
		}
	}
	if b.FolderLines > 0 {
		for dir, n := range folders {
			if o := budget("folder-lines", b.FolderLines, n); o.Level > count.Within {
				o.Of = "in its docs"
				out = append(out, Problem{Rule: "folder-too-long", Where: dir, Key: "folder-too-long " + dir, Size: n,
					Message: o.Finding("folder-too-long", dir, "which of them does one reader need together?").Message})
			}
		}
	}
	if b.RootAgentFileLines > 0 {
		for _, f := range rootAgentFiles {
			if content, ok := t.Docs[f]; ok && !archived(content) {
				if o := budget("root-agent-file-lines", b.RootAgentFileLines, lineCount(content)); o.Level > count.Within {
					out = append(out, Problem{Rule: "agent-file-too-long", Where: f, Key: "agent-file-too-long " + f, Size: o.Value,
						Message: o.Finding("agent-file-too-long", f, "does an agent's entry point hold what it could route to?").Message})
				}
			}
		}
	}
	return out
}

type section struct{ slug, text string }

// sections splits a doc at every heading. A section's text is its own, up to
// the next heading of any level: a long chapter made of short sections is fine.
func sections(lines []line) []section {
	var out []section
	cur := section{}
	var b strings.Builder
	flush := func() {
		cur.text = b.String()
		if strings.TrimSpace(cur.text) != "" {
			out = append(out, cur)
		}
		b.Reset()
	}
	seen := map[string]int{}
	for _, l := range lines {
		if l.heading > 0 {
			flush()
			cur = section{slug: uniqueSlug(seen, strings.TrimSpace(strings.TrimSpace(l.text)[l.heading:]))}
			continue
		}
		if !l.code {
			b.WriteString(l.text + "\n")
		}
	}
	flush()
	return out
}

// uniqueSlug is slug with the suffix GitHub adds to an anchor already given:
// -1, -2…, skipping one an earlier heading took (github-slugger's rule).
func uniqueSlug(seen map[string]int, heading string) string {
	s := slug(heading)
	u := s
	for {
		if _, taken := seen[u]; !taken {
			break
		}
		seen[s]++
		u = fmt.Sprintf("%s-%d", s, seen[s])
	}
	seen[u] = 0
	return u
}

// anchors lists the anchors a doc's headings give.
func anchors(content string) map[string]bool {
	out := map[string]bool{}
	seen := map[string]int{}
	for _, l := range scan(content) {
		if l.heading > 0 {
			out[uniqueSlug(seen, strings.TrimSpace(strings.TrimSpace(l.text)[l.heading:]))] = true
		}
	}
	return out
}

// paragraph is a run of prose lines between blank lines, headings or code.
type paragraph struct {
	doc      string
	from, to int
	shingles map[string]bool
	text     string // its words, normalized: what identifies it wherever it moves
}

// duplicatesUnset says when the settings duplicates needs are missing.
func duplicatesUnset(d Duplicates) []Problem {
	if d.MinWords <= 0 || d.Similarity <= 0 {
		return []Problem{{Rule: "setting-missing", Key: "setting-missing duplicates",
			Message: "duplicates.min-words or duplicates.similarity is not set, so repeated passages were not looked for"}}
	}
	return nil
}

// duplicates finds passages written twice. Paragraphs are compared by the
// sets of three-word sequences they hold (Jaccard similarity), which catches a
// passage copied and then lightly edited; at the size of a project's docs,
// comparing every pair is fast enough.
func duplicates(t Tree, d Duplicates) []Problem {
	if unset := duplicatesUnset(d); unset != nil {
		return unset
	}
	paras, _ := paragraphs(t, d)
	var out []Problem
	for i := range paras {
		for j := i + 1; j < len(paras); j++ {
			a, b := paras[i], paras[j]
			if sim := jaccard(a.shingles, b.shingles); sim >= d.Similarity {
				out = append(out, Problem{Rule: "duplicate", Where: a.doc, Other: b.doc,
					Key: "duplicate " + pairKey(a.text, b.text),
					Message: fmt.Sprintf("lines %d-%d repeat %s lines %d-%d (%.0f%% alike): keep the passage in the one place it belongs, and link to it",
						a.from, a.to, b.doc, b.from, b.to, sim*100)})
			}
		}
	}
	return out
}

// paragraphs are the docs' paragraphs of min-words or more, archived docs
// aside, which duplicates compares; short counts those under it, never
// compared, to say.
func paragraphs(t Tree, d Duplicates) (paras []paragraph, short int) {
	docs := make([]string, 0, len(t.Docs))
	for p := range t.Docs {
		docs = append(docs, p)
	}
	sort.Strings(docs)
	for _, p := range docs {
		if archived(t.Docs[p]) {
			continue
		}
		var cur []line
		flush := func() {
			if len(cur) > 0 {
				var text strings.Builder
				for _, l := range cur {
					text.WriteString(l.text + " ")
				}
				if ws := normalWords(text.String()); len(ws) >= d.MinWords {
					paras = append(paras, paragraph{doc: p, from: cur[0].n, to: cur[len(cur)-1].n, shingles: shingles(ws), text: strings.Join(ws, " ")})
				} else {
					short++
				}
			}
			cur = nil
		}
		for _, l := range scan(t.Docs[p]) {
			if l.code || l.heading > 0 || strings.TrimSpace(l.text) == "" {
				flush()
				continue
			}
			cur = append(cur, l)
		}
		flush()
	}
	return paras, short
}

func normalWords(s string) []string {
	var out []string
	for _, f := range strings.Fields(strings.ToLower(s)) {
		w := strings.TrimFunc(f, func(r rune) bool { return !(r > 127 || r >= '0' && r <= '9' || r >= 'a' && r <= 'z') })
		if w != "" {
			out = append(out, w)
		}
	}
	return out
}

func shingles(ws []string) map[string]bool {
	out := map[string]bool{}
	for i := 0; i+3 <= len(ws); i++ {
		out[strings.Join(ws[i:i+3], " ")] = true
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	inter := 0
	for s := range a {
		if b[s] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

var (
	inlineLink = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	refLink    = regexp.MustCompile(`^\s{0,3}\[[^\]]+\]:\s*<?(\S+?)>?(?:\s|$)`)
	codeSpan   = regexp.MustCompile("`[^`]*`")
	scheme     = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

// links checks every link between files of the repository: the file must be
// tracked, and the heading an anchor names must exist. Links to other sites
// need the network; they are counted and said to be unchecked, and
// ExternalLinks checks them when gardening.
func links(t Tree) []Problem {
	var out []Problem
	for p, content := range t.Docs {
		external := 0
		for _, l := range scan(content) {
			if l.code {
				continue
			}
			for _, target := range linkTargets(codeSpan.ReplaceAllString(l.text, "")) {
				if scheme.MatchString(target) {
					if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
						external++
					}
					continue
				}
				if why := deadLink(t, p, target); why != "" {
					out = append(out, Problem{Rule: "dead-link", Where: p, Key: "dead-link " + p + " " + target,
						Message: fmt.Sprintf("line %d links to %s: %s", l.n, target, why)})
				}
			}
		}
		if external > 0 {
			out = append(out, Problem{Rule: "links-not-checked", Where: p, Key: "links-not-checked " + p, Size: external,
				Message: fmt.Sprintf("%d link(s) to other sites not checked: that needs the network; lychee checks them when gardening (event schedule)", external)})
		}
	}
	return out
}

// resolve is the file of the repository a link of doc from points to, and
// the anchor it names.
func resolve(from, target string) (file, anchor string) {
	file, anchor, _ = strings.Cut(target, "#")
	file, _, _ = strings.Cut(file, "?")
	if u, err := url.PathUnescape(file); err == nil {
		file = u
	}
	switch {
	case file == "":
		file = from
	case strings.HasPrefix(file, "/"):
		file = path.Clean(strings.TrimPrefix(file, "/"))
	default:
		file = path.Join(path.Dir(from), file)
	}
	return file, anchor
}

// linkTargets are the targets of the links a line of prose holds.
func linkTargets(text string) []string {
	var targets []string
	for _, m := range inlineLink.FindAllStringSubmatch(text, -1) {
		targets = append(targets, m[1])
	}
	if m := refLink.FindStringSubmatch(text); m != nil {
		targets = append(targets, m[1])
	}
	return targets
}

// deadLink says why a link inside the repository leads nowhere; empty if it is fine.
func deadLink(t Tree, from, target string) string {
	file, anchor := resolve(from, target)
	if strings.HasPrefix(file, "../") || file == ".." {
		return "it points outside the repository"
	}
	if !t.exists(file) {
		return "no such file"
	}
	if anchor == "" || !strings.HasSuffix(file, ".md") {
		return ""
	}
	content, ok := t.Docs[file]
	if !ok {
		return "" // not a doc the role reads; its headings are not checked
	}
	if !anchors(content)[anchor] {
		return "no heading gives the anchor #" + anchor
	}
	return ""
}

// pairKey names a pair of passages by their text, in a stable order, so a
// duplicate moved to another doc is still the same duplicate.
func pairKey(a, b string) string {
	if b < a {
		a, b = b, a
	}
	return a + " | " + b
}
