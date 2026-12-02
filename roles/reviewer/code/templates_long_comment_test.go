package reviewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/commitmsg"
)

// Shipped templates
// Given the files in defaults/ci/github/,
// When the reviewer runs on a pull request that adds them as they are,
// Then it posts no long-comment warning.
func TestShippedGithubTemplatesRaiseNoLongComment(t *testing.T) {
	root := filepath.Join("..", "..", "..", "defaults", "ci", "github")
	files, err := filepath.Glob(filepath.Join(root, "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no template read under " + root)
	}
	c := Change{Added: map[string][]Line{}}
	for _, p := range files {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		rel := "github/" + filepath.Base(p)
		for i, text := range strings.Split(string(data), "\n") {
			c.Added[rel] = append(c.Added[rel], Line{rel, i + 1, text})
		}
	}
	// 8 is the reviewer's comment-block-max, its default in roles/reviewer/role.yaml.
	found, err := mechanical(c, Settings{CommentBlockMax: 8}, commitmsg.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		if f.Rule == "long-comment" {
			t.Errorf("defaults/ci/%s: %s", f.Where, f.Message)
		}
	}
}
