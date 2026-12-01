package devmark

import (
	"fmt"
	"strings"
)

// Proof is what the project's tests said on the developer's code.
type Proof struct {
	Result  string   `json:"result"`
	Command string   `json:"command,omitempty"`
	Passed  int      `json:"passed"`
	Red     []string `json:"red,omitempty"`
	// Why: unproven, why it did not run whole; red with no test red, why
	// the command failed.
	Why string `json:"why,omitempty"`
	// Tree: where it ran, "fresh" — a checkout of At apart, never its
	// agent's worktree; At: that commit.
	Tree string `json:"tree,omitempty"`
	At   string `json:"at,omitempty"`
	// Scope: "touched", the proof-command on Packages, the folders of
	// its code and of the acceptance tests (#703); "whole", the
	// test-command, Why so in Whole.
	Scope    string   `json:"scope,omitempty"`
	Packages []string `json:"packages,omitempty"`
	Whole    string   `json:"whole,omitempty"`
	// Missing: the tools the test command's output says were missing
	// where it ran (#760): a red from the environment, not the code.
	Missing []string `json:"missing,omitempty"`
	// Test, Runs and Ran: a flaky-n-of-n proof (ADR-0059, decision 4),
	// the test it ran, the runs asked, the runs made; green only when
	// each of Runs was green, Test passing.
	Test string `json:"test,omitempty"`
	Runs int    `json:"runs,omitempty"`
	Ran  int    `json:"ran,omitempty"`
	// The reds sorted against the base (#2487): Red holds those its
	// change adds, the ones counted; OnBase, those red on the base too,
	// run again on Base; Pending, the conformance cases pending.txt
	// lists. Neither counts against the change. Unsorted: why the base
	// did not run, Red then all the reds, not known to be the change's.
	OnBase   []string `json:"on_base,omitempty"`
	Pending  []string `json:"pending,omitempty"`
	Base     string   `json:"base,omitempty"`
	Unsorted string   `json:"unsorted,omitempty"`
}

// The proof's scopes.
const (
	Touched = "touched"
	Whole   = "whole"
)

// Cap is a bound on the run reached: the setting, what was spent, what it
// allows.
type Cap struct {
	Setting string `json:"setting"`
	Spent   int    `json:"spent"`
	Allows  int    `json:"allows"`
}

// NOfN says a green flaky-n-of-n proof's runs; "" for another proof.
func (p Proof) NOfN() string {
	if p.Runs == 0 || p.Result != Green {
		return ""
	}
	return fmt.Sprintf("; `%s` passed %d runs of %d", p.Test, p.Ran, p.Runs)
}

// ProofLines are a proof's lines, as its pull request's body says them.
func ProofLines(p Proof, caps []Cap) string {
	var b strings.Builder
	switch p.Result {
	case Green:
		none := "none red"
		if len(p.OnBase)+len(p.Pending) > 0 {
			none = "none red of its own"
		}
		fmt.Fprintf(&b, "- `%s`: %d test%s passed, %s%s.\n", p.Command, p.Passed, Plural(p.Passed), none, p.NOfN())
		b.WriteString(NotCounted(p, "  "))
	case Red:
		fmt.Fprintf(&b, "- `%s`: %d passed, %d red.\n", p.Command, p.Passed, len(p.Red))
		if p.Unsorted != "" {
			fmt.Fprintf(&b, "  - These reds are unsorted: the base did not run (%s); they may be the base's, not known to be its code's.\n", p.Unsorted)
		}
		for _, t := range p.Red {
			fmt.Fprintf(&b, "  - red: `%s`\n", t)
		}
		b.WriteString(NotCounted(p, "  "))
		if p.Why != "" {
			fmt.Fprintf(&b, "  - %s\n", p.Why)
		}
		if len(p.Missing) > 0 {
			fmt.Fprintf(&b, "  - Not found where it ran: `%s`. A tool missing there is a red from the environment, not the code: the project's setup steps install what its test job has.\n", strings.Join(p.Missing, "`, `"))
		}
	default:
		fmt.Fprintf(&b, "- The project's tests did not run whole: %s\n", p.Why)
		if len(p.Missing) > 0 {
			fmt.Fprintf(&b, "  - Not found where it ran: `%s`.\n", strings.Join(p.Missing, "`, `"))
		}
	}
	switch p.Scope {
	case Touched:
		fmt.Fprintf(&b, "- On the folders its code and the acceptance tests touch: `%s`. This pull request's own CI runs the whole suite.\n", strings.Join(p.Packages, " "))
	case Whole:
		fmt.Fprintf(&b, "- The whole suite: %s (the developer's `proof-command`, with `{packages}`, runs the touched folders alone).\n", p.Whole)
	}
	if p.Tree == "fresh" && p.At != "" {
		fmt.Fprintf(&b, "- Run on a fresh checkout of %s, its code laid on it: not its agent's worktree.\n", ShortSHA(p.At))
	}
	for _, c := range caps {
		fmt.Fprintf(&b, "- Cap reached: %s, %d spent of %d.\n", c.Setting, c.Spent, c.Allows)
	}
	return b.String()
}

// NotCounted are the lines, each opening on indent, of the reds a proof
// does not count against the change (#2487): red on the base too, or a
// pending conformance case; "" when none.
func NotCounted(p Proof, indent string) string {
	var b strings.Builder
	if len(p.OnBase) > 0 {
		on := ""
		if p.Base != "" {
			on = " (" + ShortSHA(p.Base) + ")"
		}
		fmt.Fprintf(&b, "%s- red on the base too%s, not counted: `%s`\n", indent, on, strings.Join(p.OnBase, "`, `"))
	}
	if len(p.Pending) > 0 {
		fmt.Fprintf(&b, "%s- a conformance case listed pending, not counted: `%s`\n", indent, strings.Join(p.Pending, "`, `"))
	}
	return b.String()
}

func ShortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func Plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// Said is the proof in a few words: its tests passed, or what failed.
func (p Proof) Said() string {
	switch {
	case p.Result == Green:
		return fmt.Sprintf("%d test%s passed", p.Passed, Plural(p.Passed))
	case len(p.Red) > 0:
		return fmt.Sprintf("%d test%s red: %s", len(p.Red), Plural(len(p.Red)), strings.Join(p.Red, ", "))
	case p.Why != "":
		return p.Why
	}
	return p.Result
}
