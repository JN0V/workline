// Package doclink holds every link to workline's docs the binary prints,
// writes or posts: one table from a short key to a user page and its
// anchor, read at the binary's own release. A user reads the page of the
// version they run; a page moved on main breaks no link a release printed.
// Only user pages are here: no record (docs/adr/) nor spec (docs/spec/).
package doclink

import (
	"regexp"
	"slices"
)

// Key names one page, and the part of it, a message points to.
type Key string

// The pages a message points to.
const (
	Help              Key = "help"
	MainIssue         Key = "main-issue"
	DryRun            Key = "dry-run"
	MergeQueue        Key = "merge-queue"
	WaitBudgets       Key = "wait-budgets"
	Gates             Key = "gates"
	Wake              Key = "wake"
	MergePolicy       Key = "merge-policy"
	BehindBase        Key = "behind-base"
	NoBypass          Key = "no-bypass"
	NeverAlone        Key = "never-alone"
	Autonomy          Key = "autonomy"
	NoLevels          Key = "no-levels"
	Packs             Key = "packs"
	Languages         Key = "languages"
	GitHubWorkflows   Key = "github-workflows"
	PublicRepos       Key = "public-repositories"
	PullRequestTarget Key = "pull-request-target"
	GitLabVariables   Key = "gitlab-variables"
	GitLabHook        Key = "gitlab-hook"
	GitLabBounds      Key = "gitlab-bounds"
	Bounds            Key = "bounds"
	TesterSettings    Key = "tester-settings"
	ReviewerSettings  Key = "reviewer-settings"
)

// pages maps each key to its page, from the repository's root, with its
// anchor: a heading of the page, as the forge spells it.
var pages = map[Key]string{
	Help:              "docs/usage.md",
	MainIssue:         "docs/main-issue.md",
	DryRun:            "docs/release.md#with-each-gardening-a-dry-run",
	MergeQueue:        "docs/engine/merge-policy.md#merge-queue",
	WaitBudgets:       "docs/config.md#routing-budgets",
	Gates:             "docs/gates-in-ci.md",
	Wake:              "docs/wake-issue.md",
	MergePolicy:       "docs/engine/merge-policy.md",
	BehindBase:        "docs/engine/merge-policy.md#behind-its-base",
	NoBypass:          "docs/engine/merge-policy.md#nobody-bypasses-main",
	NeverAlone:        "docs/engine/merge-policy.md#what-never-merges-alone",
	Autonomy:          "docs/autonomy.md#what-each-level-changes",
	NoLevels:          "docs/autonomy.md#roles-with-no-levels",
	Packs:             "docs/packs.md",
	Languages:         "docs/languages.md#the-gate-check-to-add",
	GitHubWorkflows:   "docs/ci-github.md#the-pull-requests-workflows",
	PublicRepos:       "docs/ci-github.md#public-repositories-and-pull_request_target",
	PullRequestTarget: "docs/github/pull-request-target.md",
	GitLabVariables:   "docs/ci-gitlab.md#2-the-variables",
	GitLabHook:        "docs/gitlab-trigger.md#a-label-or-a-comment-with-gitlab-alone",
	GitLabBounds:      "docs/gitlab/bounds.md",
	Bounds:            "roles/developer/docs/bounds.md",
	TesterSettings:    "roles/tester/README.md#settings",
	ReviewerSettings:  "roles/reviewer/README.md#settings",
}

// roles are the shipped roles with a page of their own, their README.
var roles = []string{"auditor", "committer", "developer", "documentalist", "inspector", "product-owner", "reviewer", "tester"}

// Version is the release this binary is, set by main before any command
// runs: a release's tag (v1.2.0), else what Go recorded, or nothing.
var Version string

// repo is where workline's docs are read.
const repo = "https://github.com/JN0V/workline/blob/"

// tag is a release's own tag, a pre-release's too (v1.2.0, v1.2.0-rc.1);
// a module's pseudo-version, a snapshot or a dirty build is none.
var tag = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$`)

// File is a file of workline's repository, from its root, read at the
// release a version names: its tag, or main for a build that is none.
// It is the one rule a link to workline's repository is read by.
func File(version, path string) string {
	ref := "main"
	if tag.MatchString(version) {
		ref = version
	}
	return repo + ref + "/" + path
}

// URL is the page a key names, at the binary's release. A key the table
// does not hold gives the help page: a message never names a dead link.
func URL(k Key) string {
	p, ok := pages[k]
	if !ok {
		p = pages[Help]
	}
	return File(Version, p)
}

// Role is the page of a shipped role, at the binary's release; "" for a
// role workline does not ship (a project's own) or one with no page.
func Role(name string) string {
	if !slices.Contains(roles, name) {
		return ""
	}
	return File(Version, "roles/"+name+"/README.md")
}
