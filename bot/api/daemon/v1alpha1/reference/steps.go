package reference

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// stepLog is one message's steps, held in memory across a restart (STEPS-5).
type stepLog struct {
	revision int64
	total    int
	steps    []keptStep
	dropped  []string
	// changed closes on the next change.
	changed chan struct{}
}

type keptStep struct {
	v1alpha1.Step
	revision int64
}

func (l *stepLog) wake() {
	close(l.changed)
	l.changed = make(chan struct{})
}

// stepsLocked is the steps of the message id of the Bot bot. s.mu is held.
func (s *Server) stepsLocked(bot, id string) *stepLog {
	l := s.steps[bot][id]
	if l == nil {
		l = &stepLog{changed: make(chan struct{})}
		if s.steps[bot] == nil {
			s.steps[bot] = map[string]*stepLog{}
		}
		s.steps[bot][id] = l
	}
	return l
}

// ownerSteps serves h to the place's owners alone (STEPS-1, STEPS-4).
func ownerSteps(owners []int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			fail(w, http.StatusForbidden, v1alpha1.ErrStepsForbidden, "a message's steps are the place owner's")
			return
		}
		h(w, r)
	}
}

// ReportStep is a Bot's host telling the daemon what a step of the task in hand became (STEPS-2).
func (s *Server) ReportStep(bot string, in v1alpha1.StepContent) error {
	if err := v1alpha1.CheckStep(in); err != nil {
		return err
	}
	v1alpha1.MarkStepDirections(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.tools.messages[bot]
	m := s.messages[bot][id]
	if m == nil {
		return errors.New("the Bot has no task of a message in hand")
	}
	now := s.opts.Now().UTC()
	news := now.Truncate(time.Second)
	m.NewsAt = &news
	l := s.stepsLocked(bot, id)
	at := slices.IndexFunc(l.steps, func(k keptStep) bool { return k.ID == in.ID })
	switch {
	case at < 0 && slices.Contains(l.dropped, in.ID):
		return nil
	case at < 0:
		l.total++
		l.steps = append(l.steps, keptStep{Step: v1alpha1.Step{StepContent: in, StartedAt: now}})
		at = len(l.steps) - 1
	case l.steps[at].State != v1alpha1.StepRunning:
		return nil
	default:
		if in.Output == "" && in.OutputCut == nil {
			in.Output, in.OutputCut = l.steps[at].Output, l.steps[at].OutputCut
		}
		l.steps[at].StepContent = in
	}
	if in.State != v1alpha1.StepRunning {
		l.steps[at].EndedAt = &now
	}
	l.revision++
	l.steps[at].revision = l.revision
	l.steps = v1alpha1.BoundSteps(l.steps,
		func(k *keptStep) *v1alpha1.Step { return &k.Step },
		func(k *keptStep) { k.revision = l.revision },
		func(k *keptStep) { l.dropped = append(l.dropped, k.ID) })
	l.wake()
	return nil
}

// endStepsLocked cancels the steps the Bot's task in hand left running (STEPS-2). s.mu is held.
func (s *Server) endStepsLocked(bot string) {
	l := s.steps[bot][s.tools.messages[bot]]
	if l == nil {
		return
	}
	now, revision := s.opts.Now().UTC(), l.revision+1
	for i := range l.steps {
		if l.steps[i].State == v1alpha1.StepRunning {
			l.steps[i].State, l.steps[i].EndedAt, l.steps[i].revision = v1alpha1.StepCancelled, &now, revision
			l.revision = revision
		}
	}
	if l.revision == revision {
		l.wake()
	}
}

// forgetStepsLocked drops the steps of a message and ends their reads. s.mu is held.
func (s *Server) forgetStepsLocked(bot, id string) {
	if l := s.steps[bot][id]; l != nil {
		l.wake()
		delete(s.steps[bot], id)
	}
}

func (s *Server) getSteps(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	after, wait := int64(-1), v1alpha1.MaxWait
	var err error
	if raw := query.Get("after"); raw != "" {
		if after, err = strconv.ParseInt(raw, 10, 64); err != nil || after < 0 {
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "after is a revision an answer gave")
			return
		}
	}
	if raw := query.Get("wait"); raw != "" {
		if wait, err = strconv.Atoi(raw); err != nil || wait < 0 || wait > v1alpha1.MaxWait {
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "wait is from 0 to 50")
			return
		}
	}
	timer := time.NewTimer(time.Duration(wait) * time.Second)
	defer timer.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	for waiting := true; ; {
		if _, ok := s.messageLocked(w, r); !ok {
			return
		}
		l := s.stepsLocked(r.PathValue("name"), r.PathValue("id"))
		if !waiting || wait == 0 || after != l.revision {
			answer(w, http.StatusOK, l.since(after))
			return
		}
		changed := l.changed
		s.mu.Unlock()
		select {
		case <-changed:
		case <-timer.C:
			waiting = false
		case <-r.Context().Done():
			waiting = false
		}
		s.mu.Lock()
	}
}

// since answers the steps that changed after the revision after, all of them where after is of no
// revision l had.
func (l *stepLog) since(after int64) v1alpha1.Steps {
	steps := v1alpha1.Steps{Revision: l.revision, Total: l.total, Steps: []v1alpha1.Step{}}
	for _, k := range l.steps {
		if after > l.revision || k.revision > after {
			steps.Steps = append(steps.Steps, k.Step)
		}
	}
	return steps
}

// stopMessage ends a waiting message whose task never began; one that began is its host's to stop, and
// the reference runs none (STEPS-4).
func (s *Server) stopMessage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.messageLocked(w, r)
	if !ok {
		return
	}
	if m.State == v1alpha1.MessageWaiting && m.StartedAt == nil {
		done := s.opts.Now().UTC().Truncate(time.Second)
		m.State, m.Outcome, m.DoneAt = v1alpha1.MessageDone, v1alpha1.OutcomeCancelled, &done
	}
	answer(w, http.StatusOK, m)
}
