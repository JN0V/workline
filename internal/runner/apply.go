package runner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
	"github.com/JN0V/workline/internal/runner/rolefs"
	"github.com/JN0V/workline/internal/runner/worktree"
	"go.yaml.in/yaml/v3"
)

// runState is what a later `workline apply` needs to resume a run.
type runState struct {
	Role     string            `yaml:"role"`
	RolesDir string            `yaml:"roles-dir"`
	Repo     string            `yaml:"repo"`
	Forge    string            `yaml:"forge,omitempty"`
	Target   *forge.Target     `yaml:"target,omitempty"`
	Scope    []string          `yaml:"scope,omitempty"`
	Digest   string            `yaml:"digest"`
	Targets  map[string]string `yaml:"targets,omitempty"`
	Applied  []int             `yaml:"applied"`
	// OpenMergeRequest: the patches go to a merge request; Written are the
	// files they wrote, and MergeRequest the one opened, once it is.
	OpenMergeRequest bool     `yaml:"open-merge-request,omitempty"`
	Written          []string `yaml:"written,omitempty"`
	MergeRequest     int      `yaml:"merge-request,omitempty"`
	// Committed: the tip of the role's branch this run committed, its push
	// failed; a resume pushes it as it is, nothing committed again (#739).
	Committed string `yaml:"committed,omitempty"`
	// Pushed: what the patches wrote went in the targeted merge request's
	// comment.
	Pushed bool `yaml:"pushed,omitempty"`
	// Models: the agents and models that wrote the proposals, as
	// <agent>:<model>, named in the commit (ModelTrailer).
	Models []string `yaml:"models,omitempty"`
	// Unasked: the run had a task and no answer of its agent's was read —
	// over the role's context budget, its tokens spent: what pre gave it
	// was read by no one, and no issue is said read (#427).
	Unasked bool `yaml:"unasked,omitempty"`
}

