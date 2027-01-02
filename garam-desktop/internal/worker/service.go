package worker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// keepFor bounds what is kept once the daemon has done its part, which
// the caller's end does not cut short.
const keepFor = 30 * time.Second

// detached is ctx for what has to be kept after the daemon has acted.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), keepFor)
}

// Draft is a worker to be started.
type Draft struct {
	Bot       string
	Chat      string
	Name      string
	Work      string
	Model     string
	StartedBy string
	Beginner  Beginner
	Marks     message.Marks
	Isolation string
	Given     []Item
}

// Detail is a worker with its turns and what it asked.
type Detail struct {
	Worker
	Turns     []Turn
	Questions []Question
}

// Reader reads the workers and changes none.
type Reader struct{ repository Repository }

// NewReader returns the Reader of what repository keeps.
func NewReader(repository Repository) *Reader { return &Reader{repository: repository} }

// Read answers the worker with its turns and questions.
func (s *Reader) Read(ctx context.Context, id string) (Detail, error) {
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Worker: w}
	if d.Turns, err = s.repository.Turns(ctx, id); err != nil {
		return Detail{}, err
	}
	d.Questions, err = s.repository.Questions(ctx, id)
	return d, err
}

// List answers the workers of the bot's chat, the oldest first.
func (s *Reader) List(ctx context.Context, bot, chat string) ([]Worker, error) {
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return nil, err
	}
	var of []Worker
	for _, w := range all {
		if w.Chat == chat {
			of = append(of, w)
		}
	}
	return of, nil
}

// Turns answers the worker's turns, the first queued first.
func (s *Reader) Turns(ctx context.Context, id string) ([]Turn, error) {
	return s.repository.Turns(ctx, id)
}

// Kept answers the bot's workers whose files are still kept, the oldest
// first.
func (s *Reader) Kept(ctx context.Context, bot string) ([]Worker, error) {
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(w Worker) bool { return w.Kept == nil }), nil
}

// Service starts, speaks to, stops and dismisses workers, and gives
// their turns as there is room. Who may do which is not asked here.
type Service struct {
	Reader

	daemon Daemon
	sides  Sides
	busy   Busy
	leads  Leads
	now    func() time.Time
	touch  chan struct{}

	// mu holds one change at a time, a round of the loop among them, so
	// that none gives a turn another is stopping.
	mu sync.Mutex
	// followed says that the side Bots were given what they hold since
	// the app started.
	followed bool
	// served orders the leads by the last turn each was given.
	served map[string]int
	begun  int
}

// NewService returns the Service over its parts, telling time by now.
func NewService(repository Repository, daemon Daemon, sides Sides, busy Busy, leads Leads, now func() time.Time) *Service {
	return &Service{
		Reader: Reader{repository: repository}, daemon: daemon, sides: sides, busy: busy, leads: leads, now: now,
		touch: make(chan struct{}, 1), served: map[string]int{},
	}
}

// drawn is a random name after kind, which says nothing of the work.
func drawn(kind string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return kind + "-" + hex.EncodeToString(b)
}

func (s *Service) touched() {
	select {
	case s.touch <- struct{}{}:
	default:
	}
}

// Start keeps a worker with its work as its first turn, which waits for
// room.
func (s *Service) Start(ctx context.Context, d Draft) (Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	held, err := s.repository.Workers(ctx, d.Bot)
	if err != nil {
		return Worker{}, err
	}
	if err := mayStart(held, now); err != nil {
		return Worker{}, err
	}
	w := Worker{
		ID: drawn("w"), Bot: d.Bot, Chat: d.Chat, SideBot: drawn("worker"), Name: d.Name, Work: d.Work, Model: d.Model,
		Marks: d.Marks, StartedBy: d.StartedBy, Beginner: d.Beginner, Isolation: d.Isolation, Given: d.Given, Created: now,
	}
	if err := s.repository.Create(ctx, w, Turn{ID: drawn("turn"), Worker: w.ID, Words: d.Work, Queued: now}); err != nil {
		return Worker{}, err
	}
	s.touched()
	return s.repository.Worker(ctx, w.ID)
}

// Tell queues words for the worker, which answer what it asked.
func (s *Service) Tell(ctx context.Context, id, words string) (Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.repository.QueueTurn(ctx, Turn{ID: drawn("turn"), Worker: id, Words: words, Queued: s.now()})
	s.touched()
	return w, err
}

