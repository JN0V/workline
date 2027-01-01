package developer

// A test the tester rewrote (ADR-0055, #939): the developer objects to a
// frozen acceptance test, and the tester rewrites it on its Draft's
// branch, its own commit, its record naming the new blob. The developer's
// pull request started from the Draft before it and holds the old test:
// its next round takes the rewrite into its branch, as the tester's record
// names it, what the base changed in it kept (withHeld), its agent's
// worktree holding it already, and proves it with the rest. Its record
// then starts from the Draft's new head.

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner/worktree"
)

// testerHolds is who asks a rewritten test into a round: the tester.
const testerHolds = "the tester"

// letGoKey ends the key of a test the tester's record no longer names.
const letGoKey = "|dropped"

// letGo says whether a round is asked to let a's test go, no longer frozen:
// out of its branch, or, its Detail the blob, as the base has it.
func letGo(a devmark.Asked) bool {
	return a.Holds == testerHolds && strings.HasSuffix(a.Key, letGoKey)
}

// rewritesAsked are the acceptance tests of a's issue the tester's
// branch holds otherwise than the head, as the tester's record on its
// Draft names them: each a round asks (its Detail the blob). The record
// is read against the head, whatever the files frozen when the developer
// started: a file only the record names, a rename's new name too, is
// asked in (#2638); a frozen file the record no longer names is let go
// (letGo), when the tester's branch no longer holds it, or holds it as the
// base it started from does: then asked back as the head's own base has it.
// Git first: the forge is read only when the branches differ. A blob the
// record does not name is never asked, so it makes no round due again
// and again. None when the head or the tester's branch is not known in
// repo, or no record is read: a file is never dropped on a record unread.
// Nor is a file the head holds while the tester's branch is where the head
// took it from (From), nor one the head holds as the tester's branch does
// with the base's own change in it (withHeld): that change is never undone.
// None while the tester puts the two together (askTester), at this head and
// this base.
func rewritesAsked(f forge.Forge, repo string, a devmark.Act, mr forge.MergeRequest, head string) ([]devmark.Asked, error) {
	if head == "" || len(a.Acceptance) == 0 && a.From == "" {
		return nil, nil // never a frozen test; its last one let go, a new file of the tester's is asked still
	}
	tip := testerTip(repo, a.Issue)
	if tip == "" || !testerDiffers(repo, a.Acceptance, head, tip) {
		return nil, nil
	}
	files, err := testerFiles(f, a.Issue)
	if err != nil || len(files) == 0 {
		return nil, err
	}
	held := heldBase(f, repo, mr, head)
	want, both, err := withHeld(repo, tip, held, files)
	if err != nil {
		return nil, err
	}
	if w := a.Widen; len(both) > 0 && w != nil && w.Objected && w.Merge == held && sameCommit(w.At, head) {
		return nil, nil
	}
	var out []devmark.Asked
	for _, t := range slices.Sorted(maps.Keys(files)) {
		blob, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", tip+":"+t)
		if blob == "" || blob != files[t] {
			continue // the record's blob, on the tester's branch: none other
		}
		if have, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", head+":"+t); have == want[t] || have != "" && tip == a.From {
			continue
		}
		out = append(out, devmark.Asked{Key: "tester|" + t + "|" + blob, Where: t, Holds: testerHolds, Detail: blob,
			Text: "rewritten on an objection, on its Draft"})
	}
	for _, t := range a.Acceptance {
		if _, named := files[t]; named {
			continue
		}
		back := "" // the blob the head is to hold, "" none
		if blob := blobAt(repo, tip, t); blob != "" {
			if held == "" || blob != blobAt(repo, heldBase(f, repo, mr, tip), t) {
				continue // the tester's branch still changes it, or the base is not known: never let go on the record alone
			}
			back = blobAt(repo, held, t)
		}
		out = append(out, devmark.Asked{Key: "tester|" + t + letGoKey, Where: t, Holds: testerHolds, Detail: back,
			Text: "no longer in the record on its Draft"})
	}
	return out, nil
}

// settled is a once the tester let go tests the rewrites ask back: no more
// this issue's frozen tests, for all that reads a in the round. The one
// place that says so; another issue's open Draft that freezes one says it
// in the bounds (readBounds).
func settled(a devmark.Act, rewrites []devmark.Asked) devmark.Act {
	for _, x := range rewrites {
		if letGo(x) {
			a.Acceptance = slices.DeleteFunc(slices.Clone(a.Acceptance), func(t string) bool { return t == x.Where })
			a.LetGo = append(slices.Clone(a.LetGo), x.Where)
		}
	}
	return a
}

