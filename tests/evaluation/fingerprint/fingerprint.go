// Package fingerprint names what a held-out case's score depends on, in
// five parts: the role's files in the binary, the engine's, the harness,
// the case with its points, the measure's settings. A measure recorded
// with the same fingerprint is reused (docs/spec/conformance/heldout.md,
// "A measure reused", says what each part holds and leaves out).
package fingerprint

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

// Parts is a case's fingerprint, part by part.
type Parts struct{ Role, Engine, Harness, Case, Settings string }

var names = []string{"role", "engine", "harness", "case", "settings"}

// roundTooling is the round tooling's scorer: it reads the rounds' copies,
// never a held-out case, so a change to it reuses every measure. Its tool,
// tests/evaluation/round/, sits below the harness's glob.
var roundTooling = map[string]bool{"tests/evaluation/round_test.go": true}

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
	mu                sync.Mutex           // Case is called from parallel subtests
	roles             map[string][2]string // role → its role and engine parts
}

type scored struct {
	Verdict string `yaml:"verdict"`
	Grade   any    `yaml:"grade"`
}

// New reads the checkout at root: the binary's files by `go list`, the
// harness, the references; env is the measure's environment, cli the
// version of the agent's CLI that plays it ("" when none is known).
func New(root string, env []string, cli string) (*Set, error) {
	s := &Set{root: root, roles: map[string][2]string{}}
	cmd := exec.Command("go", "list", "-deps", "-f",
		`{{if and .Module .Module.Main}}{{.Dir}}{{range .GoFiles}}|{{.}}{{end}}{{range .CgoFiles}}|{{.}}{{end}}{{range .EmbedFiles}}|{{.}}{{end}}{{end}}`, "./cmd/workline")
	cmd.Dir = root
	// The files of the platform the measure runs on, eval-replay.yml's
	// runner, wherever this runs: go list keeps only the local GOOS's.
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1", "GOFLAGS=")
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
	kept := harness[:0]
	for _, f := range harness {
		rel, _ := filepath.Rel(root, f)
		if !roundTooling[filepath.ToSlash(rel)] {
			kept = append(kept, rel)
		}
	}
	if s.harness, err = s.files(kept); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, "tests", "evaluation", "heldout", "reference.yaml"))
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &s.refs); err != nil {
		return nil, fmt.Errorf("heldout/reference.yaml: %v", err)
	}
	s.settings = settings(env, cli)
	return s, nil
}

// Setting says whether a variable can change a measure: every WORKLINE_*
// the harness reads or passes to the engine, but where rows and kept
// files go and the run's name.
func Setting(name string) bool {
	switch name {
	case "WORKLINE_EVAL_RUN", "WORKLINE_EVAL_RESULTS", "WORKLINE_EVAL_KEEP", "WORKLINE_EVAL_FINDINGS", "WORKLINE_EVAL_ARM", "WORKLINE_FREE_TRANSCRIPTS":
		return false
	}
	return strings.HasPrefix(name, "WORKLINE_")
}

// settings is the hash of the measure's settings and its agent's CLI,
// sorted; an empty setting counts as unset, as a workflow's empty input
// does.
func settings(env []string, cli string) string {
	var kept []string
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if v != "" && Setting(k) {
			kept = append(kept, kv)
		}
	}
	sort.Strings(kept)
	if cli != "" {
		kept = append(kept, "claude-code "+cli)
	}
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
	s.mu.Lock()
	re, ok := s.roles[role]
	if !ok {
		if re, err = s.role(role); err != nil {
			s.mu.Unlock()
			return Parts{}, err
		}
		s.roles[role] = re
	}
	s.mu.Unlock()
	return Parts{Role: re[0], Engine: re[1], Harness: s.harness, Case: short(append(append(data, 0), refData...)), Settings: s.settings}, nil
}

// runsCode names, for a measured role, the folder of another measured
// role's code its run executes: kept in its engine part. The tester's
// `verification` is applied by the product owner's acts, which the
// runner reaches through contract.Acts, not by an import.
var runsCode = map[string]string{"tester": "roles/product-owner/code/"}

// split sorts the binary's files into the role's and the engine's.
func (s *Set) split(role string) (own, engine []string) {
	for _, f := range s.binary {
		owner := ""
		if rest, ok := strings.CutPrefix(f, "roles/"); ok {
			owner, _, _ = strings.Cut(rest, "/")
		}
		runs, ok := runsCode[role]
		switch {
		case owner == role:
			own = append(own, f)
		case owner != "" && slices.Contains(s.measured, owner) && f != "roles/"+owner+"/role.yaml" && (!ok || !strings.HasPrefix(f, runs)):
		default:
			engine = append(engine, f)
		}
	}
	return own, engine
}

// role hashes the role's files and the engine's.
func (s *Set) role(role string) ([2]string, error) {
	own, engine := s.split(role)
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

// Scored are the role's cases a held-out measure scores, named
// role/file and sorted: each case whose reference is send-back or
// accept. TestHeldOut plays a split or pending case too, but writes it
// no row; a case out is not played.
func (s *Set) Scored(role string) ([]string, error) {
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
		if v := s.refs[kase].Verdict; v == "send-back" || v == "accept" {
			cases = append(cases, kase)
		}
	}
	return cases, nil
}

// CLIVersion reads `claude --version`'s output: "2.1.341 (Claude Code)".
func CLIVersion(out []byte) (string, error) {
	f := strings.Fields(string(out))
	if len(f) == 0 || !cliVersion.MatchString(f[0]) {
		return "", fmt.Errorf("claude --version said %q, not a version", strings.TrimSpace(string(out)))
	}
	return f[0], nil
}

var (
	cliVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	cliPin     = regexp.MustCompile(`@anthropic-ai/claude-code(@[^\s"']*)?`)
)

// PinnedCLI is the CLI version eval-replay.yml installs in the checkout
// at root: the one a measure dispatched from it plays with.
func PinnedCLI(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "eval-replay.yml"))
	if err != nil {
		return "", err
	}
	m := cliPin.FindSubmatch(data)
	if m == nil || !cliVersion.Match(bytes.TrimPrefix(m[1], []byte("@"))) {
		return "", fmt.Errorf("eval-replay.yml installs no pinned @anthropic-ai/claude-code@<version>")
	}
	return string(bytes.TrimPrefix(m[1], []byte("@"))), nil
}
