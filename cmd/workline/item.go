package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/work"
	"github.com/JN0V/workline/internal/runner"
)

func itemCmd(args []string) int {
	fs := newFlags("item")
	repo := fs.String("repo", ".", "repository holding .workline/work/")
	forgeSpec := fs.String("forge", "", "read the item from this forge instead of .workline/work/")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	if len(args) > 0 && args[0] == "ready" {
		args = args[1:]
	} else if len(args) == 0 || !strings.HasPrefix(args[0], "-") {
		return misuse(fs, "the only action is ready")
	}
	item, code, done := parseAfter(fs, args, "an item id")
	if done {
		return code
	}
	abs, _ := filepath.Abs(*repo)
	var v *verdict.Verdict
	if *forgeSpec != "" && *forgeSpec != "none" {
		// A forge's item is a number, whole: never "abc" read as 0, nor
		// "12abc" as 12.
		id, err := strconv.Atoi(strings.TrimPrefix(item, "#"))
		if err != nil || id < 1 {
			return misuse(fs, fmt.Sprintf("%q is not an item number", item))
		}
		f, err := forge.Open(*forgeSpec, abs)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 64
		}
		v = work.ReadyOnForge(f, id)
	} else {
		v = work.Ready(abs, item)
	}
	res := &runner.Result{Status: v.Status, Summary: v.Summary, Findings: v.Findings, Applied: []string{}, Refused: []string{}}
	if *asJSON {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		sayReasons(res)
	} else {
		report(res)
	}
	return exitFor(v.Status)
}
