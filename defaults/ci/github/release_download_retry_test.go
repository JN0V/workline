package github

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// releaseStep is the script of a template's step that downloads the
// engine's release: its text from the start of the step to the `get`
// call of the release, as the runner runs it.
type releaseStep struct {
	where  string // file, job and step
	script string
}

// releaseSteps reads every workflow template the project ships
// (defaults/ci/github/workline*.yml) and returns each step that gets the
// engine's release.
func releaseSteps(t *testing.T) []releaseStep {
	t.Helper()
	files, _ := filepath.Glob("workline*.yml")
	var out []releaseStep
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Jobs map[string]struct {
				Steps []struct {
					Name string `yaml:"name"`
					Run  string `yaml:"run"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &w); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for job, j := range w.Jobs {
			for _, s := range j.Steps {
				lines := strings.Split(s.Run, "\n")
				for i, l := range lines {
					if strings.HasPrefix(strings.TrimSpace(l), `get "https://github.com/JN0V/workline/releases/download/`) {
						out = append(out, releaseStep{
							where:  fmt.Sprintf("%s/%s/%s", file, job, s.Name),
							script: strings.Join(lines[:i+1], "\n"),
						})
						break
					}
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("no step getting the engine's release found in the templates")
	}
	return out
}

// releaseRun is what a step did against the local release server.
type releaseRun struct {
	out  string // its output, errors too
	err  error  // its exit
	hits int    // requests the archive got
	tmp  string // its RUNNER_TEMP
	took time.Duration
}

// runRelease runs a step's script in bash as a runner does, with a real
// curl that reaches a local server in place of github.com. The server
// answers `status` to the first `fails` requests of each file, then
// serves the release; with wrongSum, its checksums.txt is another
// archive's. The script ends by asking the engine it installed its version.
func runRelease(t *testing.T, script string, fails, status int, wrongSum bool) releaseRun {
	t.Helper()
	curl, err := exec.LookPath("curl")
	if err != nil {
		t.Skip("curl is not installed here")
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	tw := tar.NewWriter(zw)
	body := "#!/bin/sh\necho v9.9.9\n"
	if err := tw.WriteHeader(&tar.Header{Name: "workline", Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(gz.Bytes())
	if wrongSum {
		sum = sha256.Sum256([]byte("another archive"))
	}
	sums := fmt.Sprintf("%x  workline_linux_amd64.tar.gz\n", sum)

	const dir = "/JN0V/workline/releases/download/v9.9.9/"
	var mu sync.Mutex
	seen := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path]++
		n := seen[r.URL.Path]
		mu.Unlock()
		if n <= fails {
			http.Error(w, "unavailable", status)
			return
		}
		switch r.URL.Path {
		case dir + "workline_linux_amd64.tar.gz":
			_, _ = w.Write(gz.Bytes())
		case dir + "checksums.txt":
			_, _ = io.WriteString(w, sums)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	home, tmp, fake := t.TempDir(), t.TempDir(), t.TempDir()
	wrapper := `#!/bin/bash
args=()
for a in "$@"; do
  case "$a" in
  https://github.com/JN0V/workline/releases/download/*) a="$RELEASE_BASE/${a#https://github.com/JN0V/workline/releases/download/}";;
  esac
  args+=("$a")
done
exec "$REAL_CURL" "${args[@]}"
`
	if err := os.WriteFile(filepath.Join(fake, "curl"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "--noprofile", "--norc", "-eo", "pipefail", "-c",
		script+"\n\"$RUNNER_TEMP/bin/workline\" version\n")
	cmd.Dir = tmp
	cmd.Env = []string{
		"PATH=" + fake + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"RUNNER_TEMP=" + tmp,
		"WORKLINE_VERSION=v9.9.9",
		"GITHUB_PATH=" + filepath.Join(home, "github_path"),
		"REAL_CURL=" + curl,
		"RELEASE_BASE=" + srv.URL + "/JN0V/workline/releases/download",
	}
	start := time.Now()
	out, err := cmd.CombinedOutput()
	took := time.Since(start)
	mu.Lock()
	defer mu.Unlock()
	return releaseRun{out: string(out), err: err, hits: seen[dir+"workline_linux_amd64.tar.gz"], tmp: tmp, took: took}
}

// A brief error is retried
// Given the release download answers an error then succeeds,
// When the engine is set up (each template's step that gets the release),
// Then the run goes on with the pinned version and says it retried.
func TestReleaseDownloadRetriesABriefError(t *testing.T) {
	for _, s := range releaseSteps(t) {
		t.Run(s.where, func(t *testing.T) {
			t.Parallel()
			r := runRelease(t, s.script, 1, http.StatusBadGateway, false)
			if r.err != nil {
				t.Fatalf("one bad answer failed the step: %v\n%s", r.err, r.out)
			}
			if r.hits < 2 {
				t.Errorf("the archive was asked %d time(s), not again after the error", r.hits)
			}
			if !strings.Contains(r.out, "v9.9.9") {
				t.Errorf("the run does not go on with the pinned version v9.9.9:\n%s", r.out)
			}
			if !strings.Contains(strings.ToLower(r.out), "retr") {
				t.Errorf("the step does not say it retried:\n%s", r.out)
			}
		})
	}
}

// A lasting error fails clearly
// Given the download fails on every try,
// When the engine is set up,
// Then the run fails within about a minute, saying which URL and code.
func TestReleaseDownloadFailsClearlyWhenItLasts(t *testing.T) {
	for _, s := range releaseSteps(t) {
		t.Run(s.where, func(t *testing.T) {
			t.Parallel()
			r := runRelease(t, s.script, 1000, http.StatusServiceUnavailable, false)
			if r.err == nil {
				t.Fatalf("the step went on though every download failed:\n%s", r.out)
			}
			if r.took > 75*time.Second {
				t.Errorf("the step took %v to fail, more than about a minute", r.took)
			}
			if !strings.Contains(r.out, "v9.9.9/workline_linux_amd64.tar.gz") {
				t.Errorf("the failure does not name the URL that failed:\n%s", r.out)
			}
			if !strings.Contains(r.out, "503") {
				t.Errorf("the failure does not say the code, 503:\n%s", r.out)
			}
		})
	}
}

// The checksum still holds
// Given a retried download,
// When it lands,
// Then its checksum is checked as before: a retried archive that matches
// the release's checksums is installed; one that does not fails the step
// and installs nothing.
func TestReleaseDownloadChecksumStillChecked(t *testing.T) {
	for _, s := range releaseSteps(t) {
		t.Run(s.where, func(t *testing.T) {
			t.Parallel()
			ok := runRelease(t, s.script, 1, http.StatusBadGateway, false)
			if ok.err != nil {
				t.Fatalf("a retried download that matches its checksum did not land: %v\n%s", ok.err, ok.out)
			}
			if _, err := os.Stat(filepath.Join(ok.tmp, "bin", "workline")); err != nil {
				t.Errorf("the retried archive matching its checksum was not installed: %v", err)
			}
			bad := runRelease(t, s.script, 1, http.StatusBadGateway, true)
			if bad.err == nil {
				t.Fatalf("a retried archive that does not match the release's checksums was accepted:\n%s", bad.out)
			}
			if !strings.Contains(bad.out, "FAILED") {
				t.Errorf("the checksum mismatch is not said:\n%s", bad.out)
			}
			if _, err := os.Stat(filepath.Join(bad.tmp, "bin", "workline")); err == nil {
				t.Errorf("an archive that fails its checksum was installed")
			}
		})
	}
}
