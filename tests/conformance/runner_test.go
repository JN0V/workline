// Package conformance runs the cases in cases/ against an engine binary, from
// the outside, as docs/spec/conformance.md describes. Any engine that passes
// them obeys the contract.
//
// A case the engine does not pass yet says so in its file, `red:` naming
// the open issue that holds its fix; it is skipped, "red: #n", once it
// failed: it still runs, and a red case that starts passing fails the
// suite until its `red:` goes, so it never lies (ADR-0078, step 2).
package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"go.yaml.in/yaml/v3"
)

var engineBin, rolesDir string

// gitEnv is the environment of the runner's own git commands (caseGit).
var gitEnv []string

// toolCaches are the Go and golangci-lint caches of the machine the suite
// runs on, kept for each case's own home (machineEnv): built for concurrent
// use, they spare each case's tools a cold build.
var toolCaches []string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "workline-engine-")
	if err != nil {
		panic(err)
	}
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		panic(err)
	}
	gitEnv = append(hermeticEnv(), "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
	toolCaches, err = readToolCaches()
	if err != nil {
		panic("reading the Go caches: " + err.Error())
	}
	engineBin = os.Getenv("WORKLINE_ENGINE")
	if engineBin == "" {
		engineBin = filepath.Join(dir, "workline")
		build := exec.Command("go", "build", "-o", engineBin, "../../cmd/workline")
		build.Stderr = os.Stderr
		if err := build.Run(); err != nil {
			panic("building the engine: " + err.Error())
		}
	}
	// The shipped roles, and the roles only the tests use (fixtures/roles):
	// a mechanism no shipped role needs is still tried on one of those.
	rolesDir = filepath.Join(dir, "roles")
	if err := linkRoles(rolesDir, "../../roles", "fixtures/roles"); err != nil {
		panic("gathering the roles: " + err.Error())
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type repoSpec struct {
	Repo  string   `yaml:"repo"`
	Setup []string `yaml:"setup"`
}

// caseFile is a case as written. It is read strictly (readCase): a key no
// field names, at any level, fails the case, never passes unread.
type caseFile struct {
	Case  string `yaml:"case"`
	About string `yaml:"about"`
	// Red: the open issue that holds the fix of a case the engine does
	// not pass yet, "#n"; or "draft: <name>", its issue written, not yet
	// opened. "" for a case that must pass.
	Red    string     `yaml:"red"`
	Given  givenSpec  `yaml:"given"`
	Run    runSpec    `yaml:"run"`
	Expect expectSpec `yaml:"expect"`
}

// givenSpec is what the case starts from.
type givenSpec struct {
	Repo   string              `yaml:"repo"`
	Repos  map[string]repoSpec `yaml:"repos"`
	Setup  []string            `yaml:"setup"`
	Config map[string]any      `yaml:"config"`
	Forge  map[string]any      `yaml:"forge"`
	Seen   map[string]any      `yaml:"models-seen"` // the models this machine saw answer, before the run
	Env    map[string]string   `yaml:"env"`         // variables set for the run, e.g. a PATH without a tool; $VAR expands, $WORK the case's own folder
	Tags   []string            `yaml:"engine-tags"` // the engine built with these Go build tags: a change of the tests only (engineFor)
}

// runSpec is what the case runs.
type runSpec struct {
	Role    string            `yaml:"role"`
	Target  map[string]int    `yaml:"target"`
	Args    []string          `yaml:"args"`   // more options, as typed, after the run's own: what Target cannot say (--dry-run)
	Branch  string            `yaml:"branch"` // the branch the targeted merge request comes from, as --branch
	NoApply bool              `yaml:"no-apply"`
	OpenMR  bool              `yaml:"open-merge-request"`
	Event   string            `yaml:"event"`
	Input   map[string]string `yaml:"input"`
	AI      string            `yaml:"ai"`
	Scope   []string          `yaml:"scope"`
	Tamper  string            `yaml:"tamper"`
	Then    string            `yaml:"then"`
	Between map[string]any    `yaml:"between"` // with then: again, a person's edits to the forge before the second run; with then: resume, before the apply
	// Pushed: with then: judged-twice, applied-between or applied-out-of-order, what lands on
	// the branch after the run judged, before it is applied (#375).
	Pushed  []string `yaml:"pushed"`
	Route   string   `yaml:"route"`
	Item    int      `yaml:"item"`
	Gate    string   `yaml:"gate"`
	Test    []string `yaml:"test"`    // workline test, with these arguments: the tester's checks, no agent
	Develop []string `yaml:"develop"` // workline develop, with these options: the developer's pick
	Doctor  bool     `yaml:"doctor"`
	Init    bool     `yaml:"init"`
	InitOpt []string `yaml:"init-options"`  // workline init, with these options
	Setup   []string `yaml:"setup"`         // workline setup, with these options
	Import  []string `yaml:"issues-import"` // workline issues import, with these arguments
	Review  []string `yaml:"review"`        // workline review, with these options
	Sample  []string `yaml:"sample"`        // workline sample, with these options; then: apply writes what it found
	Reports bool     `yaml:"reports"`       // also write --sarif and --code-quality
	JobSum  bool     `yaml:"summary"`       // also write --summary, Markdown and HTML, the apply after it too
	Forge   string   `yaml:"forge"`         // a forge spec passed as --forge (local, github, gitlab), instead of the simulated one
	Follow  []string `yaml:"follow"`        // workline follow, with these options
	Size    []string `yaml:"size"`          // workline size, with these options: the normals kept on the forge (ADR-0064)
	// ThenLine: after the run, the line on a branch of origin, checked
	// out, as CI runs it on that branch's push: what the case expects of
	// status, steps and calls is its; the findings are both runs'.
	ThenLine *thenLine `yaml:"then-line"`
	CLI      []string  `yaml:"cli"` // workline with these arguments, as typed: its exit code, what it prints
	// Sh: a shell line, the engine first on PATH as workline: what a
	// person types around it (install its hooks, then the git command
	// that runs them), checked as cli is.
	Sh string `yaml:"sh"`
	// ApplyFrom: with then: resume, the runs applied as the base's job
	// applies a merge request's own CI run (apply --from-merge-request).
	ApplyFrom *applyFrom `yaml:"apply-from"`
	// GatesOnly: the route runs the event's gates alone (--gates-only), as
	// CI's job of their own does.
	GatesOnly bool `yaml:"gates-only"`
	// GatesJob: the route reads its gates' verdicts from a run of the
	// gates alone made first, with these variables (--gates-from), as CI's
	// proposing job reads that job's; GatesFrom, from this file instead,
	// relative to the case's folder.
	GatesJob  *gatesJob `yaml:"gates-job"`
	GatesFrom string    `yaml:"gates-from"`
	// WarnApart: the route leaves what only warns to a run apart
	// (--warn-apart); WarnOnly: the route is that run (--warn-only). With
	// then: apart, the run apart follows the run, on the forge it left.
	WarnApart bool `yaml:"warn-apart"`
	WarnOnly  bool `yaml:"warn-only"`
	// AgainAfter: with then: again, commands run in the repository before
	// the second run (a second push); the first run's Code Quality report
	// is kept for code-quality-kept.
	AgainAfter []string `yaml:"again-after"`
	// AgainAI: with then: again, the agent of the second run, when it is
	// not the first's: a fake's fixture answers each run from its first
	// call.
	AgainAI string `yaml:"again-ai"`
	// MainIssue: after the run, and after the second with then: again,
	// what it printed kept in main's issue (apply --main), as CI's job
	// holding the forge's token does after main's run.
	MainIssue bool `yaml:"main-issue"`
	// DryRunPosted: after the run, and after the second with then: again,
	// what a release's dry run printed posted (apply --release-dry-run),
	// as CI's job holding the forge's token does each night.
	DryRunPosted bool `yaml:"dry-run-posted"`
	// KeptOnMain: before the run, main's run after a merge on this
	// revision, checked out then left, as CI's job on main: the gates'
	// findings kept by commit in a folder the run reads (--gates-kept).
	KeptOnMain string `yaml:"kept-on-main"`
}

// gatesJob is CI's job running the gates alone, before the line.
type gatesJob struct {
	Env   map[string]string `yaml:"env"`   // its variables; $VAR expands
	Input map[string]string `yaml:"input"` // its inputs, over the run's
	After []string          `yaml:"after"` // commands run in the repository once it ran, before the line
}

// applyFrom is a merge request's own run applied by a job of the base's:
// the base checked out, the head the tip of a branch of origin, the run's
// folders first changed as the merge request's code could have.
type applyFrom struct {
	MergeRequest int               `yaml:"merge-request"`
	Base         string            `yaml:"base"`    // the branch checked out before applying
	Head         string            `yaml:"head"`    // a branch of origin: its tip is --head
	Run          map[string]any    `yaml:"run"`     // keys of out/run.yaml written over
	Intents      []map[string]any  `yaml:"intents"` // proposals added to out/intentions.yaml
	Listed       string            `yaml:"listed"`  // the run listed at this path, not its own
	Setup        []string          `yaml:"setup"`   // commands run in the repository first: what its branches became since the run
	Env          map[string]string `yaml:"env"`     // variables of the applying job (WORKLINE_APP)
	// Line: apply the line's result, as CI's job does (`apply --line`),
	// the runs it lists, none when it proposed nothing.
	Line bool `yaml:"line"`
	// Gates: the run's printed result is what a run of the gates alone
	// left, shown on the merge request (`apply --gates`).
	Gates bool `yaml:"gates"`
	// Again: after the apply, these commands (a second push), then the
	// run and the apply again, on the head they leave.
	Again []string `yaml:"again"`
	// Chain: with line, the apply job's next step, up to this many times
	// (ADR-0059, explicit chaining): the line asked, no agent, whether
	// the issue is due; due, its run judged and applied again.
	Chain int `yaml:"chain"`
}

// thenLine is the line run after a case's run: the event, the branch of
// origin checked out, the range given, the agent.
type thenLine struct {
	Event  string `yaml:"event"`
	Branch string `yaml:"branch"`
	Range  string `yaml:"range"`
	AI     string `yaml:"ai"`
}

// expectSpec is what the case expects.
type expectSpec struct {
	Status     string        `yaml:"status"`
	Findings   []findingWant `yaml:"findings"`
	NoFindings []findingWant `yaml:"no-findings"` // findings that must not be there
	// AgainStatus, AgainFindings: with then: again, the second run's alone,
	// where status is the second run's too and findings read both runs'.
	AgainStatus   string                       `yaml:"again-status"`
	AgainFindings []findingWant                `yaml:"again-findings"`
	Checks        []checkWant                  `yaml:"checks"`    // the doctor's checks, ok ones too
	NoChecks      []checkWant                  `yaml:"no-checks"` // the doctor's checks, by rule, that must not be there
	AgentCalls    *int                         `yaml:"agent-calls"`
	Applied       []string                     `yaml:"applied"`
	Refused       []string                     `yaml:"refused"`
	Files         map[string]fileWant          `yaml:"files"`
	Pushed        map[string]map[string]string `yaml:"pushed"`           // branch -> path -> a text the remote's branch holds there
	PushedLacks   map[string]map[string]string `yaml:"pushed-lacks"`     // branch -> path -> a text the remote's branch does not hold there (or no such file)
	PushedModes   map[string]map[string]string `yaml:"pushed-modes"`     // branch -> path -> the mode the remote's branch holds it at, `100755`
	LogLacks      map[string][]string          `yaml:"pushed-log-lacks"` // branch -> texts no commit past origin's main holds in its message
	PushedMsg     map[string]string            `yaml:"pushed-message"`   // branch -> a text the message of the remote branch's tip holds
	PushedLog     map[string][]string          `yaml:"pushed-log"`       // branch -> texts its commits past origin's main hold, oldest first: each subject, then its files, in this order
	NotPushed     []string                     `yaml:"not-pushed"`       // branches of the remote the run left where they were
	OnTop         map[string]string            `yaml:"on-top"`           // branch -> the branch of the remote its tip holds
	Signed        map[string]bool              `yaml:"signed"`           // branch -> the remote branch's tip carries a signature git verifies (true), or none (false)
	Merged        map[string]string            `yaml:"merged"`           // branch -> base: the remote branch's tip merges base's tip into its tip before the run, its first parent
	Gone          []string                     `yaml:"gone"`             // branches of the remote absent after the run
	TreesLeft     *int                         `yaml:"trees-left"`       // git worktrees of the repository after the run, besides its own
	DirsEmpty     []string                     `yaml:"dirs-empty"`       // folders empty after the run, each path from the repository
	Forge         *forgeWant                   `yaml:"forge"`
	Steps         []string                     `yaml:"steps"`
	Calls         []map[string]string          `yaml:"calls"`
	SARIF         []map[string]any             `yaml:"sarif"`             // results, by rule, uri, line, level
	CodeQuality   []map[string]any             `yaml:"code-quality"`      // issues, by check_name, path, line, severity
	CQKept        bool                         `yaml:"code-quality-kept"` // with again-after: each fingerprint of the first run's Code Quality report is the second's
	LeftOut       []string                     `yaml:"left-out"`          // wheres found in neither report
	SARIFLacks    []string                     `yaml:"sarif-lacks"`       // rules no SARIF result has
	Notes         []string                     `yaml:"notes"`             // texts the agent's notes hold
	RefusedKept   int                          `yaml:"refused-kept"`      // refused answers kept in the run folders
	CallsKept     int                          `yaml:"calls-kept"`        // agent calls recorded in the run folders
	RunFiles      map[string]runFileWant       `yaml:"run-files"`         // a file of the run folder -> the texts it holds, or not
	Branches      map[string]map[string]string `yaml:"branches"`          // a local branch -> path -> a text it holds there
	Listed        []string                     `yaml:"issues-listed"`     // texts `workline issues list` prints afterwards
	Summary       string                       `yaml:"summary"`           // a text the result's summary holds
	ApartStatus   string                       `yaml:"apart-status"`      // with then: apart, the run apart's status; status is the verdict's run's
	SummaryFile   []string                     `yaml:"summary-file"`      // texts the --summary file holds, in this order; with cli, workline-summary.md
	SummaryHTML   []string                     `yaml:"summary-html"`      // texts the --summary .html file holds, in this order
	Coverage      []map[string]string          `yaml:"coverage"`          // an import's map: its items, by lines, state, issue, words, why
	NotCovered    []map[string]string          `yaml:"not-covered"`       // an import's items left with no issue nor reason
	Exit          *int                         `yaml:"exit"`              // with cli: the exit code
	Stdout        []string                     `yaml:"stdout"`            // with cli: texts printed on stdout
	Stderr        []string                     `yaml:"stderr"`            // with cli: texts printed on stderr
	StderrLacks   []string                     `yaml:"stderr-lacks"`      // with cli: texts not printed on stderr
	StdoutLacks   []string                     `yaml:"stdout-lacks"`      // texts not printed on stdout, the result's JSON included
	SummaryLacks  []string                     `yaml:"summary-lacks"`     // texts the --summary file does not hold; with cli, workline-summary.md
	SummaryOnce   []string                     `yaml:"summary-once"`      // texts the --summary file holds once, not more; with cli, workline-summary.md
	// Moment: the wait the line's run is part of, as its result says it
	// (ADR-0050): each field given is checked; over false, not over.
	Moment *momentWant `yaml:"moment"`
}

// momentWant is a line's moment: its name, its budget in seconds, whether
// it went over it, and then the step named.
type momentWant struct {
	Name   string   `yaml:"name"`
	Budget *float64 `yaml:"budget"`
	Over   *bool    `yaml:"over"`
	Step   string   `yaml:"step"`
}

// findingWant is a finding the run reports, or must not: its rule and
// level, texts its where, message and fix hold (one not wanted: where equal).
type findingWant struct {
	Rule    string `yaml:"rule"`
	Where   string `yaml:"where"`
	Level   string `yaml:"level"` // block or warn; any when not given
	Message string `yaml:"message"`
	Fix     string `yaml:"fix"`
}

// checkWant is a doctor's check: its rule and level, texts the rest hold.
type checkWant struct {
	Rule    string `yaml:"rule"`
	Where   string `yaml:"where"`
	Level   string `yaml:"level"`
	Message string `yaml:"message"`
	Fix     string `yaml:"fix"`
}

// fileWant is a file of the repository after the run.
type fileWant struct {
	Exists   *bool `yaml:"exists"`
	Contains texts `yaml:"contains"`
	Lacks    texts `yaml:"lacks"`
}

// runFileWant is a file of the run folders: texts one holds, none holds.
type runFileWant struct {
	Contains    texts `yaml:"contains"`
	NotContains texts `yaml:"not-contains"`
	// MaxBytes: no run folder's copy is larger, in bytes (#1152).
	MaxBytes int `yaml:"max-bytes"`
}

// forgeWant is the simulated forge's state after the run, by kind.
type forgeWant struct {
	Issues        []itemWant `yaml:"issues"`
	MergeRequests []itemWant `yaml:"merge-requests"`
	Labels        []itemWant `yaml:"labels"` // labels defined, their name as id
	// Milestones and ClosedMilestones: the open milestones, and those
	// closed, exactly these, by title.
	Milestones       *[]string `yaml:"milestones"`
	ClosedMilestones *[]string `yaml:"closed-milestones"`
	// Statuses: each must be the last status of its name on its commit (a
	// revision of the repository) — by, state and a part of its description
	// when given; absent: none of that name there.
	Statuses []statusWant `yaml:"statuses"`
	// CheckRuns: each must be the last check of its name on its commit (a
	// revision of the repository), holding each annotation listed;
	// absent: none of that name there.
	CheckRuns []checkRunWant `yaml:"check-runs"`
	// Hooks: GitLab's project webhooks, each by its id: its URL holding
	// url-contains, its issue events, the trigger token (by its id) its
	// masked variable holds; absent: no hook of that id. Triggers: the
	// trigger tokens, by id, their description; absent: none of that id.
	Hooks    []hookWant    `yaml:"hooks"`
	Triggers []triggerWant `yaml:"triggers"`
}

type hookWant struct {
	ID          int    `yaml:"id"`
	Absent      bool   `yaml:"absent"`
	URLContains string `yaml:"url-contains"`
	IssueEvents *bool  `yaml:"issue-events"`
	NoteEvents  *bool  `yaml:"note-events"`
	Trigger     *int   `yaml:"trigger"`
}

type triggerWant struct {
	ID          int    `yaml:"id"`
	Absent      bool   `yaml:"absent"`
	Description string `yaml:"description"`
}

// compareHooks checks GitLab's simulated webhooks and trigger tokens.
func compareHooks(want *forgeWant, file string) []string {
	if len(want.Hooks) == 0 && len(want.Triggers) == 0 {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return []string{"no forge state to check: " + err.Error()}
	}
	var s gitlabState
	if err := json.Unmarshal(data, &s); err != nil {
		return []string{err.Error()}
	}
	var p []string
	for _, w := range want.Triggers {
		i := slices.IndexFunc(s.Triggers, func(t mockTrigger) bool { return t.ID == w.ID })
		switch {
		case w.Absent && i >= 0:
			p = append(p, fmt.Sprintf("forge: trigger %d exists, want none", w.ID))
		case w.Absent:
		case i < 0:
			p = append(p, fmt.Sprintf("forge: no trigger %d", w.ID))
		case w.Description != "" && s.Triggers[i].Description != w.Description:
			p = append(p, fmt.Sprintf("forge: trigger %d's description is %q, want %q", w.ID, s.Triggers[i].Description, w.Description))
		}
	}
	for _, w := range want.Hooks {
		i := slices.IndexFunc(s.Hooks, func(h mockHook) bool { return h.ID == w.ID })
		if w.Absent || i < 0 {
			if w.Absent != (i < 0) {
				p = append(p, fmt.Sprintf("forge: hook %d exists: %v, want %v", w.ID, i >= 0, !w.Absent))
			}
			continue
		}
		h := s.Hooks[i]
		if !strings.Contains(h.URL, w.URLContains) {
			p = append(p, fmt.Sprintf("forge: hook %d's URL %q lacks %q", w.ID, h.URL, w.URLContains))
		}
		if w.IssueEvents != nil && h.IssueEvents != *w.IssueEvents {
			p = append(p, fmt.Sprintf("forge: hook %d's issue events: %v, want %v", w.ID, h.IssueEvents, *w.IssueEvents))
		}
		if w.NoteEvents != nil && h.NoteEvents != *w.NoteEvents {
			p = append(p, fmt.Sprintf("forge: hook %d's note events: %v, want %v", w.ID, h.NoteEvents, *w.NoteEvents))
		}
		if w.Trigger != nil {
			t := slices.IndexFunc(s.Triggers, func(t mockTrigger) bool { return t.ID == *w.Trigger })
			if t < 0 || h.Token != s.Triggers[t].Token {
				p = append(p, fmt.Sprintf("forge: hook %d does not hold trigger %d's token", w.ID, *w.Trigger))
			}
		}
	}
	return p
}

// checkRunWant is a check the simulated forge holds on a commit.
type checkRunWant struct {
	Commit      string           `yaml:"commit"`
	Name        string           `yaml:"name"`
	Title       string           `yaml:"title"` // its title, when given
	Count       *int             `yaml:"count"` // how many annotations, when given
	Annotations []annotationWant `yaml:"annotations"`
	Absent      bool             `yaml:"absent"`
}

// annotationWant is an annotation of a check: its path, line and level,
// a text its message holds.
type annotationWant struct {
	Path     string `yaml:"path"`
	Line     int    `yaml:"line"`
	Level    string `yaml:"level"`
	Contains string `yaml:"contains"`
}

// statusWant is a status the simulated forge holds on a commit.
type statusWant struct {
	Commit      string `yaml:"commit"`
	Name        string `yaml:"name"`
	State       string `yaml:"state"`
	By          string `yaml:"by"`
	Description string `yaml:"description"`
	Absent      bool   `yaml:"absent"`
}

// itemWant is an item of the forge, by id: each field given is checked
// (compareForge); `absent: true`, no item with that id.
type itemWant struct {
	ID              int                 `yaml:"id"`
	Absent          bool                `yaml:"absent"`
	Title           *string             `yaml:"title"`
	Branch          *string             `yaml:"branch"`
	Base            *string             `yaml:"base"`
	Reason          *string             `yaml:"reason"` // why it was closed
	Milestone       *string             `yaml:"milestone"`
	Rank            *int                `yaml:"rank"`   // a label's rank, where the forge ranks them (GitLab's prioritized labels)
	Parent          *int                `yaml:"parent"` // the issue it is a sub-issue of, 0 for none
	Closed          *bool               `yaml:"closed"`
	AutoMerge       *bool               `yaml:"auto-merge"` // a merge request's auto-merge on (ADR-0042)
	Draft           *bool               `yaml:"draft"`      // a merge request opened as a draft
	Merged          *bool               `yaml:"merged"`     // a merge request the forge merged
	BodyContains    texts               `yaml:"body-contains"`
	BodyLacks       texts               `yaml:"body-lacks"`
	Comments        *int                `yaml:"comments"`      // how many
	Posted          *int                `yaml:"posted"`        // comments posted, each mailing the issue's followers; an edit posts none
	Edits           *int                `yaml:"edits"`         // times its body was rewritten, as the forge's edit history counts them
	CommentsRead    *int                `yaml:"comments-read"` // times its comments were listed, each an API call on a real forge (#804)
	CommentContains texts               `yaml:"comment-contains"`
	CommentLacks    texts               `yaml:"comment-lacks"`
	BlockedBy       *[]int              `yaml:"blocked-by"` // the forge's own relation
	Labels          *[]string           `yaml:"labels"`     // the exact set
	Reactions       map[string][]string `yaml:"reactions"`  // on its comments, by the comment's id
	Fields          map[string]string   `yaml:"fields"`     // its values in the issue fields, exactly these, by the field's name
	Weight          *int                `yaml:"weight"`     // its GitLab weight, -1 for none
	Threads         *[]threadWant       `yaml:"threads"`    // a merge request's comments on lines, exactly these, in the order posted
}

// threadWant is a comment on a line of a merge request: its file and
// line, texts it holds and does not, whether it is resolved.
type threadWant struct {
	Path     string `yaml:"path"`
	Line     int    `yaml:"line"`
	Contains texts  `yaml:"contains"`
	Lacks    texts  `yaml:"lacks"`
	Resolved *bool  `yaml:"resolved"`
	// Replies: how many replies under it, and texts they hold, all together.
	Replies        *int  `yaml:"replies"`
	RepliesContain texts `yaml:"replies-contain"`
}

type result struct {
	Status   string `json:"status"`
	Findings []struct {
		Rule    string `json:"rule"`
		Where   string `json:"where"`
		Level   string `json:"level"`
		Message string `json:"message"`
		Fix     string `json:"fix"`
	} `json:"findings"`
	Checks []struct {
		Rule    string `json:"rule"`
		Where   string `json:"where"`
		Level   string `json:"level"`
		Message string `json:"message"`
		Fix     string `json:"fix"`
	} `json:"checks"`
	AgentCalls int              `json:"agent-calls"`
	Calls      []map[string]any `json:"calls"`
	again      *result          // with then: again, the second run as it printed itself
	RunDir     string           `json:"run-dir"`
	Pending    []string         `json:"pending"` // runs a line judged and did not apply
	Notes      []string         `json:"notes"`
	Summary    string           `json:"summary"`
	Coverage   struct {
		Items      []map[string]any `json:"items"`
		NotCovered []map[string]any `json:"not-covered"`
	} `json:"coverage"`
	Applied []string `json:"applied"`
	Refused []string `json:"refused"`
	Steps   []struct {
		Name    string   `json:"name"`
		Seconds *float64 `json:"seconds"`
	} `json:"steps"`
	Seconds *float64 `json:"seconds"`
	Moment  *struct {
		Name    string  `json:"name"`
		Budget  float64 `json:"budget"`
		Seconds float64 `json:"seconds"`
		Over    bool    `json:"over"`
		Step    string  `json:"step"`
	} `json:"moment"`
}

func TestConformance(t *testing.T) {
	t.Parallel() // beside the package's slowest tests, each on a machine of its own too
	files, _ := filepath.Glob("cases/*/*.yaml")
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no cases found")
	}
	for _, f := range files {
		c, err := readCase(f)
		if err != nil {
			// Failed whatever its `red:` says: a case misread checks nothing.
			name := c.Case
			if name == "" {
				name = strings.TrimSuffix(strings.TrimPrefix(f, "cases/"), ".yaml")
			}
			t.Run(name, func(t *testing.T) { t.Error(err) })
			continue
		}
		// The cases run side by side, as many at once as go test's
		// -parallel: each on a machine of its own (machineEnv), its
		// repositories and forge in its own folder; the engine and the
		// roles they share, none writes.
		t.Run(c.Case, func(t *testing.T) {
			t.Parallel()
			problems := runCase(t, &c)
			switch {
			case c.Red != "" && len(problems) == 0:
				t.Errorf("passes now: take its `red: %s` off, and say so on the issue", c.Red)
			case c.Red != "":
				t.Skipf("red: %s: %s", c.Red, problems[0])
			case len(problems) > 0:
				t.Errorf("%s\n  %s", c.About, strings.Join(problems, "\n  "))
			}
		})
	}
}

// readCase reads a case file strictly, with the YAML library's own check:
// a key no field of caseFile names is an error naming the key and the file.
// The forge a case gives, and a person's edits to it, are the simulated
// forge's to read: checked against its own type, by the JSON library's,
// once the records their comments state are written (writeRecords).
func readCase(file string) (caseFile, error) {
	var c caseFile
	data, err := os.ReadFile(file)
	if err != nil {
		return c, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %v", file, err)
	}
	if c.Red != "" && !redIssue.MatchString(c.Red) {
		return c, fmt.Errorf("%s: red: %q, want an open issue, \"#n\", or \"draft: <name>\"", file, c.Red)
	}
	if strings.HasPrefix(c.Red, "draft: ") && inCI() {
		return c, fmt.Errorf("%s: red: %q in CI: a draft stays on its branch; open its issue and name it, \"#n\"", file, c.Red)
	}
	for name, state := range map[string]map[string]any{"given.forge": c.Given.Forge, "run.between": c.Run.Between} {
		if err := writeRecords(state); err != nil {
			return c, fmt.Errorf("%s: %s: %v", file, name, err)
		}
		if err := forgeReads(state); err != nil {
			return c, fmt.Errorf("%s: %s: %v", file, name, err)
		}
	}
	return c, nil
}

// forgeReads says what of a forge's state the simulated forge would not
// read: a key no field of its state names (GitLab's mock's members
// included), or a value of another type.
func forgeReads(state map[string]any) error {
	if state == nil {
		return nil
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(&gitlabState{})
}

// engines are the engines built with build tags of the tests, by their tags.
var (
	engines   = map[string]string{}
	enginesMu sync.Mutex // a case may build one beside another case
)

// engineFor is the engine a case runs: the suite's, or, for a case naming
// engine-tags, one built from this source with those Go build tags — a
// change only the tests make, which no shipped engine has (the table of a
// section's headings given one more name, workline_alias). An engine
// built already (WORKLINE_ENGINE) cannot run such a case: said, never
// passed.
func engineFor(tags []string) (string, error) {
	if len(tags) == 0 {
		return engineBin, nil
	}
	key := strings.Join(tags, ",")
	enginesMu.Lock()
	defer enginesMu.Unlock()
	if bin, ok := engines[key]; ok {
		return bin, nil
	}
	if os.Getenv("WORKLINE_ENGINE") != "" {
		return "", fmt.Errorf("needs the engine built from source with -tags %s, not the one WORKLINE_ENGINE names", key)
	}
	bin := filepath.Join(filepath.Dir(engineBin), "workline-"+strings.Join(tags, "-"))
	if out, err := exec.Command("go", "build", "-tags", key, "-o", bin, "../../cmd/workline").CombinedOutput(); err != nil {
		return "", fmt.Errorf("building the engine with -tags %s: %v\n%s", key, err, out)
	}
	engines[key] = bin
	return bin, nil
}

// runCase returns what differs from the expectation; empty means it passes.
func runCase(t *testing.T, c *caseFile) []string {
	engineBin, err := engineFor(c.Given.Tags)
	if err != nil {
		return []string{err.Error()}
	}
	work := t.TempDir()
	machine, err := machineEnv(work)
	if err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(work, "models-seen.yaml")
	env := append(slices.Clone(machine), "WORKLINE_MODELS_SEEN="+seen)
	if c.Given.Seen != nil {
		data, _ := yaml.Marshal(c.Given.Seen)
		if err := os.WriteFile(seen, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	names := make([]string, 0, len(c.Given.Repos))
	for n := range c.Given.Repos {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		dir := filepath.Join(work, n)
		if err := build(dir, c.Given.Repos[n].Repo, c.Given.Repos[n].Setup, env); err != nil {
			return []string{err.Error()}
		}
		env = append(env, n+"="+dir)
	}
	// The simulated forge first: the repository's setup may write into it
	// (FORGE_FILE) what only the built repository knows, a commit's id.
	forgeFile := ""
	setupEnv := env
	if len(c.Given.Forge) > 0 {
		forgeFile = filepath.Join(work, "forge.json")
		data, _ := json.Marshal(c.Given.Forge)
		os.WriteFile(forgeFile, data, 0o644)
		setupEnv = append(slices.Clone(env), "FORGE_FILE="+forgeFile)
	}
	repo := filepath.Join(work, "repo")
	if err := build(repo, c.Given.Repo, c.Given.Setup, setupEnv); err != nil {
		return []string{err.Error()}
	}
	if c.Given.Config != nil {
		data, _ := yaml.Marshal(c.Given.Config)
		os.MkdirAll(filepath.Join(repo, ".workline"), 0o755)
		os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), data, 0o644)
	}

	forgeSpec := ""
	if forgeFile != "" {
		forgeSpec = "fake:" + forgeFile
	}
	if c.Run.Forge != "" {
		forgeSpec = c.Run.Forge
	}
	var mock *gitlabMock
	if c.Run.Forge == "gitlab" {
		// GitLab's REST API, simulated over the same file (gitlab_test.go).
		if forgeFile == "" {
			return []string{"run.forge gitlab needs given.forge"}
		}
		mock = &gitlabMock{file: forgeFile, repo: repo}
		srv := httptest.NewServer(mock)
		defer srv.Close()
		env = append(env, "CI_API_V4_URL="+srv.URL+"/api/v4", "CI_PROJECT_ID=1", "CI_PROJECT_PATH=", "GITLAB_TOKEN=conformance")
	}
	if c.Run.CLI != nil || c.Run.Sh != "" {
		p := runCLI(engineBin, c, repo, env)
		if c.Expect.Forge != nil { // what a command wrote on the simulated forge, the wake's issue
			p = append(p, compareForge(c.Expect.Forge, forgeFile)...)
			p = append(p, compareStatuses(c.Expect.Forge.Statuses, forgeFile, repo)...)
		}
		return p
	}
	roles := rolesDir
	args := []string{"run-role", c.Run.Role, "--event", c.Run.Event, "--repo", repo, "--roles", roles, "--json"}
	switch {
	case c.Run.Gate != "":
		args = []string{"gate", c.Run.Gate, "--repo", repo, "--json"}
	case c.Run.Test != nil:
		args = append(append([]string{"test"}, c.Run.Test...), "--repo", repo, "--json")
	case c.Run.Develop != nil:
		args = append(append([]string{"develop"}, c.Run.Develop...), "--repo", repo, "--roles", roles, "--json")
	case c.Run.Doctor:
		args = []string{"doctor", "--repo", repo, "--json"}
	case c.Run.Init:
		args = append([]string{"init", "--repo", repo, "--roles", roles, "--json"}, c.Run.InitOpt...)
	case c.Run.Setup != nil:
		args = append(append([]string{"setup"}, c.Run.Setup...), "--json")
	case c.Run.Review != nil:
		args = append(append([]string{"review"}, c.Run.Review...), "--repo", repo, "--roles", roles, "--json")
	case c.Run.Import != nil:
		args = append(append([]string{"issues", "import"}, c.Run.Import...), "--repo", repo, "--json")
	case c.Run.Sample != nil:
		// The read reads the forge, the acts it draws (ADR-0046), and
		// writes nothing to it.
		args = append(append([]string{"sample"}, c.Run.Sample...), "--repo", repo, "--out", filepath.Join(work, "sample.json"), "--json")
		for i, a := range args {
			if strings.HasPrefix(a, "fake:") {
				p, _ := filepath.Abs(filepath.Join("fixtures", "agents", strings.TrimPrefix(a, "fake:")+".yaml"))
				args[i] = "fake:" + p
			}
		}
		if forgeSpec != "" {
			args = append(args, "--forge", forgeSpec)
		}
	case c.Run.Route == "ready" && c.Run.Item != 0:
		args = []string{"item", "ready", fmt.Sprint(c.Run.Item), "--repo", repo, "--json"}
		if forgeSpec != "" {
			args = append(args, "--forge", forgeSpec)
		}
	case c.Run.Route != "":
		args = []string{"route", c.Run.Route, "--repo", repo, "--roles", roles, "--json"}
	case c.Run.Follow != nil:
		args = append(append([]string{"follow"}, c.Run.Follow...), "--repo", repo, "--json")
	case c.Run.Size != nil:
		args = append(append([]string{"size"}, c.Run.Size...), "--repo", repo, "--roles", roles, "--json")
	}
	fakeAI := func(ai string) string {
		if strings.HasPrefix(ai, "fake:") {
			p, _ := filepath.Abs(filepath.Join("fixtures", "agents", strings.TrimPrefix(ai, "fake:")+".yaml"))
			ai = "fake:" + p
		}
		return ai
	}
	ai := fakeAI(c.Run.AI)
	if ai != "" {
		args = append(args, "--ai", ai)
	}
	for k, v := range c.Run.Input {
		args = append(args, "--input", k+"="+v)
	}
	if forgeSpec != "" && c.Run.Item == 0 && c.Run.Sample == nil {
		args = append(args, "--forge", forgeSpec)
	}
	for kind, id := range c.Run.Target {
		args = append(args, "--target", fmt.Sprintf("%s:%d", kind, id))
	}
	if c.Run.Branch != "" {
		args = append(args, "--branch", c.Run.Branch)
	}
	for _, s := range c.Run.Scope {
		args = append(args, "--scope", s)
	}
	if c.Run.OpenMR {
		args = append(args, "--open-merge-request")
	}
	if c.Run.NoApply {
		args = append(args, "--no-apply")
	}
	if c.Run.Tamper != "" {
		args = append(args, "--test-tamper-before-apply")
	}
	if c.Run.GatesOnly {
		args = append(args, "--gates-only")
	}
	if c.Run.GatesFrom != "" {
		from, _ := filepath.Abs(filepath.Join("cases", filepath.Dir(c.Case), c.Run.GatesFrom))
		args = append(args, "--gates-from", from)
	}
	if c.Run.WarnApart {
		args = append(args, "--warn-apart")
	}
	if c.Run.WarnOnly {
		args = append(args, "--warn-only")
	}
	args = append(args, c.Run.Args...)
	sarifFile, cqFile := filepath.Join(work, "findings.sarif"), filepath.Join(work, "code-quality.json")
	if c.Run.Reports {
		args = append(args, "--sarif", sarifFile, "--code-quality", cqFile)
	}
	summaryFile, summaryHTML := filepath.Join(work, "summary.md"), filepath.Join(work, "summary.html")
	if c.Run.JobSum {
		args = append(args, "--summary", summaryFile, "--summary", summaryHTML)
	}
	// Judged on one machine, applied on another (CI's two jobs): each its own
	// cache, the first gone by the time the second applies.
	// With the roles built into the engine, as CI installs it: no --roles.
	judgeCache := ""
	if c.Run.Then == "resume-elsewhere" {
		judgeCache = t.TempDir()
		env = append(env, "XDG_CACHE_HOME="+judgeCache)
		for i, a := range args {
			if a == "--roles" {
				args = append(args[:i:i], args[i+2:]...)
				break
			}
		}
	}
	cmd := exec.Command(engineBin, args...)
	cmd.Dir = repo
	cmd.Env = env
	if c.Run.Setup != nil { // the machine's git config, which setup changes, is the case's own
		global := filepath.Join(work, "gitconfig")
		os.WriteFile(global, nil, 0o644)
		cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+global)
	}
	for k, v := range c.Given.Env {
		cmd.Env = append(cmd.Env, k+"="+os.Expand(v, func(name string) string {
			if name == "WORK" {
				return work
			}
			return lookup(cmd.Env, name)
		}))
	}
	tips := map[string]string{} // the remote's branches before the run
	for _, b := range c.Expect.NotPushed {
		out, _ := caseGit(repo, "ls-remote", "origin", "refs/heads/"+b).Output()
		tips[b] = string(out)
	}
	before := map[string]string{} // the tips of the branches merged into, before the run
	for b := range c.Expect.Merged {
		out, _ := caseGit(repo, "ls-remote", "origin", "refs/heads/"+b).Output()
		before[b], _, _ = strings.Cut(string(out), "\t")
	}
	if rev := c.Run.KeptOnMain; rev != "" {
		// CI's job on main after the merge, before the merge request's
		// run: the revision checked out, the gates' findings kept.
		kept := filepath.Join(work, "kept")
		back, _ := caseGit(repo, "rev-parse", "--abbrev-ref", "HEAD").Output()
		at := strings.TrimSpace(string(back))
		if at == "HEAD" {
			back, _ = caseGit(repo, "rev-parse", "HEAD").Output()
			at = strings.TrimSpace(string(back))
		}
		if out, err := caseGit(repo, "checkout", "-q", "--detach", rev).CombinedOutput(); err != nil {
			return []string{fmt.Sprintf("kept-on-main: %s not checked out: %s", rev, out)}
		}
		onMain := exec.Command(engineBin, "route", "main", "--repo", repo, "--roles", roles, "--json", "--ai", "none", "--forge", "none", "--gates-kept", kept)
		onMain.Dir, onMain.Env = repo, cmd.Env
		if out, err := onMain.Output(); len(out) == 0 {
			return []string{fmt.Sprintf("kept-on-main: main's run printed nothing: %v", err)}
		}
		if out, err := caseGit(repo, "checkout", "-q", at).CombinedOutput(); err != nil {
			return []string{fmt.Sprintf("kept-on-main: %s not checked out again: %s", at, out)}
		}
		cmd.Args = append(cmd.Args, "--gates-kept", kept)
	}
	// What main's run printed, kept in its issue as CI's job holding the
	// forge's token does (apply --main): its findings added to the run's.
	keepMain := func(printed []byte, into *result) []string {
		file := filepath.Join(work, "main.json")
		os.WriteFile(file, printed, 0o644)
		apply := exec.Command(engineBin, "apply", "--main", file, "--repo", repo, "--forge", forgeSpec, "--json")
		apply.Dir, apply.Env = repo, cmd.Env
		var errOut bytes.Buffer
		apply.Stderr = &errOut
		out, err := apply.Output()
		var kept result
		if json.Unmarshal(out, &kept) != nil {
			return []string{fmt.Sprintf("apply --main printed no result: %v\n%s", err, errOut.String())}
		}
		into.Findings = append(into.Findings, kept.Findings...)
		return nil
	}
	// What a release's dry run printed, posted as CI's job holding the
	// forge's token does each night (apply --release-dry-run).
	postDryRun := func(printed []byte, into *result) []string {
		file := filepath.Join(work, "dry-run.json")
		os.WriteFile(file, printed, 0o644)
		apply := exec.Command(engineBin, "apply", "--release-dry-run", file, "--repo", repo, "--forge", forgeSpec, "--json")
		apply.Dir, apply.Env = repo, cmd.Env
		var errOut bytes.Buffer
		apply.Stderr = &errOut
		out, err := apply.Output()
		var posted result
		if json.Unmarshal(out, &posted) != nil {
			return []string{fmt.Sprintf("apply --release-dry-run printed no result: %v\n%s", err, errOut.String())}
		}
		into.Findings = append(into.Findings, posted.Findings...)
		return nil
	}
	// CI's job of the gates alone, before the line: its own variables,
	// its result the file the line reads; the run apart's flags left to
	// the line (--warn-only runs no gate). Run again before a second push's
	// run (then: again with again-after), as CI runs it on each push.
	gatesFile := filepath.Join(work, "gates.json")
	gatesJobRun := func() []string {
		j := c.Run.GatesJob
		var jobArgs []string
		for i := 0; i < len(args); i++ {
			switch args[i] {
			case "--warn-only", "--warn-apart":
			case "--gates-from": // its own result, the second time
				i++
			default:
				jobArgs = append(jobArgs, args[i])
			}
		}
		jobArgs = append(jobArgs, "--gates-only")
		for i := 0; i+1 < len(jobArgs); i++ {
			if k, _, ok := strings.Cut(jobArgs[i+1], "="); jobArgs[i] == "--input" && ok {
				if v, given := j.Input[k]; given {
					jobArgs[i+1] = k + "=" + v
				}
				if k == "warn" {
					jobArgs[i+1] = "warn=" // the line's, never the gates' job's
				}
			}
		}
		job := exec.Command(engineBin, jobArgs...)
		job.Dir, job.Env = repo, slices.Clone(env)
		for k, v := range j.Env {
			job.Env = append(job.Env, k+"="+os.Expand(v, func(name string) string { return lookup(job.Env, name) }))
		}
		out, err := job.Output()
		if err != nil && len(out) == 0 {
			return []string{fmt.Sprintf("the gates' job printed nothing: %v", err)}
		}
		os.WriteFile(gatesFile, out, 0o644)
		return inRepo(repo, machine, j.After)
	}
	if c.Run.GatesJob != nil {
		if p := gatesJobRun(); len(p) > 0 {
			return p
		}
		cmd.Args = append(cmd.Args, "--gates-from", gatesFile)
		// The runs after it (then: again, apart) read the same job's
		// result, as CI's jobs of the same push do.
		args = append(args, "--gates-from", gatesFile)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run() // the exit code mirrors the status, which is checked below
	var r result
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		return []string{fmt.Sprintf("engine printed no result: %v\n%s", err, stderr.String())}
	}
	if p := stdoutLacks(c.Expect.StdoutLacks, stdout.String()); len(p) > 0 {
		return p
	}
	if c.Run.MainIssue {
		if p := keepMain(stdout.Bytes(), &r); len(p) > 0 {
			return p
		}
	}
	if c.Run.DryRunPosted {
		if p := postDryRun(stdout.Bytes(), &r); len(p) > 0 {
			return p
		}
	}
	if c.Run.Then == "again" {
		// The same run once more, on the forge and the repository as the
		// first left them, after a person's edits (between): what a run
		// records, the next reads back.
		if err := editForge(forgeFile, c.Run.Between); err != nil {
			return []string{err.Error()}
		}
		if len(c.Run.AgainAfter) > 0 {
			os.Rename(cqFile, cqFile+".first")
			if p := inRepo(repo, machine, c.Run.AgainAfter); len(p) > 0 {
				return p
			}
			if c.Run.GatesJob != nil {
				if p := gatesJobRun(); len(p) > 0 {
					return p
				}
			}
		}
		if c.Run.AgainAI != "" {
			args = slices.Clone(args)
			args[slices.Index(args, "--ai")+1] = fakeAI(c.Run.AgainAI)
		}
		again := exec.Command(engineBin, args...)
		again.Dir, again.Env = repo, cmd.Env
		stdout.Reset()
		again.Stdout, again.Stderr = &stdout, &stderr
		_ = again.Run()
		var r2 result
		if err := json.Unmarshal(stdout.Bytes(), &r2); err != nil {
			return []string{fmt.Sprintf("the second run printed no result: %v\n%s", err, stderr.String())}
		}
		if c.Run.MainIssue {
			if p := keepMain(stdout.Bytes(), &r2); len(p) > 0 {
				return p
			}
		}
		if c.Run.DryRunPosted {
			if p := postDryRun(stdout.Bytes(), &r2); len(p) > 0 {
				return p
			}
		}
		alone := r2
		alone.Findings = slices.Clone(r2.Findings)
		r2.AgentCalls += r.AgentCalls
		r2.Calls = append(r.Calls, r2.Calls...)
		r2.Findings = append(r.Findings, r2.Findings...)
		r = r2
		r.again = &alone
	}
	apartStatus := ""
	if c.Run.Then == "apart" {
		// The run apart from the verdict (ADR-0050), after the verdict's run
		// and on the forge it left: the same line, --warn-only for
		// --warn-apart. The verdict, status and summary, stays the first
		// run's; the calls and findings are both runs'.
		if !c.Run.WarnApart {
			return []string{"then: apart follows a run with warn-apart: true"}
		}
		apartArgs := slices.Clone(args)
		apartArgs[slices.Index(apartArgs, "--warn-apart")] = "--warn-only"
		apart := exec.Command(engineBin, apartArgs...)
		apart.Dir, apart.Env = repo, cmd.Env
		stdout.Reset()
		apart.Stdout, apart.Stderr = &stdout, &stderr
		_ = apart.Run()
		var r2 result
		if err := json.Unmarshal(stdout.Bytes(), &r2); err != nil {
			return []string{fmt.Sprintf("the run apart printed no result: %v\n%s", err, stderr.String())}
		}
		apartStatus = r2.Status
		r.AgentCalls += r2.AgentCalls
		r.Calls = append(r.Calls, r2.Calls...)
		r.Findings = append(r.Findings, r2.Findings...)
		r.Applied = append(r.Applied, r2.Applied...)
	}
	if want := c.Expect.ApartStatus; c.Run.Then == "apart" && want == "" {
		c.Expect.ApartStatus = "pass" // what only warns passes, unless a case says otherwise
	}
	if want := c.Expect.ApartStatus; want != "" && want != apartStatus {
		return []string{fmt.Sprintf("the run apart's status = %q, want %s (then: apart runs it)", apartStatus, want)}
	}
	if c.Run.Then == "judged-twice" || c.Run.Then == "applied-between" || c.Run.Then == "applied-out-of-order" {
		var p []string
		var gatesAgain func() []string // the gates' job of the new head, as CI runs it on each push
		if c.Run.GatesJob != nil {
			gatesAgain = gatesJobRun
		}
		if r, p = pushedBeforeApplied(c, engineBin, args, cmd.Env, repo, forgeSpec, r, gatesAgain); len(p) > 0 {
			return p
		}
	}
	if l := c.Run.ThenLine; l != nil {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no branch, said below
		if out, err := caseGit(repo, "checkout", "-q", "--detach", "origin/"+l.Branch).CombinedOutput(); err != nil {
			return []string{fmt.Sprintf("then-line: origin/%s not checked out: %s", l.Branch, out)}
		}
		lineArgs := []string{"route", l.Event, "--repo", repo, "--roles", roles, "--json", "--no-apply", "--forge", "none", "--input", "range=" + l.Range}
		if l.AI != "" {
			ai := l.AI
			if strings.HasPrefix(ai, "fake:") {
				p, _ := filepath.Abs(filepath.Join("fixtures", "agents", strings.TrimPrefix(ai, "fake:")+".yaml"))
				ai = "fake:" + p
			}
			lineArgs = append(lineArgs, "--ai", ai)
		}
		line := exec.Command(engineBin, lineArgs...)
		line.Dir, line.Env = repo, cmd.Env
		stdout.Reset()
		line.Stdout, line.Stderr = &stdout, &stderr
		_ = line.Run()
		var r2 result
		if err := json.Unmarshal(stdout.Bytes(), &r2); err != nil {
			return []string{fmt.Sprintf("then-line printed no result: %v\n%s", err, stderr.String())}
		}
		r2.AgentCalls += r.AgentCalls
		r2.Findings = append(r.Findings, r2.Findings...)
		r = r2
	}
	if c.Run.Then == "resume" || c.Run.Then == "resume-elsewhere" {
		// A person's edits to the forge between the judge and the apply.
		if err := editForge(forgeFile, c.Run.Between); err != nil {
			return []string{err.Error()}
		}
		dirs := r.Pending
		if len(dirs) == 0 && r.RunDir != "" {
			dirs = []string{r.RunDir}
		}
		if len(dirs) == 0 && (c.Run.ApplyFrom == nil || !c.Run.ApplyFrom.Line && !c.Run.ApplyFrom.Gates) {
			return []string{"the first run reported no run folder to resume"}
		}
		var fromArgs []string
		if a := c.Run.ApplyFrom; a != nil {
			var problems []string
			if dirs, fromArgs, problems = poisoned(a, dirs, repo, forgeSpec, machine); len(problems) > 0 {
				return problems
			}
		}
		resumeArgs := append(append(append([]string{"apply"}, dirs...), "--json"), fromArgs...)
		if a := c.Run.ApplyFrom; a != nil && a.Gates {
			// What the gates' job printed, as the applying job downloads it.
			gatesFile := filepath.Join(work, "gates.json")
			os.WriteFile(gatesFile, stdout.Bytes(), 0o644)
			resumeArgs = append([]string{"apply", "--gates", gatesFile, "--json"}, fromArgs...)
		}
		if a := c.Run.ApplyFrom; a != nil && a.Line {
			// The line's result as the judge printed it, its runs listed
			// where the run's code could have changed them (poisoned).
			lineFile := filepath.Join(work, "line.json")
			var l map[string]any
			json.Unmarshal(stdout.Bytes(), &l)
			if len(dirs) > 0 {
				l["pending"] = dirs
			}
			data, _ := json.Marshal(l)
			os.WriteFile(lineFile, data, 0o644)
			resumeArgs = append([]string{"apply", "--line", lineFile, "--json"}, fromArgs...)
		}
		if c.Run.JobSum {
			resumeArgs = append(resumeArgs, "--summary", summaryFile, "--summary", summaryHTML)
		}
		resume := exec.Command(engineBin, resumeArgs...)
		resume.Env = env
		resume.Dir = repo
		if a := c.Run.ApplyFrom; a != nil {
			for k, v := range a.Env {
				resume.Env = append(slices.Clone(resume.Env), k+"="+os.Expand(v, func(name string) string { return lookup(resume.Env, name) }))
			}
		}
		if judgeCache != "" {
			os.RemoveAll(judgeCache)
			resume.Env = append(env, "XDG_CACHE_HOME="+t.TempDir())
		}
		stdout.Reset()
		resume.Stdout, resume.Stderr = &stdout, &stderr
		_ = resume.Run()
		var r2 result
		if err := json.Unmarshal(stdout.Bytes(), &r2); err != nil {
			return []string{fmt.Sprintf("resume printed no result: %v\n%s", err, stderr.String())}
		}
		if a := c.Run.ApplyFrom; a != nil && a.Line && a.Chain > 0 {
			var p []string
			if r2, p = chainLine(a.Chain, args, cmd.Env, resume.Env, repo, work, r2); len(p) > 0 {
				return p
			}
		}
		if a := c.Run.ApplyFrom; a != nil && len(a.Again) > 0 {
			// A second push: the commands, then the run and the apply
			// again, on the head they leave.
			if p := inRepo(repo, machine, a.Again); len(p) > 0 {
				return p
			}
			again := exec.Command(engineBin, args...)
			again.Dir, again.Env = repo, cmd.Env
			stdout.Reset()
			again.Stdout, again.Stderr = &stdout, &stderr
			_ = again.Run()
			gatesFile := filepath.Join(work, "gates.json")
			os.WriteFile(gatesFile, stdout.Bytes(), 0o644)
			head, err := caseGit(repo, "rev-parse", "origin/"+a.Head).Output()
			if err != nil {
				return []string{fmt.Sprintf("apply-from: no branch %s on origin", a.Head)}
			}
			if a.Base != "" {
				if out, err := caseGit(repo, "checkout", "-q", "--detach", a.Base).CombinedOutput(); err != nil {
					return []string{fmt.Sprintf("apply-from: %s not checked out again: %s", a.Base, out)}
				}
			}
			second := slices.Clone(resumeArgs)
			for i := range second {
				if second[i] == "--head" && i+1 < len(second) {
					second[i+1] = strings.TrimSpace(string(head))
				}
			}
			reapply := exec.Command(engineBin, second...)
			reapply.Env, reapply.Dir = resume.Env, repo
			stdout.Reset()
			reapply.Stdout, reapply.Stderr = &stdout, &stderr
			_ = reapply.Run()
			first := r2.Findings
			r2 = result{}
			if err := json.Unmarshal(stdout.Bytes(), &r2); err != nil {
				return []string{fmt.Sprintf("the second apply printed no result: %v\n%s", err, stderr.String())}
			}
			r2.Findings = append(first, r2.Findings...)
		}
		r2.AgentCalls += r.AgentCalls
		r2.Calls = append(r.Calls, r2.Calls...)
		if len(r2.Coverage.Items) == 0 && len(r2.Coverage.NotCovered) == 0 {
			r2.Coverage = r.Coverage // an import's map is the judge's: apply prints none
		}
		r = r2
	}
	if c.Run.Sample != nil && c.Run.Then == "apply" {
		// The write, as CI's job holding the forge's token and no AI key.
		applyArgs := []string{"sample", "--apply", filepath.Join(work, "sample.json"), "--repo", repo, "--forge", forgeSpec, "--json"}
		if c.Run.JobSum {
			applyArgs = append(applyArgs, "--summary", summaryFile, "--summary", summaryHTML)
		}
		apply := exec.Command(engineBin, applyArgs...)
		apply.Dir, apply.Env = repo, cmd.Env
		stdout.Reset()
		apply.Stdout, apply.Stderr = &stdout, &stderr
		_ = apply.Run()
		var r2 result
		if err := json.Unmarshal(stdout.Bytes(), &r2); err != nil {
			return []string{fmt.Sprintf("sample --apply printed no result: %v\n%s", err, stderr.String())}
		}
		r2.AgentCalls += r.AgentCalls
		r2.Calls = append(r.Calls, r2.Calls...)
		r2.Findings = append(r.Findings, r2.Findings...)
		r = r2
	}
	problems := compare(c, &r, repo)
	if mock != nil {
		problems = append(problems, mock.unmet()...)
	}
	for b, before := range tips {
		if out, _ := caseGit(repo, "ls-remote", "origin", "refs/heads/"+b).Output(); string(out) != before {
			problems = append(problems, fmt.Sprintf("origin's %s moved: %q, was %q", b, out, before))
		}
	}
	for _, b := range c.Expect.Gone {
		if out, _ := caseGit(repo, "ls-remote", "origin", "refs/heads/"+b).Output(); len(out) > 0 {
			problems = append(problems, fmt.Sprintf("origin's %s is there: %s", b, out))
		}
	}
	if want := c.Expect.TreesLeft; want != nil {
		out, _ := caseGit(repo, "worktree", "list", "--porcelain").Output()
		if got := strings.Count("\n"+string(out), "\nworktree ") - 1; got != *want {
			problems = append(problems, fmt.Sprintf("%d worktrees left besides the repository's, want %d:\n%s", got, *want, out))
		}
	}
	for _, d := range c.Expect.DirsEmpty {
		if left, err := os.ReadDir(filepath.Join(repo, d)); err != nil || len(left) > 0 {
			problems = append(problems, fmt.Sprintf("%s not empty: %v %v", d, left, err))
		}
	}
	for b, base := range c.Expect.Merged {
		// A merge commit: the branch's tip before the run, its commits
		// kept, as first parent; base's tip as second.
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves the parents wrong, said below
		out, _ := caseGit(repo, "rev-list", "--parents", "-n", "1", "origin/"+b).Output()
		baseTip, _ := caseGit(repo, "rev-parse", "origin/"+base).Output()
		if got := strings.Fields(string(out)); len(got) != 3 || got[1] != before[b] || got[2] != strings.TrimSpace(string(baseTip)) {
			problems = append(problems, fmt.Sprintf("origin's %s is not %s merged into its tip %s: commit and parents %v", b, base, before[b], got))
		}
	}
	if len(c.Expect.Listed) > 0 {
		list := exec.Command(engineBin, "issues", "list", "--repo", repo)
		list.Env = env
		out, err := list.CombinedOutput()
		for _, text := range c.Expect.Listed {
			if err != nil || !strings.Contains(string(out), text) {
				problems = append(problems, fmt.Sprintf("workline issues list does not print %q (%v):\n%s", text, err, out))
			}
		}
	}
	if c.Run.Reports {
		problems = append(problems, compareReports(c, sarifFile, cqFile)...)
	}
	if c.Expect.CQKept {
		problems = append(problems, fingerprintsKept(cqFile+".first", cqFile)...)
	}
	if len(c.Expect.SummaryFile) > 0 {
		problems = append(problems, compareSummaryFile(c.Expect.SummaryFile, summaryFile)...)
	}
	problems = append(problems, summaryLacks(c.Expect.SummaryLacks, summaryFile)...)
	problems = append(problems, summaryOnce(c.Expect.SummaryOnce, summaryFile)...)
	if len(c.Expect.SummaryHTML) > 0 {
		problems = append(problems, compareSummaryFile(c.Expect.SummaryHTML, summaryHTML)...)
	}
	if c.Expect.Forge != nil {
		problems = append(problems, compareForge(c.Expect.Forge, forgeFile)...)
		problems = append(problems, compareHooks(c.Expect.Forge, forgeFile)...)
		problems = append(problems, compareStatuses(c.Expect.Forge.Statuses, forgeFile, repo)...)
		problems = append(problems, compareCheckRuns(c.Expect.Forge.CheckRuns, forgeFile, repo)...)
	}
	return problems
}

// runCLI runs workline with the case's arguments, as a person or a script
// types them, or the case's shell line, and checks its exit code and what
// it prints where.
func runCLI(engineBin string, c *caseFile, repo string, env []string) []string {
	cmd := exec.Command(engineBin, c.Run.CLI...)
	if c.Run.Sh != "" {
		bin := filepath.Join(filepath.Dir(repo), "engine-bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			return []string{err.Error()}
		}
		if err := os.Symlink(engineBin, filepath.Join(bin, "workline")); err != nil {
			return []string{err.Error()}
		}
		cmd = exec.Command("sh", "-c", c.Run.Sh)
		path := bin // never an empty entry, which is the current folder
		if old := lookup(env, "PATH"); old != "" {
			path += string(os.PathListSeparator) + old
		}
		// A run from inside a workline hook would skip the hooks it installs.
		env = append(slices.Clone(env), "PATH="+path, "WORKLINE_HOOK_RUNNING=")
	}
	cmd.Dir, cmd.Env = repo, env
	for k, v := range c.Given.Env { // what the command is run with, as a hook is: WORKLINE_AI
		cmd.Env = append(cmd.Env, k+"="+os.Expand(v, func(name string) string { return lookup(cmd.Env, name) }))
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		return []string{err.Error()}
	}
	var p []string
	if c.Expect.Exit != nil && code != *c.Expect.Exit {
		p = append(p, fmt.Sprintf("exit = %d, want %d\nstdout: %s\nstderr: %s", code, *c.Expect.Exit, stdout.String(), stderr.String()))
	}
	for _, text := range c.Expect.Stdout {
		if !strings.Contains(stdout.String(), text) {
			p = append(p, fmt.Sprintf("stdout lacks %q:\n%s", text, stdout.String()))
		}
	}
	for _, text := range c.Expect.Stderr {
		if !strings.Contains(stderr.String(), text) {
			p = append(p, fmt.Sprintf("stderr lacks %q:\n%s", text, stderr.String()))
		}
	}
	for _, text := range c.Expect.StderrLacks {
		if strings.Contains(stderr.String(), text) {
			p = append(p, fmt.Sprintf("stderr holds %q:\n%s", text, stderr.String()))
		}
	}
	p = append(p, stdoutLacks(c.Expect.StdoutLacks, stdout.String())...)
	if len(c.Expect.SummaryFile) > 0 { // the arguments name it, as CI's templates do
		p = append(p, compareSummaryFile(c.Expect.SummaryFile, filepath.Join(repo, "workline-summary.md"))...)
	}
	p = append(p, summaryLacks(c.Expect.SummaryLacks, filepath.Join(repo, "workline-summary.md"))...)
	p = append(p, summaryOnce(c.Expect.SummaryOnce, filepath.Join(repo, "workline-summary.md"))...)
	p = append(p, compareBranches(c.Expect, repo)...)
	return append(p, compareFiles(c.Expect.Files, repo)...)
}

// compareBranches reads what the run left on the branches, the remote's
// and the clone's, and the message of the remote's tips.
func compareBranches(e expectSpec, repo string) []string {
	var p []string
	for branch, files := range e.Pushed {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no file, said below
		for path, text := range files {
			out, err := caseGit(repo, "show", "origin/"+branch+":"+path).Output()
			if err != nil || !strings.Contains(string(out), text) {
				p = append(p, fmt.Sprintf("origin's %s does not hold %q in %s", branch, text, path))
			}
		}
	}
	for branch, files := range e.Branches {
		for path, text := range files {
			out, err := caseGit(repo, "show", "refs/heads/"+branch+":"+path).Output()
			if err != nil || !strings.Contains(string(out), text) {
				p = append(p, fmt.Sprintf("the local branch %s does not hold %q in %s", branch, text, path))
			}
		}
	}
	for branch, text := range e.PushedMsg {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no message, said below
		out, err := caseGit(repo, "log", "-1", "--format=%B", "origin/"+branch).Output()
		if err != nil || !strings.Contains(string(out), text) {
			p = append(p, fmt.Sprintf("the tip of origin's %s does not say %q in its message: %s", branch, text, out))
		}
	}
	return p
}

func compare(c *caseFile, r *result, repo string) []string {
	var p []string
	e := c.Expect
	if e.Status != "" && e.Status != r.Status {
		p = append(p, fmt.Sprintf("status = %s, want %s (findings: %v)", r.Status, e.Status, r.Findings))
	}
	for _, want := range e.Findings {
		found := false
		for _, f := range r.Findings {
			if f.Rule == want.Rule && (want.Level == "" || levelOf(f.Level, r.Status) == want.Level) && strings.Contains(f.Where, want.Where) &&
				strings.Contains(f.Message, want.Message) && strings.Contains(f.Fix, want.Fix) {
				found = true
			}
		}
		if !found {
			p = append(p, fmt.Sprintf("missing finding %+v (got %+v)", want, r.Findings))
		}
	}
	if len(e.AgainFindings) > 0 || e.AgainStatus != "" {
		a := r.again
		switch {
		case a == nil:
			p = append(p, "again-status and again-findings read the second run of then: again: there is none")
		case e.AgainStatus != "" && e.AgainStatus != a.Status:
			p = append(p, fmt.Sprintf("the second run's status = %s, want %s (its findings: %v)", a.Status, e.AgainStatus, a.Findings))
		}
		for _, want := range e.AgainFindings {
			if a == nil {
				break // said once above
			}
			found := false
			for _, f := range a.Findings {
				if f.Rule == want.Rule && (want.Level == "" || levelOf(f.Level, a.Status) == want.Level) && strings.Contains(f.Where, want.Where) &&
					strings.Contains(f.Message, want.Message) && strings.Contains(f.Fix, want.Fix) {
					found = true
				}
			}
			if !found {
				p = append(p, fmt.Sprintf("the second run lacks the finding %+v (its findings: %+v)", want, a.Findings))
			}
		}
	}
	for _, want := range e.Checks {
		found := false
		for _, ch := range r.Checks {
			if ch.Rule == want.Rule && (want.Level == "" || ch.Level == want.Level) && strings.Contains(ch.Where, want.Where) &&
				strings.Contains(ch.Message, want.Message) && strings.Contains(ch.Fix, want.Fix) {
				found = true
			}
		}
		if !found {
			p = append(p, fmt.Sprintf("missing check %+v (got %+v)", want, r.Checks))
		}
	}
	for _, bad := range e.NoChecks {
		for _, ch := range r.Checks {
			if ch.Rule == bad.Rule {
				p = append(p, fmt.Sprintf("unexpected check %+v", ch))
			}
		}
	}
	for _, bad := range e.NoFindings {
		for _, f := range r.Findings {
			if f.Rule == bad.Rule && f.Where == bad.Where && (bad.Level == "" || levelOf(f.Level, r.Status) == bad.Level) &&
				strings.Contains(f.Message, bad.Message) && strings.Contains(f.Fix, bad.Fix) {
				p = append(p, fmt.Sprintf("finding %+v should not be there: %s", bad, f.Message))
			}
		}
	}
	if e.AgentCalls != nil && *e.AgentCalls != r.AgentCalls {
		p = append(p, fmt.Sprintf("agent calls = %d, want %d", r.AgentCalls, *e.AgentCalls))
	}
	if e.Calls != nil {
		if len(r.Calls) != len(e.Calls) {
			p = append(p, fmt.Sprintf("calls = %v, want %v", r.Calls, e.Calls))
		} else {
			for i, want := range e.Calls {
				for k, v := range want {
					if fmt.Sprint(r.Calls[i][k]) != v {
						p = append(p, fmt.Sprintf("call %d: %s = %v, want %s", i+1, k, r.Calls[i][k], v))
					}
				}
			}
		}
	}
	if e.Applied != nil && fmt.Sprint(e.Applied) != fmt.Sprint(r.Applied) {
		p = append(p, fmt.Sprintf("applied = %v, want %v", r.Applied, e.Applied))
	}
	if e.Steps != nil {
		var got []string
		for _, s := range r.Steps {
			got = append(got, s.Name)
		}
		if fmt.Sprint(got) != fmt.Sprint(e.Steps) {
			p = append(p, fmt.Sprintf("steps = %v, want %v", got, e.Steps))
		}
	}
	if e.Refused != nil && fmt.Sprint(e.Refused) != fmt.Sprint(r.Refused) {
		p = append(p, fmt.Sprintf("refused = %v, want %v", r.Refused, e.Refused))
	}
	p = append(p, compareBranches(e, repo)...)
	for branch, files := range e.PushedModes {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no file, said below
		for path, mode := range files {
			out, err := caseGit(repo, "ls-tree", "origin/"+branch, "--", path).Output()
			if got, _, _ := strings.Cut(string(out), " "); err != nil || got != mode {
				p = append(p, fmt.Sprintf("origin's %s holds %s at mode %q, want %s", branch, path, got, mode))
			}
		}
	}
	for branch, files := range e.PushedLacks {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no branch, said below
		if caseGit(repo, "rev-parse", "-q", "--verify", "origin/"+branch).Run() != nil {
			p = append(p, fmt.Sprintf("origin has no branch %s", branch))
			continue
		}
		for path, text := range files {
			if out, err := caseGit(repo, "show", "origin/"+branch+":"+path).Output(); err == nil && strings.Contains(string(out), text) {
				p = append(p, fmt.Sprintf("origin's %s holds %q in %s", branch, text, path))
			}
		}
	}
	for branch, texts := range e.LogLacks {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no log, said below
		out, err := caseGit(repo, "log", "--format=%B", "origin/main..origin/"+branch).Output()
		if err != nil {
			p = append(p, fmt.Sprintf("origin's %s past main cannot be read: %v", branch, err))
			continue
		}
		for _, t := range texts {
			if strings.Contains(string(out), t) {
				p = append(p, fmt.Sprintf("a commit of origin's %s past main says %q:\n%s", branch, t, out))
			}
		}
	}
	for branch, texts := range e.PushedLog {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves the log empty, said below
		out, _ := caseGit(repo, "log", "--reverse", "--format=%s", "--name-only", "origin/main..origin/"+branch).Output()
		rest := string(out)
		for _, t := range texts {
			i := strings.Index(rest, t)
			if i < 0 {
				p = append(p, fmt.Sprintf("origin's %s does not hold %q, in this order, past main:\n%s", branch, t, out))
				break
			}
			rest = rest[i+len(t):]
		}
	}
	for branch, base := range e.OnTop {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no branch on top, said below
		if caseGit(repo, "merge-base", "--is-ancestor", "origin/"+base, "origin/"+branch).Run() != nil {
			p = append(p, fmt.Sprintf("origin's %s is not on top of origin's %s", branch, base))
		}
	}
	for branch, want := range e.Signed {
		_ = caseGit(repo, "fetch", "-q", "origin").Run() // a fetch that fails leaves no tip to read, said below
		if want {
			if out, err := caseGit(repo, "verify-commit", "origin/"+branch).CombinedOutput(); err != nil {
				p = append(p, fmt.Sprintf("the tip of origin's %s carries no signature git verifies: %s", branch, out))
			}
		} else if out, _ := caseGit(repo, "log", "-1", "--format=%G?", "origin/"+branch).Output(); strings.TrimSpace(string(out)) != "N" {
			p = append(p, fmt.Sprintf("the tip of origin's %s is signed (%s), want no signature", branch, strings.TrimSpace(string(out))))
		}
	}
	if e.RefusedKept > 0 {
		kept, _ := filepath.Glob(filepath.Join(repo, ".git", "workline", "runs", "*", "out", "refused-*.yaml"))
		if len(kept) != e.RefusedKept {
			p = append(p, fmt.Sprintf("%d refused answers kept, want %d", len(kept), e.RefusedKept))
		}
	}
	if e.CallsKept > 0 {
		n := 0
		files, _ := filepath.Glob(filepath.Join(repo, ".git", "workline", "runs", "*", "out", "calls.jsonl"))
		for _, f := range files {
			data, _ := os.ReadFile(f)
			n += strings.Count(string(data), "\n")
		}
		if n != e.CallsKept {
			p = append(p, fmt.Sprintf("%d agent calls kept, want %d", n, e.CallsKept))
		}
	}
	for name, want := range e.RunFiles {
		found, _ := filepath.Glob(filepath.Join(repo, ".git", "workline", "runs", "*", filepath.FromSlash(name)))
		if len(found) == 0 {
			p = append(p, fmt.Sprintf("no run folder keeps %s", name))
			continue
		}
		for _, text := range want.Contains {
			held := false
			for _, f := range found {
				data, _ := os.ReadFile(f)
				held = held || strings.Contains(string(data), text)
			}
			if !held {
				p = append(p, fmt.Sprintf("%s does not hold %q", name, text))
			}
		}
		for _, text := range want.NotContains {
			for _, f := range found {
				if data, _ := os.ReadFile(f); strings.Contains(string(data), text) {
					p = append(p, fmt.Sprintf("%s holds %q", name, text))
				}
			}
		}
		for _, f := range found {
			if fi, err := os.Stat(f); want.MaxBytes > 0 && err == nil && fi.Size() > int64(want.MaxBytes) {
				p = append(p, fmt.Sprintf("%s is %d bytes, over %d", name, fi.Size(), want.MaxBytes))
			}
		}
	}
	if m := e.Moment; m != nil {
		switch got := r.Moment; {
		case got == nil:
			p = append(p, fmt.Sprintf("no moment in the result, want %+v", *m))
		case m.Name != "" && got.Name != m.Name, m.Budget != nil && got.Budget != *m.Budget,
			m.Over != nil && got.Over != *m.Over, m.Step != "" && got.Step != m.Step:
			p = append(p, fmt.Sprintf("moment = %+v, want %+v (budget %v, over %v)", *got, *m, deref(m.Budget), deref(m.Over)))
		}
		// Every step that ran says its seconds, and the line its own.
		if r.Seconds == nil {
			p = append(p, "the result says no seconds")
		}
		for _, s := range r.Steps {
			if s.Seconds == nil {
				p = append(p, fmt.Sprintf("step %s says no seconds", s.Name))
			}
		}
	}
	if e.Summary != "" && !strings.Contains(r.Summary, e.Summary) {
		p = append(p, fmt.Sprintf("summary %q does not hold %q", r.Summary, e.Summary))
	}
	p = append(p, mapped("coverage", e.Coverage, r.Coverage.Items)...)
	p = append(p, mapped("not-covered", e.NotCovered, r.Coverage.NotCovered)...)
	for _, text := range e.Notes {
		if !strings.Contains(strings.Join(r.Notes, "\n"), text) {
			p = append(p, fmt.Sprintf("no note holds %q (notes: %q)", text, r.Notes))
		}
	}
	return append(p, compareFiles(e.Files, repo)...)
}

// compareFiles says how the files the case names differ from what it
// wants of them, each path from the repository.
func compareFiles(files map[string]fileWant, repo string) []string {
	var p []string
	for path, want := range files {
		data, err := os.ReadFile(filepath.Join(repo, path))
		if want.Exists != nil && *want.Exists != (err == nil) {
			p = append(p, fmt.Sprintf("%s exists = %v, want %v", path, err == nil, *want.Exists))
		}
		for _, text := range want.Contains {
			if !strings.Contains(string(data), text) {
				p = append(p, fmt.Sprintf("%s does not contain %q", path, text))
			}
		}
		for _, text := range want.Lacks {
			if strings.Contains(string(data), text) {
				p = append(p, fmt.Sprintf("%s contains %q", path, text))
			}
		}
	}
	return p
}

// linkRoles makes dir a folder of roles: a link to each role of each source.
func linkRoles(dir string, sources ...string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, src := range sources {
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			abs, _ := filepath.Abs(filepath.Join(src, e.Name()))
			if err := os.Symlink(abs, filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// build creates a fixture repository in dir and runs the case's setup in it.
func build(dir, fixture string, setup, env []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	script, _ := filepath.Abs(filepath.Join("fixtures", "repos", fixture+".sh"))
	steps := append([]string{"sh " + script}, setup...)
	for _, s := range steps {
		cmd := exec.Command("sh", "-c", s)
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("fixture %s: %q failed: %v\n%s", fixture, s, err, out)
		}
	}
	return nil
}

// lookup is the value a variable has in env, the last one set winning.
func lookup(env []string, name string) string {
	v := ""
	for _, kv := range env {
		if k, val, ok := strings.Cut(kv, "="); ok && k == name {
			v = val
		}
	}
	return v
}

// hermeticEnv keeps the machine's git config and hooks out of the tests,
// the CI the suite may run in, and workline's own variables set where
// go test runs (WORKLINE_AI, WORKLINE_ROLES...): a case sets them itself.
func hermeticEnv() []string {
	fixtures, _ := filepath.Abs("fixtures")
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "CI" && name != "GITHUB_ACTIONS" && name != "GITLAB_CI" && !strings.HasPrefix(name, "WORKLINE_") {
			env = append(env, kv)
		}
	}
	return append(env, "FIXTURES="+fixtures, // for a cmd: agent's script
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GIT_AUTHOR_DATE=2026-01-03T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-03T00:00:00Z",
	)
}

// caseGit is git run in repo by the runner itself, as a case's engine runs
// it: the machine's git config, hooks and home left out (hermeticEnv).
func caseGit(repo string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Env = gitEnv
	return cmd
}

// testMachine is machineEnv for a test of the package run beside the cases:
// a machine of its own under work, clipped so that each append to it is
// a slice of its own.
func testMachine(t *testing.T, work string) []string {
	t.Helper()
	env, err := machineEnv(work)
	if err != nil {
		t.Fatal(err)
	}
	return slices.Clip(env)
}

// gitWith is git run with env, a test's own machine (testMachine).
func gitWith(env []string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Env = env
	return cmd
}

// machineEnv is hermeticEnv with a machine of the case's own, under work:
// its home, caches, data and temporary folder, and its config folder,
// work/config, which a case makes when it needs one: the user's own lists
// and defaults are not the case's. What a case's engine, agent or tools
// write there (an extracted role, a lock file, a facet), no other case
// reads, so the cases run side by side; the Go caches stay the machine's
// (toolCaches).
func machineEnv(work string) ([]string, error) {
	root := filepath.Join(work, ".machine")
	env := hermeticEnv()
	for _, d := range []struct{ name, dir string }{
		{"HOME", "home"}, {"XDG_CACHE_HOME", "cache"}, {"XDG_DATA_HOME", "data"},
		{"XDG_STATE_HOME", "state"}, {"TMPDIR", "tmp"},
	} {
		dir := filepath.Join(root, d.dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		env = append(env, d.name+"="+dir)
	}
	env = append(env, "XDG_CONFIG_HOME="+filepath.Join(work, "config"))
	return append(env, toolCaches...), nil
}

// readToolCaches reads where the machine's Go and golangci-lint keep their
// caches, as go test found them.
func readToolCaches() ([]string, error) {
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
	if err != nil {
		return nil, err
	}
	vals := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(vals) != 3 {
		return nil, fmt.Errorf("go env printed %q", out)
	}
	caches := []string{"GOCACHE=" + vals[0], "GOMODCACHE=" + vals[1], "GOPATH=" + vals[2]}
	lint := os.Getenv("GOLANGCI_LINT_CACHE")
	if lint == "" {
		if c, err := os.UserCacheDir(); err == nil {
			lint = filepath.Join(c, "golangci-lint")
		}
	}
	if lint != "" {
		caches = append(caches, "GOLANGCI_LINT_CACHE="+lint)
	}
	return caches, nil
}

// redIssue is what a red case names: its open issue, or its draft.
var redIssue = regexp.MustCompile(`^(#[1-9][0-9]*|draft: [a-z0-9-]+)$`)

// inCI says the suite runs in CI, where a red naming a draft fails: a
// draft lives on a branch until its issue is opened, never on a pushed
// head, so never on main.
func inCI() bool { return os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") == "true" }

// pushedBeforeApplied is a push landing before a judged run is applied
// (#375): `pushed`, the same run judged again on the new head, both
// applied, the first first; `judged-twice` judges both before applying,
// `applied-between` applies the first before the second judges. With
// apply-from, each --head is the head its run judged; with gatesAgain,
// the gates' job runs on the new head before the second judges. The
// result is the last apply's; the calls, both judges'; the findings, all
// four's (docs/spec/conformance/cases.md).
func pushedBeforeApplied(c *caseFile, engineBin string, args, env []string, repo, forgeSpec string, first result, gatesAgain func() []string) (result, []string) {
	exe := func(dir string, cmdArgs ...string) (result, []string) {
		cmd := exec.Command(engineBin, cmdArgs...)
		cmd.Dir, cmd.Env = dir, env
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		_ = cmd.Run()
		var r result
		if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
			return r, []string{fmt.Sprintf("workline %s printed no result: %v\n%s", cmdArgs[0], err, stderr.String())}
		}
		return r, nil
	}
	git := func(gitArgs ...string) (string, []string) {
		out, err := caseGit(repo, gitArgs...).CombinedOutput()
		if err != nil {
			return "", []string{fmt.Sprintf("git %s: %v: %s", strings.Join(gitArgs, " "), err, out)}
		}
		return strings.TrimSpace(string(out)), nil
	}
	apply := func(r result, head string) (result, []string) {
		dirs := r.Pending
		if len(dirs) == 0 && r.RunDir != "" {
			dirs = []string{r.RunDir}
		}
		if len(dirs) == 0 {
			return r, []string{"a judging run reported no run folder to apply"}
		}
		applyArgs := append(append([]string{"apply"}, dirs...), "--json")
		if a := c.Run.ApplyFrom; a != nil {
			if a.Base != "" {
				if _, p := git("checkout", "-q", "--detach", a.Base); p != nil {
					return r, p
				}
			}
			applyArgs = append(applyArgs, "--from-merge-request", fmt.Sprint(a.MergeRequest), "--head", head, "--forge", forgeSpec)
		}
		return exe(repo, applyArgs...)
	}
	heads := make([]string, 2)
	var p []string
	if heads[0], p = git("rev-parse", "HEAD"); p != nil {
		return first, p
	}
	for _, s := range c.Run.Pushed {
		cmd := exec.Command("sh", "-c", s)
		cmd.Dir, cmd.Env = repo, env
		if out, err := cmd.CombinedOutput(); err != nil {
			return first, []string{fmt.Sprintf("pushed: %q failed: %v\n%s", s, err, out)}
		}
	}
	if heads[1], p = git("rev-parse", "HEAD"); p != nil {
		return first, p
	}
	judge := func() (result, []string) {
		if _, p := git("checkout", "-q", "--detach", heads[1]); p != nil {
			return result{}, p
		}
		if gatesAgain != nil {
			if p := gatesAgain(); len(p) > 0 {
				return result{}, p
			}
		}
		return exe(repo, args...)
	}
	var second, applied1, applied2 result
	if c.Run.Then == "applied-out-of-order" {
		// The second push's pipeline, a later one (GitLab's pipeline id),
		// applied first: GitLab picks either waiting apply (#598).
		env = append(slices.Clone(env), "CI_PIPELINE_ID=102")
		if second, p = judge(); p != nil {
			return first, p
		}
		if applied2, p = apply(second, heads[1]); p != nil {
			return first, p
		}
		if applied1, p = apply(first, heads[0]); p != nil {
			return first, p
		}
		out := applied1
		out.AgentCalls = first.AgentCalls + second.AgentCalls
		out.Calls = append(slices.Clone(first.Calls), second.Calls...)
		out.Findings = slices.Concat(first.Findings, second.Findings, applied2.Findings, applied1.Findings)
		return out, nil
	}
	if c.Run.Then == "judged-twice" {
		if second, p = judge(); p != nil {
			return first, p
		}
		if applied1, p = apply(first, heads[0]); p != nil {
			return first, p
		}
	} else {
		if applied1, p = apply(first, heads[0]); p != nil {
			return first, p
		}
		if second, p = judge(); p != nil {
			return first, p
		}
	}
	if applied2, p = apply(second, heads[1]); p != nil {
		return first, p
	}
	out := applied2
	out.AgentCalls = first.AgentCalls + second.AgentCalls
	out.Calls = append(slices.Clone(first.Calls), second.Calls...)
	out.Findings = slices.Concat(first.Findings, applied1.Findings, second.Findings, applied2.Findings)
	return out, nil
}

// editForge makes a person's edits to the simulated forge between two runs
// (between): each item listed, by kind and id, takes the fields given.
// poisoned changes the runs' folders as a merge request's own run could
// have (run.yaml's keys, proposals added), checks the base out, and gives
// the runs as listed and the options `apply --from-merge-request` takes.
func poisoned(a *applyFrom, dirs []string, repo, forgeSpec string, machine []string) (listed, args []string, problems []string) {
	for _, d := range dirs {
		if len(a.Run) > 0 {
			file := filepath.Join(d, "out", "run.yaml")
			var st map[string]any
			data, err := os.ReadFile(file)
			if err == nil {
				err = yaml.Unmarshal(data, &st)
			}
			if err != nil {
				return nil, nil, []string{"apply-from: " + err.Error()}
			}
			maps.Copy(st, a.Run)
			data, _ = yaml.Marshal(st)
			os.WriteFile(file, data, 0o644)
		}
		if len(a.Intents) > 0 {
			file := filepath.Join(d, "out", "intentions.yaml")
			var in []map[string]any
			if data, err := os.ReadFile(file); err == nil {
				yaml.Unmarshal(data, &in)
			}
			data, _ := yaml.Marshal(append(in, a.Intents...))
			os.WriteFile(file, data, 0o644)
		}
	}
	listed = dirs
	if a.Listed != "" {
		listed = []string{a.Listed}
	}
	for _, s := range a.Setup {
		cmd := exec.Command("sh", "-c", s)
		cmd.Dir, cmd.Env = repo, machine
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, nil, []string{fmt.Sprintf("apply-from: %q failed: %v\n%s", s, err, out)}
		}
	}
	if a.Base != "" {
		if out, err := caseGit(repo, "checkout", "-q", "--detach", a.Base).CombinedOutput(); err != nil {
			return nil, nil, []string{fmt.Sprintf("apply-from: %s not checked out: %s", a.Base, out)}
		}
	}
	if a.MergeRequest == 0 { // a line's result applied as its own job does, no merge request's
		return listed, nil, nil
	}
	head, err := caseGit(repo, "rev-parse", "origin/"+a.Head).Output()
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("apply-from: no branch %s on origin", a.Head)}
	}
	return listed, []string{"--from-merge-request", fmt.Sprint(a.MergeRequest), "--head", strings.TrimSpace(string(head)), "--forge", forgeSpec}, nil
}

