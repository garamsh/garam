package automation

import (
	"context"
	"crypto/rand"
	"errors"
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

// Engines says whether a bot may be run with nobody having pressed
// anything (ADR-0377). place.Client is it.
type Engines interface {
	RunsUnattended(ctx context.Context, bot string) (bool, error)
	// GivenKey says whether the owner gave bot a model key. Its engine
	// runs on the key once the bot is started again.
	GivenKey(ctx context.Context, bot string) (bool, error)
	// KeyWorks says whether bot can run on the key it was given: it
	// allows a model, and as far as the hub knows its value is there.
	KeyWorks(ctx context.Context, bot string) (bool, error)
}

// Service is what the hub does with automations, the resource the page
// creates, reads, changes and removes through its bindings.
type Service interface {
	// Create keeps d as a new automation. Its first due time is the next
	// one after now. It may not allow every tool.
	Create(ctx context.Context, d Draft) (Resource, error)
	// Get answers the automation id, or ErrUnknown.
	Get(ctx context.Context, id string) (Resource, error)
	// List answers every automation, in the order they were created.
	// Create, Get, List and Change answer each with when it fires next.
	List(ctx context.Context) ([]Resource, error)
	// Change makes the automation id what d says. Setting another
	// schedule, or turning it on, forgets the due times before now. It
	// may keep allowing every tool where it did, and not start to.
	Change(ctx context.Context, id string, d Draft) (Resource, error)
	// Remove forgets the automation id.
	Remove(ctx context.Context, id string) error
	// Fire chats each due automation's instruction to its bot as the
	// owner, in a task marked as the automation's, where the bot's engine
	// runs on an API key then; otherwise it sends nothing. A due time is
	// recorded as claimed before it is sent, so it is sent once at most,
	// and one that fails to send or is held is not sent again. One whose
	// bot was given a model key and has not started on it stays due.
	Fire(ctx context.Context) error
	// Permits says whether the task a firing of the automation id gave
	// may call the tool named tool: what its allow list says, and
	// nothing for one that is gone.
	Permits(ctx context.Context, id, tool string) (bool, error)
}

type service struct {
	repository   Repository
	participants Participants
	sender       Sender
	engines      Engines
	now          func() time.Time
}

// NewService returns the Service over its parts, which tells the time,
// and the local time zone, by now.
func NewService(
	repository Repository, participants Participants, sender Sender, engines Engines, now func() time.Time,
) Service {
	return &service{repository: repository, participants: participants, sender: sender, engines: engines, now: now}
}

func (s *service) Create(ctx context.Context, d Draft) (Resource, error) {
	d, err := s.valid(ctx, d)
	if err != nil {
		return Resource{}, err
	}
	if d.Spec.Allow.All {
		return Resource{}, ErrAllow
	}
	now := s.now()
	r := Resource{ID: rand.Text(), Spec: d.Spec, Instruction: d.Instruction, Since: now, Created: now}
	if err := s.repository.Add(ctx, r); err != nil {
		return Resource{}, err
	}
	return s.shown(ctx, r), nil
}

func (s *service) Get(ctx context.Context, id string) (Resource, error) {
	r, err := s.repository.Get(ctx, id)
	if err != nil {
		return Resource{}, err
	}
	return s.shown(ctx, r), nil
}

func (s *service) List(ctx context.Context) ([]Resource, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i] = s.shown(ctx, all[i])
	}
	return all, nil
}

func (s *service) Change(ctx context.Context, id string, d Draft) (Resource, error) {
	d, err := s.valid(ctx, d)
	if err != nil {
		return Resource{}, err
	}
	widened := false
	r, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if d.Spec.Allow.All && !r.Spec.Allow.All {
			widened = true
			return false
		}
		if !sameSchedule(r.Spec.Schedule, d.Spec.Schedule) || d.Spec.On && !r.Spec.On {
			r.Since = s.now()
		}
		r.Spec, r.Instruction = d.Spec, d.Instruction
		return true
	})
	if err != nil {
		return Resource{}, err
	}
	if widened {
		return Resource{}, ErrAllow
	}
	return s.shown(ctx, r), nil
}

func sameSchedule(a, b *Schedule) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.equal(*b)
}

// shown answers r with when it fires next as of now, and whether it is
// held because its bot does not run on an API key. A sign-in that
// cannot be read holds it too, and a held one has no next firing.
func (s *service) shown(ctx context.Context, r Resource) Resource {
	r.Status.NextAt, r.Status.Held, r.Status.Unchecked = nil, false, false
	r.Status.Restart, r.Status.CheckKey = false, false
	if r.Spec.On && r.Spec.Bot != "" {
		runs, err := s.engines.RunsUnattended(ctx, r.Spec.Bot)
		r.Status.Held, r.Status.Unchecked = err != nil || !runs, err != nil
		if err == nil && !runs {
			given, err := s.engines.GivenKey(ctx, r.Spec.Bot)
			works := false
			if err == nil && given {
				works, err = s.engines.KeyWorks(ctx, r.Spec.Bot)
			}
			r.Status.Restart = err == nil && given && works
			r.Status.CheckKey = err == nil && given && !works
		}
	}
	if r.Spec.On && !r.Status.Held && r.Spec.Schedule != nil {
		next := r.Spec.Schedule.upcoming(r.Since, s.now())
		r.Status.NextAt = &next
	}
	return r
}

func (s *service) Remove(ctx context.Context, id string) error {
	return s.repository.Remove(ctx, id)
}

func (s *service) Permits(ctx context.Context, id, tool string) (bool, error) {
	r, err := s.repository.Get(ctx, id)
	if errors.Is(err, ErrUnknown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return r.Spec.Allow.Permits(tool), nil
}

// valid answers d with its schedule, condition and allow list
// normalized, or why it cannot be kept. Every automation has a
// schedule, since nothing else starts one (ADR-0320 §Errata).
func (s *service) valid(ctx context.Context, d Draft) (Draft, error) {
	if d.Spec.Schedule == nil {
		return Draft{}, ErrSchedule
	}
	schedule, err := d.Spec.Schedule.normalized()
	if err != nil {
		return Draft{}, err
	}
	d.Spec.Schedule = &schedule
	if d.Spec.When, err = d.Spec.When.normalized(); err != nil {
		return Draft{}, err
	}
	if d.Spec.Allow, err = d.Spec.Allow.normalized(); err != nil {
		return Draft{}, err
	}
	if d.Instruction == "" {
		return Draft{}, ErrText
	}
	if !s.sender.Fits(d.Instruction) {
		return Draft{}, ErrLong
	}
	p, err := s.participants.Resolve(ctx, d.Spec.Bot)
	if err != nil {
		return Draft{}, errorx.Wrap(err, fmt.Sprintf("find the bot %q", d.Spec.Bot))
	}
	// A group resolves to its lead, which is not who was named.
	if p.ID != d.Spec.Bot || p.Kind != participant.KindBot {
		return Draft{}, ErrBot
	}
	return d, nil
}
