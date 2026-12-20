// Round prepares Round L (ADR-0078, decision 11): each copy of
// copies.yaml cloned at its commit, a bare origin beside it, the line on
// the local forge, its issues opened as the person opened them, the
// candidate's engine checked on it. Nothing is pushed anywhere but the
// bare origin. round.yaml, in the round's folder, records it for the
// chain scorer (tests/evaluation/round_test.go).
//
//	go run ./tests/evaluation/round -dir DIR -workline BIN [-only cpp,go]
//
// How to run the round: docs/research/rounds-v1-tooling.md.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/forge"
)

//go:embed copies.yaml
var copiesYAML []byte

// copyDef is one copy of copies.yaml.
type copyDef struct {
	Name       string         `yaml:"name"`
	Language   string         `yaml:"language"`
	Repo       string         `yaml:"repo"` // owner/name on github.com
	At         string         `yaml:"at"`   // the commit its issues were open at
	Needs      []string       `yaml:"needs"`
	Setup      []string       `yaml:"setup"`  // shell lines run in the clone, {copy} its folder
	Config     map[string]any `yaml:"config"` // set over the project's .workline/config.yaml
	Issues     []int          `yaml:"issues"` // drawn from the replay cases holding them
	IssueFiles []string       `yaml:"issue-files"`
	// Waits: the issues allowed to end on a person's wait, each its kind
	// and why, planned from the recorded history before the round.
	// Answers: the reporter's answer the recorded history holds, one line,
	// which the drive gives when the product owner asks (scripts/round-l.sh).
	Waits   map[int]Wait   `yaml:"waits"`
	Answers map[int]string `yaml:"answers"`
}

// Wait is a person's wait a chain may end on, planned before the round:
// its kind, which the scorer holds the wait the issue says to
// (tests/evaluation/round_test.go, waitsOn), and why.
type Wait struct {
	On  string `yaml:"on"` // one of waitKinds
	Why string `yaml:"why"`
}

// waitKinds are the waits on a person the issue says, as the scorer
// names them: its reporter's answer to its product owner's question, a
// person's yes on its proposal, a person's yes on its merge request.
var waitKinds = []string{"answer", "proposal", "merge-request"}

// Round is round.yaml: what was prepared, for the scorer.
type Round struct {
	Workline  string      `yaml:"workline"`  // the candidate's `workline version`
	Candidate string      `yaml:"candidate"` // the commit it was built at
	Prepared  string      `yaml:"prepared"`
	Copies    []RoundCopy `yaml:"copies"`
}

// RoundCopy is one copy as prepared.
type RoundCopy struct {
	Name     string   `yaml:"name"`
	Language string   `yaml:"language"`
	Repo     string   `yaml:"repo"`
	At       string   `yaml:"at"`
	Main     string   `yaml:"main"` // main once the line's config is committed: the chains' base
	Missing  []string `yaml:"missing,omitempty"`
	Doctor   string   `yaml:"doctor"` // "ok", or why not, its output in doctor.txt
	Issues   []Seeded `yaml:"issues"`
}

// Seeded is one issue opened on a copy, under its real number.
type Seeded struct {
	ID     int      `yaml:"id"`
	Kind   string   `yaml:"kind"`
	Title  string   `yaml:"title"`
	Cases  []string `yaml:"cases,omitempty"`  // the replay cases holding it: its recorded judgements
	Source string   `yaml:"source,omitempty"` // an issue file's: the real item it was written from
	Waits  *Wait    `yaml:"waits,omitempty"`  // the person's wait it may end on, planned: copies.yaml's waits
	Answer string   `yaml:"answer,omitempty"` // its reporter's recorded answer, the drive's to give
}

func main() {
	dir := flag.String("dir", "", "the round's folder: a folder each copy, and round.yaml")
	wl := flag.String("workline", "", "the candidate's engine, built at its commit")
	only := flag.String("only", "", "the copies to prepare, by name, comma-separated (default: all)")
	manifest := flag.String("copies", "", "a copies file in place of the built-in copies.yaml")
	candidate := flag.String("candidate", "", "the commit the engine was built at, recorded")
	flag.Parse()
	if *dir == "" || *wl == "" {
		fmt.Fprintln(os.Stderr, "usage: round -dir DIR -workline BIN [-candidate SHA] [-only cpp,go] [-copies FILE]")
		os.Exit(3)
	}
	if err := prepare(*dir, *wl, *candidate, *only, *manifest); err != nil {
		fmt.Fprintln(os.Stderr, "round:", err)
		os.Exit(1)
	}
}