// Stop ends the worker's turn and what was queued for it. Its files
// stay.
func (s *Service) Stop(ctx context.Context, id string, by Why) (Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.end(ctx, id, Event{Kind: EventStopped, Why: by})
}

// StopAll stops every worker of the bot's chat.
func (s *Service) StopAll(ctx context.Context, bot, chat string, by Why) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return err
	}
	var failed []error
	for _, w := range all {
		if w.Chat != chat || w.State == StateDismissed {
			continue
		}
		if _, err := s.end(ctx, w.ID, Event{Kind: EventStopped, Why: by}); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// Dismiss ends the worker.
func (s *Service) Dismiss(ctx context.Context, id string, by Why) (Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.end(ctx, id, Event{Kind: EventDismissed, Why: by})
}

// ErrNoFiles is a worker of which no files are kept.
var ErrNoFiles = errorx.New(errorx.KindFailedPrecondition, "the worker keeps no files to delete")

// DeleteFiles removes the files kept of the worker, with its side Bot.
// Only one of which files are kept has its Bot removed.
func (s *Service) DeleteFiles(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return err
	}
	if w.Kept == nil {
		return ErrNoFiles
	}
	if err := s.daemon.Delete(ctx, w.SideBot); err != nil {
		return errorx.Wrap(err, "delete a worker's files")
	}
	ctx, cancel := detached(ctx)
	defer cancel()
	return s.repository.SetKept(ctx, id, nil)
}

// end has the daemon end the worker's turns before it keeps e, so that
// no worker reads as ended while a process of it runs.
func (s *Service) end(ctx context.Context, id string, e Event) (Worker, error) {
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return Worker{}, err
	}
	if _, err := Next(w.Status, e, s.now()); err != nil {
		return Worker{}, errorx.Wrap(err, "end a worker")
	}
	turns, err := s.repository.Turns(ctx, id)
	if err != nil {
		return Worker{}, err
	}
	// A queued turn may have been given before, and wait at the daemon.
	var open []string
	for _, t := range turns {
		if t.State == TurnQueued || t.State == TurnGiven {
			open = append(open, t.ID)
		}
	}
	if err := s.daemon.End(ctx, w.SideBot, open); err != nil {
		return Worker{}, errorx.Wrap(err, "stop a worker's bot")
	}
	// The bot is stopped: what it holds has to follow, whoever stops
	// waiting for this.
	ctx, cancel := detached(ctx)
	defer cancel()
	if w, err = s.repository.Apply(ctx, id, e, s.now()); err != nil {
		return Worker{}, err
	}
	s.touched()
	return w, s.refollow(ctx)
}

// Holds says whether sideBot is a worker's Bot.
func (s *Service) Holds(ctx context.Context, sideBot string) (bool, error) {
	_, found, err := s.repository.BySideBot(ctx, sideBot)
	return found, err
}

// InTurn answers the worker whose Bot sideBot is, where turn is the turn
// it has in hand, and else ErrState.
func (s *Service) InTurn(ctx context.Context, sideBot, turn string) (Worker, error) {
	w, found, err := s.repository.BySideBot(ctx, sideBot)
	if err != nil {
		return Worker{}, err
	}
	if !found {
		return Worker{}, ErrUnknown
	}
	turns, err := s.repository.Turns(ctx, w.ID)
	if err != nil {
		return Worker{}, err
	}
	for _, t := range turns {
		if t.ID == turn && t.State == TurnGiven {
			return w, nil
		}
	}
	return Worker{}, errorx.Wrap(ErrState, "the worker has no such turn in hand")
}

// Ask keeps a question of the worker's turn in hand to its lead. The
// worker stands as asking once the turn ends.
func (s *Service) Ask(ctx context.Context, sideBot, turn, question string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.InTurn(ctx, sideBot, turn)
	if err != nil {
		return err
	}
	asked, err := s.repository.Questions(ctx, w.ID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(asked, func(q Question) bool { return q.Turn == turn }) {
		return ErrAsked
	}
	return s.repository.Ask(ctx, Question{ID: drawn("q"), Worker: w.ID, Turn: turn, Text: question, Asked: s.now()})
}

// Mark adds marks of outside words to the worker's. None is taken away.
func (s *Service) Mark(ctx context.Context, id string, marks message.Marks) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repository.Mark(ctx, id, marks)
}
