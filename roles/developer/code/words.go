package developer

// What its agent says beside its code (ADR-0056, #746): the worktree's
// diff is its code, so its words never cost it. An objection is written
// in a file of the worktree, read here and taken out of the diff, never
// parsed out of prose; closing words of which nothing read are posted as
// they came, so that an objection written there is not lost in silence.

import (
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

	"github.com/JN0V/workline/internal/agent"
	"github.com/JN0V/workline/internal/intent"
	"github.com/JN0V/workline/internal/kit/devmark"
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

// unreadMax bounds the words posted as they came.
const unreadMax = 3000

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

// leftAnswered takes out of an answer's proposals the patch that writes
// LeftFile whole: an agent that answers with patches, editing no
// worktree, lists what is left in the same file. listed says one did.
func leftAnswered(proposed []intent.Intention) (rest []intent.Intention, left, unread []string, listed bool) {
	for _, in := range proposed {
		m, _ := in.Value.(map[string]any)
		content, whole := m["content"].(string)
		if in.Kind != "patch" || !whole || path.Clean(filepath.ToSlash(fmt.Sprint(m["file"]))) != LeftFile {
			rest = append(rest, in)
			continue
		}
		left, unread = leftRead([]byte(content))
		listed = true
	}
	return rest, left, unread, listed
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
		out = append(out, lead+devmark.InertText(line))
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