func prepare(dir, wl, candidate, only, manifest string) error {
	data, base := copiesYAML, "tests/evaluation/round"
	if manifest != "" {
		var err error
		if data, err = os.ReadFile(manifest); err != nil {
			return err
		}
		base = filepath.Dir(manifest)
	}
	var defs struct {
		Copies []copyDef `yaml:"copies"`
	}
	if err := yaml.Unmarshal(data, &defs); err != nil {
		return err
	}
	replay, err := issuesOf("tests/evaluation/replay")
	if err != nil {
		return err
	}
	held, err := issuesOf("tests/evaluation/heldout")
	if err != nil {
		return err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return err
	}
	if wl, err = filepath.Abs(wl); err != nil {
		return err
	}
	version, err := exec.Command(wl, "version").Output()
	if err != nil {
		return fmt.Errorf("%s version: %v", wl, err)
	}
	round := Round{Workline: strings.TrimSpace(string(version)), Candidate: candidate, Prepared: time.Now().UTC().Format(time.RFC3339)}
	// A copy prepared before, on the same engine, is kept beside the new.
	file := filepath.Join(dir, "round.yaml")
	if data, err := os.ReadFile(file); err == nil {
		var was Round
		if err := yaml.Unmarshal(data, &was); err != nil {
			return fmt.Errorf("%s: %v", file, err)
		}
		if was.Workline != round.Workline {
			return fmt.Errorf("%s holds a round on %s, not %s: one engine a round folder", file, was.Workline, round.Workline)
		}
		round.Copies = was.Copies
	}
	prepared := 0
	for _, c := range defs.Copies {
		if only != "" && !slices.Contains(strings.Split(only, ","), c.Name) {
			continue
		}
		fmt.Printf("%s: %s at %.9s\n", c.Name, c.Repo, c.At)
		rc, err := prepareCopy(filepath.Join(dir, c.Name), wl, base, c, replay, held)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
		for _, is := range rc.Issues {
			fmt.Printf("  #%d %s: %s (%s)\n", is.ID, is.Kind, is.Title, strings.Join(append(is.Cases, is.Source), " "))
		}
		if len(rc.Missing) > 0 {
			fmt.Printf("  missing on this machine: %s: its suite cannot run\n", strings.Join(rc.Missing, ", "))
		}
		fmt.Printf("  doctor: %s\n", rc.Doctor)
		round.Copies = append(slices.DeleteFunc(round.Copies, func(x RoundCopy) bool { return x.Name == rc.Name }), rc)
		prepared++
		// Written after each copy: one that fails after keeps the others.
		out, err := yaml.Marshal(round)
		if err != nil {
			return err
		}
		if err := os.WriteFile(file, out, 0o644); err != nil {
			return err
		}
	}
	if prepared == 0 {
		return fmt.Errorf("no copy named %q", only)
	}
	return nil
}

