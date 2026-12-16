package acts

import (
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// What the role writes in an issue is read by a person (AGENTS.md,
// "Writing user docs"): a decision it cites is a link they can follow, an
// issue it cites says when it is closed. Both are mechanical, and done by
// the engine on every section it writes, whatever the agent wrote.

var (
	// A link, a bare address or a code span: text left as it is.
	linkSpan = regexp.MustCompile("!?\\[[^\\]]*\\]\\([^)]*\\)|<https?://[^>]*>|https?://\\S+|`[^`\n]*`")
	adrRef   = regexp.MustCompile(`\bADR[- ]?(\d{1,5})\b`)
	// A decision's file: a numbered page in a folder of decisions.
	decisionFile = regexp.MustCompile(`(?i)(?:^|/)(?:adr|adrs|decisions?)/0*(\d+)-[^/]*\.md$`)
)

// outsideLinks applies fn to the parts of text that are no link, address
// nor code span, nor fenced block.
func outsideLinks(text string, fn func(string) string) string {
	var spans [][2]int
	for _, m := range linkSpan.FindAllStringIndex(text, -1) {
		spans = append(spans, [2]int{m[0], m[1]})
	}
	spans = append(spans, codeRanges(text)...)
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	var b strings.Builder
	last := 0
	for _, m := range spans {
		if m[0] < last { // within one already left as it is
			if m[1] > last {
				b.WriteString(text[last:m[1]])
				last = m[1]
			}
			continue
		}
		b.WriteString(fn(text[last:m[0]]))
		b.WriteString(text[m[0]:m[1]])
		last = m[1]
	}
	b.WriteString(fn(text[last:]))
	return b.String()
}

// Decisions are the decision records the commit holds, by number: the
// path of each.
func Decisions(repo string) map[int]string {
	out, _ := exec.Command("git", "-C", repo, "ls-files", "-z").Output()
	found := map[int]string{}
	for _, f := range strings.Split(string(out), "\x00") {
		if m := decisionFile.FindStringSubmatch(f); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				if _, twice := found[n]; !twice {
					found[n] = f
				}
			}
		}
	}
	return found
}

// LinkDecisions makes each decision a text names bare — "ADR-0038" — a
// link to its page on the forge (pages, a file's path after it), when the
// commit holds it; one in a link or a code span is left.
func LinkDecisions(text, pages string, decisions map[int]string) string {
	if pages == "" || len(decisions) == 0 {
		return text
	}
	return outsideLinks(text, func(part string) string {
		return adrRef.ReplaceAllStringFunc(part, func(ref string) string {
			n, _ := strconv.Atoi(adrRef.FindStringSubmatch(ref)[1])
			if path, ok := decisions[n]; ok {
				return "[" + ref + "](" + pages + path + ")"
			}
			return ref
		})
	})
}

// cites finds the issues a text cites: `#12`, as a forge links it, or a
// link to its page on this forge (pages, the issue's number after it); a
// link's end is where a mark goes after it.
func cites(pages string) *regexp.Regexp {
	bare := `(?:^|[^\w&/#\[])#(\d+)\b`
	if pages == "" {
		return regexp.MustCompile(bare)
	}
	page := regexp.QuoteMeta(pages) + `(\d+)\b[^)\s]*\)?`
	return regexp.MustCompile(bare + `|\[#\d+\]\(` + page + `|` + page)
}

// citation is one issue a text cites: its number, and where the cite ends.
type citation struct{ n, start, end int }

// citations are the issues a text cites, outside code — a code span, a
// fenced block —, in their order.
func citations(text, pages string) []citation {
	code := codeRanges(text)
	var out []citation
	for _, m := range cites(pages).FindAllStringSubmatchIndex(text, -1) {
		for g := 2; g < len(m); g += 2 {
			if m[g] < 0 {
				continue
			}
			// The number itself in code is what is left: the character
			// a bare cite holds before its # may close a code span.
			if !slices.ContainsFunc(code, func(r [2]int) bool { return m[g] < r[1] && m[g+1] > r[0] }) {
				n, _ := strconv.Atoi(text[m[g]:m[g+1]])
				out = append(out, citation{n, m[0], m[1]})
			}
			break
		}
	}
	return out
}

