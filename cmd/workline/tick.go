package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/JN0V/workline/internal/clock"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/role"
	"github.com/JN0V/workline/internal/routing"
	"github.com/JN0V/workline/internal/tick"
)

// tickCmd prints the line's jobs due now, each with why and the name its
// run is started under (ADR-0069 §2): read from the forge and the routing,
// no agent, nothing written. What did not list a job, a read that failed
// or a run going, is said on stderr; it exits 0 all the same.
func tickCmd(args []string) int {
	fs := newFlags("tick")
	repo := fs.String("repo", ".", "repository")
	forgeSpec := fs.String("forge", "", "github, gitlab, local, cmd:<command>, fake:<file>, none (default: the project's `forge` setting)")
	asJSON := fs.Bool("json", false, `print the jobs due as JSON: [{"job", "why", "key", …}], [] when none`)
	issues := fs.Bool("issues", false, "list the reconcile's issues, review rounds and answers due, each its own job, in the place of the reconcile")
	at := fs.String("now", "", "the time the tick runs at, RFC 3339 (tests; default: now)")
	beat := fs.Int("beat", 0, "the loop's beat in seconds, a step whose run moved nothing waits it (default: WORKLINE_LOOP_BEAT_SECONDS, else 180)")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	root, err := gitRoot(*repo)
	if err != nil {
		return notInRepo()
	}
	now := clock.Now()
	if *at != "" {
		if now, err = time.Parse(time.RFC3339, *at); err != nil {
			return misuse(fs, fmt.Sprintf("--now %q: an RFC 3339 time, as 2026-11-15T02:20:00Z", *at))
		}
		fixed := now
		clock.Now = func() time.Time { return fixed }
	}
	if *beat == 0 {
		if v := os.Getenv("WORKLINE_LOOP_BEAT_SECONDS"); v != "" {
			if *beat, err = strconv.Atoi(v); err != nil || *beat < 0 {
				return misuse(fs, fmt.Sprintf("WORKLINE_LOOP_BEAT_SECONDS=%q: a number of seconds, 0 or more", v))
			}
		}
	}
	if *beat < 0 {
		return misuse(fs, fmt.Sprintf("--beat %d: a number of seconds, 0 or more", *beat))
	}
	pc, err := role.LoadProjectConfig(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	cfg, err := routing.Load(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	if *forgeSpec == "" {
		*forgeSpec = pc.Forge
	}
	// Each listing read again sends its last ETag: unchanged, it costs
	// no quota (#1762). Each is read once a beat, and an issue's comments
	// and timeline only when it moved since the last beat (#2443): the
	// tick writes nothing.
	forge.ReadIncrementally(true)
	var f forge.Forge
	if *forgeSpec != "" && *forgeSpec != "none" {
		if f, err = forge.Open(*forgeSpec, root); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 64
		}
	}
	r := tick.Due(tick.Options{Repo: root, Config: cfg, Forge: f, ForgeSpec: *forgeSpec, Now: now, Issues: *issues, Beat: time.Duration(*beat) * time.Second})
	for _, s := range r.Unread {
		fmt.Fprintln(os.Stderr, "workline: tick: not read:", s)
	}
	for _, s := range r.Said {
		fmt.Fprintln(os.Stderr, "workline: tick:", s)
	}
	if r.Calls > 0 {
		fmt.Fprintf(os.Stderr, "workline: tick: %d GitHub calls, %d of them cost quota (%d answered 304 Not Modified)\n", r.Calls, r.Calls-r.Free, r.Free)
	}
	if f != nil {
		fmt.Fprintln(os.Stderr, "workline: tick:", r.Quota())
	}
	if *asJSON {
		items := r.Items
		if items == nil {
			items = []tick.Item{}
		}
		out, _ := json.Marshal(items)
		fmt.Println(string(out))
		return 0
	}
	if len(r.Items) == 0 {
		fmt.Println("nothing due")
	}
	for _, it := range r.Items {
		target := ""
		if it.Target != "" {
			target = " " + it.Target
		}
		fmt.Printf("%s%s: %s\n", it.Job, target, it.Why)
	}
	return 0
}
