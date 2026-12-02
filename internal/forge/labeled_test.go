package forge

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
