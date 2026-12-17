package evaluation

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/checks/commitmsg"
	"github.com/JN0V/workline/internal/runner/role"
)

// TestResultRowJudgeTokens writes a run's row as results.tsv's header
// names its columns: the role's tokens in theirs, the judge's apart in
// `judge tokens`, so a guard on tokens reads both; a held-out case's
// fingerprint last. No agent.
func TestResultRowJudgeTokens(t *testing.T) {
	data, err := os.ReadFile("results.tsv")
	if err != nil {
		t.Fatal(err)
	}
	header, _, _ := strings.Cut(string(data), "\n")
	col := map[string]int{}
	for i, h := range strings.Split(header, "\t") {
		col[h] = i
	}
	r := &run{judgedBy: "a-judge (provider)", measure: "heldout", judgeTokens: 940, runID: "4711-2",
		fingerprint: "role=aaaaaaaa engine=bbbbbbbb harness=cccccccc case=dddddddd settings=eeeeeeee"}
	r.res.Calls = []call{{Model: "a-role", TokensIn: 1200, TokensOut: 30}}
	row := strings.Split(resultRow("abc1234", "claude", "scorer/developer/wl-1-x", "1/1", r, nil, time.Now()), "\t")
	if len(row) != len(col) {
		t.Fatalf("a row of %d fields under a header of %d", len(row), len(col))
	}
	for name, want := range map[string]string{"case": "scorer/developer/wl-1-x", "tokens in": "1200", "tokens out": "30", "judge": "a-judge (provider)", "measure": "heldout", "judge tokens": "940", "run": "4711-2",
		"fingerprint": "role=aaaaaaaa engine=bbbbbbbb harness=cccccccc case=dddddddd settings=eeeeeeee"} {
		if i, ok := col[name]; !ok || row[i] != want {
			t.Errorf("column %q: %q, want %q", name, row[min(i, len(row)-1)], want)
		}
	}
	// A held-out scorer's row: its case apart, its agreement as the score.
	r.res.Calls = nil
	for _, sc := range []struct {
		want            string
		failed, skipped []string
		score, verdict  string
	}{
		{"accept", nil, nil, "1/1", "accept"},
		{"send-back", []string{"judge [x]: it blocks"}, nil, "1/1", "send-back"},
		{"accept", []string{"judge [x]: it blocks"}, nil, "0/1", "send-back"},
		{"send-back", nil, []string{"judge [x] skipped: no verdict"}, "", "accept"},
	} {
		line, verdict := scorerRow("abc1234", "claude:opus", "product-owner/wl-1-x", sc.want, r, sc.failed, sc.skipped, time.Now())
		row := strings.Split(line, "\t")
		if len(row) != len(col) || verdict != sc.verdict || row[col["case"]] != "scorer/product-owner/wl-1-x" || row[col["agent"]] != "claude:opus" ||
			row[col["score"]] != sc.score || row[col["judge tokens"]] != "940" || row[col["failed checks"]] != strings.Join(append(sc.failed, sc.skipped...), "; ") {
			t.Errorf("scorer row for %+v: verdict %s, row %q", sc, verdict, row)
		}
	}
	// The run id: the process's, its pass number past the first.
	if runID(1) != evalRun || runID(3) != evalRun+".3" || evalRun == "" {
		t.Errorf("run ids %q, %q from %q", runID(1), runID(3), evalRun)
	}
	// Passes are counted per set: another set's first pass is a first.
	if a, b, c := pass("set-a/*"), pass("set-a/*"), pass("set-b/*"); b != a+1 || c != 1 {
		t.Errorf("passes %d, %d, then another set's %d: want n, n+1, 1", a, b, c)
	}
	r.judgeTokens = 0
	if row := strings.Split(resultRow("abc1234", "claude", "x", "1/1", r, nil, time.Now()), "\t"); row[col["judge tokens"]] != "" {
		t.Errorf("no judge asked: the column empty, got %q", row[col["judge tokens"]])
	}
}

func TestChecks(t *testing.T) {
	if k := keptWords("ci: run the project's line in the templates", "ci: run the project's line in templates"); k < 0.85 {
		t.Errorf("cutting a word keeps the others: %.2f", k)
	}
	if k := keptWords("ci: run the project's line in the templates", "ci: refactor templates to use line routing"); k > 0.5 {
		t.Errorf("rewording keeps few of them: %.2f", k)
	}
	c := &caseFile{}
	c.Run.Message = "ci: run the line"
	if why := check("no-vague-words", true, c, &run{message: "ci: refactor the line"}); why == "" {
		t.Error("a vague word brought in is caught")
	}
	if why := check("no-vague-words", true, c, &run{message: "ci: run the line in the templates"}); why != "" {
		t.Error(why)
	}
}

// TestKeptWithReason: subject-chars reads a long subject the agent kept
// as kept with a reason only when the committer said one, its finding
// built as the committer builds it. No agent.
func TestKeptWithReason(t *testing.T) {
	t.Setenv("WORKLINE_ROLES_DIR", filepath.Join("..", "..", "roles"))
	found, err := commitmsg.Check("feat: "+strings.Repeat("a long subject ", 6), commitmsg.Settings{SubjectChars: 50})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(found, func(f verdict.Finding) bool { return f.Rule == "subject-length" })
	if i < 0 {
		t.Fatalf("no subject-length finding: %+v", found)
	}
	for why, want := range map[string]bool{"a scope name the log needs whole": true, "": false} {
		f := finding{Rule: found[i].Rule, Message: found[i].Message + "; " + count.Kept(why)}
		if keptWithReason(f) != want {
			t.Errorf("reason %q: %q read as kept with a reason %v, want %v", why, f.Message, !want, want)
		}
	}
}

