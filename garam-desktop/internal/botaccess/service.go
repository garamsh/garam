package botaccess

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Window is how long an open that goes on is one entry: a screen that
// reads a chat again every few seconds would otherwise fill the
// organization's record, which holds a bounded number of entries
// (ADR-0255 decision 5).
const Window = 5 * time.Minute

// sendBatch is the most entries one Flush tells the organization of.
const sendBatch = 50

// Service decides an open by the table and writes what it allows.
type Service interface {
	// Open decides request. A subject the table does not allow is
	// ErrDenied and nothing is written. An open of another bot is
	// written to that bot's record, and the organization a registered
	// bot is in is told of it; where it cannot be told now the entry
	// waits for Flush, and the open stands. An open of the actor's own
	// bot writes nothing.
	Open(ctx context.Context, r Request) (Opened, error)
	// Record answers the record of bot, the newest first, at most 200.
	Record(ctx context.Context, bot string) ([]Entry, error)
	// Flush tells the organizations of the entries they were not told
	// of, and stops at the first one that fails.
	Flush(ctx context.Context) error
}

type service struct {
	repository Repository
	principals Principals
	tracer     Tracer
	now        func() time.Time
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
	org, registered, err := s.principals.Registered(ctx, r.Bot)
	if err != nil {
		return Opened{}, err
	}
	if err := s.write(ctx, r, subject, registered); err != nil {
		return Opened{}, err
	}
	if !registered || subject != SubjectPersonalBot {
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
// with an organization, or else a personal bot.
func (s *service) subject(ctx context.Context, actor string) (Subject, error) {
	if actor == participant.OwnerID {
		return SubjectOwner, nil
	}
	_, registered, err := s.principals.Registered(ctx, actor)
	if err != nil {
		return "", err
	}
	if registered {
		return SubjectRegisteredBot, nil
	}
	return SubjectPersonalBot, nil
}

// write keeps the entry of r unless the same actor's open of the same
// target is still going on, and tells the organization where the bot
// is registered.
func (s *service) write(ctx context.Context, r Request, subject Subject, registered bool) error {
	now := s.now().UTC()
	last, found, err := s.repository.Latest(ctx, r.Bot, r.Actor, r.Target)
	if err != nil {
		return err
	}
	if found && now.Sub(last.OpenedAt) < Window {
		return nil
	}
	e := Entry{ID: rand.Text(), Bot: r.Bot, Subject: subject, Actor: r.Actor, Target: r.Target, OpenedAt: now}
	if !registered || r.Target == TargetWorkspace {
		// Nothing of this is told: a bot of no organization has none to
		// tell, and the organization's record holds mailbox and chat.
		e.Sent = now
	}
	if err := s.repository.Add(ctx, e); err != nil {
		return err
	}
	if !e.Sent.IsZero() {
		return nil
	}
	if err := s.tracer.Trace(ctx, e); err != nil {
		// The open stands and the entry waits for Flush: the table
		// decides what the app offers, not whether garam.sh answers.
		return nil
	}
	return s.repository.Sent(ctx, e.ID, now)
}

func (s *service) Record(ctx context.Context, bot string) ([]Entry, error) {
	return s.repository.Record(ctx, bot, 200)
}

func (s *service) Flush(ctx context.Context) error {
	entries, err := s.repository.Unsent(ctx, sendBatch)
	if err != nil {
		return err
	}
	var failed error
	for _, e := range entries {
		if err := s.tracer.Trace(ctx, e); err != nil {
			failed = errors.Join(failed, err)
			break
		}
		if err := s.repository.Sent(ctx, e.ID, s.now().UTC()); err != nil {
			return err
		}
	}
	return failed
}
