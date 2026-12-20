package evaluation

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	issuerecord "github.com/JN0V/workline/internal/line/issue/record"
)

// roundFile is the round.yaml tests/evaluation/round wrote: each copy,
// the main its chains start from, and its issues, each with the replay
// cases that hold it.
type roundFile struct {
	Workline  string `yaml:"workline"`
	Candidate string `yaml:"candidate"`
	Copies    []struct {
		Name   string `yaml:"name"`
		Repo   string `yaml:"repo"`
		Main   string `yaml:"main"`
		Issues []struct {
			ID     int         `yaml:"id"`
			Kind   string      `yaml:"kind"`
			Title  string      `yaml:"title"`
			Cases  []string    `yaml:"cases"`
			Source string      `yaml:"source"`
			Waits  plannedWait `yaml:"waits"` // the person's wait its chain may end on, planned at prepare
		} `yaml:"issues"`
	} `yaml:"copies"`
}

// plannedWait is a person's wait round.yaml lets a chain end on, as
// prepare writes it (tests/evaluation/round, Wait): its kind, one
// waitSays knows, and why. A chain ending on a wait of another kind is
// a miss.
type plannedWait struct {
	On  string `yaml:"on"`
	Why string `yaml:"why"`
}

// waitSays is a kind of wait on a person the issue says (waitsOn), in
// words: answer, its reporter's answer to its product owner's question;
// proposal, a person's yes on its proposal; merge-request, on its merge
// request; "" a kind it does not know. A function, as the round's
// tooling declares no package variable (tests/evaluation/fingerprint).
func waitSays(kind string) string {
	switch kind {
	case "answer":
		return "its reporter's answer to the product owner's question"
	case "proposal":
		return "a person's yes on its proposal"
	case "merge-request":
		return "a person's yes on its merge request"
	}
	return ""
}

// chain is one issue carried by the line on a copy, as its local forge,
// its branches and its run folders left it.
type chain struct {
	copy, repo, main string
	issue            int
	kind             string
	state            string   // the issue: open or closed
	labels           []string // the issue's, at the end
	request          *forge.LocalItem
	requestState     string      // the developer's merge request: open, merged, closed; "" none
	head, verdict    string      // its branch's tip, and the line's verdict class on it
	personYes        bool        // a person's workline:accepted on its issue or its merge request
	driveYes         bool        // a workline:accepted the drive gave (--accept), on the issue or its merge request, never a person's
	answered         bool        // the drive gave its reporter's recorded answer (answered.tsv), never a person's yes
	fresh            int         // the fresh tokens of every run on the issue or its merge requests
	lastWords        string      // the line's last comment on the issue, its first line
	waitKind, waits  string      // what of a person the chain waits on, said on the issue, not merged: its kind and its words (waitsOn); "" none
	lineSays, since  string      // what reconcile last said it waits on, and since when, not merged (lineSays); "" none
	planned          plannedWait // the person's wait round.yaml lets it end on; its On "" none
	runs             []chainRun
	kept             map[string]*result // the runs' results the drive kept, by run folder (keptResults)
	lost             []string           // its runs the engine dropped and no drive kept
}

type chainRun struct {
	dir, role string
	target    forge.Target
}

