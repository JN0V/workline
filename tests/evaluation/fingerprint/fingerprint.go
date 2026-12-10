// Package fingerprint names what a held-out case's score depends on, so
// a measure recorded in results.tsv is reused while none of it changed
// (docs/spec/conformance/heldout.md, "A measure reused"). Five parts,
// each the first 8 hex of a SHA-256 over file contents or settings:
//
//   - role: the measured role's files the workline binary is built from:
//     its non-test Go and the files it embeds (role.yaml, prompts,
//     criteria). Not its README, docs nor tests: no run reads them.
//   - engine: every other file the binary is built from, as `go list`
//     names them, and go.mod, go.sum; another measured role's files
//     left out but its role.yaml, which the developer's proof reads
//     (the tester's test-command).
//   - harness: tests/evaluation/*.go, the code that builds the case,
//     plays it and asks the judge its prompt.
//   - case: the case's file and its reference's verdict and grade; not
//     `by`, `said` nor `act-not-fault`, which no scorer reads.
//   - settings: the measure's WORKLINE_EVAL* and WORKLINE_JUDGE*, the
//     agent and judge asked, an arm's settings; not where its rows and
//     kept files go nor its run's name.
//
// A model that answers under the same name (`claude:opus` after a
// release) is no part: the rows' models and judge columns say it.
package fingerprint

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Parts is a case's fingerprint, part by part.
type Parts struct{ Role, Engine, Harness, Case, Settings string }

var names = []string{"role", "engine", "harness", "case", "settings"}

func (p Parts) String() string {
	return fmt.Sprintf("role=%s engine=%s harness=%s case=%s settings=%s", p.Role, p.Engine, p.Harness, p.Case, p.Settings)
}

func (p Parts) get(name string) string {
	return map[string]string{"role": p.Role, "engine": p.Engine, "harness": p.Harness, "case": p.Case, "settings": p.Settings}[name]
}

// Differ names the parts where p and q differ.
func (p Parts) Differ(q Parts) []string {
	var d []string
	for _, n := range names {
		if p.get(n) != q.get(n) {
			d = append(d, n)
		}
	}
	return d
}

// Parse reads String's form; false for any other.
func Parse(s string) (Parts, bool) {
	f := strings.Fields(s)
	if len(f) != len(names) {
		return Parts{}, false
	}
	v := make([]string, len(names))
	for i, n := range names {
		val, ok := strings.CutPrefix(f[i], n+"=")
		if !ok || val == "" {
			return Parts{}, false
		}
		v[i] = val
	}
	return Parts{v[0], v[1], v[2], v[3], v[4]}, true
}

// Set computes the fingerprints of a checkout's held-out cases.
type Set struct {
	root              string
	binary            []string // the files the binary is built from, relative, sorted
	measured          []string // the roles with held-out cases
	harness, settings string
	refs              map[string]scored
	roles             map[string][2]string // role → its role and engine parts
}

type scored struct {
	Verdict string `yaml:"verdict"`
	Grade   any    `yaml:"grade"`
}

// New reads the checkout at root: the binary's files by `go list`, the
// harness, the references; env is the measure's environment.
func New(root string, env []string) (*Set, error) {
	s := &Set{root: root, roles: map[string][2]string{}}
	cmd := exec.Command("go", "list", "-deps", "-f",
		`{{if and .Module .Module.Main}}{{.Dir}}{{range .GoFiles}}|{{.}}{{end}}{{range .CgoFiles}}|{{.}}{{end}}{{range .EmbedFiles}}|{{.}}{{end}}{{end}}`, "./cmd/workline")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("the engine's files, by go list in %s: %v: %s", root, err, strings.TrimSpace(stderr.String()))
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, "|")
		for _, name := range f[1:] {
			rel, err := filepath.Rel(abs, filepath.Join(f[0], name))
			if err != nil {
				return nil, err
			}
			s.binary = append(s.binary, filepath.ToSlash(rel))
		}
	}
	s.binary = append(s.binary, "go.mod")
	if _, err := os.Stat(filepath.Join(root, "go.sum")); err == nil {
		s.binary = append(s.binary, "go.sum")
	}
	sort.Strings(s.binary)
	held, err := os.ReadDir(filepath.Join(root, "tests", "evaluation", "heldout"))
	if err != nil {
		return nil, err
	}
	for _, d := range held {
		if d.IsDir() {
			s.measured = append(s.measured, d.Name())
		}
	}
	harness, err := filepath.Glob(filepath.Join(root, "tests", "evaluation", "*.go"))
	if err != nil {
		return nil, err
	}
	for i := range harness {
		harness[i], _ = filepath.Rel(root, harness[i])
	}
	if s.harness, err = s.files(harness); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, "tests", "evaluation", "heldout", "reference.yaml"))
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &s.refs); err != nil {
		return nil, fmt.Errorf("heldout/reference.yaml: %v", err)
	}
	s.settings = settings(env)
	return s, nil
}

