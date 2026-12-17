package role

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/JN0V/workline"
	"go.yaml.in/yaml/v3"
)

// ConfigError is a .workline/config.yaml the engine cannot trust: unreadable,
// or holding a key it does not know. A key that is ignored is a setting
// someone believes in and nothing applies, so it blocks (principle 12).
type ConfigError struct{ msg string }

func (e *ConfigError) Error() string { return ".workline/config.yaml: " + e.msg }

// ConfigErrorf is a ConfigError another package finds: a value it reads
// that it cannot trust (routing's budgets).
func ConfigErrorf(format string, a ...any) error { return &ConfigError{fmt.Sprintf(format, a...)} }

// IsConfigError reports whether err, or an error it wraps, is a ConfigError.
func IsConfigError(err error) bool {
	var c *ConfigError
	return errors.As(err, &c)
}

// shape is what a part of the config may hold: named keys, keys of any name
// (roles, gates, repositories), or anything (a role's settings, the steps of an
// event: they belong to the role or the routing, which check them).
type shape struct {
	keys map[string]*shape
	any  *shape
	free bool
}

var (
	free   = &shape{free: true}
	config = &shape{keys: map[string]*shape{
		"ai":       free,
		"forge":    free,
		"autonomy": free, // the project's default level (ADR-0060), checked by LoadProjectConfig
		"roles":    {any: &shape{keys: map[string]*shape{"settings": free, "enforce": free}}},
		"routing": {keys: map[string]*shape{
			"events":        free,
			"handoffs":      {keys: map[string]*shape{"from": free, "to": free}}, // a list: each item
			"max-handoffs":  free,
			"fail-fast":     free,
			"states":        {keys: map[string]*shape{"name": free, "label": free, "role": free, "next": free, "needs": free}}, // a list: each item
			"max-hops":      free,
			"reconcile-max": free,
			"wip":           free, // a state's name: its limit (ADR-0059, decision 9), checked by the routing
			"stale":         free, // a state's name: its age limit in days (ADR-0059, decision 7), checked by the routing
			"stalled-hours": free, // the hours a pull request keeps its head before it is said stalled (ADR-0068, section 8)
			"revisit":       free, // the days a blocked issue waits before the product owner reads it again (ADR-0059, amended)
			"timed":         free, // a job's time, read by workline tick (ADR-0069 §4), checked by the routing
			// Each moment's wait budget (ADR-0050): its moments only.
			"budgets": {keys: map[string]*shape{"commit": free, "commit-rewrite": free, "push": free,
				"first-result": free, "verdict": free, "ready-review": free, "queue": free}},
		}},
		"gates": {any: &shape{keys: map[string]*shape{
			"criteria": free,
			"checks": {keys: map[string]*shape{"id": free, "run": free, "output": free, "max": free, "optional": free, "timeout": free,
				"new": free, "base-timeout": free, "config": free, "fix": free}},
			"enforce": free,
		}}},
		"repos":   {any: &shape{keys: map[string]*shape{"url": free, "branch": free}}},
		"release": {keys: map[string]*shape{"branches": free, "tags": free}},
		"merge":   {keys: map[string]*shape{"autonomy": free, "alone": free}},
		"gitlab":  {keys: map[string]*shape{"bots": free}},
		"packs":   free, // the language packs listed (ADR-0065), checked by LoadProjectConfig
	}}
)

// hints say what to do instead, for keys the specs describe and the engine
// does not read yet, or no longer reads.
var hints = map[string]string{
	"roles.*.from": "a role taken from elsewhere is not built yet; point --roles or WORKLINE_ROLES to a folder of roles instead",
	"merge.shadow": "merge.shadow was removed on 2026-12-14 with task merges by the judge, nothing asking the judge of a task any more: " +
		"take shadow out of merge",
}

// CheckConfig refuses a config holding a key the engine does not know.
func CheckConfig(data []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return &ConfigError{err.Error()}
	}
	if len(doc.Content) == 0 {
		return nil
	}
	if err := check(doc.Content[0], config, nil, nil); err != nil {
		return err
	}
	if err := notRetired(doc.Content[0]); err != nil {
		return err
	}
	if err := notOnRelease(doc.Content[0]); err != nil {
		return err
	}
	return asWritten(doc.Content[0])
}

// Retired says what replaces a role workline no longer ships, by its name.
var Retired = map[string]string{
	"release-manager": "the release-manager role is retired: workline cuts no releases, it works with the release tool a project has. " +
		"Release with one — release-please, release-plz, releaser-pleaser, " +
		"semantic-release or changesets; GoReleaser to publish — and route the project's release gates on `release` before it, if any",
}