// authors are the agents and models whose answers a run applies, as
// <agent>:<model>, in the order they first answered; a judge is not one.
func authors(calls []agent.Call) []string {
	var out []string
	for _, c := range calls {
		if c.Task == "judge" || c.Model == "" {
			continue
		}
		if a := c.Agent + ":" + c.Model; !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// trailers name, in an engine's commit, the role, and the agents and models
// that wrote what it commits: a later reader of the doc stands apart from
// them (docs/adr/0005-independence-takes-the-best-level-available.md; the weekly sample, docs/adr/0014-checked-is-earned-by-what-was-read.md step 4).
func (s *runState) trailers() string {
	t := OwnTrailer + ": " + s.Role
	for _, m := range s.Models {
		t += "\n" + ModelTrailer + ": " + m
	}
	return t
}

func (s *runState) save(runDir string) error {
	data, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(runDir, "out", "run.yaml"), data, 0o644)
}

// applyAll applies what is not applied yet, recording each success, so an
// interrupted run can be resumed where it stopped.
func applyAll(r *role.Role, settings map[string]any, st runState, runDir string, intents []intent.Intention, res *Result) error {
	f, err := forge.Open(st.Forge, st.Repo)
	if err != nil {
		return err
	}
	// Whatever way the round blocks, its outcome is recorded for the next
	// rounds to compare (#1769).
	defer func() {
		if res.Status != verdict.Block || st.Role != "developer" {
			return
		}
		for _, fd := range res.Findings {
			if fd.Rule != "" && fd.Level != "info" && fd.Level != "warn" {
				recordFailedRound(f, st, runDir, fd.Rule, stableMessage(fd.Message))
				return
			}
		}
	}()
	// A role handing its work on an issue over in a merge request, with
	// none to be opened: its patches would land on the person's branch,
	// and what it says on the issue would name a branch that is not there
	// (#1280). Nothing applied, said.
	if task := proposedTask(runDir); f != nil && st.Target != nil && st.Target.Kind == "issue" && !st.OpenMergeRequest && task != "" {
		res.Status, res.Summary = verdict.Block, fmt.Sprintf("nothing applied: %s hands its work over in a merge request, and this run opens none", r.Name)
		res.Findings = unmoved(res.Findings)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "merge-request-not-opened", Where: st.Target.String(),
			Message: fmt.Sprintf("the %s proposes %s%s; run again with --open-merge-request: the issue keeps its state, the working tree is left as it was", r.Name, branchPrefix(r.Name), task)})
		return nil
	}
	ap := applier{repo: st.Repo, runDir: runDir, targets: st.Targets, writes: r.Writes(settings),
		forge: f, target: st.Target, runID: filepath.Base(runDir), role: r.Name, settings: settings, own: st.trailers()}
	for _, c := range res.Calls {
		if c.Task != "judge" && c.Model != "" {
			ap.model = c.Model
		}
	}
	plan, err := planActs(f, r, settings, st, runDir, intents)
	if errors.Is(err, forge.ErrUnreachable) {
		res.Status, res.Summary = verdict.BlockedExternal, fmt.Sprintf("stopped while reading the backlog; resume with: workline apply %s", runDir)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "forge-unreachable", Message: err.Error()})
		return nil
	}
	if err != nil {
		return err
	}
	ap.models = modelsUsed(callsOf(runDir, res.Calls))
	ap.plan = plan
	done := map[int]bool{}
	for _, i := range st.Applied {
		done[i] = true
	}
	commenting := false // the patches, written apart, go in a comment
	// applyOne applies intention i; stopped when the forge is out of reach.
	applyOne := func(i int) (stopped bool, err error) {
		in := intents[i]
		acted := !isBacklogAct(in.Kind) || (plan != nil && plan.Acts(i))
		if done[i] {
			if acted {
				res.Applied = append(res.Applied, in.Kind)
			}
			return false, nil
		}
		ap.index = i
		if err := ap.apply(in); err != nil {
			if errors.Is(err, forge.ErrUnreachable) {
				res.Status, res.Summary = verdict.BlockedExternal, fmt.Sprintf("stopped while applying %s; resume with: workline apply %s", in.Kind, runDir)
				res.Findings = append(res.Findings, verdict.Finding{Rule: "forge-unreachable", Message: err.Error()})
				return true, nil
			}
			if commenting && in.Kind == "patch" && errors.Is(err, errNotApplied) {
				// Made on a checkout with changes not committed, it does
				// not apply on its head: said, the rest still applied.
				res.Findings = append(res.Findings, verdict.Finding{Rule: "patch-not-applied", Level: "warn",
					Message: fmt.Sprintf("a patch to comment does not apply on the head judged, apart from the checkout's uncommitted changes: %v", err)})
				return false, nil
			}
			return false, fmt.Errorf("apply %s: %w", in.Kind, err)
		}
		if !slices.Contains(st.Applied, i) {
			st.Applied = append(st.Applied, i)
		}
		for _, w := range ap.written { // a resumed run adds to what the first attempt wrote
			if !slices.Contains(st.Written, w) {
				st.Written = append(st.Written, w)
			}
		}
		if err := st.save(runDir); err != nil {
			return false, err
		}
		if acted {
			res.Applied = append(res.Applied, in.Kind)
		}
		return false, nil
	}
	// The role's own branch, asked by the role (the tester's rewrite on an
	// objection, docs/adr/0055-the-tester-writes-the-acceptance-tests-before-the-code.md): its patches first, committed on top and
	// pushed, never forced; its comments only once the commit landed, so
	// a record never names what is not on the branch.
	ownMessage := ownPush(runDir)
	onTarget := f != nil && st.Target != nil && st.Target.Kind == "merge-request" && !st.OpenMergeRequest
	ownBranch := ownMessage != "" && onTarget
	// Its own Draft marked ready, asked by the role (the developer's,
	// green, #969): after its push, before its comments say it.
	ready := ownReady(runDir) && onTarget
	// Patches that go in a comment (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md) are written in a worktree
	// of the head apart, never in the checkout, which a person may be
	// working in (#1328); a resumed run writes them there again.
	commentRepo := st.Repo
	if onTarget && !ownBranch && !st.Pushed && slices.ContainsFunc(intents, func(in intent.Intention) bool { return in.Kind == "patch" }) {
		tree, err := os.MkdirTemp("", "workline-patches-")
		if err == nil {
			_ = os.Remove(tree) // git makes it
			err = worktree.Worktree(st.Repo, "HEAD", tree)
		}
		if err != nil {
			return fmt.Errorf("a worktree for the patches to comment: %w", err)
		}
		defer worktree.RemoveWorktree(st.Repo, tree)
		ap.tree, commentRepo, commenting = tree, tree, true
		for i, in := range intents {
			if in.Kind == "patch" {
				delete(done, i)
			}
		}
	}
	// So too the files a role proposes in the merge request it opens:
	// written, then committed on its branch, in a worktree of HEAD apart;
	// the checkout never leaves its branch, nor holds them (#1372). A
	// resumed run whose commits are its branch's tip still only pushes
	// them: nothing written again on a HEAD that may have moved since.
	pushOnly := false
	if st.Committed != "" {
		tip, _ := Git(st.Repo, nil, "rev-parse", "--verify", "-q", "refs/heads/"+branchPrefix(st.Role)+slugify(mergeRequestKey(st, runDir)))
		pushOnly = tip == st.Committed
	}
	if st.OpenMergeRequest && st.MergeRequest == 0 && !pushOnly && slices.ContainsFunc(intents, func(in intent.Intention) bool { return in.Kind == "patch" }) {
		tree, err := os.MkdirTemp("", "workline-propose-")
		if err == nil {
			_ = os.Remove(tree) // git makes it
			// HEAD as it is, never a commit its agent put in its place
			// in the git store its worktree shares (docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md).
			if _, err = Git(st.Repo, nil, "--no-replace-objects", "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", "--quiet", tree, "HEAD"); err != nil {
				worktree.RemoveWorktree(st.Repo, tree)
			}
		}
		if err != nil {
			return fmt.Errorf("a worktree for the files to propose: %w", err)
		}
		defer worktree.RemoveWorktree(st.Repo, tree)
		ap.tree = tree
		for i, in := range intents {
			if in.Kind == "patch" {
				delete(done, i)
			}
		}
	}
	var order, after []int
	for i, in := range intents {
		if (ownBranch || ready) && in.Kind != "patch" {
			after = append(after, i)
		} else {
			order = append(order, i)
		}
	}
	for _, i := range order {
		if stopped, err := applyOne(i); stopped || err != nil {
			return err
		}
	}
	merge := ownMerge(runDir)
	if ownBranch && (len(st.Written) > 0 || merge != nil) && !st.Pushed {
		if err := commitOnOwnBranch(f, st, ownMessage, merge); err != nil {
			if errors.Is(err, forge.ErrUnreachable) {
				res.Status, res.Summary = verdict.BlockedExternal, fmt.Sprintf("stopped while pushing to the role's branch; resume with: workline apply %s", runDir)
				res.Findings = append(res.Findings, verdict.Finding{Rule: "forge-unreachable", Message: err.Error()})
				return nil
			}
			res.Status, res.Summary = verdict.Block, "not pushed to the role's branch: nothing else is said"
			res.Findings = append(res.Findings, verdict.Finding{Rule: "not-pushed", Message: err.Error()})
			return nil
		}
		st.Pushed = true
		if err := st.save(runDir); err != nil {
			return err
		}
	}
	if ready {
		if err := markOwnReady(f, st); err != nil {
			if errors.Is(err, forge.ErrUnreachable) {
				res.Status, res.Summary = verdict.BlockedExternal, fmt.Sprintf("stopped while marking the role's merge request ready; resume with: workline apply %s", runDir)
				res.Findings = append(res.Findings, verdict.Finding{Rule: "forge-unreachable", Message: err.Error()})
				return nil
			}
			res.Status, res.Summary = verdict.Block, "the role's merge request not marked ready: nothing else is said"
			res.Findings = append(res.Findings, verdict.Finding{Rule: "not-ready", Message: err.Error()})
			return nil
		}
	}
	if title := ownTitle(runDir); title != "" && ownBranch && st.Pushed {
		if rt, ok := f.(forge.Retitled); ok {
			if err := rt.RetitleMergeRequest(st.Target.ID, title); err != nil {
				res.Findings = append(res.Findings, verdict.Finding{Rule: "not-retitled", Level: "warn", Message: err.Error()})
			}
		}
	}
	// Its description rewritten, asked by the role (the developer's, at
	// each round's end, #2572): once its push landed, before its comments.
	if body := ownBody(runDir); body != "" && onTarget && (ownMessage == "" || st.Pushed) {
		if err := describeOwn(f, st, body); err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "not-described", Level: "warn", Message: err.Error()})
		}
	}
	for _, i := range after {
		if stopped, err := applyOne(i); stopped || err != nil {
			return err
		}
	}
	res.Findings = append(res.Findings, ap.findings...)
	if f == nil && len(res.Applied) > 0 {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "act-not-sampled", Level: "info",
			Message: "no forge: nothing is recorded of this act, which cannot be sampled"})
	}
	if n := len(ap.capped); n > 0 {
		// A guard against a flood of issues: its number kept, said each
		// time it is reached, each finding left named, never lost.
		res.Findings = append(res.Findings, verdict.Finding{Rule: "issues-capped", Level: "warn",
			Message: fmt.Sprintf("%d more issues not opened (issues-max %d, a guard against a flood of issues): %s; found again, they are opened at a later run", n, ap.opens.Max, titlesSaid(ap.capped))})
	}
	if plan != nil {
		links(f, res)
		// Written back first: what it labels is named in the summary
		// (#428).
		err := plan.WriteBack(&ap)
		res.Findings = append(res.Findings, plan.Findings()...)
		if res.Status == verdict.Pass {
			res.Summary = onIssues(res.Findings, false, st.Unasked)
		}
		if errors.Is(err, forge.ErrUnreachable) {
			res.Status, res.Summary = verdict.BlockedExternal, fmt.Sprintf("stopped while writing back what the run left on the issues; resume with: workline apply %s", runDir)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "forge-unreachable", Message: err.Error()})
			return nil
		} else if err != nil {
			return fmt.Errorf("writing back the issues: %w", err)
		}
	}
	res.Handoffs = ap.handoffs
	if st.OpenMergeRequest && (len(st.Written) > 0 || proposedFrom(runDir) != "") && st.MergeRequest == 0 {
		id, tip, err := openMergeRequest(f, st, runDir, ap.tree)
		if tip != "" && tip == st.Committed {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "already-committed", Level: "info", Where: branchPrefix(st.Role) + slugify(mergeRequestKey(st, runDir)),
				Message: "nothing new to commit: the run before committed this code here, then stopped; pushed as it is"})
		}
		if err != nil && tip != "" && tip != st.Committed {
			// Committed, whatever failed after: its resume pushes these
			// commits, the code no longer in the working tree.
			st.Committed = tip
			if err := st.save(runDir); err != nil {
				return err
			}
		}
		if errors.Is(err, forge.ErrUnreachable) {
			res.Status, res.Summary = verdict.BlockedExternal, fmt.Sprintf("stopped while opening the merge request; resume with: workline apply %s", runDir)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "forge-unreachable", Message: err.Error()})
			return nil
		}
		switch {
		case errors.Is(err, ErrLeftToAPerson):
			// Theirs now: this run's change, written apart, stays in its
			// run's answer, said.
			res.Findings = append(res.Findings, verdict.Finding{Rule: "not-proposed", Level: "warn", Where: branchPrefix(st.Role) + slugify(mergeRequestKey(st, runDir)),
				Message: strings.TrimPrefix(err.Error(), ErrLeftToAPerson.Error()+": ") + ": this run's change is not pushed over it, kept in " + filepath.Join(runDir, "out", "intentions.yaml") + "; the branch and its merge request are left to them"})
		case err != nil:
			// What the role asked done when it does not open (#856): the
			// developer's claim given back, the reason on its issue.
			undo, uerr := unopened(runDir)
			if uerr != nil {
				return fmt.Errorf("open a merge request: %w; and %w", err, uerr)
			}
			if len(undo) == 0 {
				return fmt.Errorf("open a merge request: %w", err)
			}
			for _, in := range undo {
				if aerr := ap.apply(sayWhy(in, err)); aerr != nil {
					return fmt.Errorf("open a merge request: %w; then, %s: %w", err, in.Kind, aerr)
				}
			}
			res.Status, res.Summary = verdict.Block, "its merge request did not open: said where the role asked"
			res.Findings = unmoved(res.Findings)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "not-opened", Where: branchPrefix(st.Role) + slugify(mergeRequestKey(st, runDir)),
				Message: err.Error() + "; then applied what the role asks for that case: " + strings.Join(intent.Kinds(undo), ", ")})
			return nil
		default:
			st.MergeRequest = id
			if err := st.save(runDir); err != nil {
				return err
			}
			// The role's record on the merge request it opened, in
			// workline's own comment (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md): the tester's tests and
			// their hashes, which only its own runs move (docs/adr/0055-the-tester-writes-the-acceptance-tests-before-the-code.md).
			if key, body := openedRecord(runDir); key != "" {
				t := forge.Target{Kind: "merge-request", ID: id}
				if err := forge.KeepOwn(f, t, record.Inert(body), forge.Marker("sticky="+st.Role+"/"+key), true); err != nil {
					return fmt.Errorf("the record on the merge request opened: %w", err)
				}
			}
		}
	}
	res.MergeRequest = st.MergeRequest
	if ownBranch {
		return nil // its commit is pushed above, never a comment
	}
	// On a merge request, what the patches wrote goes in a comment, never
	// on its branch (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md).
	if f != nil && st.Target != nil && st.Target.Kind == "merge-request" && !st.OpenMergeRequest && len(st.Written) > 0 && !st.Pushed {
		at := st
		at.Repo = commentRepo // the worktree the patches were written in
		finding, err := pushToMergeRequest(f, at, runDir)
		if errors.Is(err, forge.ErrUnreachable) {
			res.Status, res.Summary = verdict.BlockedExternal, fmt.Sprintf("stopped while pushing to the merge request; resume with: workline apply %s", runDir)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "forge-unreachable", Message: err.Error()})
			return nil
		}
		if err != nil {
			return fmt.Errorf("push to the merge request: %w", err)
		}
		st.Pushed = true
		if err := st.save(runDir); err != nil {
			return err
		}
		res.Findings = append(res.Findings, finding)
	}
	return nil
}

