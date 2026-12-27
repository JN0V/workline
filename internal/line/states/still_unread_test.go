package states

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	wlclock "github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/forge"
)

// unread is a forge that fails to give a merge request's comments.
type unread struct {
	*forge.Fake
	err error
}

func (u unread) Notes(t forge.Target) ([]forge.Note, error) {
	if t.Kind == "merge-request" {
		return nil, u.err
	}
	return u.Fake.Notes(t)
}

// TestStillUnread: a claimed issue stands still, and its pull request's
// comments are not read. Not answered, the next pass reads them: nobody
// is called, the run says it. An answer no pass will change: a person is
// called, told what was not read.
func TestStillUnread(t *testing.T) {
	cfg := lineConfig(t, "routing: {events: {issue: [developer]}}\n")
	defer func(c func() time.Time) { wlclock.Now = c }(wlclock.Now)
	wlclock.Now = func() time.Time { return time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC) }
	is := forge.Issue{ID: 7, Author: "ann", Body: "## Need\n\nx\n", Labels: []string{"workline:developing"}}
	data, err := json.Marshal(forge.FakeState{
		Issues: []forge.FakeItem{{ID: 7, Author: "ann", Body: is.Body, Labels: is.Labels,
			Labeled: map[string]string{"workline:developing": "2026-10-01T08:00:00Z"}}},
		MergeRequests: []forge.FakeItem{{ID: 17, Branch: "workline/developer/7", Body: "Part of #7", Draft: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		err  error
		call bool
	}{
		{"not answered", fmt.Errorf("%w: 502", forge.ErrUnreachable), false},
		{"gone", errors.New("not found"), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, tl := &Result{}, newTally()
			tl.repo = t.TempDir()
			_, w, err := stateOf(res, cfg, unread{&forge.Fake{Path: path}, c.err}, is, new([]forge.Issue), newScopeIndex(tl.repo), tl)
			if err != nil {
				t.Fatal(err)
			}
			if called := w != nil && strings.Contains(w.Call, "not read, to mend first: "+forge.Said(c.err)); called != c.call {
				t.Errorf("called = %v, want %v: %+v", called, c.call, w)
			}
			said := false
			for _, f := range res.Findings {
				said = said || f.Rule == "state-unread"
			}
			if !said {
				t.Errorf("what was not read is not said: %+v", res.Findings)
			}
		})
	}
}
