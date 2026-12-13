package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// What a lens answered on PR #137, in the shapes that broke it (#138): a
// text starting with a backtick, written plain, does not read; the same
// text as a block scalar reads exactly as written — quotes, fences, `: `
// and ` #` included — the answer's point being to quote code exactly.
func TestProposalsFromCodeInText(t *testing.T) {
	plain := "- finding:\n    severity: nit\n    title: The agreed proposal is read from the first fence\n" +
		"    why: `ProposalComment` writes the agent's text before the engine's block\n" +
		"    cause: {path: internal/backlog/backlog.go, quote: \"if strings.HasPrefix(l, \\\"```\\\") {\"}\n"
	if _, _, err := proposalsFrom(plain); err == nil || !strings.Contains(err.Error(), "cannot start any token") {
		t.Fatalf("a plain text starting with a backtick read: %v", err)
	}
	why := "`ProposalComment` writes the agent's `Why` first: if it holds a\n```yaml\nfence, # the engine reads that one\n"
	quote := "if strings.HasPrefix(l, \"```\") {\n\tfirst = i // a fence: the answer's\n"
	block := "- finding:\n    severity: nit\n    title: \"The agreed proposal: read from the first fence\"\n" +
		"    why: |\n" + indent(why) + "    cause:\n      path: internal/backlog/backlog.go\n      quote: |\n" + indent(quote)
	got, _, err := proposalsFrom(block)
	if err != nil {
		t.Fatalf("a block scalar did not read: %v", err)
	}
	var list []map[string]map[string]any
	if err := yaml.Unmarshal(got, &list); err != nil {
		t.Fatal(err)
	}
	f := list[0]["finding"]
	if f["why"] != why || f["cause"].(map[string]any)["quote"] != quote {
		t.Errorf("the text did not read as written: %q, %q", f["why"], f["cause"])
	}
	// Its first line starting with a tab, the reader takes it for
	// indentation: the engine says the block's indentation (Mend).
	if got, _, err := proposalsFrom("- note: |\n    \tx\n"); err != nil || string(got) != "- note: |2\n    \tx\n" {
		t.Errorf("a block scalar starting with a tab: %q, %v", got, err)
	}
}

func indent(s string) string {
	var b strings.Builder
	for _, l := range strings.SplitAfter(s, "\n") {
		if l != "" {
			b.WriteString("        " + l)
		}
	}
	return b.String()
}

func TestProposalsFrom(t *testing.T) {
	moved := "- patch: |\n    --- a/d.md\n    +++ b/d.md\n    @@ -1,3 +0,0 @@\n    -```\n    -run it\n    -```\n"
	for _, c := range []struct{ name, answer, want string }{
		{"plain", "- note: done\n", "note: done"},
		{"fenced", "```yaml\n- note: done\n```\n", "note: done"},
		{"prose around a fence", "Here it is:\n```yaml\n- note: done\n```\nThat is all.", "note: done"},
		{"a code block inside a patch", moved, "-run it"},
		{"a fenced answer holding a code block", "```yaml\n" + moved + "```\n", "-run it"},
	} {
		got, _, err := proposalsFrom(c.answer)
		if err != nil || !strings.Contains(string(got), c.want) {
			t.Errorf("%s: %q, %v", c.name, got, err)
		}
	}
	if got, _, err := proposalsFrom(" []\n"); err != nil || string(got) != "[]\n" {
		t.Errorf("an empty list is an answer proposing nothing: %q, %v", got, err)
	}
	if _, _, err := proposalsFrom("I could not decide."); err == nil {
		t.Error("prose alone is not a proposal")
	}
}

