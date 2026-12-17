package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Each file no role reads: Given a reviewer and an auditor whose prompts
// are under prompts/, and override files in and out of the folders they
// read, the project's and the person's, When a person runs `workline
// doctor`, Then each file outside them is named, and none inside.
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
	for _, name := range []string{"reviewer", "auditor"} {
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
	read := []string{
		filepath.Join(project, "reviewer", "prompts", "policy.md"),
		filepath.Join(project, "auditor", "criteria", "product-owner", "ready.md"),
		filepath.Join(person, "reviewer", "prompts", "lenses", "tests.md"),
	}
	for _, p := range append(append([]string{}, unread...), read...) {
		write(p)
	}
	named := map[string]bool{}
	for _, c := range Run(Options{Repo: repo, RolesDir: roles}).Checks {
		if c.Rule == "override-unread" {
			named[c.Where] = true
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
	if len(named) != len(unread) {
		t.Errorf("doctor names %d files, want %d: %v", len(named), len(unread), named)
	}
}