func prepareCopy(dir, wl, base string, c copyDef, replay, held map[string][]caseIssue) (RoundCopy, error) {
	rc := RoundCopy{Name: c.Name, Language: c.Language, Repo: c.Repo, At: c.At}
	repo := filepath.Join(dir, "repo")
	if _, err := os.Stat(repo); err == nil {
		return rc, fmt.Errorf("%s is there already: remove the copy's folder to prepare it again", repo)
	}
	// Every issue found before anything is cloned: a held-out one refused.
	issues, err := seedsOf(c, base, replay, held)
	if err != nil {
		return rc, err
	}
	mirror, err := mirrorOf(c.Repo, c.At)
	if err != nil {
		return rc, err
	}
	// The copy's own hooks, empty while it is set up: the person's global
	// hooks never run on it.
	hooks := filepath.Join(dir, "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		return rc, err
	}
	for _, step := range [][]string{
		{"clone", "-q", "--no-checkout", mirror, repo},
		{"-C", repo, "checkout", "-q", "-B", "main", c.At},
		{"-C", repo, "remote", "remove", "origin"},
		{"init", "-q", "--bare", filepath.Join(dir, "origin.git")},
		{"-C", repo, "remote", "add", "origin", filepath.Join(dir, "origin.git")},
		{"-C", repo, "config", "core.hooksPath", hooks},
		{"-C", repo, "config", "user.name", "Round L"},
		{"-C", repo, "config", "user.email", "round-l@example.invalid"},
	} {
		if err := git(step...); err != nil {
			return rc, err
		}
	}
	for _, line := range c.Setup {
		cmd := exec.Command("sh", "-c", strings.ReplaceAll(line, "{copy}", dir))
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			return rc, fmt.Errorf("setup %q: %v\n%s", line, err, out)
		}
	}
	if err := lineConfig(repo, dir, c.Config); err != nil {
		return rc, err
	}
	for _, step := range [][]string{
		{"-C", repo, "add", ".workline/config.yaml"},
		{"-C", repo, "commit", "-q", "-m", "chore: Round L's line, on the local forge"},
		{"-C", repo, "push", "-q", "origin", "main"},
	} {
		if err := git(step...); err != nil {
			return rc, err
		}
	}
	// Then they hand over to the candidate, as workline's global hooks
	// would to the person's installed engine.
	for _, h := range []string{"commit-msg", "pre-push"} {
		script := fmt.Sprintf("#!/bin/sh\n%s hook %s \"$@\" || exit $?\n", wl, h)
		if err := os.WriteFile(filepath.Join(hooks, h), []byte(script), 0o755); err != nil {
			return rc, err
		}
	}
	head, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		return rc, err
	}
	rc.Main = strings.TrimSpace(string(head))
	rc.Missing = missing(c.Needs)
	local := &forge.Local{Repo: repo}
	for _, is := range issues {
		id, err := local.Open(is.Title, is.Body, []string{is.Kind, "workline:to-refine"})
		if err != nil {
			return rc, err
		}
		if err := renumber(repo, id, is.ID); err != nil {
			return rc, err
		}
		s := Seeded{ID: is.ID, Kind: is.Kind, Title: is.Title, Cases: is.Cases, Source: is.Source, Answer: c.Answers[is.ID]}
		if w, ok := c.Waits[is.ID]; ok {
			s.Waits = &w
		}
		rc.Issues = append(rc.Issues, s)
	}
	// The doctor twice: its report read, then written for the person.
	report, err := exec.Command(wl, "doctor", "--repo", repo, "--json").Output()
	rc.Doctor = doctorSays(report, err)
	out, _ := exec.Command(wl, "doctor", "--repo", repo).CombinedOutput()
	return rc, os.WriteFile(filepath.Join(dir, "doctor.txt"), out, 0o644)
}

// missing are the needs this machine lacks: a $VARIABLE unset, a
// command not on the PATH.
func missing(needs []string) []string {
	var out []string
	for _, n := range needs {
		if v, ok := strings.CutPrefix(n, "$"); ok && os.Getenv(v) == "" || !ok && !onPath(n) {
			out = append(out, n)
		}
	}
	return out
}

