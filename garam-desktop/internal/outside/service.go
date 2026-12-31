package outside

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// Parts are what the Service is given after the message service, which
// they are made after, has it.
type Parts struct {
	Owners      Owners
	Place       Place
	Keys        Keys
	Automations Automations
	// Name draws the name of a new confined Bot.
	Name func() string
}

// Service is the message.Bots over the owner's bots that keeps a
// request from outside away from them: such a message's task is given
// to a confined Bot made for it, and every other call goes on to inner.
type Service struct {
	// inner reaches the Bot it is named, the owner's or a confined one.
	inner      message.Bots
	messages   Messages
	repository Repository
	now        func() time.Time
	// opened is when the app started.
	opened time.Time
	parts  atomic.Pointer[Parts]
}

var _ message.Bots = (*Service)(nil)

// New returns the Service over inner. Until Fill, every call of a
// request from outside is message.ErrUnreachable.
func New(inner message.Bots, messages Messages, repository Repository, now func() time.Time) *Service {
	return &Service{inner: inner, messages: messages, repository: repository, now: now, opened: now()}
}

// Fill gives s the rest of what it works with.
func (s *Service) Fill(parts Parts) { s.parts.Store(&parts) }

// Fits implements message.Bots.
func (s *Service) Fits(content string) bool { return s.inner.Fits(content) }

// Carries implements message.Bots.
func (s *Service) Carries(ctx context.Context) error { return s.inner.Carries(ctx) }

// Converses implements message.Bots.
func (s *Service) Converses(ctx context.Context) (bool, error) { return s.inner.Converses(ctx) }

// of reads the message id and answers it with s's parts where it is a
// request from outside, and nil parts where it is not. A message that
// cannot be read, or a request while s is not filled, is
// message.ErrUnreachable, so that no call of it goes on to the owner's
// bot.
func (s *Service) of(ctx context.Context, id string) (message.Message, *Parts, error) {
	m, err := s.messages.Message(ctx, id)
	if err != nil {
		return m, nil, fmt.Errorf("%w: read the message %s: %v", message.ErrUnreachable, id, err)
	}
	if m.Outside == "" {
		return m, nil, nil
	}
	parts := s.parts.Load()
	if parts == nil {
		return m, nil, fmt.Errorf("%w: requests from outside are not ready", message.ErrUnreachable)
	}
	return m, parts, nil
}

// Give implements message.Bots. A request that could not be given for
// longest ends; it is tried first, so one that can be done now is.
func (s *Service) Give(ctx context.Context, bot, id string, given message.Given) error {
	m, parts, err := s.of(ctx, id)
	if err != nil {
		return err
	}
	if parts == nil {
		return s.inner.Give(ctx, bot, id, given)
	}
	err = s.give(ctx, parts, m, bot, given.Content)
	if errors.Is(err, message.ErrUnreachable) && s.overdue(m.SentAt) {
		err = refused(message.ReasonWaitedTooLong)
	}
	if errors.Is(err, message.ErrRefused) || errors.Is(err, message.ErrGone) {
		// What cannot be removed now is removed as the ended task is taken.
		if removal := s.remove(ctx, parts, id); removal != nil {
			slog.WarnContext(ctx, "a confined Bot was not removed", "message", id, "error", removal)
		}
	}
	return err
}

// overdue says whether what began at since has taken longer than it may.
func (s *Service) overdue(since time.Time) bool {
	now := s.now()
	return now.Sub(since) > longest && now.Sub(s.opened) > settling
}

// give gives content, the input of the request m, to the confined Bot of
// m, declaring the Bot first. The content never reaches bot, the owner's.
func (s *Service) give(ctx context.Context, parts *Parts, m message.Message, bot, content string) error {
	registered, err := parts.Owners.Registered(ctx, bot)
	if err != nil {
		return unreachable("read whether the bot is in an organization", err)
	}
	if registered {
		return refused(message.ReasonBotInOrganization)
	}
	record, held, err := s.repository.Bot(ctx, m.ID)
	if err != nil {
		return unreachable("read the confined Bot", err)
	}
	if held {
		// Declaring a Bot stops it, so one that has the message is left
		// as it is.
		_, err := s.inner.Read(ctx, record.Name, m.ID)
		switch {
		case err == nil:
			if record.GivenAt.IsZero() {
				if err := s.repository.Given(ctx, m.ID, s.now()); err != nil {
					return unreachable("keep that the Bot was given the message", err)
				}
			}
			return message.ErrGiven
		case !errors.Is(err, message.ErrGone):
			return err
		}
	}
	if err := admissible(ctx, parts.Owners, bot); err != nil {
		return err
	}
	tools, err := allowed(ctx, parts.Automations, m.Automation)
	if err != nil {
		return unreachable("read what the automation allows", err)
	}
	// The name is kept before the Bot is declared, so that a restart
	// takes the same Bot up.
	if !held {
		record = Record{Message: m.ID, Name: parts.Name(), Bot: bot}
		if err := s.repository.Add(ctx, record); err != nil {
			return unreachable("keep the confined Bot", err)
		}
	}
	if err := parts.Keys.Follow(ctx); err != nil {
		return unreachable("give the confined Bot the model keys", err)
	}
	if err := parts.Place.Declare(ctx, record.Name, bot, tools); err != nil {
		return notDone(ctx, m.ID, "declare the confined Bot", err)
	}
	runs, err := parts.Place.RunsUnattended(ctx, record.Name)
	if err != nil || !runs {
		return unreachable("see the confined Bot run on an API key", err)
	}
	if err := parts.Place.Start(ctx, record.Name); err != nil {
		return notDone(ctx, m.ID, "start the confined Bot", err)
	}
	err = s.inner.Give(ctx, record.Name, m.ID, message.Given{Content: content})
	switch {
	case errors.Is(err, message.ErrRefused):
		return err
	case err != nil && !errors.Is(err, message.ErrGiven):
		return notDone(ctx, m.ID, "give the confined Bot the request", err)
	}
	if kept := s.repository.Given(ctx, m.ID, s.now()); kept != nil {
		return unreachable("keep that the Bot was given the message", kept)
	}
	return err
}

