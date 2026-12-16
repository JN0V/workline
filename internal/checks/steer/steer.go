// Package steer tells the files that never merge by the policy alone
// (ADR-0042, amended by ADR-0068 §4) and that the developer may never
// touch (ADR-0054): the paths the project's CODEOWNERS lists, the files
// that define oversight and authority; with no CODEOWNERS, the files that
// steer agents, AGENTS.md, CLAUDE.md and their likes, and the pages one
// links to or imports.
package steer

import (
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
)

// agentNames are the files agents read before anything, by name, wherever
// they are; a page one links to or imports (`@path`) is one agents are
// told to read.
var agentNames = []string{"agents.md", "claude.md", "gemini.md", "copilot-instructions.md"}

// Agent says whether a path is an agent file, by its name: AGENTS.md,
// CLAUDE.md and their likes, wherever it is.
func Agent(p string) bool {
	return slices.Contains(agentNames, strings.ToLower(path.Base(p)))
}

var (
	mdLink    = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	refLink   = regexp.MustCompile(`(?m)^\s*\[[^\]]+\]:\s*<?(\S+?)>?(?:\s|$)`)
	importDoc = regexp.MustCompile(`(?m)(?:^|\s)@([\w./-]+)`)
)

// IsCodeowners says whether a path is a CODEOWNERS file where the forges
// read one: always held, with a list or none, so no change adds,
// moves or deletes the list unseen.
func IsCodeowners(p string) bool {
	return slices.Contains(CodeownersPlaces, path.Clean(p))
}

// What a held path is, said after it: "it changes X, which …".
const (
	ListedWhy = "which CODEOWNERS lists"
	AgentsWhy = "which agents are told to read"
)

// Files is, at tip, what says whether a path never merges by the policy
// alone, and why ("" for any other path). The project's CODEOWNERS, the
// first found where the forge reads it (PlacesOf), is the list: a path it gives an owner,
// and a CODEOWNERS file itself, never anything else (ADR-0068 §4). With
// none, a CODEOWNERS file added, and the files that steer agents: an
// agent file itself, a page one links to or imports — a folder linked,
// all of it —, followed through the files they import.
func Files(repo, tip string) (func(path string) string, error) {
	held, _, err := FilesOf(repo, tip)
	return held, err
}

// FilesOf is Files with the CODEOWNERS it read, nil when there is none:
// one read for a caller that needs both.
func FilesOf(repo, tip string) (func(path string) string, *Codeowners, error) {
	if co := codeownersAt(repo, tip); co != nil {
		return func(f string) string {
			if co.Holds(f) || IsCodeowners(f) {
				return ListedWhy
			}
			return ""
		}, co, nil
	}
	files, err := gitcmd.Paths(repo, "ls-tree", "-r", "--name-only", tip)
	if err != nil {
		return nil, nil, err
	}
	var queue []string
	for _, p := range files {
		if Agent(p) {
			queue = append(queue, p)
		}
	}
	read := map[string]bool{}
	linked := map[string]bool{}
	for len(queue) > 0 { // each file read once: every import followed, however many
		p := queue[0]
		queue = queue[1:]
		if read[p] {
			continue
		}
		read[p] = true
		linked[p] = true
		text, ok := blob(repo, tip, p)
		if !ok {
			continue
		}
		dir := path.Dir(p)
		add := func(target string, imported bool) {
			if strings.Contains(target, "://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
				return
			}
			target, _, _ = strings.Cut(target, "#")
			target = strings.TrimPrefix(target, "/")
			if target == "" {
				return
			}
			at := path.Clean(path.Join(dir, target))
			if strings.HasPrefix(at, "../") || at == ".." {
				return
			}
			linked[at] = true
			if imported {
				queue = append(queue, at)
			}
		}
		for _, m := range mdLink.FindAllStringSubmatch(text, -1) {
			add(m[1], false)
		}
		for _, m := range refLink.FindAllStringSubmatch(text, -1) {
			add(m[1], false)
		}
		for _, m := range importDoc.FindAllStringSubmatch(text, -1) {
			add(m[1], true)
		}
	}
	return func(p string) string {
		if IsCodeowners(p) {
			return ListedWhy
		}
		if Agent(p) {
			return AgentsWhy
		}
		for l := range linked {
			if p == l || l == "." || strings.HasPrefix(p, l+"/") {
				return AgentsWhy
			}
		}
		return ""
	}, nil, nil
}

// codeownersAt is the project's CODEOWNERS at tip, the first found
// where the forge reads it (PlacesOf); nil when there is none.
func codeownersAt(repo, tip string) *Codeowners {
	for _, p := range PlacesOf(repo) {
		if text, ok := blob(repo, tip, p); ok {
			return ParseCodeowners(p, []byte(text))
		}
	}
	return nil
}

func blob(repo, commit, p string) (string, bool) {
	out, err := exec.Command("git", "-C", repo, "cat-file", "blob", commit+":"+p).Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}
