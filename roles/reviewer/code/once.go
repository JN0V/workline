package reviewer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/reviewmark"
	"github.com/JN0V/workline/internal/runner/judgemark"
)

// After the run on ready, AI reads only what is new (ADR-0050, step 6):
// the record keeps the commits read, by patch id (#286); here, the lenses
// that warn read at most commits-per-push new commits a push, and a
// finding judged once keeps its verdict while its patch stays the same.

// recorded is the record once the commits the lenses read are added:
// past commits-per-push, it names the lenses that left the rest (#591).
func (st state) recorded() Record {
	r := st.Record.add(st.Commits, st.Patches)
	r.Unproven = r.Unproven || st.UnprovenGiven
	if st.Upto != "" {
		r.LeftBy = facets(st)
	}
	return r
}

// leftSaid is what a summary says of the commits left past commits-per-push.
func (st state) leftSaid() string {
	if st.Upto == "" {
		return ""
	}
	return fmt.Sprintf("; %d of the %d new commits read, %d left for the next push", st.Fresh-len(st.Left), st.Fresh, len(st.Left))
}

// sameAs keys what a finding's judge stands on (Answered): Patch, the
// patch id of the change to the cause's file from st.Base, the merge base,
// to the head (the whole change's for a cause in an issue), else the
// file's blob; Finding, a hash of the finding's lens, quotes and symptom,
// and what else its judge reads (roles/reviewer/docs/once.md). Nothing
// when git cannot tell: the finding is judged.
func sameAs(repo string, st state, s Settings, f Finding, l Lens) reviewmark.Answered {
	h := sha256.New()
	put := func(parts ...string) {
		for _, p := range parts {
			h.Write([]byte(p))
			h.Write([]byte{0})
		}
	}
	put(f.Lens, f.Cause.Path, norm(f.Cause.Quote), norm(f.Claim))
	var patch string
	if is := issueOf(st, f.Cause.Path); is != nil {
		patch = patchOf(repo, st.Base, st.Head, "")
		put(is.Text)
		if st.OwnTip != "" { // workline's own last commits, shown to its judge too
			own := patchOf(repo, st.Head, st.OwnTip, "")
			if own == "" {
				return reviewmark.Answered{}
			}
			put(own)
		}
	} else {
		patch = patchOf(repo, st.Base, st.Head, f.Cause.Path)
	}
	if patch == "" {
		return reviewmark.Answered{}
	}
	if f.Symptom != nil {
		put(f.Symptom.Path, norm(f.Symptom.Quote))
		if f.Symptom.Path != f.Cause.Path {
			sym := patchOf(repo, st.Base, st.Head, f.Symptom.Path)
			if sym == "" {
				return reviewmark.Answered{}
			}
			put(sym)
		}
	}
	switch l.Judge.Reads {
	case "tests":
		if files := testFiles(repo, st.Head, f.Cause.Path, s.Tests); len(files) > 0 {
			blobs, err := git(repo, append([]string{"ls-tree", st.Head, "--"}, files...)...)
			if err != nil {
				return reviewmark.Answered{}
			}
			put(blobs)
		}
	case "issue":
		put(whatFor(st.Issues, st.Beyond))
	}
	return reviewmark.Answered{Patch: patch, Finding: hex.EncodeToString(h.Sum(nil)[:6])}
}

// patchOf is the patch id of the change base..head to a file, or to every
// file when none is named, read from `git diff-tree` as the record's are
// (#286); the file's blob at head when the change leaves it; "" when git
// cannot tell.
func patchOf(repo, base, head, file string) string {
	args := []string{"diff-tree", "-p", "--no-color", "--no-renames", base, head}
	if file != "" {
		args = append(args, "--", file)
	}
	diff, err := git(repo, args...)
	if err != nil {
		return ""
	}
	if strings.TrimSpace(diff) == "" {
		if file == "" {
			return ""
		}
		blob, err := git(repo, "rev-parse", "--verify", "-q", head+":"+file)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(blob)
	}
	out, err := gitIn(repo, diff, "patch-id", "--verbatim")
	if err != nil {
		return ""
	}
	id, _, _ := strings.Cut(strings.TrimSpace(out), " ")
	return id
}

// judgeFloor is the independence a verification needs: judge-at-least.
func judgeFloor(s Settings) string {
	floor := s.JudgeAtLeast
	if floor == "" {
		floor = "context"
	}
	return floor
}

// judgedBefore is the last verdict a record holds on the same finding on
// the same patch, by its lens: a no, or a yes at an independence
// judge-at-least still takes. A line written before the keys holds none:
// never the same.
func judgedBefore(rec Record, lens string, same reviewmark.Answered, floor string) (reviewmark.Answered, bool) {
	if same.Patch == "" || same.Finding == "" {
		return reviewmark.Answered{}, false
	}
	if floor == "" {
		floor = "context"
	}
	for _, j := range slices.Backward(rec.Judged) {
		if j.Lens != lens || j.Patch != same.Patch || j.Finding != same.Finding {
			continue
		}
		if j.Yes && judgemark.Levels[j.Level] < judgemark.Levels[floor] {
			return reviewmark.Answered{}, false
		}
		return j, true
	}
	return reviewmark.Answered{}, false
}
