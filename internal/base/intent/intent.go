// Package intent reads the proposals an agent writes and checks them against
// the closed catalogue (docs/spec/role-contract.md, "Intentions").
package intent

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/udiff"
	"go.yaml.in/yaml/v3"
)

// Catalogue is every kind of intention the engine knows how to apply.
var Catalogue = map[string]bool{
	"commit-message": true,
	"patch":          true,
	"comment":        true,
	"label":          true,
	"issue":          true,
	"handoff":        true,
	"note":           true,
	"open":           true, // an issue opened from a file's text, quoted (docs/spec/backlog-acts.md)
	"skip":           true, // an item of a file an import does not open, and why; read by the import's map, never applied (docs/spec/backlog-acts.md)
	"milestone":      true, // an issue put in a release's milestone (docs/spec/backlog-acts.md)
	"order":          true, // an issue's priority set, one label of four (docs/spec/backlog-acts.md), an effort beside it
	"effort":         true, // an issue's effort set, split from an order by the engine (docs/adr/0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md)
	"kind":           true, // an issue's kind label set, bug, feature or task, where none is; a person's kept (docs/adr/0039-issue-sections-are-read-by-meaning-the-kind-is-the-forges.md)
	"size":           true, // an issue granted the size tier large, ×2 its runs' size targets (docs/adr/0064-size-is-a-target-not-a-wall.md)
	"sources":        true, // the code an issue is about, named, its evidence quoted (docs/spec/backlog-acts.md)
	"close":          true, // an issue closed as a duplicate or obsolete, its evidence quoted (docs/spec/backlog-acts.md)
	"keep":           true, // an issue announced obsolete kept open (docs/spec/backlog-acts.md, docs/adr/0024-obsolete-is-announced-then-closed-on-silence-and-a-second-judge.md)
	"refine":         true, // the sections an issue lacks written, Need and Validation as drafts (docs/spec/backlog-acts.md)
	"ready":          true, // an issue moved to ready, once the engine finds it so (docs/spec/backlog-acts.md)
	"unready":        true, // a ready issue moved back to refine: done, its reason on the issue (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, amended)
	"unblock":        true, // a blocked issue read again, sent back to the state it came from or to refine (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, amended)
	"weigh":          true, // what crossed on an issue the line asked it to weigh, a count or a clock: go, wait, or a person
	"blocked":        true, // a blocked issue read again, kept blocked, its reason said afresh (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, amended)
	"ask":            true, // the reporter asked what is missing (docs/spec/backlog-acts.md)
	"assume":         true, // a question left unanswered past the delay taken as the role's assumption, written on the issue (docs/adr/0060-the-person-is-on-the-loop.md)
	"verification":   true, // an issue's Verification written by the tester from its tests, a person's kept (docs/adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md)
	"split":          true, // a need split into issues of their own, linked to it (docs/spec/backlog-acts.md)
	"rename":         true, // an issue's title set; a person's kept (docs/spec/backlog-acts.md)
	"depend":         true, // what an issue waits on: the forge's relation, or a line in its body (docs/adr/0028-an-issue-names-what-it-waits-on.md)
	"undepend":       true, // a link the role set taken off: done once its blockers close, proposed while one is open (docs/adr/0028-an-issue-names-what-it-waits-on.md)
	"finding":        true, // a lens's answer (in/parts): a defect, its cause quoted; read by pre, never applied (docs/adr/0020-the-reviewer-finds-the-engine-verifies-the-person-merges.md)
	"triage":         true, // the inspector's answer (in/parts): a gate's new finding explained, a likely false positive said, its place in the fixes; read by pre, never applied (docs/adr/0049-the-inspector-judges-the-new-findings-of-the-projects-tools.md)
	"claim":          true, // a part's answer (in/parts), read by pre; or why a patch takes words out, read by post; never applied
	"read":           true, // a judge's ask to read code before it answers, served at the commit judged; never applied (docs/adr/0045-the-judge-asks-for-the-code-it-needs.md)
	"quote":          true, // the code a judge's no rests on, found again before a finding is dropped; never applied (docs/adr/0045-the-judge-asks-for-the-code-it-needs.md)
	"scenario":       true, // the intent lens's answer (in/parts): a scenario of the issue done, its code and test quoted; read by pre, never applied
	"covers":         true, // a scenario and the tests that check it, or why none can, the tester's agent's; read by post, never applied (docs/adr/0065-code-only-what-converges-language-knowledge-in-packs.md)
}