func editForge(file string, edits map[string]any) error {
	if len(edits) == 0 {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("between: no forge to edit: %v", err)
	}
	var forge map[string]any
	if err := json.Unmarshal(data, &forge); err != nil {
		return fmt.Errorf("between: the forge does not read: %v", err)
	}
	for kind, items := range edits {
		list, _ := items.([]any)
		have, _ := forge[kind].([]any)
		for _, e := range list {
			edit, _ := e.(map[string]any)
			found := false
			for _, h := range have {
				if item, _ := h.(map[string]any); item != nil && fmt.Sprint(item["id"]) == fmt.Sprint(edit["id"]) {
					for k, v := range edit {
						item[k] = v
					}
					found = true
				}
			}
			if !found {
				return fmt.Errorf("between: no %s with id %v", kind, edit["id"])
			}
		}
	}
	if data, err = json.Marshal(forge); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

// compareStatuses checks the statuses the simulated forge holds: the last
// of each name on each commit, the commits revisions of the repository.
func compareStatuses(want []statusWant, file, repo string) []string {
	if len(want) == 0 {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return []string{err.Error()}
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		return []string{err.Error()}
	}
	commit := func(rev string) string {
		out, _ := caseGit(repo, "rev-parse", "--verify", "-q", rev+"^{commit}").Output()
		return strings.TrimSpace(string(out))
	}
	var p []string
	for _, w := range want {
		var last *forge.FakeStatus
		for i := range s.Statuses {
			if st := &s.Statuses[i]; st.Name == w.Name && commit(st.Commit) == commit(w.Commit) {
				last = st
			}
		}
		switch {
		case w.Absent && last != nil:
			p = append(p, fmt.Sprintf("forge: status %s on %s is there (%+v), want none", w.Name, w.Commit, *last))
		case w.Absent:
		case last == nil:
			p = append(p, fmt.Sprintf("forge: no status %s on %s", w.Name, w.Commit))
		case w.State != "" && last.State != w.State, w.By != "" && last.By != w.By, !strings.Contains(last.Description, w.Description):
			p = append(p, fmt.Sprintf("forge: status %s on %s is %+v, want %+v", w.Name, w.Commit, *last, w))
		}
	}
	return p
}

// compareCheckRuns checks the checks the simulated forge holds: the last of
// each name on each commit, the commits revisions of the repository.
func compareCheckRuns(want []checkRunWant, file, repo string) []string {
	if len(want) == 0 {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return []string{err.Error()}
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		return []string{err.Error()}
	}
	commit := func(rev string) string {
		out, _ := caseGit(repo, "rev-parse", "--verify", "-q", rev+"^{commit}").Output()
		return strings.TrimSpace(string(out))
	}
	var p []string
	for _, w := range want {
		var last *forge.FakeCheck
		for i := range s.Checks {
			if ch := &s.Checks[i]; ch.Name == w.Name && commit(ch.Commit) == commit(w.Commit) {
				last = ch
			}
		}
		switch {
		case w.Absent && last != nil:
			p = append(p, fmt.Sprintf("forge: check %s on %s is there (%+v), want none", w.Name, w.Commit, *last))
			continue
		case w.Absent:
			continue
		case last == nil:
			p = append(p, fmt.Sprintf("forge: no check %s on %s (checks: %+v)", w.Name, w.Commit, s.Checks))
			continue
		}
		if w.Title != "" && last.Title != w.Title {
			p = append(p, fmt.Sprintf("forge: check %s on %s is titled %q, want %q", w.Name, w.Commit, last.Title, w.Title))
		}
		if w.Count != nil && len(last.Annotations) != *w.Count {
			p = append(p, fmt.Sprintf("forge: check %s on %s holds %d annotations, want %d", w.Name, w.Commit, len(last.Annotations), *w.Count))
		}
		for _, a := range w.Annotations {
			found := false
			for _, g := range last.Annotations {
				found = found || g.Path == a.Path && (a.Line == 0 || g.Line == a.Line) && (a.Level == "" || g.Level == a.Level) && strings.Contains(g.Message, a.Contains)
			}
			if !found {
				p = append(p, fmt.Sprintf("forge: check %s on %s has no annotation %+v (got %+v)", w.Name, w.Commit, a, last.Annotations))
			}
		}
	}
	return p
}

// compareForge checks the simulated forge's state: each item listed, by
// id, holds what itemWant says of it; `absent: true`, no item with that id.
func compareForge(want *forgeWant, file string) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		return []string{"no forge state to check: " + err.Error()}
	}
	var got map[string][]map[string]any
	json.Unmarshal(data, &got)
	// The times each item's comments were listed, kept beside the state
	// by the fake forge (#804).
	if reads, err := os.ReadFile(file + forge.ReadsSuffix); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(reads)), "\n") {
			kind, num, _ := strings.Cut(line, " #")
			for _, g := range got[map[string]string{"issue": "issues", "merge-request": "merge-requests"}[kind]] {
				if fmt.Sprint(g["id"]) == num {
					n, _ := g["comments-read"].(int)
					g["comments-read"] = n + 1
				}
			}
		}
	}
	var p []string
	for _, kind := range []struct {
		name  string
		items []itemWant
	}{{"issues", want.Issues}, {"merge-requests", want.MergeRequests}, {"labels", want.Labels}} {
		for _, wm := range kind.items {
			p = append(p, compareItem(kind.name, wm, got[kind.name])...)
		}
	}
	var ms forge.FakeState
	if err := json.Unmarshal(data, &ms); err != nil && (want.Milestones != nil || want.ClosedMilestones != nil) {
		p = append(p, "the forge's milestones could not be read: "+err.Error())
	}
	for _, m := range []struct {
		name       string
		want, have *[]string
	}{{"open milestones", want.Milestones, &ms.Milestones}, {"closed milestones", want.ClosedMilestones, &ms.ClosedMilestones}} {
		if m.want != nil && strings.Join(*m.want, "\x00") != strings.Join(*m.have, "\x00") {
			p = append(p, fmt.Sprintf("%s: got %q, want %q", m.name, *m.have, *m.want))
		}
	}
	return p
}

