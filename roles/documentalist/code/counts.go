package documentalist

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/line/issue/docmark"
)

// A line count off (ADR-0014, step 2): a count of lines a doc gives for one
// of its source files, off from the file as it is. No agent counts: the
// engine does, and only lines — a count of tests, fields or anything else is
// never guessed here; a project derives those (`derive`).

// countOff is one count a doc states wrong.
type countOff struct {
	line   int    // the doc's line, 1-based
	named  string // the file as the doc names it
	file   string // the source file it is
	stated string // the count as written, "~283" or "524"
	approx string // the word making it a rough count, as written: "about", "~"
	real   int
}

func (c countOff) message() string {
	file := c.file
	if file == "" {
		file = "the sum of the table's files"
	}
	return fmt.Sprintf("`%s` has %d lines, not %s (line %d, %s)", c.named, c.real, c.stated, c.line, file)
}

// countNumber is a count as a doc writes it: "524", its thousands apart or not,
// "1,008", "1 008", the space a no-break, narrow, thin or figure one as well
// as a keyboard's: the spaces the removal rule makes plain. Two numbers a
// lone space apart, "10 100", are one, as the removal rule reads them: the
// SI way of writing thousands leaves a reader no other reading.
const countNumber = `\d{1,3}(?:,\d{3})+|\d{1,3}(?:[ \x{00A0}\x{202F}\x{2009}\x{2007}]\d{3})+|\d+`

// whole is a number as digits alone: "1,008" and "1 008" are "1008".
func whole(n string) string { return strings.ReplaceAll(plain(n), ",", "") }

var (
	// countIn is a count of lines in prose or a listing: "524 lines",
	// "(~283 lines)", "about 1,008 LOC", "1 200 lines". The singular ("an
	// 800-line limit") is an adjective, never a count.
	countIn = regexp.MustCompile(`(?i)(~\s*|\b(?:about|approximately|approx\.|around|roughly|nearly)\s+)?\b(` + countNumber + `)\s+(?:lines|LOC)\b`)
	// countSaid is a count of lines written without "lines", after the
	// file it counts: "`OTA.cpp` line count (607)", "line count: 607"
	// (DomoticsCore, ADR-0014 step 4).
	countSaid = regexp.MustCompile(`(?i)\bline count\s*(?:\(\s*|:\s*|\s(?:is|of)\s+)(~\s*|\b(?:about|approximately|approx\.|around|roughly|nearly)\s+)?\b(` + countNumber + `)\b`)
	// countBefore is a count of lines as an adjective, right before the
	// file it counts: "a 216-line `JsonStreamWriter.h`". Before anything
	// else ("the 800-line limit") it is no count.
	countBefore = regexp.MustCompile(`(?i)(~\s*|\b(?:about|approximately|approx\.|around|roughly|nearly)\s+)?\b(` + countNumber + `)-line\s+[` + "`" + `*_]*`)
	// fileNamed is a file name as a doc writes it: `Clock.h`, include/Clock.h.
	fileNamed = regexp.MustCompile(`[A-Za-z0-9_][A-Za-z0-9_./-]*\.[A-Za-z][A-Za-z0-9]{0,7}\b`)
	// limitWord makes a number a limit or a bound, not a count.
	limitWord = regexp.MustCompile(`(?i)[<>≤≥]|\b(?:under|over|below|above|limit|limits|max|maximum|min|minimum|target|less than|more than|fewer than|up to|at most|at least|exceeds?|exceeding)\b`)
	// limitAfter, right after a count, makes it a limit: "800 lines max".
	limitAfter = regexp.MustCompile(`(?i)^\W*(?:max|maximum|limit|hard limit|at most|or (?:less|fewer)|per file)\b`)
	// sentenceEnd between a file and a count: they belong to two sentences.
	sentenceEnd = regexp.MustCompile(`[.!?;]\s+[A-Z(]`)
	// totalCell names a table's row of totals: "Total", "**Total**".
	totalCell = regexp.MustCompile(`(?i)^total$`)
	// countCell is a table cell holding a count alone: "524", "~283",
	// "1,008", "1 008".
	countCell = regexp.MustCompile(`^(~\s*)?(` + countNumber + `)$`)
	// linesHeader is the heading of a table's column of line counts.
	linesHeader = regexp.MustCompile(`(?i)^(?:lines|loc|line count|lines of code|# ?lines)$`)
)

