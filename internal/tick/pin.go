package tick

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// PinBranch is the branch of the pin pull request to version: one a
// version, never a role's (`workline/…`), so it never merges as routine
// work.
func PinBranch(version string) string { return "workline-pin/" + version }

// PinToken names the variable holding the token the pin writes with, a
// GitHub App's that may write workflows, which the job token may not: the
// loop mints it (workline-loop.yml). Unset, the pin writes with the
// forge's own token; its reads always do.
const PinToken = "WORKLINE_PIN_TOKEN"

// writeAs has gh call the forge with token till the function it returns
// is called, which puts GH_TOKEN back: the pin's push and its pull request
// only, the beat's reads and dispatches staying on the job token's quota.
// An empty token changes nothing. A token that cannot be set is an error,
// the pin then not written: never on the job token in its place.
func writeAs(token string) (func() error, error) {
	if token == "" {
		return func() error { return nil }, nil
	}
	was, set := os.LookupEnv("GH_TOKEN")
	if err := os.Setenv("GH_TOKEN", token); err != nil {
		return nil, err
	}
	return func() error {
		if set {
			return os.Setenv("GH_TOKEN", was)
		}
		return os.Unsetenv("GH_TOKEN")
	}, nil
}

// pinWindow is how long after a release is published the beat opens its
// pin: past it, no beat tries again, a token refused costs no more calls.
const pinWindow = 24 * time.Hour

// pin opens the pull request pinning this repository's workflows to
// workline's latest release (#2528), once a version: each workflow of its
// own holding a WORKLINE_VERSION line older than it, that line moved and
// nothing else. A repository whose workflows hold no such line, a forge
// that opens none (forge.Pinner), or a pin already opened for that
// version, open, merged or closed by a person: nothing. Its merge stays
// the person's: nothing labels it, nor sets it to merge alone.
func pin(o Options, r *Result) {
	files := pinned(o.Repo)
	if len(files) == 0 || o.Forge == nil {
		return
	}
	p, ok := o.Forge.(forge.Pinner)
	if !ok {
		r.Said = append(r.Said, "pin: this forge opens no pin pull request; move WORKLINE_VERSION by hand")
		return
	}
	rel, err := p.LatestRelease()
	if err != nil {
		r.Unread = append(r.Unread, "pin: workline's latest release: "+forge.Said(err))
		return
	}
	latest := version(rel.Tag)
	if latest == nil {
		return // none published, or not a vMAJOR.MINOR.PATCH
	}
	if rel.Building {
		r.Said = append(r.Said, "pin: workline "+rel.Tag+" has no archives yet: its pin waits for them (#2152)")
		return
	}
	published, err := time.Parse(time.RFC3339, rel.Published)
	if err != nil {
		r.Unread = append(r.Unread, fmt.Sprintf("pin: workline %s's publication %q: not a time", rel.Tag, rel.Published))
		return
	}
	if o.Now.Sub(published) > pinWindow {
		return // past its window: moved by hand, or by a person's later pin
	}
	change := map[string]string{}
	for _, f := range files {
		if slices.Compare(f.pin, latest) < 0 {
			change[f.rel] = string(forge.Repin(f.data, rel.Tag))
		}
	}
	if len(change) == 0 {
		return // pinned to it, or past it
	}
	branch := PinBranch(rel.Tag)
	opened, err := p.EverOpened(branch)
	if err != nil {
		r.Unread = append(r.Unread, "pin: whether "+branch+" was opened: "+forge.Said(err))
		return
	}
	if opened {
		return
	}
	title := "ci: pin workline " + rel.Tag
	restore, err := writeAs(os.Getenv(PinToken))
	if err != nil {
		r.Unread = append(r.Unread, "pin: "+branch+" not pushed: "+PinToken+" not set for gh: "+err.Error())
		return
	}
	defer func() {
		if err := restore(); err != nil {
			r.Unread = append(r.Unread, "pin: GH_TOKEN not put back after "+branch+": "+err.Error())
		}
	}()
	base, err := p.PushFiles(branch, title, change)
	if err != nil {
		r.Unread = append(r.Unread, fmt.Sprintf("pin: %s not pushed: %s (on GitHub a token that may write workflows, a GitHub App's in "+PinToken+", pushes it)", branch, forge.Said(err)))
		return
	}
	paths := make([]string, 0, len(change))
	for p := range change {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	id, err := o.Forge.OpenMergeRequest(branch, base, title, pinBody(rel, paths), false)
	if err != nil {
		r.Unread = append(r.Unread, "pin: "+branch+" not opened: "+forge.Said(err))
		return
	}
	r.Said = append(r.Said, fmt.Sprintf("pin: opened !%d, workline %s, on %s", id, rel.Tag, strings.Join(paths, ", ")))
}

// pinnedFile is a CI file of the repository holding a WORKLINE_VERSION
// line: its path from the root, its content, its pin.
type pinnedFile struct {
	rel  string
	data []byte
	pin  []int
}

// pinned are the repository's own workflows holding a WORKLINE_VERSION
// line, as doctor reads them: GitHub's, and GitLab's pipeline.
func pinned(repo string) []pinnedFile {
	github, _ := filepath.Glob(filepath.Join(repo, ".github", "workflows", "*.y*ml"))
	slices.Sort(github)
	var out []pinnedFile
	for _, f := range append(github, filepath.Join(repo, ".gitlab-ci.yml")) {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		m := forge.PinLine.FindSubmatch(data)
		if m == nil {
			continue
		}
		v := version(string(m[1]))
		if v == nil {
			continue
		}
		rel, _ := filepath.Rel(repo, f)
		out = append(out, pinnedFile{filepath.ToSlash(rel), data, v})
	}
	return out
}

// version reads vMAJOR.MINOR.PATCH, nil for anything else.
func version(v string) []int {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if !strings.HasPrefix(v, "v") || len(parts) != 3 {
		return nil
	}
	out := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || p != strconv.Itoa(n) {
			return nil
		}
		out[i] = n
	}
	return out
}

