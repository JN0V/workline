package runner

import (
	"errors"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// mergeRequestFile is out/merge-request.yaml as a role writes it
// (docs/spec/role-outcome.md), read once for every reader: each reads
// its own keys, and is held by them only. A key whose value is not of
// its type leaves that key unread, the others read.
type mergeRequestFile struct {
	// The merge request to open: its task's key, title, description, and
	// whether it is a draft; how its branch is built.
	Key      string `yaml:"key"`
	Title    string `yaml:"title"`
	Body     string `yaml:"body"`
	Draft    bool   `yaml:"draft"`
	Proposal `yaml:",inline"`
	// Record is the role's record kept on it once opened.
	Record struct {
		Sticky string `yaml:"sticky"`
		Body   string `yaml:"body"`
	} `yaml:"record"`
	// Unopened are the labels and comments applied when it does not open.
	Unopened []map[string]any `yaml:"unopened"`
	// On the role's own merge request, the run's target: the message its
	// patches are pushed with, its description rewritten (Describe, Body),
	// the base merged in (Merge, Tree), marked ready for review.
	Push     string `yaml:"push"`
	Describe bool   `yaml:"describe"`
	Merge    string `yaml:"merge"`
	Tree     string `yaml:"tree"`
	Ready    bool   `yaml:"ready"`

	err error            // the file's own: not YAML, or no mapping
	bad map[string]error // each key whose value is not of its type
}

// proposalKeys are the keys a Proposal reads.
var proposalKeys = []string{"from", "merged", "commits", "message"}

// readMergeRequest reads the run's out/merge-request.yaml; found is false
// when there is none to read.
func readMergeRequest(runDir string) (mr mergeRequestFile, found bool) {
	data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml"))
	if err != nil {
		return mr, false
	}
	var typeErr *yaml.TypeError
	switch err := yaml.Unmarshal(data, &mr); {
	case errors.As(err, &typeErr): // the other keys read, as each reader read its own before
		mr.bad, mr.err = badKeys(data, err)
	case err != nil:
		mr.err = err
	}
	return mr, true
}

// badKeys are the keys of a mapping whose value is not of its type in a
// mergeRequestFile, each with its error; the file's own error, the one
// Unmarshal gave, when it is no mapping or gives a key twice.
func badKeys(data []byte, unmarshal error) (map[string]error, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, unmarshal
	}
	m, bad, seen := doc.Content[0], map[string]error{}, map[string]bool{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i].Value
		pair := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: m.Content[i : i+2]}
		if seen[k] { // a key given twice: no key is read
			return nil, unmarshal
		}
		seen[k] = true
		var one mergeRequestFile
		if err := pair.Decode(&one); err != nil {
			bad[k] = err
		}
	}
	return bad, nil
}

// unread is why keys of the file did not read: the file's own error, or
// the first of theirs; nil when each read.
func (mr mergeRequestFile) unread(keys ...string) error {
	if mr.err != nil {
		return mr.err
	}
	for _, k := range keys {
		if err := mr.bad[k]; err != nil {
			return err
		}
	}
	return nil
}
