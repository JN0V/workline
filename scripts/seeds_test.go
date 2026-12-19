package scripts

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// shardJSON is a shard's `go test -json` as Go 1.27 writes it: a skip's
// line with no OutputType, a failure's first line "error", its next lines
// "error-continue".
const shardJSON = `{"Action":"output","Package":"p","Test":"TestPair","Output":"    pair_test.go:123: red: #2890\n"}
{"Action":"skip","Package":"p","Test":"TestPair","Elapsed":0}
{"Action":"output","Package":"p","Test":"TestSeeds","Output":"    check_test.go:1019: trial-3-fresh, seed 41: i2-same-input at tick 2: \"x\" twice\n","OutputType":"error"}
{"Action":"output","Package":"p","Test":"TestSeeds","Output":"        replay: SIM_SEED=41, or shrunk: SIM_TRACE=trial-3-fresh SIM_PERSON=p SIM_SCRIPT=\"a,b\"\n","OutputType":"error-continue"}
{"Action":"output","Package":"p","Test":"TestSeeds","Output":"    check_test.go:1019: trial-1, seed 42: i1 at tick 5\n","OutputType":"error"}
{"Action":"output","Package":"p","Test":"TestSeeds","Output":"        replay: SIM_SEED=42, or shrunk: SIM_TRACE=trial-1 SIM_PERSON=p SIM_SCRIPT=\"c\"\n","OutputType":"error-continue"}
{"Action":"fail","Package":"p","Test":"TestSeeds","Elapsed":1}
`

func TestSeedsSummaryListsEachFailedSeedAndRed(t *testing.T) {
	work := t.TempDir()
	write(t, filepath.Join(work, "README"), "r")
	git(t, work, "init", "-q", "-b", "main")
	git(t, work, "add", "README")
	git(t, work, "commit", "-q", "-m", "c")
	bin := t.TempDir()
	write(t, filepath.Join(bin, "shard.json"), shardJSON)
	write(t, filepath.Join(bin, "go"), "#!/usr/bin/env bash\ncat \""+filepath.Join(bin, "shard.json")+"\"\nexit 1\n")
	script, err := filepath.Abs("seeds.sh")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command("bash", script, "--seeds", "2", "--base", "41", "--shards", "1", "--out", out)
	cmd.Dir = work
	cmd.Env = append(gitEnv(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	said, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("want exit 1, got %v:\n%s", err, said)
	}
	summary, err := os.ReadFile(filepath.Join(out, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- Reds: 1; failed tests: 1; seeds failed: 2; shards broken: 1.",
		"- TestPair — red: #2890\n",
		"- trial-3-fresh, seed 41: i2-same-input at tick 2: \"x\" twice\n",
		"- trial-1, seed 42: i1 at tick 5\n",
		"- `replay: SIM_SEED=41, or shrunk: SIM_TRACE=trial-3-fresh SIM_PERSON=p SIM_SCRIPT=\"a,b\"`\n",
		"- `replay: SIM_SEED=42, or shrunk: SIM_TRACE=trial-1 SIM_PERSON=p SIM_SCRIPT=\"c\"`\n",
	} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("summary misses %q:\n%s", want, summary)
		}
	}
}