// doctorSays is "ok", or why not, from `workline doctor --json`: a
// problem, or a warning of the tester's, whose checks are the test
// command's (not set, or not running on HEAD): a copy that cannot test
// is said before a drive of hours finds it out. Its other warnings, a
// lint tool missing, leave it ok.
func doctorSays(report []byte, runErr error) string {
	var r struct {
		Status  string `json:"status"`
		Summary string `json:"summary"`
		Checks  []struct {
			Rule  string `json:"rule"`
			Where string `json:"where"`
			Level string `json:"level"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(report, &r); err != nil {
		if runErr != nil {
			return fmt.Sprintf("%v: read doctor.txt", runErr)
		}
		return fmt.Sprintf("its report unread (%v): read doctor.txt", err)
	}
	var why []string
	for _, c := range r.Checks {
		if c.Where == "tester" && c.Level == "warn" {
			why = append(why, fmt.Sprintf("the test command cannot run here (%s), the copy's issues never get past their tests", c.Rule))
		}
	}
	if r.Status != "pass" {
		why = append(why, r.Summary)
	}
	if len(why) == 0 {
		return "ok"
	}
	return strings.Join(why, "; ") + ": read doctor.txt"
}

// seedsOf are the issues a copy seeds, each with the replay cases that
// hold its real number. One of Issues takes its body from those cases:
// the body as the first role read it (issuesOf's order). One of
// IssueFiles takes the file's, written from its source: a body the
// round needs other than the recorded one keeps its cases so. An issue
// a held-out case holds is refused either way.
func seedsOf(c copyDef, base string, replay, held map[string][]caseIssue) ([]caseIssue, error) {
	var issues []caseIssue
	for _, id := range c.Issues {
		issues = append(issues, caseIssue{ID: id})
	}
	for _, f := range c.IssueFiles {
		is, err := issueFile(filepath.Join(base, f))
		if err != nil {
			return nil, err
		}
		issues = append(issues, is)
	}
	for i, is := range issues {
		key := fmt.Sprintf("%s#%d", c.Repo, is.ID)
		if hs := held[key]; len(hs) > 0 {
			return nil, fmt.Errorf("%s is held out (%s): held-out cases stay out of every round", key, hs[0].Case)
		}
		cs := replay[key]
		if i < len(c.Issues) {
			if len(cs) == 0 {
				return nil, fmt.Errorf("no replay case holds %s", key)
			}
			is = cs[0]
			is.ID = c.Issues[i]
		}
		is.Cases = nil
		for _, x := range cs {
			is.Cases = append(is.Cases, x.Case)
		}
		issues[i] = is
	}
	// A planned wait or an answer names an issue the copy seeds; a wait
	// names its kind and why; an answer is one line, as the drive reads it
	// from round.yaml.
	seeds := func(what string, id int) error {
		if !slices.ContainsFunc(issues, func(is caseIssue) bool { return is.ID == id }) {
			return fmt.Errorf("%s names #%d, which the copy does not seed", what, id)
		}
		return nil
	}
	for id, w := range c.Waits {
		if err := seeds("waits", id); err != nil {
			return nil, err
		}
		if !slices.Contains(waitKinds, w.On) || strings.TrimSpace(w.Why) == "" {
			return nil, fmt.Errorf("waits of #%d: its kind, on: one of %s, and why are needed", id, strings.Join(waitKinds, ", "))
		}
	}
	for id, text := range c.Answers {
		if err := seeds("answers", id); err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) == "" || strings.Contains(text, "\n") {
			return nil, fmt.Errorf("answers of #%d: one line of text is needed", id)
		}
	}
	return issues, nil
}

// askWait is the product owner's acts.ask.wait on each copy: a bug's
// question or drafts unanswered for it are taken as the role's, so its
// chain goes on within a drive of 60 passes 5 minutes apart, where the
// default 24 h outlasts it.
const askWait = "30m"

// lineConfig sets the project's line on the local forge, merging by
// policy at `normal`, the product owner's questions and drafts waiting
// askWait, the copy's own settings over it, {copy} its folder. A copy
// that sets no autonomy of its own gets `normal`: its product owner
// readies a bug with no person's yes. The keys are set on the project's
// YAML as read: its other lines are kept as written, its comments too.
func lineConfig(repo, dir string, set map[string]any) error {
	file := filepath.Join(repo, ".workline", "config.yaml")
	var doc yaml.Node
	if data, err := os.ReadFile(file); err == nil {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("%s: %v", file, err)
		}
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	cfg := doc.Content[0]
	if cfg.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: not a mapping", file)
	}
	var under map[string]any
	if valueOf(cfg, "autonomy") == nil {
		under = map[string]any{"autonomy": "normal"}
	}
	for _, over := range []map[string]any{under, set, {
		"forge": "local",
		"merge": map[string]any{"autonomy": "normal"},
		"roles": map[string]any{"product-owner": map[string]any{"settings": map[string]any{
			"acts": map[string]any{"ask": map[string]any{"wait": askWait}},
		}}},
	}} {
		if err := overlay(cfg, over); err != nil {
			return err
		}
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(strings.ReplaceAll(out.String(), "{copy}", dir)), 0o644)
}

// overlay sets over's keys on the mapping m, maps merged key by key,
// each node it does not set kept as written.
func overlay(m *yaml.Node, over map[string]any) error {
	keys := make([]string, 0, len(over))
	for k := range over {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		at := valueOf(m, k)
		if sub, ok := over[k].(map[string]any); ok && at != nil && at.Kind == yaml.MappingNode {
			if err := overlay(at, sub); err != nil {
				return err
			}
			continue
		}
		var v yaml.Node
		if err := v.Encode(over[k]); err != nil {
			return err
		}
		if at != nil {
			*at = v
			continue
		}
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, &v)
	}
	return nil
}

// valueOf is the value of key k in the mapping m, nil when m holds none.
func valueOf(m *yaml.Node, k string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == k {
			return m.Content[i+1]
		}
	}
	return nil
}

// renumber gives the issue the local forge opened as from its real
// number, so the cases' checks and the role's branches name it alike.
func renumber(repo string, from, to int) error {
	if from == to {
		return nil
	}
	common, err := exec.Command("git", "-C", repo, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return err
	}
	d := filepath.Join(strings.TrimSpace(string(common)), "workline", "issues")
	dst := filepath.Join(d, fmt.Sprintf("%d.md", to))
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("issue %d is there already", to)
	}
	return os.Rename(filepath.Join(d, fmt.Sprintf("%d.md", from)), dst)
}

// caseIssue is an issue as a case gives it.
type caseIssue struct {
	ID     int
	Case   string
	Role   string
	Title  string
	Body   string
	Kind   string
	Cases  []string
	Source string
}

// issuesOf are the issues the cases under root hold, by "owner/name#n",
// each its cases, the role that reads an issue first first: the
// product owner, as the person opened it, then the tester, the
// developer and the others, which read it refined.
func issuesOf(root string) (map[string][]caseIssue, error) {
	files, err := filepath.Glob(filepath.Join(root, "*", "*.yaml"))
	if err != nil {
		return nil, err
	}
	out := map[string][]caseIssue{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var c struct {
			Case  string `yaml:"case"`
			Given struct {
				Clone struct {
					Repo string `yaml:"repo"`
				} `yaml:"clone"`
				Forge struct {
					Issues []struct {
						ID     int      `yaml:"id"`
						Title  string   `yaml:"title"`
						Body   string   `yaml:"body"`
						Labels []string `yaml:"labels"`
					} `yaml:"issues"`
				} `yaml:"forge"`
			} `yaml:"given"`
		}
		if err := yaml.Unmarshal(data, &c); err != nil {
			return nil, fmt.Errorf("%s: %v", f, err)
		}
		if c.Given.Clone.Repo == "" {
			continue
		}
		role, _, _ := strings.Cut(c.Case, "/")
		for _, is := range c.Given.Forge.Issues {
			key := fmt.Sprintf("%s#%d", c.Given.Clone.Repo, is.ID)
			out[key] = append(out[key], caseIssue{ID: is.ID, Case: c.Case, Role: role, Title: is.Title, Body: is.Body, Kind: kindOf(is.Labels)})
		}
	}
	first := []string{"product-owner", "tester", "developer", "reviewer"}
	rank := func(role string) int {
		if i := slices.Index(first, role); i >= 0 {
			return i
		}
		return len(first)
	}
	for _, cs := range out {
		sort.SliceStable(cs, func(i, j int) bool {
			if rank(cs[i].Role) != rank(cs[j].Role) {
				return rank(cs[i].Role) < rank(cs[j].Role)
			}
			return cs[i].Case < cs[j].Case
		})
	}
	return out, nil
}

// kindOf is an issue's kind among its labels; "bug" when none says.
func kindOf(labels []string) string {
	for _, l := range labels {
		if l == "bug" || l == "task" || l == "enhancement" {
			return l
		}
	}
	return "bug"
}

// issueFile reads an issue written from a real one: a YAML header
// (title, kind, source), then its body.
func issueFile(file string) (caseIssue, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return caseIssue{}, err
	}
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	head, body, found := bytes.Cut(rest, []byte("\n---\n"))
	if !ok || !found {
		return caseIssue{}, fmt.Errorf("%s: no header between two --- lines", file)
	}
	var h struct {
		Title  string `yaml:"title"`
		Kind   string `yaml:"kind"`
		Source string `yaml:"source"`
	}
	if err := yaml.Unmarshal(head, &h); err != nil {
		return caseIssue{}, fmt.Errorf("%s: %v", file, err)
	}
	if h.Title == "" || h.Source == "" {
		return caseIssue{}, fmt.Errorf("%s: a title and a source are needed", file)
	}
	if h.Kind == "" {
		h.Kind = "bug"
	}
	// Its real number: the last "/<n>" of its source's first link.
	var id int
	for _, w := range strings.Fields(h.Source) {
		if i := strings.LastIndex(w, "/"); strings.HasPrefix(w, "https://") && i > 0 {
			if _, err := fmt.Sscanf(w[i+1:], "%d", &id); err == nil {
				break
			}
		}
	}
	if id == 0 {
		return caseIssue{}, fmt.Errorf("%s: its source names no issue or pull request number", file)
	}
	return caseIssue{ID: id, Title: h.Title, Kind: h.Kind, Body: strings.TrimSpace(string(body)), Source: h.Source}, nil
}

// mirrorOf is the repository's mirror in the user's cache, the one the
// replay cases clone from, fetched when it lacks the commit.
func mirrorOf(repo, sha string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	mirror := filepath.Join(cache, "workline", "eval-mirrors", strings.ReplaceAll(repo, "/", "_")+".git")
	if _, err := os.Stat(mirror); errors.Is(err, os.ErrNotExist) {
		return mirror, git("clone", "-q", "--mirror", "https://github.com/"+repo+".git", mirror)
	}
	if git("--git-dir", mirror, "cat-file", "-e", sha+"^{commit}") != nil {
		if err := git("--git-dir", mirror, "fetch", "-q", "--prune", "origin"); err != nil {
			return "", err
		}
	}
	return mirror, git("--git-dir", mirror, "cat-file", "-e", sha+"^{commit}")
}

func git(args ...string) error {
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return nil
}

func onPath(cmd string) bool { _, err := exec.LookPath(cmd); return err == nil }