// openedRecord is the record a role keeps on the merge request it opens,
// out/merge-request.yaml's `record: {sticky: key, body}`; "" for none.
func openedRecord(runDir string) (key, body string) {
	mr, found := readMergeRequest(runDir)
	if !found || mr.unread("record") != nil {
		return "", ""
	}
	return mr.Record.Sticky, mr.Record.Body
}

// unopened are the intentions a role asks applied when the merge request
// it opens does not open, for a reason other than a forge out of reach or
// a branch left to a person: out/merge-request.yaml's `unopened:`, labels
// and comments alone (the developer's claim given back, #856).
func unopened(runDir string) ([]intent.Intention, error) {
	mr, found := readMergeRequest(runDir)
	if !found {
		return nil, nil
	}
	if err := mr.unread("unopened"); err != nil {
		return nil, fmt.Errorf("out/merge-request.yaml: %w", err)
	}
	var out []intent.Intention
	for i, m := range mr.Unopened {
		if len(m) != 1 {
			return nil, fmt.Errorf("out/merge-request.yaml: unopened entry %d must have exactly one kind", i+1)
		}
		for k, v := range m {
			if k != "label" && k != "comment" {
				return nil, fmt.Errorf("out/merge-request.yaml: unopened entry %d is a %s: a label or a comment only", i+1, k)
			}
			out = append(out, intent.Intention{Kind: k, Value: v})
		}
	}
	return out, nil
}

