package botaccess

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Window is how long an open that goes on is one entry told to the
// organization: a screen that reads a chat again every few seconds would
// otherwise fill the organization's record, which holds a bounded
// number of entries (ADR-0255 decision 5). The record here keeps every
// open; only what is told is merged.
const Window = 5 * time.Minute

// MaxWaiting is how many entries a bot's queue holds before a repeated
// open is folded into the waiting entry it repeats.
const MaxWaiting = 1000

// sendTimeout is how long one send to an organization may take.
const sendTimeout = 20 * time.Second

// sendBatch is the most entries one bot's queue takes in one pass.
const sendBatch = 50

// backoffFirst and backoffMost bound the wait after a failed send: it
// doubles from the first to the most, and an entry is never dropped for
// its age.
const (
	backoffFirst = 30 * time.Second
	backoffMost  = time.Hour
)

// Service decides an open by the table and writes what it allows.
type Service interface {
	// Open decides request. A subject the table does not allow is
	// ErrDenied and nothing is written; a standing it cannot read is its
	// error and nothing is written. An open of another bot is written
	// to that bot's record, and the organization an active registered
	// bot is in is told of it; where it cannot be told now the entry
	// waits in that bot's queue, and the open stands. An open of the
	// actor's own bot writes nothing.
	Open(ctx context.Context, r Request) (Opened, error)
	// Record answers the record of bot, the newest first, at most 200.
	Record(ctx context.Context, bot string) ([]Entry, error)
	// Flush tells each organization of the entries it was not told of,
	// every bot's queue by itself: one that fails, or waits for its next
	// try, holds back no other. It answers the failures joined.
	Flush(ctx context.Context) error
	// Queue answers where telling bot's organization has got to.
	Queue(ctx context.Context, bot string) (Queue, error)
}

