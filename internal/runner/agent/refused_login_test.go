package agent

import (
	"errors"
	"fmt"
	"testing"
)

// A login refused is kept, in the words the providers use; any other
// failure, or an error not ErrUnavailable, is not. The first is kept,
// until Forget.
func TestRefuse(t *testing.T) {
	defer Forget()
	for msg, want := range map[string]bool{
		"claude failed: Failed to authenticate. API Error: 401 Invalid bearer token":   true,
		"the command failed: api error: 401":                                           true,
		`the command failed: {"type":"error","error":{"type":"authentication_error"}}`: true,
		"claude failed: API Error: 4010 Something":                                     false,
		"claude failed: API Error: 529 Overloaded":                                     false,
		"claude failed: API Error: 403 Forbidden":                                      false,
		"quota": false,
	} {
		Forget()
		err := fmt.Errorf("%w: %s", ErrUnavailable, msg)
		Refuse(err)
		if got := Refused() != nil; got != want {
			t.Errorf("Refuse(%q): kept %v, want %v", msg, got, want)
		}
	}
	Forget()
	Refuse(errors.New("API Error: 401 Invalid bearer token"))
	if Refused() != nil {
		t.Error("an error not ErrUnavailable kept as a login refused")
	}
	first := fmt.Errorf("%w: API Error: 401 first", ErrUnavailable)
	Refuse(first)
	Refuse(fmt.Errorf("%w: API Error: 401 second", ErrUnavailable))
	if Refused() != first {
		t.Errorf("Refused() = %v, want the first", Refused())
	}
	Forget()
	if Refused() != nil {
		t.Errorf("Refused() = %v after Forget, want nil", Refused())
	}
}
