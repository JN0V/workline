package forge

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeOf(t *testing.T, s FakeState) *Fake {
	t.Helper()
	data, _ := json.Marshal(s)
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Fake{Path: path}
}

// The fake lists its open issues bearing a label, by number, one page.
func TestFakeOpenLabeledOnePage(t *testing.T) {
	var issues []FakeItem
	for i := 150; i >= 1; i-- {
		issues = append(issues, FakeItem{ID: i, Title: fmt.Sprint("t", i), Labels: []string{"bug"}})
	}
	issues = append(issues,
		FakeItem{ID: 200, Title: "closed", Labels: []string{"bug"}, Closed: true},
		FakeItem{ID: 201, Title: "docs", Labels: []string{"docs"}})
	got, err := OpenLabeled(fakeOf(t, FakeState{Issues: issues}), "bug")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != LabeledPageSize || got[0].ID != 1 || got[len(got)-1].ID != LabeledPageSize {
		t.Errorf("OpenLabeled = %d issues from #%d to #%d, want #1 to #%d", len(got), got[0].ID, got[len(got)-1].ID, LabeledPageSize)
	}
	if _, err := OpenLabeled(&Local{}, "bug"); !errors.Is(err, ErrNoLabeled) {
		t.Errorf("the local forge's OpenLabeled = %v, want ErrNoLabeled", err)
	}
}

// With no label, every forge lists its open issues of any label or none,
// one page: the fake, the local forge through its backlog, GitHub asking
// no label (#2633).
func TestOpenLabeledAnyLabel(t *testing.T) {
	var issues []FakeItem
	for i := 150; i >= 1; i-- {
		issues = append(issues, FakeItem{ID: i, Title: fmt.Sprint("t", i), Labels: []string{"enhancement"}})
	}
	issues = append(issues,
		FakeItem{ID: 200, Title: "closed", Labels: []string{"bug"}, Closed: true},
		FakeItem{ID: 201, Title: "docs", Labels: []string{"docs"}})
	got, err := OpenLabeled(fakeOf(t, FakeState{Issues: issues}), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != LabeledPageSize || got[0].ID != 1 || got[len(got)-1].ID != LabeledPageSize {
		t.Errorf("OpenLabeled = %d issues from #%d to #%d, want #1 to #%d", len(got), got[0].ID, got[len(got)-1].ID, LabeledPageSize)
	}
	got, _ = OpenLabeled(fakeOf(t, FakeState{Issues: issues[148:]}), "")
	if len(got) != 3 || got[0].ID != 1 || got[1].ID != 2 || got[2].ID != 201 {
		t.Errorf("OpenLabeled = %+v, want #1, #2 and #201, the closed one left out", got)
	}

	// The local forge, through its backlog.
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "") // in CI, the local forge refuses writes
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	l := &Local{Repo: repo}
	for _, is := range []struct {
		title  string
		labels []string
	}{{"a bug", []string{"bug"}}, {"an enhancement", []string{"enhancement"}}, {"no label", nil}} {
		if _, err := l.Open(is.title, "body", is.labels); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Close(1, 0); err != nil {
		t.Fatal(err)
	}
	got, err = OpenLabeled(l, "")
	if err != nil || len(got) != 2 || got[0].Title != "an enhancement" || got[1].Title != "no label" || got[0].Body != "" {
		t.Errorf("the local forge's OpenLabeled = %+v, %v, want its two open issues, no body", got, err)
	}

	// GitHub: no label asked.
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho \"$*\" >> "+calls+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := (&github{repo: t.TempDir()}).OpenLabeled(""); err != nil {
		t.Fatal(err)
	}
	asked, _ := os.ReadFile(calls)
	if !strings.Contains(string(asked), "issues?state=open&per_page=100") || strings.Contains(string(asked), "labels=") {
		t.Errorf("GitHub asked %q, want the open issues, no label", asked)
	}
}

// The fake lists its runs of every workflow in the window back from now,
// newest first; GitLab's reader is a gap, said.
func TestRunsBackWindow(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	f := fakeOf(t, FakeState{Runs: []Run{
		{Name: "a", Workflow: "ci.yml", Status: "completed", Started: "2026-11-26T00:00:00Z"},
		{Name: "b", Workflow: "release.yml", Status: "in_progress", Started: "2026-12-02T11:00:00Z"},
		{Name: "old", Workflow: "ci.yml", Status: "completed", Started: "2026-11-25T11:59:59Z"},
	}})
	got, err := RunsBack(f, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "b" || got[1].Name != "a" {
		t.Errorf("RunsBack = %+v, want b then a", got)
	}
	if _, err := RunsBack(&gitlab{}, now); !errors.Is(err, ErrRunsGap) {
		t.Errorf("GitLab's RunsBack = %v, want ErrRunsGap", err)
	}
	if _, err := RunsBack(&Local{}, now); !errors.Is(err, ErrNoRuns) {
		t.Errorf("the local forge's RunsBack = %v, want ErrNoRuns", err)
	}
	if _, err := RunsBack(fakeOf(t, FakeState{RunsUnread: "503"}), now); !errors.Is(err, ErrUnreachable) {
		t.Errorf("RunsBack on runs unread = %v, want ErrUnreachable", err)
	}
}
