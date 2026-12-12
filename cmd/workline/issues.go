package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner"
	wlreport "github.com/JN0V/workline/internal/runner/report"
	"github.com/JN0V/workline/internal/runner/role"
	"github.com/JN0V/workline/roles/product-owner/code/acts"
	"go.yaml.in/yaml/v3"
)

// issuesCmd reads the local forge (`forge: local`): the issues and merge
// requests kept in the clone, listed, or one shown whole; and writes a
// person's acts on it, as on a forge's page: open an issue, label an
// item, comment on it (#1284).
func issuesCmd(args []string) int {
	what, id := "list", ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		what, args = args[0], args[1:]
	}
	if slices.Contains([]string{"show", "import", "open", "label", "comment", "edit"}, what) && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id, args = args[0], args[1:]
	}
	fs := newFlags("issues")
	body := fs.String("body", "", "open, comment: the text")
	bodyFile := fs.String("body-file", "", "open, comment: the file holding the text; - reads it from stdin")
	var addLabels, removeLabels multi
	fs.Var(&addLabels, "label", "open: a label the issue starts with (repeatable)")
	fs.Var(&addLabels, "add", "label: a label to put on (repeatable)")
	fs.Var(&removeLabels, "remove", "label: a label to take off (repeatable)")
	section := fs.String("section", "", "edit: the heading of the section to change; its new text is read from stdin")
	repo := fs.String("repo", ".", "repository")
	apply := fs.Bool("apply", false, "import: open the issues; without it, only say which")
	forgeSpec := fs.String("forge", "", "import: github, gitlab, local (default: the project's `forge` setting)")
	ai := fs.String("ai", "", "import: the agent that reads the file (default: the project's, then yours)")
	share := fs.Int("lines", 300, "import: lines of the file read in one call")
	roles := fs.String("roles", "", "import: folder of roles (default: the shipped ones)")
	asJSON := fs.Bool("json", false, "import: print the result as JSON")
	var summaryFiles multi
	fs.Var(&summaryFiles, "summary", "import: also add a Markdown summary, the map with it, to this file, for a CI job's page (repeatable; a file named .html gets HTML)")
	if code, done := parseOnly(fs, args); done {
		return code
	}
	if code, done := issuesOptions(fs, what); done {
		return code
	}
	root, err := gitRoot(*repo)
	if err != nil {
		return notInRepo()
	}
	if what == "import" {
		return importIssues(root, id, *forgeSpec, *ai, *roles, *share, *apply, *asJSON, summaryFiles)
	}
	l := &forge.Local{Repo: root}
	switch what {
	case "open", "label", "comment":
		return issuesWrite(l, root, what, id, *body, *bodyFile, addLabels, removeLabels)
	case "edit":
		return issuesEdit(l, root, id, *section)
	}
	switch {
	case what == "list":
		n := 0
		for _, kind := range []string{"issue", "merge-request"} {
			items, err := l.Items(kind)
			if err != nil {
				fmt.Fprintln(os.Stderr, "workline:", err)
				return 1
			}
			for _, it := range items {
				n++
				sign, more := "#", ""
				if kind == "merge-request" {
					sign, more = "!", fmt.Sprintf("  (%s into %s)", it.Branch, it.Base)
				}
				labels := ""
				if len(it.Labels) > 0 {
					labels = "  [" + strings.Join(it.Labels, ", ") + "]"
				}
				fmt.Printf("%s%-4d %-7s %s%s%s\n", sign, it.ID, l.StateOf(it), it.Title, labels, more)
			}
		}
		if n == 0 {
			fmt.Fprintln(os.Stderr, "workline: no issue nor merge request in this clone's local forge (forge: local)")
		}
		return 0
	case what == "show" && id != "":
		kind := "issue"
		if rest, ok := strings.CutPrefix(id, "!"); ok {
			kind, id = "merge-request", rest
		}
		var n int
		if _, err := fmt.Sscan(strings.TrimPrefix(id, "#"), &n); err != nil {
			fmt.Fprintln(os.Stderr, "workline: show <n> for an issue, show !<n> for a merge request")
			return 64
		}
		it, err := l.Item(kind, n)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		fmt.Printf("%s — %s", it.Title, l.StateOf(it))
		if len(it.Labels) > 0 {
			fmt.Printf("  [%s]", strings.Join(it.Labels, ", "))
		}
		if it.Branch != "" {
			fmt.Printf("  (%s into %s)", it.Branch, it.Base)
		}
		fmt.Printf("\n\n%s\n", it.Body)
		for _, c := range it.Comments {
			fmt.Printf("\n---\n\n%s\n", c)
		}
		return 0
	}
	fmt.Fprintln(os.Stderr, issuesUsage)
	return 64
}