// unmoved drops the role's word that its issue moved state: with its
// merge request not opened, the move is not made, or undone (#1280).
func unmoved(findings []verdict.Finding) []verdict.Finding {
	return slices.DeleteFunc(findings, func(f verdict.Finding) bool { return f.Rule == "state-moved" })
}

// sayWhy puts what failed in a comment's body, in place of intent.WhyMark,
// inert: a git error's text names no one and opens no section.
func sayWhy(in intent.Intention, failed error) intent.Intention {
	m, ok := in.Value.(map[string]any)
	if in.Kind != "comment" || !ok {
		return in
	}
	body, _ := m["body"].(string)
	why := strings.Join(strings.Fields(failed.Error()), " ")
	out := maps.Clone(m)
	out["body"] = strings.ReplaceAll(body, intent.WhyMark, "`"+strings.ReplaceAll(why, "`", "'")+"`")
	return intent.Intention{Kind: in.Kind, Value: out}
}

// rolesHere is where the roles a run was judged with are on this machine. A
// run judged on another — CI's propose job, applied by its apply job — names
// the cache the engine's built-in roles were extracted to there; here they
// are extracted again from this engine.
func rolesHere(dir string) string {
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	if strings.HasPrefix(filepath.Base(dir), "roles-") {
		if here, err := rolefs.Dir(); err == nil {
			return here
		}
	}
	return dir
}

