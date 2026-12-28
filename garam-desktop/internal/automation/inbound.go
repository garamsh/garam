package automation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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
	ReasonUnisolated   = "unisolated"
	// ReasonDeveloperMode is what the errands say of the mode too.
	ReasonDeveloperMode = "developerMode"
	// ReasonModel is a bot on a model its key does not allow. It is also
	// the Status.Error of a firing not run for it.
	ReasonModel = "model"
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
	// PC is this PC's ID.
	PC       string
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

// webhookID is an ID as the app draws one, which is what garam takes.
var webhookID = regexp.MustCompile(`^[A-Z2-7]{26}$`)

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
	if !webhookID.MatchString(id) {
		return Resource{}, nil, ErrWebhookID
	}
	if err := s.outsideBot(ctx, r.Spec.Bot); err != nil {
		return Resource{}, nil, err
	}
	return r, o, nil
}

// outsideBot refuses a bot that is in an organization or runs with no
// sandbox, and one of which either cannot be told.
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
	if s.unisolated == nil {
		return nil
	}
	unisolated, named, err := s.unisolated(ctx, bot)
	switch {
	case err != nil:
		return errorx.Wrap(err, "read whether the bot is isolated")
	case named:
		return ErrWebhookUnisolated
	case unisolated:
		return ErrWebhookDeveloperMode
	}
	return nil
}

// refusedAs is why err has a bot take no request from outside at all,
// and false where err is no such refusal.
func refusedAs(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrWebhookBot):
		return ReasonOrganization, true
	case errors.Is(err, ErrWebhookUnisolated):
		return ReasonUnisolated, true
	case errors.Is(err, ErrWebhookDeveloperMode):
		return ReasonDeveloperMode, true
	}
	return "", false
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
	// Kept first, so that none this PC made goes unmarked.
	if _, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if r.HookedBy == o.PC {
			return false
		}
		r.HookedBy = o.PC
		return true
	}); err != nil {
		return Hooked{}, err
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
	if err := s.outsideBot(ctx, bot); err != nil {
		if reason, refused := refusedAs(err); refused {
			return reason, nil
		}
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
	hooks, err := o.Webhooks.Hooks(ctx)
	if err != nil {
		return
	}
	for i := range all {
		if all[i].Spec.Webhook {
			all[i].Status.Address = hooks[all[i].ID].Address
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
	s.fetching.Lock()
	defer s.fetching.Unlock()
	var failed []error
	if s.purge.Swap(false) {
		if err := s.purgeRefused(ctx, o); err != nil {
			s.purge.Store(true)
			failed = append(failed, err)
		}
	}
	held, err := s.sender.StopSwitch(ctx)
	if err != nil || held.On {
		return held.On, errors.Join(append(failed, err)...)
	}
	requests, err := o.Webhooks.Requests(ctx)
	if err != nil {
		return false, errors.Join(append(failed, err)...)
	}
	latest := latestBefore(requests, held.ReleasedAt)
	asked := map[string]bool{}
	for _, request := range requests {
		asked[request.Automation] = true
		if last, piled := latest[request.Automation]; piled && request.ReceivedAt.Before(held.ReleasedAt) && request.ID != last.ID {
			failed = append(failed, o.Webhooks.Take(ctx, request.ID))
			continue
		}
		waiting, err := s.fetch(ctx, o, request)
		waits = waits || waiting
		if err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("take a request of the automation %s", request.Automation)))
		}
	}
	failed = append(failed, s.settleWaiting(ctx, asked))
	return waits, errors.Join(failed...)
}

// latestBefore is, by automation, the last of requests that came before
// at.
func latestBefore(requests []Request, at time.Time) map[string]Request {
	latest := map[string]Request{}
	for _, request := range requests {
		if last, held := latest[request.Automation]; request.ReceivedAt.Before(at) &&
			(!held || request.ReceivedAt.After(last.ReceivedAt)) {
			latest[request.Automation] = request
		}
	}
	return latest
}

// settleWaiting says anew why each automation with no request waits,
// so that no reason outlives what it was about.
func (s *service) settleWaiting(ctx context.Context, asked map[string]bool) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range all {
		if !r.Spec.Webhook || r.Status.Waiting == "" || asked[r.ID] {
			continue
		}
		err := s.outsideBot(ctx, r.Spec.Bot)
		reason, refused := refusedAs(err)
		switch {
		case refused:
			failed = append(failed, s.waiting(ctx, r.ID, reason))
		case err != nil:
			failed = append(failed, err)
		default:
			failed = append(failed, s.waiting(ctx, r.ID, ""))
		}
	}
	return errors.Join(failed...)
}

