package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/JN0V/workline/internal/runner/contract"
)

func builtin(args []string) int {
	if code, done := positional(newFlags("builtin"), args, 2); done {
		return code
	}
	runDir := os.Getenv("WORKLINE_RUN_DIR")
	if runDir == "" {
		fmt.Fprintln(os.Stderr, "workline builtin: WORKLINE_RUN_DIR is not set; this command is run by the engine")
		return 99
	}
	repo, _ := os.Getwd()
	if step, ok := contract.Builtins().Step(args[0], args[1]); ok {
		return step(runDir, repo)
	}
	fmt.Fprintf(os.Stderr, "workline builtin: no built-in step %q\n", strings.Join(args, " "))
	return 99
}
