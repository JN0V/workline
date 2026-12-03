package forge

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// PinLine is a CI file's pin of the engine, as the templates write it:
// its version the first group (#1016, #2528).
var PinLine = regexp.MustCompile(`(?m)^\s*WORKLINE_VERSION:\s*["']?(v\d+\.\d+\.\d+)["']?`)

// Repin is data with each pin line set to version, nothing else of it
// changed: the line's quotes and comment kept.
func Repin(data []byte, version string) []byte {
	out := slices.Clone(data)
	ms := PinLine.FindAllSubmatchIndex(data, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		s, e := ms[i][2], ms[i][3]
		out = append(out[:s:s], append([]byte(version), out[e:]...)...)
	}
	return out
}

// EngineRepo is where workline's releases are published.
const EngineRepo = "JN0V/workline"

// Release is a published release of workline (EngineRepo): its tag, when
// it was published (RFC 3339) and its notes, as release-please wrote them.
// Building: its archives are not on it yet, release-please publishing it
// before GoReleaser builds them; a pin's checks would find no engine
// (#2152).
type Release struct {
	Tag       string `json:"tag"`
	Published string `json:"published"`
	Notes     string `json:"notes"`
	Building  bool   `json:"building,omitempty"`
}

// Pinner is a forge on which a repository's own loop opens the pull
// request pinning its workflows to workline's latest release (#2528):
// GitHub and the simulated forge. GitLab is none yet.
type Pinner interface {
	// LatestRelease reads workline's latest published release, a
	// pre-release left out.
	LatestRelease() (Release, error)
	// EverOpened says whether a merge request from branch was ever
	// opened, open, merged or closed: a pin a person closed is not opened
	// again.
	EverOpened(branch string) (bool, error)
	// PushFiles sets branch to one commit on the default branch's tip,
	// writing files (path from the repository's root: content), and says
	// the default branch.
	PushFiles(branch, message string, files map[string]string) (base string, err error)
}

var _ = []Pinner{&github{}, &Fake{}}

// FakeRelease is a release of workline the simulated forge publishes.
type FakeRelease = Release

func (f *Fake) LatestRelease() (Release, error) {
	s, err := f.load()
	if err != nil {
		return Release{}, err
	}
	if len(s.Releases) == 0 {
		return Release{}, nil
	}
	latest := s.Releases[0]
	for _, r := range s.Releases[1:] {
		if r.Published > latest.Published {
			latest = r
		}
	}
	return latest, nil
}

func (f *Fake) EverOpened(branch string) (bool, error) {
	s, err := f.load()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(s.MergeRequests, func(m FakeItem) bool { return m.Branch == branch }), nil
}

func (f *Fake) PushFiles(branch, message string, files map[string]string) (string, error) {
	return "main", f.write(func(s *FakeState) error {
		if s.Pushed == nil {
			s.Pushed = map[string]FakeCommit{}
		}
		s.Pushed[branch] = FakeCommit{Message: message, Files: files}
		return nil
	})
}

// FakeCommit is a commit PushFiles wrote on a branch.
type FakeCommit struct {
	Message string            `json:"message"`
	Files   map[string]string `json:"files"`
}

func (g *github) LatestRelease() (Release, error) {
	out, err := g.api("repos/"+EngineRepo+"/releases/latest", "--jq", "{tag: .tag_name, published: .published_at, notes: (.body // \"\"), building: ((.assets // []) | length == 0)}")
	if err != nil {
		return Release{}, err
	}
	var r Release
	if err := json.Unmarshal(out, &r); err != nil {
		return Release{}, fmt.Errorf("%w: workline's latest release: %v", ErrUnreachable, err)
	}
	return r, nil
}

func (g *github) EverOpened(branch string) (bool, error) {
	out, err := g.api("repos/{owner}/{repo}/pulls?state=all&per_page=1&head={owner}:"+url.QueryEscape(branch), "--jq", "length")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) != "0", nil
}

// PushFiles writes one commit through the Git data API: a tree on the
// default branch's tip's, the commit, the branch set to it (moved when it
// is there already). A file under .github/workflows needs a token that may
// write workflows: a GitHub App's with `workflows: write`, never the
// job's own.
func (g *github) PushFiles(branch, message string, files map[string]string) (string, error) {
	out, err := g.api("repos/{owner}/{repo}", "--jq", ".default_branch")
	if err != nil {
		return "", err
	}
	base := strings.TrimSpace(string(out))
	if out, err = g.api("repos/{owner}/{repo}/git/ref/heads/"+base, "--jq", ".object.sha"); err != nil {
		return base, err
	}
	tip := strings.TrimSpace(string(out))
	type entry struct {
		Path    string `json:"path"`
		Mode    string `json:"mode"`
		Type    string `json:"type"`
		Content string `json:"content"`
	}
	tree := struct {
		Base string  `json:"base_tree"`
		Tree []entry `json:"tree"`
	}{Base: tip}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		tree.Tree = append(tree.Tree, entry{p, "100644", "blob", files[p]})
	}
	body, _ := json.Marshal(tree)
	if out, err = runInput(g.repo, body, "gh", "api", "-X", "POST", "repos/{owner}/{repo}/git/trees", "--input", "-", "--jq", ".sha"); err != nil {
		return base, err
	}
	commit, _ := json.Marshal(map[string]any{"message": message, "tree": strings.TrimSpace(string(out)), "parents": []string{tip}})
	if out, err = runInput(g.repo, commit, "gh", "api", "-X", "POST", "repos/{owner}/{repo}/git/commits", "--input", "-", "--jq", ".sha"); err != nil {
		return base, err
	}
	sha := strings.TrimSpace(string(out))
	_, err = g.api("-X", "POST", "repos/{owner}/{repo}/git/refs", "-f", "ref=refs/heads/"+branch, "-f", "sha="+sha)
	if errors.Is(err, errRefused) { // the branch is there: moved
		_, err = g.api("-X", "PATCH", "repos/{owner}/{repo}/git/refs/heads/"+branch, "-f", "sha="+sha, "-F", "force=true")
	}
	return base, err
}
