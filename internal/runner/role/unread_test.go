package role

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// workline's own config names no setting its roles do not read: each
// role's run says none.
func TestUnreadNoneOnWorklinesOwnConfig(t *testing.T) {
	rolesDir, repo := filepath.Join("..", "..", "..", "roles"), filepath.Join("..", "..", "..")
	cfg, err := LoadProjectConfig(repo)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(rolesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		r, err := Load(rolesDir, e.Name())
		if err != nil {
			continue
		}
		if said := r.Unread(rolesDir, cfg); len(said) > 0 {
			t.Errorf("%s: %v", r.Name, said)
		}
	}
}

// A setting the role does not declare is said by its path, at every
// depth where the role's own value names its keys; one a level declares
// is read, and one the engine reads for any role (issues-max); a role
// that does not exist is said with those that do.
func TestUnread(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"po":    "contract: 1\nname: po\nsettings:\n  issues: 8\n  acts: {ask: {mode: act}}\n  derive: {}\nlevels:\n  autonomy:\n    cautious: {acts: {ask: {drafts: propose}}}\n",
		"other": "contract: 1\nname: other\n",
	} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "role.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Load(dir, "po")
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "roles:\n  po:\n    settings:\n      issues: 3\n      issues-max: 2\n      parts-max: 4\n      acts: {ask: {mode: off, drafts: act, max: 3}, open: {mode: act}}\n      derive: {any: x}\n  gone: {settings: {flow: direct}}\n"
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadProjectConfig(repo)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, said := range r.Unread(dir, cfg) {
		path, _, _ := strings.Cut(said, ":")
		paths = append(paths, path)
	}
	want := []string{"roles.gone", "roles.po.settings.acts.ask.max", "roles.po.settings.acts.open", "roles.po.settings.parts-max"}
	if !slices.Equal(paths, want) {
		t.Errorf("said %v, want %v", paths, want)
	}
	if said := r.Unread(dir, cfg)[0]; !strings.Contains(said, "no role gone exists; the roles are other, po") {
		t.Errorf("the role that does not exist said %q", said)
	}
}

// The settings the roles read though their example is commented out,
// that only a measure sets, or that the engine reads for any role
// (issues-max, its caps), are read: set in a project's config, none is
// said unread.
func TestUnreadNoneOnSettingsTheRolesRead(t *testing.T) {
	rolesDir, repo := filepath.Join("..", "..", "..", "roles"), t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `roles:
  product-owner:
    settings: {priority: auto, effort: {in: labels, prefix: E}, kinds: {bug: [defect]}, untestable-label: needs-hardware, issues-max: 2}
  documentalist:
    settings: {parts-always: true, part-chars: 4000, issues-max: 5}
  reviewer:
    settings: {issues-max: 1, ai-max-tokens: 400000, ai-max-seconds: 600, ai-max-turns: 40}
`
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadProjectConfig(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"product-owner", "documentalist", "reviewer"} {
		r, err := Load(rolesDir, name)
		if err != nil {
			t.Fatal(err)
		}
		if said := r.Unread(rolesDir, cfg); len(said) > 0 {
			t.Errorf("%s: %v", name, said)
		}
	}
}