// Setting says whether a variable is the measure's: WORKLINE_EVAL* or
// WORKLINE_JUDGE*.
func Setting(name string) bool {
	return strings.HasPrefix(name, "WORKLINE_EVAL") || strings.HasPrefix(name, "WORKLINE_JUDGE")
}

// settings is the hash of the measure's own settings, sorted; an empty
// one counts as unset, as a workflow's empty input does.
func settings(env []string) string {
	var kept []string
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if v == "" || !Setting(k) {
			continue
		}
		switch k {
		case "WORKLINE_EVAL_RUN", "WORKLINE_EVAL_RESULTS", "WORKLINE_EVAL_KEEP", "WORKLINE_EVAL_FINDINGS", "WORKLINE_EVAL_ARM":
			continue
		}
		kept = append(kept, kv)
	}
	sort.Strings(kept)
	return short([]byte(strings.Join(kept, "\n")))
}

// Case is the fingerprint of a held-out case, named role/file as its
// rows name it.
func (s *Set) Case(kase string) (Parts, error) {
	role, _, ok := strings.Cut(kase, "/")
	if !ok {
		return Parts{}, fmt.Errorf("%s: not role/case", kase)
	}
	data, err := os.ReadFile(filepath.Join(s.root, "tests", "evaluation", "heldout", kase+".yaml"))
	if err != nil {
		return Parts{}, err
	}
	ref, ok := s.refs[kase]
	if !ok {
		return Parts{}, fmt.Errorf("%s: no reference in heldout/reference.yaml", kase)
	}
	refData, err := yaml.Marshal(ref)
	if err != nil {
		return Parts{}, err
	}
	re, ok := s.roles[role]
	if !ok {
		if re, err = s.role(role); err != nil {
			return Parts{}, err
		}
		s.roles[role] = re
	}
	return Parts{Role: re[0], Engine: re[1], Harness: s.harness, Case: short(append(append(data, 0), refData...)), Settings: s.settings}, nil
}

// role splits the binary's files into the role's and the engine's.
func (s *Set) role(role string) ([2]string, error) {
	var own, engine []string
	for _, f := range s.binary {
		owner := ""
		if rest, ok := strings.CutPrefix(f, "roles/"); ok {
			owner, _, _ = strings.Cut(rest, "/")
		}
		switch {
		case owner == role:
			own = append(own, f)
		case owner != "" && contains(s.measured, owner) && f != "roles/"+owner+"/role.yaml":
		default:
			engine = append(engine, f)
		}
	}
	if len(own) == 0 {
		return [2]string{}, fmt.Errorf("role %s: the binary holds none of its files", role)
	}
	r, err := s.files(own)
	if err != nil {
		return [2]string{}, err
	}
	e, err := s.files(engine)
	return [2]string{r, e}, err
}

// files hashes files by path and content.
func (s *Set) files(rel []string) (string, error) {
	var b strings.Builder
	for _, f := range rel {
		data, err := os.ReadFile(filepath.Join(s.root, f))
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&b, "%s\x00%x\n", filepath.ToSlash(f), sum)
	}
	return short([]byte(b.String())), nil
}

func short(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:4])
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Played are the role's cases TestHeldOut plays, named role/file and
// sorted: each case file but those the owner took out of its score.
func (s *Set) Played(role string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(s.root, "tests", "evaluation", "heldout", role, "*.yaml"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("role %s: no held-out case", role)
	}
	var cases []string
	for _, f := range files {
		kase := role + "/" + strings.TrimSuffix(filepath.Base(f), ".yaml")
		if s.refs[kase].Verdict != "out" {
			cases = append(cases, kase)
		}
	}
	return cases, nil
}