// TestRoundChains scores Round L's chains (ADR-0078, decision 11):
// WORKLINE_ROUND names the round's folder. Each chain is read from its
// copy, then held to the round's bars and, case by case, to the replay
// cases its issue came from: their checks and judge points by grade,
// as a replay run's, the chain's branches and forge in its place. A
// reviewer case's findings go to WORKLINE_EVAL_FINDINGS, for the meaning
// scorer; its points by place are left out: they place the defect in
// another change. A role that never ran on the chain is not reached,
// never scored. WORKLINE_JUDGE judges the points ("none": skipped, said).
// It writes score/chains.tsv, score/cases.tsv and score/summary.md.
func TestRoundChains(t *testing.T) {
	dir := os.Getenv("WORKLINE_ROUND")
	if dir == "" {
		t.Skip("set WORKLINE_ROUND to a round's folder (scripts/round-l.sh)")
	}
	data, err := os.ReadFile(filepath.Join(dir, "round.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var round roundFile
	if err := yaml.Unmarshal(data, &round); err != nil {
		t.Fatal(err)
	}
	cases := map[string]*caseFile{}
	for f, c := range loadReplay(t) {
		cases[strings.TrimSuffix(strings.TrimPrefix(f, "replay/"), ".yaml")] = c
	}
	var chains []*chain
	var caseRows []string
	for _, cp := range round.Copies {
		for _, is := range cp.Issues {
			ch, err := readChain(filepath.Join(dir, cp.Name, "repo"), cp.Name, cp.Main, is.ID, is.Kind)
			if err != nil {
				t.Fatalf("%s #%d: %v", cp.Name, is.ID, err)
			}
			if ch.planned = is.Waits; ch.planned.On != "" && waitSays(ch.planned.On) == "" {
				t.Errorf("%s #%d: round.yaml plans a wait on %q, of no kind the scorer reads (answer, proposal, merge-request)", cp.Name, is.ID, ch.planned.On)
			}
			chains = append(chains, ch)
			if len(ch.lost) > 0 {
				t.Errorf("%s #%d: %d runs dropped by the engine, kept by no drive (scripts/round-l.sh drive keeps them): %v; its cases and fresh tokens are not whole",
					cp.Name, is.ID, len(ch.lost), ch.lost)
			}
			for _, name := range is.Cases {
				c := cases[name]
				if c == nil {
					t.Errorf("%s #%d: no replay case %s", cp.Name, is.ID, name)
					continue
				}
				row := scoreCase(t, ch, c)
				t.Logf("%s #%d %s: %s", cp.Name, is.ID, name, row)
				caseRows = append(caseRows, fmt.Sprintf("%s\t%d\t%s\t%s\n", cp.Name, is.ID, name, row))
			}
		}
	}
	out := filepath.Join(dir, "score")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	var tsv strings.Builder
	tsv.WriteString("copy\tissue\tkind\tissue state\trequest\tverdict\tmerged\tperson's yes\tdrive's yes\tdrive's answer\tfresh tokens\tlast words\n")
	for _, ch := range chains {
		mr := "none"
		if ch.request != nil {
			mr = fmt.Sprintf("!%d %s", ch.request.ID, ch.requestState)
		}
		fmt.Fprintf(&tsv, "%s\t%d\t%s\t%s %v\t%s\t%s\t%v\t%v\t%v\t%v\t%d\t%s\n", ch.copy, ch.issue, ch.kind, ch.state, ch.labels, mr,
			ch.verdict, ch.requestState == "merged", ch.personYes, ch.driveYes, ch.answered, ch.fresh, ch.lastWords)
	}
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(out, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("chains.tsv", tsv.String())
	write("cases.tsv", "copy\tissue\tcase\tscore\n"+strings.Join(caseRows, ""))
	write("summary.md", roundSummary(round, chains, caseRows))
	t.Log("\n" + roundSummary(round, chains, caseRows))
}

// readChain reads one issue's chain from its copy: the issue, the
// developer's merge request, the verdict on its head, and the runs.
func readChain(repo, name, main string, id int, kind string) (*chain, error) {
	ch := &chain{copy: name, repo: repo, main: main, issue: id, kind: kind}
	local := &forge.Local{Repo: repo}
	is, err := local.Item("issue", id)
	if err != nil {
		return nil, err
	}
	ch.state, ch.labels = is.State, is.Labels
	// The drive's yes (round-l.sh drive --accept) is kept beside the copy,
	// a line "<when>\t<issue>\t<pass>" each, "!<n>" for a merge request:
	// the local forge keeps no history of an issue's labels, nor who set
	// a merge request's.
	// Its reporter's recorded answer, kept so too (answered.tsv).
	log := filepath.Join(filepath.Dir(repo), "log")
	byDrive, answered := driveLog(filepath.Join(log, "accepted.tsv")), driveLog(filepath.Join(log, "answered.tsv"))
	ch.driveYes, ch.answered = byDrive[strconv.Itoa(id)], answered[strconv.Itoa(id)]
	// A person's yes on the issue, never the drive's: the label still on
	// it, or, once the product owner acted on it and took it off, an act
	// its record keeps as done on a yes.
	if !ch.driveYes {
		st, _, _ := issuerecord.ReadState(is.Comments, issuerecord.Keeper)
		ch.personYes = slices.Contains(is.Labels, "workline:accepted") ||
			slices.ContainsFunc(st.Did, func(d issuerecord.Did) bool { return d.Yes != "" })
	}
	for i := len(is.Comments) - 1; i >= 0 && ch.lastWords == ""; i-- {
		if line := firstLine(strings.TrimSpace(is.Comments[i])); line != "" && !strings.Contains(is.Comments[i], "given by Round L's drive, not by a person.)") {
			ch.lastWords = fmt.Sprintf("%.200s", line)
		}
	}
	mrs, err := local.Items("merge-request")
	if err != nil {
		return nil, err
	}
	mine := map[int]bool{}
	for _, mr := range mrs {
		switch mr.Branch {
		case fmt.Sprintf("workline/developer/%d", id):
			ch.request, ch.requestState = mr, local.StateOf(mr)
			mine[mr.ID] = true
		case fmt.Sprintf("workline/tester/issue-%d", id):
			mine[mr.ID] = true
		}
	}
	if mr := ch.request; mr != nil {
		tip, _ := exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", "refs/heads/"+mr.Branch).Output()
		ch.head = strings.TrimSpace(string(tip))
		drove := byDrive["!"+strconv.Itoa(mr.ID)]
		ch.driveYes = ch.driveYes || drove
		last := ""
		for _, e := range mr.Events {
			if e.Head != "" {
				last = e.Head
			}
			ch.personYes = ch.personYes || !drove && e.Label == "workline:accepted" && e.Added
		}
		if ch.head == "" {
			ch.head = last // its branch gone: the last head an event names
		}
		if ch.head != "" {
			ch.verdict, _, _ = local.Verdict(ch.head)
		}
	}
	if ch.verdict == "" {
		ch.verdict = "none"
	}
	if ch.requestState != "merged" {
		ch.waitKind, ch.waits = waitsOn(local, is, ch.request, log)
		ch.lineSays, ch.since = lineSays(log, id)
	}
	common, err := exec.Command("git", "-C", repo, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return nil, err
	}
	// The engine drops a run folder 50 runs later; the round's drive keeps
	// each in <copy>/runs. A run read twice is read once, the engine's first.
	live := filepath.Join(strings.TrimSpace(string(common)), "workline", "runs")
	byName := map[string]string{}
	for _, at := range []string{live, filepath.Join(filepath.Dir(repo), "runs")} {
		found, _ := filepath.Glob(filepath.Join(at, "*", "out", "run.yaml"))
		for _, f := range found {
			if name := filepath.Base(filepath.Dir(filepath.Dir(f))); byName[name] == "" {
				byName[name] = f
			}
		}
	}
	names := slices.Sorted(maps.Keys(byName)) // a run folder is named for when it started
	ch.kept = keptResults(log)
	onChain := func(t forge.Target) bool {
		return t.Kind == "issue" && t.ID == id || t.Kind == "merge-request" && mine[t.ID]
	}
	for _, name := range names {
		f := byName[name]
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var r struct {
			Role   string        `yaml:"role"`
			Target *forge.Target `yaml:"target"`
		}
		if yaml.Unmarshal(data, &r) != nil || r.Target == nil {
			continue
		}
		if onChain(*r.Target) {
			run := filepath.Dir(filepath.Dir(f))
			ch.runs = append(ch.runs, chainRun{dir: run, role: r.Role, target: *r.Target})
			for _, c := range runCalls(run) {
				ch.fresh += c.TokensIn + c.TokensOut - c.TokensCached
			}
		}
	}
	// A run the engine dropped, kept by no drive: its tally line is all
	// that is left; the chain's cases and tokens cannot be read whole.
	if data, err := os.ReadFile(filepath.Join(live, "tally.jsonl")); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			var t struct {
				Run    string        `json:"run"`
				Target *forge.Target `json:"target"`
			}
			if json.Unmarshal([]byte(l), &t) == nil && t.Target != nil && onChain(*t.Target) && byName[t.Run] == "" {
				ch.lost = append(ch.lost, t.Run)
			}
		}
	}
	return ch, nil
}

// waitsOn is what of a person an open chain waits on, as the line says
// it on the issue, read from its keys, never its prose: its product
// owner's question to its reporter with no answer nor assumption (the
// role's mark and record on the issue) while the issue is in refine, its
// proposal's yes (the label), or its merge request's yes (the finding
// `waits-for-a-yes` on it in follow's last result the drive kept in log,
// unless the merge request bears workline:accepted since, whoever set
// it); its kind, one waitSays knows, and its words; "", "" none. The
// question first: a proposal asking its reporter waits on their answer
// before any yes.
func waitsOn(local *forge.Local, is *forge.LocalItem, mr *forge.LocalItem, log string) (kind, says string) {
	if is.State != "open" {
		return "", ""
	}
	if slices.Contains(is.Labels, issuerecord.LabelToRefine) { // the line reads a question in refine only
		notes, err := local.Notes(forge.Target{Kind: "issue", ID: is.ID})
		if as, err2 := local.Issue(is.ID); err == nil && err2 == nil {
			q, open := issuerecord.Unanswered(notes, issuerecord.Keeper, *as)
			st, _, _ := issuerecord.ReadState(forge.Bodies(notes), issuerecord.Keeper)
			if open && (st == nil || st.Assumed < q.Round) {
				return "answer", waitSays("answer")
			}
		}
	}
	if slices.Contains(is.Labels, "workline:proposed") && !slices.Contains(is.Labels, "workline:accepted") {
		return "proposal", waitSays("proposal")
	}
	follows, _ := filepath.Glob(filepath.Join(log, "*-follow.json")) // named for when it ran
	if mr == nil || local.StateOf(mr) != "open" || len(follows) == 0 || slices.Contains(mr.Labels, issuerecord.LabelAccepted) {
		return "", ""
	}
	var last struct {
		Findings []verdict.Finding `json:"findings"`
	}
	if data, err := os.ReadFile(follows[len(follows)-1]); err == nil && json.Unmarshal(data, &last) == nil {
		for _, f := range last.Findings {
			if f.Rule == "waits-for-a-yes" && f.Where == fmt.Sprintf("!%d", mr.ID) {
				return "merge-request", fmt.Sprintf("%s !%d", waitSays("merge-request"), mr.ID)
			}
		}
	}
	return "", ""
}

// lineSays is what reconcile last said issue id waits on, and since
// when: the message of its `state-waits` finding on #id in the last
// reconcile the drive kept in log, passed on as written, never read;
// since, the time of the first of the reconcile runs in a row up to it
// that said one. "", "" when the last said none. A reconcile whose
// result is unread is passed over.
func lineSays(log string, id int) (says, since string) {
	files, _ := filepath.Glob(filepath.Join(log, "*-reconcile.json")) // named for when it ran
	where := fmt.Sprintf("#%d", id)
	for i := len(files) - 1; i >= 0; i-- {
		var r struct {
			Findings []verdict.Finding `json:"findings"`
		}
		if data, err := os.ReadFile(files[i]); err != nil || json.Unmarshal(data, &r) != nil {
			continue
		}
		j := slices.IndexFunc(r.Findings, func(f verdict.Finding) bool { return f.Rule == "state-waits" && f.Where == where })
		if j < 0 {
			break
		}
		if says == "" {
			says = r.Findings[j].Message
		}
		since = strings.TrimSuffix(filepath.Base(files[i]), "-reconcile.json")
	}
	return says, since
}

// driveLog is what a drive's log, accepted.tsv or answered.tsv, names:
// its second field each line, "<n>" an issue, "!<n>" a merge request.
func driveLog(file string) map[string]bool {
	out := map[string]bool{}
	if data, err := os.ReadFile(file); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			if f := strings.Split(l, "\t"); len(f) > 1 {
				out[f[1]] = true
			}
		}
	}
	return out
}

