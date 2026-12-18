package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// tickFakeGH stands for GitHub behind `gh api`: the raw JSON of 61 open
// issues, their comments and events, one file each; --jq applied with
// jq as gh does; every REST answer carries an ETag made of its content
// and answers 304 Not Modified when it is sent back, as GitHub does.
// Each call is logged with the status it was answered, and each call
// that costs quota (anything but a 304 or the rate limit's own read) is
// counted; past FAKE_LIMIT it is marked exceeded, where GitHub would
// answer "API rate limit exceeded".
const tickFakeGH = `#!/bin/bash
D="$FAKE_DIR"
args=("$@")
ep=""; jqf=""; inm=""; head=0
for ((i=0; i<${#args[@]}; i++)); do
  a="${args[i]}"
  case "$a" in
    --jq) jqf="${args[i+1]}";;
    -H) case "${args[i+1]}" in "If-None-Match: "*) inm="${args[i+1]#If-None-Match: }";; esac;;
    --include|-i) head=1;;
    repos/*|graphql|rate_limit|user|orgs/*|projects/*) [ -z "$ep" ] && ep="$a";;
  esac
done
body='{}'
case "$ep" in
  graphql) ;;
  rate_limit) body='{"resources":{"core":{"remaining":5000,"limit":5000,"reset":4102444800},"graphql":{"remaining":5000,"limit":5000,"reset":4102444800}}}';;
  repos/*/issues\?state=open*)
    body=$(cat "$D/issues.json")
    since=$(printf '%s' "$ep" | sed -n 's/.*[?&]since=\([^&]*\).*/\1/p' | sed 's/%3A/:/g')
    if [ -n "$since" ]; then body=$(printf '%s' "$body" | jq -c --arg s "$since" '[.[] | select(.updated_at >= $s)]'); fi;;
  repos/*/issues/*/comments*) n="${ep#*/issues/}"; n="${n%%/*}"; body=$(cat "$D/comments-$n.json" 2>/dev/null || echo '[]');;
  repos/*/issues/*/events*) body='[]';;
  repos/*/issues/[0-9]*) n="${ep#*/issues/}"; n="${n%%[?/]*}"; body=$(cat "$D/issue-$n.json" 2>/dev/null || echo '{}');;
  repos/*/actions/*) body='{"workflow_runs":[]}';;
esac
tag=$(printf '%s%s' "$ep" "$body" | cksum | cut -d' ' -f1)
hdr=0
if [ "$ep" != graphql ] && { [ "$head" = 1 ] || [ -n "$inm" ]; }; then
  if [ "$inm" = "W/\"$tag\"" ]; then
    echo "304 $ep" >> "$D/log"
    printf 'HTTP/2.0 304 Not Modified\r\nEtag: W/"%s"\r\n\r\n' "$tag"
    exit 1
  fi
  hdr=1
fi
echo "200 $ep" >> "$D/log"
if [ "$ep" != rate_limit ]; then
  n=$(( $(cat "$D/quota" 2>/dev/null || echo 0) + 1 ))
  echo "$n" > "$D/quota"
  if [ "$n" -gt "${FAKE_LIMIT:-1000000}" ]; then echo exceeded >> "$D/exceeded"; fi
fi
if [ "$hdr" = 1 ]; then printf 'HTTP/2.0 200 OK\r\nEtag: W/"%s"\r\n\r\n' "$tag"; fi
if [ -n "$jqf" ]; then printf '%s' "$body" | jq -rc "$jqf" 2>/dev/null; else printf '%s\n' "$body"; fi
`

// tickBeatResult is one `workline tick --issues --json` beat: the jobs it
// listed, what it said on stderr, the calls it sent to the forge (without
// the rate limit's own read), those answered 304 Not Modified, those that
// cost quota, and whether the forge's limit was passed.
type tickBeatResult struct {
	items               []map[string]any
	stderr              string
	total, free, quota  int
	exceeded            bool
}

// tickSandbox is a clone of a project on GitHub with 61 open issues
// behind the fake gh: change moves issues (a new comment, a newer
// updated_at) as a person would; beat runs one beat of the loop at now,
// a new process each time, the ETags kept in the clone's .git/workline.
type tickSandbox struct {
	change func(ids ...int)
	beat   func(now time.Time) tickBeatResult
	age    func(d time.Duration)
}