// issuesOwn are the options each `workline issues` command reads; one
// meant for another is refused, never dropped (`comment --add` would
// set no label).
var issuesOwn = map[string][]string{
	"open":    {"body", "body-file", "label"},
	"label":   {"add", "remove"},
	"comment": {"body", "body-file"},
	"edit":    {"section"},
	"import":  {"apply", "forge", "ai", "lines", "roles", "json", "summary"},
}

// issuesOptions refuses an option the command given does not read.
func issuesOptions(fs *flag.FlagSet, what string) (int, bool) {
	var foreign string
	fs.Visit(func(f *flag.Flag) {
		if foreign == "" && f.Name != "repo" && !slices.Contains(issuesOwn[what], f.Name) {
			foreign = f.Name
		}
	})
	if foreign == "" {
		return 0, false
	}
	return misuse(fs, fmt.Sprintf("--%s is not an option of `issues %s`", foreign, what)), true
}

const issuesUsage = "usage: workline issues [list] | show <n>|!<n> | open <title> [--body <text>|--body-file <file>] [--label <l>]... | " +
	"label <n>|!<n> [--add <l>]... [--remove <l>]... | comment <n>|!<n> --body <text>|--body-file <file> | " +
	"edit <n> --section <heading> (the new text on stdin)   [--repo <dir>]"

