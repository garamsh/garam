package automation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// The words Status.Waiting and Unusable answer beside the reasons of
// Owners.Unable.
const (
	ReasonSignedOut    = "signedOut"
	ReasonOrganization = "organization"
	ReasonSubscription = "subscription"
	// ReasonChecking is what could not be read.
	ReasonChecking = "checking"
)

// kept is how many of the requests an automation was last given its
// status keeps.
const kept = 20

// How long the requests wait for the next look: once an hour with
// nothing told, soon while one waits on a bot, and a while after a
// failure.
const (
	roundEvery = time.Hour
	soon       = 15 * time.Second
	retryAfter = time.Minute
)

// Outside is what starting automations by requests from outside needs
// beside the automations themselves.
type Outside struct {
	Webhooks Webhooks
	Owners   Owners
	Tasks    Tasks
}

// Hooked is a webhook as it is made. Secret is what its requests are
// signed with, answered this once and empty for a webhook that was
// there.
type Hooked struct {
	Address string `json:"address"`
	Secret  string `json:"secret"`
}

// Connect implements Service.
func (s *service) Connect(o Outside) {
	s.purge.Store(true)
	s.outside.Store(&o)
}

func (s *service) connected() (*Outside, error) {
	o := s.outside.Load()
	if o == nil {
		return nil, ErrUnserved
	}
	return o, nil
}

// webhook answers the webhook automation id, its bot checked as one
// that may have a webhook.
func (s *service) webhook(ctx context.Context, id string) (Resource, *Outside, error) {
	o, err := s.connected()
	if err != nil {
		return Resource{}, nil, err
	}
	r, err := s.repository.Get(ctx, id)
	if err != nil {
		return Resource{}, nil, err
	}
	if !r.Spec.Webhook {
		return Resource{}, nil, ErrNotWebhook
	}
	if err := s.outsideBot(ctx, r.Spec.Bot); err != nil {
		return Resource{}, nil, err
	}
	return r, o, nil
}

// outsideBot refuses a bot that is in an organization, and one of which
// that cannot be told.
func (s *service) outsideBot(ctx context.Context, bot string) error {
	if s.registered == nil {
		return ErrWebhookBot
	}
	registered, err := s.registered(ctx, bot)
	if err != nil {
		return errorx.Wrap(err, "read whether the bot is in an organization")
	}
	if registered {
		return ErrWebhookBot
	}
	return nil
}

// Hook implements Service.
func (s *service) Hook(ctx context.Context, id string) (Hooked, error) {
	r, o, err := s.webhook(ctx, id)
	if err != nil {
		return Hooked{}, err
	}
	record, err := o.Owners.Record(ctx, r.Spec.Bot)
	if err != nil {
		return Hooked{}, errorx.Wrap(err, "find the bot's record")
	}
	address, secret, err := o.Webhooks.Put(ctx, id, record)
	if err != nil {
		return Hooked{}, err
	}
	return Hooked{Address: address, Secret: secret}, nil
}

// ReplaceSecret implements Service.
func (s *service) ReplaceSecret(ctx context.Context, id string) (string, error) {
	_, o, err := s.webhook(ctx, id)
	if err != nil {
		return "", err
	}
	return o.Webhooks.ReplaceSecret(ctx, id)
}

// Unusable implements Service.
func (s *service) Unusable(ctx context.Context, bot string) (string, error) {
	o, err := s.connected()
	if err != nil || o.Webhooks.SignedIn(ctx) != nil {
		return ReasonSignedOut, nil
	}
	switch err := s.outsideBot(ctx, bot); {
	case errors.Is(err, ErrWebhookBot):
		return ReasonOrganization, nil
	case err != nil:
		return ReasonChecking, nil
	}
	runs, err := s.engines.RunsUnattended(ctx, bot)
	if err != nil {
		return ReasonChecking, nil
	}
	if !runs {
		return ReasonSubscription, nil
	}
	reason, err := o.Owners.Unable(ctx, bot)
	if err != nil {
		return ReasonChecking, nil
	}
	return reason, nil
}

// unhook deletes the webhook of the automation id at garam. A garam
// without webhooks holds none.
func (s *service) unhook(ctx context.Context, id string) error {
	o := s.outside.Load()
	if o == nil {
		return nil
	}
	if err := o.Webhooks.Delete(ctx, id); err != nil && !errors.Is(err, ErrUnserved) {
		return errorx.Wrap(err, "delete the automation's webhook")
	}
	return nil
}

// addresses fills the address of each webhook automation of all, and
// none where garam cannot be read.
func (s *service) addresses(ctx context.Context, all []Resource) {
	o := s.outside.Load()
	if o == nil || !slices.ContainsFunc(all, func(r Resource) bool { return r.Spec.Webhook }) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, addressWait)
	defer cancel()
	addresses, err := o.Webhooks.Addresses(ctx)
	if err != nil {
		return
	}
	for i := range all {
		if all[i].Spec.Webhook {
			all[i].Status.Address = addresses[all[i].ID]
		}
	}
}

// addressWait is how long the list waits for the addresses.
const addressWait = 5 * time.Second

// Touch implements Service.
func (s *service) Touch() {
	select {
	case s.touch <- struct{}{}:
	default:
	}
}

// Purge implements Service.
func (s *service) Purge() {
	s.purge.Store(true)
	s.Touch()
}

