package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// ci-github-thread-reply-wakes-the-round (#1438): a person's reply in a
// review thread on a line of the developer's pull request is noticed by
// workline-objection.yml, which holds no token, as an objection is; its
// end wakes workline-develop.yml's whose, which runs as the default
// branch holds it: a round, the project's runs not read. The App's reply
// is noticed by no job, and wakes nothing. In the templates and in
// workline's own workflows, whose objection workflow starts on no event
// (#1871). The template's develop workflow has no workflow_run since
// #2444: the loop's beat starts the round the reply makes due
// (TestLoopStartsTheRoundAThreadReplyMakesDue).
func TestCIGitHubThreadReplyWakesTheRound(t *testing.T) {
	type step struct {
		ID  string            `yaml:"id"`
		Run string            `yaml:"run"`
		Env map[string]string `yaml:"env"`
	}
	type job struct {
		If          string            `yaml:"if"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []step            `yaml:"steps"`
	}
	read := func(f string) (on map[string]any, jobs map[string]job) {
		t.Helper()
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			On   map[string]any `yaml:"on"`
			Jobs map[string]job `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		return wf.On, wf.Jobs
	}
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, dir := range []string{"../../defaults/ci/github", "../../.github/workflows"} {
		on, jobs := read(filepath.Join(dir, "workline-objection.yml"))
		replied := jobs["replied"]
		// workline's own starts on no event (#1871): its reconcile reads
		// what the template's event notices; the template keeps it.
		_, ok := on["pull_request_review_comment"]
		ok = ok || strings.Contains(dir, ".github")
		if !ok || len(replied.Permissions) != 0 || replied.Permissions == nil ||
			!strings.Contains(norm(replied.If), "startsWith(github.event.pull_request.head.ref, 'workline/developer/')") ||
			!strings.Contains(norm(replied.If), "github.event.comment.user.type != 'Bot'") ||
			!strings.Contains(norm(replied.If), "github.event.pull_request.head.repo.full_name == github.repository") ||
			!strings.Contains(norm(replied.If), "github.event.comment.author_association") {
			t.Errorf("%s/workline-objection.yml, replied: does not notice a person's reply on the developer's pull request alone, with no token: %q %v", dir, replied.If, replied.Permissions)
		}
		_, jobs = read(filepath.Join(dir, "workline-develop.yml"))
		whose := jobs["whose"]
		if strings.Contains(dir, "defaults") {
			// The template: the loop alone starts a round (#2444). The
			// objection run's end wakes nothing; the round's rule reads a
			// person's reply in a thread, the loop's beat lists it
			// (`tick --issues`) and starts it.
			if strings.Contains(whose.If, "workflow_run") {
				t.Errorf("%s/workline-develop.yml, whose: a run's end still wakes it: %q", dir, whose.If)
			}
			continue
		}
		if !strings.Contains(norm(whose.If), "(github.event_name == 'workflow_run' && github.event.workflow_run.name == 'workline objection' && github.event.workflow_run.conclusion == 'success' && github.event.workflow_run.pull_requests[0] != null)") {
			t.Errorf("%s/workline-develop.yml, whose: the objection workflow's end does not wake it: %q", dir, whose.If)
		}
		var pr step
		for _, s := range whose.Steps {
			if s.ID == "pr" {
				pr = s
			}
		}
		for _, c := range []struct {
			name, jobs string // jobs: the objection run's jobs, as the API lists them
			round      bool
		}{
			{"a person's reply", `{"jobs":[{"name":"noticed","conclusion":"skipped"},{"name":"replied","conclusion":"success"}]}`, true},
			{"no reply noticed", `{"jobs":[{"name":"noticed","conclusion":"skipped"},{"name":"replied","conclusion":"skipped"}]}`, false},
		} {
			t.Run(filepath.Base(dir)+"/"+c.name, func(t *testing.T) {
				tmp := t.TempDir()
				bin := filepath.Join(tmp, "bin")
				if err := os.MkdirAll(bin, 0o755); err != nil {
					t.Fatal(err)
				}
				// gh: the run's jobs, filtered by the step's own jq; the
				// pull request open, a Draft or not, from the developer.
				gh := fmt.Sprintf(`#!/bin/sh
case "$1 $2" in
  "api repos/o/r/actions/runs/77/jobs") shift 2; [ "$1" = --jq ] && printf '%%s' '%s' | jq -r "$2" ;;
  "api "*) echo "unexpected: $*" >&2; exit 9 ;;
  "pr view") echo "workline/developer/26 false" ;;
esac
`, c.jobs)
				if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o755); err != nil {
					t.Fatal(err)
				}
				out := filepath.Join(tmp, "output")
				run := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", pr.Run)
				run.Dir = tmp
				run.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GH_REPO=o/r", "PR=33", "SHA=abc123",
					"RUN=workline objection", "RUN_ID=77", "GITHUB_OUTPUT="+out)
				said, err := run.CombinedOutput()
				if err != nil {
					t.Fatalf("the step failed: %v\n%s", err, said)
				}
				got, _ := os.ReadFile(out)
				if round := strings.Contains(string(got), "branch=workline/developer/26"); round != c.round {
					t.Errorf("round asked: %v, want %v\n%s", round, c.round, said)
				}
			})
		}
	}
}

