package documentalist

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/docmark"
	"github.com/JN0V/workline/internal/runner/role"
)

// splittable are the sizes a doc's task weighs, strongest first: the doc
// is left whole, cut, deleted from, regrouped or split. A folder that seems
// too big needs another kind of move.
var splittable = []string{"doc-too-long", "agent-file-too-long", "section-too-long"}

// splitTask is what the judge needs to know about a run weighing a doc
// that seems too big.
type splitTask struct {
	Doc  string   `yaml:"doc"`
	Keys []string `yaml:"keys"` // the sizes the task asks about
}

// splitCandidates are the docs a gardening run may weigh, the first with the
// strongest size first: the run takes the first not left whole as it is nor
// waiting on a merge request, however large its task.
// One doc a run keeps each change reviewable. A history doc is never one:
// moving its parts away rewrites the record (WaterMeter's CHANGELOG.md,
// chosen and refused two nights running); its budget is
// reported, for a person.
func splitCandidates(problems []Problem) []*splitTask {
	var out []*splitTask
	seen := map[string]bool{}
	for _, rule := range splittable {
		of := slices.DeleteFunc(slices.Clone(problems), func(p Problem) bool { return p.Rule != rule })
		slices.SortStableFunc(of, func(a, b Problem) int { return b.Size - a.Size }) // the most over first
		for _, p := range of {
			doc, _, _ := strings.Cut(p.Where, "#")
			if isHistory(doc) || seen[doc] {
				continue
			}
			seen[doc] = true
			out = append(out, &splitTask{Doc: doc, Keys: []string{p.Key}})
		}
	}
	return out
}

// weighedKey is the header line recording the body a doc was left whole
// as (`weighed: <hash>`), written with the agent's reason: the doc is not
// weighed again until it changes.
const weighedKey = "weighed"

// leftWhole says whether a doc's header records it was left whole as it
// is now.
func leftWhole(content string) bool {
	return headerRecord(content, weighedKey) == readerHash(content)
}

// weighedNote is said on the sizes of a doc left whole as it is now.
const weighedNote = "\n(left whole by the agent as it is now, its reason in the merge request recording it: not weighed again until it changes)"

// inbound lists, by doc, the lines of the other docs linking to a part of
// doc: a part that moves takes these links with it.
func inbound(t Tree, doc string) map[string][]string {
	out := map[string][]string{}
	for p, content := range t.Docs {
		for _, l := range scan(content) {
			for _, target := range linkTargets(codeSpan.ReplaceAllString(l.text, "")) {
				if file, anchor := resolve(p, target); p != doc && !l.code && file == doc && anchor != "" && !scheme.MatchString(target) {
					out[p] = append(out[p], fmt.Sprintf("%s:%d: %s", p, l.n, l.text))
					break
				}
			}
		}
	}
	return out
}

