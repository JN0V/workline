package auditor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A reply naming rows and no week answers the week it follows only, never
// an earlier one; one naming a week answers that week, wherever it stands.
func TestWeeksReplies(t *testing.T) {
	file := filepath.Join(t.TempDir(), "forge.json")
	state := `{"issues": [{"id": 1, "title": "t", "labels": [], "comments": [
		"rows <!-- workline:rows [{\"n\":1},{\"n\":2}] -->\n\n<!-- workline:sample:2026-W40 -->",
		"rows <!-- workline:rows [{\"n\":1},{\"n\":2}] -->\n\n<!-- workline:sample:2026-W41 -->",
		{"body": "not 2", "author": "lead"},
		{"body": "2026-W40: not 1", "author": "lead"}],
		"reactions-by": {"1": [{"emoji": "-1", "author": "lead", "writer": true}], "2": [{"emoji": "-1", "author": "lead", "writer": true}]}}],
		"merge-requests": []}`
	if err := os.WriteFile(file, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := weeks(&forge.Fake{Path: file, Repo: t.TempDir()}, 1)
	if err != nil || len(ws) != 2 {
		t.Fatalf("weeks: %+v %v", ws, err)
	}
	if fmt.Sprint(ws[0].Contested) != "map[1:true]" || fmt.Sprint(ws[1].Contested) != "map[2:true]" {
		t.Errorf("W40 contested %v (want 1), W41 %v (want 2)", ws[0].Contested, ws[1].Contested)
	}
}

// A comment holding no rows line is not a week the count reads; one whose
// rows line does not read (edited, cut) is said, never dropped in silence.
func TestWeeksUnreadRows(t *testing.T) {
	file := filepath.Join(t.TempDir(), "forge.json")
	state := `{"issues": [{"id": 1, "title": "t", "labels": [], "comments": [
		"no rows\n\n<!-- workline:sample:2026-W39 -->",
		"cut <!-- workline:rows [{\"n\":1, -->\n\n<!-- workline:sample:2026-W40 -->",
		"rows <!-- workline:rows [{\"n\":1,\"verdict\":\"true\"}] -->\n\n<!-- workline:sample:2026-W41 -->"]}],
		"merge-requests": []}`
	if err := os.WriteFile(file, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := weeks(&forge.Fake{Path: file, Repo: t.TempDir()}, 1)
	if err != nil || len(ws) != 2 || ws[0].Name != "2026-W40" || !ws[0].Unread || ws[1].Unread {
		t.Fatalf("weeks: %+v %v", ws, err)
	}
	c := countComment(ws)
	if !strings.Contains(c, "Weeks whose rows do not read, not counted: 2026-W40.") || strings.Contains(c, "2026-W39") {
		t.Errorf("count:\n%s", c)
	}
}

// A week written twice keeps the last copy that reads: a later copy whose
// rows do not read never hides one that does.
func TestWeeksUnreadCopyKeepsTheRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "forge.json")
	state := `{"issues": [{"id": 1, "title": "t", "labels": [], "comments": [
		"rows <!-- workline:rows [{\"n\":1,\"verdict\":\"true\"}] -->\n\n<!-- workline:sample:2026-W41 -->",
		"cut <!-- workline:rows [{\"n\":1, -->\n\n<!-- workline:sample:2026-W41 -->",
		"cut <!-- workline:rows [{\"n\":1, -->\n\n<!-- workline:sample:2026-W42 -->",
		"cut again <!-- workline:rows [{\"n\":2, -->\n\n<!-- workline:sample:2026-W42 -->"]}],
		"merge-requests": []}`
	if err := os.WriteFile(file, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := weeks(&forge.Fake{Path: file, Repo: t.TempDir()}, 1)
	if err != nil || len(ws) != 2 || ws[0].Name != "2026-W41" || ws[0].Unread || len(ws[0].Rows) != 1 || ws[1].Name != "2026-W42" || !ws[1].Unread {
		t.Fatalf("weeks: %+v %v", ws, err)
	}
}

// When no week's rows read, the count says none was counted, not that
// none was kept: the rows are there, they do not read.
func TestCountEveryWeekUnread(t *testing.T) {
	c := countComment([]week{{Name: "2026-W01", Unread: true}})
	if !strings.Contains(c, "No week's rows counted yet.") || !strings.Contains(c, "Weeks whose rows do not read, not counted: 2026-W01.") {
		t.Errorf("count:\n%s", c)
	}
}
