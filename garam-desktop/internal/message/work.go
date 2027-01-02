package message

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// A work is what a bot does for one message, and a step one tool call of
// it (ADR-0417). A work is named by its message.

// WorkState says how a work stands.
type WorkState string

// The states of a work.
const (
	// WorkWaiting has not begun: its bot is busy, or cannot run it yet.
	WorkWaiting WorkState = "waiting"
	WorkRunning WorkState = "running"
	WorkDone    WorkState = "done"
	WorkFailed  WorkState = "failed"
	// WorkStopping is one the owner asked to stop that has not ended.
	WorkStopping WorkState = "stopping"
	// WorkStopped is one the owner stopped.
	WorkStopped WorkState = "stopped"
)

// Work is one work of a bot.
type Work struct {
	// Message is the message the bot does it for.
	Message string `json:"message"`
	Bot     string `json:"bot"`
	// Chat is the chat the message is in, empty for a message in none.
	Chat string `json:"chat,omitempty"`
	// Name is what the bot named it, empty for none, and Done and Total
	// how many of its parts are done of how many, where the bot said.
	Name string `json:"name"`
	// Asked is the start of what the owner's message says, and Woke what
	// a wake's line counts and names: what a screen of this PC calls a
	// work its bot did not name. Neither is sent off the PC (ADR-0513).
	Asked     string     `json:"asked,omitempty"`
	Woke      *Woke      `json:"woke,omitempty"`
	Done      *int       `json:"done,omitempty"`
	Total     *int       `json:"total,omitempty"`
	State     WorkState  `json:"state"`
	StartedAt *time.Time `json:"startedAt,omitempty"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	// NewsAt is when the bot's daemon last heard of anything the work
	// did, none where it says none.
	NewsAt *time.Time `json:"newsAt,omitempty"`
	// Steps counts every step the work had, those no longer kept among
	// them.
	Steps int `json:"steps"`
	// StopFailure is the code of why a stop kept for later was refused
	// once it was sent, empty for none.
	StopFailure string `json:"stopFailure,omitempty"`
}

// Step is one step of a work, in the words of the bot's daemon.
type Step struct {
	ID string `json:"id"`
	// Parent is the step of the subagent this one is of, empty for none.
	Parent string `json:"parent,omitempty"`
	Name   string `json:"name,omitempty"`
	Tool   string `json:"tool,omitempty"`
	// Server says the tool is a tool server's.
	Server  bool   `json:"server,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Label   string `json:"label,omitempty"`
	Title   string `json:"title,omitempty"`
	Subject string `json:"subject,omitempty"`
	Command string `json:"command,omitempty"`
	// State is running, done, failed or cancelled, and may be one this
	// hub does not know.
	State  string `json:"state"`
	Output string `json:"output,omitempty"`
	// OutputCut is the output's size before it was cut to its beginning
	// and end; with no Output, one that is no longer kept.
	OutputCut *Cut       `json:"outputCut,omitempty"`
	ExitCode  *int       `json:"exitCode,omitempty"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

// Cut says an output was cut: its bytes before, and where the part left
// out stood.
type Cut struct {
	Bytes int `json:"bytes"`
	At    int `json:"at"`
}

// StepChanges is what a bot's daemon answers of a work's steps.
type StepChanges struct {
	// Revision is what the daemon is asked after next.
	Revision int64
	// Total counts every step the work had.
	Total int
	// Steps are those that changed, in the order they started.
	Steps []Step
}

// outputKept is how long after a step ended its output is kept
// (ADR-0417 decision 3).
const outputKept = 7 * 24 * time.Hour

// The most steps a work keeps, and the most bytes of their outputs, as
// the bot's daemon keeps them (ADR-0417 decision 3).
const (
	MaxWorkSteps  = 200
	MaxWorkOutput = 256 << 10
)

// listedFor is how long an ended work stays in the lists of works
// (ADR-0417 decision 5).
const listedFor = time.Hour

var (
	// ErrNoStop is a stop asked of a daemon that stops no message.
	ErrNoStop = errorx.NewWithCode(errorx.KindFailedPrecondition, "message.stop_unsupported",
		"the daemon is older than release 0.41.0 and stops no message: update the daemon", nil)
	// ErrStopRefused is a stop the daemon does not take from this
	// account.
	ErrStopRefused = errorx.NewWithCode(errorx.KindPermissionDenied, "message.stop_refused",
		"this account may not stop this bot's work: ask the bot's owner on this PC", nil)
	// ErrEnded is a stop of a work that has ended.
	ErrEnded = errorx.NewWithCode(errorx.KindFailedPrecondition, "message.work_ended", "the work has ended", nil)
)

// NameWork implements Service.
func (s *service) NameWork(ctx context.Context, bot, task, name string, done, total *int) error {
	if _, err := s.inHand(ctx, bot, task, "name the work"); err != nil {
		return err
	}
	return s.repository.NameWork(ctx, task, name, done, total)
}

// Works implements Service.
func (s *service) Works(ctx context.Context) ([]Work, error) {
	works, err := s.repository.Works(ctx, s.now().Add(-listedFor))
	return s.withStopFailures(works), err
}

// ChatWorks implements Service.
func (s *service) ChatWorks(ctx context.Context, bot string) ([]Work, error) {
	works, err := s.repository.ChatWorks(ctx, bot)
	return s.withStopFailures(works), err
}

// WorksOf implements Service.
func (s *service) WorksOf(ctx context.Context, messages []string) ([]Work, error) {
	works, err := s.repository.WorksOf(ctx, messages)
	return s.withStopFailures(works), err
}

// withStopFailures says of each work why its kept stop was refused.
func (s *service) withStopFailures(works []Work) []Work {
	for i := range works {
		if code, ok := s.refused.Load(works[i].Message); ok {
			works[i].StopFailure, _ = code.(string)
		}
	}
	return works
}

// WorkBot implements Service.
func (s *service) WorkBot(ctx context.Context, id string) (string, error) {
	task, err := s.repository.Task(ctx, id)
	if err != nil {
		return "", err
	}
	return task.Bot, nil
}

// WorkSteps implements Service. A daemon that cannot be asked leaves the
// steps the hub holds.
func (s *service) WorkSteps(ctx context.Context, id string) ([]Step, error) {
	task, err := s.repository.Task(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.State == TaskGiven {
		if err := s.readSteps(ctx, task); err != nil && !errors.Is(err, ErrUnreachable) && !errors.Is(err, ErrGone) {
			return nil, err
		}
	}
	steps, err := s.repository.Steps(ctx, id)
	if err != nil {
		return nil, err
	}
	// An output past its time is not shown while the next pass has not
	// dropped it.
	before := s.now().Add(-outputKept)
	for i := range steps {
		if step := &steps[i]; step.EndedAt != nil && step.EndedAt.Before(before) && step.Output != "" {
			step.OutputCut, step.Output = &Cut{Bytes: size(*step)}, ""
		}
	}
	return slices.Clip(steps), nil
}

// size is the bytes of step's output before it was cut.
func size(step Step) int {
	if step.OutputCut != nil {
		return step.OutputCut.Bytes
	}
	return len(step.Output)
}

// readSteps keeps what changed of a given task's steps.
func (s *service) readSteps(ctx context.Context, task Task) error {
	id := task.Message.ID
	after, err := s.repository.Revision(ctx, id)
	if err != nil {
		return err
	}
	changes, err := s.bots.Steps(ctx, task.Lane, id, after)
	if err != nil || changes.Revision == after {
		return err
	}
	return s.repository.KeepSteps(ctx, id, changes)
}

// StopWork implements Service. It holds delivery to the bot, so that a
// task that waits is not given while it is stopped. A stop the daemon
// cannot be asked now is kept and sent once it can; one the daemon
// refuses is not kept.
func (s *service) StopWork(ctx context.Context, id string) (err error) {
	// Told after the bot's delivery is let go, since whoever is told may
	// decide on messages.
	defer func() {
		if err == nil && s.stopped != nil {
			err = s.stopped(ctx, id)
		}
	}()
	task, err := s.repository.Task(ctx, id)
	if err != nil {
		return err
	}
	defer s.holdLane(task)()
	if task, err = s.repository.Task(ctx, id); err != nil {
		return err
	}
	if task.State != TaskPending && task.State != TaskGiven {
		return ErrEnded
	}
	s.refused.Delete(id)
	// Recorded first: the task may end before the daemon has answered.
	if err := s.repository.AskStop(ctx, id, true); err != nil {
		return err
	}
	err = s.sendStop(ctx, task)
	if err == nil || errors.Is(err, ErrUnreachable) {
		return nil
	}
	return errors.Join(err, s.repository.AskStop(ctx, id, false))
}

// sendStop asks the daemon for the stop kept of task, which has not
// ended. A task that waits and that the daemon does not hold, or whose
// daemon stops none, ends here. One the daemon holds though giving it
// was not recorded is read as a given one until it has ended.
func (s *service) sendStop(ctx context.Context, task Task) error {
	id := task.Message.ID
	err := s.bots.Stop(ctx, task.Lane, id)
	if task.State == TaskPending {
		switch {
		case errors.Is(err, ErrGone), errors.Is(err, ErrNoStop):
			if err := s.repository.Ended(ctx, id, s.now()); err != nil {
				return err
			}
			_, err = s.repository.Finish(ctx, id, TaskDone, "", nil)
			return err
		case err == nil:
			err = s.repository.Given(ctx, id)
		}
	}
	if err != nil {
		return err
	}
	return s.repository.StopSent(ctx, id)
}

// stopOwed sends the stop of a task that the daemon has not heard. A lane
// held already is left to the next pass.
func (s *service) stopOwed(ctx context.Context, owed Task) error {
	release, held := s.tryHoldLane(owed)
	if !held {
		return nil
	}
	defer release()
	still, err := s.repository.StopsOwed(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(still, func(t Task) bool { return t.Message.ID == owed.Message.ID })
	if i < 0 {
		return nil
	}
	err = s.sendStop(ctx, still[i])
	switch {
	case errors.Is(err, ErrNoStop), errors.Is(err, ErrStopRefused):
		refusal := ErrStopRefused
		if errors.Is(err, ErrNoStop) {
			refusal = ErrNoStop
		}
		code, _, _ := errorx.CodeOf(refusal)
		s.refused.Store(owed.Message.ID, code)
		return errors.Join(err, s.repository.AskStop(ctx, owed.Message.ID, false))
	// A given task the daemon does not hold is failed by reading it.
	case errors.Is(err, ErrGone):
		return nil
	}
	return err
}
