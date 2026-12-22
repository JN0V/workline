package fingerprint

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// tree writes a small module shaped as workline: an engine binary that
// imports two measured roles' code and embeds their files, a helper
// role, the harness and the held-out set.
func tree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":                                   "module example.com/w\n\ngo 1.22\n",
		"embed.go":                                 "package w\n\nimport \"embed\"\n\n//go:embed roles/*/role.yaml all:roles/*/prompts\nvar Roles embed.FS\n",
		"cmd/workline/main.go":                     "package main\n\nimport (\n\t_ \"example.com/w\"\n\t_ \"example.com/w/roles/dev/code\"\n\t_ \"example.com/w/roles/rev/code\"\n)\n\nfunc main() {}\n",
		"cmd/workline/main_test.go":                "package main\n",
		"internal/engine/engine.go":                "package engine\n\nconst A = 1\n",
		"internal/engine/engine_test.go":           "package engine\n",
		"internal/doctor/doctor.go":                "package doctor\n", // in no binary's import: not hashed
		"roles/dev/code/dev.go":                    "package code\n\nimport _ \"example.com/w/internal/engine\"\n",
		"roles/dev/code/dev_test.go":               "package code\n",
		"roles/dev/role.yaml":                      "name: dev\n",
		"roles/dev/prompts/task.md":                "Build it.\n",
		"roles/dev/README.md":                      "# dev\n",
		"roles/dev/docs/status.md":                 "beta\n",
		"roles/rev/code/rev.go":                    "package code\n",
		"roles/rev/role.yaml":                      "name: rev\n",
		"roles/rev/prompts/task.md":                "Review it.\n",
		"roles/judge/role.yaml":                    "name: judge\n",
		"roles/judge/prompts/task.md":              "Judge it.\n",
		"tests/evaluation/eval_test.go":            "package evaluation\n",
		"tests/evaluation/round_test.go":           "package evaluation\n",
		"tests/evaluation/round/main.go":           "package main\n",
		"tests/evaluation/heldout/dev/wl-1-a.yaml": "about: a\n",
		"tests/evaluation/heldout/dev/wl-2-b.yaml": "about: b\n",
		"tests/evaluation/heldout/rev/wl-3-c.yaml": "about: c\n",
		"tests/evaluation/heldout/reference.yaml": "dev/wl-1-a:\n  verdict: send-back\n  by: two judges\n  said: fix it\n  grade:\n  - judge: '[x] does it?'\n" +
			"dev/wl-2-b:\n  verdict: accept\n  grade:\n  - judge: '[y] does it?'\n" +
			"rev/wl-3-c:\n  verdict: accept\n  grade:\n  - judge: '[z] does it?'\n",
	}
	for name, body := range files {
		write(t, root, name, body)
	}
	return root
}

func write(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// prints is each case's fingerprint, the tree as it is; "cli=<version>"
// among env names the agent's CLI.
func prints(t *testing.T, root string, env ...string) map[string]Parts {
	t.Helper()
	cli := ""
	var vars []string
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "cli="); ok {
			cli = v
		} else {
			vars = append(vars, e)
		}
	}
	s, err := New(root, vars, cli)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Parts{}
	for _, c := range []string{"dev/wl-1-a", "dev/wl-2-b", "rev/wl-3-c"} {
		p, err := s.Case(c)
		if err != nil {
			t.Fatal(err)
		}
		out[c] = p
	}
	return out
}

