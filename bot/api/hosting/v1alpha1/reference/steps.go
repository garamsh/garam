package reference

import (
	"errors"
	"net/http"
	"slices"
	"time"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	v1alpha1 "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// messageSteps is one message's steps as the place keeps them from its host's reports (STEPS-2), and
// until when a read of them keeps the task watched (STEPS-3).
type messageSteps struct {
	revision int64
	total    int
	steps    []daemon.Step
	// dropped names the steps no longer kept, so a later report of one does not count it again.
	dropped []string
	watched time.Time
}

// take merges one step of a report: an ended step changes no more, and an output a report names none of
// stands.
func (m *messageSteps) take(in daemon.StepContent, at time.Time) {
	daemon.MarkStepDirections(&in)
	i := slices.IndexFunc(m.steps, func(s daemon.Step) bool { return s.ID == in.ID })
	switch {
	case i < 0 && slices.Contains(m.dropped, in.ID):
		return
	case i < 0:
		m.total++
		m.steps = append(m.steps, daemon.Step{StepContent: in, StartedAt: at})
		i = len(m.steps) - 1
	case m.steps[i].State != daemon.StepRunning:
		return
	default:
		if in.Output == "" && in.OutputCut == nil {
			in.Output, in.OutputCut = m.steps[i].Output, m.steps[i].OutputCut
		}
		m.steps[i].StepContent = in
	}
	if in.State != daemon.StepRunning {
		m.steps[i].EndedAt = &at
	}
	m.revision++
	m.steps = daemon.BoundSteps(m.steps,
		func(s *daemon.Step) *daemon.Step { return s },
		func(*daemon.Step) {},
		func(s *daemon.Step) { m.dropped = append(m.dropped, s.ID) })
}

// cancel cancels the steps a task left running (STEPS-2).
func (m *messageSteps) cancel(at time.Time) {
	for i := range m.steps {
		if m.steps[i].State == daemon.StepRunning {
			m.steps[i].State, m.steps[i].EndedAt = daemon.StepCancelled, &at
			m.revision++
		}
	}
}

// stepsOf answers the steps of a bot's message, made where none are held. The caller holds mu.
func (i *instance) stepsOf(name, message string) *messageSteps {
	if i.steps[name] == nil {
		i.steps[name] = map[string]*messageSteps{}
	}
	m := i.steps[name][message]
	if m == nil {
		m = &messageSteps{}
		i.steps[name][message] = m
	}
	return m
}

// ended cancels the steps the task in hand of the bot left running and lets go of a stop of its message
// (STEPS-2, STEPS-4). The caller holds mu.
func (i *instance) ended(name, message string, at time.Time) {
	if message == "" {
		return
	}
	if m := i.steps[name][message]; m != nil {
		m.cancel(at)
	}
	if at := slices.Index(i.stops[name], message); at >= 0 {
		i.stops[name] = slices.Delete(i.stops[name], at, at+1)
		i.change()
	}
}

// reportSteps takes what a task's steps became and answers whether somebody reads them (STEPS-1,
// STEPS-3). The steps of a task that is not in hand, or of no message, are dropped.
func (s *server) reportSteps(w http.ResponseWriter, r *http.Request, inst *instance) {
	name, task := r.PathValue("name"), r.PathValue("task")
	p := s.place
	p.mu.Lock()
	_, assigned := inst.bots[name]
	p.mu.Unlock()
	if !assigned {
		refuse(w, http.StatusForbidden, v1alpha1.CodeUnknownBot, "the place assigned the instance no such bot")
		return
	}
	var body v1alpha1.StepsReport
	err := decodeWhole(http.MaxBytesReader(w, r.Body, v1alpha1.MaxStepsBody), &body)
	if err == nil {
		err = v1alpha1.CheckSteps(task, body)
	}
	if err != nil {
		var long *http.MaxBytesError
		why := "the body is not a report of steps"
		if errors.As(err, &long) {
			why = "the body is too long"
		}
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, why)
		return
	}
	answer := v1alpha1.StepsAnswer{}
	p.mu.Lock()
	if a := inst.activity[name]; a != nil && a.current == task && a.message != "" {
		m, now := inst.stepsOf(name, a.message), p.clock().UTC()
		for _, step := range body.Steps {
			m.take(step, now)
		}
		answer.Watched = now.Before(m.watched)
	}
	p.mu.Unlock()
	writeJSON(w, http.StatusOK, answer)
}

// messageStepsAnswer answers a message's steps as interface 12 reads them, which keeps its task watched
// (STEPS-3). The caller holds mu.
func (p *place) messageStepsAnswer(inst *instance, name, message string) daemon.Steps {
	m := inst.stepsOf(name, message)
	m.watched = p.clock().UTC().Add(daemon.StepsWatched)
	return daemon.Steps{Revision: m.revision, Total: m.total, Steps: append([]daemon.Step{}, m.steps...)}
}

// stopMessage names the message in the Bot's assignment where its task is in hand, for the host to stop
// (STEPS-4). The reference holds no message that waits. The caller holds mu.
func (i *instance) stopMessage(name, message string) {
	if a := i.activity[name]; a != nil && a.current != "" && a.message == message && !slices.Contains(i.stops[name], message) {
		i.stops[name] = append(i.stops[name], message)
		slices.Sort(i.stops[name])
		i.change()
	}
}