// heading is a Markdown heading line of release notes.
var heading = regexp.MustCompile(`^#{1,6}\s`)

// Breaking are the entries of the notes' "BREAKING CHANGES" section, as
// release-please writes it (`### ⚠ BREAKING CHANGES`), each a line; none
// when the notes hold no such section.
func Breaking(notes string) []string {
	var out []string
	in := false
	for _, l := range strings.Split(strings.ReplaceAll(notes, "\r\n", "\n"), "\n") {
		if heading.MatchString(l) {
			in = strings.Contains(strings.ToUpper(l), "BREAKING CHANGES")
			continue
		}
		if in && strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

// pinBody is the pin pull request's description: what it changes, what
// to do when the release is breaking, its entries quoted, and the
// release's notes.
func pinBody(rel forge.Release, paths []string) string {
	var b strings.Builder
	url := "https://github.com/" + forge.EngineRepo + "/releases/tag/" + rel.Tag
	fmt.Fprintf(&b, "Pins workline to [%s](%s), published %s: the `WORKLINE_VERSION` line of %s, nothing else.\n\n",
		rel.Tag, url, rel.Published, "`"+strings.Join(paths, "`, `")+"`")
	if entries := Breaking(rel.Notes); len(entries) > 0 {
		b.WriteString("## ⚠ A breaking release: what to do\n\n")
		b.WriteString("Its notes' BREAKING CHANGES, each to do before you merge; it merges only on your `workline:accepted`:\n\n")
		for _, e := range entries {
			b.WriteString("> " + e + "\n")
		}
		b.WriteString("\n")
	} else {
		b.WriteString("Merged when you put `workline:accepted`, once its checks are green.\n\n")
	}
	notes := strings.TrimSpace(rel.Notes)
	if notes == "" {
		notes = "(none)"
	}
	b.WriteString("## The release notes\n\n" + notes + "\n")
	return b.String()
}
