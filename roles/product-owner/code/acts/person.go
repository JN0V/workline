package acts

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/checks/steer"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// A person's part (#2186): what the line cannot write — a CI workflow, a
// file CODEOWNERS guards (steer.Persons) — goes to a person as an issue
// of its own, titled `For a person: …`, so a pull request never closes an
// issue with their part still to do. Which part of a Scope changes such a
// file, and which names it as context only, is the role's to read; that
// the files are a person's, the engine's.

// PersonsPrefix opens the title of an issue for a person.
const PersonsPrefix = "For a person: "

// ForAPerson says whether a title is a person's part's.
func ForAPerson(title string) bool {
	return strings.HasPrefix(strings.TrimSpace(title), PersonsPrefix)
}

// checkPersons checks a split or a rename making a `For a person: …`
// issue: each file its part names is a person's, and a part stays with
// the line; a retitle, its whole Scope a person's. Any other split or
// rename is not this check's.
func (p *Plan) checkPersons(repo string, c *record.Proposal) (rule, why string) {
	if c.Do == "rename" && !ForAPerson(c.Title) || c.Do == "split" && !personsSplit(*c) || c.Do != "rename" && c.Do != "split" {
		return "", ""
	}
	theirs, err := steer.Persons(repo, "HEAD")
	if err != nil {
		return "person-unread", fmt.Sprintf("which files only a person changes could not be read (%v): no `%s…` issue made", err, PersonsPrefix)
	}
	if c.Do == "rename" {
		is := p.issues[c.Issue]
		paths := scopePaths(repo, is.Body)
		if len(paths) == 0 {
			return "person-rename", fmt.Sprintf("#%d's Scope names no file: a `%s…` title is for an issue whose whole Scope is files only a person changes", c.Issue, PersonsPrefix)
		}
		for _, f := range paths {
			if !theirs(f) {
				return "person-rename", fmt.Sprintf("#%d's Scope names `%s`, a file the line may change: split its person's part off into a `%s…` issue, or keep its title", c.Issue, f, PersonsPrefix)
			}
		}
		return "", ""
	}
	mine := 0
	for _, ch := range c.Into {
		if !ForAPerson(ch.Title) {
			mine++
			continue
		}
		for _, s := range ch.Sources {
			if f, _, _ := strings.Cut(s, "#"); !theirs(f) {
				return "person-part", fmt.Sprintf("%q names `%s`, a file the line may change: a `%s…` part holds only files only a person changes", ch.Title, f, PersonsPrefix)
			}
		}
	}
	if mine == 0 {
		return "person-split", fmt.Sprintf("every part of #%d is a person's: no parent issue; retitle it `%s…` itself", c.Issue, PersonsPrefix)
	}
	return "", ""
}

// personsSplit says whether c splits a `For a person: …` part off, not
// for its size.
func personsSplit(c record.Proposal) bool {
	return c.Do == "split" && !c.TooBig && slices.ContainsFunc(c.Into, func(ch record.Child) bool { return ForAPerson(ch.Title) })
}

// scopePaths are the paths an issue's Scope names: a word in backticks
// with a slash or a dot, a file to add included; in plain words, a path
// the commit holds (PathsIn).
func scopePaths(repo, body string) []string {
	text := worktext.ByMeaning(body)[worktext.Scope].Text
	var out []string
	add := func(p string) {
		p = path.Clean(record.RepoPath(p))
		if p != "." && p != ".." && !strings.HasPrefix(p, "../") && !path.IsAbs(p) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for _, w := range worktext.ScopeWords(text) {
		if strings.ContainsAny(w, "/.") && !strings.ContainsAny(w, " \t") {
			add(w)
		}
	}
	for _, p := range PathsIn(repo, worktext.Plain(text)) {
		add(p)
	}
	return out
}
