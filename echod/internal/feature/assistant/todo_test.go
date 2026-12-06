package assistant

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/glance"
)

// The day's tasks are read out by what is left to do first, with whose they are.
func TestTasksText(t *testing.T) {
	got := tasksText([]glance.Task{
		{Title: "Tidy the room", State: glance.StateWaiting, Person: "Person B"},
		{Title: "Empty the\ndishwasher", State: glance.StateOpen},
		{Title: "Feed the cat", State: glance.StateDone},
	})
	want := "still to do: Empty the dishwasher. waiting for approval: Tidy the room (Person B). done: Feed the cat"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if tasksText(nil) != "no tasks" {
		t.Error("no tasks said something")
	}
}
