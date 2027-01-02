package worker

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// Waker has the end of a worker's turn wake its lead. One told of before
// wakes it no second time.
type Waker interface {
	WorkerEnded(ctx context.Context, e message.WorkerEvent) error
}

// Teller tells the leads how the turns of their workers ended, and
// answers what a lead's wake says of one (ADR-0505 decision 9).
type Teller struct {
	repository Repository
	waker      Waker
}

// NewTeller returns a Teller over the workers repository keeps.
func NewTeller(repository Repository, waker Waker) *Teller {
	return &Teller{repository: repository, waker: waker}
}

// Run tells until ctx ends, and reports each failure once by failed.
func (t *Teller) Run(ctx context.Context, failed func(error)) {
	ticker := time.NewTicker(roundEvery)
	defer ticker.Stop()
	last := ""
	for {
		switch err := t.Tell(ctx); {
		case ctx.Err() != nil:
			return
		case err == nil:
			last = ""
		case err.Error() != last:
			last = err.Error()
			failed(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Tell has each lead woken by what it was not told of: the turns that
// ended, and its workers that a person stopped.
func (t *Teller) Tell(ctx context.Context) error {
	workers, err := t.repository.Workers(ctx, "")
	if err != nil {
		return err
	}
	byID := make(map[string]Worker, len(workers))
	var failed []error
	for _, w := range workers {
		byID[w.ID] = w
		if w.State == StateStopped && w.Why == WhyByPerson {
			failed = append(failed, t.waker.WorkerEnded(ctx, message.WorkerEvent{Bot: w.Bot, Worker: w.ID, Turn: stopOf(w)}))
		}
	}
	turns, err := t.repository.Untold(ctx)
	if err != nil {
		return errors.Join(append(failed, err)...)
	}
	for _, turn := range turns {
		w, ok := byID[turn.Worker]
		if !ok {
			// Made since the workers were read.
			continue
		}
		// Kept as told once it is, so that an app that ends in between
		// tells it again, which wakes nobody twice.
		if err := t.waker.WorkerEnded(ctx, message.WorkerEvent{Bot: w.Bot, Worker: w.ID, Turn: turn.ID}); err != nil {
			failed = append(failed, err)
			continue
		}
		failed = append(failed, t.repository.Told(ctx, turn.ID))
	}
	return errors.Join(failed...)
}

// stopMark parts a worker's ID and when it was stopped in the name of
// the stop. No ID of a turn holds it.
const stopMark = "@"

// stopOf names how w was stopped as a turn of its is named.
func stopOf(w Worker) string {
	return w.ID + stopMark + strconv.FormatInt(w.Since.UnixNano(), 10)
}

// toldRefused is what a lead is told of why a worker garam would not have
// go on could not finish.
const toldRefused = "garam refused to let it work, or stopped it: the run it worked under, " +
	"or yours that it was split from, is over or may not be"

// Lead implements message.Workers.
func (t *Teller) Lead(ctx context.Context, id string) (bot, chat, name string, err error) {
	w, err := t.repository.Worker(ctx, id)
	return w.Bot, w.Chat, w.Name, err
}

// Ended implements message.Workers.
func (t *Teller) Ended(ctx context.Context, id, turn string) (message.EndedWorker, error) {
	w, err := t.repository.Worker(ctx, id)
	if err != nil {
		return message.EndedWorker{}, err
	}
	ended := message.EndedWorker{
		Bot: w.Bot, Chat: w.Chat, Name: w.Name, Work: w.Work, StartedBy: w.StartedBy, Beginner: w.Beginner,
		Marks: w.Marks, Isolation: w.Isolation, SplitFrom: w.SplitFrom, How: message.WorkerDone,
		Stopped: w.State == StateStopped && w.Why == WhyByPerson,
	}
	ended.Over = w.State == StateDismissed || w.State == StateStopped && !ended.Stopped
	if strings.Contains(turn, stopMark) {
		// It was told more since, and works again.
		ended.Over = ended.Over || !ended.Stopped || stopOf(w) != turn
		return ended, nil
	}
	// The stop itself tells the lead.
	ended.Over = ended.Over || ended.Stopped
	turns, err := t.repository.Turns(ctx, id)
	if err != nil {
		return message.EndedWorker{}, err
	}
	i := slices.IndexFunc(turns, func(of Turn) bool { return of.ID == turn && of.State == TurnEnded })
	if i < 0 {
		return message.EndedWorker{}, errorx.Wrap(ErrUnknown, "the turn is none that ended")
	}
	ended.Words = turns[i].Result
	if turns[i].Failed != "" {
		ended.How, ended.Failed = message.WorkerFailed, string(turns[i].Failed)
		if turns[i].Failed == WhyRefused {
			ended.Failed = toldRefused
		}
		return ended, nil
	}
	questions, err := t.repository.Questions(ctx, id)
	if err != nil {
		return message.EndedWorker{}, err
	}
	var asked []string
	open := false
	for _, q := range questions {
		if q.Turn == turn {
			asked, open = append(asked, q.Text), open || q.Answered.IsZero()
		}
	}
	if len(asked) > 0 {
		ended.How, ended.Words = message.WorkerAsked, strings.Join(asked, "\n\n")
		// Answered already, by a turn that read it itself.
		ended.Over = ended.Over || !open
	}
	return ended, nil
}
