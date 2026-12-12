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

// Environment answers the variables the task of a message given to bot
// is given, read when the message is given (interface 12's MSG-9). Its
// error names no value.
type Environment func(ctx context.Context, bot string) (map[string]string, error)

// Bots is the message.Bots over the PC's own place.
type Bots struct {
	client      *place.Client
	environment Environment
}

var _ message.Bots = (*Bots)(nil)

// New returns the Bots over client, each message given the environment
// environment answers for its bot. Nil, a message is given none.
func New(client *place.Client, environment Environment) *Bots {
	return &Bots{client: client, environment: environment}
}

// Fits implements message.Bots.
func (b *Bots) Fits(content string) bool {
	return place.MessageFits(content)
}

// Carries implements message.Bots.
func (b *Bots) Carries(ctx context.Context) error {
	if err := b.client.CarriesFiles(ctx); errors.Is(err, place.ErrUnsupported) {
		return message.ErrFilesUnsupported
	}
	return nil
}

// Give implements message.Bots. The environment is read for each
// message, so a secret taken back is in none given after, and is held
// only for the call.
func (b *Bots) Give(ctx context.Context, bot, id, content string, files []message.Upload) error {
	var env map[string]string
	if b.environment != nil {
		var err error
		if env, err = b.environment(ctx, bot); err != nil {
			return fmt.Errorf("read the bot's environment: %w", err)
		}
	}
	var carried []v1alpha1.MessageFile
	if len(files) > 0 {
		// A refused message ends its task: the daemon would drop the
		// files, and waiting for one that takes them shows nothing.
		if err := b.Carries(ctx); err != nil {
			return fmt.Errorf("%w: %w", message.ErrRefused, err)
		}
	}
	for _, f := range files {
		carried = append(carried, v1alpha1.MessageFile{Name: f.Name, Type: f.Type, Data: f.Data})
	}
	return translate(b.client.GiveMessage(ctx, bot, id, content, env, carried))
}

// Read implements message.Bots.
func (b *Bots) Read(ctx context.Context, bot, id string) (message.Result, error) {
	m, err := b.client.Message(ctx, bot, id)
	if err != nil {
		return message.Result{}, translate(err)
	}
	// Both are open strings, so what is not known is neither ended nor
	// done.
	result := message.Result{
		Ended:  m.State == v1alpha1.MessageDone,
		Failed: m.Outcome != v1alpha1.OutcomeDone,
		Text:   m.Result,
	}
	if m.StartedAt != nil {
		result.Started = m.StartedAt.UTC()
	}
	return result, nil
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
