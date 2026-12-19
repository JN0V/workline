package tester

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// The fast path passes only what it is sure of: each error a missing name
// in a test of the change, the base lacking it, the issue naming it
// verbatim; with no issue, the change's code naming it. Anything else is
// the judge's, never a no of its own (ADR-0065).
func TestFast(t *testing.T) {
	r := &redFirst{issue: "Add `lostCount` to the statistics.", code: func() string { return "" },
		inBase: map[string]bool{"lostCount": false, "stubTwo": false, "count": true}}
	missing := func(name string) buildError {
		return buildError{file: "T.kt", msg: "Unresolved reference '" + name + "'.", inTest: true, missing: true, name: name}
	}
	for _, c := range []struct {
		about string
		errs  []buildError
		want  bool
	}{
		{"the issue's name, the base lacking it", []buildError{missing("lostCount"), missing("Stats::lostCount")}, true},
		{"a name the issue never names", []buildError{missing("lostCount"), missing("stubTwo")}, false},
		{"a name the base holds", []buildError{missing("count")}, false},
		{"another error", []buildError{missing("lostCount"), {file: "T.kt", msg: "Too many arguments", inTest: true}}, false},
		{"a missing name read with no name", []buildError{{file: "T.kt", msg: "cannot find symbol", inTest: true, missing: true}}, false},
		{"an error outside the tests", []buildError{{file: "Calc.kt", msg: "Unresolved reference 'lostCount'.", missing: false, name: "lostCount"}}, false},
		{"no error", nil, false},
	} {
		if got := r.fast(c.errs); got != c.want {
			t.Errorf("%s: fast = %v, want %v", c.about, got, c.want)
		}
	}
	noIssue := &redFirst{code: func() string { return "func Mul(a, b int) int { return a * b }" }, inBase: map[string]bool{"Mul": false}}
	if !noIssue.fast([]buildError{{file: "m_test.go", msg: "undefined: Mul", inTest: true, missing: true, name: "Mul"}}) {
		t.Error("no issue known: a name the change's code adds is red")
	}
}

// The judge reads the names the errors give, each said held in the base
// or not; the words they quote count, a sentence does not.
func TestFactsNames(t *testing.T) {
	r := &redFirst{repo: ".", issue: "Restore the count.", code: func() string { return "" },
		test: func(string) string { return "check(restore(1, 2))" }, tests: []string{"T.kt"},
		inBase: map[string]bool{"restore": true, "nextIndex": false}}
	errs := []buildError{
		{file: "T.kt", line: "e: T.kt:1:7 Too many arguments for 'restore'.", msg: "Too many arguments for 'restore'.", inTest: true},
		{file: "T.kt", line: "e: T.kt:2:1 'nextIndex' overrides nothing.", msg: "'nextIndex' overrides nothing.", inTest: true},
	}
	got := r.facts(errs, "e: T.kt:1:7 Too many arguments for 'restore'.\nBUILD FAILED\n")
	for _, want := range []string{"Restore the count.", "### `T.kt`", "check(restore(1, 2))", "e: T.kt:1:7 Too many arguments for 'restore'.",
		"- `restore`: held somewhere in the base's files", "- `nextIndex`: in none of the base's files", "BUILD FAILED"} {
		if !strings.Contains(got, want) {
			t.Errorf("facts lack %q:\n%s", want, got)
		}
	}
}

