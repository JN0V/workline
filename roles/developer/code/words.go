package developer

// What its agent says beside its code (ADR-0056, #746): the worktree's
// diff is its code, so its words never cost it. An objection is written
// in a file of the worktree, read here and taken out of the diff, never
// parsed out of prose; closing words of which nothing read are posted as
// they came, so that an objection written there is not lost in silence.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/agent"
)

// ObjectionsFile is where, in its worktree, its agent writes its
// objections to frozen tests: a YAML list, one objection an item.
const ObjectionsFile = ".workline/objections.yaml"

// BeyondFile is where, in its worktree, its agent says why it changed
// each file beyond the issue's Scope (ADR-0065, change 2): YAML, a path
// to its one-line reason.
const BeyondFile = ".workline/beyond.yaml"

// LeftFile is where, in its worktree, its agent lists what its change
// leaves that keeps the issue open, read out of no prose: a YAML list, an item
// what is left and why. With an item its pull request is part of the
// issue; with none, or no file, it closes it.
const LeftFile = ".workline/left.yaml"

// SubjectFile is where, in its worktree, its agent writes its summary.
const SubjectFile = ".workline/subject"

// TriedFile is where, in its worktree, its agent lists what it tried
// beyond the tests (a command the issue names, a run by hand): a YAML
// list, one try an item, shown under `## Tried` as it wrote it; never
// read out of prose (B4 in
// https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/developer-rules.md).
const TriedFile = ".workline/tried.yaml"

// triedOut, in a run's out/, holds the tries its agent listed, one
// inert line each, as JSON; absent when it listed none.
const triedOut = "tried.json"

// unreadMax bounds the words posted as they came, cut at a line.
const unreadMax = 4000

// agentWords are its agent's objections, its reasons for the files
// beyond the Scope and what it lists as left (nil with no LeftFile),
// read from its worktree's files, then removed so that its diff never
// holds them; and, as they came, its words that did not read: a file,
// its closing words.
func agentWords(runDir string) (objections []intent.Intention, beyond map[string]string, left, unread []string, err error) {
	if tree := agent.Worktree(runDir); tree != "" {
		data, said, err := wordsFile(tree, LeftFile, "list of what is left")
		if err != nil {
			return nil, nil, nil, nil, err
		}
		unread = append(unread, said...)
		if data != nil {
			read, said := leftRead(data)
			left, unread = read, append(unread, said...)
		}
		data, said, err = wordsFile(tree, BeyondFile, "reasons for the files beyond the "+scopeName)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		unread = append(unread, said...)
		if data != nil {
			read, ok := beyondIn(data)
			if !ok {
				unread = append(unread, "Its file of reasons for the files beyond the "+scopeName+", `"+BeyondFile+"`, could not be read as YAML. As it came:\n\n"+quoted(string(data)))
			}
			beyond = read
		}
		data, said, err = wordsFile(tree, TriedFile, "list of tries")
		if err != nil {
			return nil, nil, nil, nil, err
		}
		unread = append(unread, said...)
		if data != nil {
			unread = append(unread, triedWrite(runDir, data)...)
		}
		data, said, err = wordsFile(tree, SubjectFile, "subject")
		if err != nil {
			return nil, nil, nil, nil, err
		}
		unread = append(unread, said...)
		_ = os.WriteFile(filepath.Join(runDir, "out", "subject"), data, 0o644)
		// A link is never followed: what it leads to is not its agent's
		// to post. Removed, a folder whole, it reaches no branch either.
		data, said, err = wordsFile(tree, ObjectionsFile, "objections file")
		if err != nil {
			return nil, nil, nil, nil, err
		}
		unread = append(unread, said...)
		if data != nil {
			read, ok := objectionsIn(data)
			if !ok {
				unread = append(unread, "Its objections file, `"+ObjectionsFile+"`, could not be read as YAML. As it came:\n\n"+quoted(string(data)))
			}
			objections = read
		}
	}
	if data, err := os.ReadFile(filepath.Join(runDir, "out", agent.ClosingUnread)); err == nil && strings.TrimSpace(string(data)) != "" {
		unread = append(unread, "Its agent's closing words, as it wrote them: the engine applies nothing from them.\n\n"+quoted(string(data)))
	}
	return objections, beyond, left, unread, nil
}