func TestClaudeAnswer(t *testing.T) {
	var call Call
	r, ok := claudeAnswer([]byte(`{"result":"- ok: 1","is_error":false,"total_cost_usd":0.0134,
		"modelUsage":{"claude-sonnet-5":{"inputTokens":9,"cacheReadInputTokens":6000,"cacheCreationInputTokens":400,"outputTokens":900},
		"claude-haiku-4-5-20251001":{"inputTokens":100,"outputTokens":40}}}`), &call)
	if !ok || r.Result != "- ok: 1" || call.Model != "claude-sonnet-5" || call.CostUSD != 0.0134 ||
		call.TokensIn != 6509 || call.TokensCached != 6000 || call.TokensCacheW != 400 || call.TokensOut != 940 ||
		call.Fresh() != 1449 { // 9 + 400 + 100 in, 940 out: the cache reads apart
		t.Errorf("got %+v, %+v, %v", r, call, ok)
	}
	// Sonnet asked and answering "[]" in 10 tokens, the side Haiku writing
	// 40: Sonnet answered (the evaluation's clean rename, #126).
	short := Call{Asked: "sonnet"}
	claudeAnswer([]byte(`{"result":"[]","modelUsage":{"claude-haiku-4-5-20251001":{"inputTokens":300,"outputTokens":40},
		"claude-sonnet-5-5":{"inputTokens":4000,"outputTokens":10}}}`), &short)
	if short.Model != "claude-sonnet-5-5" || short.TokensOut != 50 {
		t.Errorf("a short answer: %+v", short)
	}
	// No model asked by name: the one writing the most.
	free := Call{}
	claudeAnswer([]byte(`{"result":"[]","modelUsage":{"claude-haiku-4-5-20251001":{"outputTokens":40},"claude-sonnet-5-5":{"outputTokens":10}}}`), &free)
	if free.Model != "claude-haiku-4-5-20251001" {
		t.Errorf("no model asked: %+v", free)
	}
	if _, ok := claudeAnswer([]byte("- ok: 1"), &call); ok {
		t.Error("plain text read as Claude's JSON")
	}
}

func TestParseClaude(t *testing.T) {
	for spec, want := range map[string]claude{
		"claude":                      {},
		"claude:opus":                 {model: "opus"},
		"claude:claude-sonnet-5@high": {model: "claude-sonnet-5", effort: "high"},
		"claude:@max":                 {effort: "max"},
	} {
		a, err := Parse(spec)
		if err != nil || a != want {
			t.Errorf("%s: got %#v, %v", spec, a, err)
		}
	}
	for _, spec := range []string{"claude:", "claude:opus@loud"} {
		if _, err := Parse(spec); err == nil {
			t.Errorf("%s: accepted", spec)
		}
	}
}

// An answer whose text before the list may be a proposal is refused,
// never cut: a tester's patch written with no `- ` (a DomoticsCore
// issue's answer, its test file left out, shaped as its log quotes it),
// before or after a fenced list, or prose that names a kind's key. Asked
// again, told why.
func TestProposalsFromTextBeforeTheListRefused(t *testing.T) {
	for _, answer := range []string{
		"patch:\n  file: test/test_a.cpp\n  content: |\n    void test_a() {}\n- note: \"assumes: a\"\n",
		"patch:\n  file: test/test_a.cpp\n  content: x\n\n```yaml\n- note: \"assumes: a\"\n```\n",
		"```yaml\n- note: \"assumes: a\"\n```\n\n- patch:\n    file: test/test_a.cpp\n    content: x\n",
		"Here are the tests.\n  covers: {scenario: A, tests: [a]}\n- patch:\n    file: test/test_a.cpp\n    content: x\n",
	} {
		if out, mended, err := proposalsFrom(answer, "patch", "note", "covers"); err == nil {
			t.Errorf("an answer opening on text before its list was read, %q mended, to %.200s", mended, out)
		}
	}
}

// An answer that opens on prose, then its list, is read from its first
// item, the prose said as skipped (trial #55's line of prose; 1 of the 8
// unreadable answers of the tester's 12-11 held-out run).
func TestProposalsFromProseBeforeTheListRead(t *testing.T) {
	prose, err := os.ReadFile("../../../tests/conformance/fixtures/agents/dc55-tester-try2-answer2.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, answer := range []string{
		string(prose),
		"I wrote two tests.\n\n- **Approach:** each drives the real code.\n\n- patch:\n    file: test/test_a.sh\n    content: |\n      true\n- covers: {scenario: A, tests: [test_a]}\n",
	} {
		out, mended, err := proposalsFrom(answer, "patch", "note", "covers")
		if err != nil || len(mended) == 0 || !strings.HasPrefix(mended[0], "prose before the list") || !strings.HasPrefix(string(out), "- patch:") {
			t.Errorf("an answer opening on prose was not read from its list: %v, %q\n%.200s", err, mended, out)
		}
	}
}

