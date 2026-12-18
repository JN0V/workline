package main

import (
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
)

// A refused login, and only that, lets a commit go on
// Given a commit-msg line blocked-external,
// When its steps are read,
// Then the commit goes on only when a step says the agent's login was
// refused and every step that did not pass passed on its rules alone:
// blocked-external with no step (the forge out of reach) is not a
// refused login.
func TestLoginRefusedOnly(t *testing.T) {
	refused := states.Step{Name: "committer", Status: verdict.BlockedExternal, Result: &runner.Result{LoginRefused: true}}
	for _, c := range []struct {
		name string
		res  states.Result
		want bool
	}{
		{"the login refused, the rules passed", states.Result{Status: verdict.BlockedExternal, Steps: []states.Step{refused}}, true},
		{"no step", states.Result{Status: verdict.BlockedExternal}, false},
		{"another step blocked-external", states.Result{Status: verdict.BlockedExternal, Steps: []states.Step{refused,
			{Name: "gitleaks", Status: verdict.BlockedExternal, Result: &runner.Result{}}}}, false},
		{"passed steps alone", states.Result{Status: verdict.BlockedExternal, Steps: []states.Step{{Name: "committer", Status: verdict.Pass}}}, false},
		{"not blocked-external", states.Result{Status: verdict.Block, Steps: []states.Step{refused}}, false},
	} {
		if got := loginRefusedOnly(&c.res); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
