package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each file no role reads: Given a reviewer and an auditor whose prompts
// are under prompts/, and override files in and out of the folders they
// read, the project's and the person's, some through a symlinked folder,
// When a person runs `workline doctor`, Then each file outside them is
// named, at its path under the folder as given, and none inside nor any
// dot-file.
func TestDoctorNamesEachOverrideNoRoleReads(t *testing.T) {
	isolate(t)
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string, text ...string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(append(text, "text")[0]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	roles := t.TempDir()
	for _, name := range []string{"reviewer", "auditor", "developer", "committer"} {
		write(filepath.Join(roles, name, "role.yaml"), "contract: 1\nname: "+name+"\n")
		write(filepath.Join(roles, name, "prompts", "instruction.md"))
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	write(filepath.Join(repo, ".workline", "config.yaml"), "forge: local\nrouting:\n  events:\n    issue: [reviewer]\n")
	project := filepath.Join(repo, ".workline", "roles")
	person := filepath.Join(cfgDir, "workline", "roles")
	unread := []string{
		filepath.Join(project, "reviewer", "policy.md"),
		filepath.Join(project, "reviewer", "knowledge", "go.md"),
		filepath.Join(project, "auditor", "kinds", "ready.md"),
		filepath.Join(person, "reviewer", "instruction.md"),
		filepath.Join(person, "auditor", "criteria", "product-owner", "ready.md"),
	}
	dot := []string{
		filepath.Join(person, "reviewer", ".DS_Store"),
		filepath.Join(project, "reviewer", ".gitkeep"),
		filepath.Join(project, "auditor", ".cache", "policy.md"),
	}
	read := []string{
		filepath.Join(project, "reviewer", "prompts", "policy.md"),
		filepath.Join(project, "auditor", "criteria", "product-owner", "ready.md"),
		filepath.Join(person, "reviewer", "prompts", "lenses", "tests.md"),
	}
	for _, p := range append(append(append([]string{}, unread...), read...), dot...) {
		write(p)
	}
	// The developer's prompts/ and the committer's whole folder are
	// symlinks, as a dotfile manager makes them: the engine reads through.
	shared := t.TempDir()
	write(filepath.Join(shared, "prompts", "policy.md"))
	write(filepath.Join(shared, "policy.md"))
	if err := os.MkdirAll(filepath.Join(project, "developer"), 0o755); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		filepath.Join(project, "developer", "prompts"): filepath.Join(shared, "prompts"),
		filepath.Join(project, "committer"):            shared,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	unread = append(unread, filepath.Join(project, "committer", "policy.md"))
	read = append(read, filepath.Join(project, "developer", "prompts"), filepath.Join(project, "committer", "prompts", "policy.md"))
	named := map[string]bool{}
	fixes := map[string]string{}
	for _, c := range Run(Options{Repo: repo, RolesDir: roles}).Checks {
		if c.Rule == "override-unread" {
			named[c.Where] = true
			fixes[c.Where] = c.Fix
		}
	}
	// An auditor file, as an old kinds/ copy or a criterion in the
	// person's folder, is told where the project's criteria go.
	criteria := filepath.Join(project, "auditor", "criteria", "<role>") + "/"
	for _, p := range []string{filepath.Join(project, "auditor", "kinds", "ready.md"), filepath.Join(person, "auditor", "criteria", "product-owner", "ready.md")} {
		if !strings.Contains(fixes[p], criteria) {
			t.Errorf("fix for %s = %q, want it to name %s", p, fixes[p], criteria)
		}
	}
	for _, p := range unread {
		if !named[p] {
			t.Errorf("doctor does not name %s, which no role reads", p)
		}
	}
	for _, p := range read {
		if named[p] {
			t.Errorf("doctor names %s, which a role reads", p)
		}
	}
	for _, p := range dot {
		if named[p] {
			t.Errorf("doctor names %s, a dot-file", p)
		}
	}
	if len(named) != len(unread) {
		t.Errorf("doctor names %d files, want %d: %v", len(named), len(unread), named)
	}
}
