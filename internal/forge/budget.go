package forge

import (
	"errors"
	"net/http"
	"strconv"
	"time"
)

// Budget is what the token has left of the forge's API budget, on the
// resource nearest spent: GitHub's REST calls (core) or its GraphQL
// points (graphql), each counted by the hour (#804).
type Budget struct {
	Resource  string    `json:"resource"`
	Remaining int       `json:"remaining"`
	Limit     int       `json:"limit"`
	Reset     time.Time `json:"reset"`
}

// Low says whether less than a tenth of the budget is left: a run of
// the line that started then would likely stop half-way on the rate.
func (b Budget) Low() bool { return b.Limit > 0 && b.Remaining*10 < b.Limit }

// HoldUnder is the share of the budget, in percent, under which the line
// spares the token's calls for issue work (#2460): the tick holds its
// heavy timed jobs, and a reconcile starts fewer steps (Dose).
const HoldUnder = 30

// Held says whether less than HoldUnder percent of the budget is left.
func (b Budget) Held() bool { return b.Limit > 0 && b.Remaining*100 < b.Limit*HoldUnder }

// Resets says when the quota resets, "the quota resets at …", or that
// the forge said no reset time (a GitLab answer without RateLimit-Reset)
// rather than a time of 1970.
func (b Budget) Resets() string {
	if b.Reset.IsZero() {
		return "the forge said no reset time"
	}
	return "the quota resets at " + b.Reset.UTC().Format("2006-01-02 15:04 UTC")
}

// Share is the percent of the budget left; 100 when none is said.
func (b Budget) Share() int {
	if b.Limit <= 0 {
		return 100
	}
	return b.Remaining * 100 / b.Limit
}

// Dose is how many of n steps a run starts on this budget (#2460): all of
// them at HoldUnder percent left and over; under it, in proportion to
// what is left, at least one, so the urgent step first still starts.
func (b Budget) Dose(n int) int {
	if !b.Held() || n <= 1 {
		return n
	}
	return max(1, n*b.Remaining*100/(b.Limit*HoldUnder))
}

// Budgeted is a forge that says the token's API budget at no cost to it:
// GitHub's rate_limit, which counts against no limit
// (docs/spec/routing.md, the API budget); GitLab, which has no such call, the RateLimit-*
// headers of its last answer (gitlabBudget).
type Budgeted interface {
	Budget() (Budget, error)
}

// nearest is the resource with the least share left.
func nearest(all []Budget) (Budget, bool) {
	var low Budget
	found := false
	for _, b := range all {
		if b.Limit <= 0 {
			continue
		}
		if !found || b.Remaining*low.Limit < low.Remaining*b.Limit {
			low, found = b, true
		}
	}
	return low, found
}

// Budget reads GitHub's rate_limit: the token's REST and GraphQL budgets,
// the one nearest spent returned.
func (g *github) Budget() (Budget, error) {
	out, err := g.api("rate_limit", "--jq", ".resources | to_entries[] | select(.key == \"core\" or .key == \"graphql\") | {resource: .key, remaining: .value.remaining, limit: .value.limit, reset: .value.reset}")
	if err != nil {
		return Budget{}, err
	}
	found, err := lines[struct {
		Resource  string `json:"resource"`
		Remaining int    `json:"remaining"`
		Limit     int    `json:"limit"`
		Reset     int64  `json:"reset"`
	}](out)
	if err != nil {
		return Budget{}, err
	}
	var all []Budget
	for _, f := range found {
		all = append(all, Budget{Resource: f.Resource, Remaining: f.Remaining, Limit: f.Limit, Reset: time.Unix(f.Reset, 0)})
	}
	b, _ := nearest(all)
	return b, nil
}

// errNoBudgetSaid: GitLab said no RateLimit-* headers yet, none answered
// or an instance whose limits are off.
var errNoBudgetSaid = errors.New("GitLab said no RateLimit-* headers in its answers")

// Budget is what GitLab's last answer said in its RateLimit-* headers
// (RateLimit-Limit, -Remaining, -Reset): GitLab has no call saying it
// free, so a read of the forge must come first. The reconcile's reads of
// the issues do (its dose, line.doseBudget); a tick makes none before its
// hold, GitLab having no runs read, so the tick's hold is not built for
// GitLab (docs/tick.md#the-hold).
func (g *gitlab) Budget() (Budget, error) {
	if g.budget == nil {
		return Budget{}, errNoBudgetSaid
	}
	return *g.budget, nil
}

// gitlabBudget reads an answer's RateLimit-* headers; ok false when it has
// none, or not numbers.
func gitlabBudget(h http.Header) (Budget, bool) {
	limit, err1 := strconv.Atoi(h.Get("RateLimit-Limit"))
	left, err2 := strconv.Atoi(h.Get("RateLimit-Remaining"))
	if err1 != nil || err2 != nil || limit <= 0 {
		return Budget{}, false
	}
	b := Budget{Resource: "api", Remaining: left, Limit: limit}
	if reset, err := strconv.ParseInt(h.Get("RateLimit-Reset"), 10, 64); err == nil {
		b.Reset = time.Unix(reset, 0)
	}
	return b, true
}

// FakeBudget is the simulated forge's API budget: its reset ResetIn
// seconds after it is read.
type FakeBudget struct {
	Resource  string `json:"resource,omitempty"`
	Remaining int    `json:"remaining"`
	Limit     int    `json:"limit"`
	ResetIn   int    `json:"reset-in,omitempty"`
}

// Budget says the simulated forge's budget, when its file sets one; none
// set, a budget that is never low.
func (f *Fake) Budget() (Budget, error) {
	s, err := f.load()
	if err != nil {
		return Budget{}, err
	}
	if s.Budget == nil {
		return Budget{}, nil
	}
	r := s.Budget.Resource
	if r == "" {
		r = "core"
	}
	return Budget{Resource: r, Remaining: s.Budget.Remaining, Limit: s.Budget.Limit,
		Reset: time.Now().Add(time.Duration(s.Budget.ResetIn) * time.Second)}, nil
}