// WhyMark, in the body of a comment a role asks written when its merge
// request does not open (out/merge-request.yaml's `unopened:`), is
// replaced by what failed.
const WhyMark = "{why}"

// Intention is one proposal: its kind and its value.
type Intention struct {
	Kind  string
	Value any
}

// Read loads out/intentions.yaml: a list of one-key maps, e.g.
// `- commit-message: "fix: ..."`. A missing file means no intentions.
func Read(path string) ([]Intention, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var raw []map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("intentions: %w", err)
	}
	var out []Intention
	for i, m := range raw {
		if len(m) != 1 {
			return nil, fmt.Errorf("intentions: entry %d must have exactly one kind", i+1)
		}
		for k, v := range m {
			out = append(out, Intention{Kind: k, Value: v})
		}
	}
	return out, nil
}

// Kinds lists the kinds of a set of intentions, in order.
func Kinds(in []Intention) []string {
	var k []string
	for _, i := range in {
		k = append(k, i.Kind)
	}
	return k
}

// Merge returns the fallback proposals with the agent's in place of those of
// the same kind (docs/spec/role-contract.md, "One run"). A patch replaces only
// the fallback patches of the files it touches: the agent fixing one doc does
// not drop what the role regenerated in another. A fallback patch given as a
// diff replaces nothing and is never replaced: it holds only the lines it
// changes, and is applied after the agent's, beside them.
func Merge(fallback, agent []Intention) []Intention {
	proposed := map[string]bool{}
	patched := map[string]bool{}
	for _, a := range agent {
		proposed[a.Kind] = true
		if a.Kind == "patch" {
			for _, f := range PatchFiles(a.Value) {
				patched[f] = true
			}
		}
	}
	var out, beside []Intention
	for _, f := range fallback {
		_, isDiff := f.Value.(string)
		switch {
		case f.Kind == "patch" && isDiff:
			beside = append(beside, f)
		case f.Kind == "patch":
			kept := true
			for _, file := range PatchFiles(f.Value) {
				kept = kept && !patched[file]
			}
			if kept {
				out = append(out, f)
			}
		case !proposed[f.Kind] || sticky(f) || own(f):
			out = append(out, f) // a role's sticky proposal is its own record, and an act pre decided is the engine's: neither an alternative to the agent's
		}
	}
	return append(append(out, agent...), beside...)
}

// PatchFiles lists the files a patch names: its `file`, or the `+++` lines of
// its diff. It reads names only; whether the diff applies is checked later.
func PatchFiles(v any) []string {
	if m, ok := v.(map[string]any); ok {
		if f, ok := m["file"].(string); ok {
			return []string{path.Clean(f)}
		}
		return nil
	}
	diff, _ := v.(string)
	var files []string
	old := ""
	for _, l := range strings.Split(diff, "\n") {
		if p, ok := strings.CutPrefix(l, "--- "); ok {
			old = udiff.Name(p, "a/")
		}
		if p, ok := strings.CutPrefix(l, "+++ "); ok {
			if p = udiff.Name(p, "b/"); p == "/dev/null" { // a deletion: the file is the one it deletes
				p = old
			}
			files = append(files, path.Clean(p))
		}
	}
	return files
}