// ci-github-thread-reply-wakes-the-round, the template (#2444): no run's
// end wakes the round; the loop's beat lists it (`workline tick
// --issues`) and starts it.
// Given a fake forge with the developer's open pull request !7 for #3,
// its record read, and a person's reply in a review thread on one of its
// lines,
// When the loop's beat runs,
// Then it starts the round on !7 (`workflow run workline-develop.yml -f
// pull-request=7`); with no reply in the thread, it starts nothing.
func TestLoopStartsTheRoundAThreadReplyMakesDue(t *testing.T) {
	beat := loopStepNamed(t, readLoop(t, aloneLoop), aloneLoop, "The beat")
	record := "**The developer**'s record.\n\n<!-- workline:developer-act {\"act\":\"code\",\"issue\":3,\"code\":[\"lib.sh\"],\"round\":1,\"review-runs\":1} -->\n<!-- workline:sticky=developer/code -->"
	for _, c := range []struct {
		name  string
		reply bool
	}{
		{"a person's reply in a thread", true},
		{"no reply", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			thread := map[string]any{"id": "40", "path": "lib.sh", "line": 2, "body": "mul adds", "author": "workline-app", "bot": true,
				"created": "2026-11-15T18:00:00Z"}
			if c.reply {
				thread["replies"] = []map[string]any{{"id": "41", "body": "This should multiply, not add.", "author": "jo", "insider": true,
					"created": "2026-11-15T19:10:00Z"}}
			}
			repo, bin, tmp, calls, _ := loopFixture(t, loopState{name: c.name, forge: map[string]any{
				"issues": []map[string]any{{"id": 3, "title": "Multiply", "body": "x", "labels": []string{"workline:developing"}}},
				"merge-requests": []map[string]any{{"id": 7, "branch": "workline/developer/3", "title": "Multiply", "body": "Closes #3",
					"labels": []string{}, "comments": []string{record}, "threads": []map[string]any{thread}}},
			}})
			out := runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH=true", "HOLD_SECONDS=120")
			var rounds []string
			for _, l := range callLines(calls) {
				if wf, inputs, ref, ok := startOf(l); ok && wf == "workline-develop.yml" && slices.Equal(inputs, []string{"pull-request=7"}) && ref == "main" {
					rounds = append(rounds, l)
				}
			}
			if got := len(rounds) == 1; got != c.reply {
				t.Errorf("the beat started the round on !7 %d times; want %v (calls %q)\n%s", len(rounds), c.reply, callLines(calls), out)
			}
		})
	}
}
