package worker

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// retrySignedOut is how long a turn that garam could not be asked of,
// with nobody signed in, is left before it is asked again.
const retrySignedOut = 30 * time.Second

// Option changes a Service.
type Option func(*Service)

// Runs are the runs of this PC's bots, which also read and stop the
// turns they are told of.
type Runs interface {
	message.Runs
	// ReadTurns has the runs read and stop turns through wrap of what
	// they read them through before. It is called before they are used.
	ReadTurns(wrap func(message.RunTurns) message.RunTurns)
}

// WithRuns has each turn of a worker begin with garam's word, asked of r,
// under a run of its own beside its lead's (ADR-0481). NewService has r
// read the workers' turns, so that none is wired without that.
func WithRuns(r Runs) Option {
	return func(s *Service) { s.runs = r }
}

// runTurns answers others with the workers' turns among them.
type runTurns struct {
	workers *Service
	others  message.RunTurns
}

// WorksOf implements message.RunTurns.
func (r runTurns) WorksOf(ctx context.Context, turns []string) ([]message.Work, error) {
	var (
		works []message.Work
		rest  []string
	)
	for _, id := range turns {
		t, found, err := r.workers.repository.Turn(ctx, id)
		if err != nil {
			return nil, err
		}
		if !found {
			rest = append(rest, id)
			continue
		}
		w, err := r.workers.repository.Worker(ctx, t.Worker)
		if err != nil {
			return nil, err
		}
		works = append(works, workOf(w, t))
	}
	if len(rest) == 0 {
		return works, nil
	}
	of, err := r.others.WorksOf(ctx, rest)
	return append(works, of...), err
}

// workOf is the turn t of w as a work.
func workOf(w Worker, t Turn) message.Work {
	work := message.Work{Message: t.ID, Bot: w.Bot, State: message.WorkWaiting}
	if !t.Began.IsZero() {
		work.StartedAt = &t.Began
	}
	// A turn in hand as its worker was stopped or dismissed ended with
	// that, which is when the worker came to stand so.
	stopped := (w.State == StateStopped || w.State == StateDismissed) && t.Ended.Equal(w.Since)
	switch {
	case t.State == TurnGiven:
		work.State = message.WorkRunning
	case t.State == TurnDropped || t.State == TurnEnded && stopped:
		work.State = message.WorkStopped
	case t.State == TurnEnded && t.Failed != "":
		work.State = message.WorkFailed
	case t.State == TurnEnded:
		work.State = message.WorkDone
	}
	return work
}

// StopWork implements message.RunTurns. Stopping a worker's turn stops the worker.
func (r runTurns) StopWork(ctx context.Context, turn string) error {
	t, found, err := r.workers.repository.Turn(ctx, turn)
	if err != nil {
		return err
	}
	if !found {
		return r.others.StopWork(ctx, turn)
	}
	if t.State != TurnQueued && t.State != TurnGiven {
		return message.ErrEnded
	}
	_, err = r.workers.Stop(ctx, t.Worker, WhyByPerson)
	return err
}

// runBegins asks garam to begin the run of q's turn. It answers false
// where the turn is not to be given now: it waits, or its worker is
// stopped. The caller holds mu.
func (s *Service) runBegins(ctx context.Context, q queued) (bool, error) {
	if s.runs == nil {
		return true, nil
	}
	err := s.runs.Begin(ctx, q.worker.Bot, q.turn.ID, message.RunStart{Lane: q.worker.SideBot, Outside: q.worker.Marks.Outside()})
	delete(s.signedOut, q.turn.ID)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, message.ErrRunAsked), errors.Is(err, message.ErrRunWaits):
		return false, nil
	case errors.Is(err, message.ErrRunSignedOut):
		s.signedOut[q.turn.ID] = s.now()
		_, err = s.repository.Apply(ctx, q.worker.ID, Event{Kind: EventHeld, Why: WhySignIn}, s.now())
		return false, err
	case errors.Is(err, message.ErrRunStopped), errors.Is(err, message.ErrRunRefused):
		_, err = s.end(ctx, q.worker.ID, Event{Kind: EventStopped, Why: WhyByPerson})
		return false, err
	}
	return false, errorx.Wrap(err, "ask garam to begin a worker's turn")
}