// lasts says whether a refusal of reason is for good, which deletes the
// webhook: developer mode is turned off again, and an address once
// deleted cannot be had back.
func lasts(reason string) bool { return reason != ReasonDeveloperMode }

// purgeRefused deletes the webhook of every automation whose bot takes
// no request from outside for good, where this PC made it: a copy of another PC's
// folder deletes none of that PC's. It asks by the automation and not
// by what garam lists, which may no longer show it.
func (s *service) purgeRefused(ctx context.Context, o *Outside) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range all {
		if !r.Spec.Webhook {
			continue
		}
		err := s.outsideBot(ctx, r.Spec.Bot)
		reason, refused := refusedAs(err)
		switch {
		case refused:
			if r.HookedBy == o.PC && lasts(reason) {
				if err := s.unhook(ctx, r.ID); err != nil {
					failed = append(failed, err)
					continue
				}
			}
			failed = append(failed, s.waiting(ctx, r.ID, reason))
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
		// An editor that writes by renaming leaves no file for a moment,
		// so it is one gone at two looks in a row.
		if !s.missing[request.Automation] {
			s.missing[request.Automation] = true
			return true, nil
		}
		return false, s.unhook(ctx, request.Automation)
	}
	delete(s.missing, request.Automation)
	if err != nil {
		return false, err
	}
	if !r.Spec.Webhook {
		return false, s.unhook(ctx, r.ID)
	}
	// What came while it was off is dropped, as is what was sent before.
	if !r.Spec.On || request.ReceivedAt.Before(r.Since) || slices.Contains(r.Requests, request.ID) {
		return false, errors.Join(s.waiting(ctx, r.ID, ""), o.Webhooks.Take(ctx, request.ID))
	}
	if err := s.outsideBot(ctx, r.Spec.Bot); err != nil {
		reason, refused := refusedAs(err)
		if !refused {
			return false, err
		}
		// What may end waits at garam, and runs once it has.
		if !lasts(reason) {
			return true, s.waiting(ctx, r.ID, reason)
		}
		if err := s.unhook(ctx, r.ID); err != nil {
			return false, err
		}
		return false, s.waiting(ctx, r.ID, reason)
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
	if reason == "" {
		lacks, err := s.engines.LacksModel(ctx, r.Spec.Bot)
		if err != nil {
			return false, err
		}
		if lacks {
			return true, errors.Join(s.record(ctx, r.ID, nil, ReasonModel), s.waiting(ctx, r.ID, ReasonModel))
		}
	}
	if reason != "" {
		return true, s.waiting(ctx, r.ID, reason)
	}
	busy, err := o.Tasks.Requested(ctx, r.Spec.Bot)
	if err != nil {
		return false, err
	}
	if busy {
		return true, s.waiting(ctx, r.ID, "")
	}
	return false, s.start(ctx, o, r.ID, request)
}

// start records the request as taken, sends it and takes it from
// garam, in that order: garam drops the body as it is taken, and a
// request whose ID is recorded is not sent again.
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
	_, err = s.sender.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: r.Spec.Bot, Body: r.Instruction,
		Automation: r.ID, Outside: requestText(request), OutsideCut: request.Cut,
	})
	switch {
	// One too long for a message is so at every look.
	case errors.Is(err, message.ErrBody):
		return errors.Join(s.record(ctx, r.ID, nil, err.Error()), s.waiting(ctx, r.ID, ""),
			o.Webhooks.Take(ctx, request.ID))
	case err != nil:
		// Nothing was sent, so it is sent at a later look.
		_, unclaimed := s.repository.Update(ctx, id, func(r *Resource) bool {
			r.Requests = slices.DeleteFunc(r.Requests, func(taken string) bool { return taken == request.ID })
			return true
		})
		if errors.Is(err, message.ErrStopped) {
			return unclaimed
		}
		return errors.Join(err, unclaimed, s.record(ctx, r.ID, nil, err.Error()))
	}
	now := s.now()
	return errors.Join(s.record(ctx, r.ID, &now, ""), s.waiting(ctx, r.ID, ""), o.Webhooks.Take(ctx, request.ID))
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