// writeSplitTask writes the question for the agent: the doc with its line
// numbers, the size it seems past, the docs around it, and the lines
// linking to its parts. A size is an indicator: the agent answers it with a
// judgement, one of five, as a person would.
func writeSplitTask(c *splitTask, problems []Problem, t Tree, s Budgets) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Kind: split\n\n%s seems too big for its reader:\n\n", c.Doc)
	var others []string
	for _, p := range problems {
		switch w, _, _ := strings.Cut(p.Where, "#"); {
		case slices.Contains(c.Keys, p.Key):
			fmt.Fprintf(&b, "- %s %s: %s\n", p.Rule, p.Where, p.Message)
		case w == c.Doc && slices.Contains(splittable, p.Rule):
			others = append(others, fmt.Sprintf("- %s %s: %s", p.Rule, p.Where, p.Message))
		}
	}
	if len(others) > 0 {
		b.WriteString("\nAlso past a size in this doc, to weigh with it:\n\n" + strings.Join(others, "\n") + "\n")
	}
	// The pointer's budget, said where a project keeps it on.
	size, judged := "", ""
	if s.PointerWords > 0 {
		size, judged = fmt.Sprintf(" of about %d words", s.PointerWords), ": a longer one is put to a judge"
	}
	b.WriteString(`
A size is a question, never an order: weigh what the page's reader needs, and
answer with one judgement:

- Leave it: it reads best whole (a reference read as one block, a table
  looked up in one place). Patch nothing; give a ` + "`note`" + ` naming the doc
  (` + "`- note: {doc: <path>, text: \"…\"}`" + `), one sentence saying why.
- Cut: a part another page already says. Replace it with a sentence and a
  link to that page; what goes is found there, as written.
- Delete: a part no longer true. Take it out, with a ` + "`claim`" + ` beside
  the patch for each place: the doc's lines, and a source's words, quoted
  exactly from the code (` + "`status: contradicted`, `source: {path, quote}`" + `),
  or a name the code no longer has (` + "`status: gone`, `name`" + `).
- Regroup: a part that belongs on another page of the docs. Move it there,
  as written, and leave a sentence and a link in its place; that page keeps
  every line it has.
- Split for a reader's reason: parts a person reads apart (an operator's
  settings, a newcomer's first steps). Move whole parts into new pages, and
  give a ` + "`note`" + ` naming the doc, one sentence naming that reader's reason.

Never split nor squeeze to pass a count: a page may stay past its size, and a
part may be short. Cut, delete and regroup may go with a split, in one patch.

What moves — a section, a list, a table — moves as written: its lines are
checked to be found, unchanged but for where their links point, in the page
they join. Do not squeeze sentences, or drop a rule written as MUST or
SHOULD. Write nothing new but pointers — a paragraph, list item or table
row` + size + ` linking to the page a part joined, in the part's
place, or back to the doc ("Part of [the run](run.md).") — and headings made
of the words of the doc's headings. A pointer only points` + judged + `.
A link moved points where it did, at the doc, or at a page a
part joined. A new page goes beside the doc, named after
it (run.md, run-people.md), with a header holding only ` + "`checked`" + ` and
` + "`sources`" + ` (the doc's values): its ` + "`checked`" + ` as it is — the
lines moved are the lines it vouched for — and those of its ` + "`sources`" + `
the page speaks of; none if the doc has none. One patch, a unified diff; a
new page is created with --- /dev/null and +++ b/<path>.

A page among the user pages answers to the reader rules (every decision,
doc or issue it names linked, reachable from the docs): the patch is refused
for each problem it adds. A paragraph or a cell past its word budget is
said, not refused.
`)
	fmt.Fprintf(&b, "\nA page under %d words (`budgets.page-words`) seems small: does its reader need it alone, or with its neighbour?\n", s.PageWords)
	in := inbound(t, c.Doc)
	if len(in) > 0 {
		b.WriteString("\nThese lines of other docs link to its parts. A link to a part you move points at the page it joins: change where it points, and nothing else of those lines:\n\n")
		for _, p := range slices.Sorted(maps.Keys(in)) {
			b.WriteString(strings.Join(in[p], "\n") + "\n")
		}
	}
	b.WriteString("\nThe docs next to it, with their line counts:\n\n")
	dir := path.Dir(c.Doc)
	var near []string
	for p, content := range t.Docs {
		if path.Dir(p) == dir || strings.HasPrefix(p, dir+"/") {
			near = append(near, fmt.Sprintf("- %s (%d lines)", p, lineCount(content)))
		}
	}
	sort.Strings(near)
	b.WriteString(strings.Join(near, "\n") + "\n\nThe doc as it is now, with its line numbers:\n\n```\n")
	for i, l := range strings.Split(strings.TrimSuffix(t.Docs[c.Doc], "\n"), "\n") {
		fmt.Fprintf(&b, "%4d | %s\n", i+1, l)
	}
	b.WriteString("```\n")
	return b.String()
}

var rule = regexp.MustCompile(`\b(MUST|SHOULD)\b`)

