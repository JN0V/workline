package work

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/pathglob"
)

var (
	// scopeWord is a word in backticks: what a Scope names.
	scopeWord = regexp.MustCompile("`([^`\\s]+)`")
	// lineRef is a line or a span of lines after a file: `parts.go:943`,
	// `x.go:12-30`.
	lineRef = regexp.MustCompile(`:\d+(-\d+)?$`)
)

// guessMark is a Scope's line that says its paths are a guess: `Guessed:`
// at its start, bold or in a bullet as well (#970).
var guessMark = regexp.MustCompile(`(?mi)^\s*(?:[-*]\s+)?[*_]*guessed[*_]*\s*:`)

// newMark is a Scope's line that names files to create: `New:` at its
// start, bold or in a bullet as well (ADR-0065, change 2).
var newMark = regexp.MustCompile(`(?mi)^\s*(?:[-*]\s+)?[*_]*new[*_]*\s*:`)

// readMark is a Scope's line that names files to read, never to change:
// `Read:`, `Related:` or `See:` at its start, bold or in a bullet as well.
var readMark = regexp.MustCompile(`(?mi)^\s*(?:[-*]\s+)?[*_]*(?:read|related|see)[*_]*\s*:`)

// changeVerb is a verb asking a file to change, in the imperative: the
// first word of a Scope's sentence (`drop the heartbeat job`, `Update
// the default`). A verb in another form or place only tells of the file
// (`where the tests are written`, `fixes are applied`).
var changeVerb = regexp.MustCompile(`(?i)^(?:also\s+|then\s+)?(?:` +
	`change|edit|update|modify|add|remove|delete|rename|replace|rewrite|write|fix|drop|` +
	`move|create|bump|extend|amend|insert|append)\b`)

// sentenceEnd ends a sentence of a Scope's line, its backticked words
// masked: `.`, `;`, `!` or `?` before a space or the line's end.
var sentenceEnd = regexp.MustCompile(`[.;!?]+(?:\s+|$)`)

// masked is a backticked word of a line masked, its index between NULs,
// so the dots of a path end no sentence.
var masked = regexp.MustCompile("\x00(\\d+)\x00")

// lineHead is a Scope's line led by the files it is about, then a colon:
// "- `a.go` and `b.go`: drop the heartbeat job", its words masked.
var lineHead = regexp.MustCompile(`^\s*(?:[-*]\s+)?[*_]*((?:\x00\d+\x00[*_]*(?:\s*(?:,|and|or|&)\s*)?)+)\s*:`)

// fileWord is a Scope's backticked word written as a file or a folder: a
// `/` in it, or an extension (`b.go`, `ci.yml`), not a name (`Guarded`,
// `os.Getenv`).
var fileWord = regexp.MustCompile(`/|\.[a-z0-9]{1,5}$`)

// continued is a line going on with the bullet above it: indented, and no
// bullet of its own.
var continued = regexp.MustCompile(`^[ \t]+[^-*+ \t]`)

// scopeLines are a Scope's lines, a bullet wrapped over several lines
// joined into one: "- `ci.yml`:\n  change it" is one line.
func scopeLines(scope string) []string {
	var out []string
	for _, l := range strings.Split(scope, "\n") {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" && continued.MatchString(l) {
			out[len(out)-1] += " " + strings.TrimSpace(l)
			continue
		}
		out = append(out, l)
	}
	return out
}