// The tester's answer on trial #55, as it came (#1148): it writes a
// `file:` and a `content:` beside each new file's patch. It is read, its
// patches whole.
func TestProposalsFromRealTesterAnswers(t *testing.T) {
	for _, c := range []struct{ file, said string }{
		{"../../../tests/conformance/fixtures/agents/dc55-tester-try2-answer1.txt", "a `content:` beside its patch"},
	} {
		data, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		out, mended, err := proposalsFrom(string(data), "patch", "note")
		if err != nil {
			t.Errorf("%s: refused: %v", c.file, err)
			continue
		}
		var list []map[string]any
		if err := yaml.Unmarshal(out, &list); err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		patches := 0
		for i, m := range list {
			if _, note := m["note"]; note && len(m) == 1 {
				continue
			}
			patches++
			if diff, _ := m["patch"].(string); len(m) != 1 || !strings.HasPrefix(diff, "--- /dev/null\n+++ b/DomoticsCore-WebUI/test/") {
				t.Errorf("%s: proposal %d = %.200v", c.file, i+1, m)
			}
		}
		if patches != 2 {
			t.Errorf("%s: %d patches, want 2", c.file, patches)
		}
		if !strings.Contains(strings.Join(mended, "\n"), c.said) {
			t.Errorf("%s: mended %q, want %q said", c.file, mended, c.said)
		}
	}
}

// What the diff says already is dropped beside it; what says otherwise,
// or an answer holding no list, is refused, named (#1148).
func TestProposalsFromBesideAPatch(t *testing.T) {
	diff := "  patch: |\n    --- /dev/null\n    +++ b/t/a_test.sh\n    @@ -0,0 +1 @@\n    +echo a\n"
	if _, mended, err := proposalsFrom("-" + diff[1:] + "  file: t/a_test.sh\n"); err != nil || len(mended) != 1 {
		t.Errorf("a file the patch names: %v, %q", err, mended)
	}
	for _, c := range []struct{ answer, want string }{
		{"-" + diff[1:] + "  file: t/b_test.sh\n", "proposal 1: its `file:` (t/b_test.sh) beside its patch is not a file the patch changes (t/a_test.sh)"},
		{"-" + diff[1:] + "  content: echo b\n", "proposal 1: its `content:` beside its patch is not the text the patch gives a new file"},
		{"I could not write a test.\nThe code has none.\n", "expected a YAML list of proposals"},
		{"- note: x\n  colour: red\n", "colour is no kind"},
	} {
		if _, _, err := proposalsFrom(c.answer); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.answer, err, c.want)
		}
	}
}