// newTickSandbox: limit is the calls that cost quota the forge allows
// before it would refuse; 0, no limit.
func newTickSandbox(t *testing.T, limit int) tickSandbox {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	root := t.TempDir()
	machine := testMachine(t, root)
	repo, bin, state := filepath.Join(root, "repo"), filepath.Join(root, "bin"), filepath.Join(root, "state")
	for _, d := range []string{filepath.Join(repo, ".workline"), bin, state} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := "forge: github\nrouting: {events: {issue: [tester, developer]}}\n"
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "init"}} {
		cmd := gitWith(machine, append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeExec(t, filepath.Join(bin, "gh"), tickFakeGH)

	const fullBody = "## Need\n\nWhen I total an order, I want to multiply a price by a count, so I need not add it up by hand.\n\n## Validation\n\n- **Two by three:** Given the library, When I multiply 2 by 3, Then I get 6.\n- **By zero:** Given the library, When I multiply 5 by 0, Then I get 0.\n\n---\n\n## Verification\n\nA test a scenario, in tests/.\n\n## Scope\n\n- `lib.sh`: a `mul` function beside `add`.\n"
	record := "<!-- workline:line-record {\"state\":\"ready\",\"body\":\"8a828a06be19\",\"hops\":2,\"v\":1} -->\n<!-- workline:sticky=line/state -->"
	var issues []map[string]any
	comments := map[int][]map[string]any{}
	for id := 1; id <= 61; id++ {
		label, body := "workline:ready", "## Need\n\nI want to multiply.\n"
		if id > 58 {
			label, body = "workline:needs-tests", fullBody
		} else {
			comments[id] = []map[string]any{{"id": 1000 + id, "body": record, "user": map[string]string{"login": "workline[bot]", "type": "Bot"},
				"author_association": "NONE", "created_at": "2026-11-28T10:00:00Z", "performed_via_github_app": map[string]int{"id": 1}}}
		}
		issues = append(issues, map[string]any{"number": id, "title": fmt.Sprintf("Issue %d", id), "body": body,
			"labels": []map[string]string{{"name": label}}, "user": map[string]string{"login": "alice"}, "author_association": "OWNER",
			"state": "open", "state_reason": nil, "assignees": []any{}, "milestone": nil,
			"issue_dependencies_summary": map[string]int{"total_blocked_by": 0}, "sub_issues_summary": map[string]int{"total": 0},
			"repository_url": "https://api.github.com/repos/o/r", "updated_at": "2026-11-28T10:00:00Z", "issue_field_values": []any{}})
	}
	put := func(name string, v any) {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	flush := func() {
		put("issues.json", issues)
		for i, is := range issues {
			id := i + 1
			put(fmt.Sprintf("issue-%d.json", id), is)
			list := comments[id]
			if list == nil {
				list = []map[string]any{}
			}
			put(fmt.Sprintf("comments-%d.json", id), list)
		}
	}
	flush()
	rev := 0
	logFile := filepath.Join(state, "log")
	return tickSandbox{
		age: func(d time.Duration) {
			path := filepath.Join(repo, ".git", "workline", "etags.json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("the kept answers are not in the clone: %v", err)
			}
			kept := map[string]map[string]any{}
			if err := json.Unmarshal(data, &kept); err != nil {
				t.Fatalf("the kept answers: %v", err)
			}
			for _, a := range kept {
				s, ok := a["read"].(string)
				if !ok {
					continue
				}
				at, err := time.Parse(time.RFC3339Nano, s)
				if err != nil {
					t.Fatal(err)
				}
				a["read"] = at.Add(-d).Format(time.RFC3339Nano)
			}
			data, err = json.Marshal(kept)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		change: func(ids ...int) {
			rev++
			at := fmt.Sprintf("2026-11-28T11:%02d:00Z", rev)
			for _, id := range ids {
				issues[id-1]["updated_at"] = at
				comments[id] = append(comments[id], map[string]any{"id": 5000 + rev*100 + id, "body": fmt.Sprintf("Please look again (%d).", rev),
					"user": map[string]string{"login": "alice", "type": "User"}, "author_association": "OWNER", "created_at": at})
			}
			flush()
		},
		beat: func(now time.Time) tickBeatResult {
			if err := os.WriteFile(logFile, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(engineBin, "tick", "--forge", "github", "--issues", "--json", "--now", now.Format(time.RFC3339))
			cmd.Dir = repo
			cmd.Env = append(slices.Clone(machine), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "FAKE_DIR="+state, "GH_TOKEN=t")
			if limit > 0 {
				cmd.Env = append(cmd.Env, fmt.Sprintf("FAKE_LIMIT=%d", limit))
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("workline tick --issues at %s: %v\n%s", now.Format(time.RFC3339), err, stderr.String())
			}
			r := tickBeatResult{stderr: stderr.String()}
			if err := json.Unmarshal(out, &r.items); err != nil {
				t.Fatalf("workline tick --issues --json: %v: %s", err, out)
			}
			data, _ := os.ReadFile(logFile)
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				status, ep, _ := strings.Cut(line, " ")
				if line == "" || ep == "rate_limit" {
					continue
				}
				r.total++
				if status == "304" {
					r.free++
				} else {
					r.quota++
				}
			}
			_, statErr := os.Stat(filepath.Join(state, "exceeded"))
			r.exceeded = statErr == nil
			return r
		},
	}
}

// A quiet beat costs nothing:
// Given 61 open issues and nothing changed since the last beat,
// When the loop runs `workline tick --issues` on a new runner (a new
// process, the ETags kept in the clone),
// Then the beat costs at most 2 of the quota, its reads answered 304
// Not Modified.
func TestTickIssuesQuietBeatCostsAlmostNothing(t *testing.T) {
	t.Parallel()
	s := newTickSandbox(t, 0)
	start := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	s.beat(start)
	b := s.beat(start.Add(180 * time.Second))
	if b.quota > 2 || b.free == 0 {
		t.Errorf("a quiet beat sent %d calls, %d answered 304, %d cost quota: want at most 2 costing quota, the reads answered 304\n%s", b.total, b.free, b.quota, b.stderr)
	}
}

// A busy beat reads what moved:
// Given 5 issues changed since the last beat,
// When the loop runs `workline tick --issues`,
// Then the beat sends at most 30 calls, not 171.
func TestTickIssuesBusyBeatReadsWhatMoved(t *testing.T) {
	t.Parallel()
	s := newTickSandbox(t, 0)
	start := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	s.beat(start)
	s.change(1, 2, 3, 4, 5)
	b := s.beat(start.Add(180 * time.Second))
	if b.total > 30 {
		t.Errorf("a beat after 5 issues moved sent %d calls (%d answered 304): want at most 30\n%s", b.total, b.free, b.stderr)
	}
}

// Under the quota:
// Given a busy hour like 13:00Z on 2026-11-28 (issues moving in three
// bursts),
// When the loop beats every 180 s,
// Then its ticks use at most 240 calls in the hour, and no run fails
// with `API rate limit exceeded`.
func TestTickIssuesBeatsStayUnderTheQuotaInABusyHour(t *testing.T) {
	t.Parallel()
	s := newTickSandbox(t, 240)
	start := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	total := 0
	for k := 0; k < 20; k++ {
		switch k {
		case 2:
			s.change(1, 2, 3, 4, 5)
		case 9:
			s.change(11, 12, 13, 14, 15)
		case 15:
			s.change(21, 22, 23, 24, 25)
		}
		b := s.beat(start.Add(time.Duration(k) * 180 * time.Second))
		total += b.total
		if b.exceeded || strings.Contains(b.stderr, "API rate limit exceeded") {
			t.Errorf("beat %d: the forge's limit was passed after %d calls in the hour\n%s", k+1, total, b.stderr)
			break
		}
	}
	if total > 240 {
		t.Errorf("20 beats in the hour sent %d calls, want at most 240", total)
	}
}

// The same list:
// Given the same forge state (5 issues moved since the last beat),
// When `workline tick --issues` runs incrementally (after a beat that
// kept its ETags) and from scratch (a clone with none),
// Then both list the same due issues, rounds and answers, the
// incremental one with at most 30 calls and fewer than the other.
func TestTickIssuesListsTheSameIncrementallyAndFromScratch(t *testing.T) {
	t.Parallel()
	incremental, scratch := newTickSandbox(t, 0), newTickSandbox(t, 0)
	start := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	incremental.beat(start)
	incremental.change(1, 2, 3, 4, 5)
	scratch.change(1, 2, 3, 4, 5)
	a := incremental.beat(start.Add(180 * time.Second))
	b := scratch.beat(start.Add(180 * time.Second))
	if len(a.items) == 0 {
		t.Fatalf("the incremental beat listed nothing\n%s", a.stderr)
	}
	if !reflect.DeepEqual(a.items, b.items) {
		t.Errorf("incrementally %v, from scratch %v: want the same list", a.items, b.items)
	}
	if a.total > 30 || a.total >= b.total {
		t.Errorf("the incremental beat sent %d calls, the one from scratch %d: want at most 30, and fewer", a.total, b.total)
	}
}

// A kept read is read again after an hour (the same list, though an
// issue's updated_at did not change):
// Given a beat that kept the comments and timelines it read, and a quiet
// beat after it that read nothing but the listings,
// When those kept reads are more than an hour old and
// `workline tick --issues` runs again with nothing moved,
// Then the comments and timelines are read again (more calls than the
// quiet beat sent) and the same jobs are listed.
func TestTickIssuesReadsAKeptReadAgainAfterAnHour(t *testing.T) {
	t.Parallel()
	s := newTickSandbox(t, 0)
	start := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	s.beat(start)
	quiet := s.beat(start.Add(180 * time.Second))
	s.age(2 * time.Hour)
	aged := s.beat(start.Add(360 * time.Second))
	if aged.total <= quiet.total {
		t.Errorf("a beat after the kept reads were 2 hours old sent %d calls, the quiet beat %d: want the comments and timelines read again\n%s", aged.total, quiet.total, aged.stderr)
	}
	if !reflect.DeepEqual(aged.items, quiet.items) {
		t.Errorf("after the kept reads aged %v, before %v: want the same list", aged.items, quiet.items)
	}
}
