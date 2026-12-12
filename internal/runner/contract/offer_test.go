package contract

import (
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/judgemark"
)

// refused says whether join panics.
func refused(join func()) (panicked bool) {
	defer func() { panicked = recover() != nil }()
	join()
	return false
}

// Review and Docs: one role offers each, every function set; none
// offered, the shipped registry's lookup is a programming error.
func TestReviewAndDocsAreOfferedOnceAndWhole(t *testing.T) {
	reviewed := func(string, string, string, string) (bool, error) { return true, nil }
	rules := func(string, string, string) ([]verdict.Finding, error) { return nil, nil }
	serve := func(string, string, string, []judgemark.Read, int, int) (string, int, []string) { return "", 0, nil }
	review := func() *Review { return &Review{ReviewedAll: reviewed, RulesOn: rules, ServeReads: serve} }
	coverage := func(string, []string) ([]string, []string, []string, error) { return nil, nil, nil, nil }
	unread := func(string, []string) (string, error) { return "", nil }
	r := NewRegistry()
	r.Join("reviews", Role{Review: review(), Docs: &Docs{Coverage: coverage, UnreadDocs: unread}})
	if v, n := r.Review(); v == nil || n != "reviews" {
		t.Errorf("Review = %v, %q", v, n)
	}
	if d, n := r.Docs(); d == nil || n != "reviews" {
		t.Errorf("Docs = %v, %q", d, n)
	}
	for what, join := range map[string]func(){
		"a second review":              func() { r.Join("two", Role{Review: review()}) },
		"a second docs":                func() { r.Join("three", Role{Docs: &Docs{Coverage: coverage, UnreadDocs: unread}}) },
		"a review missing ReviewedAll": func() { NewRegistry().Join("x", Role{Review: &Review{RulesOn: rules, ServeReads: serve}}) },
		"a review missing RulesOn":     func() { NewRegistry().Join("x", Role{Review: &Review{ReviewedAll: reviewed, ServeReads: serve}}) },
		"a review missing ServeReads":  func() { NewRegistry().Join("x", Role{Review: &Review{ReviewedAll: reviewed, RulesOn: rules}}) },
		"docs missing Coverage":        func() { NewRegistry().Join("x", Role{Docs: &Docs{UnreadDocs: unread}}) },
		"docs missing UnreadDocs":      func() { NewRegistry().Join("x", Role{Docs: &Docs{Coverage: coverage}}) },
		"a record missing Into": func() {
			NewRegistry().Join("x", Role{Record: &Record{Merge: func(b, _, _ string) string { return b }}})
		},
		"a record missing Merge": func() {
			NewRegistry().Join("x", Role{Record: &Record{Into: func(f, _, _, _ string) string { return f }}})
		},
	} {
		if !refused(join) {
			t.Errorf("%s is taken", what)
		}
	}
	restore := UseForTest(NewRegistry())
	defer restore()
	if !refused(func() { BuiltinReview() }) || !refused(func() { BuiltinDocs() }) {
		t.Error("none offered: the shipped lookup answers")
	}
}