// wordsFile reads, then removes, a file its agent writes in its worktree
// beside its code: never followed when a link, nor read when not a plain
// file (said, removed); nil, nothing said, when absent.
func wordsFile(tree, name, what string) (data []byte, said []string, err error) {
	file := filepath.Join(tree, filepath.FromSlash(name))
	st, err := os.Lstat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil, nil
	case err != nil:
		return nil, nil, fmt.Errorf("its agent's %s: %w", name, err)
	case !st.Mode().IsRegular():
		if err := os.RemoveAll(file); err != nil {
			return nil, nil, fmt.Errorf("its agent's %s: %w", name, err)
		}
		return nil, []string{"Its " + what + ", `" + name + "`, is not a plain file (a link, or a folder): not followed, not read, removed."}, nil
	}
	if data, err = os.ReadFile(file); err != nil {
		return nil, nil, fmt.Errorf("its agent's %s: %w", name, err)
	}
	if err := os.Remove(file); err != nil {
		return nil, nil, fmt.Errorf("its agent's %s: %w", name, err)
	}
	return data, nil, nil
}

// leftRead is a list of what is left as it reads; one that does not is
// never read as nothing left: it keeps the issue open, said, and is
// shown as it came.
func leftRead(data []byte) (left, unread []string) {
	if read, ok := leftIn(data); ok {
		return read, nil
	}
	return []string{"- Its list of what is left, `" + LeftFile + "`, could not be read as YAML: shown below, as it came."},
		[]string{"Its list of what is left, `" + LeftFile + "`, could not be read as YAML. As it came:\n\n" + quoted(string(data))}
}

// leftAnswered takes out of an answer's proposals the patches that write
// LeftFile or TriedFile whole: an agent that answers with patches,
// editing no worktree, lists what is left and what it tried in the same
// files. listed says it wrote LeftFile.
func leftAnswered(runDir string, proposed []intent.Intention) (rest []intent.Intention, left, unread []string, listed bool) {
	for _, in := range proposed {
		m, _ := in.Value.(map[string]any)
		content, whole := m["content"].(string)
		file := path.Clean(filepath.ToSlash(fmt.Sprint(m["file"])))
		switch {
		case in.Kind != "patch" || !whole:
			rest = append(rest, in)
		case file == LeftFile:
			left, unread = leftRead([]byte(content))
			listed = true
		case file == TriedFile:
			unread = append(unread, triedWrite(runDir, []byte(content))...)
		default:
			rest = append(rest, in)
		}
	}
	return rest, left, unread, listed
}

// triedWrite keeps the tries a TriedFile lists in the run's out/, one
// inert line each; one that does not read is shown as it came, and no
// try is kept from it.
func triedWrite(runDir string, data []byte) (unread []string) {
	var items []any
	if yaml.Unmarshal(data, &items) != nil {
		return []string{"Its list of tries, `" + TriedFile + "`, could not be read as YAML. As it came:\n\n" + quoted(string(data))}
	}
	var lines []string
	for _, it := range items {
		var line string
		switch x := it.(type) {
		case map[string]any:
			keys := slices.Sorted(maps.Keys(x))
			for i, k := range keys {
				keys[i] = fmt.Sprintf("%s: %v", k, x[k])
			}
			line = strings.Join(keys, "; ")
		default:
			line = fmt.Sprint(x)
		}
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, devmark.InertLine(line))
		}
	}
	if len(lines) > 0 {
		if out, err := json.Marshal(lines); err == nil {
			_ = os.WriteFile(filepath.Join(runDir, "out", triedOut), out, 0o644)
		}
	}
	return nil
}