// judgeSplit checks the answer to a doc that seems too big. A note alone
// leaves the doc as it is. A patch may cut, delete, regroup and split: it
// touches the doc, new pages beside it carrying its header, and existing
// docs a part joins or whose links to its parts follow them; quotes at the
// lines cited; every line that leaves the doc joins a page unchanged
// (headings may change level, links where they point), or is said on a page
// the doc links to (cut), or is cited by a claim (delete); a page a part
// joins keeps its lines; no MUST or SHOULD lost; each page a part joins
// linked from the doc; a new page named for its reader's reason, in a note;
// no new problem anywhere. No size refuses an answer: a page may stay past
// its size, and a part may be short. left are the task's sizes an answer
// accepted leaves the doc past, each with its size once applied: the
// problem stays reported, for the next gardening. A pointer longer than
// the task says, and a paragraph or a cell past its words, are weighed (w),
// never refused on the count.
func judgeSplit(repo string, s Settings, c *splitTask, intents, fallback []intent.Intention) (refused []verdict.Finding, w weighing, left map[string]string, err error) {
	if !proposedPatch(intents, fallback) {
		return nil, w, nil, nil // no agent, or a note leaving the doc as it is: the findings are reported as they are
	}
	refuse := func(rule, where, msg string) {
		refused = append(refused, verdict.Finding{Rule: rule, Where: where, Message: msg})
	}
	tree, err := loadTree(repo, s.Docs)
	if err != nil {
		return nil, w, nil, err
	}
	after := map[string]string{}
	for p, content := range tree.Docs {
		after[p] = content
	}
	files := map[string]bool{}
	for f := range tree.Files {
		files[f] = true
	}
	var created, joined []string // new pages; existing docs a part joins, or whose links to its parts follow them
	ours := func(file string) bool {
		return file == c.Doc || slices.Contains(created, file) || slices.Contains(joined, file)
	}
	type docDiff struct {
		old string
		f   fileDiff
	}
	var ofDoc []docDiff // the doc's parts of the patches, placed: what a claim is read against
	linking := inbound(tree, c.Doc)
	for _, in := range intents {
		if in.Kind != "patch" || isFallback(in, fallback) {
			continue
		}
		diff, ok := in.Value.(string)
		if !ok {
			refuse("patch-not-diff", "patch", "send a unified diff, so what it moves can be checked against the doc")
			continue
		}
		if _, err := gitIn(repo, intent.NormalizeDiff(diff), "apply", "--recount", "--unidiff-zero", "--check", "-"); err != nil {
			refuse("patch-does-not-apply", "patch", err.Error())
			continue
		}
		parsed, err := parseDiff(diff)
		if err != nil {
			refuse("patch-unreadable", "patch", err.Error())
			continue
		}
		for _, f := range parsed {
			isNew := !files[f.path]
			if _, err := os.Stat(filepath.Join(repo, f.path)); err == nil {
				isNew = false
			}
			_, isDoc := tree.Docs[f.path]
			switch {
			case f.path == c.Doc:
				ofDoc = append(ofDoc, docDiff{old: after[f.path], f: placed(after[f.path], f)})
				now, bad, why := applyDoc(after[f.path], f, diff)
				if bad != "" {
					refuse(bad, f.path, why)
					continue
				}
				after[f.path] = now
			case isDoc && (linking[f.path] != nil || !isHistory(f.path) && !archived(tree.Docs[f.path])):
				now, bad, why := applyDoc(after[f.path], f, diff)
				if bad != "" {
					refuse(bad, f.path, why)
					continue
				}
				after[f.path] = now
				if !slices.Contains(joined, f.path) {
					joined = append(joined, f.path)
				}
			case isNew && strings.HasSuffix(f.path, ".md") && matchAny(s.Docs, f.path):
				var lines []string
				for _, h := range f.hunks {
					for _, l := range h.lines {
						if l[0] == '+' {
							lines = append(lines, l[1:])
						}
					}
				}
				after[f.path] = strings.Join(lines, "\n") + "\n"
				if bad, why := bornHeader(tree.Docs[c.Doc], after[f.path]); bad != "" {
					refuse(bad, f.path, why)
					continue
				}
				files[f.path] = true
				created = append(created, f.path)
			default:
				refuse("patch-off-task", f.path, "an answer to a doc's size touches the doc, the new pages it creates, the docs a part joins and the links to its parts, nothing else; a record or an archived doc is joined by no part; new pages go under the docs folders, as .md")
			}
		}
	}
	if len(refused) > 0 {
		return refused, w, nil, nil
	}
	// A split says why a reader reads its parts apart: the person merging
	// reads it, and a page split for a count alone is not one.
	if len(created) > 0 && notesSaid(intents, fallback, c.Doc) == "" {
		refuse("reason-unsaid", c.Doc, "a split names its reader's reason: give a `note` naming the doc, one sentence saying who reads its parts apart, and why")
	}
	hb, _ := docmark.Header(tree.Docs[c.Doc])
	if ha, _ := docmark.Header(after[c.Doc]); ha != hb {
		refuse("rewritten", c.Doc, "an answer to a doc's size leaves the doc's header as it is")
	}
	// A page a part joins keeps every line it had, changed only where its
	// links to the doc point; the lines it gains are checked as a new
	// page's are.
	gainedAt := map[string]map[int]bool{} // a page a part joins -> the lines the answer gives it
	for _, p := range joined {
		had := map[string][]string{}
		for _, l := range scan(tree.Docs[p]) {
			had[normal(l.text)] = append(had[normal(l.text)], l.text)
		}
		gainedAt[p] = map[int]bool{}
		relinked := true
		for _, l := range scan(after[p]) {
			n := normal(l.text)
			raws := had[n]
			if len(raws) == 0 {
				gainedAt[p][l.n] = true
				continue
			}
			i := max(0, slices.Index(raws, l.text))
			relinked = relinked && retargeted(p, raws[i], p, l.text, func(was, is string) bool { return was == c.Doc && ours(is) })
			had[n] = slices.Delete(raws, i, i+1)
		}
		if !relinked {
			refuse("rewritten", p, "a doc linking to a part that moves changes where those links point, to the page the part joins, nothing else; a link to another doc stays as it is")
		}
		for _, l := range scan(tree.Docs[p]) {
			if n := normal(l.text); n != "" && len(had[n]) > 0 {
				refuse("rewritten", p, fmt.Sprintf("%q left %s: a page a part joins keeps every line it had, changed only where its links to the doc point", strings.TrimSpace(l.text), p))
				break
			}
		}
		if len(gainedAt[p]) > 0 && (isHistory(p) || archived(tree.Docs[p])) {
			refuse("patch-off-task", p, "a record or an archived doc is joined by no part: only its links to the parts follow them")
		}
	}
	// Moved, not rewritten: each line of the doc is found once, in the doc
	// or a page it joins, its links pointing where they did, at the doc, or
	// at a page a part joined. Nothing is written anew but headings made of
	// the doc's headings' words, and pointers: paragraphs linking to a page
	// of the docs; one longer than budgets.pointer-words is weighed by the
	// judge, never refused on its length.
	pool, heads, had := map[string][]string{}, map[string]bool{}, map[string]bool{} // a line as a split may move it -> the doc's lines so written
	for _, l := range scan(tree.Docs[c.Doc]) {
		pool[normal(l.text)] = append(pool[normal(l.text)], l.text)
		had[strings.TrimSpace(l.text)] = true
		for _, w := range headWords(l) {
			heads[w] = true
		}
	}
	var gained []string
	pointed := map[string]bool{} // the pages the pointers written in the doc link to: where a part cut is said
	kept := map[string]bool{}    // a page and a definition's label
	pages := append(append([]string{c.Doc}, created...), joined...)
	for _, p := range pages {
		var para []string
		pointer := func() {
			text := strings.Join(para, " ")
			targets := linkTargets(text)
			ok := len(targets) > 0 && !rule.MatchString(text)
			for _, t := range targets {
				file, _ := resolve(p, t)
				_, isDoc := tree.Docs[file]
				ok = ok && !scheme.MatchString(t) && (ours(file) || isDoc) && file != p
			}
			switch n := words(text); {
			case len(para) > 0 && !ok:
				refuse("written-anew", p, fmt.Sprintf("%q is written anew: an answer to a doc's size adds only a pointer, linking to a page of the docs, and no MUST or SHOULD", strings.TrimSpace(text)))
			case len(para) > 0:
				if o, past := role.Counted("documentalist", "budgets.pointer-words").Over(s.Budgets.PointerWords, n); past {
					f := o.Finding("written-anew", p, count.Unweighed, "put to a judge: does it only point?")
					w.weigh(f, fmt.Sprintf("A split of %s wrote this pointer in %s: %s. Does it only point to where the part went, saying nothing the doc did not?\n\n> %s", c.Doc, p, f.Message, strings.TrimSpace(text)))
				}
			}
			for _, t := range targets {
				if file, _ := resolve(p, t); len(para) > 0 && ok && p == c.Doc {
					pointed[file] = true
				}
			}
			para = nil
		}
		for _, l := range scan(after[p]) {
			if gainedAt[p] != nil && !gainedAt[p][l.n] {
				pointer() // a line the page a part joins had already
				continue
			}
			n := normal(l.text)
			switch raws := pool[n]; {
			case n == "":
				pointer()
			case len(raws) > 0:
				i := max(0, slices.Index(raws, l.text))
				if !retargeted(c.Doc, raws[i], p, l.text, func(_, is string) bool { return ours(is) }) {
					refuse("link-retargeted", p, fmt.Sprintf("%q: a link moved points where it did, at the doc, or at a page a part joined", strings.TrimSpace(l.text)))
				}
				pool[n] = slices.Delete(raws, i, i+1)
				pointer()
			case l.heading > 0 && !l.code:
				pointer()
				if slices.ContainsFunc(headWords(l), func(w string) bool { return !heads[w] }) {
					refuse("written-anew", p, fmt.Sprintf("%q: a new heading is made of the words of the doc's headings", strings.TrimSpace(l.text)))
				}
			case had[strings.TrimSpace(l.text)] && refLink.MatchString(l.text) && !kept[p+"\x00"+strings.TrimSpace(strings.SplitAfter(l.text, "]")[0])] && strings.Count(after[p], strings.TrimSpace(strings.SplitAfter(l.text, "]")[0])) > 1:
				kept[p+"\x00"+strings.TrimSpace(strings.SplitAfter(l.text, "]")[0])] = true // a reference definition the doc holds, word for word, kept once beside its uses on another page
				pointer()
			default:
				// A list item or a table row is a pointer of its own: a list of
				// six pointers is six pointers, not one paragraph of 54 words.
				if (listItem.MatchString(l.text) || tableLine.MatchString(l.text)) && len(linkTargets(strings.Join(para, " "))) > 0 {
					pointer()
				}
				para, gained = append(para, l.text), append(gained, n)
			}
		}
		pointer()
	}
	// A line that left the doc and joined no page is cut, said as a passage
	// on a page a pointer the answer wrote in the doc links to, or deleted,
	// cited by a claim as no longer true.
	var gone []string
	for _, l := range scan(tree.Docs[c.Doc]) {
		if n := normal(l.text); n != "" && len(pool[n]) > 0 && !editedInPlace(n, gained) {
			pool[n] = pool[n][1:]
			gone = append(gone, l.text)
		}
	}
	gone = slices.DeleteFunc(gone, func(l string) bool { return saidOn(l, pointed, c.Doc, after) })
	if len(gone) > 0 {
		cc, err := newCiteContext(repo, tree.Files)
		if err != nil {
			return nil, w, nil, err
		}
		claims, unread := readCitations(intents)
		var places []placeRefusal
		for _, d := range ofDoc {
			p, _, _, _ := cc.citationRefusals(c.Doc, d.old, d.f, claims, unread, true)
			places = append(places, p...)
		}
		said := map[int]bool{}
		for _, l := range gone {
			i := slices.IndexFunc(places, func(pl placeRefusal) bool {
				return slices.ContainsFunc(pl.block.removed, func(r string) bool { return normal(r) == normal(l) })
			})
			switch {
			case i < 0: // cited, as no longer true
			case !said[i]:
				said[i] = true
				rule := places[i].rule
				if rule == "removal-uncited" {
					rule = "rewritten" // moved, cut or deleted: none of the three
				}
				refuse(rule, c.Doc, fmt.Sprintf("%q left the doc and joined no page: a line that leaves joins a page as it is, is said as written on the page the sentence left in its place links to, or is no longer true, cited by a claim; %s", strings.TrimSpace(l), places[i].why))
			}
		}
	}
	// No rule lost.
	before, now := 0, 0
	for _, p := range append([]string{c.Doc}, joined...) {
		before += len(rule.FindAllString(tree.Docs[p], -1))
	}
	for _, p := range pages {
		now += len(rule.FindAllString(after[p], -1))
	}
	if now < before {
		refuse("rule-lost", c.Doc, fmt.Sprintf("the doc held %d MUST or SHOULD, and %d remain", before, now))
	}
	// Each page a part joins is reached from the doc.
	linked := linksFrom(c.Doc, after[c.Doc])
	for _, p := range append(slices.Clone(created), joined...) {
		if !linked[p] && (gainedAt[p] == nil || len(gainedAt[p]) > 0) {
			refuse("not-linked", p, fmt.Sprintf("%s does not link to %s; leave a sentence and a link where the part was", c.Doc, p))
		}
	}
	if len(refused) > 0 {
		return refused, w, nil, nil
	}
	// No new problem, but a size: a size is a question, never a refusal,
	// whether the doc stays past it or a page is short.
	old := map[string]Problem{}
	for _, p := range Hygiene(tree, s.Budgets, s.Duplicates) {
		old[p.Key] = p
	}
	for _, p := range Hygiene(Tree{Docs: after, Files: files}, s.Budgets, s.Duplicates) {
		if slices.Contains(c.Keys, p.Key) {
			if left == nil {
				left = map[string]string{}
			}
			left[p.Key] = p.Message
		}
		switch prev, was := old[p.Key]; {
		case budgetRule[p.Rule] || slices.Contains(splittable, p.Rule):
		case p.Rule == "links-not-checked" && slices.Contains(pages, p.Where):
		case !was || p.Size > prev.Size:
			refuse("patch-introduces", p.Where, p.Rule+": "+p.Message)
		}
	}
	// The user pages too: a page among them answers to the reader rules,
	// counted with the doc, a line moved taking its problem with it.
	as := map[string]string{}
	for _, p := range append(slices.Clone(created), joined...) {
		as[p] = c.Doc
	}
	for _, p := range readerIntroduced(tree, Tree{Docs: after, Files: files}, s.Reader, as) {
		if budgetRule[p.Rule] {
			crossed(&w, p)
			continue
		}
		refuse("patch-introduces", p.Where, p.Rule+": "+p.Message)
	}
	return refused, w, left, nil
}

