package automation

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Participants is who an automation can be for.
type Participants interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}

// Sender sends a firing. message.Service is it.
type Sender interface {
	Send(ctx context.Context, d message.Draft) (message.Message, error)
	// Fits says whether Send takes body as a message's text.
	Fits(body string) bool
}

// Service is what the hub does with automations.
type Service interface {
	// Create keeps d as a new automation. Its first due time is the next
	// one after now.
	Create(ctx context.Context, d Draft) (Automation, error)
	// List answers every automation, in the order they were created.
	// Create, List and Change answer each with when it fires next.
	List(ctx context.Context) ([]Automation, error)
	// Change makes the automation id what d says. Setting another
	// schedule, or turning it on, forgets the due times before now.
	Change(ctx context.Context, id string, d Draft) (Automation, error)
	// Remove forgets the automation id.
	Remove(ctx context.Context, id string) error
	// Fire chats each due automation's text to its bot as the owner. A
	// due time is recorded as fired before it is sent, so it is sent once
	// at most, and one that fails to send is not sent again.
	Fire(ctx context.Context) error
}

type service struct {
	repository   Repository
	participants Participants
	sender       Sender
	now          func() time.Time
}

// NewService returns the Service over its parts, which tells the time,
// and the local time zone, by now.
func NewService(repository Repository, participants Participants, sender Sender, now func() time.Time) Service {
	return &service{repository: repository, participants: participants, sender: sender, now: now}
}

func (s *service) Create(ctx context.Context, d Draft) (Automation, error) {
	d, err := s.valid(ctx, d)
	if err != nil {
		return Automation{}, err
	}
	a := Automation{
		ID: rand.Text(), Bot: d.Bot, Schedule: d.Schedule, Text: d.Text, On: d.On, Since: s.now(),
	}
	if err := s.repository.Add(ctx, a); err != nil {
		return Automation{}, err
	}
	return s.shown(a), nil
}

func (s *service) List(ctx context.Context) ([]Automation, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i] = s.shown(all[i])
	}
	return all, nil
}

func (s *service) Change(ctx context.Context, id string, d Draft) (Automation, error) {
	d, err := s.valid(ctx, d)
	if err != nil {
		return Automation{}, err
	}
	a, err := s.repository.Update(ctx, id, func(a *Automation) bool {
		if !a.Schedule.equal(d.Schedule) || d.On && !a.On {
			a.Since = s.now()
		}
		a.Bot, a.Schedule, a.Text, a.On = d.Bot, d.Schedule, d.Text, d.On
		return true
	})
	if err != nil {
		return Automation{}, err
	}
	return s.shown(a), nil
}

// shown answers a with when it fires next as of now.
func (s *service) shown(a Automation) Automation {
	a.NextAt = nil
	if a.On {
		next := a.Schedule.upcoming(a.Since, s.now())
		a.NextAt = &next
	}
	return a
}

func (s *service) Remove(ctx context.Context, id string) error {
	return s.repository.Remove(ctx, id)
}

// valid answers d with its schedule normalized, or why it cannot be kept.
func (s *service) valid(ctx context.Context, d Draft) (Draft, error) {
	schedule, err := d.Schedule.normalized()
	if err != nil {
		return Draft{}, err
	}
	d.Schedule = schedule
	if d.Text == "" {
		return Draft{}, ErrText
	}
	if !s.sender.Fits(d.Text) {
		return Draft{}, ErrLong
	}
	p, err := s.participants.Resolve(ctx, d.Bot)
	if err != nil {
		return Draft{}, errorx.Wrap(err, fmt.Sprintf("find the bot %q", d.Bot))
	}
	// A group resolves to its lead, which is not who was named.
	if p.ID != d.Bot || p.Kind != participant.KindBot {
		return Draft{}, ErrBot
	}
	return d, nil
}
