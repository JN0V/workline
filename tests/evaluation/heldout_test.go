package evaluation

// The held-out set (ADR-0078 §1, docs/spec/conformance/replay.md): one
// case per owner's send-back or correction, the role's real input and
// the owner's points as judge questions, scored by meaning. Nothing is
// tuned on it: no role's prompt or code, and no tuning case, names one
// (TestHeldOutSealed). TestHeldOut plays the roles on it; TestHeldOutScorer
// checks the scorer on what the roles really produced, against the
// owner's own verdict.

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ownerJudgement is what the owner judged of the role's real output: the
// held-out truth. Said is the owner's words; neither it nor the verdict is
// shown to the judge.
type ownerJudgement struct {
	// send-back: the output fell short (a change sent back, a review that
	// missed or held wrongly); accept: it was what the owner expected.
	Verdict string `yaml:"verdict"`
	At      string `yaml:"at"`      // when, RFC 3339
	Source  string `yaml:"source"`  // where it was said: a comment's link
	Said    string `yaml:"said"`
	// The role's real output, as the owner judged it: its change
	// (base..head in given.clone's repository), its words (a review, an
	// issue as the role left it), or both.
	Output struct {
		Base string `yaml:"base"`
		Head string `yaml:"head"`
		Text string `yaml:"text"`
	} `yaml:"output"`
}

// heldOutRoles are the roles V1 measures (ADR-0052).
var heldOutRoles = map[string]bool{"product-owner": true, "tester": true, "developer": true, "reviewer": true}

// heldOutName is a held-out case's file name: the repository (wl for
// workline, dc for DomoticsCore), the pull request or issue judged, words.
var heldOutName = regexp.MustCompile(`^(wl|dc)-(\d+)-[a-z0-9-]+\.yaml$`)

func loadHeldOut(t *testing.T) map[string]*caseFile {
	files, _ := filepath.Glob("heldout/*/*.yaml")
	if len(files) == 0 {
		t.Fatal("no held-out case (heldout/<role>/<case>.yaml)")
	}
	cases := map[string]*caseFile{}
	for _, f := range files {
		c, err := readCase(f)
		if err != nil {
			t.Fatal(err)
		}
		cases[f] = &c
	}
	return cases
}

// TestHeldOutCasesLoad: every held-out case reads, sits in its role's
// folder, starts from real commits, says what the owner judged and on
// which output, and asks at least one judge question. Each role's count
// is said.
func TestHeldOutCasesLoad(t *testing.T) {
	count := map[string]int{}
	for f, c := range loadHeldOut(t) {
		role := filepath.Base(filepath.Dir(f))
		count[role]++
		if !heldOutRoles[role] {
			t.Errorf("%s: %q is not a role V1 measures", f, role)
		}
		if c.Run.Role != role || c.Case != role+"/"+strings.TrimSuffix(filepath.Base(f), ".yaml") {
			t.Errorf("%s: case %q, role %q, not named after its file and folder", f, c.Case, c.Run.Role)
		}
		if !heldOutName.MatchString(filepath.Base(f)) {
			t.Errorf("%s: a held-out case is named <wl|dc>-<number>-<words>.yaml", f)
		}
		if c.Given.Clone.Repo == "" || len(c.Given.Clone.Head) < 7 {
			t.Errorf("%s: no given.clone repo and head", f)
		}
		if role == "developer" && len(c.Given.Needs) == 0 {
			t.Errorf("%s: a developer case names no toolchain its project's tests need (given.needs)", f)
		}
		o := c.Owner
		if o == nil {
			t.Errorf("%s: no owner: what the owner judged", f)
			continue
		}
		if o.Verdict != "send-back" && o.Verdict != "accept" {
			t.Errorf("%s: owner.verdict %q is neither send-back nor accept", f, o.Verdict)
		}
		if _, err := time.Parse(time.RFC3339, o.At); err != nil {
			t.Errorf("%s: owner.at: %v", f, err)
		}
		if !strings.HasPrefix(o.Source, "https://") || strings.TrimSpace(o.Said) == "" {
			t.Errorf("%s: owner.source is no link, or owner.said is empty", f)
		}
		if o.Output.Text == "" && (o.Output.Head == "" || o.Output.Base == "") {
			t.Errorf("%s: owner.output has neither text nor a base and head", f)
		}
		judges := 0
		for _, g := range c.Grade {
			for kind := range g {
				if !grades[kind] {
					t.Errorf("%s: unknown check %q", f, kind)
				}
				if kind == "judge" {
					judges++
				}
			}
		}
		if judges == 0 {
			t.Errorf("%s: no judge question: the owner's points are scored by meaning", f)
		}
	}
	for role := range heldOutRoles {
		t.Logf("%s: %d held-out cases", role, count[role]) // the set's size, said; G1 judges it
	}
}

// TestHeldOutSealed: no file the roles or their tuning read names a
// held-out case, by its file's name or its source; and no tuning case of
// a role comes from the pull request or issue a held-out case of that
// role comes from. The docs, Markdown pages, the held-out set itself and
// results.tsv may name them.
func TestHeldOutSealed(t *testing.T) {
	marks := map[string]string{} // what would name a case: its name, its source
	stems := map[string][]string{}
	for f, c := range loadHeldOut(t) {
		name := strings.TrimSuffix(filepath.Base(f), ".yaml")
		marks[name] = f
		if c.Owner != nil && c.Owner.Source != "" {
			marks[c.Owner.Source] = f
		}
		if m := heldOutName.FindStringSubmatch(filepath.Base(f)); m != nil {
			role := filepath.Base(filepath.Dir(f))
			stems[role] = append(stems[role], m[1]+"-"+m[2]+"-")
		}
	}
	for _, leak := range sealLeaks("../..", marks) {
		t.Error(leak)
	}
	for role, prefixes := range stems {
		tuning, _ := filepath.Glob("replay/" + role + "/*.yaml")
		more, _ := filepath.Glob("cases/" + role + "/*.yaml")
		for _, f := range append(tuning, more...) {
			name := filepath.Base(f)
			for _, p := range []string{"clean-", "kept-", "held-"} {
				name = strings.TrimPrefix(name, p)
			}
			for _, p := range prefixes {
				if strings.HasPrefix(name, p) {
					t.Errorf("%s: a tuning case from the same item as the held-out %s%s…", f, role+"/", p)
				}
			}
		}
	}
}