// OwnTrailer marks the commits the engine makes itself, naming the role, so
// that they do not wake the line again (docs/spec/routing.md).
const OwnTrailer = "Workline-Role"

// ModelTrailer names, in the engine's own commits, each agent and model whose
// answer they hold, as <agent>:<model> (claude:claude-sonnet-5).
const ModelTrailer = "Workline-Model"

// Rewriter is the role whose trailer marks a person's commit whose
// message it rewrote (docs/adr/0046-the-auditor-re-checks-every-roles-acts.md): never a commit workline made.
const Rewriter = "committer"

// madeBy are the roles a commit's Workline-Role trailers say made it, a
// comma between two: the committer's left out, as a rewrite's.
func MadeBy(roles string) string {
	var out []string
	for _, r := range strings.Split(roles, ",") {
		if r = strings.TrimSpace(r); r != "" && !strings.EqualFold(r, Rewriter) {
			out = append(out, r)
		}
	}
	return strings.Join(out, ",")
}

// withTrailers is a rewritten message with the run's own trailers — its
// role, the agents and models that wrote it — in its trailer block, as
// git places them; never the words it replaced (docs/adr/0046-the-auditor-re-checks-every-roles-acts.md).
func withTrailers(repo, msg, trailers string) (string, error) {
	args := []string{"interpret-trailers", "--if-exists", "addIfDifferent"}
	for _, t := range strings.Split(trailers, "\n") {
		args = append(args, "--trailer", t)
	}
	return Git(repo, strings.NewReader(msg+"\n"), args...)
}