// saidOn says whether a line cut from doc is said on a page its pointers
// link to: found there as a passage — its words in a row, as a reader reads
// them, a link's target aside —, not only most of its words, nor its words
// scattered over the page: a word as short as "not" turns a line into its
// opposite. A line of no words says nothing.
func saidOn(l string, pages map[string]bool, doc string, docs map[string]string) bool {
	ws := readWords(l)
	if len(ws) == 0 {
		return true
	}
	for p := range pages {
		if p != doc && docs[p] != "" && passageIn(ws, readWords(docs[p])) {
			return true
		}
	}
	return false
}

// readWords are a text's words as its reader reads them: a link's text
// kept, its target left out.
func readWords(s string) []string {
	return normalWords(linkURL.ReplaceAllString(s, "]"))
}

// passageIn says whether the words ws are a passage of the words page: all
// of them, in a row.
func passageIn(ws, page []string) bool {
	for i := 0; i+len(ws) <= len(page); i++ {
		if slices.Equal(page[i:i+len(ws)], ws) {
			return true
		}
	}
	return false
}

// applyDoc applies one file of a patch to an existing doc, as git will: the
// lines it cites, once the engine places its hunks (placed, mended), must be
// quoted as they are, and it must leave derived blocks alone. rule and why
// say what is wrong, if anything.
func applyDoc(old string, f fileDiff, diff string) (now, rule, why string) {
	f = placed(old, f)
	if why := misquoted(old, f); why != "" {
		return "", "misquoted", why
	}
	if touchesDerived(old, f) {
		return "", "derived-block", "the patch changes lines between workline:derive markers; they are regenerated from the code, never written"
	}
	now = applyHunks(old, f)
	byGit, err := gitApplied(f.path, old, diff, false)
	if err != nil {
		// Git cannot apply the hunks as written: what lands is the doc's
		// part written anew from them as placed — the reader task's own
		// patch, or the one placedPatch wrote —, which git is asked about
		// (#592).
		var part string
		if part, _, err = writtenAnew(old, f); err == nil {
			byGit, err = gitApplied(f.path, old, part, false)
		}
	}
	if err != nil || byGit != now {
		return "", "patch-ambiguous", "git would apply this diff differently from how it reads; send a plain unified diff"
	}
	// Moving text gives no source to read: `checked` stays.
	if checkedOf(now) != checkedOf(old) {
		return "", "checked-unread", "the patch moves `checked`, but this task gives none of the doc's sources: moving text vouches for nothing, so leave the header as it is"
	}
	return now, "", ""
}

