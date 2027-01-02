package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// statedCase is a case whose issue 3 holds comments, a YAML list.
func statedCase(t *testing.T, comments string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "case.yaml")
	text := "case: x/y\nabout: z\ngiven:\n  repo: plain\n  forge:\n    issues:\n      - id: 3\n        title: t\n        labels: []\n        comments:\n" +
		comments + "run: {route: schedule}\n"
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// Given a case whose comments state the line's record by its fields,
// alone, under a text, and in a comment with its author, When the case
// is read, Then each comment holds the record as the engine writes it,
// its version with it, then the line's marker; and the engine's reader
// reads back the reason stated.
func TestACaseStatesARecordsFields(t *testing.T) {
	c, err := readCase(statedCase(t, `          - line-record: {hops: 1, body: 8a828a06be19, state: ready}
          - body: "**workline's line** blocks this issue."
            line-record: {state: blocked, body: 8a828a06be19, hops: 9, from: ready, why: 9 state steps}
          - {author: workline-bot, bot: true, line-record: {spent: {tester: [700], developer: [1000]}}}
          - a person's words
`))
	if err != nil {
		t.Fatal(err)
	}
	const sticky = "\n<!-- workline:sticky=line/state -->"
	issue := c.Given.Forge["issues"].([]any)[0].(map[string]any)
	comments := issue["comments"].([]any)
	for i, want := range []string{
		`<!-- workline:line-record {"state":"ready","body":"8a828a06be19","hops":1,"v":1} -->` + sticky,
		"**workline's line** blocks this issue.\n\n" +
			`<!-- workline:line-record {"state":"blocked","body":"8a828a06be19","hops":9,"from":"ready","why":"9 state steps","v":1} -->` + sticky,
		"",
		"a person's words",
	} {
		if got, _ := comments[i].(string); got != want {
			t.Errorf("comment %d: %q, want %q", i+1, comments[i], want)
		}
	}
	by := comments[2].(map[string]any)
	if by["body"] != `<!-- workline:line-record {"state":"","body":"","hops":0,"v":1,"spent":{"developer":[1000],"tester":[700]}} -->`+sticky ||
		by["author"] != "workline-bot" || by["bot"] != true || len(by) != 3 {
		t.Errorf("comment 3: %v", by)
	}
	if why := record.BlockedWhy([]string{comments[1].(string)}); why != "9 state steps" {
		t.Errorf("the engine reads %q as the block's reason, want the one stated", why)
	}
}

// Given a person's edits between two runs that state a record, When the
// case is read, Then the edit holds the record written.
func TestAnEditStatesARecordsFields(t *testing.T) {
	file := filepath.Join(t.TempDir(), "case.yaml")
	if err := os.WriteFile(file, []byte("case: x/y\nabout: z\ngiven: {repo: plain}\n"+
		"run: {route: schedule, then: again, between: {issues: [{id: 3, comments: [{line-record: {state: refine, hops: 2}}]}]}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := readCase(file)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Run.Between["issues"].([]any)[0].(map[string]any)["comments"].([]any)[0]
	if got != `<!-- workline:line-record {"state":"refine","body":"","hops":2,"v":1} -->`+"\n<!-- workline:sticky=line/state -->" {
		t.Errorf("the edit holds %q", got)
	}
}

// A record misstated fails the case, naming its file and what is wrong:
// it never passes on a record other than the one it states.
func TestARecordMisstatedFailsTheCase(t *testing.T) {
	for _, tc := range []struct{ name, comment, says string }{
		{"a field the engine does not have", "line-record: {state: ready, hop: 1}", `"hop"`},
		{"a field below, which it does not have", "line-record: {last-run: {tester: {state: tests, boddy: x}}}", `"boddy"`},
		{"a value of another type", "line-record: {state: ready, hops: one}", "hops"},
		{"a hash YAML reads as a number", "line-record: {state: ready, body: 123456789012}", "Record.body of type string: a text YAML reads as a number; quote it"},
		{"the version", "line-record: {state: ready, v: 1}", "`v` is the engine's to write"},
		{"a zero the engine leaves out", "line-record: {state: ready, heard: 0}", "`heard: 0` is stated, and the record the engine writes does not hold it so"},
		{"a value left empty", "line-record: {state: blocked, why: }", "`why: <nil>` is stated"},
		{"a name in capitals", "line-record: {state: ready, Hops: 1}", "`Hops: 1` is stated, and the record the engine writes does not hold it so"},
		{"no field", "line-record: {}", "no field stated"},
		{"no fields at all", "line-record:", "no field stated"},
		{"a zero below, which it leaves out", "line-record: {last-run: {tester: {state: tests, idle: false}}}", "`last-run: "},
		{"fields that are no map", "line-record: ready", "line-record"},
		{"a body that is no text", "{body: [a], line-record: {state: ready}}", "body: [a], want a text"},
		{"the record's key misspelt", "line_record: {state: ready}", `"line_record"`},
		{"a key the forge does not read", "{body: a text, writer: true}", `"writer"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := statedCase(t, "          - "+tc.comment+"\n")
			_, err := readCase(file)
			if err == nil {
				t.Fatalf("read, want an error saying %s", tc.says)
			}
			for _, says := range []string{file, "given.forge: issues: 3: comment 1", tc.says} {
				if !strings.Contains(err.Error(), says) {
					t.Errorf("the error does not say %q: %v", says, err)
				}
			}
		})
	}
}
