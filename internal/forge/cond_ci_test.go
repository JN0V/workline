package forge

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Conditional reads in a CI line run:
// Given a line run on GitHub Actions (GITHUB_ACTIONS=true), no `workline
// tick` and no call to readConditionally,
// When the open issues are listed, and listed again, then once more by a
// later run (the answers read back from the clone),
// Then the first read sends no ETag, and the next two send the ETag
// kept as If-None-Match: a 304 costs no quota.
//
// The test runs itself again as a child process, its environment set
// from its start, as a CI job's is.
func TestGitHubListingsReadConditionallyInCI(t *testing.T) {
	if os.Getenv("WORKLINE_TEST_CI_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestGitHubListingsReadConditionallyInCI$")
		cmd.Env = append(os.Environ(), "WORKLINE_TEST_CI_CHILD=1", "GITHUB_ACTIONS=true", "CI=true", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("a CI run does not read its listings conditionally: %v\n%s", err, out)
		}
		return
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	calls := fakeGH(t, `case "$*" in
*'If-None-Match: W/"e1"'*) printf 'HTTP/2.0 304 Not Modified\r\nEtag: W/"e1"\r\n\r\n'; echo "unexpected end of JSON input" >&2; exit 1 ;;
*) printf 'HTTP/2.0 200 OK\r\nEtag: W/"e1"\r\n\r\n' ;;
esac
`)
	answers.m, answers.repo, answers.path = nil, "", ""
	g := &github{repo: repo}
	_, _ = g.Issues()
	_, _ = g.Issues()
	// Another run: the answers read back from the clone's git folder.
	answers.m, answers.repo, answers.path = nil, "", ""
	_, _ = g.Issues()
	var listings []string
	for _, c := range callsIn(t, calls) {
		if strings.Contains(c, "issues?state=open") {
			listings = append(listings, c)
		}
	}
	if len(listings) != 3 {
		t.Fatalf("issue listings %q: want 3", listings)
	}
	if strings.Contains(listings[0], "If-None-Match") {
		t.Errorf("the first read sends an ETag: %q", listings[0])
	}
	for i, c := range listings[1:] {
		if !strings.Contains(c, `If-None-Match: W/"e1"`) {
			t.Errorf("read %d sends no ETag kept (%q): a CI line run reads in full, at quota cost", i+2, c)
		}
	}
}
