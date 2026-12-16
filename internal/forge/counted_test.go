package forge

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var countedSince = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// The wake's counts read the merge requests opened, merged or closed at
// the window's start or after, whatever their state now (#2679): one
// opened and closed before it is left out.
func TestFakeChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"merge-requests":[
		{"id":1,"branch":"a","body":"Part of #5","created":"2026-01-02T08:00:00Z","labels":[],"comments":[{"body":"no","author":"ann","created":"2026-01-02T09:00:00Z"}]},
		{"id":2,"branch":"b","created":"2025-12-01","merged":true,"merged-at":"2026-01-02T12:00:00Z","labels":[],"comments":[]},
		{"id":3,"branch":"c","created":"2025-12-01","closed":true,"closed-at":"2026-01-03","labels":[],"comments":[]},
		{"id":4,"branch":"d","created":"2025-12-01","closed":true,"closed-at":"2025-12-02","labels":[],"comments":[]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := (&Fake{Path: path, Repo: t.TempDir()}).Changes(countedSince)
	if err != nil || len(got) != 3 || got[0].Body != "Part of #5" || got[0].Closed != "" || !got[0].Comments[0].Person() ||
		!got[1].Merged || got[1].Closed != "2026-01-02T12:00:00Z" || got[2].Closed != "2026-01-03T00:00:00Z" {
		t.Errorf("%+v, %v", got, err)
	}
}

// GitHub's pull requests are read the last updated first, in any state,
// until one updated before the window; a bot's comment is no person's.
func TestGitHubChanges(t *testing.T) {
	answer := `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[` +
		`{"number":7,"headRefName":"workline/developer/7","body":"Part of #3","createdAt":"2026-01-02T08:00:00Z","closedAt":null,"merged":false,"updatedAt":"2026-01-02T10:00:00Z",` +
		`"author":{"__typename":"Bot","login":"workline-x"},"comments":{"nodes":[{"createdAt":"2026-01-02T09:00:00Z","author":{"__typename":"User","login":"ann"}},` +
		`{"createdAt":"2026-01-02T09:30:00Z","author":{"__typename":"Bot","login":"workline-x"}}]},` +
		`"commits":{"nodes":[{"commit":{"oid":"abc","committedDate":"2026-01-02T10:00:00Z"}}]}},` +
		`{"number":6,"headRefName":"x","createdAt":"2025-11-02T08:00:00Z","closedAt":"2025-11-03T08:00:00Z","updatedAt":"2025-11-03T08:00:00Z","comments":{"nodes":[]},"commits":{"nodes":[]}}]}}}}`
	log := ghStub(t, "*graphql*) echo '"+answer+"' ;;\n")
	got, err := (&github{repo: t.TempDir()}).Changes(countedSince)
	calls, _ := os.ReadFile(log)
	if err != nil || len(got) != 1 || got[0].ID != 7 || !got[0].Bot || got[0].Body != "Part of #3" || got[0].Created != "2026-01-02T08:00:00Z" ||
		len(got[0].Comments) != 2 || !got[0].Comments[0].Person() || got[0].Comments[1].Person() || got[0].Pushes[0].At != "2026-01-02T10:00:00Z" {
		t.Errorf("%+v, %v; calls:\n%s", got, err, calls)
	}
}

// A change is part of an issue when its text opens on `Part of #n`.
func TestPartOf(t *testing.T) {
	for text, want := range map[string]bool{"Part of #3\n\n## Left": true, "part of: #3": true, "Closes #3": false, "x\nPart of #3": false, "Part of the work": false} {
		if got := PartOf(text); got != want {
			t.Errorf("PartOf(%q) = %v, want %v", text, got, want)
		}
	}
}

// A pull request with more comments or commits than the page asks has
// every one read, gh following the pages: none older lost to the counts.
func TestGitHubChangesReadsEveryCommentAndCommit(t *testing.T) {
	answer := `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":false},"nodes":[` +
		`{"number":7,"headRefName":"workline/developer/7","createdAt":"2026-01-02T08:00:00Z","closedAt":null,"merged":false,"updatedAt":"2026-01-02T10:00:00Z",` +
		`"author":{"__typename":"Bot","login":"workline-x"},"comments":{"pageInfo":{"hasPreviousPage":true},"nodes":[{"createdAt":"2026-01-02T09:30:00Z","author":{"__typename":"User","login":"bob"}}]},` +
		`"commits":{"pageInfo":{"hasPreviousPage":true},"nodes":[{"commit":{"oid":"c2","committedDate":"2026-01-02T10:00:00Z"}}]}}]}}}}`
	notes := `{"data":{"repository":{"pullRequest":{"comments":{"pageInfo":{"hasNextPage":true,"endCursor":"n"},"nodes":[{"createdAt":"2026-01-02T09:00:00Z","author":{"__typename":"User","login":"ann"}}]}}}}}` + "\n" +
		`{"data":{"repository":{"pullRequest":{"comments":{"pageInfo":{"hasNextPage":false},"nodes":[{"createdAt":"2026-01-02T09:30:00Z","author":{"__typename":"User","login":"bob"}}]}}}}}`
	commits := `{"data":{"repository":{"pullRequest":{"commits":{"pageInfo":{"hasNextPage":true,"endCursor":"m"},"nodes":[{"commit":{"oid":"c1","committedDate":"2026-01-02T09:00:00Z"}}]}}}}}` + "\n" +
		`{"data":{"repository":{"pullRequest":{"commits":{"pageInfo":{"hasNextPage":false},"nodes":[{"commit":{"oid":"c2","committedDate":"2026-01-02T10:00:00Z"}}]}}}}}`
	log := ghStub(t, "*--paginate*comments*) echo '"+notes+"' ;;\n*--paginate*commits*) echo '"+commits+"' ;;\n*graphql*) echo '"+answer+"' ;;\n")
	got, err := (&github{repo: t.TempDir()}).Changes(countedSince)
	calls, _ := os.ReadFile(log)
	if err != nil || len(got) != 1 || len(got[0].Comments) != 2 || got[0].Comments[0].Author != "ann" || len(got[0].Pushes) != 2 || got[0].Pushes[0].Head != "c1" {
		t.Errorf("%+v, %v: want #7's 2 comments and 2 commits, the oldest first; calls:\n%s", got, err, calls)
	}
}

// No guard stops the read: past forty pages of pull requests all
// updated since, Changes reads on to the forge's last page, no error.
func TestGitHubChangesPastFortyPages(t *testing.T) {
	bin := t.TempDir()
	count := filepath.Join(bin, "count")
	page := `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":%s,"endCursor":"c"},"nodes":[` +
		`{"number":%s,"headRefName":"x","createdAt":"2026-01-02T08:00:00Z","closedAt":null,"merged":false,"updatedAt":"2026-01-02T10:00:00Z","comments":{"nodes":[]},"commits":{"nodes":[]}}]}}}}`
	script := "#!/bin/sh\nn=$(cat " + count + " 2>/dev/null || echo 0)\nn=$((n+1))\necho $n > " + count + "\n" +
		"next=true\n[ $n -ge 45 ] && next=false\nprintf '" + page + "\\n' $next $n\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	got, err := (&github{repo: t.TempDir()}).Changes(countedSince)
	if err != nil || len(got) != 45 || got[0].ID != 1 || got[44].ID != 45 {
		t.Errorf("%d changes, %v: want the 45 of the 45 pages, no error", len(got), err)
	}
}