// sealLeaks lists each file under root, outside what may name a held-out
// case, that holds one of marks.
func sealLeaks(root string, marks map[string]string) []string {
	var leaks []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || rel == "docs" || rel == filepath.Join("tests", "evaluation", "heldout")) {
				return filepath.SkipDir
			}
			return nil
		}
		if mayName(rel) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		text := string(data)
		for mark, f := range marks {
			if strings.Contains(text, mark) {
				leaks = append(leaks, fmt.Sprintf("%s names the held-out case %s (%q)", rel, f, mark))
			}
		}
		return nil
	})
	sort.Strings(leaks)
	return leaks
}

// mayName: a page about the work, the scores kept, or this check.
func mayName(rel string) bool {
	return strings.HasSuffix(rel, ".md") ||
		rel == filepath.Join("tests", "evaluation", "results.tsv") ||
		rel == filepath.Join("tests", "evaluation", "heldout_test.go")
}

// TestHeldOut plays the roles on the held-out set, rows marked heldout in
// results.tsv. It calls a real agent and costs tokens.
func TestHeldOut(t *testing.T) {
	onDemand(t)
	evaluate(t, "heldout/*/*.yaml")
}

// TestHeldOutScorer asks the judge each case's questions on what the role
// really produced, and says where it agrees with the owner: a case is
// sent back when a question is answered no. WORKLINE_JUDGE names the
// judge; another model than the role's own where it can be.
// WORKLINE_HELDOUT_TOKENS, when set, stops asking once the judge's calls
// have used that many tokens. -run narrows the cases
// (TestHeldOutScorer/developer/).
func TestHeldOutScorer(t *testing.T) {
	onDemand(t)
	if os.Getenv("WORKLINE_JUDGE") == "" {
		t.Skip("set WORKLINE_JUDGE: the scorer is the judge")
	}
	budget, _ := strconv.Atoi(os.Getenv("WORKLINE_HELDOUT_TOKENS"))
	var spent atomic.Int64
	var mu sync.Mutex
	var rows []string
	cases := loadHeldOut(t)
	files := make([]string, 0, len(cases))
	for f := range cases {
		files = append(files, f)
	}
	sort.Strings(files)
	t.Cleanup(func() {
		agree := 0
		for _, r := range rows {
			if strings.HasSuffix(r, "| yes |") {
				agree++
			}
		}
		t.Logf("scorer and owner agree on %d of %d; the judge used %d tokens\n| case | owner | scorer | agree |\n|---|---|---|---|\n%s",
			agree, len(rows), spent.Load(), strings.Join(rows, "\n"))
	})
	for _, f := range files {
		c := cases[f]
		t.Run(c.Case, func(t *testing.T) {
			t.Parallel()
			if budget > 0 && spent.Load() >= int64(budget) {
				t.Skipf("token guard: %d of %d spent", spent.Load(), budget)
			}
			out, err := recordedOutput(t, c)
			if err != nil {
				t.Fatal(err)
			}
			r := &run{output: out}
			_, failed, skipped := grade(c, r)
			spent.Add(int64(r.judgeTokens))
			if len(skipped) > 0 {
				t.Fatalf("not scored: %s", strings.Join(skipped, "; "))
			}
			verdict := "accept"
			if len(failed) > 0 {
				verdict = "send-back"
			}
			agree := map[bool]string{true: "yes", false: "no"}[verdict == c.Owner.Verdict]
			t.Logf("%s: owner %s, scorer %s, %d tokens; %s", c.Case, c.Owner.Verdict, verdict, r.judgeTokens, strings.Join(failed, "; "))
			mu.Lock()
			rows = append(rows, fmt.Sprintf("| %s | %s | %s | %s |", c.Case, c.Owner.Verdict, verdict, agree))
			sort.Strings(rows)
			mu.Unlock()
		})
	}
}

// recordedOutput is what the role really produced, for the judge: its
// words, then its change from the repository's mirror, cut as the judge's
// diff is.
func recordedOutput(t *testing.T, c *caseFile) (string, error) {
	o := c.Owner.Output
	parts := slices.DeleteFunc([]string{strings.TrimSpace(o.Text)}, func(s string) bool { return s == "" })
	if o.Head != "" {
		work := t.TempDir()
		mirror, err := mirrorWith(work, hermetic(), c.Given.Clone.Repo, o.Head)
		if err != nil {
			return "", err
		}
		diff, err := exec.Command("git", "-C", mirror, "diff", o.Base, o.Head).Output()
		if err != nil {
			return "", fmt.Errorf("the change %s..%s: %v", o.Base, o.Head, err)
		}
		if len(diff) > 60000 {
			diff = append(diff[:60000], "\n[cut]\n"...)
		}
		parts = append(parts, "```diff\n"+string(diff)+"```")
	}
	return strings.Join(parts, "\n\n"), nil
}