// compareItem checks one item of the forge against what is wanted of it.
func compareItem(kind string, wm itemWant, got []map[string]any) []string {
	var p []string
	var found map[string]any
	for _, g := range got {
		if fmt.Sprint(g["id"]) == fmt.Sprint(wm.ID) {
			found = g
		}
	}
	if wm.Absent {
		if found != nil {
			p = append(p, fmt.Sprintf("forge: %s %v exists, want none", kind, wm.ID))
		}
		return p
	}
	if found == nil {
		return append(p, fmt.Sprintf("forge: no %s with id %v", kind, wm.ID))
	}
	body := fmt.Sprint(found["body"])
	for _, t := range wm.BodyContains {
		if !strings.Contains(body, t) {
			p = append(p, fmt.Sprintf("forge: %s %v body = %q, want it to hold %q", kind, wm.ID, found["body"], t))
		}
	}
	for _, t := range wm.BodyLacks {
		if strings.Contains(body, t) {
			p = append(p, fmt.Sprintf("forge: %s %v body = %q, want it without %q", kind, wm.ID, found["body"], t))
		}
	}
	if wm.Closed != nil && (found["closed"] == true) != *wm.Closed {
		p = append(p, fmt.Sprintf("forge: %s %v closed = %v, want %v", kind, wm.ID, found["closed"] == true, *wm.Closed))
	}
	if wm.AutoMerge != nil && (found["auto-merge"] == true) != *wm.AutoMerge {
		p = append(p, fmt.Sprintf("forge: %s %v auto-merge = %v, want %v", kind, wm.ID, found["auto-merge"] == true, *wm.AutoMerge))
	}
	if wm.Draft != nil && (found["draft"] == true) != *wm.Draft {
		p = append(p, fmt.Sprintf("forge: %s %v draft = %v, want %v", kind, wm.ID, found["draft"] == true, *wm.Draft))
	}
	if wm.Merged != nil && (found["merged"] == true) != *wm.Merged {
		p = append(p, fmt.Sprintf("forge: %s %v merged = %v, want %v", kind, wm.ID, found["merged"] == true, *wm.Merged))
	}
	if found["parent"] == nil {
		found["parent"] = 0 // not a sub-issue
	}
	if found["rank"] == nil {
		found["rank"] = 0 // a label not ranked
	}
	if found["weight"] == nil {
		found["weight"] = -1 // no weight
	}
	fields := []struct {
		key  string
		want any
	}{{"branch", given(wm.Branch)}, {"base", given(wm.Base)}, {"title", given(wm.Title)},
		{"reason", given(wm.Reason)}, {"milestone", given(wm.Milestone)}, {"parent", given(wm.Parent)}, {"rank", given(wm.Rank)},
		{"weight", given(wm.Weight)}}
	for _, f := range fields {
		if f.want != nil && fmt.Sprint(found[f.key]) != fmt.Sprint(f.want) {
			p = append(p, fmt.Sprintf("forge: %s %v %s = %v, want %v", kind, wm.ID, f.key, found[f.key], f.want))
		}
	}
	comments, _ := found["comments"].([]any)
	if wm.Comments != nil && len(comments) != *wm.Comments {
		p = append(p, fmt.Sprintf("forge: %s %v has %d comments, want %d", kind, wm.ID, len(comments), *wm.Comments))
	}
	if posted, _ := found["posted"].(float64); wm.Posted != nil && int(posted) != *wm.Posted {
		p = append(p, fmt.Sprintf("forge: %s %v posted %d comments, want %d", kind, wm.ID, int(posted), *wm.Posted))
	}
	if read, _ := found["comments-read"].(int); wm.CommentsRead != nil && read != *wm.CommentsRead {
		p = append(p, fmt.Sprintf("forge: %s %v's comments were listed %d times, want %d", kind, wm.ID, read, *wm.CommentsRead))
	}
	if edits, _ := found["edits"].([]any); wm.Edits != nil && len(edits) != *wm.Edits {
		p = append(p, fmt.Sprintf("forge: %s %v's body was rewritten %d times, want %d", kind, wm.ID, len(edits), *wm.Edits))
	}
	held := func(text string) bool {
		for _, c := range comments {
			if strings.Contains(fmt.Sprint(c), text) {
				return true
			}
		}
		return false
	}
	for _, t := range wm.CommentContains {
		if !held(t) {
			p = append(p, fmt.Sprintf("forge: no comment on %s %v holds %q (comments: %v)", kind, wm.ID, t, comments))
		}
	}
	for _, t := range wm.CommentLacks {
		if held(t) {
			p = append(p, fmt.Sprintf("forge: a comment on %s %v holds %q", kind, wm.ID, t))
		}
	}
	if wm.BlockedBy != nil {
		gb, _ := found["blocked-by"].([]any)
		if fmt.Sprint(gb) != fmt.Sprint(*wm.BlockedBy) {
			p = append(p, fmt.Sprintf("forge: %s %v blocked-by = %v, want %v", kind, wm.ID, gb, *wm.BlockedBy))
		}
	}
	if wm.Labels != nil {
		gl, _ := found["labels"].([]any)
		if fmt.Sprint(gl) != fmt.Sprint(*wm.Labels) {
			p = append(p, fmt.Sprintf("forge: %s %v labels = %v, want %v", kind, wm.ID, gl, *wm.Labels))
		}
	}
	if wm.Fields != nil {
		gf, _ := found["fields"].(map[string]any)
		if gf == nil {
			gf = map[string]any{}
		}
		if fmt.Sprint(gf) != fmt.Sprint(wm.Fields) {
			p = append(p, fmt.Sprintf("forge: %s %v fields = %v, want %v", kind, wm.ID, gf, wm.Fields))
		}
	}
	if wm.Reactions != nil {
		gr, _ := found["reactions"].(map[string]any)
		if gr == nil {
			gr = map[string]any{}
		}
		if fmt.Sprint(gr) != fmt.Sprint(wm.Reactions) {
			p = append(p, fmt.Sprintf("forge: %s %v reactions = %v, want %v", kind, wm.ID, gr, wm.Reactions))
		}
	}
	if wm.Threads != nil {
		p = append(p, compareThreads(fmt.Sprintf("%s %v", kind, wm.ID), *wm.Threads, found["threads"])...)
	}
	return p
}