// Slug is the task a merge request's key names (out/merge-request.yaml), as
// the role's branch carries it, workline/<role>/<task>: lowercase letters,
// digits and dashes. A role tells by it whether a task of its own waits.
func Slug(key string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(key) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// Write saves proposals in the same shape Read expects. No proposals, no file.
func Write(path string, in []Intention) error {
	if len(in) == 0 {
		return nil
	}
	data, err := Marshal(in)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Marshal writes proposals as Read reads them: YAML, or JSON — which YAML
// reads too — when the YAML written would not read back: the YAML library
// writes a text starting with a tab as a block it then refuses ("found a
// tab character where an indentation space is expected"), and code quoted
// from a file often starts with one.
func Marshal(in []Intention) ([]byte, error) {
	list := make([]map[string]any, len(in))
	for i, x := range in {
		list[i] = map[string]any{x.Kind: x.Value}
	}
	data, err := yaml.Marshal(list)
	if err != nil {
		return nil, err
	}
	var back []map[string]any
	if yaml.Unmarshal(data, &back) == nil {
		return data, nil
	}
	data, err = json.MarshalIndent(list, "", "  ")
	return append(data, '\n'), err
}

// applyOrder is the order intentions are applied in, whatever order they were
// proposed in: files first, then what depends on them, then what only informs.
var applyOrder = map[string]int{
	"commit-message": 0, "patch": 1, "label": 2, "comment": 3, "verification": 3, "open": 4, "sources": 5, "close": 6, "keep": 6, "milestone": 7, "order": 8, "effort": 8, "kind": 8, "size": 9, "refine": 9, "ready": 10, "unready": 10, "unblock": 10, "blocked": 10, "weigh": 10, "ask": 11, "assume": 11, "split": 12, "rename": 13, "depend": 13, "undepend": 13, "issue": 14, "handoff": 15, "note": 16,
}

// SortForApply puts intentions in apply order, keeping the proposed order within a kind.
func SortForApply(in []Intention) {
	sort.SliceStable(in, func(i, j int) bool { return applyOrder[in[i].Kind] < applyOrder[in[j].Kind] })
}

// NormalizeDiff adds the `diff --git` line each file of a diff needs, when an
// agent left it out. git apply --recount relies on it to tell where a file
// ends: without it, a new file's `--- /dev/null` is read as a line removed
// from the file before. A file created or deleted also gets its mode line.
func NormalizeDiff(diff string) string {
	lines := strings.Split(diff, "\n")
	var out []string
	for i, l := range lines {
		if strings.HasPrefix(l, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ ") &&
			(i == 0 || !strings.HasPrefix(lines[i-1], "diff --git ") && !strings.HasPrefix(lines[i-1], "new file mode") &&
				!strings.HasPrefix(lines[i-1], "deleted file mode") && !strings.HasPrefix(lines[i-1], "index ")) {
			from := name(strings.TrimPrefix(l, "--- "), "a/")
			to := name(strings.TrimPrefix(lines[i+1], "+++ "), "b/")
			switch {
			case from == "/dev/null":
				out = append(out, "diff --git a/"+to+" b/"+to, "new file mode 100644")
			case to == "/dev/null":
				out = append(out, "diff --git a/"+from+" b/"+from, "deleted file mode 100644")
			default:
				out = append(out, "diff --git a/"+from+" b/"+to)
			}
		}
		out = append(out, l)
	}
	return mergeOverlapping(strings.Join(addedWhole(out), "\n"))
}

// addedWhole reads an agent's wrapped line in a new file's hunk, an
// indented line written without its `+` (trial #56), as one of the
// file's: a file made from /dev/null has no line to keep, so git refuses
// it as a corrupt patch. Only such a line, and only up to the lines the
// hunk's header says it adds: a blank line, a line of plain prose, or a
// `-` line ends the repair, and what follows is left for git to judge.
// NormalizeDiff runs it for every role's patch.
func addedWhole(lines []string) []string {
	header := func(i int) bool {
		return strings.HasPrefix(lines[i], "diff --git ") ||
			strings.HasPrefix(lines[i], "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ ")
	}
	created, left := false, 0 // in a new file; the lines its hunk has yet to add
	for i, l := range lines {
		switch {
		case header(i): // a `diff --git` line is none of /dev/null
			created, left = strings.TrimSpace(strings.TrimPrefix(l, "--- ")) == "/dev/null", 0
		case strings.HasPrefix(l, "@@"):
			left = 0
			if m := newCount.FindStringSubmatch(l); created && m != nil {
				left = 1
				if m[1] != "" {
					left, _ = strconv.Atoi(m[1])
				}
			}
		case left <= 0 || strings.HasPrefix(l, `\`):
		case strings.HasPrefix(l, "+"):
			left--
		case strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t"):
			if strings.TrimSpace(l) == "" {
				left = 0 // a blank line: the hunk's end, whatever its count
				continue
			}
			lines[i] = "+" + l
			left--
		default: // a `-` line, a blank one, prose: the repair ends
			left = 0
		}
	}
	return lines
}

// newCount is the count of lines a hunk's header says it adds: `+1,61`.
var newCount = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+\d+(?:,(\d+))? @@`)

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// mergeOverlapping joins two hunks of a file that overlap on lines both give
// as the same context: agents write a change twice over that way, and git
// apply refuses it. Hunks overlapping otherwise, or one starting above the
// hunk before it, are left for git to refuse.
func mergeOverlapping(diff string) string {
	type hunk struct {
		header             string // kept as written unless the hunk is merged
		merged             bool
		oldStart, newStart int
		lines              []string
	}
	oldLines := func(h hunk) []string {
		var o []string
		for _, l := range h.lines {
			if l == "" || l[0] == ' ' || l[0] == '-' {
				o = append(o, l)
			}
		}
		return o
	}
	emit := func(out []string, h hunk) []string {
		if !h.merged {
			return append(append(out, h.header), h.lines...)
		}
		oldN, newN := 0, 0
		for _, l := range h.lines {
			switch {
			case l == "" || l[0] == ' ':
				oldN, newN = oldN+1, newN+1
			case l[0] == '-':
				oldN++
			case l[0] == '+':
				newN++
			}
		}
		return append(append(out, fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.oldStart, oldN, h.newStart, newN)), h.lines...)
	}
	lines := strings.Split(diff, "\n")
	var out []string
	var cur *hunk
	flush := func() {
		if cur != nil {
			out = emit(out, *cur)
			cur = nil
		}
	}
	for i := 0; i < len(lines); i++ {
		m := hunkHeader.FindStringSubmatch(lines[i])
		if m == nil {
			if cur != nil && (lines[i] == "" || strings.ContainsRune(" -+\\", rune(lines[i][0]))) &&
				(!strings.HasPrefix(lines[i], "--- ") || i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "+++ ")) {
				cur.lines = append(cur.lines, lines[i])
				continue
			}
			flush()
			out = append(out, lines[i])
			continue
		}
		next := hunk{header: lines[i]}
		_, _ = fmt.Sscan(m[1], &next.oldStart)
		_, _ = fmt.Sscan(m[2], &next.newStart)
		if cur != nil {
			have := oldLines(*cur)
			overlap := cur.oldStart + len(have) - next.oldStart
			// The next hunk's own lines, up to the next header.
			j := i + 1
			for ; j < len(lines) && !hunkHeader.MatchString(lines[j]) && !strings.HasPrefix(lines[j], "diff --git ") &&
				(!strings.HasPrefix(lines[j], "--- ") || j+1 >= len(lines) || !strings.HasPrefix(lines[j+1], "+++ ")); j++ {
				next.lines = append(next.lines, lines[j])
			}
			if overlap > 0 && overlap <= len(have) && overlap <= len(next.lines) && sameContext(have[len(have)-overlap:], next.lines[:overlap]) {
				cur.lines = append(cur.lines, next.lines[overlap:]...)
				cur.merged = true
				i = j - 1
				continue
			}
			flush()
			cur = &next
			i = j - 1
			continue
		}
		cur = &next
	}
	flush()
	return strings.Join(out, "\n")
}

// sameContext says whether both runs are the same lines, all context.
func sameContext(a, b []string) bool {
	for k := range a {
		ca, cb := a[k], b[k]
		if ca == "" {
			ca = " "
		}
		if cb == "" {
			cb = " "
		}
		if ca[0] != ' ' || cb[0] != ' ' || ca != cb {
			return false
		}
	}
	return true
}

func name(header, prefix string) string {
	header, _, _ = strings.Cut(strings.TrimSpace(header), "\t")
	return strings.TrimPrefix(header, prefix)
}

// sticky says whether a proposal keeps one comment or issue in place.
// own says whether a fallback is an act pre decided itself, kept beside
// the agent's of the same kind (a person's acceptance, read on a label).
func own(in Intention) bool {
	m, _ := in.Value.(map[string]any)
	o, _ := m["own"].(bool)
	return o
}

func sticky(in Intention) bool {
	m, ok := in.Value.(map[string]any)
	if !ok {
		return false
	}
	_, key := m["sticky"]
	return key
}