type service struct {
	repository Repository
	principals Principals
	tracer     Tracer
	now        func() time.Time
	// sending keeps two passes over one bot's queue from telling the same
	// entry twice. Each bot has its own, so a send that hangs holds back
	// that bot alone.
	sending sync.Map
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(repository Repository, principals Principals, tracer Tracer, now func() time.Time) Service {
	return &service{repository: repository, principals: principals, tracer: tracer, now: now}
}

func (s *service) Open(ctx context.Context, r Request) (Opened, error) {
	subject, err := s.subject(ctx, r.Actor)
	if err != nil {
		return Opened{}, err
	}
	own := r.Actor == r.Bot
	if !Allows(subject, ActionOpen, r.Target, own) {
		return Opened{}, fmt.Errorf("%s may not open %s of %q: %w", subject, r.Target, r.Bot, ErrDenied)
	}
	if own {
		return Opened{}, nil
	}
	if r.Bot == participant.OwnerID {
		// The owner's own mailbox and chat are not a bot's record.
		return Opened{}, nil
	}
	org, standing, err := s.principals.Standing(ctx, r.Bot)
	if err != nil {
		return Opened{}, err
	}
	if err := s.write(ctx, r, subject, standing == Registered); err != nil {
		return Opened{}, err
	}
	if standing != Registered || subject != SubjectPersonalBot {
		return Opened{}, nil
	}
	shown, err := s.principals.Showing(ctx, r.Actor)
	if err != nil {
		return Opened{}, err
	}
	for _, o := range shown {
		if o == org {
			return Opened{}, nil
		}
	}
	return Opened{Notice: org}, nil
}

// subject is who actor is to the table: the owner, a bot registered
// with an organization, or else a personal bot. A bot whose registration
// ended is none of them. A standing that cannot be read is an error, so
// the open is refused rather than taken for a personal bot's.
func (s *service) subject(ctx context.Context, actor string) (Subject, error) {
	if actor == participant.OwnerID {
		return SubjectOwner, nil
	}
	_, standing, err := s.principals.Standing(ctx, actor)
	if err != nil {
		return "", fmt.Errorf("read the standing of %q: %w", actor, err)
	}
	switch standing {
	case Registered:
		return SubjectRegisteredBot, nil
	case Ended:
		return SubjectEndedBot, nil
	}
	return SubjectPersonalBot, nil
}

// write keeps the entry of r, which waits in the bot's queue where its
// organization is to be told, and tells it now.
func (s *service) write(ctx context.Context, r Request, subject Subject, registered bool) error {
	now := s.now().UTC()
	e := Entry{ID: rand.Text(), Bot: r.Bot, Subject: subject, Actor: r.Actor, Target: r.Target, OpenedAt: now, Delivery: Waiting}
	if !registered {
		// A bot of no organization has none to tell.
		e.Delivery, e.Sent = Local, now
	}
	if registered {
		q, err := s.repository.Queue(ctx, r.Bot)
		if err != nil {
			return err
		}
		if q.Waiting >= MaxWaiting {
			folded, err := s.repository.Fold(ctx, r.Bot, r.Actor, r.Target, now.Add(-Window))
			if err != nil {
				return err
			}
			if folded {
				return nil
			}
		}
	}
	e.Opens = 1
	if err := s.repository.Add(ctx, e); err != nil {
		return err
	}
	if registered {
		// The open stands whether garam.sh answers or not: the entry
		// waits in the queue, which the bot's status shows.
		_ = s.flushBot(ctx, r.Bot)
	}
	return nil
}

func (s *service) Record(ctx context.Context, bot string) ([]Entry, error) {
	return s.repository.Record(ctx, bot, 200)
}

func (s *service) Queue(ctx context.Context, bot string) (Queue, error) {
	q, err := s.repository.Queue(ctx, bot)
	q.Full = q.Waiting >= MaxWaiting
	return q, err
}

func (s *service) Flush(ctx context.Context) error {
	bots, err := s.repository.Bots(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, bot := range bots {
		failed = errors.Join(failed, s.flushBot(ctx, bot))
	}
	return failed
}

// flushBot tells bot's organization of what waits, unless the last send
// failed and its next try is not due. A failure is kept with its
// backoff; an ended registration leaves what waits.
func (s *service) flushBot(ctx context.Context, bot string) error {
	held, _ := s.sending.LoadOrStore(bot, &sync.Mutex{})
	lock := held.(*sync.Mutex)
	if !lock.TryLock() {
		// A pass over this queue is going on, and it reads what waits again
		// before it ends; the carrier's next pass reads what it missed.
		return nil
	}
	defer lock.Unlock()
	now := s.now().UTC()
	q, err := s.repository.Queue(ctx, bot)
	if err != nil {
		return err
	}
	if q.Failures > 0 && now.Before(q.Next) {
		return nil
	}
	for {
		entries, err := s.repository.Waiting(ctx, bot, sendBatch)
		if err != nil || len(entries) == 0 {
			return err
		}
		for _, e := range entries {
			done, err := s.tell(ctx, e)
			if errors.Is(err, ErrEnded) {
				return s.repository.SettleAll(ctx, bot, Left, now)
			}
			if err != nil {
				return s.fail(ctx, bot, q, err)
			}
			if err := s.repository.Settle(ctx, e.ID, done, s.now().UTC()); err != nil {
				return err
			}
		}
		if len(entries) < sendBatch {
			break
		}
	}
	if q.Failures > 0 {
		return s.repository.Succeeded(ctx, bot)
	}
	return nil
}

// tell tells the organization of e unless it is the same open going on
// within Window of one it was told of.
func (s *service) tell(ctx context.Context, e Entry) (Delivery, error) {
	last, found, err := s.repository.LastTold(ctx, e.Bot, e.Actor, e.Target)
	if err != nil {
		return "", err
	}
	if found && e.OpenedAt.Sub(last) < Window {
		return Merged, nil
	}
	sending, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := s.tracer.Trace(sending, e); err != nil {
		return "", err
	}
	return Told, nil
}

func (s *service) fail(ctx context.Context, bot string, q Queue, cause error) error {
	failures := q.Failures + 1
	wait := backoffFirst << min(failures-1, 7)
	if wait > backoffMost {
		wait = backoffMost
	}
	now := s.now().UTC()
	if err := s.repository.Failed(ctx, bot, now, now.Add(wait), cause.Error()); err != nil {
		return errors.Join(cause, err)
	}
	return fmt.Errorf("tell the organization of %q: %w", bot, cause)
}