// compareThreads checks a merge request's comments on lines, in the order
// posted: exactly as many as wanted, each on its path and line, holding
// what it should and not what it should not, resolved or not when said.
func compareThreads(item string, want []threadWant, got any) []string {
	have, _ := got.([]any)
	if len(have) != len(want) {
		return []string{fmt.Sprintf("forge: %s has %d threads, want %d (threads: %v)", item, len(have), len(want), have)}
	}
	var p []string
	for i, w := range want {
		g, _ := have[i].(map[string]any)
		if w.Path != "" && fmt.Sprint(g["path"]) != w.Path {
			p = append(p, fmt.Sprintf("forge: %s thread %d path = %v, want %s", item, i+1, g["path"], w.Path))
		}
		if w.Line != 0 && fmt.Sprint(g["line"]) != fmt.Sprint(w.Line) {
			p = append(p, fmt.Sprintf("forge: %s thread %d line = %v, want %d", item, i+1, g["line"], w.Line))
		}
		if w.Resolved != nil && (g["resolved"] == true) != *w.Resolved {
			p = append(p, fmt.Sprintf("forge: %s thread %d resolved = %v, want %v", item, i+1, g["resolved"] == true, *w.Resolved))
		}
		replies, _ := g["replies"].([]any)
		if w.Replies != nil && len(replies) != *w.Replies {
			p = append(p, fmt.Sprintf("forge: %s thread %d has %d replies, want %d: %v", item, i+1, len(replies), *w.Replies, replies))
		}
		all := fmt.Sprint(replies)
		for _, t := range w.RepliesContain {
			if !strings.Contains(all, t) {
				p = append(p, fmt.Sprintf("forge: %s thread %d's replies do not hold %q: %q", item, i+1, t, all))
			}
		}
		body := fmt.Sprint(g["body"])
		for _, t := range w.Contains {
			if !strings.Contains(body, t) {
				p = append(p, fmt.Sprintf("forge: %s thread %d does not hold %q: %q", item, i+1, t, body))
			}
		}
		for _, t := range w.Lacks {
			if strings.Contains(body, t) {
				p = append(p, fmt.Sprintf("forge: %s thread %d holds %q: %q", item, i+1, t, body))
			}
		}
	}
	return p
}