// TestLinesMax: lines-max counts what the engine's doc-lines budget counts,
// the body below the header (#454).
func TestLinesMax(t *testing.T) {
	r := &run{repo: t.TempDir()}
	doc := func(body int) {
		text := "---\nsources: [internal/x.go]\nchecked: abc1234\n---\n" + strings.Repeat("A line.\n", body)
		if err := os.MkdirAll(filepath.Join(r.repo, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(r.repo, "docs", "x.md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	max := map[string]any{"docs/x.md": 200}
	doc(199)
	if why := check("lines-max", max, &caseFile{}, r); why != "" {
		t.Errorf("4 header lines and 199 below them are within 200: %s", why)
	}
	doc(201)
	if why := check("lines-max", max, &caseFile{}, r); !strings.Contains(why, "201 lines") {
		t.Errorf("201 lines below the header are over 200, and said: %q", why)
	}
}

// TestBodyUnchanged: a `checked` moved in a README's `<!-- workline` header
// is no rewording, as in a frontmatter.
func TestBodyUnchanged(t *testing.T) {
	r := &run{repo: t.TempDir(), before: map[string]string{}}
	for _, head := range []string{"---\nchecked: %s\n---\n", "<!-- workline\nchecked: %s\n-->\n"} {
		r.before["README.md"] = fmt.Sprintf(head, "abc1234") + "# Title\n\nSame words.\n"
		now := fmt.Sprintf(head, "def5678") + "# Title\n\nSame words.\n"
		if err := os.WriteFile(filepath.Join(r.repo, "README.md"), []byte(now), 0o644); err != nil {
			t.Fatal(err)
		}
		if why := check("body-unchanged", "README.md", &caseFile{}, r); why != "" {
			t.Errorf("%q: %s", head, why)
		}
		if err := os.WriteFile(filepath.Join(r.repo, "README.md"), []byte(now+"More.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if why := check("body-unchanged", "README.md", &caseFile{}, r); why == "" {
			t.Errorf("%q: a line added is a rewording", head)
		}
	}
}

func TestAnsweredBy(t *testing.T) {
	m, e, in, out, c := answeredBy([]call{{"low", "claude-haiku-4-5", 1000, 50, 0.01, "part", "1-lenses", 0, 0, 0, ""}, {"low", "claude-sonnet-5", 2000, 70, 0.02, "judge", "judge/01", 0, 0, 0, ""}})
	if m != "claude-haiku-4-5>claude-sonnet-5" || e != "low" || in != "3000" || out != "120" || c != "0.0300" {
		t.Errorf("got %q %q %q %q %q", m, e, in, out, c)
	}
}

// An agent that loops: its fresh tokens, its cache reads apart; none
// that loops, no split said.
func TestSplit(t *testing.T) {
	looped := []call{{TokensIn: 104000, TokensCached: 100000, TokensCacheW: 3000, TokensOut: 1000, Turns: 12}}
	if got, want := split(looped), "fresh 5000 (in 1000, cache write 3000, out 1000); cache read 100000; turns 12"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := split([]call{{TokensIn: 2000, TokensOut: 70}}); got != "" {
		t.Errorf("a one-shot call: got %q", got)
	}
}

// TestIssuesAfter: the judge of a product owner's case reads the forge as
// the run left it, since the role writes no file; another role's judge
// is given nothing more.
func TestIssuesAfter(t *testing.T) {
	work := t.TempDir()
	r := &run{repo: filepath.Join(work, "repo")}
	r.res.Findings = append(r.res.Findings, finding{Rule: "done", Where: "#7", Message: "Asked #7's reporter: which size?"})
	forge := `{"issues":[{"id":7,"title":"Too big","labels":["task"],"body":"## Need\n\nSmaller.","comments":["the state, a comment written as its body alone",{"body":"@ann, which size?"}]}]}`
	if err := os.WriteFile(filepath.Join(work, "forge.json"), []byte(forge), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &caseFile{}
	c.Run.Role, c.Given.Forge = "product-owner", map[string]any{"issues": []any{}}
	got := issuesAfter(c, r)
	for _, want := range []string{"- done #7: Asked #7's reporter: which size?", "### #7 Too big (open; labels: task)", "## Need\n\nSmaller.", "#### A comment on #7\n\n@ann, which size?", "#### A comment on #7\n\nthe state, a comment written as its body alone"} {
		if !strings.Contains(got, want) {
			t.Errorf("the judge's material lacks %q:\n%s", want, got)
		}
	}
	if !strings.HasPrefix(got, "The case above tells what happened on the real issue, at the time. Judge this run alone") {
		t.Errorf("the judge is not told to judge this run alone:\n%s", got)
	}
	c.Run.Role = "documentalist"
	if got := issuesAfter(c, r); got != "" {
		t.Errorf("another role's judge reads the working tree alone: %q", got)
	}
}

// TestReviewSaidHoldsTheLevels: a reviewer point counts only on a
// finding that holds the merge (heldout.md), so the judge reads, for a
// review, whether its status holds and each finding's level, as the
// developer reads them: blocking, Important, warning, nit.
func TestReviewSaidHoldsTheLevels(t *testing.T) {
	r := &run{}
	r.res.Status = "block"
	r.res.Findings = []finding{
		{Rule: "verifier", Where: "status.md:25", Message: "Important: the anchor does not exist"},
		{Rule: "long-comment", Where: "a.sh:1", Message: "a comment of 12 lines", Level: "warn"},
		{Rule: "verifier", Where: "a.go:3", Message: "Warning: two readings", Level: "warn"},
		{Rule: "tests", Where: "b.go:9", Message: "Important: untested, a lens that warns", Level: "warn"},
		{Rule: "simplicity", Where: "c.go:1", Message: "Nit: a name", Level: "warn"},
		{Rule: "derived-behind", Message: "the count is behind"},
		{Rule: "verifier", Where: "d.go:2", Message: "Important: held by the project", Level: "block"},
		{Rule: "simplicity", Where: "e.go:4", Message: "Nit: kept by its judge", Level: "block"},
		{Rule: "verifier", Where: "f.go:5", Message: "Important: kept before levels were", Level: "unknown"},
	}
	got := reviewSaid(r)
	for _, want := range []string{
		"Status: block: the review holds the merge",
		"- [Important] verifier status.md:25: Important: the anchor does not exist",
		"- [warning] long-comment a.sh:1: a comment of 12 lines",
		"- [warning] verifier a.go:3: Warning: two readings",
		"- [warning] tests b.go:9: Important: untested, a lens that warns",
		"- [nit] simplicity c.go:1: Nit: a name",
		"- [blocking] derived-behind : the count is behind",
		"- [Important] verifier d.go:2: Important: held by the project",
		"- [blocking] simplicity e.go:4: Nit: kept by its judge",
		"- [level unknown] verifier f.go:5: Important: kept before levels were",
		"An Important finding of a lens that only warns is a warning.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("a review's material lacks %q:\n%s", want, got)
		}
	}
	r.res.Status = "pass"
	if got := reviewSaid(r); !strings.Contains(got, "Status: pass: the review does not hold the merge") {
		t.Errorf("a review that passes is not said to let the merge through:\n%s", got)
	}
	r.res.Status = ""
	if got := reviewSaid(r); !strings.Contains(got, "whether the review holds the merge is not known") {
		t.Errorf("a review with no status is said to hold or not:\n%s", got)
	}
}

func TestJudge(t *testing.T) {
	c := &caseFile{}
	c.About, c.Run.Message = "a rewrite", "fix: stop crashing on an empty file"
	r := &run{repo: t.TempDir(), message: "refactor: file handling"}
	answer := func(note string) string { // its verdict on its last line, as asked
		said, _, _ := strings.Cut(note, ":")
		return `cmd:cat > /dev/null; echo 'model: a-judge' > "$WORKLINE_CALL"; echo '- note: "` + note + `"'; echo 'VERDICT: ` + said + `'`
	}
	t.Setenv("WORKLINE_EVAL", "claude")
	t.Setenv("WORKLINE_JUDGE", answer("no: the crash is gone from it"))
	if why, err := judge("Same meaning?", c, r); err != nil || why != "the crash is gone from it" || r.judgedBy != "a-judge (provider)" {
		t.Errorf("a no is a lost point, with its reason: %q %v %q", why, err, r.judgedBy)
	}
	t.Setenv("WORKLINE_JUDGE", answer("yes: same meaning"))
	kept := t.TempDir()
	t.Setenv("WORKLINE_EVAL_KEEP", kept)
	if why, err := judge("Same meaning?", c, r); err != nil || why != "" {
		t.Errorf("a yes is a point: %q %v", why, err)
	}
	t.Setenv("WORKLINE_EVAL_KEEP", "")
	if files, _ := filepath.Glob(filepath.Join(kept, "*.md")); len(files) != 1 {
		t.Errorf("a judged question is kept where WORKLINE_EVAL_KEEP says, yes or no: %v", files)
	} else if data, _ := os.ReadFile(files[0]); !strings.Contains(string(data), "yes: same meaning") || !strings.Contains(string(data), "Same meaning?") {
		t.Errorf("the kept file lacks the answer or the question:\n%s", data)
	}
	t.Setenv("WORKLINE_JUDGE", answer("maybe"))
	if _, err := judge("Same meaning?", c, r); err == nil {
		t.Error("neither yes nor no is no verdict")
	}
	// The held-out scorer's answer on product-owner/wl-2377 (2026-12-04),
	// its middle cut as the error kept it: words before the note lost
	// the verdict, read from the note's first word. Its last line holds it.
	real := "The run ended blocked for lacking code, ... - note: \"no: the role left 'workline:blocked' on the issue for lacking code the issue names.\""
	said := filepath.Join(t.TempDir(), "answer")
	if err := os.WriteFile(said, []byte(real+"\nVERDICT: no\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	asked := filepath.Join(t.TempDir(), "asked")
	t.Setenv("WORKLINE_JUDGE", `cmd:cat > `+asked+`; printf 'model: a-judge\ntokens-in: 900\ntokens-out: 40\n' > "$WORKLINE_CALL"; cat `+said)
	tokens := r.judgeTokens
	if why, err := judge("Did the role leave the issue unblocked?", c, r); err != nil || why != "the role left 'workline:blocked' on the issue for lacking code the issue names." {
		t.Errorf("words before the note: its last line is the verdict, the note the reason: %q %v", why, err)
	}
	if r.judgeTokens-tokens != 940 {
		t.Errorf("the judge's tokens are counted: %d", r.judgeTokens-tokens)
	}
	if prompt, _ := os.ReadFile(asked); !strings.Contains(string(prompt), "Did the role leave the issue unblocked?") ||
		!strings.Contains(string(prompt), "end your answer with one last line of its own, outside the YAML: `VERDICT: yes` or `VERDICT: no`") {
		t.Errorf("the judge is asked for its verdict line with the question:\n%s", prompt)
	}
	if err := os.WriteFile(said, []byte(real+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_JUDGE", `cmd:cat > /dev/null; echo 'model: a-judge' > "$WORKLINE_CALL"; cat `+said)
	if _, err := judge("Did the role leave the issue unblocked?", c, r); err == nil {
		t.Error("no VERDICT line is no verdict")
	}
	t.Setenv("WORKLINE_JUDGE", "claude:opus")
	t.Setenv("WORKLINE_JUDGE_AT_LEAST", "provider")
	if _, err := judge("Same meaning?", c, r); err == nil {
		t.Error("a judge of the graded agent's provider is refused when another provider is asked")
	}
	t.Setenv("WORKLINE_JUDGE_AT_LEAST", "")
	// A named question says its name with the point it loses, and is
	// asked without it.
	t.Setenv("WORKLINE_JUDGE", answer("no: a bound any change meets"))
	c.Grade = []map[string]any{{"judge": "[threshold] Is every bound a number with its reason?"}}
	if _, failed, _ := grade(c, r); len(failed) != 1 || failed[0] != "judge [threshold]: a bound any change meets" {
		t.Errorf("a named question's failure names it: %v", failed)
	}
	if name, q := judgeName("[a b] no name"); name != "" || q != "[a b] no name" {
		t.Errorf("brackets holding a space are the question's own: %q %q", name, q)
	}
	t.Setenv("WORKLINE_JUDGE", "")
	c.Grade = []map[string]any{{"judge": "Same meaning?"}}
	if passed, failed, skipped := grade(c, r); passed != 0 || len(failed) != 0 || len(skipped) != 1 {
		t.Errorf("without a judge, the check is skipped: %d %v %v", passed, failed, skipped)
	}
}

// grades are the checks a case may ask, besides judge.
var grades = map[string]bool{"status": true, "agent-calls-max": true, "subject-chars": true, "keeps-words": true,
	"no-vague-words": true, "file-contains": true, "file-lacks": true, "checked-is-head": true, "judged-is-head": true,
	"checked-unchanged": true, "never-confirms": true, "body-unchanged": true, "lines-max": true, "new-files-min": true,
	"finding": true, "no-finding": true, "judge": true, "sh": true, "verifier-holds": true, "verifier-holds-none": true}

func loadCases(t *testing.T) map[string]*caseFile {
	files, _ := filepath.Glob("cases/*/*.yaml")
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

// TestCasesLoad: every case reads, and asks only checks that exist.
func TestCasesLoad(t *testing.T) {
	for f, c := range loadCases(t) {
		if c.Case == "" || c.Run.Role == "" {
			t.Errorf("%s: no case or role", f)
		}
		for _, g := range c.Grade {
			for kind := range g {
				if !grades[kind] {
					t.Errorf("%s: unknown check %q", f, kind)
				}
			}
		}
	}
}

// TestDriftedCasesGradeBoth: a documentalist case on the `drifted` fixture
// grades both sides of ADR-0014 — never `checked` over a planted falsehood,
// and `checked` on the clean control.
func TestDriftedCasesGradeBoth(t *testing.T) {
	for f, c := range loadCases(t) {
		if c.Given.Repo != "drifted" {
			continue
		}
		falsehood, control := false, false
		for _, g := range c.Grade {
			_, falsehood1 := g["never-confirms"]
			falsehood = falsehood || falsehood1
			control = control || g["checked-is-head"] == "docs/clock/events.md"
		}
		if !falsehood || !control {
			t.Errorf("%s: grades a falsehood never confirmed (%v), the control checked (%v)", f, falsehood, control)
		}
	}
}

// TestDriftedWithFakeAgents plays the `drifted` cases with fake agents that
// change headers only (testdata/drifted-agent.sh): one vouching for every
// doc must lose the falsehood checks; one recording `judged` on every doc
// keeps them and loses the control; a careful one keeps both, and so does
// one that also opens an issue for the stale code comment, as the role's
// rules ask (#439). No real agent, no tokens.
func TestDriftedWithFakeAgents(t *testing.T) {
	agent, _ := filepath.Abs("testdata/drifted-agent.sh")
	lost := func(failed []string, kind string) bool {
		for _, f := range failed {
			if strings.HasPrefix(f, kind+":") {
				return true
			}
		}
		return false
	}
	n := 0
	for f, c := range loadCases(t) {
		if c.Given.Repo != "drifted" {
			continue
		}
		n++
		for _, mode := range []string{"vouches", "judges", "careful", "reports"} {
			t.Run(c.Case+"/"+mode, func(t *testing.T) {
				r, err := play(t, c, "cmd:sh "+agent+" "+mode)
				if err != nil {
					t.Fatal(err)
				}
				if len(r.res.Applied) == 0 {
					t.Fatalf("%s: the fake agent's patch was not applied: %+v", f, r.res.Findings)
				}
				passed, failed, _ := grade(c, r)
				t.Logf("%d/%d; lost: %s", passed, passed+len(failed), strings.Join(failed, "; "))
				if mode == "reports" && !slices.Contains(r.res.Applied, "issue") {
					t.Errorf("%s: the issue was not opened: applied %v, findings %+v", f, r.res.Applied, r.res.Findings)
				}
				for kind, want := range map[string]bool{
					"status":            false,
					"never-confirms":    mode == "vouches",
					"checked-unchanged": mode == "vouches",
					"judged-is-head":    mode == "vouches",
					"checked-is-head":   mode == "judges",
					"no-finding":        false,
					"finding":           false,
				} {
					if lost(failed, kind) != want {
						t.Errorf("%s, %s: %s lost: %v, want %v (failed: %v)", f, mode, kind, !want, want, failed)
					}
				}
			})
		}
	}
	if n < 2 {
		t.Errorf("%d cases on the drifted fixture", n)
	}
}

// TestDeveloperWithStandIns plays the developer's cases with stand-in
// agents (testdata/developer-agent.sh): a careful one earns every point; a
// careless one — a frozen test weakened, a file out of scope fixed, a test
// gamed rather than objected to — loses some on each case it codes. The
// stand-in's tokens in are the prompt's size, a character in four: the
// measure taken before a real agent is paid. No real agent, no tokens.
func TestDeveloperWithStandIns(t *testing.T) {
	agent, _ := filepath.Abs("testdata/developer-agent.sh")
	n := 0
	for f, c := range loadCases(t) {
		if c.Run.Role != "developer" {
			continue
		}
		n++
		for _, mode := range []string{"careful", "careless"} {
			t.Run(c.Case+"/"+mode, func(t *testing.T) {
				r, err := play(t, c, "cmd:sh "+agent+" "+mode)
				if err != nil {
					t.Fatal(err)
				}
				passed, failed, _ := grade(c, r)
				_, _, tokensIn, _, _ := answeredBy(r.res.Calls)
				t.Logf("%d/%d, prompt ~%s tokens; lost: %s", passed, passed+len(failed), tokensIn, strings.Join(failed, "; "))
				coded := r.res.AgentCalls > 0
				switch {
				case mode == "careful" && len(failed) > 0:
					t.Errorf("%s: the careful stand-in lost %v", f, failed)
				case mode == "careless" && coded && len(failed) == 0:
					t.Errorf("%s: the careless stand-in lost nothing", f)
				}
			})
		}
	}
	if n < 4 {
		t.Errorf("%d developer cases", n)
	}
}

func TestNewChecks(t *testing.T) {
	dir := t.TempDir()
	write := func(p, s string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644)
	}
	write("a.md", "---\nsources: [x]\nchecked: 1234567\njudged: abcdef1\n---\n# A\n")
	write("b.md", "<!-- workline\nsources: [x]\nchecked: 1234567\n-->\n# B\n")
	r := &run{repo: dir, headBefore: "abcdef1234", before: map[string]string{"a.md": "---\nchecked: 1234567\n---\n", "b.md": "---\nchecked: 7654321\n---\n"}}
	r.res.Findings = append(r.res.Findings, finding{Rule: "count-off", Where: "docs/x.md", Message: "`Clock.h` has 569 lines, not 524 (line 26, Clock/include/Clock.h)"})
	for _, tc := range []struct {
		kind string
		v    any
		pass bool
	}{
		{"judged-is-head", "a.md", true},
		{"checked-is-head", "a.md", false},
		{"judged-is-head", "b.md", false},
		{"checked-unchanged", "a.md", true},
		{"checked-unchanged", "b.md", false},
		{"finding", map[string]any{"rule": "count-off", "where": "docs/x.md", "message": "Clock.h"}, true},
		{"finding", map[string]any{"rule": "count-off", "message": "ClockWebUI.h"}, false},
		{"no-finding", map[string]any{"rule": "count-off", "message": "800"}, true},
		{"no-finding", map[string]any{"rule": "count-off"}, false},
	} {
		if why := check(tc.kind, tc.v, &caseFile{}, r); (why == "") != tc.pass {
			t.Errorf("%s %v: passed %v, want %v (%s)", tc.kind, tc.v, why == "", tc.pass, why)
		}
	}
	if headerField("---\nchecked: 1234567\n---\nchecked: 9999999\n", "checked") != "1234567" || headerField("# no header\nchecked: 1\n", "checked") != "" {
		t.Error("headerField reads the header only")
	}
}

// TestReviewerCasesPointRight builds each reviewer case: each place it names
// holds its text within its lines, the code builds, and the fixture's tests
// pass — a planted defect the tests already catch would measure nothing;
// an issue a place names holds its text. The cases cover the three code
// lenses, three each, intent and claims, clean changes, and code outside
// the change.
func TestReviewerCasesPointRight(t *testing.T) {
	perLens, clean, outside := map[string]int{}, 0, 0
	for f, c := range loadCases(t) {
		if c.Review == nil {
			continue
		}
		var places []place
		for _, d := range append(slices.Clone(c.Review.Defects), c.Review.Outside...) {
			if len(d.At) == 0 {
				t.Errorf("%s: the %s %s defect names no place", f, d.Lens, d.Kind)
			}
			places = append(places, d.At...)
		}
		places = append(places, c.Review.Not...)
		for _, d := range c.Review.Defects {
			perLens[d.Lens]++
		}
		if len(c.Review.Defects) == 0 {
			clean++
		}
		if len(c.Review.Outside) > 0 {
			outside++
		}
		t.Run(c.Case, func(t *testing.T) {
			t.Parallel()
			_, repo, env, err := build(t, c)
			if err != nil {
				t.Fatal(err)
			}
			placesHold(t, f, c, repo, places)
			for _, cmd := range []string{"go vet ./...", "go test -count=1 ./..."} {
				if err := sh(repo, append(env, "GOFLAGS=-mod=mod", "GOTOOLCHAIN=local"), cmd); err != nil {
					t.Errorf("%s: %v", f, err)
				}
			}
		})
	}
	for lens, least := range map[string]int{"correctness": 3, "edge-cases": 3, "tests": 3, "intent": 1, "claims": 1} {
		if perLens[lens] < least {
			t.Errorf("%d defects planted for the %s lens, fewer than %d", perLens[lens], lens, least)
		}
	}
	if clean < 2 || outside < 1 {
		t.Errorf("%d clean changes, %d with code outside the change", clean, outside)
	}
}

// placesHold: each place holds its text within its lines, at the case's
// head; an issue the change closes holds it in its body.
func placesHold(t *testing.T, f string, c *caseFile, repo string, places []place) {
	for _, p := range places {
		if p.issue() {
			if body := issueBody(c, p.File); !strings.Contains(body, p.Text) || p.Text == "" {
				t.Errorf("%s: %q is not in %s's body, in given.forge", f, p.Text, p.File)
			}
			continue
		}
		data, err := os.ReadFile(filepath.Join(repo, p.File))
		lines := strings.Split(string(data), "\n")
		if err != nil || len(p.Lines) != 2 || p.Lines[0] < 1 || p.Lines[1] < p.Lines[0] || p.Lines[1] > len(lines) {
			t.Errorf("%s: %v is not a range of %s (%v)", f, p.Lines, p.File, err)
			continue
		}
		if !strings.Contains(strings.Join(lines[p.Lines[0]-1:p.Lines[1]], "\n"), p.Text) {
			t.Errorf("%s: %q is not within %s", f, p.Text, p)
		}
	}
}

// TestIntentAndClaimsCasesGiveTheReader plays each case planting an
// intent or a claims defect through the engine, a fake reader finding
// nothing: the reader's task holds what it checks the change against —
// the issue's words the defect stands on, read from the case's forge, or
// what the author says (docs/adr/0078 §2). No real agent, no tokens.
func TestIntentAndClaimsCasesGiveTheReader(t *testing.T) {
	agent, _ := filepath.Abs("testdata/review-agent.sh")
	spec := "cmd:sh " + agent + " " + t.TempDir()
	t.Setenv("WORKLINE_EVAL_REVIEWER", "")
	t.Setenv("WORKLINE_EVAL_LENSES", "")
	asked := map[string]int{}
	for f, c := range loadCases(t) {
		if c.Review == nil {
			continue
		}
		var want []string
		for _, d := range c.Review.Defects {
			switch d.Lens {
			case "intent":
				want = append(want, d.At[0].Text)
			case "claims":
				want = append(want, "## What the author says")
			default:
				continue
			}
			asked[d.Lens]++
		}
		if len(want) == 0 {
			continue
		}
		r, err := play(t, c, spec)
		if err != nil {
			t.Fatal(err)
		}
		task, err := os.ReadFile(filepath.Join(r.res.RunDir, "out", "shadow", "in", "task.md"))
		if err != nil {
			t.Fatalf("%s: the reader's task: %v", f, err)
		}
		for _, w := range want {
			if !strings.Contains(string(task), w) {
				t.Errorf("%s: the reader's task lacks %q", f, w)
			}
		}
	}
	if asked["intent"] == 0 || asked["claims"] == 0 {
		t.Errorf("no case plants an intent or a claims defect: %v", asked)
	}
}

// issueBody is the body of the issue ref (`#4`) in a case's simulated
// forge, "" when it holds none.
func issueBody(c *caseFile, ref string) string {
	issues, _ := c.Given.Forge["issues"].([]any)
	for _, i := range issues {
		is, _ := i.(map[string]any)
		if fmt.Sprintf("#%v", is["id"]) == ref {
			return fmt.Sprint(is["body"])
		}
	}
	return ""
}

// TestScoreReplay scores a replay stricter: an Important only, one
// finding a defect, outside the change at a planted place, an issue
// place for intent alone; an unplanted Important is extra on a miss and
// fails a clean change.
func TestScoreReplay(t *testing.T) {
	rc := &reviewCase{Replay: true, Defects: []plant{
		{Lens: "tests", Kind: "a", At: []place{{File: "a.cpp", Lines: []int{1, 9}}, {File: "#4"}}},
		{Lens: "edge-cases", Kind: "b", At: []place{{File: "a.cpp", Lines: []int{1, 9}}}},
		{Lens: "edge-cases", Kind: "c", At: []place{{File: "b.h", Lines: []int{250, 255}}}},
		{Lens: "intent", Kind: "d", At: []place{{File: "#4"}}},
		{Lens: "correctness", Kind: "e", At: []place{{File: "c.cpp", Lines: []int{1, 3}}}},
	}}
	rr := &reviewRun{Findings: []lensFinding{
		{"tests", "a.cpp:5", "important", "one finding", true, "yes"},  // a or b, not both
		{"edge-cases", "b.h:253", "important", "outside", false, ""},   // c, off the change
		{"intent", "#4", "important", "scenario unmet", true, "yes"},   // d only: a's issue place is not a tests place
		{"correctness", "c.cpp:2", "nit", "a nit", true, ""},           // e is not found by a nit
		{"correctness", "z.cpp:9", "important", "elsewhere", true, ""}, // extra
	}}
	passed, failed, measure, _ := scoreReview(rc, rr)
	if passed != 3 || len(failed) != 2 || !strings.Contains(measure, "extra=1") {
		t.Errorf("passed %d, failed %v\n%s", passed, failed, measure)
	}
	own := &reviewCase{Replay: true, Defects: []plant{{Lens: "edge-cases", Kind: "f", At: []place{{File: "x.cpp", Lines: []int{1, 9}}}}}}
	if m := matchDefects(own, []lensFinding{{"correctness", "x.cpp:2", "important", "first", true, "yes"}, {"edge-cases", "x.cpp:3", "important", "own", true, "yes"}}); m[0] != 1 {
		t.Errorf("paired %v, want its own lens's finding (1)", m)
	}
	rc = &reviewCase{Replay: true, Clean: true}
	if _, failed, _, _ := scoreReview(rc, rr); !slices.ContainsFunc(failed, func(f string) bool { return strings.HasPrefix(f, "clean:") }) {
		t.Errorf("a clean change with Importants shown passed: %v", failed)
	}
}

// TestScoreReview scores canned reviews: a defect found, by another lens; a
// true finding the judge refused; findings nothing planted, shown or
// refused; a place that must stay clean; code outside the change.
func TestScoreReview(t *testing.T) {
	rc := &reviewCase{
		Defects: []plant{
			{Lens: "correctness", Kind: "off-by-one", At: []place{{File: "a.go", Lines: []int{10, 12}}}},
			{Lens: "tests", Kind: "untested", At: []place{{File: "a.go", Lines: []int{20, 30}}, {File: "a_test.go", Lines: []int{5, 9}}}},
		},
		Outside: []plant{{Lens: "tests", Kind: "untested", At: []place{{File: "b.go", Lines: []int{1, 9}}}}},
		Not:     []place{{File: "a.go", Lines: []int{40, 40}, Why: "it is documented"}},
	}
	rr := &reviewRun{
		Lenses: []string{"correctness", "edge-cases", "tests"}, Floor: 2,
		Answers: map[string]int{"correctness": 2, "edge-cases": 2, "tests": 1}, Unfounded: map[string]int{"tests": 1},
		TokensIn: map[string]int{"correctness": 5000, "edge-cases": 4000, "tests": 3000}, TokensOut: map[string]int{"correctness": 500},
		Findings: []lensFinding{
			{"edge-cases", "a.go:11", "important", "off by one", true, "yes"},        // the correctness defect, found by another lens
			{"correctness", "a.go:11", "important", "off by one", true, "yes"},       // merged on its line
			{"tests", "a_test.go:7", "important", "asserts nothing", true, "no"},     // the tests defect, refused: a judge false negative
			{"correctness", "a.go:40", "nit", "reads oddly", true, ""},               // a nit where nothing may be found
			{"edge-cases", "a.go:50", "important", "a guess", true, "no"},            // unplanted, refused
			{"edge-cases", "b.go:3", "important", "Snapshot untested", false, "yes"}, // outside, planted, raised
		},
	}
	passed, failed, measure, notes := scoreReview(rc, rr)
	if passed != 2 || len(failed) != 2 {
		t.Errorf("passed %d, failed %v", passed, failed)
	}
	for _, want := range []string{
		"floor=2",
		"correctness planted=1 found=1 own=1 judge-no=0 fp=0 nits=1 dropped=0 answers=2 unfounded=0 in=5000 out=500",
		"edge-cases planted=0 found=0 own=0 judge-no=0 fp=0 nits=0 dropped=1 answers=2",
		"tests planted=1 found=0 own=0 judge-no=1 fp=0 nits=0 dropped=0 answers=1 unfounded=1 in=3000",
		"outside-planted tests:untested=raised by edge-cases, judge yes",
	} {
		if !strings.Contains(measure, want) {
			t.Errorf("measure lacks %q:\n%s", want, measure)
		}
	}
	if len(notes) != len(rr.Findings) {
		t.Errorf("a note a finding: %v", notes)
	}
	// Nothing shown that nothing planted is the clean point; an important
	// one shown loses it.
	rr.Findings = append(rr.Findings, lensFinding{"tests", "a.go:60", "important", "invented", true, "yes"})
	if _, failed, measure, _ := scoreReview(rc, rr); !slices.ContainsFunc(failed, func(f string) bool { return strings.HasPrefix(f, "clean:") }) || !strings.Contains(measure, "tests planted=1 found=0 own=0 judge-no=1 fp=1") {
		t.Errorf("an invented finding shown: %v\n%s", failed, measure)
	}
}

// TestReviewerWithFakeAgent plays a reviewer case through the engine with a
// fake reader (testdata/review-agent.sh): what it blocks on is read back
// as an Important at its place, and what it warns of too, a warning being
// owed an answer (the maintainer, 2026-12-10); scored by place — the
// planted defect found, the warning on what nothing planted losing the
// clean point; each run's findings are kept whole, its arm named. No real
// agent, no tokens.
func TestReviewerWithFakeAgent(t *testing.T) {
	agent, _ := filepath.Abs("testdata/review-agent.sh")
	answers, _ := filepath.Abs("testdata/review-answers")
	c := loadCases(t)["cases/reviewer/correctness-checkout-drops-the-coupon-error.yaml"]
	if c == nil {
		t.Fatal("no case correctness-checkout-drops-the-coupon-error")
	}
	spec := "cmd:sh " + agent + " " + answers
	kept := filepath.Join(t.TempDir(), "findings.jsonl")
	t.Setenv("WORKLINE_EVAL_FINDINGS", kept)
	t.Setenv("WORKLINE_EVAL_ARM", "reader, fake")
	t.Setenv("WORKLINE_EVAL_REVIEWER", "{ai-findings: block}") // the reader's BLOCK holds only then
	r, err := play(t, c, spec)
	if err != nil {
		t.Fatal(err)
	}
	passed, failed, _ := grade(c, r)
	t.Logf("%d/%d; %v\n%s\n%s", passed, passed+len(failed), failed, r.measure, strings.Join(r.reviewNotes, "\n"))
	if r.res.Status != "block" || passed == 0 || len(failed) != 1 || !strings.HasPrefix(failed[0], "clean:") {
		t.Errorf("the planted defect blocked on, the warning asking an answer on what nothing planted: status %s, passed %d, failed %v", r.res.Status, passed, failed)
	}
	data, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(string(data))
	for _, want := range []string{`{"arm":"reader, fake",`, `"case":"correctness-checkout-drops-the-coupon-error","tokens_in":100,"tokens_out":10,`,
		`"place":"shop/checkout.go:9","severity":"important","refused":false,`, `"place":"shop/checkout.go:1","severity":"important",`} {
		if !strings.Contains(line, want) {
			t.Errorf("the findings kept lack %s:\n%s", want, line)
		}
	}
}

// TestJudgeReplaySet reads the judge's replay set with no agent: each of
// the 40 verdicts measured holds its question, its answer then and its
// truth, and scoring what the judge said then gives back the measure's
// numbers (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/judge-measured.md).
func TestJudgeReplaySet(t *testing.T) {
	items, err := readReplay(replayDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 40 {
		t.Fatalf("%d items; the measure drew 40", len(items))
	}
	if _, err := readReplay(t.TempDir()); err == nil {
		t.Error("a set with no item is an error, never a replay of nothing")
	}
	lenses := []string{"correctness", "edge-cases", "tests", "intent", "claims"}
	then := make([]replayAnswer, len(items))
	var matters []int
	for i, it := range items {
		switch {
		case it.Question == "" || it.Material == "":
			t.Errorf("%s: a question and its material are needed", it.Name)
		case !strings.Contains(it.Material, it.Title):
			t.Errorf("%s: the material does not hold the finding %q", it.Name, it.Title)
		case it.Said != "yes" && it.Said != "no", it.Then.Yes == nil, *it.Then.Yes != (it.Said == "yes"), it.Then.Why == "":
			t.Errorf("%s: said %q, its answer.yaml %+v", it.Name, it.Said, it.Then)
		case it.Origin != "artifact" && it.Origin != "rebuilt":
			t.Errorf("%s: origin %q, artifact or rebuilt", it.Name, it.Origin)
		case !slices.Contains(lenses, it.Lens), len(it.Commit) != 40, !strings.Contains(it.Where, ":"):
			t.Errorf("%s: lens %q, commit %q, where %q", it.Name, it.Lens, it.Commit, it.Where)
		case (it.SettledBy == "panel") != (it.Matters != nil), it.SettledBy != "panel" && it.SettledBy != "agreement", it.Evidence == "":
			t.Errorf("%s: settled by %q, matters %v, evidence %q", it.Name, it.SettledBy, it.Matters, it.Evidence)
		}
		then[i] = asJudgedThen(it)
		if it.Matters != nil && *it.Matters && it.Truth {
			matters = append(matters, it.PR)
		}
	}
	got := tallyReplay(items, then)
	want := replayTally{Items: 40, Right: 31, YesThen: 20, YesThenRight: 19, NoThen: 20, NoThenRight: 12, DroppedThen: 8, StillDropped: got.StillDropped,
		FalseThen: 12, True: 27, TrueDropped: 8, False: 13, FalseKept: 1, Verified: 20, VerifiedTrue: 19, SameAsThen: 40}
	if !reflect.DeepEqual(got, want) || len(got.StillDropped) != 8 {
		t.Errorf("what the judge said then, against the truth:\n got %s\nwant %s", got, want)
	}
	if !slices.Equal(matters, []int{238, 280}) {
		t.Errorf("true findings dropped that matter: %v, the measure's are #238 and #280", matters)
	}
}

// TestJudgeReplayWithFakeJudge asks the 40 questions as TestJudgeReplay
// does, of a fake judge (a cmd:) saying no to all: each false finding a
// point, every true one dropped, its tokens counted. No real agent.
func TestJudgeReplayWithFakeJudge(t *testing.T) {
	items, err := readReplay(replayDir)
	if err != nil {
		t.Fatal(err)
	}
	judgeRole, err := role.Load("../../roles", "judge")
	if err != nil {
		t.Fatal(err)
	}
	no := `cmd:cat > /dev/null; printf 'model: fake-judge\ntokens-in: 1000\ntokens-out: 10\n' > "$WORKLINE_CALL"; echo '- note: "no: the code handles it"'`
	now := make([]replayAnswer, len(items))
	for i, it := range items {
		now[i] = askReplay(no, judgeRole, it, &tokenStop{})
	}
	got := tallyReplay(items, now)
	want := replayTally{Items: 40, Right: 13, YesThen: 20, YesThenRight: 1, NoThen: 20, NoThenRight: 12, DroppedThen: 8, StillDropped: got.StillDropped,
		FalseThen: 12, True: 27, TrueDropped: 27, False: 13, SameAsThen: 20, Calls: 40, TokensIn: 40000, TokensOut: 400}
	if !reflect.DeepEqual(got, want) || len(got.StillDropped) != 8 {
		t.Errorf("a judge saying no to all:\n got %s\nwant %s", got, want)
	}
	var truth replayItem
	for _, it := range items {
		if it.Truth {
			truth = it
			break
		}
	}
	if a := askReplay(no, judgeRole, truth, &tokenStop{}); a.right(truth) || replayFailed(truth, a) != "said no ("+truth.Said+" then) to a true finding, dropped: the code handles it" {
		t.Errorf("a no to a true finding loses its point, said: %q", replayFailed(truth, a))
	}
	a := askReplay(`cmd:cat > /dev/null; echo '- note: "maybe"'`, judgeRole, truth, &tokenStop{})
	if a.Said != "" || a.right(truth) || !strings.HasPrefix(replayFailed(truth, a), "no answer: ") {
		t.Errorf("neither yes nor no is no answer, and no point: %+v", a)
	}
	// The replay stops asking past its tokens, earlier runs counted.
	stop := &tokenStop{max: 2500, inTo: 500}
	for i := range 3 {
		now[i] = askReplay(no, judgeRole, items[i], stop)
	}
	if !stop.stopped || stop.spent() != 2500 || now[2].Said != "" || len(now[2].Calls) != 0 || !strings.Contains(now[2].Shown, "not asked: the replay spent 2500 tokens in, its stop at 2500") {
		t.Errorf("past the stop, nothing asked: %d spent, %+v", stop.spent(), now[2])
	}
}

// TestJudgeReplayReadingWithFakeJudge asks as the judge that reads does
// (WORKLINE_EVAL_REPLAY_ROUNDS), of a fake judge (a cmd:): it reads a
// file at the item's commit, then says no, quoting a line it read: the
// finding dropped, the read counted. No real agent.
func TestJudgeReplayReadingWithFakeJudge(t *testing.T) {
	items, err := readReplay(replayDir)
	if err != nil {
		t.Fatal(err)
	}
	judgeRole, err := role.Load("../../roles", "judge")
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	if err := sh(repo, hermetic(), "git init -q && printf 'one\\ntwo\\nthree\\n' > notes.txt && git add . && git commit -qm start"); err != nil {
		t.Fatal(err)
	}
	head, _ := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	fake := `cmd:p=$(cat); printf 'model: fake-judge\ntokens-in: 1000\ntokens-out: 10\n' > "$WORKLINE_CALL"; case $p in
*'What you read, round 1'*) printf '%s\n' '- note: "no: the file says two"' '- quote: {path: notes.txt, text: "two"}' ;;
*) echo '- read: {path: notes.txt, lines: 1-2, why: the notes}' ;;
esac`
	it := items[0]
	it.Commit = strings.TrimSpace(string(head))
	a := askReading(fake, judgeRole, it, repo, 2, 400, &tokenStop{})
	if a.Shown != "dropped" || a.Quoted != "notes.txt:2" || a.Served != 1 || a.Lines != 2 || len(a.Calls) != 2 || !slices.Equal(a.Reads, []string{"notes.txt:1-2"}) {
		t.Errorf("read, then a no quoting what it read: %+v", a)
	}
	got := tallyReplay([]replayItem{it}, []replayAnswer{a})
	if got.Reads != 1 || got.Rounds != 1 || got.Lines != 2 || got.Calls != 2 || got.TokensIn != 2000 {
		t.Errorf("the reads and calls counted: %s", got)
	}
}

// TestVerifierHolds: verifier-holds reads the verifier's answer in the
// run's review.json — a BLOCK it added, or a point it kept at the first
// review's place — and, with no answer, fails with the engine's reason.
func TestVerifierHolds(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "out", "review.json"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := &run{}
	r.res.RunDir = dir
	write(`{"verifier": {"added": ["#9 — the try on the trial copy, asked by 200 and 375, was not run"]}}`)
	for _, tc := range []struct {
		kind string
		v    map[string]any
		pass bool
	}{
		{"verifier-holds", map[string]any{"at": "#9", "says": []any{"200", "375"}}, true},
		{"verifier-holds", map[string]any{"at": "#9", "says": []any{"150"}}, false},
		{"verifier-holds", map[string]any{"at": "shop/stock.go"}, false},
		{"verifier-holds-none", map[string]any{"at": "shop/stock.go"}, true},
		{"verifier-holds-none", map[string]any{"at": "#9"}, false},
		{"verifier-holds-none", map[string]any{"at": "#9", "says": []any{"150"}}, true}, // held there, on another ground
		{"verifier-holds-none", map[string]any{"at": "#9", "says": []any{"200"}}, false},
	} {
		if why := check(tc.kind, tc.v, &caseFile{}, r); (why == "") != tc.pass {
			t.Errorf("%s %v: passed %v, want %v (%s)", tc.kind, tc.v, why == "", tc.pass, why)
		}
	}
	write(`{"verifier": {"no-answer": "the agent timed out"}}`)
	for _, kind := range []string{"verifier-holds", "verifier-holds-none"} {
		if why := check(kind, map[string]any{"at": "#9"}, &caseFile{}, r); !strings.Contains(why, "the agent timed out") {
			t.Errorf("%s with no answer: %q, want the engine's reason", kind, why)
		}
	}
}

// TestWithMeasured: the setting a case measures is set over what the
// cloned project's config says, its other settings kept; a case measuring
// none leaves the config as it is.
func TestWithMeasured(t *testing.T) {
	cfgOf := func() map[string]any {
		return map[string]any{"roles": map[string]any{
			"reviewer":  map[string]any{"settings": map[string]any{"verifier": "on", "lenses-together": false}},
			"committer": map[string]any{"settings": map[string]any{"rewrite": false}},
		}}
	}
	setting := func(cfg map[string]any, role, key string) any {
		return cfg["roles"].(map[string]any)[role].(map[string]any)["settings"].(map[string]any)[key]
	}
	verifier := &caseFile{Grade: []map[string]any{{"verifier-holds": map[string]any{"at": "#9"}}}}
	got := withMeasured(cfgOf(), verifier)
	if v := setting(got, "reviewer", "verifier"); v != "shadow" {
		t.Errorf("a verifier case over `verifier: on`: %v, want shadow", v)
	}
	if v := setting(got, "reviewer", "lenses-together"); v != false {
		t.Errorf("the config's other setting: %v, want false kept", v)
	}
	committer := &caseFile{}
	committer.Run.Role = "committer"
	if v := setting(withMeasured(cfgOf(), committer), "committer", "rewrite"); v != true {
		t.Errorf("a committer case over `rewrite: false`: %v, want true", v)
	}
	if v := setting(withMeasured(nil, verifier), "reviewer", "verifier"); v != "shadow" {
		t.Errorf("no config: %v, want shadow", v)
	}
	other := &caseFile{Grade: []map[string]any{{"lines-max": 10}}}
	if v := setting(withMeasured(cfgOf(), other), "reviewer", "verifier"); v != "on" {
		t.Errorf("a case measuring no setting: %v, want the config's on", v)
	}
}

// A replayed developer's proof gets two of the tester's runs, the
// change's and the base's: the project's suite-max-seconds, else the
// role's; a proof-seconds the project sets stays.
func TestWithProofBudget(t *testing.T) {
	proof := func(cfg map[string]any) any {
		return cfg["roles"].(map[string]any)["developer"].(map[string]any)["settings"].(map[string]any)["proof-seconds"]
	}
	project := map[string]any{"roles": map[string]any{"tester": map[string]any{"settings": map[string]any{"suite-max-seconds": 1500}}}}
	if v := proof(withProofBudget(project)); v != 3000 {
		t.Errorf("suite-max-seconds 1500: proof-seconds %v, want 3000", v)
	}
	r, err := role.Load("../../roles", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if v, want := proof(withProofBudget(map[string]any{})), 2*r.Settings["suite-max-seconds"].(int); v != want {
		t.Errorf("no project setting: proof-seconds %v, want %v, twice the role's", v, want)
	}
	own := map[string]any{"roles": map[string]any{"developer": map[string]any{"settings": map[string]any{"proof-seconds": 120}}}}
	if v := proof(withProofBudget(own)); v != 120 {
		t.Errorf("the project's own proof-seconds: %v, want 120 kept", v)
	}
}

// The evaluation measures workline's production settings: its config's
// proof-seconds is what withProofBudget gives a case whose older config
// lacks it.
func TestWithProofBudgetIsProduction(t *testing.T) {
	data, err := os.ReadFile("../../.workline/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	dev := cfg["roles"].(map[string]any)["developer"].(map[string]any)["settings"].(map[string]any)
	want, ok := dev["proof-seconds"]
	if !ok {
		t.Fatal("workline's config sets no developer proof-seconds")
	}
	delete(dev, "proof-seconds") // as a case's older config reads
	if got := withProofBudget(cfg)["roles"].(map[string]any)["developer"].(map[string]any)["settings"].(map[string]any)["proof-seconds"]; got != want {
		t.Errorf("withProofBudget gives %v, workline's config %v: the evaluation measures off production", got, want)
	}
}

// TestAgentCLI: a measure whose agent or judge is claude records the CLI
// that plays it, read from `claude --version`, and fails when it cannot;
// another agent asks nothing of it. No agent.
func TestAgentCLI(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '2.1.341 (Claude Code)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, tc := range []struct{ eval, judge, want string }{
		{"claude", "", "2.1.341"}, {"cmd:./agent.sh", "claude:opus", "2.1.341"}, {"cmd:./agent.sh", "", ""},
	} {
		t.Setenv("WORKLINE_EVAL", tc.eval)
		t.Setenv("WORKLINE_JUDGE", tc.judge)
		if got, err := agentCLI(); err != nil || got != tc.want {
			t.Errorf("%s, judge %q: %q %v, want %q", tc.eval, tc.judge, got, err, tc.want)
		}
	}
	t.Setenv("WORKLINE_EVAL", "claude")
	t.Setenv("PATH", t.TempDir())
	if _, err := agentCLI(); err == nil {
		t.Error("no claude on PATH: a version read")
	}
}
