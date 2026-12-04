package testmark

import (
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A thread a person opened quoting a marker's name is a person's
// (#2669); the same body by workline's own account is not.
func TestPersonsThreadQuotingAMarker(t *testing.T) {
	quote := "Send it back: drop the `<!-- workline:verdict -->` line."
	wrote := func(n forge.Note) bool { return n.Author == "workline-bot" }
	thread := func(author string) forge.Thread {
		return forge.Thread{Comments: []forge.Note{{Body: quote, Author: author, Insider: true}}}
	}
	if !PersonsThread(thread("dana"), wrote) {
		t.Error("a person's thread quoting a marker is not a person's")
	}
	if PersonsThread(thread("workline-bot"), wrote) {
		t.Error("workline's own thread carrying a marker is a person's")
	}
	if PersonsThread(thread("dana"), AnyWriter) {
		t.Error("with AnyWriter, a marker is the engine's by its text, as before")
	}
}