func TestFingerprint(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	base := tree(t)
	before := prints(t, base, "WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:opus")
	if s := before["dev/wl-1-a"].String(); !regexp.MustCompile(`^role=[0-9a-f]{8} engine=[0-9a-f]{8} harness=[0-9a-f]{8} case=[0-9a-f]{8} settings=[0-9a-f]{8}$`).MatchString(s) {
		t.Fatalf("a fingerprint reads role=… engine=… harness=… case=… settings=…, 8 hex each: %q", s)
	}
	if before["dev/wl-1-a"].Case == before["dev/wl-2-b"].Case {
		t.Error("two cases, one case part")
	}
	if before["dev/wl-1-a"].Role == before["rev/wl-3-c"].Role {
		t.Error("two roles, one role part")
	}

	for _, tc := range []struct {
		name, file, body string
		env              []string
		changed          map[string]string // case → the part that moves; every other part, every other case, unmoved
	}{
		{name: "the role's prompt", file: "roles/dev/prompts/task.md", body: "Build it well.\n",
			changed: map[string]string{"dev/wl-1-a": "role", "dev/wl-2-b": "role"}},
		{name: "the role's code", file: "roles/dev/code/dev.go", body: "package code\n\nimport _ \"example.com/w/internal/engine\"\n\nconst B = 2\n",
			changed: map[string]string{"dev/wl-1-a": "role", "dev/wl-2-b": "role"}},
		{name: "the role's settings, which another measured role may read", file: "roles/dev/role.yaml", body: "name: dev\nbudget: 2\n",
			changed: map[string]string{"dev/wl-1-a": "role", "dev/wl-2-b": "role", "rev/wl-3-c": "engine"}},
		{name: "another measured role's prompt", file: "roles/rev/prompts/task.md", body: "Review it hard.\n",
			changed: map[string]string{"rev/wl-3-c": "role"}},
		{name: "a helper role's prompt, the engine's for every measured role", file: "roles/judge/prompts/task.md", body: "Judge it hard.\n",
			changed: map[string]string{"dev/wl-1-a": "engine", "dev/wl-2-b": "engine", "rev/wl-3-c": "engine"}},
		{name: "the engine's code", file: "internal/engine/engine.go", body: "package engine\n\nconst A = 2\n",
			changed: map[string]string{"dev/wl-1-a": "engine", "dev/wl-2-b": "engine", "rev/wl-3-c": "engine"}},
		{name: "go.mod", file: "go.mod", body: "module example.com/w\n\ngo 1.23\n",
			changed: map[string]string{"dev/wl-1-a": "engine", "dev/wl-2-b": "engine", "rev/wl-3-c": "engine"}},
		{name: "the harness", file: "tests/evaluation/eval_test.go", body: "package evaluation\n\nconst judgePrompt = \"x\"\n",
			changed: map[string]string{"dev/wl-1-a": "harness", "dev/wl-2-b": "harness", "rev/wl-3-c": "harness"}},
		{name: "the round's scorer, out of the harness", file: "tests/evaluation/round_test.go", body: "package evaluation\n\nconst roundArm = \"x\"\n", changed: map[string]string{}},
		{name: "the round's tool, out of the harness", file: "tests/evaluation/round/main.go", body: "package main\n\nfunc main() {}\n", changed: map[string]string{}},
		{name: "a case file", file: "tests/evaluation/heldout/dev/wl-1-a.yaml", body: "about: a, rebuilt\n",
			changed: map[string]string{"dev/wl-1-a": "case"}},
		{name: "a case's points", file: "tests/evaluation/heldout/reference.yaml",
			body: "dev/wl-1-a:\n  verdict: send-back\n  by: two judges\n  said: fix it\n  grade:\n  - judge: '[x] does it, read anew?'\n" +
				"dev/wl-2-b:\n  verdict: accept\n  grade:\n  - judge: '[y] does it?'\n" +
				"rev/wl-3-c:\n  verdict: accept\n  grade:\n  - judge: '[z] does it?'\n",
			changed: map[string]string{"dev/wl-1-a": "case"}},
		{name: "a case's verdict", file: "tests/evaluation/heldout/reference.yaml",
			body: "dev/wl-1-a:\n  verdict: send-back\n  by: two judges\n  said: fix it\n  grade:\n  - judge: '[x] does it?'\n" +
				"dev/wl-2-b:\n  verdict: pending\n  grade:\n  - judge: '[y] does it?'\n" +
				"rev/wl-3-c:\n  verdict: accept\n  grade:\n  - judge: '[z] does it?'\n",
			changed: map[string]string{"dev/wl-2-b": "case"}},
		{name: "who judged a case and the owner's words, which no scorer reads", file: "tests/evaluation/heldout/reference.yaml",
			body: "dev/wl-1-a:\n  verdict: send-back\n  by: two judges, then the owner\n  said: fix it now\n  act-not-fault: later round\n  grade:\n  - judge: '[x] does it?'\n" +
				"dev/wl-2-b:\n  verdict: accept\n  grade:\n  - judge: '[y] does it?'\n" +
				"rev/wl-3-c:\n  verdict: accept\n  grade:\n  - judge: '[z] does it?'\n",
			changed: map[string]string{}},
		{name: "a role's README, docs and tests", file: "roles/dev/README.md", body: "# dev, more\n", changed: map[string]string{}},
		{name: "a role's status", file: "roles/dev/docs/status.md", body: "stable\n", changed: map[string]string{}},
		{name: "a role's unit test", file: "roles/dev/code/dev_test.go", body: "package code\n\nfunc x() {}\n", changed: map[string]string{}},
		{name: "the engine's unit test", file: "internal/engine/engine_test.go", body: "package engine\n\nfunc x() {}\n", changed: map[string]string{}},
		{name: "a package the binary does not import", file: "internal/doctor/doctor.go", body: "package doctor\n\nconst D = 1\n", changed: map[string]string{}},
		{name: "a doc", file: "docs/x.md", body: "x\n", changed: map[string]string{}},
		{name: "the judge asked", env: []string{"WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:fable"},
			changed: map[string]string{"dev/wl-1-a": "settings", "dev/wl-2-b": "settings", "rev/wl-3-c": "settings"}},
		{name: "the agent asked", env: []string{"WORKLINE_EVAL=claude:sonnet", "WORKLINE_JUDGE=claude:opus"},
			changed: map[string]string{"dev/wl-1-a": "settings", "dev/wl-2-b": "settings", "rev/wl-3-c": "settings"}},
		{name: "an arm's setting", env: []string{"WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:opus", "WORKLINE_EVAL_REVIEWER={lenses-together: false}"},
			changed: map[string]string{"dev/wl-1-a": "settings", "dev/wl-2-b": "settings", "rev/wl-3-c": "settings"}},
		{name: "the agent's CLI", env: []string{"WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:opus", "cli=2.1.345"},
			changed: map[string]string{"dev/wl-1-a": "settings", "dev/wl-2-b": "settings", "rev/wl-3-c": "settings"}},
		{name: "an engine setting the binary reads", env: []string{"WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:opus", "WORKLINE_AI_WAITS=ready"},
			changed: map[string]string{"dev/wl-1-a": "settings", "dev/wl-2-b": "settings", "rev/wl-3-c": "settings"}},
		{name: "a roles folder the binary is pointed at", env: []string{"WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:opus", "WORKLINE_ROLES_DIR=/elsewhere"},
			changed: map[string]string{"dev/wl-1-a": "settings", "dev/wl-2-b": "settings", "rev/wl-3-c": "settings"}},
		{name: "where rows go, the run's name, an empty setting and the rest of the environment",
			env: []string{"WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:opus", "WORKLINE_EVAL_RUN=48014633902-2", "WORKLINE_EVAL_RESULTS=/tmp/r.tsv",
				"WORKLINE_EVAL_KEEP=/tmp/k", "WORKLINE_EVAL_FINDINGS=/tmp/f", "WORKLINE_EVAL_ARM=soft", "WORKLINE_JUDGE_AT_LEAST=", "HOME=/x", "WORKLINE_FREE_TRANSCRIPTS=/t"},
			changed: map[string]string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := base
			env := tc.env
			if tc.file != "" {
				root = tree(t)
				write(t, root, tc.file, tc.body)
			}
			if env == nil {
				env = []string{"WORKLINE_EVAL=claude", "WORKLINE_JUDGE=claude:opus"}
			}
			after := prints(t, root, env...)
			for c, was := range before {
				now := after[c]
				for _, part := range []string{"role", "engine", "harness", "case", "settings"} {
					moved := was.get(part) != now.get(part)
					if want := tc.changed[c] == part; moved != want {
						t.Errorf("%s, %s part: moved %v, want %v", c, part, moved, want)
					}
				}
			}
		})
	}
}

