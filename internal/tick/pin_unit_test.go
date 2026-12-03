package tick

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

func stateOf(t *testing.T, path string) forge.FakeState {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// The pin's commit moves only the WORKLINE_VERSION line, of each workflow
// pinned older than the release.
func TestPinChangesOnlyThePinLine(t *testing.T) {
	o, path := pinSetUp(t, "v0.101.0", "### Features\n\n* x\n")
	dir := filepath.Join(o.Repo, ".github", "workflows")
	if err := os.WriteFile(filepath.Join(dir, "other.yml"), []byte("on: push\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ahead.yml"), []byte("env:\n  WORKLINE_VERSION: \"v0.103.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Due(o)
	s := stateOf(t, path)
	push, ok := s.Pushed[PinBranch("v0.102.0")]
	if !ok {
		t.Fatalf("nothing pushed on %s: %+v", PinBranch("v0.102.0"), s.Pushed)
	}
	want := "env:\n  WORKLINE_VERSION: v0.102.0          # a release of workline\njobs:\n  line:\n    steps:\n      - run: workline route main\n"
	if len(push.Files) != 1 || push.Files[".github/workflows/workline.yml"] != want {
		t.Errorf("pushed %+v, want only workline.yml, its pin moved:\n%s", push.Files, want)
	}
	if push.Message != "ci: pin workline v0.102.0" {
		t.Errorf("commit message %q", push.Message)
	}
}

// Pinned to the release already, or past it: no pin opens.
func TestPinNotOpenedWhenPinnedAlready(t *testing.T) {
	for _, v := range []string{"v0.102.0", "v0.103.0"} {
		o, path := pinSetUp(t, v, "notes")
		Due(o)
		if got := pinsOf(t, path); len(got) != 0 {
			t.Errorf("pinned at %s: a pin opened: %+v", v, got)
		}
	}
}

// A pin a person closed is not opened again on the next beat.
func TestPinClosedIsNotOpenedAgain(t *testing.T) {
	o, path := pinSetUp(t, "v0.101.0", "notes")
	Due(o)
	if err := o.Forge.CloseMergeRequest(PinBranch("v0.102.0"), "not this one", "m"); err != nil {
		t.Fatal(err)
	}
	r := Due(o)
	s := stateOf(t, path)
	if n := len(s.MergeRequests); n != 1 {
		t.Errorf("after a person closed the pin: %d merge requests, want 1; said %v", n, r.Said)
	}
}

// The pin is neither draft nor labelled, a release not breaking saying the
// person's label merges it.
func TestPinBodyOfARelease(t *testing.T) {
	o, path := pinSetUp(t, "v0.101.0", "### Features\n\n* **tick:** y\n")
	r := Due(o)
	pins := pinsOf(t, path)
	if len(pins) != 1 {
		t.Fatalf("pins %+v", pins)
	}
	p := pins[0]
	if p.Draft || len(p.Labels) != 0 || p.Base != "main" || p.Title != "ci: pin workline v0.102.0" {
		t.Errorf("pin %+v", p)
	}
	if strings.Contains(strings.ToLower(p.Body), "breaking") || !strings.Contains(p.Body, "workline:accepted") {
		t.Errorf("body %q", p.Body)
	}
	if !slices.ContainsFunc(r.Said, func(s string) bool { return strings.HasPrefix(s, "pin: opened") }) {
		t.Errorf("said %v: want the pin said opened", r.Said)
	}
}

func TestBreaking(t *testing.T) {
	notes := "## [1.0.0](x) (2026-12-03)\n\n\n### ⚠ BREAKING CHANGES\n\n* **a:** one\n* **b:** two\n\n### Features\n\n* f\n"
	if got := Breaking(notes); !slices.Equal(got, []string{"* **a:** one", "* **b:** two"}) {
		t.Errorf("Breaking: %q", got)
	}
	if got := Breaking("### Features\n\n* f\n"); got != nil {
		t.Errorf("Breaking of a release not breaking: %q", got)
	}
}

// setRelease rewrites the fake forge's release.
func setRelease(t *testing.T, path string, rel forge.Release) {
	t.Helper()
	s := stateOf(t, path)
	s.Releases = []forge.Release{rel}
	data, _ := json.Marshal(s)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A release whose archives are not built yet waits (#2152); one published
// past the window opens no pin.
func TestPinWaitsForArchivesAndItsWindow(t *testing.T) {
	o, path := pinSetUp(t, "v0.101.0", "notes")
	setRelease(t, path, forge.Release{Tag: "v0.102.0", Published: now.Add(-10 * time.Minute).Format(time.RFC3339), Building: true})
	r := Due(o)
	if got := pinsOf(t, path); len(got) != 0 {
		t.Errorf("archives not built, yet a pin opened: %+v", got)
	}
	if !slices.ContainsFunc(r.Said, func(s string) bool { return strings.Contains(s, "no archives yet") }) {
		t.Errorf("said %v: want the pin said waiting", r.Said)
	}
	setRelease(t, path, forge.Release{Tag: "v0.102.0", Published: now.Add(-25 * time.Hour).Format(time.RFC3339)})
	Due(o)
	if got := pinsOf(t, path); len(got) != 0 {
		t.Errorf("a release past the window: a pin opened: %+v", got)
	}
}

// tokenSeen records the GH_TOKEN each of the pin's calls ran with.
type tokenSeen struct {
	*forge.Fake
	push, open, read string
}

func (f *tokenSeen) LatestRelease() (forge.Release, error) {
	f.read = os.Getenv("GH_TOKEN")
	return f.Fake.LatestRelease()
}

func (f *tokenSeen) PushFiles(branch, message string, files map[string]string) (string, error) {
	f.push = os.Getenv("GH_TOKEN")
	return f.Fake.PushFiles(branch, message, files)
}

func (f *tokenSeen) OpenMergeRequest(branch, base, title, body string, draft bool) (int, error) {
	f.open = os.Getenv("GH_TOKEN")
	return f.Fake.OpenMergeRequest(branch, base, title, body, draft)
}

// The pin pushes and opens its pull request with WORKLINE_PIN_TOKEN, the
// App's token the loop mints, which may write workflows; its reads and
// the beat after it keep the job's token.
func TestPinWritesWithThePinToken(t *testing.T) {
	o, path := pinSetUp(t, "v0.101.0", "notes")
	fake, ok := o.Forge.(*forge.Fake)
	if !ok {
		t.Fatalf("pinSetUp's forge is %T", o.Forge)
	}
	seen := &tokenSeen{Fake: fake}
	o.Forge = seen
	t.Setenv("GH_TOKEN", "job-token")
	t.Setenv(PinToken, "app-token")
	Due(o)
	if len(pinsOf(t, path)) != 1 {
		t.Fatalf("no pin opened: %+v", stateOf(t, path).MergeRequests)
	}
	if seen.push != "app-token" || seen.open != "app-token" {
		t.Errorf("pushed with %q, opened with %q: want the pin token", seen.push, seen.open)
	}
	if seen.read != "job-token" {
		t.Errorf("the release read with %q: want the job's token", seen.read)
	}
	if got := os.Getenv("GH_TOKEN"); got != "job-token" {
		t.Errorf("GH_TOKEN after the pin: %q, want the job's token back", got)
	}
}

// Without WORKLINE_PIN_TOKEN, the pin writes with the forge's own token.
func TestPinWritesWithTheForgeTokenWithoutOne(t *testing.T) {
	o, _ := pinSetUp(t, "v0.101.0", "notes")
	seen := &tokenSeen{Fake: o.Forge.(*forge.Fake)}
	o.Forge = seen
	t.Setenv("GH_TOKEN", "job-token")
	t.Setenv(PinToken, "")
	Due(o)
	if seen.push != "job-token" || seen.open != "job-token" {
		t.Errorf("pushed with %q, opened with %q: want the job's token", seen.push, seen.open)
	}
}

// A pin token gh cannot be given is an error, GH_TOKEN left as it was:
// the pin is then not written, rather than going out on the job's token.
func TestPinTokenNotSetIsAnError(t *testing.T) {
	t.Setenv("GH_TOKEN", "job-token")
	restore, err := writeAs("app\x00token")
	if err == nil {
		_ = restore()
		t.Fatal("writeAs took a token the environment refuses: want an error")
	}
	if got := os.Getenv("GH_TOKEN"); got != "job-token" {
		t.Errorf("GH_TOKEN after a refused token: %q, want the job's token", got)
	}
	restore, err = writeAs("app-token")
	if err != nil {
		t.Fatalf("writeAs: %v", err)
	}
	if got := os.Getenv("GH_TOKEN"); got != "app-token" {
		t.Errorf("GH_TOKEN while writing: %q, want the pin token", got)
	}
	if err := restore(); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := os.Getenv("GH_TOKEN"); got != "job-token" {
		t.Errorf("GH_TOKEN after: %q, want the job's token back", got)
	}
}
