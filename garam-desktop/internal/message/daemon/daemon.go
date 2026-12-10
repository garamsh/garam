// Package daemon gives the hub's tasks to the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Bots is the message.Bots over the PC's own place.
type Bots struct {
	client *place.Client
}

var _ message.Bots = (*Bots)(nil)

// New returns the Bots over client.
func New(client *place.Client) *Bots {
	return &Bots{client: client}
}

// Fits implements message.Bots.
func (b *Bots) Fits(content string) bool {
	return place.MessageFits(content)
}

// Give implements message.Bots.
func (b *Bots) Give(ctx context.Context, bot, id, content string) error {
	return translate(b.client.GiveMessage(ctx, bot, id, content))
}

// Read implements message.Bots.
func (b *Bots) Read(ctx context.Context, bot, id string) (message.Result, error) {
	m, err := b.client.Message(ctx, bot, id)
	if err != nil {
		return message.Result{}, translate(err)
	}
	// Both are open strings, so what is not known is neither ended nor
	// done.
	return message.Result{
		Ended:  m.State == v1alpha1.MessageDone,
		Failed: m.Outcome != v1alpha1.OutcomeDone,
		Text:   m.Result,
	}, nil
}

// Take implements message.Bots.
func (b *Bots) Take(ctx context.Context, bot, id string) error {
	err := b.client.TakeMessage(ctx, bot, id)
	if errors.Is(err, place.ErrNotFound) {
		return nil
	}
	return translate(err)
}

// translate names a client's error as the hub's.
func translate(err error) error {
	var name error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, place.ErrUnreachable), errors.Is(err, place.ErrNotAdmitted),
		errors.Is(err, place.ErrUnsupported):
		name = message.ErrUnreachable
	case errors.Is(err, place.ErrMessageHeld):
		name = message.ErrGiven
	case errors.Is(err, place.ErrNotFound):
		name = message.ErrGone
	case errors.Is(err, place.ErrInvalid):
		name = message.ErrRefused
	default:
		return err
	}
	return fmt.Errorf("%w: %w", name, err)
}
