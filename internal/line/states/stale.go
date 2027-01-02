package states

// Staleness, per state (ADR-0059, decision 7): an issue left in a state
// past its age limit (routing.stale), counted from when the forge says
// its label was put on, whose Scope names a path or a code name the
// repository no longer holds, goes back to refine, the reason said in
// the line's comment; the product owner, woken by refine, reads it
// again. The check asks no agent, and reads the Scope first: it costs
// no API call, so the label's date is read only for an issue whose
// Scope names something gone, and its comments only past its age, or
// when the forge does not say that date.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	wlclock "github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner/role"
)

// clock is the line's time, read through the one seam (ADR-0063).
func clock() time.Time { return wlclock.Now() }

var (
	// codeName is a word a Scope names code by: `stateOf`,
	// `Config.Wakes`, `multiply_all()`.
	codeName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*(\(\))?$`)
	// fileExt ends a word naming a file: `board.go`, `config.yaml`.
	fileExt = regexp.MustCompile(`\.(go|md|ya?ml|json|toml|sh|bash|py|js|mjs|cjs|ts|tsx|jsx|rs|c|h|cc|cpp|hpp|java|kt|rb|php|cs|swift|txt|html|css|scss|sql|xml|proto|mod|sum|cfg|ini|lock|tf|gradle)$`)
)

// scopeIndex answers, for the run, whether the repository still holds
// what a Scope names: its files listed once, each name searched once.
type scopeIndex struct {
	repo  string
	files []string
	read  bool
	err   error
	said  bool // the index could not be read, said once
	names map[string]bool
	// builtins are the listed packs' built-in names, read once.
	builtins []string
	packed   bool
	// at are the files of a commit an issue was confirmed at, each
	// commit listed once; nil for one this clone cannot read.
	at map[string][]string
}

func newScopeIndex(repo string) *scopeIndex {
	return &scopeIndex{repo: repo, names: map[string]bool{}, at: map[string][]string{}}
}

// scopeKind says what a Scope's word names: "path" (a file or a folder),
// "name" (code: a word with a capital, an underscore, a dot or "()"),
// or "" for any other word, never checked — a label, a setting, a flag,
// a plain word.
func scopeKind(w string) string {
	switch {
	case strings.ContainsAny(w, ":*?[]{}<>$=@#~|\"',;!%^&+\\") || strings.HasPrefix(w, "-") ||
		strings.HasPrefix(w, "/") || strings.HasPrefix(w, "../"):
		return ""
	case strings.Contains(w, "/") || fileExt.MatchString(w):
		return "path"
	case codeName.MatchString(w) && (strings.ContainsAny(w, "_.(") || strings.ToLower(w) != w):
		return "name"
	}
	return ""
}

// gone are the words of body's Scope the repository does not hold, in
// their order: a path no file or folder has, a code name no file but
// Markdown holds as a word (docs and decision records keep old names).
// Whether a path was ever there is wereHeld's, read past the age only.
func (x *scopeIndex) gone(body string) ([]string, error) {
	var out []string
	for _, w := range scopeWordsHeld(worktext.ByMeaning(body)[worktext.Scope].Text) {
		kind := scopeKind(w)
		if kind == "" || slices.Contains(out, w) {
			continue
		}
		if err := x.load(); err != nil {
			return nil, err
		}
		if worktext.InRepo(w, x.files) != "" {
			continue
		}
		switch kind {
		case "path":
			if !x.folder(w) {
				out = append(out, w)
			}
		case "name":
			if x.builtin(w) {
				continue
			}
			held, err := x.holds(w)
			if err != nil {
				return nil, err
			}
			if !held {
				out = append(out, w)
			}
		}
	}
	return out, nil
}

// scopeWordsHeld are a Scope's words but the paths of a line `New:`:
// files still to be written are not in the code yet, by design. The
// code names on such a line are still checked.
func scopeWordsHeld(scope string) []string {
	var out []string
	for _, line := range strings.Split(scope, "\n") {
		isNew := worktext.MarksNew(line)
		for _, w := range worktext.ScopeWords(line) {
			if isNew && scopeKind(w) == "path" {
				continue
			}
			out = append(out, w)
		}
	}
	return out
}

// builtin says whether w, a code name, is one the project's listed
// language packs give as the language's own (`builtin-names`): the
// whole word, or its last part. A pack that cannot be read gives none.
func (x *scopeIndex) builtin(w string) bool {
	if !x.packed {
		x.packed = true
		x.builtins = role.PackBuiltinNames(x.repo)
	}
	name := strings.TrimSuffix(w, "()")
	return slices.Contains(x.builtins, name) || slices.Contains(x.builtins, name[strings.LastIndex(name, ".")+1:])
}

func (x *scopeIndex) load() error {
	if x.read {
		return x.err
	}
	x.read = true
	// -z: each name as it is, never quoted (core.quotepath).
	out, err := exec.Command("git", "-C", x.repo, "ls-files", "-z").Output()
	if err != nil {
		x.err = fmt.Errorf("the repository's files could not be listed (git ls-files: %v)", err)
		return x.err
	}
	x.files = strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	return nil
}

// folder says whether a file lies under the folder w names: its path, or
// a path ending with it.
func (x *scopeIndex) folder(w string) bool { return inFolder(x.files, w) }

// inFolder says whether one of files lies under the folder w names.
func inFolder(files []string, w string) bool {
	p := path.Clean(w)
	return slices.ContainsFunc(files, func(f string) bool {
		return strings.HasPrefix(f, p+"/") || strings.Contains(f, "/"+p+"/")
	})
}

// wereHeld keeps of gone the words the code once held. A path is kept
// only when the commit the product owner confirmed the issue at (its
// state's `confirmed`) or a commit since held it as a file or a folder:
// one never there is a file still to write, not code gone. A code name
// is kept; so is every word when that commit is not known, or not in
// this clone (a shallow one), as the Scope alone says.
func (x *scopeIndex) wereHeld(gone, comments []string) []string {
	st, found, err := record.ReadState(comments, record.Keeper)
	if !found || err != nil {
		return gone
	}
	files := x.filesAt(st.Confirmed)
	if files == nil {
		return gone
	}
	var out []string
	for _, w := range gone {
		if scopeKind(w) == "path" && !onceHeld(files, w) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// onceHeld says whether files hold w as a file, its path or a path
// ending with it, or as a folder. Unlike a Scope read now, a suffix
// several files end with was held all the same.
func onceHeld(files []string, w string) bool {
	p := path.Clean(w)
	return inFolder(files, w) || slices.ContainsFunc(files, func(f string) bool { return f == p || strings.HasSuffix(f, "/"+p) })
}

// filesAt are the files of commit and those a commit since touched (a
// file added, a rename's target), listed once; nil when this clone
// cannot read them.
func (x *scopeIndex) filesAt(commit string) []string {
	if files, ok := x.at[commit]; ok {
		return files
	}
	var files []string
	if commit != "" && !strings.HasPrefix(commit, "-") {
		// -z: each name as it is, never quoted (core.quotepath).
		held, err := exec.Command("git", "-C", x.repo, "ls-tree", "-r", "-z", "--name-only", commit+"^{commit}").Output()
		if err == nil {
			var since []byte
			since, err = exec.Command("git", "-C", x.repo, "log", "-z", "--format=", "--name-only", commit+"^{commit}..HEAD").Output()
			held = append(append(held, 0), since...)
		}
		if err == nil {
			files = strings.FieldsFunc(string(held), func(r rune) bool { return r == 0 })
			slices.Sort(files)
			files = slices.Compact(files)
		}
	}
	x.at[commit] = files
	return files
}

// holds says whether a file of the repository but Markdown holds the
// code name w as a word: its last part, `Config.Wakes` searched as
// Wakes, `add()` as add.
func (x *scopeIndex) holds(w string) (bool, error) {
	name := strings.TrimSuffix(w, "()")
	name = name[strings.LastIndex(name, ".")+1:]
	if held, ok := x.names[name]; ok {
		return held, nil
	}
	err := exec.Command("git", "-C", x.repo, "grep", "-q", "-w", "-F", "-e", name, "--", ".", ":(exclude)*.md").Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		x.names[name] = true
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		x.names[name] = false
	default:
		return false, fmt.Errorf("the repository could not be searched for %s (git grep: %v)", name, err)
	}
	return x.names[name], nil
}

// stale checks issue is, in state s, for staleness: its Scope first, then
// its age, then the line's record. Past its age with code gone, the
// product owner weighs whether it is stale (weigh.go): the step asking
// it; its answer read, a write moving it back to refine, or blocking it
// for a person, or nothing as it stays. When a person put it back after
// the line's move, a write saying it once and leaving it; nil when it is
// not stale, or that was said.
func stale(res *Result, cfg *routing.Config, b forge.Backlog, x *scopeIndex, is forge.Issue, s routing.State) (*stateStep, *StateWrite, error) {
	days := cfg.StaleDays(s.Name)
	if _, ok := cfg.State(refineState); days == 0 || s.Name == refineState || !ok || x == nil {
		return nil, nil, nil
	}
	where := fmt.Sprintf("#%d", is.ID)
	gone, err := x.gone(is.Body)
	if err != nil {
		if !x.said {
			x.said = true
			res.Findings = append(res.Findings, verdict.Finding{Rule: "stale-unchecked", Level: "warn", Where: where,
				Message: err.Error() + ": staleness not checked this run"})
		}
		return nil, nil, nil
	}
	if len(gone) == 0 {
		return nil, nil, nil
	}
	t, err := b.Trail(is.ID, s.Label)
	if err != nil {
		return nil, nil, err
	}
	at, known := labeledAt(t.Labeled)
	if known && clock().Sub(at) < time.Duration(days)*24*time.Hour {
		return nil, nil, nil
	}
	comments, err := b.Comments(forge.Target{Kind: "issue", ID: is.ID})
	if err != nil {
		return nil, nil, err
	}
	if gone = x.wereHeld(gone, comments); len(gone) == 0 {
		return nil, nil, nil
	}
	if !known {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "stale-unknown", Level: "info", Where: where,
			Message: fmt.Sprintf("its %s names %s, no longer in the code, but the forge does not say when it got %s: not said stale", worktext.Name(worktext.Scope), said(gone), s.Label)})
		return nil, nil, nil
	}
	rec, had, _, _ := recordFrom(comments)
	why := fmt.Sprintf("in %s since %s, past its age of %d days (routing.stale), and its %s names %s, no longer in the code",
		s.Name, at.UTC().Format("2006-01-02"), days, worktext.Name(worktext.Scope), said(gone))
	if had && rec.Stale == s.Name {
		// Moved out as stale once, and a person put it back: the move
		// undone is theirs to make again (ADR-0059, amended).
		if rec.Kept == t.Labeled {
			return nil, nil, nil
		}
		why = fmt.Sprintf("a person put %s back after the line moved it out as stale; %s", s.Label, why)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-stale-kept", Level: "info", Where: where, Message: why + ": left as it is"})
		rec.Kept = t.Labeled
		return nil, &StateWrite{Issue: is.ID, Record: rec, Kept: why}, nil
	}
	// Its age and the code gone are signs, not the verdict: the product
	// owner weighs whether it is stale.
	w, ask := weighOn(res, cfg, rec, had, s, is.ID, is.Body, weighFacts{key: "stale:" + s.Name + ":" + t.Labeled, crossed: why,
		question: fmt.Sprintf("The line asks you on #%d: it has been %s. Age and gone names are signs, not the verdict: a name may have moved or been renamed, the need may still hold as written. Is it stale? ", is.ID, why) +
			weighAsk("it is stale: it goes back to refine, where you rewrite it against the code as it is", fmt.Sprintf("it still holds as written: it stays in %s", s.Name))})
	now := carry(rec, onStale, Record{State: s.Name, Body: bodyHash(is.Body), Labeled: t.Labeled, Stale: s.Name})
	switch {
	case ask != nil:
		return ask, nil, nil
	case w == nil:
		return nil, nil, nil // said: it stays as it is
	case w.Answer == WeighPerson:
		why = personWhy(why, w)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "weighed-for-a-person", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
		now.Stale = ""
		now.Weigh = w // asked once on this labelling: a person moving it out starts afresh
		return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, clock()), Blocked: why}, nil
	case w.Answer != WeighGo:
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-stale-weighed", Level: "info", Where: where, Message: judgedWhy(why, w) + ": left in " + s.Name})
		return nil, nil, nil
	}
	why = judgedWhy(why, w)
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-stale", Level: "warn", Where: where, Message: why + ": back to refine"})
	return nil, &StateWrite{Issue: is.ID, Record: now, Stale: why}, nil
}

// labeledAt reads a label's date as the forge gives it, RFC 3339 or
// YYYY-MM-DD; false when it gives none.
func labeledAt(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	t, err := time.Parse(time.DateOnly, s)
	return t, err == nil
}

// said lists words in backticks: `a`, `b` and `c`.
func said(words []string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = "`" + w + "`"
	}
	if len(q) == 1 {
		return q[0]
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

// staleBody writes a stale issue's move back to refine — its state's
// labels — and is the line's comment saying why; or, for one a person
// put back, the comment alone.
func staleBody(f forge.Forge, cfg *routing.Config, t forge.Target, w StateWrite) (string, error) {
	left, _ := cfg.State(w.Record.Stale)
	if w.Kept != "" {
		return record.Said("workline's line", "finds this issue stale, and leaves it", w.Kept,
			"a person decides: moves it to refine by its label, or brings its "+worktext.Name(worktext.Scope)+" up to date") + "\n\n" + RecordMarker(w.Record), nil
	}
	add, remove, err := cfg.Move(refineState)
	if err != nil {
		return "", err
	}
	if err := f.Label(t, add, remove); err != nil {
		return "", err
	}
	return record.Said("workline's line", "moves this issue back to refine, stale", w.Stale,
		fmt.Sprintf("the product owner reads it again; to undo, put `%s` back", left.Label)) + "\n\n" + RecordMarker(w.Record), nil
}

// RecordMarker is the record alone, as the engine writes it, at its
// version (writeState's), and reads it back: what a conformance case
// gives of a record whose fields it states.
func RecordMarker(r Record) string {
	r.V = recordV
	data, _ := json.Marshal(r) // strings and an int: never fails
	return "<!-- workline:" + recordMark + string(data) + " -->"
}