var (
	// A fence line: its marker, and what follows it on the line.
	fenceLine  = regexp.MustCompile("(?m)^[ \t]{0,3}(`{3,}|~{3,})([^\n]*)$")
	inlineCode = regexp.MustCompile("`[^`\n]+`")
)

// codeRanges are where a text holds code: each fenced block, to its
// closing fence or the text's end, and each code span outside them. As
// CommonMark reads them: a backtick fence's info string holds no backtick
// (```x``` is a code span); a closing fence has nothing after its marker
// but spaces, of the opening's character and at least its length.
func codeRanges(text string) [][2]int {
	var out [][2]int
	fences := fenceLine.FindAllStringSubmatchIndex(text, -1)
	for i := 0; i < len(fences); i++ {
		open, mark, info := fences[i], text[fences[i][2]:fences[i][3]], text[fences[i][4]:fences[i][5]]
		if mark[0] == '`' && strings.Contains(info, "`") {
			continue // a code span on one line, not a fence
		}
		end := len(text)
		for j := i + 1; j < len(fences); j++ {
			c, rest := text[fences[j][2]:fences[j][3]], text[fences[j][4]:fences[j][5]]
			if c[0] == mark[0] && len(c) >= len(mark) && strings.TrimSpace(rest) == "" {
				end, i = fences[j][1], j
				break
			}
		}
		if end == len(text) {
			i = len(fences)
		}
		out = append(out, [2]int{open[0], end})
	}
	inFence := func(at int) bool {
		return slices.ContainsFunc(out, func(r [2]int) bool { return at >= r[0] && at < r[1] })
	}
	for _, s := range inlineCode.FindAllStringIndex(text, -1) {
		if !inFence(s[0]) {
			out = append(out, [2]int{s[0], s[1]})
		}
	}
	return out
}

// CitedIssues are the issues a text cites, by number, lowest first.
func CitedIssues(text, pages string) []int {
	seen := map[int]bool{}
	var out []int
	for _, c := range citations(text, pages) {
		if c.n > 0 && !seen[c.n] {
			seen[c.n] = true
			out = append(out, c.n)
		}
	}
	sort.Ints(out)
	return out
}

// MarkClosed says "(closed)" after each issue a text cites that is closed
// (closed, by number), once: a reader never takes it for work to come.
func MarkClosed(text, pages string, closed map[int]bool) string {
	if len(closed) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, c := range citations(text, pages) {
		end := c.end
		if !closed[c.n] || strings.HasPrefix(text[end:], " (closed") {
			continue
		}
		b.WriteString(text[last:end])
		b.WriteString(" (closed)")
		last = end
	}
	b.WriteString(text[last:])
	return b.String()
}

// IssueStates says, for the issues a text cites, which are open and which
// closed and why: "#81 (open), #206 (closed as not planned)"; an issue the
// forge does not list (a merge request, another project's) is left out.
func IssueStates(ids []int, open map[int]bool, closed map[int]string) string {
	var out []string
	for _, n := range ids {
		switch reason, ok := closed[n]; {
		case open[n]:
			out = append(out, fmt.Sprintf("#%d (open)", n))
		case ok && reason == "not_planned":
			out = append(out, fmt.Sprintf("#%d (closed as not planned)", n))
		case ok && reason == "duplicate":
			out = append(out, fmt.Sprintf("#%d (closed as a duplicate)", n))
		case ok:
			out = append(out, fmt.Sprintf("#%d (closed)", n))
		}
	}
	return strings.Join(out, ", ")
}

// Each thing is said once in an issue (ADR-0039, amended 2026-10-11): a
// draft of the role's that says again what is above it is not written.
// Measured as near-duplicate text is, by containment over one-word
// shingles (docs/research/issue-formats.md, "A draft that repeats"): the
// share of the draft's words already said above it, common words left
// out. A restated problem is a paraphrase, not a copy: one word, not runs
// of words.