// countReach is how far, in characters, a count may stand after the file it
// belongs to on the same line: "`MQTT_impl.h` is the largest file at
// approximately 557 lines" is 45; a listing's comment column, about 60.
const countReach = 80

// sourceFiles lists the tracked files a doc's sources cover, in this
// repository: a file named, or every file under a folder named.
func sourceFiles(d *docmark.Doc, files map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, src := range d.Sources {
		name, p, _ := splitSource(src)
		if name != "" {
			continue
		}
		p = strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/")
		for f := range files {
			if (f == p || p == "." || strings.HasPrefix(f, p+"/")) && !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	sort.Strings(out)
	return out
}

// sourceNamed finds the one source file a name means, by path suffix; "" when
// none or several do.
func sourceNamed(named string, files []string) string {
	named = strings.TrimPrefix(named, "./")
	found := ""
	for _, f := range files {
		if f == named || strings.HasSuffix(f, "/"+named) {
			if found != "" {
				return ""
			}
			found = f
		}
	}
	return found
}

// derivedLines are the doc's lines inside a derived block, by number: the
// code's own facts, regenerated, never a count to check.
func derivedLines(content string) map[int]bool {
	out := map[int]bool{}
	blocks, _ := derivedBlocks(content)
	for _, loc := range blocks {
		from := strings.Count(content[:loc[0]], "\n") + 1
		to := strings.Count(content[:loc[1]], "\n") + 1
		for n := from; n <= to; n++ {
			out[n] = true
		}
	}
	return out
}

// countsOff lists the line counts a doc states wrong for its source files,
// counted in repo as it is now. A doc with no sources, a history doc and a
// derived block say nothing checked here.
func countsOff(repo string, files map[string]bool, d *docmark.Doc, content string) []countOff {
	if d == nil || isHistory(d.Path) {
		return nil
	}
	sources := sourceFiles(d, files)
	if len(sources) == 0 {
		return nil
	}
	lineCounts := map[string]int{}
	real := func(f string) (int, bool) {
		if n, ok := lineCounts[f]; ok {
			return n, n >= 0
		}
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(f)))
		if err != nil {
			lineCounts[f] = -1
			return 0, false
		}
		lineCounts[f] = lineCount(string(data))
		return lineCounts[f], true
	}
	var out []countOff
	var checkAgainst func(n int, named, file, approx, number string, got int)
	check := func(n int, named, file, approx, number string) {
		got, ok := real(file)
		if !ok {
			return
		}
		checkAgainst(n, named, file, approx, number, got)
	}
	checkAgainst = func(n int, named, file, approx, number string, got int) {
		stated, err := strconv.Atoi(whole(number))
		if err != nil {
			return
		}
		diff := stated - got
		if diff < 0 {
			diff = -diff
		}
		if approx != "" && diff*10 <= got || approx == "" && diff <= 1 {
			return
		}
		s := number
		if approx != "" {
			s = "~" + number
		}
		out = append(out, countOff{line: n, named: named, file: file, stated: s, approx: approx, real: got})
	}
	skip := derivedLines(content)
	lines := scan(content)
	linesCol := -1 // the column of line counts in the table being read
	// A table's row of totals is a count too, the sum of its rows', when
	// every other row counts one source file (DomoticsCore's OTA table, its
	// total withdrawn for want of a claim, ADR-0014 step 4).
	var tbl table
	endTable := func() {
		if t := tbl.total; t != nil && !tbl.unsound && tbl.rows >= 2 {
			checkAgainst(t.n, t.named, "", t.approx, t.number, tbl.sum)
		}
		tbl = table{}
	}
	for i, l := range lines {
		if skip[l.n] {
			continue
		}
		text := l.text
		// A table: its header names the column of counts, each row a file.
		if !l.code && strings.HasPrefix(strings.TrimSpace(text), "|") {
			cells := tableCells(text)
			if i+1 < len(lines) && isTableRule(lines[i+1].text) {
				endTable()
				linesCol = -1
				for c, h := range cells {
					if linesHeader.MatchString(strings.Trim(h, "*` ")) {
						linesCol = c
					}
				}
				continue
			}
			if linesCol >= 0 && linesCol < len(cells) && !isTableRule(text) {
				if m := countCell.FindStringSubmatch(strings.Trim(cells[linesCol], "*` ")); m != nil {
					file, named, total := "", "", ""
					for c, cell := range cells {
						if c == linesCol {
							continue
						}
						if t := strings.Trim(cell, "*` "); totalCell.MatchString(t) {
							total = t
						}
						for _, name := range fileNamed.FindAllString(cell, -1) {
							if f := sourceNamed(name, sources); f != "" && f != file {
								if file != "" {
									file = "-" // two files on the row: whose count is it
								} else {
									file, named = f, name
								}
							}
						}
					}
					got, ok := 0, false
					if file != "" && file != "-" {
						got, ok = real(file)
					}
					switch {
					case ok:
						check(l.n, named, file, strings.TrimSpace(m[1]), m[2])
						tbl.sum += got
						tbl.rows++
					case total != "" && file == "" && tbl.total == nil:
						tbl.total = &totalRow{n: l.n, named: total, approx: strings.TrimSpace(m[1]), number: m[2]}
					default:
						tbl.unsound = true
					}
					continue
				}
				tbl.unsound = true
			}
		} else {
			endTable()
			linesCol = -1
		}
		// Prose or a listing: a count belongs to the file named last before
		// it on the line, close by, in the same sentence, with no limit word
		// between them or right after.
		names := fileNamed.FindAllStringIndex(text, -1)
		for _, m := range append(countIn.FindAllStringSubmatchIndex(text, -1), countSaid.FindAllStringSubmatchIndex(text, -1)...) {
			at := -1
			for k, nm := range names {
				if nm[1] <= m[0] {
					at = k
				}
			}
			if at < 0 {
				continue
			}
			named := text[names[at][0]:names[at][1]]
			between := text[names[at][1]:m[0]]
			if len(between) > countReach || sentenceEnd.MatchString(between) || limitWord.MatchString(between) || limitAfter.MatchString(text[m[1]:]) {
				continue
			}
			file := sourceNamed(named, sources)
			if file == "" {
				continue
			}
			approx := ""
			if m[2] >= 0 {
				approx = text[m[2]:m[3]]
			}
			check(l.n, named, file, strings.TrimSpace(approx), text[m[4]:m[5]])
		}
		// "a 216-line `JsonStreamWriter.h`": the file right after the count.
		for _, m := range countBefore.FindAllStringSubmatchIndex(text, -1) {
			rest := text[m[1]:]
			nm := fileNamed.FindStringIndex(rest)
			if nm == nil || nm[0] != 0 || limitAfter.MatchString(rest[nm[1]:]) {
				continue
			}
			named := rest[:nm[1]]
			file := sourceNamed(named, sources)
			if file == "" {
				continue
			}
			approx := ""
			if m[2] >= 0 {
				approx = text[m[2]:m[3]]
			}
			check(l.n, named, file, strings.TrimSpace(approx), text[m[4]:m[5]])
		}
	}
	endTable()
	return out
}