func TestFingerprintFailsLoud(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	root := tree(t)
	s, err := New(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Case("dev/wl-9-none"); err == nil {
		t.Error("a case with no file has no fingerprint")
	}
	write(t, root, "tests/evaluation/heldout/dev/wl-9-unjudged.yaml", "about: n\n")
	if _, err := s.Case("dev/wl-9-unjudged"); err == nil || !strings.Contains(err.Error(), "reference") {
		t.Errorf("a case with no reference has no fingerprint: %v", err)
	}
	write(t, root, "internal/engine/engine.go", "package engine\n\nimport _ \"example.com/w/internal/missing\"\n")
	if _, err := New(root, nil, ""); err == nil {
		t.Error("an engine go list cannot read gives no fingerprint")
	}
	if _, err := New(t.TempDir(), nil, ""); err == nil {
		t.Error("a folder with no engine gives no fingerprint")
	}
}

// TestFingerprintParallel: TestHeldOut asks each case's fingerprint from
// its own parallel subtest; run with -race.
func TestFingerprintParallel(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	s, err := New(tree(t), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"dev/wl-1-a", "rev/wl-3-c"} {
		t.Run(c, func(t *testing.T) {
			t.Parallel()
			for range 20 {
				if _, err := s.Case(c); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

// TestFingerprintPlatform: the files of the runner's platform, wherever
// it is computed; an edit to another platform's file moves nothing.
func TestFingerprintPlatform(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	root := tree(t)
	write(t, root, "internal/engine/group_unix.go", "//go:build unix\n\npackage engine\n")
	write(t, root, "internal/engine/group_windows.go", "package engine\n")
	here := prints(t, root)
	t.Setenv("GOOS", "windows")
	t.Setenv("GOARCH", "arm64")
	if there := prints(t, root); there["dev/wl-1-a"] != here["dev/wl-1-a"] {
		t.Errorf("computed on another platform: %v, here %v", there["dev/wl-1-a"], here["dev/wl-1-a"])
	}
	write(t, root, "internal/engine/group_windows.go", "package engine\n\nconst W = 1\n")
	if after := prints(t, root); after["dev/wl-1-a"] != here["dev/wl-1-a"] {
		t.Error("an edit to a windows file moved the linux runner's fingerprint")
	}
	write(t, root, "internal/engine/group_unix.go", "//go:build unix\n\npackage engine\n\nconst U = 1\n")
	if after := prints(t, root); after["dev/wl-1-a"].Engine == here["dev/wl-1-a"].Engine {
		t.Error("an edit to a unix file left the engine part")
	}
}

func TestScored(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	root := tree(t)
	write(t, root, "tests/evaluation/heldout/dev/wl-4-out.yaml", "about: d\n")
	write(t, root, "tests/evaluation/heldout/dev/wl-5-split.yaml", "about: e\n")
	write(t, root, "tests/evaluation/heldout/dev/wl-6-ok.yaml", "about: f\n")
	write(t, root, "tests/evaluation/heldout/reference.yaml", "dev/wl-1-a: {verdict: send-back}\ndev/wl-2-b: {verdict: pending}\ndev/wl-4-out: {verdict: out}\ndev/wl-5-split: {verdict: split}\ndev/wl-6-ok: {verdict: accept}\nrev/wl-3-c: {verdict: accept}\n")
	s, err := New(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Scored("dev"); err != nil || strings.Join(got, " ") != "dev/wl-1-a dev/wl-6-ok" {
		t.Errorf("scored %v %v: the cases send-back or accept, none pending, split or out", got, err)
	}
	if _, err := s.Scored("nobody"); err == nil {
		t.Error("a role with no case scores nothing, said")
	}
}

func TestParse(t *testing.T) {
	p := Parts{"aaaaaaaa", "bbbbbbbb", "cccccccc", "dddddddd", "eeeeeeee"}
	got, ok := Parse(p.String())
	if !ok || got != p {
		t.Errorf("Parse(String()) = %v %v, want %v", got, ok, p)
	}
	for _, bad := range []string{"", "role=a", "role=a engine=b harness=c case=d", "x=1 engine=b harness=c case=d settings=e"} {
		if _, ok := Parse(bad); ok {
			t.Errorf("Parse(%q) read", bad)
		}
	}
	q := p
	q.Engine, q.Case = "ffffffff", "00000000"
	if d := p.Differ(q); strings.Join(d, ",") != "engine,case" {
		t.Errorf("Differ = %v", d)
	}
}

// TestMeasuredRolesApart holds the cut the engine part makes on this
// repository: a measured role's run reads no other measured role's code
// nor prompts, so they are left out of its fingerprint. Its code, with
// its own packages below roles/<role>/code, imports no other role's
// code, and loads no other measured role by name but the developer the
// tester, for its settings (role.yaml, kept).
func TestMeasuredRolesApart(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	root := filepath.Join("..", "..", "..")
	held, err := os.ReadDir(filepath.Join(root, "tests", "evaluation", "heldout"))
	if err != nil {
		t.Fatal(err)
	}
	var measured []string
	for _, d := range held {
		if d.IsDir() {
			measured = append(measured, d.Name())
		}
	}
	if len(measured) < 4 {
		t.Fatalf("measured roles: %v", measured)
	}
	allowed := map[string]bool{"developer→tester": true}
	load := regexp.MustCompile(`role\.Load\([^,]+,\s*"([a-z-]+)"\)`)
	for _, m := range measured {
		cmd := exec.Command("go", "list", "-deps", "./roles/"+m+"/code")
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: go list: %v", m, err)
		}
		for _, p := range strings.Fields(string(out)) {
			if rest, ok := strings.CutPrefix(p, "github.com/JN0V/workline/roles/"); ok && rest != m+"/code" && !strings.HasPrefix(rest, m+"/code/") {
				t.Errorf("%s's code imports %s: its fingerprint would miss it", m, p)
			}
		}
		files, _ := filepath.Glob(filepath.Join(root, "roles", m, "code", "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range load.FindAllStringSubmatch(string(data), -1) {
				if other := x[1]; other != m && slices.Contains(measured, other) && !allowed[m+"→"+other] {
					t.Errorf("%s loads the %s role (%s): its fingerprint would miss that role's prompts", m, other, filepath.Base(f))
				}
			}
		}
	}
}

// TestTesterRunsTheActs: Given this repository, When the tester's
// fingerprint is cut, Then the product owner's code is in its engine
// part, for its run applies the tester's verification; and no other
// measured role's part holds it.
func TestTesterRunsTheActs(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	s, err := New(filepath.Join("..", "..", ".."), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	var acts []string
	for _, f := range s.binary {
		if strings.HasPrefix(f, runsCode["tester"]) {
			acts = append(acts, f)
		}
	}
	if len(acts) == 0 {
		t.Fatalf("the binary holds no file under %s", runsCode["tester"])
	}
	for _, m := range s.measured {
		own, engine := s.split(m)
		for _, f := range acts {
			in := slices.Contains(own, f) || slices.Contains(engine, f)
			if want := m == "tester" || m == "product-owner"; in != want {
				t.Errorf("%s's fingerprint holds %s: %v, want %v", m, f, in, want)
			}
		}
	}
}

// TestSettingsKept: the settings part of a plain measure, agent claude
// and judge claude:opus with no CLI recorded, is the one the rows
// recorded before the CLI and the other WORKLINE_* variables were
// hashed hold: those rows still match what they measured.
func TestSettingsKept(t *testing.T) {
	if got := settings([]string{"WORKLINE_JUDGE=claude:opus", "WORKLINE_EVAL=claude", "WORKLINE_EVAL_RUN=1-1"}, ""); got != "a5c8609c" {
		t.Errorf("settings = %s, want a5c8609c as recorded", got)
	}
	if settings([]string{"WORKLINE_EVAL=claude"}, "2.1.341") == settings([]string{"WORKLINE_EVAL=claude"}, "") {
		t.Error("the CLI moves nothing")
	}
}

func TestCLI(t *testing.T) {
	for out, want := range map[string]string{"2.1.341 (Claude Code)\n": "2.1.341", "2.1.345\n": "2.1.345"} {
		if got, err := CLIVersion([]byte(out)); err != nil || got != want {
			t.Errorf("CLIVersion(%q) = %q %v, want %q", out, got, err, want)
		}
	}
	for _, bad := range []string{"", "Claude Code\n", "error: no login\n"} {
		if got, err := CLIVersion([]byte(bad)); err == nil {
			t.Errorf("CLIVersion(%q) = %q: read", bad, got)
		}
	}
	root := t.TempDir()
	if _, err := PinnedCLI(root); err == nil {
		t.Error("no workflow: a pin read")
	}
	write(t, root, ".github/workflows/eval-replay.yml", "      cli: {description: \"Claude Code version installed\", required: true, default: \"latest\"}\n")
	if _, err := PinnedCLI(root); err == nil {
		t.Error("an install unpinned: a pin read")
	}
	write(t, root, ".github/workflows/eval-replay.yml", "      cli: {description: \"Claude Code version installed\", required: true, default: \"2.1.341\"}\n")
	if got, err := PinnedCLI(root); err != nil || got != "2.1.341" {
		t.Errorf("PinnedCLI = %q %v", got, err)
	}
	if got, err := PinnedCLI("../../.."); err != nil {
		t.Errorf("this checkout's eval-replay.yml: PinnedCLI = %q %v: summary before reads no pin", got, err)
	}
}
