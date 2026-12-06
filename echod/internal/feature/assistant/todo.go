package assistant

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/glance"
	"github.com/HuskerMinion/techo5/echod/internal/lib/llm"
)

// The day's tasks by voice, for the direct assistant: "what's still to do today". They are the app's
// (feature/app), from the glance file it publishes, so they are read, never changed: a task is ticked
// off in the app.

func todoTools() []tool {
	return []tool{
		{llm.Tool{Name: "tasks", Description: "The tasks for today or another day, from the family planner app on this device, and whether each is done.",
			Parameters: object(map[string]any{
				"date": str("The day, as YYYY-MM-DD. Default today."),
			})},
			func(a map[string]any) (string, error) {
				day := time.Now()
				if d := argString(a, "date"); d != "" {
					t, err := time.ParseInLocation("2006-01-02", d, time.Local)
					if err != nil {
						return "", fmt.Errorf("%q is not a date as YYYY-MM-DD", d)
					}
					day = t
				}
				tasks, ok := home.Get().Tasks(day)
				if !ok {
					return "", errors.New("the planner app has no tasks to show for that day")
				}
				return tasksText(tasks), nil
			}},
	}
}

// tasksText is a day's tasks as the assistant reads them: what is still to do, then what is waiting
// for approval and what is done.
func tasksText(tasks []glance.Task) string {
	var open, waiting, done []string
	for _, t := range tasks {
		title := glance.Title(t.Title)
		if t.Person != "" {
			title += " (" + t.Person + ")"
		}
		switch t.State {
		case glance.StateDone:
			done = append(done, title)
		case glance.StateWaiting:
			waiting = append(waiting, title)
		default:
			open = append(open, title)
		}
	}
	if len(tasks) == 0 {
		return "no tasks"
	}
	var s []string
	for _, part := range []struct {
		what  string
		items []string
	}{{"still to do", open}, {"waiting for approval", waiting}, {"done", done}} {
		if len(part.items) > 0 {
			s = append(s, part.what+": "+strings.Join(part.items, "; "))
		}
	}
	return strings.Join(s, ". ")
}