// An item holding several keys where one kind goes is refused, the reader
// told where they go: a lens wrote a finding's `decision` and `cause` as an
// item of their own (#490, #492) and, told only to send valid YAML, sent
// it again so.
func TestProposalsFromSaysWhereKeysGo(t *testing.T) {
	for _, c := range []struct{ answer, want string }{
		{"- note: x\n- decision: \"Should it be 0?\"\n  cause: {path: \"#4\", quote: left open}\n",
			"proposal 2 holds 2 kinds (cause, decision); each holds exactly one: cause and decision are no kind, but keys of a `finding`, written under `- finding:`, indented, beside its other keys"},
		{"- finding: {title: t}\n  decision: \"Should it be 0?\"\n",
			"proposal 1 holds 2 kinds (decision, finding); each holds exactly one: decision is no kind, but a key of a `finding`"},
		{"- comment: hello\n  label: {add: [bug]}\n", "proposal 1 holds 2 kinds (comment, label); each holds exactly one: write each as an item of its own"},
		{"- note: hello\n  colour: red\n", "colour is no kind, but a key of a proposal, written under its kind, indented, as the answer's shape shows it"},
		{"- note: hello\n  why: because\n", "why is no kind, but a key of a proposal, written under its kind"}, // a key of many kinds
		{"- {}\n", "proposal 1 holds no kind; each holds exactly one"},
		// A cause's key beside its finding goes under the cause, not beside
		// the finding's keys: no finding named.
		{"- finding: {title: t}\n  path: a.go\n", "path is no kind, but a key of a proposal, written under its kind"},
	} {
		if _, _, err := proposalsFrom(c.answer); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.answer, err, c.want)
		}
	}
	// Only a kind the role writes is named: a role writing no finding is not
	// told to write one.
	answer := "- note: x\n  cause: {path: a.go, quote: x}\n"
	if _, _, err := proposalsFrom(answer, "note", "comment"); err == nil || strings.Contains(err.Error(), "finding") ||
		!strings.Contains(err.Error(), "cause is no kind, but a key of a proposal") {
		t.Errorf("a role writing no finding: %v", err)
	}
	if _, _, err := proposalsFrom(answer, "finding", "note"); err == nil || !strings.Contains(err.Error(), "under `- finding:`") {
		t.Errorf("a role writing findings: %v", err)
	}
	if _, _, err := proposalsFrom("- finding: {title: t}\n  path: a.go\n", "finding"); err == nil || strings.Contains(err.Error(), "`finding`") {
		t.Errorf("a cause's key told to go beside the finding's: %v", err)
	}
}

// The keys of a shape's top, its comment's included; not a nested map's,
// nor a word in a quoted text.
func TestShapeKeys(t *testing.T) {
	top := shapeKeys(contracts["finding"])
	for _, k := range []string{"lens", "severity", "title", "why", "cause", "symptom", "fix", "seen", "claim", "decision"} {
		if !top[k] {
			t.Errorf("%s is a finding's key", k)
		}
	}
	for _, k := range []string{"path", "quote", "line", "words"} {
		if top[k] {
			t.Errorf("%s is no key at a finding's top", k)
		}
	}
	if keys := shapeKeys(`- refine: {issue: 12, need: "one line: who needs what"}`); keys["line"] || !keys["need"] {
		t.Errorf("a word in a quoted text read as a key: %v", keys)
	}
}

// TestClaudeStream: in a worktree, claude's stream-json is read for its
// result, as its JSON would be, and the tools it used are counted.
func TestClaudeStream(t *testing.T) {
	stream := `{"type":"system","subtype":"init"}
{"type":"assistant","message":{"content":[{"type":"text","text":"x"},{"type":"tool_use","name":"Read"}]}}
{"type":"user","message":{"content":[{"type":"tool_result"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"},{"type":"tool_use","name":"Read"}]}}
{"type":"result","subtype":"success","num_turns":3,"result":"[]","modelUsage":{"claude-sonnet-5":{"inputTokens":10,"outputTokens":5}}}
`
	result, tools, _ := claudeStream([]byte(stream))
	var call Call
	r, ok := claudeAnswer(result, &call)
	if !ok || r.Result != "[]" || call.Turns != 3 || call.TokensIn+call.TokensOut != 15 {
		t.Errorf("the result not read: %+v, %+v", r, call)
	}
	if len(tools) != 2 || tools["Read"] != 2 || tools["Bash"] != 1 {
		t.Errorf("tools counted %v, want Read 2, Bash 1", tools)
	}
	if out, _, _ := claudeStream([]byte("not json")); string(out) != "not json" {
		t.Errorf("no result message: stdout not kept as it came: %q", out)
	}
}

