package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/checks/packs"
	"github.com/JN0V/workline/internal/machine/adopt"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/role"
)

// initCmd adopts a repository: pre-push is routed to the committer and the
// documentalist, and the docs that say nothing of their sources are put
// before the agent, whose proposals land in the working tree for a person to
// review. Running it again only does what is left.
func initCmd(args []string) int {
	fs := newFlags("init")
	repo := fs.String("repo", ".", "repository to adopt")
	ai := fs.String("ai", "", "agent proposing each doc's sources (default: the project's, else yours, else none)")
	roles := fs.String("roles", os.Getenv("WORKLINE_ROLES"), "folder holding the roles")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	review := fs.Bool("review", false, "also have the reviewer review each merge request: added to the project's merge-request line")
	humanPO := fs.String("human-po", "", "yes when a person is the project's Product Owner: the product owner proposes what sets direction (autonomy: cautious); no: it acts alone (autonomy: normal, unless the project sets a default); unset, it proposes; asked on a terminal")
	autonomy := fs.String("autonomy", "", "the project's default autonomy level, each role's unless it sets its own: cautious, normal or enterprising; the merge keeps merge: {autonomy: …}")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	root, err := gitRoot(*repo)
	if err != nil {
		return notInRepo()
	}
	rolesDir, err := resolveRoles(*roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	steps, changed, err := adopt.RoutePrePush(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	config := "pre-push runs " + strings.Join(steps, ", ") + ", as the project set it"
	if changed {
		config = "pre-push now runs " + strings.Join(steps, ", ") + " (.workline/config.yaml)"
	}
	if *review {
		steps, changed, err := adopt.AddReviewer(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		if changed {
			config += "; merge requests now run " + strings.Join(steps, ", ")
		} else {
			config += "; merge requests run " + strings.Join(steps, ", ") + ", the reviewer among them already"
		}
	}
	if *autonomy != "" {
		if !slices.Contains(role.AutonomyLevels, *autonomy) {
			fmt.Fprintf(os.Stderr, "workline: --autonomy %q: %s\n", *autonomy, strings.Join(role.AutonomyLevels, ", "))
			return 64
		}
		level, changed, err := adopt.SetProjectAutonomy(root, *autonomy)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		if changed {
			config += "; each role's autonomy is " + level + " unless it sets its own (autonomy: " + level + ")"
		} else {
			config += "; the project's default autonomy is " + level + ", as the project set it"
		}
	}
	if *humanPO == "" && !*asJSON && terminal(os.Stdin) {
		fmt.Fprint(os.Stderr, "Is there a human Product Owner on this project? yes: the product owner proposes; no: it acts alone (Enter: it proposes) ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		*humanPO = strings.TrimSpace(line)
	}
	// With no answer, nothing is written: the role's default, cautious.
	poLevel := ""
	switch strings.ToLower(*humanPO) {
	case "":
	case "yes", "y", "true":
		// A person sets the direction: the role proposes it (docs/adr/0026-the-product-owners-autonomy-is-a-level.md).
		poLevel = "cautious"
	case "no", "n", "false":
		// Nobody sets it: the role acts alone, unless the project's
		// default says how far (#3024). A level of the role's own wins
		// over that default: SetAutonomy keeps it and says so.
		project, err := adopt.ProjectAutonomy(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		own, err := adopt.Autonomy(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		if project != "" && own == "" {
			config += "; the product owner runs at the project's autonomy, " + project
		} else {
			poLevel = "normal"
		}
	default:
		fmt.Fprintf(os.Stderr, "workline: --human-po %q: yes or no\n", *humanPO)
		return 64
	}
	if poLevel != "" {
		level, changed, err := adopt.SetAutonomy(root, poLevel)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		switch {
		case !changed:
			config += "; the product owner's autonomy is " + level + ", as the project set it"
		case level == "cautious":
			config += "; the product owner proposes what sets direction, a person being the Product Owner (autonomy: cautious)"
		default:
			config += "; the product owner acts alone, no person being the Product Owner (autonomy: normal)"
		}
	}
	listed, err := initPacks(root, rolesDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	config += "; " + listed
	res := runner.Run(runner.Options{Repo: root, RolesDir: rolesDir, Role: "documentalist", Event: "init", AI: *ai, DefaultAI: userDefaultAI()})
	if *asJSON {
		out, _ := json.MarshalIndent(struct {
			*runner.Result
			Config string `json:"config"`
		}{res, config}, "", "  ")
		fmt.Println(string(out))
		return exitFor(res.Status)
	}
	// Only what adoption is about: the rest is what any run reports, and
	// `workline doctor` or the next push says it.
	fmt.Fprintln(os.Stderr, "workline init:", config)
	fmt.Fprintf(os.Stderr, "workline init: %s — %s\n", res.Status, res.Summary)
	suspect := map[string]bool{}
	for _, f := range res.Findings {
		switch {
		case f.Rule == "suspect":
			suspect[f.Where] = true
		case f.Rule == "no-sources" || res.Status != verdict.Pass && f.Level == "" && !prePushQuiet[f.Rule]:
			fmt.Fprintf(os.Stderr, "  %s %s: %s\n", f.Rule, f.Where, f.Message)
		}
	}
	for _, n := range res.Notes {
		fmt.Fprintf(os.Stderr, "  note from the agent: %s\n", strings.ReplaceAll(n, "\n", "\n    "))
	}
	if stat, _ := exec.Command("git", "-C", root, "-c", "core.quotePath=off", "status", "--short").Output(); len(stat) > 0 {
		fmt.Fprintf(os.Stderr, "\nIn your working tree:\n%s", stat)
		fmt.Fprintln(os.Stderr, "Review it (git diff): commit what is right, restore what is not (git restore <file>).")
	}
	if len(suspect) > 0 {
		fmt.Fprintf(os.Stderr, "%d docs are suspect already: code they describe changed since they were last edited. The next push lists them; `workline docs` has them judged, or a merge request.\n", len(suspect))
	}
	return exitFor(res.Status)
}

// initPacks lists, in the project's config, the language packs whose
// marker files the repository holds outside its test and aside folders
// (docs/adr/0065-code-only-what-converges-language-knowledge-in-packs.md), unless it lists some already, and says what it did.
func initPacks(root, rolesDir string) (string, error) {
	all, err := packs.Available(root)
	if err != nil {
		return "", err
	}
	files, err := packs.Files(root)
	if err != nil {
		return "", err
	}
	tests, _ := role.TestDef(rolesDir, root) // unread: the generic one, which doctor says
	detected := packs.Names(packs.Detected(files, all, tests.Aside))
	listed, changed, err := adopt.SetPacks(root, detected)
	switch {
	case err != nil:
		return "", err
	case changed:
		return "language packs listed: " + strings.Join(listed, ", ") + " (.workline/config.yaml)", nil
	case len(listed) > 0:
		return "language packs " + strings.Join(listed, ", ") + ", as the project listed them", nil
	case listed != nil: // `packs: []`
		return "no language pack, as the project listed them: every role reads the generic pack", nil
	}
	return "no language pack detected: every role reads the generic pack", nil
}
