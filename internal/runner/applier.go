package runner

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/pathglob"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/contract"
)

// renamedIssues are the issues workline keeps whose title changed, by the
// new title: the documentalist's tracking issue (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md).
var renamedIssues = map[string]string{"Docs due later": "Docs due at the next release"}

// applier carries out intentions. This version knows the local ones.
type applier struct {
	repo, runDir string
	read         map[forge.Target][]ActItem // items read per target, asked once a run
	// tree: where the patches are written, when not in repo: a worktree
	// apart, for patches that go in a comment (#1328).
	tree        string
	targets     map[string]string
	writes      []string    // paths the role may write
	written     []string    // files changed by this run's patches
	handoffs    []any       // next roles asked for, recorded for routing
	forge       forge.Forge // nil when the project has no forge
	target      *forge.Target
	runID, role string
	index       int               // position of the intention being applied, for its marker
	plan        contract.ActsPlan // what becomes of the acts on the backlog, nil without any
	settings    map[string]any
	opens       *record.Openings  // the run's issues opened, made on the first
	capped      []string          // the titles of the findings not opened as issues, past issues-max
	findings    []verdict.Finding // what the applying says
	model       string            // the model whose answer is applied, as an announcement records it
	models      []string          // the distinct models the run used, for the act's record
	own         string            // the run's own trailers: its role, the agents and models that answered
}

// Marker is the hidden marker of the comment of intention a.index.
func (a *applier) Marker() string { return forge.Marker(fmt.Sprintf("run=%s/%d", a.runID, a.index)) }

// What an act on the backlog reads of the run that applies it
// (contract.Applying).
func (a *applier) Forge() forge.Forge       { return a.forge }
func (a *applier) Repo() string             { return a.repo }
func (a *applier) RunDir() string           { return a.runDir }
func (a *applier) Role() string             { return a.role }
func (a *applier) Settings() map[string]any { return a.settings }
func (a *applier) Index() int               { return a.index }
func (a *applier) Model() string            { return a.model }
func (a *applier) Head() (string, error)    { return Git(a.repo, nil, "rev-parse", "--short", "HEAD") }
func (a *applier) Find(f verdict.Finding)   { a.findings = append(a.findings, f) }

