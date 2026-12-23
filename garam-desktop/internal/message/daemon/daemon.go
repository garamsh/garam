// Package daemon gives the hub's tasks to the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Bots is the message.Bots over the PC's own place.
type Bots struct {
	client *place.Client
}

var _ message.Bots = (*Bots)(nil)

// New returns the Bots over client. A message is given no environment:
// no secret reaches a bot as a variable (ADR-0324).
func New(client *place.Client) *Bots {
	return &Bots{client: client}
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

// Give implements message.Bots.
func (b *Bots) Give(ctx context.Context, bot, id, content string, files []message.Upload) error {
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
	return translate(b.client.GiveMessage(ctx, bot, id, content, carried))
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
		Reason: m.Reason,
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

// stopWaits is how often a task is asked to have ended after its bot was
// stopped, a second apart.
const stopWaits = 30

// Forget implements message.Bots. A task that runs is cut off by
// stopping its bot at once, which is then started again.
func (b *Bots) Forget(ctx context.Context, bot, id string) (string, error) {
	kept, err := b.client.ForgetMessage(ctx, bot, id)
	if errors.Is(err, place.ErrMessageNotDone) {
		kept, err = b.forgetStopped(ctx, bot, id)
	}
	// A bot the daemon does not hold has no workspace of its own left.
	if errors.Is(err, place.ErrNotFound) {
		return "", nil
	}
	return kept, translate(err)
}

func (b *Bots) forgetStopped(ctx context.Context, bot, id string) (kept string, err error) {
	if _, err := b.client.Stop(ctx, bot, place.StopNow); err != nil {
		return "", err
	}
	// Started again whatever came of the forget, and past a caller who
	// gave up: a bot stopped to delete a chat does not stay stopped.
	defer func() {
		_, started := b.client.Start(context.WithoutCancel(ctx), bot)
		err = errors.Join(err, started)
	}()
	for range stopWaits {
		if err := b.client.Wait(ctx, time.Second); err != nil {
			return "", err
		}
		if kept, err = b.client.ForgetMessage(ctx, bot, id); !errors.Is(err, place.ErrMessageNotDone) {
			return kept, err
		}
	}
	return "", err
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