// given is a field's value when the case gives it, nil when it does not.
func given[T any](v *T) any {
	if v == nil {
		return nil
	}
	return *v
}

// levelOf is a finding's level as docs/spec/role-outcome.md reads it: one
// that says none blocks in a run that did not pass.
func levelOf(level, status string) string {
	if level == "" && status != "pass" {
		return "block"
	}
	return level
}

// compareSummaryFile checks the --summary file holds each text, in order.
func compareSummaryFile(want []string, file string) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		return []string{fmt.Sprintf("no summary file: %v", err)}
	}
	rest := string(data)
	for _, w := range want {
		i := strings.Index(rest, w)
		if i < 0 {
			return []string{fmt.Sprintf("the summary file does not hold %q after what came before:\n%s", w, data)}
		}
		rest = rest[i+len(w):]
	}
	return nil
}

// summaryOnce says which texts the summary file does not hold exactly once.
func summaryOnce(texts []string, file string) []string {
	if len(texts) == 0 {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return []string{fmt.Sprintf("no summary file: %v", err)}
	}
	var p []string
	for _, t := range texts {
		if n := strings.Count(string(data), t); n != 1 {
			p = append(p, fmt.Sprintf("the summary file holds %q %d times, want once:\n%s", t, n, data))
		}
	}
	return p
}