// triedIn are the tries its agent listed in this run, nil when none.
func triedIn(runDir string) []string {
	data, err := os.ReadFile(filepath.Join(runDir, "out", triedOut))
	if err != nil {
		return nil
	}
	var lines []string
	if json.Unmarshal(data, &lines) != nil {
		return nil
	}
	return lines
}

// leftIn reads a list of what is left: a list, each item a text or a map
// of what is left to why; one line an item, inert. Empty, nothing is
// left: never nil, so that a list written empty clears an earlier one.
func leftIn(data []byte) ([]string, bool) {
	var items []any
	if yaml.Unmarshal(data, &items) != nil {
		return nil, false
	}
	out := []string{}
	for _, it := range items {
		var line string
		lead := leftLead
		switch x := it.(type) {
		case string:
			line = x
		case map[string]any:
			x = maps.Clone(x)
			if to, ok := x[leftTo].(string); ok && leftLeads[to] != "" {
				lead = leftLeads[to] // its owner, from the field: never read in its words
				delete(x, leftTo)
			}
			keys := slices.Sorted(maps.Keys(x))
			for i, k := range keys {
				keys[i] = fmt.Sprintf("%s: %v", k, x[k])
			}
			line = strings.Join(keys, "; ")
		default:
			return nil, false
		}
		if line = strings.Join(strings.Fields(line), " "); line == "" {
			return nil, false
		}
		out = append(out, lead+devmark.InertLine(line))
	}
	return out, true
}

// beyondIn reads a file of reasons: a map, path to reason, or a list of
// such maps, or of {file, why}. Each path cleaned, its reason one line.
func beyondIn(data []byte) (map[string]string, bool) {
	var v any
	if yaml.Unmarshal(data, &v) != nil {
		return nil, false
	}
	out := map[string]string{}
	put := func(file, why any) bool {
		f, ok := file.(string)
		if !ok || strings.TrimSpace(f) == "" {
			return false
		}
		out[path.Clean(filepath.ToSlash(strings.Trim(strings.TrimSpace(f), "`")))] = strings.Join(strings.Fields(fmt.Sprint(why)), " ")
		return true
	}
	var items []any
	switch x := v.(type) {
	case nil:
		return out, true
	case []any:
		items = x
	default:
		items = []any{x}
	}
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, false
		}
		if f, ok := m["file"]; ok {
			if !put(f, m["why"]) {
				return nil, false
			}
			continue
		}
		for f, why := range m {
			if !put(f, why) {
				return nil, false
			}
		}
	}
	return out, true
}

// objectionsIn reads an objections file: a list, or one objection alone;
// an item an objection, or one written as the answer's `comment` or
// `objection` holding it. Each becomes the comment the bounds read.
func objectionsIn(data []byte) ([]intent.Intention, bool) {
	var v any
	if yaml.Unmarshal(data, &v) != nil {
		return nil, false
	}
	items, isList := v.([]any)
	if !isList {
		if v == nil {
			return nil, true
		}
		items = []any{v}
	}
	var out []intent.Intention
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, false
		}
		if c, ok := m["comment"].(map[string]any); ok && len(m) == 1 {
			m = c
		}
		if o, ok := m["objection"].(map[string]any); ok && len(m) == 1 {
			m = o
		}
		out = append(out, intent.Intention{Kind: "comment", Value: map[string]any{"objection": m}})
	}
	return out, true
}

// quoted is an agent's text as it came, in a fence it cannot close, cut
// at unreadMax, a record's marker in it defused: words posted are never
// read back as the engine's own.
func quoted(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > unreadMax {
		cut := strings.LastIndexByte(text[:unreadMax], '\n')
		if cut <= 0 {
			cut = unreadMax
		}
		text = strings.ToValidUTF8(text[:cut], "") + "\n… (cut: whole in the run's folder)"
	}
	text = devmark.Unclosing(strings.ReplaceAll(text, "<!--", "<!- -"))
	fence := "~~~"
	for strings.Contains(text, fence) {
		fence += "~"
	}
	return fence + "\n" + text + "\n" + fence + "\n"
}