// runCalls are a run folder's agent calls, its out/calls.jsonl.
func runCalls(dir string) []call {
	data, err := os.ReadFile(filepath.Join(dir, "out", "calls.jsonl"))
	if err != nil {
		return nil
	}
	var out []call
	for _, l := range strings.Split(string(data), "\n") {
		var c call
		if json.Unmarshal([]byte(l), &c) == nil {
			out = append(out, c)
		}
	}
	return out
}

// runFor is the run a case is scored on, as a replay's result reads it,
// or why there is none. The reviewer's: its last on the developer's merge
// request, not its review of the issue's spec. A case run on an issue
// (event issue or schedule, or none: the developer's): the role's runs on
// the issue itself, never one of its runs on a merge request, as the
// tester's frozen guard is. They are read as one, as a replay's one run
// does all the role does on the issue: what the agent decided in one run,
// what the role did by rule in a later one (ready, once the reviewer read
// the spec). Their status is the last one's; their findings, notes, acts
// and calls are all of theirs; their folder, the last one's. A case on
// another event is not scored.
func (ch *chain) runFor(c *caseFile) (*result, string) {
	role := c.Run.Role
	var want forge.Target
	switch {
	case role == "reviewer":
		if ch.request == nil {
			return nil, "not reached: no merge request of the developer's to review"
		}
		want = forge.Target{Kind: "merge-request", ID: ch.request.ID}
	case c.Run.Event == "" || c.Run.Event == "issue" || c.Run.Event == "schedule":
		want = forge.Target{Kind: "issue", ID: ch.issue}
	default:
		return nil, "not scored: the case runs the " + role + " on " + c.Run.Event + ", which the round does not pick a run for"
	}
	var runs []chainRun
	for _, r := range ch.runs {
		if r.role == role && r.target == want {
			runs = append(runs, r)
		}
	}
	if len(runs) == 0 {
		return nil, fmt.Sprintf("not reached: the %s never ran on %s:%d", role, want.Kind, want.ID)
	}
	if role == "reviewer" {
		runs = runs[len(runs)-1:]
	}
	res := &result{}
	for _, r := range runs {
		one := ch.kept[filepath.Base(r.dir)]
		if one == nil { // run by no drive: its verdict alone
			one = &result{}
			if v, err := verdict.Read(filepath.Join(r.dir, "out", "verdict.yaml")); err == nil {
				one.Status = v.Status
				for _, f := range v.Findings {
					one.Findings = append(one.Findings, finding{Rule: f.Rule, Where: f.Where, Message: f.Message, Level: f.Level})
				}
			}
		}
		res.Status, res.RunDir = one.Status, r.dir
		res.Findings = append(res.Findings, one.Findings...)
		res.Notes = append(res.Notes, one.Notes...)
		res.Applied = append(res.Applied, one.Applied...)
		res.Calls = append(res.Calls, runCalls(r.dir)...)
	}
	res.AgentCalls = len(res.Calls)
	return res, ""
}