// table is what countsOff reads of a table of line counts, for its total:
// the sum of its rows' files, as they are now, and whether a row with a
// count counts no one source file, so the sum is unknown.
type table struct {
	sum, rows int
	unsound   bool
	total     *totalRow
}

// totalRow is a table's row of totals, as written.
type totalRow struct {
	n                     int
	named, approx, number string
}

// tableCells splits a table row into its cells, the outer bars dropped.
func tableCells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	row = strings.TrimSuffix(row, "|")
	cells := strings.Split(row, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// isTableRule says whether a line is the rule under a table's header.
func isTableRule(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "|") && strings.Trim(s, "|-: ") == "" && strings.Contains(s, "-")
}

// CountsOff reports, for every doc declaring its sources, each line count it
// states wrong for one of them (ADR-0014, step 2). While one stands, the
// doc's `checked` cannot move.
func CountsOff(repo string, t Tree, docs []*docmark.Doc) []Problem {
	var out []Problem
	for _, d := range docs {
		for _, c := range countsOff(repo, t.Files, d, t.Docs[d.Path]) {
			out = append(out, Problem{Rule: "count-off", Where: d.Path,
				Key:     fmt.Sprintf("count-off %s %s %s", d.Path, c.file, c.stated),
				Message: c.message()})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Where < out[j].Where })
	return out
}
