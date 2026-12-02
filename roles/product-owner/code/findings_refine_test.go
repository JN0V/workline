package productowner

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/forge"
)

// findingsForge is a repository and a fake forge with no issue, the machine's
// git settings kept out. edit changes the forge's state as a person or a
// day going by would; reads runs the product owner's pre step, not on an
// event, with that many issues read in a run, and says the numbers of the
// issues it read.
func findingsForge(t *testing.T) (repo, path string, edit func(func(*forge.FakeState)), reads func(perRun int) []string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo = t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=T", "-c", "user.email=t@x.invalid", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, c...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	path = filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"issues": [], "merge-requests": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	edit = func(change func(*forge.FakeState)) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var s forge.FakeState
		if err := json.Unmarshal(data, &s); err != nil {
			t.Fatal(err)
		}
		change(&s)
		if data, err = json.Marshal(s); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reads = func(perRun int) []string {
		t.Helper()
		runDir := t.TempDir()
		for _, d := range []string{"in", "out"} {
			if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		settings := fmt.Sprintf(`{"issues-per-run": %d}`, perRun)
		if err := os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(settings), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WORKLINE_FORGE", "fake:"+path)
		t.Setenv("WORKLINE_ROLE", "product-owner")
		t.Setenv("WORKLINE_EVENT", "")
		t.Setenv("WORKLINE_TARGET", "")
		t.Setenv("WORKLINE_AI", "")
		t.Setenv("WORKLINE_JUDGED", "")
		t.Setenv("WORKLINE_ROLES_DIR", "")
		code := Pre(runDir, repo)
		data, err := os.ReadFile(filepath.Join(runDir, "in", "issues-read"))
		if err != nil {
			t.Fatalf("pre exited %d and listed no issues read: %v", code, err)
		}
		return strings.Fields(string(data))
	}
	return repo, path, edit, reads
}

// addPerson opens, as a person of the project, an issue with a priority.
func addPerson(edit func(func(*forge.FakeState))) {
	edit(func(s *forge.FakeState) {
		id := 1
		for _, it := range s.Issues {
			id = max(id, it.ID+1)
		}
		s.Issues = append(s.Issues, forge.FakeItem{ID: id, Title: fmt.Sprintf("A person's issue %d", id),
			Body: "I want the calculator to multiply.", Author: "reporter", Insider: true,
			Labels: []string{"workline:priority/2"}, Comments: []forge.FakeComment{}})
	})
}

// Refined in turn.
// Given a role opened an issue on a finding,
// When the product owner runs on a backlog with room for it,
// Then it reads the issue, to draft its sections and label it
// workline:to-refine (the refine act the engine applies on the agent's
// answer).
func TestFindingRefinedInTurn(t *testing.T) {
	_, path, edit, reads := findingsForge(t)
	o, err := backlog.NewOpenings(&forge.Fake{Path: path}, 3)
	if err != nil {
		t.Fatal(err)
	}
	got, id, err := o.Open(backlog.Opening{Role: "reviewer", Key: backlog.CodeKey("a.go", "x := 1"), Title: "Found",
		Body: "Rows go missing.", Commit: "0000000", Triage: true})
	if err != nil || got != backlog.Opened {
		t.Fatalf("the role's finding: %s, %v", got, err)
	}
	addPerson(edit)
	addPerson(edit)
	if read := reads(8); !slices.Contains(read, strconv.Itoa(id)) {
		t.Errorf("the product owner read issues %v, not the role's finding #%d, though the run has room for all three", read, id)
	}
}

// Not last for ever.
// Given an issue a role opened 14 days ago and newer issues with a priority,
// When the product owner runs each night,
// Then the role's issue is read, to be refined, within a week of nights,
// not left behind.
func TestFindingNotLeftBehindForEver(t *testing.T) {
	repo, path, edit, reads := findingsForge(t)
	f := &forge.Fake{Path: path}
	o, err := backlog.NewOpenings(f, 3)
	if err != nil {
		t.Fatal(err)
	}
	got, id, err := o.Open(backlog.Opening{Role: "reviewer", Key: backlog.CodeKey("a.go", "x := 1"), Title: "Found",
		Body: "Rows go missing.", Commit: "0000000", Triage: true})
	if err != nil || got != backlog.Opened {
		t.Fatalf("the role's finding: %s, %v", got, err)
	}
	opened := time.Now().AddDate(0, 0, -14).UTC().Format(time.RFC3339)
	edit(func(s *forge.FakeState) {
		for i := range s.Issues {
			for j := range s.Issues[i].Comments {
				s.Issues[i].Comments[j].Created = opened
			}
		}
	})
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.TrimSpace(string(out))
	const nights = 7
	for night := 1; night <= nights; night++ {
		// Two newer issues with a priority each night, and room for two.
		addPerson(edit)
		addPerson(edit)
		read := reads(2)
		if slices.Contains(read, strconv.Itoa(id)) {
			return
		}
		// The agent's answer on each issue read: it is judged at this
		// commit, and not read again until something changes.
		for _, r := range read {
			n, err := strconv.Atoi(r)
			if err != nil {
				t.Fatal(err)
			}
			is, err := f.Issue(n)
			if err != nil {
				t.Fatal(err)
			}
			st := backlog.State{Confirmed: commit}
			st.Judged, st.Comments, st.Rules = commit, 0, backlog.Reading
			st.Keep(is.Body)
			if err := f.Sticky(forge.Target{Kind: "issue", ID: n}, backlog.FormatState(st), backlog.StateMarker("product-owner"), true); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Errorf("the role's finding #%d, opened 14 days ago, was not read in %d nights: newer issues with a priority were read first each time", id, nights)
}

// A person's no kept.
// Given a person closed a role's issue as not planned,
// When the product owner runs,
// Then it does not refine it: it reads another finding still open, and
// not that one.
func TestFindingClosedNotPlannedStaysClosed(t *testing.T) {
	_, path, edit, reads := findingsForge(t)
	o, err := backlog.NewOpenings(&forge.Fake{Path: path}, 3)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, line := range []string{"x := 1", "y := 2"} {
		got, id, err := o.Open(backlog.Opening{Role: "reviewer", Key: backlog.CodeKey("a.go", line), Title: "Found " + line,
			Body: "Rows go missing.", Commit: "0000000", Triage: true})
		if err != nil || got != backlog.Opened {
			t.Fatalf("the role's finding %q: %s, %v", line, got, err)
		}
		ids = append(ids, id)
	}
	edit(func(s *forge.FakeState) {
		for i := range s.Issues {
			if s.Issues[i].ID == ids[0] {
				s.Issues[i].Closed, s.Issues[i].Reason = true, "not_planned"
			}
		}
	})
	read := reads(8)
	if slices.Contains(read, strconv.Itoa(ids[0])) {
		t.Errorf("the product owner read #%d, which a person closed as not planned: %v", ids[0], read)
	}
	if !slices.Contains(read, strconv.Itoa(ids[1])) {
		t.Errorf("the product owner read %v, not the finding #%d still open", read, ids[1])
	}
}