// noteText is a note as a person reads it: its text, after the docs it
// names when it names some — `{doc, text}`, a documentalist's note on what
// it could not confirm in a doc (#449).
func noteText(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	t, ok := m["text"]
	if !ok {
		return strings.TrimSpace(fmt.Sprint(v)) // not a {doc, text} note
	}
	text := "" // `text:` left empty
	if t != nil {
		text = fmt.Sprint(t) // a text YAML read as a number or a list, as it reads
	}
	var docs []string
	switch d := m["doc"].(type) {
	case string:
		docs = append(docs, d)
	case []any:
		for _, x := range d {
			if s, ok := x.(string); ok {
				docs = append(docs, s)
			}
		}
	}
	if len(docs) == 0 {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(strings.Join(docs, ", ") + ": " + strings.TrimSpace(text))
}

func (a *applier) needForge(kind string) error {
	if a.forge == nil {
		return fmt.Errorf("a %s needs a forge; %s", kind, forge.Missing)
	}
	return nil
}

func (a *applier) apply(in intent.Intention) error {
	switch in.Kind {
	case "commit-message":
		msg, ok := in.Value.(string)
		if !ok {
			return errors.New("value must be text")
		}
		// A rewrite says who wrote it, so the weekly sample draws it.
		msg, err := withTrailers(a.repo, msg, a.own)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(a.runDir, "out", "commit-message"), []byte(msg), 0o644); err != nil {
			return err
		}
		if t := a.targets["message"]; t != "" {
			return os.WriteFile(t, []byte(msg+"\n"), 0o644)
		}
		return nil
	case "note":
		// Several notes of one answer are all kept, one after the other.
		f, err := os.OpenFile(filepath.Join(a.runDir, "out", "note.md"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, err = fmt.Fprintf(f, "%s\n\n", noteText(in.Value))
		return err
	case "patch":
		return a.patch(in.Value)
	case "comment":
		// A sticky comment, {body, sticky: key}, is one comment edited on
		// each run; with update-only, it is never created.
		body, _ := in.Value.(string)
		m, sticky := in.Value.(map[string]any)
		if sticky {
			body, _ = m["body"].(string)
			_, hasBody := m["body"]
			_, hasIssue := m["issue"]
			sticky = len(m) != 2 || !hasBody || !hasIssue // {body, issue} alone is a new comment, one the forge mails (#2352)
		}
		if err := a.needForge("comment"); err != nil {
			return err
		}
		target := a.target
		if n, ok := m["issue"].(int); ok { // a role keeping the backlog comments on the issue it names
			target = &forge.Target{Kind: "issue", ID: n}
		} else if n, ok := m["merge-request"].(int); ok { // the developer's objection, on the tester's Draft (docs/adr/0054-the-developer-takes-a-ready-issue-to-a-pull-request.md)
			target = &forge.Target{Kind: "merge-request", ID: n}
		}
		if target == nil {
			return errors.New("a comment needs a target issue or merge request (--target)")
		}
		if thread, ok := m["thread"].(string); ok && thread != "" {
			// A reply in a conversation on a line of the merge request:
			// the tester's answer to an objection (docs/adr/0055-the-tester-writes-the-acceptance-tests-before-the-code.md).
			th, ok := a.forge.(forge.Threaded)
			if !ok || target.Kind != "merge-request" {
				return errors.New("a reply in a thread needs a merge request, on a forge that lists its threads")
			}
			return th.Reply(target.ID, thread, a.recorded(body, in.Kind, *target))
		}
		if sticky {
			key, _ := m["sticky"].(string)
			if key == "" {
				return errors.New("a sticky comment needs a key: {body, sticky: key}")
			}
			only, _ := m["update-only"].(bool)
			if r, ok := m["review"]; ok {
				// Its comments on the merge request's lines first: the
				// sticky comment says what became of them (#277).
				var err error
				if body, err = a.lineReview(*target, r, body); err != nil {
					return err
				}
			}
			if ids := strs(m["resolve"]); len(ids) > 0 {
				// The role's own conversations on lines the code answers
				// now (#1039).
				if err := a.resolveThreads(*target, ids); err != nil {
					return err
				}
			}
			if read, ok := m["read"].(string); ok {
				// The record the run read, merged with the one the
				// comment holds now: never a run's commits nor judged
				// findings lost to a run applied since (#375).
				var err error
				if body, err = a.mergedRecord(*target, key, body, read); err != nil {
					return err
				}
			}
			marker := forge.Marker("sticky=" + a.role + "/" + key)
			if target.Kind == "merge-request" {
				// workline's own, the comment its record is read back
				// from (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md); on an issue, the role's by its
				// marker, whatever account wrote it (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md).
				return forge.KeepOwn(a.forge, *target, a.recorded(body, in.Kind, *target), marker, !only)
			}
			return a.forge.Sticky(*target, a.recorded(body, in.Kind, *target), marker, !only)
		}
		return a.forge.Comment(*target, a.recorded(body, in.Kind, *target), a.Marker())
	case "verification":
		acts := contract.BuiltinActs()
		if acts == nil {
			return errNoActs
		}
		return acts.Verification(a, in)
	case "label":
		m, _ := in.Value.(map[string]any)
		if err := a.needForge("label"); err != nil {
			return err
		}
		target := a.target
		if n, ok := m["issue"].(int); ok { // the issue a merge request's role names: the tester's, sending a need back
			target = &forge.Target{Kind: "issue", ID: n}
		}
		if target == nil {
			return errors.New("a label needs a target issue or merge request (--target)")
		}
		return a.forge.Label(*target, strs(m["add"]), strs(m["remove"]))
	case "issue":
		m, _ := in.Value.(map[string]any)
		title, _ := m["title"].(string)
		body, _ := m["body"].(string)
		if title == "" {
			return errors.New("an issue needs a title")
		}
		if sticky, _ := m["sticky"].(bool); sticky {
			// One issue kept in place, its body rewritten on each run; with
			// update-only, never opened to say nothing.
			if err := a.needForge("issue"); err != nil {
				return err
			}
			only, _ := m["update-only"].(bool)
			if _, err := a.forge.KeepIssue(title, body+fmt.Sprintf("\n\nKept up to date by the %s role.", a.role), !only); err != nil {
				return err
			}
			// The one issue workline renamed (docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md): kept under its new
			// title, the old one, still open, says so and is closed. Only
			// this title, known here, never one an answer names.
			if was := renamedIssues[title]; was != "" {
				id, err := a.forge.KeepIssue(was, fmt.Sprintf("Renamed: the %s role keeps this list in the issue %q now.", a.role, title), false)
				if b, ok := a.forge.(forge.Backlog); err == nil && ok && id != 0 {
					err = b.Close(id, 0)
				}
				return err
			}
			return nil
		}
		if err := a.needForge("issue"); err != nil {
			return err
		}
		return a.openIssue(title, body, m)
	case "handoff":
		a.handoffs = append(a.handoffs, in.Value)
		return intent.Write(filepath.Join(a.runDir, "out", "handoffs.yaml"), []intent.Intention{in})
	default:
		if isBacklogAct(in.Kind) {
			if a.plan == nil {
				return nil // no plan: no act decided
			}
			return a.plan.Apply(a, in.Kind)
		}
		if contract.BuiltinActs() == nil {
			return fmt.Errorf("not implemented yet in this engine, or an act on the backlog: %w", errNoActs)
		}
	}
	return fmt.Errorf("not implemented yet in this engine")
}

// errNoActs: no role that keeps the backlog joined (contract.Acts), a
// test's fixture roles; a verification or an act on the backlog is then
// refused.
var errNoActs = errors.New("no role that keeps the backlog joined the engine")

// allowed reports whether a repository path is within the role's duties.writes.
func (a *applier) allowed(path string) bool {
	clean := filepath.ToSlash(filepath.Clean(path))
	if strings.HasPrefix(clean, "../") || filepath.IsAbs(path) {
		return false
	}
	return pathglob.Any(a.writes, clean)
}

// errNotApplied: a diff, read and allowed, that git does not apply on the
// files as they are.
var errNotApplied = errors.New("the diff does not apply")

// patch applies a unified diff, or replaces one file with {file, content}.
func (a *applier) patch(v any) error {
	root := cmp.Or(a.tree, a.repo) // a worktree apart, when the patches go in a comment
	if m, ok := v.(map[string]any); ok {
		file, _ := m["file"].(string)
		content, ok := m["content"].(string)
		if file == "" || !ok {
			return errors.New("expected {file, content}")
		}
		if !a.allowed(file) {
			return fmt.Errorf("%s is outside what this role may write", file)
		}
		if link := throughLink(root, file); link != "" {
			return fmt.Errorf("%s is a link: nothing is written through it", link)
		}
		// A folder the base lacks is made, as git apply makes it for a
		// diff (#989): no link on the way, checked above, and within
		// the repository, as allowed reads the path.
		full := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err
		}
		a.written = append(a.written, file)
		return nil
	}
	diff, ok := v.(string)
	if !ok {
		return errors.New("expected a unified diff or {file, content}")
	}
	diff = intent.NormalizeDiff(diff)
	if why := notText(diff); why != "" {
		return errors.New(why)
	}
	// -z: each path whole, as git reads it, a space or a quote in it too.
	files, err := Git(root, strings.NewReader(diff), "apply", "--recount", "--unidiff-zero", "--numstat", "-z", "-")
	if err != nil {
		return fmt.Errorf("unreadable diff: %w", err)
	}
	var touched []string
	for _, rec := range strings.Split(files, "\x00") {
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, "\t", 3)
		if len(f) != 3 || f[2] == "" {
			return fmt.Errorf("unreadable diff: git names no file in %q", rec)
		}
		if !a.allowed(f[2]) {
			return fmt.Errorf("%s is outside what this role may write", f[2])
		}
		if link := throughLink(root, f[2]); link != "" {
			return fmt.Errorf("%s is a link: nothing is written through it", link)
		}
		touched = append(touched, f[2])
	}
	// --recount: a diff is applied as its lines read. Agents often get the
	// counts of a hunk header wrong, and git would drop the lines past them.
	// --unidiff-zero: a role's own diff may hold no context (intent.Merge).
	if _, err := Git(root, strings.NewReader(diff), "apply", "--recount", "--unidiff-zero", "-"); err != nil {
		return fmt.Errorf("%w: %w", errNotApplied, err)
	}
	a.written = append(a.written, touched...)
	return nil
}

