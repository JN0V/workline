package reviewer

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/checks/commitmsg"
)

// commentStyles are the line-comment openers of a file, by its extension;
// a file not listed is read with both `//` and `#`.
var commentStyles = map[string][]string{
	"slash": {"//", "/*", "*"},
	"hash":  {"#"},
	"dash":  {"--"},
}

var styleOf = map[string]string{
	".go": "slash", ".js": "slash", ".mjs": "slash", ".cjs": "slash", ".ts": "slash", ".tsx": "slash", ".jsx": "slash",
	".java": "slash", ".kt": "slash", ".kts": "slash", ".scala": "slash", ".swift": "slash", ".c": "slash", ".h": "slash",
	".cc": "slash", ".cpp": "slash", ".hpp": "slash", ".cs": "slash", ".rs": "slash", ".php": "slash", ".dart": "slash",
	".ino": "slash", ".proto": "slash",
	".py": "hash", ".sh": "hash", ".bash": "hash", ".rb": "hash", ".pl": "hash", ".r": "hash", ".yaml": "hash",
	".yml": "hash", ".toml": "hash", ".cfg": "hash", ".conf": "hash", ".mk": "hash", ".ps1": "hash",
	".sql": "dash", ".lua": "dash", ".hs": "dash",
}

// comment returns the text of the comment a line holds, whether it holds
// one, and whether the comment is the whole line rather than what follows
// code after `//` or ` #`.
func comment(file, line string) (text string, ok, whole bool) {
	openers := []string{"//", "#"}
	style := styleOf[strings.ToLower(path.Ext(file))]
	if base := path.Base(file); base == "Makefile" || base == "Dockerfile" {
		style = "hash"
	}
	if style != "" {
		openers = commentStyles[style]
	}
	t := strings.TrimSpace(line)
	for _, o := range openers {
		if strings.HasPrefix(t, o) {
			if o == "*" && strings.HasPrefix(t, "*/") {
				return "", false, false
			}
			return strings.TrimSpace(strings.TrimPrefix(t, o)), true, true
		}
	}
	// A comment after code: its opener outside any string.
	for _, o := range openers {
		if o == "*" || o == "/*" {
			continue
		}
		if i := strings.Index(line, " "+o+" "); i > 0 && strings.Count(line[:i], `"`)%2 == 0 && strings.Count(line[:i], "'")%2 == 0 {
			return strings.TrimSpace(line[i+len(o)+1:]), true, false
		}
	}
	return "", false, false
}

// internalCodeLevel is the level internal-code gives: block when the
// project sets it so, in the setting, or in its enforce, which for this
// rule raises a warning too: before warn was its default, enforce's block
// kept it holding, and a project saying block never gets less.
func internalCodeLevel(s Settings, enforce map[string]string) string {
	if enforce["internal-code"] == "block" {
		return "block"
	}
	return s.InternalCode
}

// mechanical runs the rule no judgement is needed for on the comments a
// change adds: a code internal to the project, at the level the setting
// internal-code gives it, a warning unless the project sets block. A line
// the change did not add is not looked at; whatever else a comment says
// is the reader's to judge.
func mechanical(c Change, s Settings, codes commitmsg.Settings) ([]verdict.Finding, error) {
	files := make([]string, 0, len(c.Added))
	for f := range c.Added {
		files = append(files, f)
	}
	sort.Strings(files)
	var out []verdict.Finding
	for _, f := range files {
		for _, l := range c.Added[f] {
			text, ok, _ := comment(f, l.Text)
			if !ok {
				continue
			}
			found, err := commitmsg.InternalCodes(text, codes)
			if err != nil {
				return nil, err
			}
			for _, code := range found {
				out = append(out, verdict.Finding{Rule: "internal-code", Level: s.InternalCode, Where: fmt.Sprintf("%s:%d", f, l.At),
					Message: fmt.Sprintf("%q means nothing to a reader of the code: say what it refers to", code)})
			}
		}
	}
	return out, nil
}
