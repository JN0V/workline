// Package gitrange reads the range of commits a run is given: `base..head`,
// a single commit, or `head ^base…` when the commits stand on several
// commits already pushed — a branch that merged main (internal/machine/hooks);
// and main, what a range is measured against.
package gitrange

import (
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
)

// Args are the range as git log takes it: one argument a word.
func Args(rng string) []string { return strings.Fields(rng) }

// Head is the commit the range ends at: what follows its two or three
// dots, HEAD when nothing does, as git reads it.
func Head(rng string) string {
	if _, head, ok := strings.Cut(rng, ".."); ok {
		if head = strings.TrimPrefix(head, "."); head == "" {
			return "HEAD"
		}
		return head
	}
	for _, w := range strings.Fields(rng) {
		if !strings.HasPrefix(w, "^") {
			return w
		}
	}
	return rng
}

// Base is the commit the range starts after, the first one left out; ""
// for a range of the whole history.
func Base(rng string) string {
	if base, _, ok := strings.Cut(rng, ".."); ok {
		return base
	}
	for _, w := range strings.Fields(rng) {
		if strings.HasPrefix(w, "^") {
			return strings.TrimPrefix(w, "^")
		}
	}
	return ""
}

// Fetched and Local are where MainRef looks for main: origin's branches as
// last fetched, and the repository's own.
const (
	Fetched = "refs/remotes/origin/"
	Local   = "refs/heads/"
)

// MainRef is the ref of the project's main in repo: origin's default
// branch, else main, under the first of the prefixes that holds it (Fetched,
// Local); "" when none does.
func MainRef(repo string, prefixes ...string) string {
	var names []string
	if h, err := gitcmd.Trimmed(repo, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); err == nil {
		names = append(names, strings.TrimPrefix(h, "origin/"))
	}
	names = append(names, "main")
	for _, n := range names {
		for _, p := range prefixes {
			if _, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", p+n+"^{commit}"); err == nil {
				return p + n
			}
		}
	}
	return ""
}
