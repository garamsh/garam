package automation

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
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
	// StopSwitch answers the owner's switch over what starts by itself.
	StopSwitch(ctx context.Context) (message.StopSwitch, error)
	// Unended says whether a task the automation id gave waits or runs.
	Unended(ctx context.Context, automation string) (bool, error)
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
	// LacksModel says whether bot holds a model key that does not allow
	// the model it is on, which its provider would refuse.
	LacksModel(ctx context.Context, bot string) (bool, error)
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
	// List alone answers a webhook's address, read from garam.
	List(ctx context.Context) ([]Resource, error)
	// Change makes the automation id what d says. Setting another
	// schedule, or turning it on, forgets the due times before now. It
	// may keep allowing every tool where it did, and not start to.
	Change(ctx context.Context, id string, d Draft) (Resource, error)
	// Remove forgets the automation id.
	Remove(ctx context.Context, id string) error
	// FireGitHub is Fire for the automations an event of GitHub starts,
	// apart so that a slow answer of GitHub's holds no schedule back.
	FireGitHub(ctx context.Context) error
	// Fire chats each due automation's instruction to its bot as the
	// owner, in a task marked as the automation's, whatever the bot's
	// engine signs in with (ADR-0450 decision 24). A due time is
	// recorded as claimed before it is sent, so it is sent once at most,
	// and one that fails to send is not sent again. One whose bot was
	// given a model key and has not started on it stays due, as does one
	// whose earlier task has not ended, and every one while the owner's
	// stop switch is on. One that stays due is sent once for all the
	// times it missed.
	Fire(ctx context.Context) error
	// AllowsTool says whether the task a firing of the automation id gave
	// may call the tool named tool: what its allow list says, and
	// nothing for one that is gone.
	AllowsTool(ctx context.Context, id, tool string) (bool, error)
	// NamesTool says whether the automation id names the tool among those
	// it allows.
	NamesTool(ctx context.Context, id, tool string) (bool, error)
	// AllowsConnector says whether the automation id allows a tool of
	// the connector.
	AllowsConnector(ctx context.Context, id, connector string) (bool, error)
	// Connect gives the Service what requests from outside need. Until
	// then no webhook is made and no request is taken.
	Connect(o Outside)
	// Hook makes the webhook of the automation id at garam, or names its
	// bot for it.
	Hook(ctx context.Context, id string) (Hooked, error)
	// ReplaceSecret answers a new secret for the automation id's
	// webhook.
	ReplaceSecret(ctx context.Context, id string) (string, error)
	// Unusable is the word for why a request from outside cannot start
	// an automation of bot, empty where one can.
	Unusable(ctx context.Context, bot string) (string, error)
	// Fetch takes what waits at garam once. waits says a request was
	// left for a bot to be free or able, or that the owner's stop switch
	// is on, which leaves them all. Of the requests of one automation
	// that came before the switch was turned off, the latest starts it
	// and the others are taken and start nothing.
	Fetch(ctx context.Context) (waits bool, err error)
	// Watch has githubwait read the events of GitHub automations. Until
	// then none is made and none is read.
	Watch(g GitHub)
	// Run fetches until ctx ends, and reports each failure once by
	// failed.
	Run(ctx context.Context, failed func(error))
	// Touch has Run look now.
	Touch()
	// Purge has Run delete the webhooks of the bots that are in an
	// organization.
	Purge()
}

type service struct {
	repository   Repository
	participants Participants
	sender       Sender
	engines      Engines
	now          func() time.Time
	// registered says whether a bot is in an organization; nil allows no
	// webhook.
	registered func(ctx context.Context, bot string) (bool, error)
	unisolated func(ctx context.Context, bot string) (unisolated, named bool, err error)
	outside    atomic.Pointer[Outside]
	github     atomic.Pointer[GitHub]
	touch      chan struct{}
	// purge says the webhooks of bots that take none are yet to delete.
	purge atomic.Bool
	// fetching keeps one look at a time, and guards missing: the
	// automations whose file the last look for them did not find.
	fetching sync.Mutex
	missing  map[string]bool
}

// Option sets what NewService is not given positionally.
type Option func(*service)

// WithRegistrations tells which bots are in an organization.
func WithRegistrations(registered func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.registered = registered }
}