// admissible is nil where a confined Bot can do work for bot now,
// message.ErrUnreachable where what stands in the way passes by itself,
// and a refusal where it does not.
func admissible(ctx context.Context, owners Owners, bot string) error {
	reason, err := owners.Unable(ctx, bot)
	if errors.Is(err, errand.ErrGone) {
		return errors.Join(message.ErrGone, err)
	}
	if err != nil {
		return unreachable("see what the bot can do", err)
	}
	switch reason {
	// What the daemon says of a bot's login says nothing of the confined
	// Bot, which runs on a key alone. It is also what the daemon says
	// before it has been told of the bot's key, so the key decides.
	case "", errand.Reason(v1alpha1.ReasonSignInNeeded), errand.Reason(v1alpha1.ReasonPlanNotPersonal), errand.ReasonKeyGiven:
	case errand.ReasonPaused, errand.ReasonKeyLimit, errand.ReasonChecking, errand.ReasonUnanswered:
		return unreachable("wait for the bot", errors.New(string(reason)))
	default:
		return refused(string(reason))
	}
	runs, err := owners.RunsUnattended(ctx, bot)
	if err != nil {
		return unreachable("see what the bot's engine runs on", err)
	}
	if runs {
		return nil
	}
	// A key it can run on is one the daemon has yet to read.
	given, err := owners.GivenKey(ctx, bot)
	if err != nil {
		return unreachable("read the bot's model keys", err)
	}
	if given {
		return unreachable("wait for the bot's model key", nil)
	}
	return refused(message.ReasonNoModelKey)
}

// unreachable is the error of a request that waits.
func unreachable(doing string, err error) error {
	return fmt.Errorf("%w: %s: %v", message.ErrUnreachable, doing, err)
}

// notDone is unreachable, logged: delivery says nothing of a task that
// waits, and a failure here may not pass by itself.
func notDone(ctx context.Context, id, doing string, err error) error {
	slog.WarnContext(ctx, "a request from outside waits: "+doing, "message", id, "error", err)
	return unreachable(doing, err)
}

// allowed is the tools a confined Bot has: those of the outputs the
// automation allows, and naming its work. The tools an automation names
// one by one, and allowing all, are not read. An automation removed
// meanwhile allows no output.
func allowed(ctx context.Context, automations Automations, id string) ([]bottool.Tool, error) {
	r, err := automations.Get(ctx, id)
	if err != nil && !errors.Is(err, automation.ErrUnknown) {
		return nil, err
	}
	names := []string{hubtool.NameWork}
	for _, output := range r.Spec.Allow.Outputs {
		names = append(names, automation.Outputs[output]...)
	}
	return slices.DeleteFunc(bottool.Lists{}.For(""), func(t bottool.Tool) bool {
		return !slices.Contains(names, t.Name)
	}), nil
}

// Read implements message.Bots. A Bot that has not ended within longest
// of being given its request has failed.
func (s *Service) Read(ctx context.Context, bot, id string) (message.Result, error) {
	_, parts, err := s.of(ctx, id)
	if err != nil {
		return message.Result{}, err
	}
	if parts == nil {
		return s.inner.Read(ctx, bot, id)
	}
	record, err := s.confined(ctx, id)
	if err != nil {
		return message.Result{}, err
	}
	result, err := s.inner.Read(ctx, record.Name, id)
	if err != nil || result.Ended {
		return result, err
	}
	if !record.GivenAt.IsZero() && s.overdue(record.GivenAt) {
		result.Ended, result.Failed, result.Reason = true, true, message.ReasonWaitedTooLong
	}
	return result, nil
}

// confined answers the record of the message id, or message.ErrGone
// where no Bot was made for it.
func (s *Service) confined(ctx context.Context, id string) (Record, error) {
	record, held, err := s.repository.Bot(ctx, id)
	if err != nil {
		return Record{}, unreachable("read the confined Bot", err)
	}
	if !held {
		return Record{}, message.ErrGone
	}
	return record, nil
}

