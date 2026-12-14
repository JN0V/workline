// Package judgemark is what a judge's question and answer are, as the
// engine and the roles that ask the judge read them: its answer, what it
// asks to read and the quote a no rests on (ADR-0005, ADR-0045). How far a
// judge stands from the work's author, and which judge to pick, are
// internal/base/judgepick's.
// The judge itself is an engine service (internal/runner/judge), not a role.
package judgemark

import (
	"github.com/JN0V/workline/internal/runner/agent"
)

// Answer is what the judge said.
type Answer struct {
	Yes   bool
	Why   string     // the reason, one line
	Model string     // the model that answered
	Call  agent.Call // the call, with its tokens
	// A judge that may read (AskReading, ADR-0045): instead of a verdict,
	// what it asks to read; a no's quote; or unsure, when it cannot tell.
	Reads  []Read
	Quote  *Quote
	Unsure bool
}

// Read is what a judge asks to read before it answers (ADR-0045): a
// file's lines, a definition by its name, or the places a word is
// written. The engine serves it from git, at the commit judged.
type Read struct {
	Path  string `yaml:"path,omitempty" json:"path,omitempty"`
	Lines string `yaml:"lines,omitempty" json:"lines,omitempty"` // "40-80", or one line; none: the whole file
	Name  string `yaml:"name,omitempty" json:"name,omitempty"`
	Grep  string `yaml:"grep,omitempty" json:"grep,omitempty"`
	Why   string `yaml:"why,omitempty" json:"why,omitempty"`
}

// String is how a read is said: calc/sum.go:1-10, `sum`, grep `total`.
func (r Read) String() string {
	switch {
	case r.Path != "" && r.Lines != "":
		return r.Path + ":" + r.Lines
	case r.Path != "":
		return r.Path
	case r.Name != "":
		return "`" + r.Name + "`"
	case r.Grep != "":
		return "grep `" + r.Grep + "`"
	}
	return "nothing named"
}

// Quote is the code a no rests on, as it reads, with its path: the engine
// finds it again before it drops a finding (ADR-0045).
type Quote struct {
	Path string `yaml:"path" json:"path"`
	Text string `yaml:"text" json:"text"`
}
