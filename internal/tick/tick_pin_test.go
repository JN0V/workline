package tick

import (
    "encoding/json"
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"

    "github.com/JN0V/workline/internal/forge"
)

const pinConfig = "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"

// pinSetUp is a repository whose workflow holds a WORKLINE_VERSION
// line (none when pin is ""), on a fake forge that has published the
// release v0.102.0 twenty minutes before the beat, with these notes.
func pinSetUp(t *testing.T, pin, notes string) (Options, string) {
    t.Helper()
    o := setUp(t, pinConfig, 10, done, "")
    if pin != "" {
        dir := filepath.Join(o.Repo, ".github", "workflows")
        if err := os.MkdirAll(dir, 0o755); err != nil {
            t.Fatal(err)
        }
        body := "env:\n  WORKLINE_VERSION: " + pin + "          # a release of workline\njobs:\n  line:\n    steps:\n      - run: workline route main\n"
        if err := os.WriteFile(filepath.Join(dir, "workline.yml"), []byte(body), 0o644); err != nil {
            t.Fatal(err)
        }
    }
    path := strings.TrimPrefix(o.ForgeSpec, "fake:")
    data, err := os.ReadFile(path)
    if err != nil {
        t.Fatal(err)
    }
    state := map[string]json.RawMessage{}
    if err := json.Unmarshal(data, &state); err != nil {
        t.Fatal(err)
    }
    published := now.Add(-20 * time.Minute).UTC().Format(time.RFC3339)
    state["releases"], _ = json.Marshal([]map[string]string{{"tag": "v0.102.0", "published": published, "notes": notes}})
    data, _ = json.Marshal(state)
    if err := os.WriteFile(path, data, 0o644); err != nil {
        t.Fatal(err)
    }
    return o, path
}

// pinsOf are the open merge requests of the forge that name the
// version 0.102.0, in their title or their branch.
func pinsOf(t *testing.T, path string) []forge.FakeItem {
    t.Helper()
    data, err := os.ReadFile(path)
    if err != nil {
        t.Fatal(err)
    }
    var s forge.FakeState
    if err := json.Unmarshal(data, &s); err != nil {
        t.Fatal(err)
    }
    var pins []forge.FakeItem
    for _, m := range s.MergeRequests {
        if !m.Closed && (strings.Contains(m.Title, "0.102.0") || strings.Contains(m.Branch, "0.102.0")) {
            pins = append(pins, m)
        }
    }
    return pins
}

// Opened for the person
// Given a release v0.102.0 published twenty minutes ago and a workflow
// holding a WORKLINE_VERSION line at v0.101.0,
// When the repository's own loop beats,
// Then a pin pull request to v0.102.0 is open, the release notes in its
// body; a repository with no such line opens none.
func TestPinOpensForThePerson(t *testing.T) {
    notes := "### Features\n\n* **tick:** the beat opens the pin\n"
    o, path := pinSetUp(t, "v0.101.0", notes)
    Due(o)
    pins := pinsOf(t, path)
    if len(pins) != 1 {
        t.Fatalf("pin pull requests to v0.102.0: %+v, want one", pins)
    }
    if !strings.Contains(pins[0].Body, "the beat opens the pin") {
        t.Errorf("pin body %q: want the release notes in it", pins[0].Body)
    }

    bare, barePath := pinSetUp(t, "", notes)
    Due(bare)
    if got := pinsOf(t, barePath); len(got) != 0 {
        t.Errorf("no workflow holds WORKLINE_VERSION, yet a pin opened: %+v", got)
    }
}

// A breaking release says so
// Given a release whose notes hold the "BREAKING CHANGES" section,
// When its pin pull request opens,
// Then its body quotes that section's entries as what to do, and the
// pull request is neither merged, nor set to auto-merge, nor accepted.
func TestPinOfABreakingReleaseSaysSo(t *testing.T) {
    notes := "### Features\n\n* **tick:** a new beat\n\n### ⚠ BREAKING CHANGES\n\n* **config:** the key `old-gap` is gone: set `timed` instead\n"
    o, path := pinSetUp(t, "v0.101.0", notes)
    Due(o)
    pins := pinsOf(t, path)
    if len(pins) != 1 {
        t.Fatalf("pin pull requests to v0.102.0: %+v, want one", pins)
    }
    pin := pins[0]
    if !strings.Contains(pin.Body, "the key `old-gap` is gone: set `timed` instead") {
        t.Errorf("pin body %q: want the breaking entry quoted", pin.Body)
    }
    if !strings.Contains(strings.ToLower(pin.Body), "breaking") {
        t.Errorf("pin body %q: want it to say the release is breaking", pin.Body)
    }
    if pin.Merged || pin.AutoMerge {
        t.Errorf("a breaking pin merged or set to merge alone: %+v", pin)
    }
    for _, l := range pin.Labels {
        if strings.Contains(l, "accepted") {
            t.Errorf("a breaking pin carries %q before the person's yes", l)
        }
    }
}

// No duplicate
// Given a pin pull request to that version already open from an earlier
// beat,
// When the beat runs again,
// Then no second one opens.
func TestPinOpensOnce(t *testing.T) {
    o, path := pinSetUp(t, "v0.101.0", "### Features\n\n* **tick:** the beat opens the pin\n")
    Due(o)
    first := pinsOf(t, path)
    if len(first) != 1 {
        t.Fatalf("after the first beat: %+v, want one pin pull request", first)
    }
    Due(o)
    if got := pinsOf(t, path); len(got) != 1 {
        t.Errorf("after the second beat: %+v, want still one", got)
    }
}
