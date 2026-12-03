package backlog

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

func noteIDs(notes []forge.Note) []string {
	var got []string
	for _, n := range notes {
		got = append(got, n.ID)
	}
	return got
}

// Given three comments read, the last one recorded, When the person
// deletes two of them, the last included, and writes two new ones, Then
// the product owner reads both new comments.
func TestUnheardTwoDeletedTwoNew(t *testing.T) {
	is := forge.Issue{ID: 9, Author: "ann"}
	three := 3
	st := &State{Heard: &three, HeardLast: "103"}
	notes := []forge.Note{
		{ID: "101", Body: "First answer.", Author: "ann", Insider: true},
		{ID: "104", Body: "New one.", Author: "ann", Insider: true},
		{ID: "105", Body: "New two.", Author: "ann", Insider: true},
	}
	if got := noteIDs(Unheard(st, notes, is)); !slices.Equal(got, []string{"104", "105"}) {
		t.Errorf("unheard %v, want [104 105]", got)
	}
	if got := HeardIn(st, Counted(notes, is)); got != 1 {
		t.Errorf("HeardIn = %d, want 1", got)
	}
}

// Given three comments read, When the person deletes the last one and
// writes one new comment, Then the product owner reads that comment once.
func TestUnheardOneDeletedOneNew(t *testing.T) {
	is := forge.Issue{ID: 9, Author: "ann"}
	three := 3
	st := &State{Heard: &three, HeardLast: "103"}
	notes := []forge.Note{
		{ID: "101", Body: "First answer.", Author: "ann", Insider: true},
		{ID: "102", Body: "Second answer.", Author: "ann", Insider: true},
		{ID: "104", Body: "New one.", Author: "ann", Insider: true},
	}
	if got := noteIDs(Unheard(st, notes, is)); !slices.Equal(got, []string{"104"}) {
		t.Errorf("unheard %v, want [104]", got)
	}
}