// elsewhere says, of the tests asked that another issue's open Draft
// freezes in b, whose each is: one let go, and a merge's red in a test found
// at head, which that issue's tester alone could rewrite.
func elsewhere(repo, head string, asked []devmark.Asked, b Bounds) {
	for i, x := range asked {
		for _, t := range slices.Sorted(maps.Keys(b.Frozen)) {
			n := b.Frozen[t]
			switch {
			case n == b.Issue:
			case letGo(x) && x.Where == t:
				asked[i].Still = n
			case x.Holds == mergeRedHolds && x.Detail == "" && len(frozenRed(repo, head, []string{t}, []string{x.Where})) > 0:
				asked[i].Detail = fmt.Sprintf("Make it pass by your code if it can. Its test is in `%s`, which the tests of #%d freeze. ", t, n) + frozenElsewhere(n)
			}
		}
	}
}

// blobAt is file's blob at commit rev, "" when rev is not known or does
// not hold it.
func blobAt(repo, rev, file string) string {
	if rev == "" {
		return "" // `:file` would read the index
	}
	blob, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", rev+":"+file)
	return blob
}

// heldBase is the base's commit head, mr's, holds already; "" not known.
func heldBase(f forge.Forge, repo string, mr forge.MergeRequest, head string) string {
	held, _ := gitcmd.Trimmed(repo, "merge-base", head, baseTip(f, repo, mr))
	return held
}

// withHeld are files, the tester's tests each its blob, as its branch at tip
// holds them once held, the base's commit the developer's branch holds, is
// merged in, in memory: a rewrite with the base's own change kept. A file
// tip holds otherwise, or held does not hold, stays as given; both are
// those git meets a conflict in, theirs as given too.
func withHeld(repo, tip, held string, files map[string]string) (with map[string]string, both []string, err error) {
	with = maps.Clone(files)
	if tip == "" || held == "" {
		return with, nil, nil
	}
	tree, met, err := worktree.MergeTree(repo, tip, held)
	if err != nil {
		return nil, nil, fmt.Errorf("the base merged into the tester's Draft, in memory: %w", err)
	}
	at := func(rev, t string) string {
		blob, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", rev+":"+t)
		return blob
	}
	for _, t := range slices.Sorted(maps.Keys(files)) {
		switch {
		case files[t] == "" || at(tip, t) != files[t] || at(held, t) == "":
		case slices.Contains(met, t):
			both = append(both, t)
		default:
			with[t] = at(tree, t)
		}
	}
	return with, both, nil
}

// testerDiffers says whether the tester's branch at tip may hold its
// tests otherwise than head: a frozen file of its own blob there, or a
// file tip adds that head lacks (a test of a new name, or a file of the
// base: the record tells them apart).
func testerDiffers(repo string, acceptance []string, head, tip string) bool {
	for _, t := range acceptance {
		blob, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", tip+":"+t)
		if have, _ := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", head+":"+t); have != blob {
			return true
		}
	}
	added, _ := gitcmd.Trimmed(repo, "diff", "--name-only", "--no-renames", "--diff-filter=A", head, tip)
	return added != ""
}

// testerFiles are the frozen tests the record on the tester's open Draft
// for issue names, each its blob; none without a Draft or a record read.
func testerFiles(f forge.Forge, issue int) (map[string]string, error) {
	mrs, err := f.ListMergeRequests()
	if err != nil {
		return nil, err
	}
	for _, mr := range mrs {
		if testmark.BranchIssue(mr.Branch) != issue {
			continue
		}
		r, ok, err := testmark.ReadDraft(f, mr.ID)
		if err != nil || !ok {
			return nil, err
		}
		return r.Files, nil
	}
	return nil, nil
}

// keptHolds is who asks a round again once it kept a test objected to:
// the tester, its answer on the Draft (#987).
const keptHolds = "the tester, kept"

