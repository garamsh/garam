package task

import "slices"

// ErrandState is where an errand stands: a task its assignee has a bot
// of their own do (ADR-0398). The empty state is a task with no errand.
type ErrandState string

// The states of an errand.
const (
	// ErrandWaiting is an errand the bot's PC has not taken.
	ErrandWaiting ErrandState = "waiting"
	// ErrandWorking is a bot at work.
	ErrandWorking ErrandState = "working"
	// ErrandAsking is a bot that asked its owner something, or handed
	// the task back.
	ErrandAsking ErrandState = "asking"
	// ErrandStopped is a run that failed, was cut off, or was waited
	// for too long.
	ErrandStopped ErrandState = "stopped"
	// ErrandOver is an errand let go of, or ended by the task going on.
	ErrandOver ErrandState = "over"
)

// ErrandStates are the states of an errand.
var ErrandStates = []ErrandState{
	ErrandWaiting, ErrandWorking, ErrandAsking, ErrandStopped, ErrandOver,
}

// Live reports whether the errand is still the task's: stopped is live,
// since it can be started again, and over is not.
func (e ErrandState) Live() bool {
	return slices.Contains(ErrandStates, e) && e != ErrandOver
}

// ownersTurn reports whether the errand waits on the assignee.
func (e ErrandState) ownersTurn() bool {
	return e == ErrandAsking || e == ErrandStopped
}

// underErrand reports whether the errand has a say in where the task
// stands. A task that is done has none, and one in review stands as the
// move left it unless the bot waits on the assignee.
func (t Task) underErrand(e ErrandState) bool {
	if !e.Live() || t.Assignee == "" || t.status() == StatusDone {
		return false
	}
	return t.status() != StatusReview || e.ownersTurn()
}

// ErrandStage is where the task stands for viewer with its errand in
// state e. While the bot waits for its PC or works, the task is being
// done; when it asks or has stopped, it is its assignee's turn. A bot's
// question moves nothing on the task, so whoever it waits on in review
// keeps their turn, and a task nobody has taken up is waiting and not
// delivered to others again. A bot's return leaves the errand neither
// asking nor stopped, which its keeper sees to.
func (t Task) ErrandStage(e ErrandState, viewer string) Stage {
	switch {
	case !t.underErrand(e):
		return t.StageFor(viewer)
	case !e.ownersTurn():
		return StageDoing
	case viewer == t.Assignee:
		return StageYours
	case t.status() == StatusPlanned:
		return StageWaiting
	default:
		return t.StageFor(viewer)
	}
}

// ErrandCalls is [Task.Calls] for a task with its errand in state e. A
// bot that waits on its owner counts even in a task they gave
// themselves, and so does an open question the assignee answers while
// the bot works.
func (t Task) ErrandCalls(e ErrandState, viewer string, asked bool) bool {
	if !t.underErrand(e) || viewer != t.Assignee {
		return t.Calls(viewer, asked)
	}
	return e.ownersTurn() || asked
}

// EndsErrand reports whether the change that left t as after ends its
// errand: the task went to someone else, or is done.
func (t Task) EndsErrand(after Task) bool {
	return t.Assignee != after.Assignee || after.status() == StatusDone
}

// EndsRun reports whether the change that left t as after stops the turn
// a bot who has on the task: the task is done or goes to someone else,
// which stops every turn on it, or who was a helper and is taken off.
// Deleting a task stops every turn too.
func (t Task) EndsRun(after Task, who string) bool {
	return t.Assignee != after.Assignee || after.status() == StatusDone ||
		t.Helps(who) && !after.Helps(who)
}
