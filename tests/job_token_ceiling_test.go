package tests

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// oldFigure matches 1,000 or 1000 as a number of its own: not the tail of
// 21,000, nor the head of 1,000,000.
var oldFigure = regexp.MustCompile(`(?:^|[^0-9,.])1,?000(?:$|[^0-9,]|,[^0-9])`)

// tokenWords tell a stretch of text is about the job token's calls.
var tokenWords = regexp.MustCompile(`(?i:job token|github_token|token's|quota|rate.?limit|(?:calls|requests) an hour|API budget)|\bREST\b|\bcore\b`)

// documentedWord says the figure is given as what GitHub documents.
var documentedWord = regexp.MustCompile(`(?i)\bdocument(?:s|ed)\b`)

// observedFigure is the figure measured on this repository.
var observedFigure = regexp.MustCompile(`5,?000`)

// mdLink keeps a link's text and drops its address, so a URL never
// stands for a word of the sentence.
var mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// flat reads a page as one line of text, its links reduced to their text.
func flat(t *testing.T, path string) string {
	t.Helper()
	return oneLine(mdLink.ReplaceAllString(readText(t, path), "$1"))
}

// oldFigureHits walks docs/ and defaults/ci/ (the architecture decisions
// and the research notes are dated records: they keep what they said, an
// amendment says the rest) and returns, for each 1,000 or 1000 stated in
// words about the job token, 150 characters around it, unless GitHub
// "documents" it there; in docs/, beside the observed 5,000 too.
func oldFigureHits(t *testing.T) []string {
	t.Helper()
	var hits []string
	for _, root := range []string{"../docs", "../defaults/ci"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			slash := filepath.ToSlash(p)
			if d.IsDir() {
				if slash == "../docs/adr" || slash == "../docs/research" {
					return filepath.SkipDir
				}
				return nil
			}
			switch filepath.Ext(p) {
			case ".md", ".yml", ".yaml", ".sh":
			default:
				return nil
			}
			text := flat(t, p)
			for _, loc := range oldFigure.FindAllStringIndex(text, -1) {
				from, to := loc[0]-150, loc[1]+150
				if from < 0 {
					from = 0
				}
				if to > len(text) {
					to = len(text)
				}
				around := text[from:to]
				if !tokenWords.MatchString(around) {
					continue
				}
				exempt := documentedWord.MatchString(around)
				if strings.HasPrefix(slash, "../docs/") {
					exempt = exempt && observedFigure.MatchString(around)
				}
				if !exempt {
					hits = append(hits, slash+": ..."+around+"...")
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return hits
}

// Scenario: The ceiling stated
// Given a maintainer reading how many calls the line may spend,
// When they read the docs on the job token,
// Then they find GitHub's documented 1,000 core REST calls an hour, the
// 5,000 observed on this repository with its log line, GraphQL points
// apart, and that each project reads its own ceiling in the loop's beat line.
func TestJobTokenCeilingStated(t *testing.T) {
	text := flat(t, "../docs/github/calls.md")
	_, rest, ok := strings.Cut(text, "## The API budget")
	if !ok {
		t.Fatal("docs/github/calls.md has no section 'The API budget'")
	}
	section, _, _ := strings.Cut(rest, " ## ")

	if !strings.Contains(section, "1,000 core REST calls an hour") {
		t.Errorf("the section does not state the 1,000 core REST calls an hour:\n%s", section)
	}
	documented := regexp.MustCompile(`(?i)document(?:s|ed)[^.]{0,80}1,000|1,000[^.]{0,80}document(?:s|ed)`)
	if !documented.MatchString(section) {
		t.Errorf("the section does not give the 1,000 as GitHub's documented figure:\n%s", section)
	}
	observed := regexp.MustCompile(`(?i)5,000[^.]{0,80}observed|observed[^.]{0,80}5,000`)
	if !observed.MatchString(section) {
		t.Errorf("the section does not give the 5,000 as the figure observed here:\n%s", section)
	}
	if !strings.Contains(section, "the job token's quota") {
		t.Errorf("the section does not name the log line, 'the job token's quota':\n%s", section)
	}
	// The GraphQL points are said apart, near the 5,000.
	at := strings.Index(section, "5,000")
	if at >= 0 {
		from, to := at-500, at+500
		if from < 0 {
			from = 0
		}
		if to > len(section) {
			to = len(section)
		}
		apart := regexp.MustCompile(`(?i)graphql points[^.]*\b(?:apart|separate|separately|own)\b|\b(?:apart|separate|separately)\b[^.]*graphql points`)
		if !apart.MatchString(section[from:to]) {
			t.Errorf("the section does not say the GraphQL points are counted apart, near the 5,000:\n%s", section[from:to])
		}
	}
	// Each project reads its own ceiling in the loop's beat line.
	own := regexp.MustCompile(`(?i)each project[^.]*\bown\b[^.]*beat`)
	if !own.MatchString(section) {
		t.Errorf("the section does not say each project reads its own ceiling in the loop's beat line:\n%s", section)
	}
}

// Scenario: The old figure gone
// Given a grep for 1,000 and 1000 over docs/ and defaults/ci/,
// When it runs after the change,
// Then no line states 1,000 as the ceiling except as GitHub's documented
// figure beside the observed one.
func TestJobTokenOldFigureGone(t *testing.T) {
	for _, hit := range oldFigureHits(t) {
		t.Errorf("states 1,000 as the job token's ceiling, not as GitHub's documented figure beside the observed 5,000: %s", hit)
	}
	// The architecture decision keeps its sums as written, and says in a
	// dated amendment that the token's hour is 5,000.
	adr := readText(t, "../docs/adr/0069-one-wake-every-five-minutes-starts-what-is-due.md")
	kept := oneLine(adr)
	for _, sum := range []string{
		"about 240 of the job token's 1,000",
		"420 to 660 calls of the token's 1,000",
	} {
		if !strings.Contains(kept, sum) {
			t.Errorf("ADR-0069 no longer keeps its sum as written: %q", sum)
		}
	}
	heading := regexp.MustCompile(`^Amendment \((\d{4}-\d{2}-\d{2})\)`)
	amended := false
	for _, section := range strings.Split(adr, "\n## ")[1:] {
		m := heading.FindStringSubmatch(section)
		// The measure was taken on 2026-11-30: a later date.
		if m != nil && m[1] >= "2026-11-30" && strings.Contains(section, "5,000") && strings.Contains(section, "job token") {
			amended = true
		}
	}
	if !amended {
		t.Error("ADR-0069 has no dated amendment (from 2026-11-30) saying the job token's hour is 5,000")
	}
}

// heldQuota is the quota a doc quotes: N of its M core calls left (P%).
var heldQuota = regexp.MustCompile(`(\d[\d,]*) of its (\d[\d,]*) core calls left \((\d+)%\)`)

// shareOf1000 is a share, a part or a sum taken of 1,000.
var shareOf1000 = regexp.MustCompile(`(?i)\bof (?:[a-z' ]{0,30}?)1,?000\b`)

// Scenario: The sums follow
// Given a doc that weighs a share of the job token,
// When it is read,
// Then its share is of 5,000.
func TestJobTokenSumsFollow(t *testing.T) {
	pages := []string{
		"../docs/tick.md",
		"../docs/github/tick-cost.md",
		"../docs/github/calls.md",
		"../docs/ci-github.md",
		"../docs/troubleshooting-limits.md",
		"../docs/github/own-workflows.md",
	}
	quoted := 0
	for _, page := range pages {
		text := flat(t, page)
		// Every quota a page quotes is of 5,000, its percent the right one.
		for _, q := range heldQuota.FindAllStringSubmatch(text, -1) {
			left, _ := strconv.Atoi(strings.ReplaceAll(q[1], ",", ""))
			total, _ := strconv.Atoi(strings.ReplaceAll(q[2], ",", ""))
			share, _ := strconv.Atoi(q[3])
			quoted++
			if total != 5000 {
				t.Errorf("%s weighs %d of its %d core calls, want a ceiling of 5000", page, left, total)
				continue
			}
			if got := (left*100 + total/2) / total; got != share {
				t.Errorf("%s: %d of %d is %d%%, the doc says %d%%", page, left, total, got, share)
			}
		}
		// No other share, part or sum is taken of 1,000, but beside GitHub's
		// documented figure.
		for _, loc := range shareOf1000.FindAllStringIndex(text, -1) {
			from, to := loc[0]-150, loc[1]+150
			if from < 0 {
				from = 0
			}
			if to > len(text) {
				to = len(text)
			}
			if !documentedWord.MatchString(text[from:to]) {
				t.Errorf("%s weighs a share of 1,000, want of 5,000: ...%s...", page, text[from:to])
			}
		}
	}
	if quoted == 0 {
		t.Error("no doc quotes the held job's quota ('N of its M core calls left (P%)')")
	}
	if !strings.Contains(flat(t, "../docs/tick.md"), "5,000") {
		t.Error("docs/tick.md never states the job token's 5,000")
	}
}