// bornHeader says what a new page's header lacks to carry the doc's, or
// "": the doc's `checked`, as it is — the lines moved are the lines it
// vouched for, and no other —, and `sources` among the doc's.
func bornHeader(doc, page string) (rule, why string) {
	var d, p docmark.Frontmatter
	dm, _ := docmark.Header(doc)
	pm, _ := docmark.Header(page)
	if yaml.Unmarshal([]byte(pm), &p) != nil || checkedOf(page) != checkedOf(doc) {
		return "checked-unread", fmt.Sprintf("the new page's `checked` must be the doc's, as it is (%q): the lines moved are the lines it vouched for, and no other", checkedOf(doc))
	}
	_ = yaml.Unmarshal([]byte(dm), &d) // a broken header is reported by ParseDoc
	var keys map[string]yaml.Node
	_ = yaml.Unmarshal([]byte(pm), &keys)
	for k := range keys {
		if k != "checked" && k != "sources" {
			return "header-not-carried", "the new page's header holds `" + k + "`: a page split off carries the doc's `checked` and `sources` alone, what the engine sets; who verified or judged the doc did not do it for this page"
		}
	}
	for _, src := range p.Sources {
		if !slices.Contains(d.Sources, src) {
			return "sources-not-carried", "the new page names " + src + " in `sources`, which the doc does not: a page split off speaks of the doc's sources"
		}
	}
	if len(d.Sources) > 0 && len(p.Sources) == 0 {
		return "sources-not-carried", "the doc names its `sources`: give the new page those its lines speak of"
	}
	return "", ""
}