// Take implements message.Bots: the confined Bot is stopped, its result
// taken and the Bot deleted.
func (s *Service) Take(ctx context.Context, bot, id string) error {
	_, parts, err := s.of(ctx, id)
	if err != nil {
		return err
	}
	if parts == nil {
		return s.inner.Take(ctx, bot, id)
	}
	return s.remove(ctx, parts, id)
}

// remove deletes the confined Bot of the message id and its record,
// where it has one. The record stays until the Bot is gone.
func (s *Service) remove(ctx context.Context, parts *Parts, id string) error {
	record, held, err := s.repository.Bot(ctx, id)
	if err != nil {
		return unreachable("read the confined Bot", err)
	}
	if !held {
		return nil
	}
	if err := parts.Place.Remove(ctx, record.Name); err != nil {
		return unreachable("remove the confined Bot", err)
	}
	return s.repository.Remove(ctx, id)
}

// Forget implements message.Bots. A confined Bot is deleted with all it
// keeps; the other messages are forgotten at the owner's bot.
func (s *Service) Forget(ctx context.Context, bot string, ids []string) (message.Kept, error) {
	var rest []string
	for _, id := range ids {
		_, held, err := s.repository.Bot(ctx, id)
		if err != nil {
			return message.Kept{}, unreachable("read the confined Bot", err)
		}
		if !held {
			rest = append(rest, id)
			continue
		}
		parts := s.parts.Load()
		if parts == nil {
			return message.Kept{}, unreachable("remove the confined Bot", errors.New("requests from outside are not ready"))
		}
		if err := s.remove(ctx, parts, id); err != nil {
			return message.Kept{}, err
		}
	}
	if len(rest) == 0 {
		return message.Kept{}, nil
	}
	return s.inner.Forget(ctx, bot, rest)
}

// Steps implements message.Bots.
func (s *Service) Steps(ctx context.Context, bot, id string, after int64) (message.StepChanges, error) {
	_, parts, err := s.of(ctx, id)
	if err != nil {
		return message.StepChanges{}, err
	}
	if parts != nil {
		record, err := s.confined(ctx, id)
		if err != nil {
			return message.StepChanges{}, err
		}
		bot = record.Name
	}
	return s.inner.Steps(ctx, bot, id, after)
}

// Stop implements message.Bots.
func (s *Service) Stop(ctx context.Context, bot, id string) error {
	_, parts, err := s.of(ctx, id)
	if err != nil {
		return err
	}
	if parts != nil {
		record, err := s.confined(ctx, id)
		if err != nil {
			return err
		}
		bot = record.Name
	}
	return s.inner.Stop(ctx, bot, id)
}

// The refusals of Admit.
var (
	errUntold     = errors.New("the call cannot be answered now: try again in a while")
	errNotAllowed = errors.New("this tool is not one this work may call")
)

// Admit says whether name is a confined Bot, and of a call by one, whose
// bot it is made as. A call it may not make, or one that cannot be told,
// is an error, whose words the Bot reads.
func (s *Service) Admit(ctx context.Context, name, task, tool string) (string, bool, error) {
	record, held, err := s.repository.Named(ctx, name)
	if err != nil {
		slog.WarnContext(ctx, "whether a call is a confined Bot's was not read", "bot", name, "error", err)
		return "", false, errUntold
	}
	if !held {
		return "", false, nil
	}
	parts := s.parts.Load()
	if parts == nil {
		return "", true, errUntold
	}
	// The owner's bot may have come into an organization since, whose
	// tools a call made as it would reach.
	registered, err := parts.Owners.Registered(ctx, record.Bot)
	if err != nil {
		return "", true, errUntold
	}
	if registered || task != record.Message {
		return "", true, errNotAllowed
	}
	// Its isolation may have been turned off since the request was given.
	unisolated, err := parts.Owners.Unisolated(ctx, record.Bot)
	if err != nil {
		return "", true, errUntold
	}
	if unisolated {
		return "", true, errNotAllowed
	}
	m, err := s.messages.Message(ctx, record.Message)
	if err != nil {
		return "", true, errUntold
	}
	tools, err := allowed(ctx, parts.Automations, m.Automation)
	if err != nil {
		return "", true, errUntold
	}
	if !slices.ContainsFunc(tools, func(t bottool.Tool) bool { return t.Name == tool }) {
		return "", true, errNotAllowed
	}
	return record.Bot, true, nil
}

// Sweep removes the confined Bots whose message's task is over or gone,
// which a run that ended early left. s is filled.
func (s *Service) Sweep(ctx context.Context) error {
	parts := s.parts.Load()
	if parts == nil {
		return nil
	}
	all, err := s.repository.All(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, record := range all {
		task, err := s.messages.Task(ctx, record.Message)
		switch {
		case errors.Is(err, message.ErrUnknown):
		case err != nil:
			failed = append(failed, err)
			continue
		case task.State == message.TaskPending || task.State == message.TaskGiven:
			continue
		}
		failed = append(failed, s.remove(ctx, parts, record.Message))
	}
	return errors.Join(failed...)
}