// issuesWrite is a person's act on the local forge: what they would do
// on a forge's page. Only where the project's forge is the local one:
// elsewhere no role would read what it writes.
func issuesWrite(l *forge.Local, root, what, id, body, bodyFile string, add, remove []string) int {
	cfg, err := role.LoadProjectConfig(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if cfg.Forge != "local" {
		if cfg.Forge == "" {
			fmt.Fprintln(os.Stderr, "workline: this project sets no `forge: local` in .workline/config.yaml: no role would read an issue written in this clone; set it first")
		} else {
			fmt.Fprintf(os.Stderr, "workline: this project's issues are on its forge (`forge: %s`): open it there; `workline issues` writes the local forge's alone\n", cfg.Forge)
		}
		return 1
	}
	if id == "" {
		fmt.Fprintln(os.Stderr, issuesUsage)
		return 64
	}
	text := body
	if bodyFile != "" {
		if body != "" {
			fmt.Fprintln(os.Stderr, "workline: --body or --body-file, not both")
			return 64
		}
		var data []byte
		if bodyFile == "-" {
			data, err = io.ReadAll(os.Stdin)
		} else {
			data, err = os.ReadFile(bodyFile)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		text = string(data)
	}
	text = strings.TrimSpace(text)
	if what == "open" {
		title := strings.TrimSpace(id)
		if title == "" {
			fmt.Fprintln(os.Stderr, "workline: open needs a title")
			return 64
		}
		n, err := l.Open(title, text, add)
		if err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		fmt.Printf("#%d opened\n", n)
		return 0
	}
	t := forge.Target{Kind: "issue"}
	sign := "#"
	if rest, ok := strings.CutPrefix(id, "!"); ok {
		t.Kind, id, sign = "merge-request", rest, "!"
	}
	if _, err := fmt.Sscan(strings.TrimPrefix(id, "#"), &t.ID); err != nil || t.ID <= 0 || strings.TrimLeft(strings.TrimPrefix(id, "#"), "0123456789") != "" {
		fmt.Fprintf(os.Stderr, "workline: %s <n> for an issue, %s !<n> for a merge request\n", what, what)
		return 64
	}
	switch what {
	case "label":
		if len(add)+len(remove) == 0 {
			fmt.Fprintln(os.Stderr, "workline: label needs --add or --remove")
			return 64
		}
		err = l.Label(t, add, remove)
	case "comment":
		if text == "" {
			fmt.Fprintln(os.Stderr, "workline: comment needs its text: --body or --body-file")
			return 64
		}
		err = l.Answer(t, text)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	fmt.Printf("%s%d %s\n", sign, t.ID, map[string]string{"label": "labelled", "comment": "commented"}[what])
	return 0
}

// importIssues moves a file — a roadmap, a backlog — to the forge's
// issues: the product owner reads it a share at a time and proposes an
// issue for each item still to do, its text quoted; the engine checks each
// quote and opens it once (docs/spec/backlog-acts.md, "Importing a file").
// Without apply, it only says what it would open.
func importIssues(root, file, forgeSpec, ai, roles string, share int, apply, asJSON bool, summaryFiles []string) int {
	out := os.Stdout
	if asJSON {
		out = os.Stderr // the text goes aside, the result alone on stdout
	}
	total := &runner.Result{Status: verdict.Pass, Applied: []string{}, Refused: []string{}}
	var coverage *acts.Coverage // the map: each item of the file to its issue, or why none
	finish := func(code int) int {
		total.ToApply = len(total.Pending) > 0
		s := wlreport.RoleSummary("issues import", "product-owner", total)
		if coverage != nil {
			s.Map = coverage.Entries()
		}
		if err := wlreport.AppendSummary(summaryFiles, s); err != nil {
			fmt.Fprintln(os.Stderr, "workline:", err)
			return 1
		}
		if asJSON {
			data, _ := json.MarshalIndent(struct {
				*runner.Result
				Coverage *acts.Coverage `json:"coverage,omitempty"`
			}{total, coverage}, "", "  ")
			fmt.Println(string(data))
		} else {
			_, _ = fmt.Fprintln(out, total.Summary)
			if len(total.Pending) > 0 {
				_, _ = fmt.Fprintf(out, "  to apply: workline apply %s\n", strings.Join(total.Pending, " "))
			}
		}
		return code
	}
	if file == "" || share < 20 {
		fmt.Fprintln(os.Stderr, "usage: workline issues import <file> [--apply] [--ai <agent>] [--forge <forge>] [--lines <n>, 20 or more] [--json]")
		return 64
	}
	data, err := exec.Command("git", "-C", root, "show", "HEAD:"+file).Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "workline: %s is not in the last commit: an import reads what is committed\n", file)
		return 64
	}
	rolesDir, err := resolveRoles(roles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	absRoles, _ := filepath.Abs(rolesDir)
	n := strings.Count(string(data), "\n")
	if !strings.HasSuffix(string(data), "\n") {
		n++
	}
	// The forge's issues, open and closed, before and after: the map tells
	// an issue this import opened from one that held the item already.
	var backlogOf forge.Backlog
	spec := forgeSpec
	if spec == "" {
		if cfg, err := role.LoadProjectConfig(root); err == nil {
			spec = cfg.Forge
		}
	}
	f, err := forge.Open(spec, root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 64
	}
	if f != nil {
		backlogOf, _ = f.(forge.Backlog)
	}
	allIssues := func() ([]forge.Issue, error) {
		if backlogOf == nil {
			return nil, nil
		}
		return backlogOf.AllIssues()
	}
	before, err := allIssues()
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline: the forge's issues:", err)
		return 3
	}
	opened, proposed := 0, 0
	var shares []acts.ImportShare
	for from := 1; from <= n; {
		to := min(from+share-1, n)
		res := runner.Run(runner.Options{Repo: root, RolesDir: absRoles, Role: "product-owner", Event: "import",
			AI: ai, DefaultAI: userDefaultAI(), Forge: forgeSpec, NoApply: !apply,
			Inputs: map[string]string{"file": file, "from": fmt.Sprint(from), "to": fmt.Sprint(to)}})
		total.AgentCalls += res.AgentCalls
		total.Calls = append(total.Calls, res.Calls...)
		total.Findings = append(total.Findings, res.Findings...)
		total.Applied = append(total.Applied, res.Applied...)
		// Judged only, a share's run waits for `workline apply`, in the job
		// that holds the forge's write token and no AI key, as a line's.
		switch {
		case len(res.Pending) > 0:
			total.Pending = append(total.Pending, res.Pending...)
		case res.ToApply:
			total.Pending = append(total.Pending, res.RunDir)
		}
		for _, k := range res.Applied {
			if k == "open" {
				opened++
			}
		}
		sh := importAnswer(res.RunDir)
		sh.From, sh.To, sh.Own = from, to, n
		if len(shares) > 0 {
			shares[len(shares)-1].Own = from - 1
		}
		shares = append(shares, sh) // what would be opened is the map's, its quotes checked
		_, _ = fmt.Fprintf(out, "lines %d to %d: %s\n", from, to, res.Status)
		if res.Status != verdict.Pass {
			total.Status = res.Status
			total.Summary = fmt.Sprintf("stopped at lines %d to %d (%s); %d issues opened before — run it again: what is open is not opened twice", from, to, res.Summary, opened)
			return finish(1)
		}
		if to == n {
			break
		}
		from = to - share/5 + 1 // a fifth read again: an item cut at the end is whole in the next share
	}
	after := before
	if apply {
		if after, err = allIssues(); err != nil {
			fmt.Fprintln(os.Stderr, "workline: the forge's issues:", err)
			return 3
		}
	}
	var findings []verdict.Finding
	coverage, findings = acts.Cover(root, file, strings.Split(string(data), "\n"), shares, before, after, apply)
	total.Findings = append(total.Findings, findings...)
	_, _ = fmt.Fprint(out, coverage.Text())
	opened, proposed = 0, 0
	for _, m := range coverage.Items {
		switch m.State {
		case acts.ItemOpened:
			opened++
		case acts.ItemWouldOpen:
			proposed++
		}
	}
	if apply {
		total.Summary = fmt.Sprintf("%s read; %d issues opened", file, opened)
	} else {
		total.Summary = fmt.Sprintf("%s read; %d issues would be opened — nothing written: --apply opens them, or `workline apply` the runs pending", file, proposed)
	}
	if k := len(coverage.NotCovered); k > 0 {
		// A requirement left with no issue and no reason is a person's to
		// read: never passed silently.
		total.Status = verdict.Human
		total.Summary += fmt.Sprintf("; %d %s not covered — no issue, no reason: see Not covered", k, map[bool]string{true: "item", false: "items"}[k == 1])
		return finish(exitFor(verdict.Human))
	}
	return finish(0)
}

// importAnswer reads what the agent answered on one share of an import —
// the items to open, as the engine decided them, and the items skipped —
// from the share's run folder.
func importAnswer(runDir string) acts.ImportShare {
	var sh acts.ImportShare
	if runDir == "" {
		return sh
	}
	var plan acts.Plan
	planned := false
	if data, err := os.ReadFile(filepath.Join(runDir, "out", "acts.yaml")); err == nil {
		planned = yaml.Unmarshal(data, &plan) == nil
	}
	recorded := acts.RecordedOpenings(runDir)
	ins, _ := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	for i, in := range ins {
		if in.Kind != "open" {
			continue
		}
		var c record.Proposal
		if data, err := yaml.Marshal(in.Value); err != nil || yaml.Unmarshal(data, &c) != nil || c.Quote == nil {
			continue
		}
		o := acts.ImportOpen{Title: c.Title, Quote: *c.Quote}
		if planned {
			d := plan.Decision(i)
			o.Dropped = d == nil || d.Mode == record.Off
			o.Capped = d != nil && d.Mode == record.Propose
		}
		if r, ok := recorded[i]; ok {
			o.Opening = &r
		}
		sh.Opens = append(sh.Opens, o)
	}
	skips, _ := intent.Read(filepath.Join(runDir, "out", "skips.yaml"))
	for _, in := range skips {
		var s acts.Skip
		if data, err := yaml.Marshal(in.Value); err == nil && yaml.Unmarshal(data, &s) == nil {
			sh.Skips = append(sh.Skips, s)
		}
	}
	return sh
}

// issuesEdit is a person's change of one section of a local issue's body,
// the new text read from stdin: the other sections stay as they are
// (#1356). The product owner never runs it.
func issuesEdit(l *forge.Local, root, id, section string) int {
	cfg, err := role.LoadProjectConfig(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	if cfg.Forge != "local" {
		fmt.Fprintln(os.Stderr, "workline: `issues edit` changes an issue on the local forge (`forge: local` in .workline/config.yaml)")
		return 1
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, "#"))
	if err != nil || n <= 0 || section == "" {
		fmt.Fprintln(os.Stderr, "workline: edit <n> --section <heading>, the new text on stdin")
		return 64
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		fmt.Fprintln(os.Stderr, "workline: edit needs the new text of the section on stdin")
		return 64
	}
	is, err := l.Issue(n)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	body, ok := replaceSection(is.Body, section, text)
	if !ok {
		fmt.Fprintf(os.Stderr, "workline: #%d has no section %q\n", n, section)
		return 1
	}
	if err := l.SetBody(n, body); err != nil {
		fmt.Fprintln(os.Stderr, "workline:", err)
		return 1
	}
	fmt.Printf("#%d edited: %s\n", n, section)
	return 0
}

// replaceSection puts text under the heading named in body, up to the
// next heading of the same level or above; everything else stays byte for
// byte. Headings inside a code fence are not headings.
func replaceSection(body, name string, text string) (string, bool) {
	lines := strings.SplitAfter(body, "\n")
	fence, start, level := "", -1, 0
	for i, l := range lines {
		was := fence
		fence = worktext.Fenced(strings.TrimRight(l, "\n"), fence)
		if fence != "" || was != "" {
			continue
		}
		t := strings.TrimRight(l, "\r\n")
		hashes := len(t) - len(strings.TrimLeft(t, "#"))
		if hashes == 0 || hashes > 6 || len(t) == hashes || t[hashes] != ' ' {
			continue
		}
		if start < 0 {
			if strings.EqualFold(strings.TrimSpace(t[hashes:]), strings.TrimSpace(name)) {
				start, level = i, hashes
			}
			continue
		}
		if hashes <= level {
			return strings.Join(lines[:start+1], "") + "\n" + text + "\n\n" + strings.Join(lines[i:], ""), true
		}
	}
	if start < 0 {
		return "", false
	}
	return strings.Join(lines[:start+1], "") + "\n" + text + "\n", true
}