// stdoutLacks says which texts were printed on stdout that must not be.
func stdoutLacks(texts []string, stdout string) []string {
	var p []string
	for _, text := range texts {
		if strings.Contains(stdout, text) {
			p = append(p, fmt.Sprintf("stdout holds %q:\n%s", text, stdout))
		}
	}
	return p
}

// summaryLacks says which texts the summary file holds that it must not.
func summaryLacks(texts []string, file string) []string {
	if len(texts) == 0 {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return []string{fmt.Sprintf("no summary file: %v", err)}
	}
	var p []string
	for _, t := range texts {
		if strings.Contains(string(data), t) {
			p = append(p, fmt.Sprintf("the summary file holds %q:\n%s", t, data))
		}
	}
	return p
}

func deref[T any](v *T) any {
	if v == nil {
		return nil
	}
	return *v
}

// compareReports checks the SARIF and Code Quality files a run wrote.
func compareReports(c *caseFile, sarifFile, cqFile string) []string {
	var p []string
	var sarif struct {
		Version string `json:"version"`
		Runs    []struct {
			Results []struct {
				RuleID    string `json:"ruleId"`
				Level     string `json:"level"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
				PartialFingerprints map[string]string `json:"partialFingerprints"`
			} `json:"results"`
		} `json:"runs"`
	}
	var cq []struct {
		CheckName   string `json:"check_name"`
		Severity    string `json:"severity"`
		Fingerprint string `json:"fingerprint"`
		Location    struct {
			Path  string `json:"path"`
			Lines struct {
				Begin int `json:"begin"`
			} `json:"lines"`
		} `json:"location"`
	}
	for file, into := range map[string]any{sarifFile: &sarif, cqFile: &cq} {
		data, err := os.ReadFile(file)
		if err == nil {
			err = json.Unmarshal(data, into)
		}
		if err != nil {
			return []string{fmt.Sprintf("%s: %v", filepath.Base(file), err)}
		}
	}
	if sarif.Version != "2.1.0" || len(sarif.Runs) != 1 {
		p = append(p, fmt.Sprintf("SARIF version %q with %d runs, want 2.1.0 with one run", sarif.Version, len(sarif.Runs)))
		return p
	}
	var got, gotCQ []map[string]any
	uris := map[string]bool{}
	for _, r := range sarif.Runs[0].Results {
		if len(r.Locations) != 1 || len(r.PartialFingerprints) == 0 {
			p = append(p, fmt.Sprintf("SARIF result %s has %d locations and %d fingerprints, want one and some", r.RuleID, len(r.Locations), len(r.PartialFingerprints)))
			continue
		}
		l := r.Locations[0].PhysicalLocation
		uris[l.ArtifactLocation.URI] = true
		got = append(got, map[string]any{"rule": r.RuleID, "uri": l.ArtifactLocation.URI, "line": l.Region.StartLine, "level": r.Level})
	}
	for _, i := range cq {
		if i.Fingerprint == "" {
			p = append(p, "a Code Quality issue has no fingerprint")
		}
		uris[i.Location.Path] = true
		gotCQ = append(gotCQ, map[string]any{"check_name": i.CheckName, "path": i.Location.Path, "line": i.Location.Lines.Begin, "severity": i.Severity})
	}
	has := func(list []map[string]any, want map[string]any) bool {
		for _, g := range list {
			ok := true
			for k, v := range want {
				ok = ok && fmt.Sprint(g[k]) == fmt.Sprint(v)
			}
			if ok {
				return true
			}
		}
		return false
	}
	for _, w := range c.Expect.SARIF {
		if !has(got, w) {
			p = append(p, fmt.Sprintf("SARIF lacks %v (got %v)", w, got))
		}
	}
	for _, w := range c.Expect.CodeQuality {
		if !has(gotCQ, w) {
			p = append(p, fmt.Sprintf("Code Quality lacks %v (got %v)", w, gotCQ))
		}
	}
	for _, rule := range c.Expect.SARIFLacks {
		for _, g := range got {
			if g["rule"] == rule {
				p = append(p, fmt.Sprintf("SARIF holds %v, and should not", g))
			}
		}
	}
	for _, w := range c.Expect.LeftOut {
		if uris[w] {
			p = append(p, fmt.Sprintf("%s is in a report, and should be left out", w))
		}
	}
	return p
}

// inRepo runs commands in the repository, as a person between two runs, on
// the case's machine (machineEnv).
func inRepo(repo string, machine, commands []string) []string {
	for _, s := range commands {
		cmd := exec.Command("sh", "-c", s)
		cmd.Dir, cmd.Env = repo, machine
		if out, err := cmd.CombinedOutput(); err != nil {
			return []string{fmt.Sprintf("%q failed: %v\n%s", s, err, out)}
		}
	}
	return nil
}

// fingerprintsKept says which fingerprints of the first Code Quality
// report the second lacks: a finding that only moved keeps its own.
func fingerprintsKept(first, second string) []string {
	read := func(file string) (map[string]bool, error) {
		var issues []struct {
			Fingerprint string `json:"fingerprint"`
		}
		data, err := os.ReadFile(file)
		if err == nil {
			err = json.Unmarshal(data, &issues)
		}
		prints := map[string]bool{}
		for _, i := range issues {
			prints[i.Fingerprint] = true
		}
		return prints, err
	}
	a, err := read(first)
	if err != nil {
		return []string{"code-quality-kept: the first report: " + err.Error()}
	}
	b, err := read(second)
	if err != nil {
		return []string{"code-quality-kept: the second report: " + err.Error()}
	}
	if len(a) == 0 {
		return []string{"code-quality-kept: the first report holds no issue"}
	}
	var p []string
	for f := range a {
		if !b[f] {
			p = append(p, fmt.Sprintf("code-quality-kept: the second report lacks the fingerprint %s", f))
		}
	}
	return p
}

// mapped says which wanted entries of an import's map no entry matches:
// each key equal, but words and why, which an entry need only hold.
func mapped(name string, want []map[string]string, got []map[string]any) []string {
	var p []string
	for _, w := range want {
		found := false
		for _, g := range got {
			ok := true
			for k, v := range w {
				have := fmt.Sprint(g[k])
				if k == "words" || k == "why" {
					ok = ok && strings.Contains(have, v)
				} else {
					ok = ok && have == v
				}
			}
			found = found || ok
		}
		if !found {
			p = append(p, fmt.Sprintf("%s: no entry %v (got %v)", name, w, got))
		}
	}
	return p
}

// texts is a text, or a list of them: what a run file holds, or does not.
type texts []string

func (t *texts) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*t = texts{n.Value}
		return nil
	}
	var l []string
	if err := n.Decode(&l); err != nil {
		return err
	}
	*t = l
	return nil
}

// chainLine is the apply job's next step, as workline-develop.yml runs
// it (ADR-0059): the line asked, no agent, whether the issue is due;
// due, its run judged (args) and its result applied (`apply --line`),
// up to n times. last is the first apply's result: the chained judges'
// agent calls and every run's findings are added to the last apply's.
func chainLine(n int, args, judgeEnv, applyEnv []string, repo, work string, last result) (result, []string) {
	run := func(env, args []string) ([]byte, string) {
		cmd := exec.Command(engineBin, args...)
		cmd.Dir, cmd.Env = repo, env
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		_ = cmd.Run()
		return out.Bytes(), errb.String()
	}
	for range n {
		out, stderr := run(judgeEnv, append(slices.Clone(args), "--input", "reconcile=list"))
		var asked struct {
			Due []int `json:"due"`
		}
		if err := json.Unmarshal(out, &asked); err != nil {
			return last, []string{fmt.Sprintf("chain: the line asked printed no result: %v\n%s", err, stderr)}
		}
		if len(asked.Due) == 0 {
			break
		}
		out, stderr = run(judgeEnv, args)
		var judged result
		if err := json.Unmarshal(out, &judged); err != nil {
			return last, []string{fmt.Sprintf("chain: the chained run printed no result: %v\n%s", err, stderr)}
		}
		lineFile := filepath.Join(work, "line-chained.json")
		if err := os.WriteFile(lineFile, out, 0o644); err != nil {
			return last, []string{err.Error()}
		}
		out, stderr = run(applyEnv, []string{"apply", "--line", lineFile, "--json"})
		var applied result
		if err := json.Unmarshal(out, &applied); err != nil {
			return last, []string{fmt.Sprintf("chain: the chained apply printed no result: %v\n%s", err, stderr)}
		}
		applied.AgentCalls = last.AgentCalls + judged.AgentCalls
		applied.Calls = append(append(last.Calls, judged.Calls...), applied.Calls...)
		applied.Findings = append(append(last.Findings, judged.Findings...), applied.Findings...)
		last = applied
	}
	return last, nil
}