// What a failed run says went wrong, whatever the tool: the lines it
// said that the base's run did not, a time, a count or a padding aside,
// the first, as many as a reason holds, the rest counted; the base not
// known, its last lines, as many as a reason holds, how many above said
// (#3165).
func TestTold(t *testing.T) {
	base := "step 1: ok\nstep 2: ok\nran 2 steps in 0.4s\n"
	if got := told("step 1: ok\ngen: schema.json not found\nstep  2: ok\nran 12 steps in 10.7s\n", base); got != "beside the base's run, it said: gen: schema.json not found" {
		t.Errorf("new lines: %q", got)
	}
	if got := told("No error found\nBUILD FAILED\n", ""); got != "its output ends: No error found / BUILD FAILED" {
		t.Errorf("no base: %q", got)
	}
	if got := told(base, base); got != "its output ends: step 1: ok / step 2: ok / ran 2 steps in 0.4s" {
		t.Errorf("nothing new: %q", got)
	}
	// Gradle's real footer, 16 lines below the compiler's line: no count
	// of lines cuts it away.
	gradle := "> Task :app:compileDebugKotlin FAILED\n" +
		"e: app/src/main/java/SettingsScreen.kt:180:62 Unresolved reference 'settings_grid'.\n" + gradleFooter
	if got := told(gradle, ""); !strings.HasPrefix(got, "its output ends: > Task :app:compileDebugKotlin FAILED / e: app/src/main/java/SettingsScreen.kt:180:62") {
		t.Errorf("gradle: %q", got)
	}
	// Past what a reason holds, the last lines, how many above said.
	got := told(strings.Repeat("step of a long build\n", 500)+"the end\n", "")
	if !strings.HasPrefix(got, "its output ends (") || !strings.HasSuffix(got, "step of a long build / the end") || utf8.RuneCountInString(got) > quoteMax {
		t.Errorf("long, no base: %.200q", got)
	}
	// A long tail below the compiler's line, whatever the tool: many
	// modules' ok, then a stack's frames. Each run takes over half the
	// room, so its lines but its first give way to the lines above;
	// what is left out is counted in its place.
	var tail strings.Builder
	for i := range 150 {
		fmt.Fprintf(&tail, "ok  \texample.com/app/module%d\t0.%03ds\n", i, i)
	}
	tail.WriteString("Exception in thread \"main\" java.lang.IllegalStateException: worker stopped\n")
	for i := range 40 {
		fmt.Fprintf(&tail, "\tat org.example.Worker.step%d(Worker.java:%d)\n", i, 100+i)
	}
	got = told("> Task :app:compileDebugKotlin FAILED\n"+
		"e: app/src/main/java/SettingsScreen.kt:180:62 Unresolved reference 'settings_grid'.\n"+tail.String()+"FAIL\n", "")
	for _, want := range []string{
		"its output ends: > Task :app:compileDebugKotlin FAILED / e: app/src/main/java/SettingsScreen.kt:180:62 Unresolved reference 'settings_grid'. / ok  \texample.com/app/module0\t0.000s / (149 lines left out) / ",
		"IllegalStateException: worker stopped / at org.example.Worker.step0(Worker.java:100) / (",
		"at org.example.Worker.step39(Worker.java:139) / FAIL",
	} {
		if !strings.Contains(got, want) || utf8.RuneCountInString(got) > quoteMax {
			t.Errorf("long tail lacks %q, or past %d runes: %q", want, quoteMax, got)
		}
	}
	// Many errors of one form, each a few lines of kinds that take
	// turns, whatever the tool: no kind's count pushes the errors out;
	// the latest stay, and the summary below them.
	var many strings.Builder
	many.WriteString("   Compiling foo v0.1.0 (/work/foo)\n")
	for i := range 20 {
		fmt.Fprintf(&many, "error[E0425]: cannot find function `mul%d` in this scope\n", i)
		fmt.Fprintf(&many, "  --> src/lib.rs:%d:5\n   |\n%d |     mul%d(2, 3)\n   |     ^^^^ not found in this scope\n\n", 10+i, 10+i, i)
	}
	many.WriteString("error: could not compile `foo` (lib) due to 20 previous errors\n")
	got = told(many.String(), "")
	for _, want := range []string{"error[E0425]: cannot find function `mul19`", "error: could not compile `foo` (lib) due to 20 previous errors"} {
		if !strings.Contains(got, want) || utf8.RuneCountInString(got) > quoteMax {
			t.Errorf("many errors lack %q, or past %d runes: %q", want, quoteMax, got)
		}
	}
	// A short block of errors at the end, below noise whose two kinds
	// take turns, whatever the tool: no run there takes half the room,
	// so the end stays as a plain end keeps it.
	var verbose strings.Builder
	for i := range 100 {
		fmt.Fprintf(&verbose, "=== RUN   TestThing%d\n--- PASS: TestThing%d (0.00s)\n", i, i)
	}
	verbose.WriteString("FAIL\nFAIL\texample.com/pkg\t0.012s\nFAIL\n")
	var pytest strings.Builder
	for i := range 10 {
		fmt.Fprintf(&pytest, "____ test_compute_%d ____\n\n    def test_compute_%d():\n        value = compute(%d)\n>       assert value == 42\n"+
			"E       AssertionError: assert 41 == 42\nE        +  where 41 = compute(%d)\n\ntests/test_compute.py:%d: AssertionError\n", i, i, i, i, 10+i)
	}
	pytest.WriteString("==== short test summary info ====\n")
	for i := range 10 {
		fmt.Fprintf(&pytest, "FAILED tests/test_compute.py::test_compute_%d - AssertionError: assert 41 == 42\n", i)
	}
	pytest.WriteString("==== 10 failed in 0.12s ====\n")
	for _, c := range []struct{ out, want string }{
		{verbose.String(), "--- PASS: TestThing99 (0.00s) / FAIL / FAIL\texample.com/pkg\t0.012s / FAIL"},
		{pytest.String(), "E       AssertionError: assert 41 == 42 / E        +  where 41 = compute(9) / tests/test_compute.py:19: AssertionError / ==== short test summary info ==== / FAILED tests/test_compute.py::test_compute_0"},
	} {
		got = told(c.out, "")
		if !strings.Contains(got, c.want) || !strings.HasSuffix(got, outLines(c.out)[len(outLines(c.out))-1]) || utf8.RuneCountInString(got) > quoteMax {
			t.Errorf("short block at the end lacks %q, or past %d runes: %q", c.want, quoteMax, got)
		}
	}
	// Noise lines naming random tokens, whatever the tool: beside the
	// base's run, they are its lines; with no base, a word holding a
	// digit is no kind's, so they are one long run, and give way to the
	// line among them.
	noise := func(token string, from, to int) string {
		var b strings.Builder
		for i := from; i < to; i++ {
			fmt.Fprintf(&b, "step %d: done at 10:%02d:07.%s in /tmp/build-%s (cache %s_%d)\n", i, i%60, token, token, token, i)
		}
		return b.String()
	}
	noisy := noise("9b1d77aa", 0, 180) + "gen: schema.json not found\n" + noise("9b1d77aa", 180, 300)
	if got := told(noisy, noise("3fa9c2e1", 0, 300)); got != "beside the base's run, it said: gen: schema.json not found" {
		t.Errorf("noise beside the base: %q", got)
	}
	got = told(noisy, "")
	if !strings.HasPrefix(got, "its output ends (180 lines above): gen: schema.json not found / step 180: ") ||
		!strings.HasSuffix(got, "(cache 9b1d77aa_299)") || utf8.RuneCountInString(got) > quoteMax {
		t.Errorf("noise, no base: %q", got)
	}
	// One line of tens of KB, and many: each cut, and the whole, the
	// count kept.
	long := "e: a/T.kt:1:2 " + strings.Repeat("x", 50000)
	got = told(strings.Repeat(long+"\n", 20)+strings.Repeat("y", 50000)+"\n", "z")
	if n := utf8.RuneCountInString(got); n > quoteMax {
		t.Errorf("%d runes, past %d", n, quoteMax)
	}
	if strings.Contains(got, strings.Repeat("x", quoteLine)) || !strings.Contains(got, "x… / ") || !strings.HasSuffix(got, " / (and 15 more lines)") {
		t.Errorf("each line not cut at %d runes, or the count lost: %.400q", quoteLine, got)
	}
}

