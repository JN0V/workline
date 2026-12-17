package doctor

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// unreadOverrides names each file no role reads in a role's override
// folder, the project's or the person's: a role whose prompts are under
// prompts/ reads its overrides there only, and the auditor the project's
// criteria/ besides. A role with no prompts/ folder is read at its top
// level and left alone. A dot-file, an OS's or a tool's, is no override.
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
			// WalkDir does not follow a symlink given as its root, as a
			// folder a dotfile manager links: resolve it, and name paths
			// under the folder as given.
			root := dir
			if r, err := filepath.EvalSymlinks(dir); err == nil {
				root = r
			}
			_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				rel, _ := filepath.Rel(root, p)
				switch {
				case err != nil || rel == ".":
					return nil
				case strings.HasPrefix(d.Name(), ".") && d.IsDir():
					// An OS's or a tool's own, as .DS_Store or .git: no override.
					return fs.SkipDir
				case strings.HasPrefix(d.Name(), "."):
					return nil
				case read[rel] && d.IsDir():
					return fs.SkipDir
				case read[rel], d.IsDir():
					// A folder read, or a symlink to one the engine reads through.
					return nil
				}
				p = filepath.Join(dir, rel)
				reads, fix := "its overrides under prompts/", "move it under "+filepath.Join(dir, "prompts")+"/, or remove it"
				if e.Name() == "auditor" {
					// A criterion, as an old kinds/ copy, goes to the project's criteria/.
					criteria := filepath.Join(folders[0], "auditor", "criteria", "<role>")
					reads = "its overrides under prompts/ and the project's criteria under criteria/<role>/"
					fix = "move a prompt under " + filepath.Join(dir, "prompts") + "/, a criterion under " + criteria + "/, or remove it"
				}
				r.add(Check{Area: "repository", Rule: "override-unread", Where: p, Level: Warn,
					Message: p + ": no role reads this file: the " + e.Name() + " reads " + reads + ", and its shipped prompts run",
					Fix:     fix})
				return nil
			})
		}
	}
}