// Resume applies what an interrupted run had not applied yet, from what that
// run recorded. The agent is not called again, and nothing is applied if the
// prepared input changed since.
//
// A run named by its folder's name alone, as a CI job hands it to the one
// that applies, is the one in the runs folder (RunsDir).
func Resume(runDir string) *Result {
	if _, err := os.Stat(runDir); err != nil && RunName(runDir) {
		runDir = filepath.Join(RunsDir("."), runDir)
	}
	res := &Result{Applied: []string{}, Refused: []string{}, RunDir: runDir}
	err := func() error {
		data, err := os.ReadFile(filepath.Join(runDir, "out", "run.yaml"))
		if err != nil {
			return fmt.Errorf("not a run that reached apply: %w", err)
		}
		var st runState
		if err := yaml.Unmarshal(data, &st); err != nil {
			return err
		}
		now, err := dirDigest(filepath.Join(runDir, "in"))
		if err != nil {
			return err
		}
		if now != st.Digest {
			res.Status = verdict.Block
			res.Findings = append(res.Findings, verdict.Finding{Rule: "input-changed", Message: "the prepared input changed since the run; nothing was applied"})
			return nil
		}
		r, err := role.Load(rolesHere(st.RolesDir), st.Role)
		if err != nil {
			return err
		}
		cfg, err := role.LoadProjectConfig(st.Repo)
		if err != nil {
			return err
		}
		intents, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
		if err != nil {
			return err
		}
		res.Status = verdict.Pass
		_, settings, err := runWith(r, r.MergedSettings(cfg), 1)
		if err != nil {
			return err
		}
		if err := applyAll(r, settings, st, runDir, intents, res); err != nil {
			return err
		}
		for _, h := range res.Handoffs {
			res.Findings = append(res.Findings, deferred(r.Name, h))
		}
		return nil
	}()
	if err != nil {
		res.Status = verdict.Block
		res.Findings = append(res.Findings, verdict.Finding{Rule: "engine-error", Message: err.Error()})
	}
	return res
}

