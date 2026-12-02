package tester

import "testing"

// test-gates holds environment variables' names (#2600): another is
// refused, setting-invalid; set only on a gated run, and in the key of
// its kept ids, a gated run naming other skips than one without.
func TestTestGatesSetting(t *testing.T) {
	s := Settings{Command: "true", Report: "junit.xml", Gates: []string{"A=1"}}
	if v := unset(s); v == nil || v.Findings[0].Rule != "setting-invalid" || v.Findings[0].Where != "test-gates" {
		t.Errorf("unset = %+v, want setting-invalid on test-gates", v)
	}
	s.Gates = []string{"WORKLINE_DOCS_TESTS"}
	if v := unset(s); v != nil {
		t.Errorf("unset = %+v, want none", v)
	}
	if env := s.gateEnv(); env != nil || s.keyed("go test") != "go test" {
		t.Errorf("not gated: env %v, key %q; want none and the command", env, s.keyed("go test"))
	}
	s.gated = true
	if env := s.gateEnv(); len(env) != 1 || env[0] != "WORKLINE_DOCS_TESTS=1" {
		t.Errorf("gated: env %v, want WORKLINE_DOCS_TESTS=1", env)
	}
	if k := s.keyed("go test"); k != "WORKLINE_DOCS_TESTS=1 go test" {
		t.Errorf("gated key %q", k)
	}
}
