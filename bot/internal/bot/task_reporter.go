package bot

import (
	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// TaskReporter is told of a Bot's tasks, a task being one message handled: one TaskStarted as the
// message is taken, and one TaskEnded when it is done with. The driver calls it between its own steps,
// one call at a time, so neither may block.
type TaskReporter interface {
	// TaskStarted is told the task's summary: one line of at most maxSummary characters, holding no
	// part of the message's body (interface 12's ACT-3), and the message's identifier, empty where it
	// has none of MSG-1's form.
	TaskStarted(summary, message string)
	// TaskEnded is told how the task in hand ended, and the links the Bot's adapter reported for it,
	// which interface 2 has no event for yet.
	TaskEnded(outcome TaskOutcome, links []TaskLink)
	// TaskSettled tells again of the end last told, once its message's record holds it: one told while
	// its retry was asked said nothing of what the place does at a task's end.
	TaskSettled()
	// Item is told of an item of the task in hand, a worker or subagent its harness runs (interface 9's
	// ITEM-2): its identifier, a DNS label; its summary, which names the subagent and never its
	// prompt; its outcome, empty while it runs; and the tools it called so far, oldest first.
	Item(id, summary string, outcome TaskOutcome, steps []string)
	// Step is told of a step of the task in hand as it starts and as it ends, its secrets taken out
	// (bot ADR 0117 decisions 3 and 4).
	Step(step daemon.StepContent)
	// Output is told a running step's output as it stands.
	Output(step daemon.StepContent)
	// Heard is told of each event of the task in hand.
	Heard()
	// Usage is told what the harness of the task in hand said of its account's usage limits (interface 9's
	// USAGE-2).
	Usage(said agent.Usage)
}

// TaskOutcome is how a task ended, as interface 12's ACT-4 names it.
type TaskOutcome string

const (
	// TaskDone is a task the harness completed.
	TaskDone TaskOutcome = "done"
	// TaskFailed is a task the harness failed, or a message no task could be made of.
	TaskFailed TaskOutcome = "failed"
	// TaskCancelled is a task a stop, or the end of the bot's process, cut short.
	TaskCancelled TaskOutcome = "cancelled"
)

// TaskLink is one link a task's adapter reported.
type TaskLink struct {
	URL   string
	Title string
}

// noReports is the reporter of a bot given none.
type noReports struct{}

func (noReports) TaskStarted(string, string)                 {}
func (noReports) TaskEnded(TaskOutcome, []TaskLink)          {}
func (noReports) TaskSettled()                               {}
func (noReports) Item(string, string, TaskOutcome, []string) {}
func (noReports) Step(daemon.StepContent)                    {}
func (noReports) Output(daemon.StepContent)                  {}
func (noReports) Heard()                                     {}
func (noReports) Usage(agent.Usage)                          {}

func taskOutcome(outcome agent.Outcome) TaskOutcome {
	switch outcome {
	case agent.OutcomeCompleted:
		return TaskDone
	case agent.OutcomeStopped:
		return TaskCancelled
	default:
		return TaskFailed
	}
}

// maxSummary is the most characters a task's summary holds.
const maxSummary = 200

// summaryOf names m's task by who sent it, never by what it says. A source that names no sender, as
// the inbox does not, gives a bare "Message".
func summaryOf(m Message) string {
	summary := "Message"
	if turn, ok := m.Content.(Chat); ok {
		if sender := oneLine(turn.Sender, maxSummary); sender != "" {
			summary += " from " + sender
		}
	}
	return oneLine(summary, maxSummary)
}