// WithUnisolated tells which bots run with no sandbox, none of which a
// request from outside starts: named says it is that bot's own setting,
// and not developer mode, which runs them all so.
func WithUnisolated(unisolated func(ctx context.Context, bot string) (unisolated, named bool, err error)) Option {
	return func(s *service) { s.unisolated = unisolated }
}

// NewService returns the Service over its parts, which tells the time,
// and the local time zone, by now.
func NewService(
	repository Repository, participants Participants, sender Sender, engines Engines, now func() time.Time,
	options ...Option,
) Service {
	s := &service{
		repository: repository, participants: participants, sender: sender, engines: engines, now: now,
		touch: make(chan struct{}, 1), missing: map[string]bool{},
	}
	for _, o := range options {
		o(s)
	}
	return s
}

func (s *service) Create(ctx context.Context, d Draft) (Resource, error) {
	d, err := s.valid(ctx, d)
	if err != nil {
		return Resource{}, err
	}
	if d.Spec.Allow.All {
		return Resource{}, ErrAllow
	}
	read, err := s.readable(ctx, d.Spec)
	if err != nil {
		return Resource{}, err
	}
	now := s.now()
	r := Resource{ID: rand.Text(), Spec: d.Spec, Instruction: d.Instruction, Since: now, Created: now, Read: read}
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
	s.addresses(ctx, all)
	return all, nil
}

func (s *service) Change(ctx context.Context, id string, d Draft) (Resource, error) {
	d, err := s.valid(ctx, d)
	if err != nil {
		return Resource{}, err
	}
	if d.Spec.Webhook && !webhookID.MatchString(id) {
		return Resource{}, ErrWebhookID
	}
	// One whose file cannot be read is not known to have a webhook; a
	// request for it says so later.
	old, err := s.repository.Get(ctx, id)
	if errors.Is(err, ErrUnknown) {
		return Resource{}, err
	}
	// A GitHub automation turned on, or given another event or bot, is
	// read anew, which must find something to wait for.
	anew := d.Spec.GitHub != nil && (err != nil || rearmed(old.Spec, d.Spec))
	var read githubwait.Reading
	if anew {
		if read, err = s.readable(ctx, d.Spec); err != nil {
			return Resource{}, err
		}
	}
	// The webhook goes before the schedule takes its place.
	if err == nil && old.Spec.Webhook && !d.Spec.Webhook && (!d.Spec.Allow.All || old.Spec.Allow.All) {
		if err := s.unhook(ctx, id); err != nil {
			return Resource{}, err
		}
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
		if anew || rearmed(r.Spec, d.Spec) {
			r.Since, r.Read, r.Status.Error, r.Status.LastFiredAt = s.now(), read, "", nil
		}
		// Why the last bot's requests waited says nothing of another's.
		if r.Spec.Bot != d.Spec.Bot {
			r.Status.Waiting = ""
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
	if old.Spec.Webhook && r.Spec.Webhook {
		err := s.rename(ctx, r)
		// A save that changes no bot stands where garam cannot be read.
		if err != nil && (old.Spec.Bot != r.Spec.Bot || !errors.Is(err, errUnread)) {
			return Resource{}, errors.Join(err, s.record(ctx, id, nil, err.Error()))
		}
	}
	return s.shown(ctx, r), nil
}

// errUnread is garam's webhooks not read.
var errUnread = errors.New("the webhooks were not read")

// rename names r's bot for its webhook, where garam holds one of
// another bot: a new one is made only by Hook, which answers its
// secret.
func (s *service) rename(ctx context.Context, r Resource) error {
	o := s.outside.Load()
	if o == nil {
		return nil
	}
	hooks, err := o.Webhooks.Hooks(ctx)
	if errors.Is(err, ErrUnserved) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errUnread, err)
	}
	hook, held := hooks[r.ID]
	if !held {
		return nil
	}
	record, err := o.Owners.Record(ctx, r.Spec.Bot)
	if err != nil {
		return errorx.Wrap(err, "find the bot's record")
	}
	if hook.Bot == record {
		return nil
	}
	_, err = s.Hook(ctx, r.ID)
	return err
}

func sameSchedule(a, b *Schedule) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.equal(*b)
}