// AsksChange are the words in backticks of a Scope's lines that ask their
// files to change, not only name them (#2483, #2645): every word of a
// line marked `New:`; the files a sentence starting with a verb of change
// names (`Change` `ci.yml` to run the tests; `a.go`: see it. Also create
// `b.go`); or, when it names none, the files its line is led by, before
// its colon (`a.go`: drop the job). A verb governs those files only: the
// other words of its line (`lib.sh`: add mul; the CI in `ci.yml` runs
// it) stay names. A bullet wrapped over several lines is read as one. A
// line marked `Read:` (or `Related:`, `See:`), or one naming a file alone
// or in other words (`where the tests are written`), only names it.
func AsksChange(scope string) []string {
	var out []string
	add := func(ws ...string) {
		for _, w := range ws {
			if !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
	}
	for _, l := range scopeLines(scope) {
		if readMark.MatchString(l) {
			continue
		}
		words := ScopeWords(l)
		if newMark.MatchString(l) {
			add(words...)
			continue
		}
		n := -1
		m := scopeWord.ReplaceAllStringFunc(l, func(string) string {
			n++
			return "\x00" + strconv.Itoa(n) + "\x00"
		})
		of := func(s string) []string {
			var ws []string
			for _, i := range masked.FindAllStringSubmatch(s, -1) {
				k, _ := strconv.Atoi(i[1])
				ws = append(ws, words[k])
			}
			return ws
		}
		var head []string
		if h := lineHead.FindStringSubmatchIndex(m); h != nil {
			head = of(m[h[2]:h[3]])
			m = m[h[1]:]
		}
		for _, sentence := range sentenceEnd.Split(m, -1) {
			if !changeVerb.MatchString(strings.TrimLeft(sentence, " \t*_-")) {
				continue
			}
			own := of(sentence)
			if head == nil {
				add(own...)
				continue
			}
			own = slices.DeleteFunc(own, func(w string) bool { return !fileWord.MatchString(w) })
			if len(own) == 0 {
				own = head
			}
			add(own...)
		}
	}
	return out
}

// Guessed says whether a Scope's text marks its paths a guess — written
// before the code they name was read: a line starting `Guessed:` (#970).
// Such paths hold no other issue back.
func Guessed(scope string) bool {
	return guessMark.MatchString(scope)
}

// codeUnread is a Scope's own word that no code was given when it was
// written, as Scopes said it before the `Guessed:` mark (#998): "no
// `init` code was given in this run". Two words at most before `code`,
// and the phrase ends there: "no other code was given a new name" is no
// guess.
var codeUnread = regexp.MustCompile(`(?im)\bno(?:\s+\S+){0,2}?\s+code\s+(?:was|were|has\s+been|had\s+been)\s+(?:given|read)(?:\s+in\s+this\s+run|\s+for\s+(?:it|this\s+issue)|\s*[.,;:)]|\s*$)`)

// CodeUnread says whether an old Scope's words say no code was given
// when it was written (#998): its paths hold no other issue back, as a
// `Guessed:` Scope's. Read only for overlap, never for the bounds.
func CodeUnread(scope string) bool {
	return codeUnread.MatchString(scope)
}

// MarksNew says whether a Scope's text names a file to create, on a line
// starting `New:`.
func MarksNew(scope string) bool {
	return newMark.MatchString(scope)
}

// fileExt is a file's extension, a letter first: never an Action's
// version, `@v4.1`.
var fileExt = regexp.MustCompile(`^\.[A-Za-z][A-Za-z0-9]{0,7}$`)

// NewPath says whether a Scope's word reads as a path to create: a
// file's extension or a trailing slash (`pkg/__init__.py`, `src/`), no
// `@` (`actions/checkout@v4.1` is an Action).
func NewPath(w string) bool {
	return !strings.Contains(w, "@") && (strings.HasSuffix(w, "/") || fileExt.MatchString(path.Ext(w)))
}

// Unfound are the paths a Scope writes in backticks, a folder in them,
// that files hold nothing of — no file, no folder, no file a glob
// matches — and no line `New:` names (ADR-0065, change 2): the product
// owner's writing check. A word with no `/` is no path to check (a
// name, `os.Getenv`); one whose first folder files lack, and with no
// file's extension, names something else (`dorny/paths-filter`).
func Unfound(scope string, files []string) []string {
	var out []string
	for _, line := range strings.Split(scope, "\n") {
		if newMark.MatchString(line) {
			continue
		}
		for _, w := range ScopeWords(line) {
			p := path.Clean(strings.ReplaceAll(w, `\`, "/"))
			if !strings.Contains(p, "/") || strings.HasPrefix(p, "../") || path.IsAbs(p) || slices.Contains(out, p) {
				continue
			}
			first := strings.SplitN(p, "/", 2)[0]
			if !Pattern(p) && !NewPath(w) && !held(files, first) {
				continue
			}
			if len(Files(p, files)) == 0 && !held(files, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// held says whether files hold p, a file or a folder.
func held(files []string, p string) bool {
	return slices.ContainsFunc(files, func(f string) bool { return f == p || strings.HasPrefix(f, p+"/") })
}

// ScopeWords are the words a Scope's text writes in backticks, each with
// a trailing line or span of lines taken off: `parts.go:943` names
// parts.go, as the product owner's writing rules ask a Scope to write it.
func ScopeWords(scope string) []string {
	var out []string
	for _, m := range scopeWord.FindAllStringSubmatch(scope, -1) {
		out = append(out, LineOff(m[1]))
	}
	return out
}

// Plain is a Scope's text with its words in backticks taken out: what
// it says in plain words, where a backticked glob's folder,
// `core/session/*.kts`, is not read as the whole folder.
func Plain(scope string) string {
	return scopeWord.ReplaceAllString(scope, " ")
}

// LineOff is a path with a trailing line or span of lines taken off:
// `parts.go:943` names parts.go.
func LineOff(p string) string {
	return lineRef.ReplaceAllString(p, "")
}

// InRepo is the file of files a Scope's word names: the word itself,
// cleaned, or else the one file whose path ends with it, so `parts.go`
// or `code/parts.go` names roles/documentalist/code/parts.go
// when no other file ends so. "" when none does, or several.
func InRepo(word string, files []string) string {
	p := path.Clean(strings.ReplaceAll(word, `\`, "/"))
	if p == "." || strings.HasPrefix(p, "../") || path.IsAbs(p) {
		return ""
	}
	found := ""
	for _, f := range files {
		switch {
		case f == p:
			return f
		case strings.HasSuffix(f, "/"+p):
			if found != "" {
				found = "\x00" // several: none named
			} else {
				found = f
			}
		}
	}
	if found == "\x00" {
		return ""
	}
	return found
}

// Pattern says whether a Scope's word names its files by a pattern,
// `src/calc/*.sh`: `*` within a folder, `**` across folders, `?` and
// `[...]` as in a shell (pathglob).
func Pattern(word string) bool {
	return strings.ContainsAny(word, "*?[")
}

// Files are the files of files a Scope's word names: the one InRepo
// names, or, a pattern, every file it matches, in files' order (#801:
// `src/calc/*.sh` named, nothing given). None when it names no file: a
// folder is the caller's to read.
func Files(word string, files []string) []string {
	if f := InRepo(word, files); f != "" {
		return []string{f}
	}
	if !Pattern(word) {
		return nil
	}
	p := path.Clean(strings.ReplaceAll(word, `\`, "/"))
	if strings.HasPrefix(p, "../") || path.IsAbs(p) {
		return nil
	}
	var out []string
	for _, f := range files {
		if f != "" && pathglob.Match(p, f) {
			out = append(out, f)
		}
	}
	return out
}