// retargeted says whether the links of a line, moved from one doc to
// another, point where they did — the same file and anchor, a link to
// another site unchanged — or from a file to another ok allows.
func retargeted(from, old, to, now string, ok func(was, is string) bool) bool {
	was, is := linkTargets(old), linkTargets(now)
	for i := range min(len(was), len(is)) {
		fw, aw := resolve(from, was[i])
		fi, ai := resolve(to, is[i])
		switch {
		case scheme.MatchString(was[i]) || scheme.MatchString(is[i]):
			if was[i] != is[i] {
				return false
			}
		case fw != fi || aw != ai:
			if !ok(fw, fi) {
				return false
			}
		}
	}
	return len(was) == len(is)
}

// headWords are the words of a heading, lowercased, or none.
func headWords(l line) []string {
	if l.heading == 0 || l.code {
		return nil
	}
	return strings.FieldsFunc(strings.ToLower(l.text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// editedInPlace says whether a line left the doc only to come back changed a
// little — a reference to a part that moved ("below" becoming "in x.md") —
// which a gained line shows by keeping most of its words.
func editedInPlace(line string, gained []string) bool {
	words := strings.Fields(line)
	for _, g := range gained {
		has := map[string]bool{}
		for _, w := range strings.Fields(g) {
			has[w] = true
		}
		kept := 0
		for _, w := range words {
			if has[w] {
				kept++
			}
		}
		if len(words) > 0 && kept*10 >= len(words)*7 {
			return true
		}
	}
	return false
}

// normal is a line as a split may move it: trimmed, a heading at any level,
// and its links, inline or defined, pointing anywhere; their titles stay.
func normal(l string) string {
	l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#"))
	if m := refLink.FindStringSubmatchIndex(l); m != nil {
		l = l[:m[2]] + l[m[3]:]
	}
	return inlineLink.ReplaceAllStringFunc(l, func(m string) string {
		return strings.Replace(m, inlineLink.FindStringSubmatch(m)[1], "", 1)
	})
}

// linksFrom lists the files of the repository a doc links to.
func linksFrom(doc, content string) map[string]bool {
	out := map[string]bool{}
	for _, l := range scan(content) {
		if l.code {
			continue
		}
		for _, m := range inlineLink.FindAllStringSubmatch(codeSpan.ReplaceAllString(l.text, ""), -1) {
			file, _, _ := strings.Cut(m[1], "#")
			if file == "" || scheme.MatchString(file) {
				continue
			}
			if strings.HasPrefix(file, "/") {
				out[path.Clean(strings.TrimPrefix(file, "/"))] = true
			} else {
				out[path.Join(path.Dir(doc), file)] = true
			}
		}
	}
	return out
}

// notesSaid is what the agent's notes about doc say, one after the other,
// or "": why a doc that seems too big is left whole, or split. A note
// naming other docs only is not about it.
func notesSaid(intents, fallback []intent.Intention, doc string) string {
	var said []string
	for _, in := range intents {
		text, docs, ok := noteOf(in.Value)
		if in.Kind != "note" || isFallback(in, fallback) || !ok || text == "" {
			continue
		}
		if docs == nil || slices.ContainsFunc(docs, func(d string) bool { return d == doc || strings.HasSuffix(doc, "/"+d) }) {
			said = append(said, text)
		}
	}
	return strings.Join(said, " ")
}

// proposedPatch says whether the agent proposed a patch of its own.
func proposedPatch(intents, fallback []intent.Intention) bool {
	for _, in := range intents {
		if in.Kind == "patch" && !isFallback(in, fallback) {
			return true
		}
	}
	return false
}