// shown answers r with when it fires next as of now, and whether it is
// held: a webhook's where its bot does not run on an API key, a
// schedule's where its bot has yet to start on the key it was given. A
// sign-in that cannot be read holds either, and a held one has no next
// firing.
func (s *service) shown(ctx context.Context, r Resource) Resource {
	r.Status.NextAt, r.Status.Held, r.Status.Unchecked = nil, false, false
	r.Status.Restart, r.Status.CheckKey, r.Status.Until = false, false, nil
	if r.Spec.On && r.Spec.Bot != "" {
		runs, err := s.engines.RunsUnattended(ctx, r.Spec.Bot)
		r.Status.Held, r.Status.Unchecked = err != nil || !runs, err != nil
		if err == nil && !runs {
			given, err := s.engines.GivenKey(ctx, r.Spec.Bot)
			// A schedule fires a bot that signs in without a key too
			// (ADR-0450 decision 24); a webhook's request does not.
			r.Status.Held = r.Spec.Webhook || err != nil || given
			works := false
			if err == nil && given {
				works, err = s.engines.KeyWorks(ctx, r.Spec.Bot)
			}
			r.Status.Restart = err == nil && given && works
			r.Status.CheckKey = err == nil && given && !works
		}
	}
	if r.Spec.On && !r.Status.Held && r.Spec.Schedule != nil {
		// A switch that cannot be read skips nothing from the time shown.
		held, _ := s.sender.StopSwitch(ctx)
		next := r.Spec.Schedule.upcoming(dueAfter(r, held), s.now())
		r.Status.NextAt = &next
	}
	if r.Spec.On && r.Spec.GitHub != nil {
		until := r.Spec.GitHub.until(r.Since)
		r.Status.Until = &until
	}
	return r
}

func (s *service) Remove(ctx context.Context, id string) error {
	// The webhook goes first, so that none is left that starts nothing.
	r, err := s.repository.Get(ctx, id)
	if err == nil && r.Spec.Webhook {
		if err := s.unhook(ctx, id); err != nil {
			return err
		}
	}
	return s.repository.Remove(ctx, id)
}

// NamesTool implements Service.
func (s *service) NamesTool(ctx context.Context, id, tool string) (bool, error) {
	allow, err := s.allowOf(ctx, id)
	return allow.Names(tool), err
}

// AllowsTool implements Service.
func (s *service) AllowsTool(ctx context.Context, id, tool string) (bool, error) {
	allow, err := s.allowOf(ctx, id)
	return allow.Permits(tool), err
}

// AllowsConnector implements Service.
func (s *service) AllowsConnector(ctx context.Context, id, connector string) (bool, error) {
	allow, err := s.allowOf(ctx, id)
	return allow.PermitsConnector(connector), err
}

// allowOf is what the automation id allows, nothing where it is gone.
func (s *service) allowOf(ctx context.Context, id string) (Allow, error) {
	r, err := s.repository.Get(ctx, id)
	if errors.Is(err, ErrUnknown) {
		return Allow{}, nil
	}
	if err != nil {
		return Allow{}, err
	}
	return r.Spec.Allow, nil
}

// valid answers d with its schedule, condition and allow list
// normalized, or why it cannot be kept. A schedule, a request from
// outside or an event of GitHub starts an automation, one of the three,
// and no message does (ADR-0320 §Errata, ADR-0428, ADR-0474).
func (s *service) valid(ctx context.Context, d Draft) (Draft, error) {
	starts := 0
	for _, one := range []bool{d.Spec.Webhook, d.Spec.Schedule != nil, d.Spec.GitHub != nil} {
		if one {
			starts++
		}
	}
	if starts != 1 {
		return Draft{}, ErrSchedule
	}
	if d.Spec.GitHub != nil {
		event, err := d.Spec.GitHub.normalized()
		if err != nil {
			return Draft{}, err
		}
		d.Spec.GitHub = &event
	}
	if d.Spec.Schedule != nil {
		schedule, err := d.Spec.Schedule.normalized()
		if err != nil {
			return Draft{}, err
		}
		d.Spec.Schedule = &schedule
	}
	var err error
	if d.Spec.When, err = d.Spec.When.normalized(); err != nil {
		return Draft{}, err
	}
	if d.Spec.Allow, err = d.Spec.Allow.normalized(); err != nil {
		return Draft{}, err
	}
	// A request reaches the outputs alone, never a tool by name.
	if d.Spec.Webhook && (len(d.Spec.Allow.Tools) > 0 || d.Spec.Allow.All) {
		return Draft{}, ErrAllow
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
	if d.Spec.Webhook {
		if err := s.outsideBot(ctx, d.Spec.Bot); err != nil {
			return Draft{}, err
		}
	}
	return d, nil
}
