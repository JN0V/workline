package contract

import (
	"fmt"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
)

// Acts is what the runner asks of the role that keeps the backlog: the
// product owner's. A run's acts on the issues are decided once, in a plan
// the runner reads; the role applies each through the runner's Applying.
type Acts struct {
	// Kinds are the intentions that are acts on the backlog.
	Kinds []string
	// Plan decides what becomes of a run's acts on the backlog, once: a
	// resumed run reads the plan its first attempt wrote. Nil when the
	// run has none.
	Plan func(PlanFrom) (ActsPlan, error)
	// Verification writes the tester's test plan, in's {issue, text},
	// into the issue it names, and keeps the role's state of it.
	Verification func(a Applying, in intent.Intention) error
}

// PlanFrom is what a plan of acts reads of the run.
type PlanFrom struct {
	Forge    forge.Forge // nil when the project has none
	Role     string
	Keeps    bool // the role keeps a backlog: its record read on every run, acts or not
	Settings map[string]any
	Counts   map[string]count.Decl // the role's, as its role.yaml declares them
	Repo     string
	RunDir   string
	Target   *forge.Target
	Intents  []intent.Intention
	Notes    []string // the agent's notes, as a person reads them
	Models   []string // the models the run asked
	Unasked  bool     // the agent was not asked
}

// ActsPlan is a run's plan of its acts on the backlog, as the runner
// reads it.
type ActsPlan interface {
	// Acts says whether intention i is done: neither proposed nor dropped.
	Acts(i int) bool
	// Apply applies the act of kind, intention a.Index(), as decided.
	Apply(a Applying, kind string) error
	// WriteBack records on each issue the acts a applied, then writes
	// back what the run leaves there.
	WriteBack(a Applying) error
	// Findings is what the plan says, its write back's included.
	Findings() []verdict.Finding
}

// Applying is what an act reads of the run that applies it, and how it
// says what it found.
type Applying interface {
	Forge() forge.Forge // nil when the project has none
	Repo() string
	RunDir() string
	Role() string
	Settings() map[string]any
	// Index is the position of the intention being applied.
	Index() int
	// Model is the model whose answer is applied.
	Model() string
	// Head is the repository's HEAD, its short commit.
	Head() (string, error)
	// Marker is the hidden marker of the intention's comment.
	Marker() string
	// Record is the hidden line of the act of kind, applied on t now.
	Record(kind string, t forge.Target) string
	// FeatureMilestone puts a feature made ready in the next open
	// milestone when the project's merge says so, said in a finding.
	FeatureMilestone(is forge.Issue)
	// Find adds a finding to what the applying says.
	Find(f verdict.Finding)
}

// whole refuses Acts missing a function.
func (a *Acts) whole(name string) {
	if a.Plan == nil || a.Verification == nil {
		panic(fmt.Sprintf("contract: the role %q offers acts missing a function", name))
	}
}

// Acts is what the role that keeps the backlog offers, and its name; nil
// when none joined offers it.
func (r *Registry) Acts() (*Acts, string) {
	return offered(r, func(role Role) *Acts { return role.Acts })
}

// BuiltinActs is what the compiled-in role that keeps the backlog
// offers; nil when none joined offers it, a test's registry of fixture
// roles: the runner then refuses a verification or an act on the
// backlog, saying so.
func BuiltinActs() *Acts {
	a, _ := builtins.Acts()
	return a
}