// testerKept are the tester's answers on its open Draft for issue that
// kept a frozen test, written by workline's own account (Kept.Wrote),
// each its test; told, the keys of the objections still open there whose
// last word is the tester's: one made again is not posted again, so no
// run of the tester's reads it. None without a Draft, or on a forge with
// no threads.
func testerKept(f forge.Forge, issue int) (tests, told []string, err error) {
	th, ok := f.(forge.Threaded)
	if !ok {
		return nil, nil, nil
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		return nil, nil, err
	}
	draft := 0
	for _, mr := range mrs {
		if testmark.BranchIssue(mr.Branch) == issue {
			draft = mr.ID
			break
		}
	}
	if draft == 0 {
		return nil, nil, nil
	}
	threads, err := th.Threads(draft)
	if err != nil {
		return nil, nil, err
	}
	// A reply in a thread may name its author by login alone, never the
	// App that wrote it (GitHub's): the login is learnt from workline's
	// own comments on the Draft, its record (Kept.Wrote), in any job,
	// whether it names the App by its slug or by its id alone (#2846).
	var notes []forge.Note
	if b, ok := f.(forge.Backlog); ok {
		if notes, err = b.Notes(forge.Target{Kind: "merge-request", ID: draft}); err != nil && !errors.Is(err, forge.ErrAuthorsUnknown) {
			return nil, nil, err
		}
	}
	kept, err := forge.KeptOf(f, notes)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", errOwnAccount, err)
	}
	for _, t := range threads {
		if n := len(t.Comments); n > 0 && !t.Resolved && kept.Wrote(t.Comments[n-1]) && testmark.IsTesters(t.Comments[n-1].Body) {
			told = append(told, t.Keys()...)
		}
		for _, c := range t.Comments {
			if !kept.Wrote(c) || !testmark.IsAnswered(c.Body) {
				continue
			}
			if ans, ok := testmark.ReadAnswered(c.Body); ok && ans.Act == "kept" && !ans.Missing { // none needed: no test to make pass
				tests = append(tests, ans.Test)
			}
		}
	}
	return tests, told, nil
}

// keptLine is a test the tester kept, as the round's task and comment
// say it.
func keptLine(a devmark.Asked) string {
	return fmt.Sprintf("the tester kept `%s`, objected to at this head: its answer on its Draft", a.Where)
}

// frozenRed are the tests red that the frozen acceptance tests hold, as
// read at commit at: one of a red test's names is a file's name or a
// word in it. Any language: a report's names differ, a test's name is
// in its file.
func frozenRed(repo, at string, acceptance, red []string) []string {
	var out []string
	for _, t := range red {
		if slices.ContainsFunc(testNames(t), func(name string) bool { return inFrozen(repo, at, acceptance, name) }) {
			out = append(out, t)
		}
	}
	return out
}

// testNames are the names a report's test id may hold: of each part
// between `/` that holds a `.`, `:` or `#`, what follows the last one
// (a Go package's test, then a subtest's; a class's method; a pytest
// file's test); with none, the id's last part. A name too short to tell
// a test is left out: never held on a guess.
func testNames(id string) []string {
	parts := strings.Split(id, "/")
	var names []string
	for _, p := range parts {
		if i := strings.LastIndexAny(p, ".:#"); i >= 0 {
			names = append(names, p[i+1:])
		}
	}
	if len(names) == 0 {
		names = []string{parts[len(parts)-1]}
	}
	return slices.DeleteFunc(names, func(n string) bool {
		n = strings.TrimSpace(n)
		return len(n) < 4 || !strings.ContainsAny(strings.ToLower(n), "abcdefghijklmnopqrstuvwxyz")
	})
}

// inFrozen says whether name is a frozen file's name, or a word in it.
func inFrozen(repo, at string, acceptance []string, name string) bool {
	word := regexp.MustCompile(`\b` + regexp.QuoteMeta(strings.TrimSpace(name)) + `\b`)
	for _, f := range acceptance {
		if strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)) == name {
			return true
		}
		data, err := exec.Command("git", "-C", repo, "show", at+":"+f).Output()
		if err == nil && word.Match(data) {
			return true
		}
	}
	return false
}

// testerTip is the commit of the tester's branch for issue, as fetched
// from origin, else local; "" when neither is there.
func testerTip(repo string, issue int) string {
	b := fmt.Sprintf("%s%d", testmark.TestsBranch, issue)
	for _, ref := range []string{"refs/remotes/origin/" + b, "refs/heads/" + b} {
		if h, err := gitcmd.Trimmed(repo, "rev-parse", "-q", "--verify", ref+"^{commit}"); err == nil && h != "" {
			return h
		}
	}
	return ""
}

// takeRewrites keeps, of the round's asks, a rewrite whose blob the
// tester's record names (b.Blobs), and a test let go that the record,
// read on the issue's Draft, no longer names: the frozen test is the
// record's, never a branch's word alone. It returns the asks kept and the
// tests taken, each its blob, "" for a test taken out (#2638).
func takeRewrites(asked []devmark.Asked, b Bounds) (kept []devmark.Asked, taken map[string]string) {
	taken = map[string]string{}
	for _, x := range asked {
		if x.Holds != testerHolds {
			kept = append(kept, x)
			continue
		}
		if letGo(x) {
			if _, named := b.Blobs[x.Where]; b.Draft != 0 && (!named || b.Frozen[x.Where] != b.Issue) {
				taken[x.Where] = x.Detail
				kept = append(kept, x)
			}
			continue
		}
		if b.Blobs[x.Where] == x.Detail {
			taken[x.Where] = x.Detail
			kept = append(kept, x)
		}
	}
	return kept, taken
}

