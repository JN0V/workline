package productowner

import (
	"strconv"
	"testing"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/forge"
)

// A role's finding opened today waits behind a person's new issue, as
// before (#2632): only past backlog.FindingWait is it read first.
func TestFreshFindingAfterAPersonsNewIssue(t *testing.T) {
	_, path, edit, reads := findingsForge(t)
	o, err := backlog.NewOpenings(&forge.Fake{Path: path}, 3)
	if err != nil {
		t.Fatal(err)
	}
	got, id, err := o.Open(backlog.Opening{Role: "reviewer", Key: backlog.CodeKey("a.go", "x := 1"), Title: "Found",
		Body: "Rows go missing.", Commit: "0000000", Triage: true})
	if err != nil || got != backlog.Opened {
		t.Fatalf("the role's finding: %s, %v", got, err)
	}
	addPerson(edit)
	read := reads(1)
	if len(read) != 1 || read[0] == strconv.Itoa(id) {
		t.Errorf("read %v with room for one: want the person's new issue, not the role's finding #%d opened today", read, id)
	}
}