// RepeatedPercentWeighAt is the share of a draft's words already said above it
// past which the role weighs it again, by default
// (`repeated-percent-weigh-at`).
const RepeatedPercentWeighAt = 90

// commonWords are left out of the measure: words any sentence holds, which
// say nothing of what it is about.
var commonWords = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(`a an the and or but of to in on at by for with from as is are was
		were be been it its this that these those not no so then than i me my we our you your he him
		his she her they them their has have had do does did can could will would should may might must
		only just also all any each some such if when while into out up over about who what which there
		here how why one`) {
		out[w] = true
	}
	return out
}()

// contentWords are the words a text says something with: lowercased runs
// of letters and digits, common words out; code is words too.
func contentWords(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(record.Markup.ReplaceAllString(text, " ")), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if !commonWords[w] {
			out[w] = true
		}
	}
	return out
}

// Repeated is the share of a draft's words already said in above, in
// percent, rounded: containment of the draft in the text above it. 0 for
// a draft that holds no word.
func Repeated(draft, above string) int {
	words, said := contentWords(draft), contentWords(above)
	if len(words) == 0 {
		return 0
	}
	n := 0
	for w := range words {
		if said[w] {
			n++
		}
	}
	return (200*n + len(words)) / (2 * len(words))
}

// withoutTop is a body with its description taken out, the engine's lines
// there kept, in their order, above its sections; with fold, the blocks a
// role folded there kept too, whole: none dropped (#841).
func withoutTop(body string, fold bool) string {
	top, rest := record.SplitTop(body)
	lines := strings.Split(top, "\n")
	var kept []string
	next := 0
	for _, b := range foldedBlocks(top) {
		kept = append(kept, engineLines(lines[next:b[0]])...)
		if fold {
			kept = append(kept, strings.TrimSpace(strings.Join(lines[b[0]:b[1]], "\n")))
		}
		next = b[1]
	}
	kept = append(kept, engineLines(lines[next:])...)
	if rest = strings.TrimSpace(rest); rest != "" {
		kept = append(kept, rest)
	}
	return strings.Join(kept, "\n\n")
}

// engineLines are the engine's lines among a description's, trimmed.
func engineLines(lines []string) []string {
	var kept []string
	for _, l := range lines {
		if t := strings.TrimSpace(l); record.EngineLine.MatchString(t) {
			kept = append(kept, t)
		}
	}
	return kept
}

// Folded is what a role folded in its text on top, each block
// `<details>` … `</details>` whole, in its order: a finding's cause in the
// code and its fix. It is the builder's: as the top is taken into the
// Need, it moves below the line, never dropped (#841).
func Folded(body string) string {
	top, _ := record.SplitTop(body)
	lines := strings.Split(top, "\n")
	var blocks []string
	for _, b := range foldedBlocks(top) {
		blocks = append(blocks, strings.TrimSpace(strings.Join(lines[b[0]:b[1]], "\n")))
	}
	return strings.Join(blocks, "\n\n")
}

// foldedBlocks are the lines of a text's folded blocks, each [first, end):
// from a line opening `<details`, outside fenced code, to the line closing
// it, the blocks it holds counted. A block never closed is none.
func foldedBlocks(text string) [][2]int {
	var blocks [][2]int
	fence, depth, start := "", 0, 0
	for i, l := range strings.Split(text, "\n") {
		var code bool
		if fence, code = record.InFence(l, fence); code {
			continue
		}
		t := strings.TrimSpace(l)
		if depth == 0 {
			if !strings.HasPrefix(t, "<details") {
				continue
			}
			start = i
		}
		if depth += strings.Count(t, "<details") - strings.Count(t, "</details>"); depth <= 0 {
			blocks = append(blocks, [2]int{start, i + 1})
			depth = 0
		}
	}
	return blocks
}