// The judge's facts bounded (review of the lot A-C, finding 7): Given 132
// red tests, each failing on a long stack, When the judge's facts are
// written, Then each red test is named, its failure whole while the
// failures' budget lasts, its first line past it: the facts stay within
// that budget and a line a test, not 132 stacks.
// A run that says a hash, a temporary name or a time anew each time,
// whatever the tool: those lines are the base's, so the line its new
// tests made it say is the only new one, never crowded out (#3165).
func TestNewLinesOfANoisyRun(t *testing.T) {
	noisy := func(token string) string {
		var b strings.Builder
		for i := range 60 {
			fmt.Fprintf(&b, "step %d: done at 10:%02d:07.%s in /tmp/build-%s (cache %s_%d)\n", i, i, token, token, token, i)
		}
		return b.String()
	}
	base := noisy("3fa9c2e1") + "ran 60 steps\n"
	out := noisy("9b1d77aa") + "gen: schema.json not found\nran 60 steps\n"
	if got := newLines(out, base); !slices.Equal(got, []string{"gen: schema.json not found"}) {
		t.Errorf("new lines: %q", got)
	}
	// A word of its own, not a token, still tells a line apart.
	if got := newLines("undefined: lastDriftMillis\n", "undefined: firstDriftMillis\n"); len(got) != 1 {
		t.Errorf("a name taken for noise: %q", got)
	}
}

func TestRanFactsBoundedOnManyFailures(t *testing.T) {
	r := &redFirst{issue: "Count the wraps.", code: func() string { return "" }}
	var ran []string
	for i := range 132 {
		ran = append(ran, fmt.Sprintf("pkg.TestWrap%d:\nFailed at wrap_test.go:%d\n%s", i, i, strings.Repeat("\tat frame()\n", 200)))
	}
	facts := r.ranFacts(ran, nil, "")
	if n := len([]rune(facts)); n > 60000 {
		t.Errorf("the judge's facts hold %d characters for 132 failures: unbounded", n)
	}
	for i := range 132 {
		if !strings.Contains(facts, fmt.Sprintf("pkg.TestWrap%d:", i)) {
			t.Fatalf("red test %d not named in the judge's facts", i)
		}
	}
	if !strings.Contains(facts, "Failed at wrap_test.go:0\n\tat frame()") {
		t.Error("the first failure not given whole")
	}
}

// gradleFooter is what Gradle 8 prints below a Kotlin compiler's error,
// a deprecation note with it.
const gradleFooter = `
FAILURE: Build failed with an exception.

* What went wrong:
Execution failed for task ':app:compileDebugKotlin'.
> A failure occurred while executing org.jetbrains.kotlin.compilerRunner.GradleCompilerRunnerWithWorkers$GradleKotlinCompilerWorkAction
   > Compilation error. See log for more details

* Try:
> Run with --stacktrace option to get the stack trace.
> Run with --info or --debug option to get more log output.
> Run with --scan to get full insights.
> Get more help at https://help.gradle.org.

Deprecated Gradle features were used in this build, making it incompatible with Gradle 9.0.

You can use '--warning-mode all' to show the individual deprecation warnings and determine if they are coming from your own scripts or plugins.

For more on this, please refer to https://docs.gradle.org/8.7/userguide/command_line_interface.html#sec:command_line_warnings in the Gradle documentation.

BUILD FAILED in 23s
42 actionable tasks: 3 executed, 39 up-to-date
`