// deferred says that a handoff was recorded and its role not run: applying
// runs no role, since the job that applies holds no AI key (--no-apply). It is
// not a failure, but it must not pass silently.
func deferred(from string, h any) verdict.Finding {
	m, _ := h.(map[string]any)
	to, _ := m["role"].(string)
	reason, _ := m["reason"].(string)
	return verdict.Finding{Rule: "handoff-deferred", Where: from,
		Message: fmt.Sprintf("%s asked for %s (%s), which applying does not run; run it where an agent may judge: workline run-role %s --event handoff --input handoff-from=%s", from, to, reason, to, from)}
}

// dirDigest hashes every file under dir, names and contents, in a stable order.
func dirDigest(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		rel, _ := filepath.Rel(dir, f)
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", rel, len(data))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var failedRecord = regexp.MustCompile(`<!-- workline:round-failed \{.*\} -->\n?`)

var tempPath = regexp.MustCompile(`(?:/tmp|/var/folders|/private/tmp)[^\s:'"]*|workline-[A-Za-z]+-\d+`)

// stableMessage is a message without what varies from run to run (a
// temporary path), so two runs failing alike compare equal.
func stableMessage(m string) string {
	return tempPath.ReplaceAllString(m, "<tmp>")
}

// recordFailedRound leaves, on the role's merge request, the outcome of an
// apply that failed: its branch's head, its base's tip, the rule and the
// message as printed, in a hidden record a later round reads back, to stop
// when the same failure came twice (#1769). Best effort: a record not
// written leaves the round as it was.
func recordFailedRound(f forge.Forge, st runState, runDir, rule, message string) {
	if f == nil || st.Target == nil || st.Target.Kind != "merge-request" {
		return
	}
	mr, err := f.MergeRequest(st.Target.ID)
	if err != nil {
		return
	}
	head, err := Git(st.Repo, nil, "rev-parse", "HEAD")
	if err != nil {
		return
	}
	base := ""
	refs := []string{"refs/remotes/origin/" + mr.Base, "refs/heads/" + mr.Base}
	if forge.KeepsBranches(f) {
		refs = refs[1:]
	}
	for _, ref := range refs {
		if tip, err := Git(st.Repo, nil, "rev-parse", "-q", "--verify", ref+"^{commit}"); err == nil && strings.TrimSpace(tip) != "" {
			base = strings.TrimSpace(tip)
			break
		}
	}
	rec, err := json.Marshal(map[string]string{"head": strings.TrimSpace(head), "base": base, "rule": rule, "message": message})
	if err != nil {
		return
	}
	// In the role's state comment, edited, not a new comment: an edit mails no one, beside its last record: the two a stall compares.
	line, text := "<!-- workline:round-failed "+string(rec)+" -->", fmt.Sprintf("**The %s**'s run did not end: %s. Its records, for the next rounds.", st.Role, rule)
	kept, _ := forge.ReadKept(f, *st.Target)
	marker := forge.Marker("sticky=" + st.Role + "/code")
	last, ok := kept.Last(marker)
	if !ok {
		marker = forge.Marker("round-failed-run")
		last, _ = kept.Last(marker)
	} else {
		text = strings.TrimSuffix(strings.TrimSpace(failedRecord.ReplaceAllString(last, "")), marker)
	}
	if m := failedRecord.FindAllString(last, -1); len(m) > 0 {
		line = strings.TrimSpace(m[len(m)-1]) + "\n" + line
	}
	_ = forge.KeepOwn(f, *st.Target, strings.TrimSpace(text)+"\n\n"+line, marker, true)
}

// titlesSaid lists the titles of issues not opened, each quoted on one
// line, whole: the only trace of what was left.
func titlesSaid(titles []string) string {
	q := make([]string, len(titles))
	for i, t := range titles {
		q[i] = strconv.Quote(wording.OneLine(t))
	}
	return strings.Join(q, ", ")
}
