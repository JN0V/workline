package doctor

import (
	"io/fs"
	"os"
	"path/filepath"
)

// unreadOverrides names each file no role reads in a role's override
// folder, the project's or the person's: a role whose prompts are under
// prompts/ reads its overrides there only, and the auditor the project's
// criteria/ besides. A role with no prompts/ folder is read at its top
// level and left alone.
func unreadOverrides(r *Report, o Options) {
	entries, err := os.ReadDir(o.RolesDir)
	if err != nil {
		return
	}
	folders := []string{filepath.Join(o.Repo, ".workline", "roles")}
	if cfg, err := os.UserConfigDir(); err == nil {
		folders = append(folders, filepath.Join(cfg, "workline", "roles"))
	}
	for _, e := range entries {
		if st, err := os.Stat(filepath.Join(o.RolesDir, e.Name(), "prompts")); err != nil || !st.IsDir() {
			continue
		}
		for i, base := range folders {
			dir := filepath.Join(base, e.Name())
			read := map[string]bool{"prompts": true, "criteria": i == 0 && e.Name() == "auditor"}
			_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
				rel, _ := filepath.Rel(dir, p)
				switch {
				case err != nil || rel == ".":
					return nil
				case d.IsDir() && read[rel]:
					return fs.SkipDir
				case d.IsDir():
					return nil
				}
				r.add(Check{Area: "repository", Rule: "override-unread", Where: p, Level: Warn,
					Message: p + ": no role reads this file: the " + e.Name() + " reads its overrides under prompts/, and its shipped prompts run",
					Fix:     "move it under " + filepath.Join(dir, "prompts") + "/, or remove it"})
				return nil
			})
		}
	}
}