// withRewrites is a commit on at whose tree holds the tests taken, each
// its blob: where its agent's worktree starts, so that it reads them as
// rewritten and its diff holds its own code alone. A commit of no
// branch: the round pushes the tests itself (rewritePatches).
func withRewrites(repo, at string, taken map[string]string) (string, error) {
	tmp, err := os.MkdirTemp("", "workline-rewrite-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	env := append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"),
		"GIT_AUTHOR_NAME=workline", "GIT_AUTHOR_EMAIL=workline@localhost",
		"GIT_COMMITTER_NAME=workline", "GIT_COMMITTER_EMAIL=workline@localhost")
	run := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := run("read-tree", at); err != nil {
		return "", err
	}
	for _, t := range slices.Sorted(maps.Keys(taken)) {
		if taken[t] == "" { // dropped by the tester: out of its tree
			if _, err := run("update-index", "--force-remove", "--", t); err != nil {
				return "", err
			}
			continue
		}
		mode := "100644" // its mode on the branch kept: an executable test stays one
		if out, _ := run("ls-tree", at, "--", t); strings.HasPrefix(out, "100755 ") {
			mode = "100755"
		}
		if _, err := run("update-index", "--add", "--cacheinfo", mode+","+taken[t]+","+t); err != nil {
			return "", err
		}
	}
	tree, err := run("write-tree")
	if err != nil {
		return "", err
	}
	return run("commit-tree", tree, "-p", at, "-m", "the tester's rewritten tests")
}

// rewritePatches are the tests taken, each whole, its blob, for the
// round to push before its agent's code; a test
// dropped, its deletion from at.
func rewritePatches(repo, at string, taken map[string]string) ([]intent.Intention, error) {
	var out []intent.Intention
	for _, t := range slices.Sorted(maps.Keys(taken)) {
		if taken[t] == blobAt(repo, at, t) {
			continue // at holds it so already
		}
		if taken[t] == "" {
			diff, err := dropPatch(repo, at, t)
			if err != nil {
				return nil, err
			}
			out = append(out, intent.Intention{Kind: "patch", Value: diff})
			continue
		}
		data, err := exec.Command("git", "-C", repo, "cat-file", "blob", taken[t]).Output()
		if err != nil {
			return nil, fmt.Errorf("the tester's rewrite of %s, blob %s: %w", t, devmark.ShortSHA(taken[t]), err)
		}
		out = append(out, intent.Intention{Kind: "patch", Value: map[string]any{"file": t, "content": string(data)}})
	}
	return out, nil
}

// dropPatch is the deletion of file from commit at, which holds it, as a
// diff.
func dropPatch(repo, at, file string) (string, error) {
	empty, err := exec.Command("git", "-C", repo, "hash-object", "-t", "tree", "--stdin").Output()
	if err != nil {
		return "", fmt.Errorf("the empty tree: %w", err)
	}
	out, err := exec.Command("git", "-C", repo, "diff", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color",
		at, strings.TrimSpace(string(empty)), "--", ":(literal)"+file).Output()
	if err != nil {
		return "", fmt.Errorf("the tester's drop of %s: %w", file, err)
	}
	return string(out), nil
}

// takenAcceptance are the frozen tests once a round took the tester's
// rewrites: a test of a new name joins them, a test let go, which b does
// not freeze for the issue (settled), is not one (#2638), so the next round
// and the bounds read the Draft's files.
func takenAcceptance(acceptance []string, taken map[string]string, b Bounds) []string {
	out := slices.DeleteFunc(slices.Clone(acceptance), func(t string) bool {
		_, ok := taken[t]
		return ok
	})
	for t := range taken {
		if b.Frozen[t] == b.Issue {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out
}

// rewriteLine is a rewrite asked, as the round's task and comment say it.
func rewriteLine(a devmark.Asked) string {
	if letGo(a) && a.Detail != "" {
		line := fmt.Sprintf("the tester no longer freezes `%s`, which its Draft leaves as the base has it: given back here as the base has it", a.Where)
		if a.Still > 0 {
			line += fmt.Sprintf("; the tests of #%d still freeze it, on their open Draft", a.Still)
		}
		return line
	}
	if letGo(a) {
		return fmt.Sprintf("the tester dropped `%s` on an objection, on its Draft: taken out of this branch", a.Where)
	}
	return fmt.Sprintf("the tester rewrote `%s` on an objection, on its Draft: taken into this branch", a.Where)
}