// TestReadsFiles: only claude, by any of its specs, is given a read tree
// (ADR-0063 §8); a look-alike is not.
func TestReadsFiles(t *testing.T) {
	for spec, want := range map[string]bool{
		"claude": true, "claude:sonnet": true, "claude:sonnet@high": true, "claude:@low": true,
		"claudex": false, "cmd:claude -p": false, "fake:x": false, "none": false, "": false,
	} {
		if got := ReadsFiles(spec); got != want {
			t.Errorf("ReadsFiles(%q) = %v, want %v", spec, got, want)
		}
	}
}

// TestReadLog: the files claude's Read tool was given in its read tree
// are logged once each, in order, with the blob the tree's commit holds
// (ADR-0063 §3); a folder, a file not there or one out of the tree with
// none.
func TestReadLog(t *testing.T) {
	stream := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.txt"}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Grep","input":{"pattern":"x"}},{"type":"tool_use","name":"Read","input":{"file_path":"a.txt"}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/etc/hostname"}},{"type":"tool_use","name":"Read","input":{"file_path":"gone.txt"}}]}}
{"type":"result","subtype":"success","result":"[]"}
`
	_, tools, read := claudeStream([]byte(stream))
	if tools["Read"] != 4 || !slices.Equal(read, []string{"a.txt", "/etc/hostname", "gone.txt"}) {
		t.Fatalf("reads %v (tools %v), want a.txt, /etc/hostname, gone.txt once each", read, tools)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "a.txt"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "a"}} {
		if out, err := exec.Command("git", append([]string{"-C", tree}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	read[0] = filepath.Join(tree, "a.txt") // as claude gives it: absolute
	got := readLog(tree, read)
	want := []string{"78981922613b2afb6025042ff6bd878ac1994e85 a.txt", "- /etc/hostname", "- gone.txt"}
	if !slices.Equal(got, want) {
		t.Errorf("read log %q, want %q", got, want)
	}
}

// A call with no tools gets the role's shared part, its instruction
// among it, as Claude Code's system prompt, in the file its flag names:
// tens of kilobytes never go on the command line, past what Windows
// passes to an npm claude.cmd. The task alone is on stdin (#1128).
func TestClaudeSystemPromptInAFile(t *testing.T) {
	bin, dump := t.TempDir(), t.TempDir()
	fake := "#!/bin/sh\nfor a in \"$@\"; do echo \"[$a]\"; done > \"$DUMP/args\"\n" +
		"next=\nfor a in \"$@\"; do [ -z \"$next\" ] || cat \"$a\" > \"$DUMP/system\"; next=; [ \"$a\" != --system-prompt-file ] || next=1; done\n" +
		"cat > \"$DUMP/stdin\"\necho '{\"result\":\"[]\",\"modelUsage\":{}}'\n"
	must(t, os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DUMP", dump)
	dir, runDir := t.TempDir(), t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Refine each issue."), 0o644))
	for _, d := range []string{"in", "out"} {
		must(t, os.MkdirAll(filepath.Join(runDir, d), 0o755))
	}
	must(t, os.WriteFile(filepath.Join(runDir, "in", "task.md"), []byte("#41 Login fails on Safari"), 0o644))
	req := Request{RunDir: runDir, Repo: t.TempDir(), Role: &role.Role{Name: "product-owner", Dir: dir, Intentions: []string{"note"}}}
	if _, err := (claude{}).Propose(req); err != nil {
		t.Fatal(err)
	}
	want, user, err := Prompt(req)
	must(t, err)
	args, _ := os.ReadFile(filepath.Join(dump, "args"))
	system, _ := os.ReadFile(filepath.Join(dump, "system"))
	stdin, _ := os.ReadFile(filepath.Join(dump, "stdin"))
	if !strings.Contains(string(args), "[--system-prompt-file]") || strings.Contains(string(args), "Refine each issue.") {
		t.Errorf("the system prompt is not passed in a file:\n%s", args)
	}
	if string(system) != want || !strings.Contains(string(system), "Refine each issue.") {
		t.Errorf("the system prompt's file is not the role's shared part:\n%s", system)
	}
	if string(stdin) != user || strings.Contains(string(stdin), "Refine each issue.") {
		t.Errorf("stdin is not the task alone:\n%s", stdin)
	}
}