// notRetired refuses a config naming a retired role — its settings, a step
// of an event, a handoff — rather than leave a release nobody makes.
func notRetired(n *yaml.Node) error {
	for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		var names []*yaml.Node
		switch k.Value {
		case "roles":
			for j := 0; v.Kind == yaml.MappingNode && j < len(v.Content); j += 2 {
				names = append(names, v.Content[j])
			}
		case "routing":
			names = scalars(v)
		}
		for _, name := range names {
			if why, ok := Retired[name.Value]; ok {
				return &ConfigError{fmt.Sprintf("line %d: %s", name.Line, why)}
			}
		}
	}
	return nil
}

// notOnRelease refuses a routing naming a shipped role on `release` whose
// role.yaml does not list it, the documentalist as one written before:
// the release never waits for the docs. A project's own role is not read
// here: one that does not run on release blocks the release as it runs.
func notOnRelease(n *yaml.Node) error {
	for _, key := range []string{"routing", "events", "release"} {
		var v *yaml.Node
		for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				v = n.Content[i+1]
			}
		}
		if v == nil {
			return nil
		}
		n = v
	}
	for _, name := range scalars(n) {
		data, err := workline.Roles.ReadFile("roles/" + name.Value + "/role.yaml")
		if err != nil {
			continue // no role shipped of that name: a gate, or the project's own
		}
		var r struct{ Events []string }
		if err := yaml.Unmarshal(data, &r); err != nil || slices.Contains(r.Events, "release") {
			continue
		}
		why := ""
		if name.Value == "documentalist" {
			why = ", which never waits for the docs"
		}
		return &ConfigError{fmt.Sprintf("line %d: the %s does not run on release%s: remove it from routing.events.release", name.Line, name.Value, why)}
	}
	return nil
}

// scalars lists every text a part of the config holds, keys left out.
func scalars(n *yaml.Node) []*yaml.Node {
	switch n.Kind {
	case yaml.ScalarNode:
		return []*yaml.Node{n}
	case yaml.MappingNode:
		var out []*yaml.Node
		for i := 1; i < len(n.Content); i += 2 {
			out = append(out, scalars(n.Content[i])...)
		}
		return out
	}
	var out []*yaml.Node
	for _, c := range n.Content {
		out = append(out, scalars(c)...)
	}
	return out
}

// asWritten refuses an unquoted value written as a commit is (hex digits)
// that YAML reads as a number other than written: 0123456 (octal), 1234e56
// (a float), forty digits (past an integer). Read as text, it would be a
// commit mangled; quoted, it is the commit. A number YAML reads as written
// (7515148) is let through: a setting holding a commit reads it as text.
func asWritten(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if n.Style != 0 || !hexDigits(n.Value) || (n.ShortTag() != "!!int" && n.ShortTag() != "!!float") {
			return nil
		}
		var v any
		if err := n.Decode(&v); err == nil && fmt.Sprint(v) == n.Value {
			return nil
		}
		return &ConfigError{fmt.Sprintf("line %d: %s reads as a number, not as written: quote it ('%s') if it is a commit or a text", n.Line, n.Value, n.Value)}
	}
	for _, c := range n.Content {
		if err := asWritten(c); err != nil {
			return err
		}
	}
	return nil
}

func hexDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789abcdefABCDEF") == ""
}

func check(n *yaml.Node, s *shape, path, pattern []string) error {
	if s.free {
		return nil
	}
	switch n.Kind {
	case yaml.SequenceNode:
		for _, item := range n.Content {
			if err := check(item, s, path, pattern); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			next, pat := s.keys[k.Value], k.Value
			if next == nil && s.any != nil {
				next, pat = s.any, "*"
			}
			if next == nil {
				return unknown(k, s, path, pattern)
			}
			if err := check(n.Content[i+1], next, append(path, k.Value), append(pattern, pat)); err != nil {
				return err
			}
		}
	}
	return nil
}

func unknown(k *yaml.Node, s *shape, path, pattern []string) error {
	where := "at the top level"
	if len(path) > 0 {
		where = "in " + strings.Join(path, ".")
	}
	msg := fmt.Sprintf("line %d: unknown key %q %s", k.Line, k.Value, where)
	if hint, ok := hints[strings.Join(append(pattern, k.Value), ".")]; ok {
		return &ConfigError{msg + ": " + hint}
	}
	known := make([]string, 0, len(s.keys))
	for name := range s.keys {
		known = append(known, name)
	}
	sort.Strings(known)
	return &ConfigError{fmt.Sprintf("%s (known: %s)", msg, strings.Join(known, ", "))}
}