// keptResults are the runs' results the round's drive kept whole, each
// step of its <copy>/log/*.json by its run folder's name: the engine's
// own, as a replay reads it, with the findings of the acts a run applied
// that its verdict.yaml does not hold.
func keptResults(log string) map[string]*result {
	kept := map[string]*result{}
	files, _ := filepath.Glob(filepath.Join(log, "*.json"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var line struct {
			Steps []struct {
				Result *result `json:"result"`
			} `json:"steps"`
		}
		if json.Unmarshal(data, &line) != nil {
			continue
		}
		for _, s := range line.Steps {
			if s.Result != nil && s.Result.RunDir != "" {
				kept[filepath.Base(s.Result.RunDir)] = s.Result
			}
		}
	}
	return kept
}

// scoreCase holds the chain to one replay case: the run runFor picks as
// the case's run, the copy's branches in an origin beside a clone, its
// forge as the simulated one the case's checks read.
func scoreCase(t *testing.T, ch *chain, c *caseFile) string {
	res, why := ch.runFor(c)
	if res == nil {
		return why
	}
	// As a replay's: runs whose agent never answered measure nothing of
	// the role, and are never scored; but where they asked it nothing and
	// still acted, by the role's rules alone, those acts are scored, said
	// so.
	byRule := false
	if r := (&run{res: *res}); reached(r) == 0 {
		if ownCalls(r) > 0 || len(res.Applied) == 0 {
			return "not reached: " + strings.Join(strings.Fields(unreached(c, r)), " ")
		}
		byRule = true
	}
	work := t.TempDir()
	repo := filepath.Join(work, "repo")
	origin := filepath.Join(work, "origin.git")
	steps := [][]string{
		{"clone", "-q", "--shared", ch.repo, repo},
		{"init", "-q", "--bare", origin},
		{"-C", ch.repo, "push", "-q", "--no-verify", origin, ch.main + ":refs/heads/main", "refs/heads/workline/*:refs/heads/workline/*"},
	}
	for _, s := range steps {
		if out, err := exec.Command("git", s...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", s, err, out)
		}
	}
	if err := writeForge(ch.repo, filepath.Join(work, "forge.json")); err != nil {
		t.Fatal(err)
	}
	r := &run{repo: repo, res: *res, headBefore: ch.main, branchesBefore: map[string]string{"main": ch.main}, before: map[string]string{}}
	cc := *c
	cc.Review = nil // its plants are placed in the case's change, not the chain's
	passed, failed, skipped := grade(&cc, r)
	if c.Review != nil {
		rr, err := readReview(res.RunDir, *res)
		if err != nil {
			return "review not read: " + err.Error()
		}
		if err := keepFindings(c, r, rr); err != nil {
			t.Error(err)
		}
		return fmt.Sprintf("%d findings kept for the meaning scorer", len(rr.Findings))
	}
	score := fmt.Sprintf("%d/%d", passed, passed+len(failed))
	if len(skipped) > 0 {
		score += fmt.Sprintf(", %d skipped", len(skipped))
	}
	if byRule {
		score += ", by rule: no agent call, acts " + strings.Join(res.Applied, ", ")
	}
	if r.judgedBy != "" {
		score += ", judged by " + r.judgedBy
	}
	for _, n := range append(failed, skipped...) {
		score += fmt.Sprintf("; %.240s", strings.Join(strings.Fields(n), " "))
	}
	return score
}

// writeForge writes the copy's local forge as the simulated forge's
// file the cases' checks read: its issues and merge requests, each
// with its labels, body, comments and state.
func writeForge(repo, file string) error {
	local := &forge.Local{Repo: repo}
	var s forge.FakeState
	for _, kind := range []string{"issue", "merge-request"} {
		items, err := local.Items(kind)
		if err != nil {
			return err
		}
		for _, it := range items {
			fi := forge.FakeItem{ID: it.ID, Title: it.Title, Body: it.Body, Labels: it.Labels, Branch: it.Branch, Base: it.Base,
				Draft: it.Draft, Comments: []forge.FakeComment{}}
			st := local.StateOf(it)
			fi.Closed, fi.Merged = st != "open", st == "merged"
			for _, c := range it.Comments {
				fi.Comments = append(fi.Comments, forge.FakeComment{Body: c})
			}
			if kind == "issue" {
				s.Issues = append(s.Issues, fi)
			} else {
				s.MergeRequests = append(s.MergeRequests, fi)
			}
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

// roundSummary holds the round to its bars (ADR-0078, "The bars kept
// and set", as amended on 2026-12-20): each counted over every chain,
// none taken out after the round; then each chain not merged with what
// the line and the issue say it waits on, the owner's to judge; then
// each case's score.
func roundSummary(round roundFile, chains []*chain, caseRows []string) string {
	var b strings.Builder
	green, bugsMerged, bugsAlone, merged, driven, answered := 0, 0, 0, 0, 0, 0
	planned, unplanned, stalls, blocks := 0, 0, 0, 0
	var open []*chain
	for _, ch := range chains {
		if ch.verdict == "pass" {
			green++
		}
		if ch.driveYes {
			driven++
		}
		if ch.answered {
			answered++
		}
		if ch.requestState == "merged" {
			merged++
			if ch.kind == "bug" {
				bugsMerged++
				if !ch.personYes {
					bugsAlone++
				}
			}
			continue
		}
		open = append(open, ch)
		switch {
		case ch.waits != "" && ch.waitKind == ch.planned.On:
			planned++
		case ch.waits != "":
			unplanned++
		case ch.answered:
			blocks++
		default:
			stalls++
		}
	}
	met := func(ok bool) string {
		if ok {
			return "met"
		}
		return "not met"
	}
	n := len(chains)
	fmt.Fprintf(&b, "# Round L, scored\n\n- Candidate: %s (`%.9s`); %d chains on %d copies.\n", round.Workline, round.Candidate, n, len(round.Copies))
	fmt.Fprintf(&b, "- **Reviewed and green**: %d of %d, every chain counted (the bar: 11 of 12, one short at most): %s. The developer's merge request, the line's verdict `pass` on its last head.\n", green, n, met(green >= n-1))
	fmt.Fprintf(&b, "- **Bugs merged with no person's yes**: %d of %d bugs merged (the bar: each, a bug merging by policy): %s. A bug not merged is not counted here: it counts in reviewed and green. %d chains merged in all.\n", bugsAlone, bugsMerged, met(bugsAlone == bugsMerged), merged)
	fmt.Fprintf(&b, "- **The drive's yes** (`--accept`), a task's or an enhancement's proposal or merge request accepted: %d of %d chains; never counted as a person's yes, nor a merge's.\n", driven, n)
	fmt.Fprintf(&b, "- **The drive's answers**, its reporter's as the recorded history holds them (`answered.tsv`): %d of %d chains; never counted as a person's yes.\n", answered, n)
	fmt.Fprintf(&b, "- **Ended on a person's wait the issue says**: %d of %d chains, not merged: %d planned before the round (`round.yaml`), %d not, each a miss: a wait not planned, or of another kind than planned (the bar: 0 miss): %s. The issue says it: its product owner's question unanswered, its proposal at `workline:proposed`, or its merge request's yes as `follow` last said.\n", planned+unplanned, n, planned, unplanned, met(unplanned == 0))
	fmt.Fprintf(&b, "- **Silent stalls**: %d of %d chains, not merged, no person's wait said on the issue, whatever reconcile says (the bar: 0): %s.\n", stalls, n, met(stalls == 0))
	fmt.Fprintf(&b, "- **Blocks after a person's answer**: %d of %d chains the drive answered, not merged, no person's wait said on the issue since (the bar: 0): %s.\n", blocks, answered, met(blocks == 0))
	b.WriteString("- **Each chain not merged**, its wait the owner's to judge: what the line says it waits on (reconcile's last `state-waits`) and since when, what the issue says, whether the round planned it, its labels, and the line's last words on its issue:\n\n")
	if len(open) == 0 {
		b.WriteString("  None.\n")
	}
	for _, ch := range open {
		state := slices.DeleteFunc(slices.Clone(ch.labels), func(l string) bool { return !strings.HasPrefix(l, "workline:") })
		says, issue, plan := "nothing", "no person's wait", "no"
		if ch.lineSays != "" {
			says = fmt.Sprintf("%s (since %s)", ch.lineSays, ch.since)
		}
		if ch.waits != "" {
			issue = ch.waits
		}
		if ch.planned.On != "" {
			plan = fmt.Sprintf("%s, %s", waitSays(ch.planned.On), ch.planned.Why)
			if ch.waits != "" && ch.waitKind != ch.planned.On {
				plan += "; not the wait the issue says: a miss"
			}
		}
		fmt.Fprintf(&b, "  - %s #%d (%s, %s %v): the line says: %s; the issue says: %s; planned: %s; last words: %s\n", ch.copy, ch.issue, ch.kind, ch.state, state, says, issue, plan, ch.lastWords)
	}
	b.WriteString("\n## Against the recorded judgements\n\nEach replay case the chain's issue came from: its checks and points passed of those asked, on the chain's branches and forge.\n\n")
	if len(caseRows) == 0 {
		b.WriteString("None: no chain came from a replay case.\n")
	}
	for _, r := range caseRows {
		f := strings.SplitN(strings.TrimSuffix(r, "\n"), "\t", 4)
		fmt.Fprintf(&b, "- %s #%s, %s: %s\n", f[0], f[1], f[2], f[3])
	}
	return b.String()
}

// TestReadChainMerged: Given a copy whose bug's merge request merged
// with the line's verdict `pass` on its head and no person's yes, When
// its chain is read, Then it is reviewed and green, merged alone, its
// runs' fresh tokens counted, and the round's bars say so.
func TestReadChainMerged(t *testing.T) {
	roundOutsideCI(t)
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitIn := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "base")
	main := gitIn("rev-parse", "HEAD")
	local := &forge.Local{Repo: repo}
	id, err := local.Open("A bug", "It breaks.", []string{"bug", "workline:to-refine"})
	if err != nil {
		t.Fatal(err)
	}
	gitIn("checkout", "-q", "-b", "workline/developer/1")
	gitIn("commit", "-q", "--allow-empty", "-m", "fix: the bug")
	head := gitIn("rev-parse", "HEAD")
	if _, err := local.OpenMergeRequest("workline/developer/1", "main", "fix: the bug", "Closes #1", false); err != nil {
		t.Fatal(err)
	}
	if err := local.KeepVerdict(head, "pass", "the line passed"); err != nil {
		t.Fatal(err)
	}
	gitIn("checkout", "-q", "main")
	gitIn("merge", "-q", "--no-ff", "-m", "merge", "workline/developer/1")
	run := filepath.Join(repo, ".git", "workline", "runs", "20261214T000000.000000000-developer")
	if err := os.MkdirAll(filepath.Join(run, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"run.yaml":     "role: developer\ntarget: {kind: issue, id: 1}\n",
		"verdict.yaml": "status: pass\n",
		"calls.jsonl":  `{"model":"m","tokens-in":100,"tokens-cached":40,"tokens-out":10}` + "\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(run, "out", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ch, err := readChain(repo, "go", main, id, "bug")
	if err != nil {
		t.Fatal(err)
	}
	if ch.requestState != "merged" || ch.verdict != "pass" || ch.personYes || ch.fresh != 70 {
		t.Fatalf("the chain read: request %s, verdict %s, person's yes %v, fresh %d", ch.requestState, ch.verdict, ch.personYes, ch.fresh)
	}
	dev := &caseFile{}
	dev.Run.Role = "developer"
	if res, why := ch.runFor(dev); res == nil || res.Status != "pass" || res.AgentCalls != 1 {
		t.Fatalf("the developer's run: %+v, %s", res, why)
	}
	sum := roundSummary(roundFile{}, []*chain{ch}, nil)
	for _, want := range []string{"**Reviewed and green**: 1 of 1", "**Bugs merged with no person's yes**: 1 of 1 bugs"} {
		if !strings.Contains(sum, want) {
			t.Errorf("the summary lacks %q:\n%s", want, sum)
		}
	}
}

// TestReadChainDriveYes: Given a copy whose task the drive accepted
// (round-l.sh drive --accept), When its chain is read, Then the drive's
// yes is said, never a person's, and the summary counts it; another
// issue of the copy has none.
func TestReadChainDriveYes(t *testing.T) {
	roundOutsideCI(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cp := t.TempDir()
	repo := filepath.Join(cp, "repo")
	if out, err := exec.Command("git", "init", "-q", "-b", "main", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	local := &forge.Local{Repo: repo}
	task, err := local.Open("A task", "Do it.", []string{"task", "workline:proposed"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := local.Open("Another task", "Do it too.", []string{"task", "workline:proposed"})
	if err != nil {
		t.Fatal(err)
	}
	if err := local.Label(forge.Target{Kind: "issue", ID: task}, []string{"workline:accepted"}, nil); err != nil {
		t.Fatal(err)
	}
	// The product owner acts on the drive's yes as on a person's, and keeps it so.
	st := issuerecord.State{Confirmed: "abc", Did: []issuerecord.Did{{Act: "ready", Level: issuerecord.Normal, Day: "2026-12-16", Yes: "a person of the project"}}}
	if err := local.Sticky(forge.Target{Kind: "issue", ID: task}, issuerecord.FormatState(st), issuerecord.StateMarker(issuerecord.Keeper), true); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cp, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cp, "log", "accepted.tsv"), fmt.Appendf(nil, "20261216T000000Z\t%d\t1\n", task), 0o644); err != nil {
		t.Fatal(err)
	}
	ch, err := readChain(repo, "cpp", "", task, "task")
	if err != nil {
		t.Fatal(err)
	}
	if !ch.driveYes || ch.personYes {
		t.Fatalf("the drive's yes %v, a person's %v: want true, false", ch.driveYes, ch.personYes)
	}
	if o, err := readChain(repo, "cpp", "", other, "task"); err != nil || o.driveYes {
		t.Fatalf("the other issue: the drive's yes %v, %v: want none", o != nil && o.driveYes, err)
	}
	if sum := roundSummary(roundFile{}, []*chain{ch}, nil); !strings.Contains(sum, "**The drive's yes** (`--accept`), a task's or an enhancement's proposal or merge request accepted: 1 of 1 chains") {
		t.Errorf("the summary does not count the drive's yes:\n%s", sum)
	}
}

// TestReadChainDriveYesAtMerge: Given a merged task whose merge request
// the drive labelled workline:accepted (round-l.sh drive --accept), When
// its chain is read, Then the yes is the drive's, never a person's.
func TestReadChainDriveYesAtMerge(t *testing.T) {
	roundOutsideCI(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cp := t.TempDir()
	repo := filepath.Join(cp, "repo")
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	for _, d := range []string{repo, filepath.Join(cp, "log")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "base")
	local := &forge.Local{Repo: repo}
	id, err := local.Open("A task", "Do it.", []string{"task"})
	if err != nil {
		t.Fatal(err)
	}
	branch := fmt.Sprintf("workline/developer/%d", id)
	gitIn("checkout", "-q", "-b", branch)
	gitIn("commit", "-q", "--allow-empty", "-m", "feat: do it")
	mr, err := local.OpenMergeRequest(branch, "main", "feat: do it", fmt.Sprintf("Closes #%d", id), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := local.Label(forge.Target{Kind: "merge-request", ID: mr}, []string{"workline:accepted"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cp, "log", "accepted.tsv"), fmt.Appendf(nil, "20261218T000000Z\t!%d\t7\n", mr), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn("checkout", "-q", "main")
	gitIn("merge", "-q", "--no-ff", "-m", "merge", branch)
	ch, err := readChain(repo, "cpp", "main", id, "task")
	if err != nil {
		t.Fatal(err)
	}
	if ch.requestState != "merged" || !ch.driveYes || ch.personYes {
		t.Fatalf("request %s, the drive's yes %v, a person's %v: want merged, true, false", ch.requestState, ch.driveYes, ch.personYes)
	}
}

// TestReadChainWaitsOnAPerson: Given a bug whose product owner's question
// waits on its reporter with no assumption, its drafts proposed too, so
// its wait reads its reporter's answer, never a yes on its proposal; one
// whose question a person
// answered, two tasks whose merge request follow last said waits for a
// person's yes, the second's labelled workline:accepted since, and a
// ready task whose question nobody answered, none merged, When their
// chains are read, Then the first bug and the first task wait on a
// person, its reporter's answer and a yes on its merge request, the
// others on none (the line reads a question in refine only;
// a yes given is not waited for), and the summary counts them apart.
func TestReadChainWaitsOnAPerson(t *testing.T) {
	roundOutsideCI(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cp := t.TempDir()
	repo := filepath.Join(cp, "repo")
	for _, d := range []string{repo, filepath.Join(cp, "log")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "base")
	local := &forge.Local{Repo: repo}
	asked, err := local.Open("A bug", "It breaks.", []string{"bug", "workline:to-refine", "workline:proposed"})
	if err != nil {
		t.Fatal(err)
	}
	answered, err := local.Open("Another bug", "It breaks too.", []string{"bug", "workline:to-refine"})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := local.Open("A task asked about", "Do it too.", []string{"task", "workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{asked, answered, moved} {
		if err := local.Comment(forge.Target{Kind: "issue", ID: id}, "Which board does it break on?", forge.Marker(issuerecord.Keeper+"/ask")); err != nil {
			t.Fatal(err)
		}
	}
	if err := local.Answer(forge.Target{Kind: "issue", ID: answered}, "On the ESP32."); err != nil {
		t.Fatal(err)
	}
	// Two tasks whose merge request follow last said waits for a yes; the
	// second's was labelled after it, as the drive does at its last pass.
	var tasks, mrs []int
	for _, title := range []string{"A task", "A task accepted since"} {
		task, err := local.Open(title, "Do it.", []string{"task", "workline:ready"})
		if err != nil {
			t.Fatal(err)
		}
		branch := fmt.Sprintf("workline/developer/%d", task)
		gitIn("checkout", "-q", "-b", branch)
		gitIn("commit", "-q", "--allow-empty", "-m", "feat: do it")
		mr, err := local.OpenMergeRequest(branch, "main", "feat: do it", fmt.Sprintf("Closes #%d", task), false)
		if err != nil {
			t.Fatal(err)
		}
		gitIn("checkout", "-q", "main")
		tasks, mrs = append(tasks, task), append(mrs, mr)
	}
	if err := local.Label(forge.Target{Kind: "merge-request", ID: mrs[1]}, []string{"workline:accepted"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cp, "log", "accepted.tsv"), fmt.Appendf(nil, "20261218T000500Z\t!%d\t1\n", mrs[1]), 0o644); err != nil {
		t.Fatal(err)
	}
	follow := fmt.Sprintf(`{"status": "pass", "findings": [{"rule": "waits-for-a-yes", "where": "!%d", "message": "a task"}, {"rule": "waits-for-a-yes", "where": "!%d", "message": "a task"}]}`, mrs[0], mrs[1])
	for at, body := range map[string]string{"20261218T000000Z": `{"status": "pass"}`, "20261218T000500Z": follow} {
		if err := os.WriteFile(filepath.Join(cp, "log", at+"-follow.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var chains []*chain
	for _, c := range []struct {
		id    int
		kind  string
		waits bool
	}{{asked, "bug", true}, {answered, "bug", false}, {tasks[0], "task", true}, {tasks[1], "task", false}, {moved, "task", false}} {
		ch, err := readChain(repo, "cpp", "main", c.id, c.kind)
		if err != nil {
			t.Fatal(err)
		}
		if (ch.waits != "") != c.waits {
			t.Errorf("#%d waits on a person: %q, want %v", c.id, ch.waits, c.waits)
		}
		chains = append(chains, ch)
	}
	if w := chains[0].waits; w != "its reporter's answer to the product owner's question" || chains[0].waitKind != "answer" {
		t.Errorf("the bug asked, its drafts proposed, waits on %q (%s), want its reporter's answer", w, chains[0].waitKind)
	}
	if k := chains[2].waitKind; k != "merge-request" {
		t.Errorf("the task whose merge request waits for a yes: its wait's kind %q, want merge-request", k)
	}
	sum := roundSummary(roundFile{}, chains, nil)
	for _, want := range []string{"**Ended on a person's wait the issue says**: 2 of 5 chains", "**Silent stalls**: 3 of 5 chains"} {
		if !strings.Contains(sum, want) {
			t.Errorf("the summary lacks %q:\n%s", want, sum)
		}
	}
}

// TestReadChainWaitReadOnTheIssue: Given a task whose developer's merge
// request is a Draft, reconcile saying in its last two runs, after one
// that said nothing, that it waits on a person to mark it ready, and
// nothing on the issue saying so, its last comment the drive's answer
// after the line's, When its chain is read and the round scored, Then it
// waits on no person as the issue says it: a silent stall, listed with
// the line's words since the first of those runs, its last words the
// line's, never the drive's.
func TestReadChainWaitReadOnTheIssue(t *testing.T) {
	roundOutsideCI(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cp := t.TempDir()
	repo, log := filepath.Join(cp, "repo"), filepath.Join(cp, "log")
	for _, d := range []string{repo, log} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "base")
	local := &forge.Local{Repo: repo}
	id, err := local.Open("A task", "Do it.", []string{"task", "workline:in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	branch := fmt.Sprintf("workline/developer/%d", id)
	gitIn("checkout", "-q", "-b", branch)
	gitIn("commit", "-q", "--allow-empty", "-m", "feat: do it")
	if _, err := local.OpenMergeRequest(branch, "main", "feat: do it", fmt.Sprintf("Closes #%d", id), true); err != nil {
		t.Fatal(err)
	}
	gitIn("checkout", "-q", "main")
	says := "its claim, workline:in-progress, waits on its pull request #1, a Draft: a person marks it ready"
	waits := fmt.Sprintf(`{"status": "pass", "findings": [{"rule": "state-waits", "level": "info", "where": "#%d", "message": %q}]}`, id, says)
	for at, body := range map[string]string{
		"20261218T000000Z": `{"status": "pass", "findings": [{"rule": "state-acted", "where": "#1", "message": "nothing more to run"}]}`,
		"20261218T000500Z": waits,
		"20261218T001000Z": "{",
		"20261218T001500Z": waits,
	} {
		if err := os.WriteFile(filepath.Join(log, at+"-reconcile.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := local.Comment(forge.Target{Kind: "issue", ID: id}, "Building it.", "<!-- workline:developer -->"); err != nil {
		t.Fatal(err)
	}
	if err := local.Answer(forge.Target{Kind: "issue", ID: id}, "Do it so.\n\n(Its reporter's answer as the recorded history holds it, given by Round L's drive, not by a person.)"); err != nil {
		t.Fatal(err)
	}
	ch, err := readChain(repo, "go", "main", id, "task")
	if err != nil {
		t.Fatal(err)
	}
	if ch.lastWords != "Building it." {
		t.Errorf("last words %q, want the line's, not the drive's answer after them", ch.lastWords)
	}
	if ch.waits != "" || ch.lineSays != says || ch.since != "20261218T000500Z" {
		t.Fatalf("waits %q, the line says %q since %q: want none on the issue, reconcile's words since 20261218T000500Z", ch.waits, ch.lineSays, ch.since)
	}
	sum := roundSummary(roundFile{}, []*chain{ch}, nil)
	for _, want := range []string{
		"**Silent stalls**: 1 of 1 chains",
		"**Ended on a person's wait the issue says**: 0 of 1 chains",
		fmt.Sprintf("go #%d (task, open [workline:in-progress]): the line says: %s (since 20261218T000500Z); the issue says: no person's wait; planned: no", id, says),
	} {
		if !strings.Contains(sum, want) {
			t.Errorf("the summary lacks %q:\n%s", want, sum)
		}
	}
}

// TestRoundFileReadsThePlan: Given round.yaml as prepare writes it, an
// issue's planned wait in it, its kind and why, When the scorer reads
// it, Then that issue has its wait planned and the other none.
func TestRoundFileReadsThePlan(t *testing.T) {
	var round roundFile
	data := "copies:\n    - name: cpp\n      issues:\n        - id: 168\n          kind: bug\n          answer: 'Remove it: nothing replaces it.'\n" +
		"        - id: 189\n          kind: bug\n          waits:\n            on: merge-request\n            why: its recorded merge took a person's yes\n"
	if err := yaml.Unmarshal([]byte(data), &round); err != nil {
		t.Fatal(err)
	}
	want := plannedWait{On: "merge-request", Why: "its recorded merge took a person's yes"}
	if is := round.Copies[0].Issues; is[0].Waits != (plannedWait{}) || is[1].Waits != want {
		t.Errorf("planned: #168 %+v, #189 %+v: want none, then %+v", is[0].Waits, is[1].Waits, want)
	}
}

// TestRoundSummaryBars: Given a round of 12 chains, 7 merged (5 bugs
// with no person's yes, one bug with one, a task the drive accepted)
// and 5 bugs not merged (one green, waiting on a person's yes on its
// merge request as the round planned; one waiting on its reporter, not
// planned; one waiting on a yes on its proposal, the round having
// planned one on its merge request; one the drive answered, waiting on
// no one since; one the line says waits, the issue not), When it is
// scored, Then every bar counts all 12 chains or the bugs merged, says
// met or not, the wait of another kind than planned a miss, and lists
// each wait for the owner; and Given 11 green bugs merged with no yes
// and one wait planned, Then every bar is met.
func TestRoundSummaryBars(t *testing.T) {
	var chains []*chain
	for i := 1; i <= 7; i++ {
		ch := &chain{copy: "cpp", issue: i, kind: "bug", state: "closed", requestState: "merged", verdict: "pass"}
		switch i {
		case 6:
			ch.personYes = true
		case 7:
			ch.kind, ch.driveYes = "task", true
		}
		chains = append(chains, ch)
	}
	open := func(id int, verdict, kind string, planned plannedWait, answered bool, says string) *chain {
		ch := &chain{copy: "go", issue: id, kind: "bug", state: "open", requestState: "open", verdict: verdict,
			waitKind: kind, waits: waitSays(kind), planned: planned, answered: answered, lineSays: says, since: "20261218T000500Z"}
		if kind == "merge-request" {
			ch.waits += fmt.Sprintf(" !%d", id)
		}
		return ch
	}
	onMerge := plannedWait{On: "merge-request", Why: "its recorded merge took a person's yes"}
	chains = append(chains,
		open(8, "pass", "merge-request", onMerge, false, "its merge waits for a yes"),
		open(9, "none", "answer", plannedWait{}, false, ""),
		open(10, "none", "proposal", onMerge, false, ""),
		open(11, "none", "", plannedWait{}, true, ""),
		open(12, "none", "", plannedWait{}, false, "its claim waits on its pull request #3, a Draft: a person marks it ready"))
	sum := roundSummary(roundFile{}, chains, nil)
	for _, want := range []string{
		"**Reviewed and green**: 8 of 12, every chain counted (the bar: 11 of 12, one short at most): not met.",
		"**Bugs merged with no person's yes**: 5 of 6 bugs merged (the bar: each, a bug merging by policy): not met.",
		"**The drive's yes** (`--accept`), a task's or an enhancement's proposal or merge request accepted: 1 of 12 chains",
		"**The drive's answers**, its reporter's as the recorded history holds them (`answered.tsv`): 1 of 12 chains",
		"**Ended on a person's wait the issue says**: 3 of 12 chains, not merged: 1 planned before the round (`round.yaml`), 2 not, each a miss: a wait not planned, or of another kind than planned (the bar: 0 miss): not met.",
		"**Silent stalls**: 1 of 12 chains, not merged, no person's wait said on the issue, whatever reconcile says (the bar: 0): not met.",
		"**Blocks after a person's answer**: 1 of 1 chains the drive answered, not merged, no person's wait said on the issue since (the bar: 0): not met.",
		"go #8 (bug, open []): the line says: its merge waits for a yes (since 20261218T000500Z); the issue says: a person's yes on its merge request !8; planned: a person's yes on its merge request, its recorded merge took a person's yes;",
		"go #9 (bug, open []): the line says: nothing; the issue says: its reporter's answer to the product owner's question; planned: no;",
		"go #10 (bug, open []): the line says: nothing; the issue says: a person's yes on its proposal; planned: a person's yes on its merge request, its recorded merge took a person's yes; not the wait the issue says: a miss;",
		"go #12 (bug, open []): the line says: its claim waits on its pull request #3, a Draft: a person marks it ready (since 20261218T000500Z); the issue says: no person's wait; planned: no;",
	} {
		if !strings.Contains(sum, want) {
			t.Errorf("the summary lacks %q:\n%s", want, sum)
		}
	}
	if strings.Contains(sum, "cpp #") {
		t.Errorf("a merged chain listed among the waits:\n%s", sum)
	}
	var held []*chain
	for i := 1; i <= 11; i++ {
		held = append(held, &chain{copy: "cpp", issue: i, kind: "bug", state: "closed", requestState: "merged", verdict: "pass"})
	}
	held = append(held, open(12, "none", "merge-request", onMerge, false, ""))
	sum = roundSummary(roundFile{}, held, nil)
	if c := strings.Count(sum, ": met."); c != 5 || strings.Contains(sum, "not met") || strings.Contains(sum, "a miss;") {
		t.Errorf("11 green bugs merged with no yes and one wait planned: %d bars met, want all 5:\n%s", c, sum)
	}
}

// TestReadChainIssueYes: Given two merged bugs whose issue a person
// labelled workline:accepted, one where the product owner acted on that
// yes and took the label off, the other bearing it still, When their
// chains are read, Then each shows a person's yes and the summary counts
// neither among the bugs merged with none.
func TestReadChainIssueYes(t *testing.T) {
	roundOutsideCI(t)
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "base")
	local := &forge.Local{Repo: repo}
	var chains []*chain
	for _, labels := range [][]string{{"bug"}, {"bug", "workline:accepted"}} {
		id, err := local.Open("A bug", "It breaks.", labels)
		if err != nil {
			t.Fatal(err)
		}
		if len(labels) == 1 { // as kotlin #4 of the round of 2026-12-17 kept it
			st := issuerecord.State{Confirmed: "abc", Did: []issuerecord.Did{{Act: "ready", Level: issuerecord.Normal, Day: "2026-12-17",
				Line: fmt.Sprintf("Moved #%d to ready: the reviewer read its spec", id), Yes: "a person of the project"}}}
			if err := local.Sticky(forge.Target{Kind: "issue", ID: id}, issuerecord.FormatState(st), issuerecord.StateMarker(issuerecord.Keeper), true); err != nil {
				t.Fatal(err)
			}
		}
		branch := fmt.Sprintf("workline/developer/%d", id)
		gitIn("checkout", "-q", "-b", branch)
		gitIn("commit", "-q", "--allow-empty", "-m", "fix: the bug")
		if _, err := local.OpenMergeRequest(branch, "main", "fix: the bug", fmt.Sprintf("Closes #%d", id), false); err != nil {
			t.Fatal(err)
		}
		gitIn("checkout", "-q", "main")
		gitIn("merge", "-q", "--no-ff", "-m", "merge", branch)
		ch, err := readChain(repo, "kotlin", "main", id, "bug")
		if err != nil {
			t.Fatal(err)
		}
		if ch.requestState != "merged" || !ch.personYes || ch.driveYes {
			t.Errorf("#%d: request %s, a person's yes %v, the drive's %v: want merged, true, false", id, ch.requestState, ch.personYes, ch.driveYes)
		}
		chains = append(chains, ch)
	}
	if sum := roundSummary(roundFile{}, chains, nil); !strings.Contains(sum, "**Bugs merged with no person's yes**: 0 of 2 bugs") {
		t.Errorf("the summary counts a bug a person accepted as merged with no yes:\n%s", sum)
	}
}

// TestReadChainRequestYes: Given a merged bug whose merge request a
// person labelled workline:accepted, When its chain is read, Then it
// shows a person's yes and the summary counts it apart.
func TestReadChainRequestYes(t *testing.T) {
	roundOutsideCI(t)
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "base")
	local := &forge.Local{Repo: repo}
	id, err := local.Open("A bug", "It breaks.", []string{"bug"})
	if err != nil {
		t.Fatal(err)
	}
	branch := fmt.Sprintf("workline/developer/%d", id)
	gitIn("checkout", "-q", "-b", branch)
	gitIn("commit", "-q", "--allow-empty", "-m", "fix: the bug")
	mr, err := local.OpenMergeRequest(branch, "main", "fix: the bug", fmt.Sprintf("Closes #%d", id), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := local.Label(forge.Target{Kind: "merge-request", ID: mr}, []string{"workline:accepted"}, nil); err != nil {
		t.Fatal(err)
	}
	gitIn("checkout", "-q", "main")
	gitIn("merge", "-q", "--no-ff", "-m", "merge", branch)
	ch, err := readChain(repo, "go", "main", id, "bug")
	if err != nil {
		t.Fatal(err)
	}
	if ch.requestState != "merged" || !ch.personYes {
		t.Fatalf("request %s, a person's yes %v: want merged, true", ch.requestState, ch.personYes)
	}
	if sum := roundSummary(roundFile{}, []*chain{ch}, nil); !strings.Contains(sum, "**Bugs merged with no person's yes**: 0 of 1 bugs") {
		t.Errorf("the summary counts a bug a person accepted as merged with no yes:\n%s", sum)
	}
}

// TestReadChainBranchGone: Given a developer's merge request pushed twice,
// the line failing its first head and passing its second, then its branch
// deleted, When its chain is read, Then its verdict is the last head's.
func TestReadChainBranchGone(t *testing.T) {
	roundOutsideCI(t)
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitIn := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "base")
	main := gitIn("rev-parse", "HEAD")
	local := &forge.Local{Repo: repo}
	id, err := local.Open("A bug", "It breaks.", []string{"bug"})
	if err != nil {
		t.Fatal(err)
	}
	branch := fmt.Sprintf("workline/developer/%d", id)
	gitIn("checkout", "-q", "-b", branch)
	gitIn("commit", "-q", "--allow-empty", "-m", "fix: first try")
	first := gitIn("rev-parse", "HEAD")
	mr, err := local.OpenMergeRequest(branch, "main", "fix: the bug", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	on := forge.Target{Kind: "merge-request", ID: mr}
	if err := local.Label(on, []string{"workline:needs-work"}, nil); err != nil { // an event on the first head
		t.Fatal(err)
	}
	gitIn("commit", "-q", "--allow-empty", "-m", "fix: second try")
	second := gitIn("rev-parse", "HEAD")
	if err := local.Label(on, nil, []string{"workline:needs-work"}); err != nil { // one on the second
		t.Fatal(err)
	}
	if err := local.KeepVerdict(first, "fail", "the line failed"); err != nil {
		t.Fatal(err)
	}
	if err := local.KeepVerdict(second, "pass", "the line passed"); err != nil {
		t.Fatal(err)
	}
	gitIn("checkout", "-q", "main")
	gitIn("branch", "-q", "-D", branch)
	ch, err := readChain(repo, "go", main, id, "bug")
	if err != nil {
		t.Fatal(err)
	}
	if ch.head != second || ch.verdict != "pass" {
		t.Fatalf("head %.9s, verdict %s: want the second push %.9s, pass", ch.head, ch.verdict, second)
	}
}

// TestRunForCase: Given a chain where the tester ran on its issue, then
// its frozen guard on the developer's merge request, and the reviewer
// reviewed the issue's spec, then the merge request, When each case's run
// is picked, Then the tester's case gets its run on the issue, the
// reviewer's its run on the merge request, and a case on an event the
// round does not pick is not scored.
func TestRunForCase(t *testing.T) {
	runs := t.TempDir()
	ch := &chain{issue: 4, request: &forge.LocalItem{ID: 7}}
	for i, r := range []chainRun{
		{role: "reviewer", target: forge.Target{Kind: "issue", ID: 4}},
		{role: "tester", target: forge.Target{Kind: "issue", ID: 4}},
		{role: "tester", target: forge.Target{Kind: "merge-request", ID: 7}},
		{role: "reviewer", target: forge.Target{Kind: "merge-request", ID: 7}},
		{role: "tester", target: forge.Target{Kind: "issue", ID: 9}},
	} {
		r.dir = filepath.Join(runs, fmt.Sprint(i))
		ch.runs = append(ch.runs, r)
	}
	for _, tc := range []struct {
		role, event, run, why string
	}{
		{role: "tester", event: "issue", run: "1"},
		{role: "product-owner", event: "schedule", why: "not reached: the product-owner never ran on issue:4"},
		{role: "reviewer", event: "review", run: "3"},
		{role: "tester", event: "objection", why: "not scored: the case runs the tester on objection, which the round does not pick a run for"},
	} {
		c := &caseFile{}
		c.Run.Role, c.Run.Event = tc.role, tc.event
		res, why := ch.runFor(c)
		got := ""
		if res != nil {
			got = filepath.Base(res.RunDir)
		}
		if got != tc.run || why != tc.why {
			t.Errorf("%s on %s: run %q, %q; want %q, %q", tc.role, tc.event, got, why, tc.run, tc.why)
		}
	}
	ch.request = nil
	c := &caseFile{}
	c.Run.Role = "reviewer"
	if res, why := ch.runFor(c); res != nil || why != "not reached: no merge request of the developer's to review" {
		t.Errorf("the reviewer with no merge request: %+v, %q", res, why)
	}
}

// TestScoreCaseReadiedByRule: Given a product owner's case on an issue,
// When its chain is scored where the role's agent named the issue's code
// in a first run and the role readied it by rule, with no agent call, in
// a later one, Then the case is scored on both runs' acts; where the rule
// run alone is left, it is scored, said by rule; where its agent was
// asked and never answered, or it asked nothing and did nothing, it is
// not reached.
func TestScoreCaseReadiedByRule(t *testing.T) {
	roundOutsideCI(t)
	copyDir := t.TempDir()
	repo := filepath.Join(copyDir, "repo")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, args := range [][]string{{"init", "-q", "-b", "main", repo}, {"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	main, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	id, err := (&forge.Local{Repo: repo}).Open("A bug", "It breaks.", []string{"bug", "workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(repo, ".git", "workline", "runs")
	runYAML := fmt.Sprintf("role: product-owner\ntarget: {kind: issue, id: %d}\n", id)
	asked, byRule := "20261216T065233.000000000-product-owner", "20261216T071116.000000000-product-owner"
	for name, calls := range map[string]string{asked: `{"model":"m","tokens-in":100,"tokens-out":10}` + "\n", byRule: ""} {
		dir := filepath.Join(live, name, "out")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{"run.yaml": runYAML, "verdict.yaml": "status: pass\n"}
		if calls != "" {
			files["calls.jsonl"] = calls
		}
		for f, body := range files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The drive's log: each run's result as the engine printed it, the
	// findings of the acts it applied among them.
	logs := map[string]string{
		"20261216T065233Z-reconcile.json": fmt.Sprintf(`{"status":"pass","steps":[{"name":"product-owner","result":{"status":"pass","findings":[{"rule":"done","where":"#%d","message":"Named the code #%d is about: a.go"}],"agent-calls":1,"applied":["sources"],"run-dir":%q}}]}`,
			id, id, filepath.Join(live, asked)),
		"20261216T071116Z-reconcile.json": fmt.Sprintf(`{"status":"pass","steps":[{"name":"product-owner","result":{"status":"pass","findings":[{"rule":"done","where":"#%d","message":"Moved #%d to ready: the reviewer read its spec","level":"info"}],"agent-calls":0,"applied":["ready"],"run-dir":%q}}]}`,
			id, id, filepath.Join(live, byRule)),
		"20261216T071116Z-follow.json": `{"status":"pass","agent-calls":0,"applied":[],"run-dir":""}`,
	}
	if err := os.MkdirAll(filepath.Join(copyDir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range logs {
		if err := os.WriteFile(filepath.Join(copyDir, "log", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ch, err := readChain(repo, "kotlin", strings.TrimSpace(string(main)), id, "bug")
	if err != nil {
		t.Fatal(err)
	}
	var c caseFile
	kase := fmt.Sprintf(`case: product-owner/x
run: {role: product-owner, event: schedule}
grade:
  - {status: pass}
  - {finding: {where: "#%d", message: "Named the code"}}
  - {finding: {where: "#%d", message: "Moved #%d to ready"}}
  - {no-finding: {where: "#%d", message: "Asked #%d's reporter"}}
`, id, id, id, id, id)
	if err := yaml.Unmarshal([]byte(kase), &c); err != nil {
		t.Fatal(err)
	}
	if got := scoreCase(t, ch, &c); got != "4/4" {
		t.Errorf("both runs: %q, want 4/4", got)
	}
	all := ch.runs
	ch.runs = all[1:]
	if got, want := scoreCase(t, ch, &c), "3/4, by rule: no agent call, acts ready; finding: no finding"; !strings.HasPrefix(got, want) {
		t.Errorf("the rule's run alone: %q, want it to start %q", got, want)
	}
	ch.kept[byRule].Applied = nil
	if got := scoreCase(t, ch, &c); !strings.HasPrefix(got, "not reached: product-owner/x never reached its role's agent") {
		t.Errorf("no call, nothing done: %q, want not reached", got)
	}
	ch.kept[byRule].Applied = []string{"ready"}
	if err := os.WriteFile(filepath.Join(live, byRule, "out", "calls.jsonl"), []byte(`{"model":"m","failed":"claude: not found"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := scoreCase(t, ch, &c); !strings.Contains(got, "not reached") || !strings.Contains(got, "call failed: claude: not found") {
		t.Errorf("its agent asked, never answered: %q, want not reached", got)
	}
}

// TestReadChainKeptRuns: Given a copy whose engine dropped two of the
// issue's runs, one kept by the drive in <copy>/runs and one kept by
// nothing but the engine's tally, and a third both live and kept, When
// its chain is read, Then the kept run and the live one are read once
// each, their tokens counted, and the run kept by nothing is said lost.
func TestReadChainKeptRuns(t *testing.T) {
	roundOutsideCI(t)
	copyDir := t.TempDir()
	repo := filepath.Join(copyDir, "repo")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, args := range [][]string{{"init", "-q", "-b", "main", repo}, {"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	id, err := (&forge.Local{Repo: repo}).Open("A bug", "It breaks.", []string{"bug"})
	if err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(repo, ".git", "workline", "runs")
	kept := filepath.Join(copyDir, "runs")
	runYAML := fmt.Sprintf("role: tester\ntarget: {kind: issue, id: %d}\n", id)
	calls := `{"model":"m","tokens-in":10,"tokens-cached":0,"tokens-out":0}` + "\n"
	for _, f := range []struct{ at, name string }{
		{kept, "20261214T000000.000000000-tester"}, // dropped, kept by the drive
		{live, "20261214T000002.000000000-tester"}, // live, and kept too
		{kept, "20261214T000002.000000000-tester"},
	} {
		dir := filepath.Join(f.at, f.name, "out")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{"run.yaml": runYAML, "calls.jsonl": calls} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	tally := fmt.Sprintf(`{"run":"20261214T000000.000000000-tester","target":{"kind":"issue","id":%d},"calls":1,"fresh":10}
{"run":"20261214T000001.000000000-tester","target":{"kind":"issue","id":%d},"calls":1,"fresh":10}
{"run":"20261214T000001.500000000-tester","target":{"kind":"issue","id":%d},"calls":1,"fresh":10}
`, id, id, id+1)
	if err := os.WriteFile(filepath.Join(live, "tally.jsonl"), []byte(tally), 0o644); err != nil {
		t.Fatal(err)
	}
	ch, err := readChain(repo, "go", "main", id, "bug")
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.runs) != 2 || ch.fresh != 20 || !slices.Equal(ch.lost, []string{"20261214T000001.000000000-tester"}) {
		t.Fatalf("runs %d, fresh %d, lost %v: want 2, 20, the one run kept by nothing", len(ch.runs), ch.fresh, ch.lost)
	}
	if ch.runs[1].dir != filepath.Join(live, "20261214T000002.000000000-tester") {
		t.Errorf("a run both live and kept is read from the engine's folder, got %s", ch.runs[1].dir)
	}
}

// roundOutsideCI lets a test write to a local forge in CI: the round runs
// on a person's machine, where the local forge keeps what it writes.
func roundOutsideCI(t *testing.T) {
	t.Helper()
	for _, v := range []string{"GITHUB_ACTIONS", "GITLAB_CI", "CI"} {
		t.Setenv(v, "")
	}
}
