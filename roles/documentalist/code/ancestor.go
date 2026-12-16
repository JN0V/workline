package documentalist

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/gitrange"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/docmark"
)

// checkedNotAncestor refuses a `checked` a change sets to a commit its base
// lacks: a squash merge drops the commits of the branch, and the header would
// name a commit main does not hold (#2029). Only the docs whose `checked` the
// range changed are looked at, this repository's commit only. At a push, the
// base is origin's main as fetched, when there is one: the tip the push
// replaces lacks what a merge of main brings, and holds the branch's own
// commits (#3054).
func (r *preRun) checkedNotAncestor() error {
	if !r.atPush {
		return nil
	}
	since := gitrange.Base(rangeOf(r.runDir))
	if since == "" {
		return nil
	}
	base, said := since, strings.TrimSpace(shortRef(since))
	if os.Getenv("WORKLINE_EVENT") == "pre-push" {
		if main := gitrange.MainRef(r.repo, gitrange.Fetched); main != "" {
			base, said = main, strings.TrimPrefix(main, "refs/remotes/")
		}
	}
	for _, d := range r.docs {
		now := d.Checked[""]
		if now == "" {
			continue
		}
		if old, err := gitcmd.Trimmed(r.repo, "show", since+":"+d.Path); err == nil {
			if od, err := docmark.ParseDoc(d.Path, []byte(old)); err == nil && od != nil && od.Checked[""] == now {
				continue
			}
		}
		held := false
		if _, err := gitcmd.Trimmed(r.repo, "rev-parse", "--verify", "--quiet", now+"^{commit}"); err == nil {
			// The commit exists: only git's "no" (exit 1) refuses it; any
			// other failure is an error, never a squash-dropped commit.
			ok, aerr := isAncestor(r.repo, now+"^{commit}", base)
			if aerr != nil {
				return fmt.Errorf("checked-not-ancestor: %s: %w", d.Path, aerr)
			}
			held = ok
		}
		if !held {
			short := now
			if len(short) > 12 {
				short = short[:12]
			}
			r.findings = append(r.findings, verdict.Finding{Rule: "checked-not-ancestor", Where: d.Path, Level: "block",
				Message: fmt.Sprintf("`checked` names %s, a commit the base %s does not hold: a squash merge drops it; name a commit of the default branch", short, said)})
		}
	}
	return nil
}

// isAncestor tells whether a is an ancestor of b: git exits 1 for "no", and
// any other failure (a base not fetched, a commit missing from a shallow
// clone: 128) is an error, never a "no".
func isAncestor(repo, a, b string) (bool, error) {
	cmd := exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", a, b)
	var errOut strings.Builder
	cmd.Stderr = &errOut
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("%s", strings.TrimSpace(errOut.String()))
}

func shortRef(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