// Run implements Service.
func (s *service) Run(ctx context.Context, failed func(error)) {
	last := ""
	for ctx.Err() == nil {
		waits, err := s.Fetch(ctx)
		wait := roundEvery
		if waits {
			wait = soon
		}
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			last = ""
		// A PC signed out, or a garam of before webhooks, has none.
		case errorx.IsKind(err, errorx.KindUnauthenticated), errors.Is(err, ErrUnserved):
		default:
			wait = retryAfter
			if err.Error() != last {
				last = err.Error()
				failed(err)
			}
		}
		select {
		case <-ctx.Done():
		case <-s.touch:
		case <-time.After(wait):
		}
	}
}

// Fetch implements Service.
func (s *service) Fetch(ctx context.Context) (waits bool, err error) {
	o := s.outside.Load()
	if o == nil {
		return false, nil
	}
	var failed []error
	if s.purge.Swap(false) {
		if err := s.purgeRegistered(ctx); err != nil {
			s.purge.Store(true)
			failed = append(failed, err)
		}
	}
	requests, err := o.Webhooks.Requests(ctx)
	if err != nil {
		return false, errors.Join(append(failed, err)...)
	}
	for _, request := range requests {
		waiting, err := s.fetch(ctx, o, request)
		waits = waits || waiting
		if err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("take a request of the automation %s", request.Automation)))
		}
	}
	return waits, errors.Join(failed...)
}

// purgeRegistered deletes the webhook of every automation whose bot is
// in an organization. It asks by the automation and not by what garam
// lists, which may no longer show it.
func (s *service) purgeRegistered(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range all {
		if !r.Spec.Webhook {
			continue
		}
		switch err := s.outsideBot(ctx, r.Spec.Bot); {
		case errors.Is(err, ErrWebhookBot):
			if err := s.unhook(ctx, r.ID); err != nil {
				failed = append(failed, err)
				continue
			}
			failed = append(failed, s.waiting(ctx, r.ID, ReasonOrganization))
		case err != nil:
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// fetch takes one request and sends it as its automation's firing,
// where it can be done now. waits says it was left for a bot to be free
// or able.
func (s *service) fetch(ctx context.Context, o *Outside, request Request) (waits bool, err error) {
	r, err := s.repository.Get(ctx, request.Automation)
	// A file that cannot be read is not one that is gone.
	if errors.Is(err, ErrUnknown) {
		return false, s.unhook(ctx, request.Automation)
	}
	if err != nil {
		return false, err
	}
	if !r.Spec.Webhook {
		return false, s.unhook(ctx, r.ID)
	}
	if !r.Spec.On || slices.Contains(r.Requests, request.ID) {
		return false, o.Webhooks.Take(ctx, request.ID)
	}
	switch err := s.outsideBot(ctx, r.Spec.Bot); {
	case errors.Is(err, ErrWebhookBot):
		if err := s.unhook(ctx, r.ID); err != nil {
			return false, err
		}
		return false, s.waiting(ctx, r.ID, ReasonOrganization)
	case err != nil:
		return false, err
	}
	reason, err := o.Owners.Unable(ctx, r.Spec.Bot)
	if err != nil {
		return false, err
	}
	if reason == "" {
		runs, err := s.engines.RunsUnattended(ctx, r.Spec.Bot)
		if err != nil {
			return false, err
		}
		if !runs {
			reason = ReasonSubscription
		}
	}
	if reason != "" {
		return true, s.waiting(ctx, r.ID, reason)
	}
	busy, err := o.Tasks.Requested(ctx, r.Spec.Bot)
	if err != nil || busy {
		return busy, err
	}
	return false, s.start(ctx, o, r.ID, request)
}

// start records the request as taken before it takes it, and takes it
// before it sends it, so that it is sent once at most.
func (s *service) start(ctx context.Context, o *Outside, id string, request Request) error {
	claimed := false
	r, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if !r.Spec.Webhook || !r.Spec.On || slices.Contains(r.Requests, request.ID) {
			return false
		}
		r.Requests = append(r.Requests, request.ID)
		r.Requests = r.Requests[max(0, len(r.Requests)-kept):]
		claimed = true
		return true
	})
	if errors.Is(err, ErrUnknown) || err == nil && !claimed {
		return nil
	}
	if err != nil {
		return err
	}
	if err := o.Webhooks.Take(ctx, request.ID); err != nil {
		// Nothing was sent, so one garam still holds is taken again.
		_, unclaimed := s.repository.Update(ctx, id, func(r *Resource) bool {
			r.Requests = slices.DeleteFunc(r.Requests, func(taken string) bool { return taken == request.ID })
			return true
		})
		return errors.Join(err, unclaimed)
	}
	now := s.now()
	_, sendErr := s.sender.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: r.Spec.Bot, Body: r.Instruction,
		Automation: r.ID, Outside: requestText(request), OutsideCut: request.Cut,
	})
	reason := ""
	if sendErr != nil {
		reason = sendErr.Error()
	}
	return errors.Join(sendErr, s.record(ctx, r.ID, &now, reason), s.waiting(ctx, r.ID, ""))
}

// requestText is the request as its message carries it.
func requestText(r Request) string {
	if r.Event == "" {
		return r.Body
	}
	return "X-GitHub-Event: " + r.Event + "\n\n" + r.Body
}

// waiting keeps in the automation id's status why its requests wait,
// empty for none.
func (s *service) waiting(ctx context.Context, id, reason string) error {
	_, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if r.Status.Waiting == reason {
			return false
		}
		r.Status.Waiting = reason
		return true
	})
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	return err
}
