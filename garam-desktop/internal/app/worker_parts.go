package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// workerLeads is the worker.Leads of this PC.
type workerLeads struct {
	bots      func(ctx context.Context) ([]place.Bot, error)
	isolation func(ctx context.Context, bot string) (string, error)
	switched  func(ctx context.Context) (message.StopSwitch, error)
	spent     func(ctx context.Context) (map[string]bool, error)
	now       func() time.Time
}

// Held implements worker.Leads. What cannot be read is an error, so that
// no turn begins on a guess.
func (l workerLeads) Held(ctx context.Context, bot string) (worker.Why, time.Time, error) {
	held, err := l.switched(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	if held.On {
		return worker.WhyStopSwitch, time.Time{}, nil
	}
	bots, err := l.bots(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	i := slices.IndexFunc(bots, func(b place.Bot) bool { return b.Name == bot })
	if i < 0 || bots[i].Stopped || bots[i].Stopping {
		return worker.WhyLeadStopped, time.Time{}, nil
	}
	spent, err := l.spent(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	if spent[bot] {
		// The day of a model key's limit ends with the UTC day.
		return worker.WhyUsageLimit, l.now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour), nil
	}
	return "", time.Time{}, nil
}

// Identities implements worker.Leads.
func (l workerLeads) Identities(ctx context.Context) (map[string]string, error) {
	bots, err := l.bots(ctx)
	if err != nil {
		return nil, err
	}
	identities := make(map[string]string, len(bots))
	for _, b := range bots {
		identities[b.Name] = b.Identity
	}
	return identities, nil
}

// Isolation implements worker.Leads.
func (l workerLeads) Isolation(ctx context.Context, bot string) (string, error) {
	return l.isolation(ctx, bot)
}

// workerBusy is the worker.Busy over the messages.
type workerBusy struct {
	messages message.Service
	// errands answers the errands at work, which are no message's task.
	errands func() int
}

// InHand implements worker.Busy.
func (b workerBusy) InHand(ctx context.Context) (int, error) {
	n, err := b.messages.GivenTasks(ctx)
	return n + b.errands(), err
}

// workerChats is the worker.Chats over the messages.
type workerChats struct{ messages message.Service }

// Said implements worker.Chats.
func (c workerChats) Said(ctx context.Context, id string) (bool, error) {
	_, err := c.messages.Turn(ctx, id)
	if errors.Is(err, message.ErrUnknown) {
		return false, nil
	}
	return err == nil, err
}

// Dismissed implements worker.Chats.
func (c workerChats) Dismissed(ctx context.Context, w worker.Worker) error {
	return c.messages.SayIdle(ctx, w.Chat, w.ID, w.Name)
}
