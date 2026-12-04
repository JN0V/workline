package reviewer

import "testing"

// The lines a change removes are not the file's: a file is measured
// against code-lines-max by its lines once changed (#2491).
func TestFileLinesCountsTheFileOnceChanged(t *testing.T) {
	for body, want := range map[string]int{
		"":                                       0,
		" a\n b\n":                               2,
		" a\n-old\n+new\n b\n":                   3,
		"-x\n-y\n+z\n":                           1,
		" a\n+b\n\\ No newline at end of file\n": 2,
	} {
		if got := fileLines(body); got != want {
			t.Errorf("fileLines(%q) = %d, want %d", body, got, want)
		}
	}
}