// notText says why a diff does more than change text files: a rename or a
// copy — whose source git's count does not name —, a mode changed, a link
// or a submodule touched, an executable made or deleted, a binary patch;
// "" when it does not: an executable's text edited is text.
// Read from git's own extended headers, which a hunk's lines never start.
func notText(diff string) string {
	for _, l := range strings.Split(diff, "\n") {
		if l == "" || strings.ContainsRune(" +-@\\", rune(l[0])) {
			continue
		}
		switch {
		case strings.HasPrefix(l, "rename ") || strings.HasPrefix(l, "copy ") || strings.HasPrefix(l, "similarity index ") ||
			strings.HasPrefix(l, "dissimilarity index "):
			return "the patch renames or copies a file (" + l + "): a role changes text, in place"
		case strings.HasPrefix(l, "old mode ") || strings.HasPrefix(l, "new mode "):
			return "the patch changes a file's mode (" + l + "): a role changes text"
		case strings.HasPrefix(l, "new file mode "):
			// A new script lands executable: its text is still text.
			if mode := l[strings.LastIndex(l, " ")+1:]; mode != "100644" && mode != "100755" {
				return "the patch makes a file of mode " + mode + ": a role writes text files"
			}
		case strings.HasPrefix(l, "deleted file mode "):
			if mode := l[strings.LastIndex(l, " ")+1:]; mode != "100644" {
				return "the patch deletes a file of mode " + mode + ": a role writes text files"
			}
		case strings.HasPrefix(l, "index "):
			// The mode an index line gives is the file's, unchanged: an
			// executable script's text is text to edit (#1330). What is
			// committed keeps the index's mode, whatever the line says;
			// a link, a submodule is not text.
			if f := strings.Fields(l); len(f) > 2 && f[2] != "100644" && f[2] != "100755" {
				return "the patch names a file of mode " + f[2] + ": a role writes text files"
			}
		case strings.HasPrefix(l, "GIT binary patch") || strings.HasPrefix(l, "Binary files "):
			return "the patch is binary: a role writes text files"
		}
	}
	return ""
}

func strs(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
