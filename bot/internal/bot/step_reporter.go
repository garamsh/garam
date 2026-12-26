package bot

import (
	"encoding/json"
	"slices"
	"time"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

const (
	// outputEvery is the least between two reports of a running step's output (interface 9's STEPS-3).
	outputEvery = 2 * time.Second
	// newsEvery is the least between two reports that say only that the harness was heard of, well
	// within the time a client waits before it says there is no news.
	newsEvery = 30 * time.Second
	// maxQueuedSteps is the most reports of steps held while the place takes none.
	maxQueuedSteps = 8
)

// stepReports is what a member holds of the current task's steps. Its member's mu guards it.
type stepReports struct {
	// off is set once the place answered a report of steps 404, as a server of an earlier release does.
	off bool
	// watched is what the place last answered: somebody reads the task's steps.
	watched bool
	// waiting are the running steps whose output is not sent yet, oldest first.
	waiting []daemon.StepContent
	// last is when a report of steps was last queued, and timer sends what waits.
	last  time.Time
	timer *time.Timer
}

// reset drops what was held of a task's steps, for the next one.
func (s *stepReports) reset() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.waiting, s.watched, s.last = nil, false, time.Time{}
}

// Step queues the report of a step as it starts or ends (STEPS-1).
func (m *member) Step(step daemon.StepContent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.reportsStepsLocked() {
		return
	}
	if step.State != daemon.StepRunning {
		m.steps.waiting = slices.DeleteFunc(m.steps.waiting, func(s daemon.StepContent) bool { return s.ID == step.ID })
	}
	m.queueStepsLocked([]daemon.StepContent{step})
}

// Output holds a running step's output, which is sent once somebody reads the task's steps (STEPS-3).
func (m *member) Output(step daemon.StepContent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.reportsStepsLocked() {
		return
	}
	if i := slices.IndexFunc(m.steps.waiting, func(s daemon.StepContent) bool { return s.ID == step.ID }); i >= 0 {
		m.steps.waiting[i] = step
	} else {
		m.steps.waiting = append(m.steps.waiting, step)
	}
	m.sendWaitingLocked()
}

// Heard queues a report that says only that the task's harness was heard of, where none was queued
// for newsEvery.
func (m *member) Heard() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reportsStepsLocked() && time.Since(m.steps.last) >= newsEvery {
		m.queueStepsLocked(nil)
	}
}

// reportsStepsLocked reports whether the task in hand has steps a place takes: one of no message has
// none (STEPS-2). m.mu is held.
func (m *member) reportsStepsLocked() bool { return !m.steps.off && m.task != "" && m.message != "" }

// sendWaitingLocked queues the output that waits, at most once in outputEvery. While nobody reads it,
// it queues an empty report in its place, whose answer says when somebody does. m.mu is held.
func (m *member) sendWaitingLocked() {
	if len(m.steps.waiting) == 0 || m.steps.timer != nil {
		return
	}
	wait := outputEvery - time.Since(m.steps.last)
	if wait <= 0 {
		if m.steps.watched {
			waiting := m.steps.waiting
			m.steps.waiting = nil
			m.queueStepsLocked(waiting)
			return
		}
		m.queueStepsLocked(nil)
		wait = outputEvery
	}
	var timer *time.Timer
	timer = time.AfterFunc(wait, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		// A timer of a task that ended since sends nothing.
		if m.steps.timer != timer {
			return
		}
		m.steps.timer = nil
		m.sendWaitingLocked()
	})
	m.steps.timer = timer
}

// queueStepsLocked queues steps, into the report of the same task still queued last behind the one
// being sent where the two fit in one. m.mu is held.
func (m *member) queueStepsLocked(steps []daemon.StepContent) {
	m.steps.last = time.Now()
	next := taskReport{id: m.task, steps: &hosting.StepsReport{Steps: append([]daemon.StepContent{}, steps...)}}
	if last := len(m.tasks) - 1; last >= 1 && m.tasks[last].id == m.task && m.tasks[last].steps != nil {
		if both, ok := joinSteps(m.tasks[last].steps.Steps, steps); ok {
			next.steps.Steps = both
			m.tasks[last] = next
			signal(m.queued)
			return
		}
	}
	m.tasks = append(m.tasks, next)
	m.boundStepsLocked()
	signal(m.queued)
}

// boundStepsLocked drops the oldest queued report of steps past maxQueuedSteps, the one being sent aside: a
// place that answers again is told the newest, and ends the steps of a task that ended. m.mu is held.
func (m *member) boundStepsLocked() {
	held := 0
	for _, report := range m.tasks[1:] {
		if report.steps != nil {
			held++
		}
	}
	for i := 1; held > maxQueuedSteps && i < len(m.tasks); i++ {
		if m.tasks[i].steps != nil {
			m.tasks = slices.Delete(m.tasks, i, i+1)
			held--
			i--
		}
	}
}

// joinSteps is before with what after says of each step, where one report holds the two.
func joinSteps(before, after []daemon.StepContent) ([]daemon.StepContent, bool) {
	both := slices.Clone(before)
	for _, step := range after {
		i := slices.IndexFunc(both, func(s daemon.StepContent) bool { return s.ID == step.ID })
		if i < 0 {
			both = append(both, step)
			continue
		}
		// A report that names no output leaves the one the place holds (STEPS-1).
		if step.Output == "" && step.OutputCut == nil {
			step.Output, step.OutputCut = both[i].Output, both[i].OutputCut
		}
		both[i] = step
	}
	if len(both) > daemon.MaxMessageSteps {
		return nil, false
	}
	encoded, err := json.Marshal(hosting.StepsReport{Steps: both})
	return both, err == nil && len(encoded) <= hosting.MaxStepsBody
}
