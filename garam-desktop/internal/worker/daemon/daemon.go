// Package daemon runs the side Bots of the workers in the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// How long End waits for the host to end a task, how often it looks, and
// how long it takes at most to stop the Bot.
const (
	stopWait    = 15 * time.Second
	stopPoll    = 200 * time.Millisecond
	suspendWait = time.Minute
)

// Daemon is worker.Daemon over the daemon's local API.
type Daemon struct {
	client *place.Client
	guide  string
}

var _ worker.Daemon = (*Daemon)(nil)

// New returns a Daemon whose side Bots are told guide.
func New(client *place.Client, guide string) *Daemon {
	return &Daemon{client: client, guide: guide}
}

// Memory implements worker.Daemon. It is zero where the daemon holds no
// limit of all Bots' memory.
func (d *Daemon) Memory(ctx context.Context) (uint64, error) {
	status, err := d.client.Daemon(ctx)
	if err != nil || status.BotsMemory == nil {
		return 0, err
	}
	return status.BotsMemory.LimitBytes, nil
}

// Declare implements worker.Daemon.
func (d *Daemon) Declare(ctx context.Context, w worker.Worker) error {
	return d.client.DeclareWorker(ctx, w.SideBot, w.Bot, d.guide, w.Model)
}

// Give implements worker.Daemon. The turns of one worker share a
// conversation, which is named as its side Bot is. The message is given
// before the Bot starts, so that one it holds waiting goes on.
func (d *Daemon) Give(ctx context.Context, sideBot, id, words string) error {
	err := d.client.GiveMessage(ctx, sideBot, id, v1alpha1.NewMessage{Content: words, Conversation: sideBot})
	if err != nil && !errors.Is(err, place.ErrMessageHeld) {
		return err
	}
	_, err = d.client.Start(ctx, sideBot)
	return err
}

// Read implements worker.Daemon. A usage limit's end is not answered:
// the daemon says it only in words, so the turn is tried again later.
func (d *Daemon) Read(ctx context.Context, sideBot, id string) (worker.Progress, error) {
	bot, err := d.client.Describe(ctx, sideBot)
	if errors.Is(err, place.ErrNotFound) {
		return worker.Progress{}, worker.ErrGone
	}
	if err != nil {
		return worker.Progress{}, err
	}
	m, err := d.client.Message(ctx, sideBot, id)
	if errors.Is(err, place.ErrNotFound) {
		return worker.Progress{}, nil
	}
	if err != nil {
		return worker.Progress{}, err
	}
	p := worker.Progress{Given: true}
	// The state is open, so one that is not known has not ended.
	if m.State == v1alpha1.MessageDone {
		p.Ended, p.Result = true, m.Result
		if m.Outcome != v1alpha1.OutcomeDone {
			p.Failed = failed(m.Reason)
		}
		return p, nil
	}
	p.Stopped = bot.Stopped
	switch m.Reason {
	case v1alpha1.ReasonSignInNeeded:
		p.Waits = worker.WhySignIn
	case v1alpha1.ReasonUsageLimit:
		p.Waits = worker.WhyUsageLimit
	}
	return p, nil
}

// failed is why a task that did not complete failed, by its message's
// reason.
func failed(reason string) worker.Why {
	switch reason {
	case v1alpha1.ReasonOutOfMemory:
		return worker.WhyMemory
	case v1alpha1.ReasonBalanceEmpty:
		return worker.WhyKeyLimit
	}
	return worker.WhyEngine
}

// Suspend implements worker.Daemon. The daemon ends a stopped Bot's
// workspace a little after it stops the Bot, and the engine's work in it
// goes on until then.
func (d *Daemon) Suspend(ctx context.Context, sideBot string) error {
	_, err := d.client.StopSide(ctx, sideBot)
	if errors.Is(err, place.ErrNotFound) {
		return nil
	}
	return err
}

// Delete implements worker.Daemon.
func (d *Daemon) Delete(ctx context.Context, sideBot string) error {
	return d.client.DeleteSide(ctx, sideBot)
}

// End implements worker.Daemon. The messages are stopped while the Bot
// still runs, so that its host ends their tasks in the engine. The daemon
// ends by itself one whose Bot no host holds, a stopped one or one just
// started (STEPS-4): the engine is not told, works on until the Bot's
// workspace ends, and a turn given before then waits behind it.
func (d *Daemon) End(ctx context.Context, sideBot string, ids []string) error {
	var errs []error
	asked := make([]string, 0, len(ids))
	for _, id := range ids {
		if err := d.client.StopMessage(ctx, sideBot, id); err != nil && !errors.Is(err, place.ErrNotFound) {
			errs = append(errs, err)
			continue
		}
		asked = append(asked, id)
	}
	errs = append(errs, d.ended(ctx, sideBot, asked))
	// The Bot is stopped whatever failed above, or its engine works on,
	// also where ctx has ended.
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), suspendWait)
	defer cancel()
	errs = append(errs, d.Suspend(stopping, sideBot))
	return errors.Join(errs...)
}

// ended waits up to stopWait until none of the messages ids is left to
// end. One that is left then was asked to stop, so it is given to no task
// again, and ends once the Bot has stopped.
func (d *Daemon) ended(ctx context.Context, sideBot string, ids []string) error {
	until := time.Now().Add(stopWait)
	for _, id := range ids {
		for time.Now().Before(until) {
			m, err := d.client.Message(ctx, sideBot, id)
			if errors.Is(err, place.ErrNotFound) || err == nil && m.State == v1alpha1.MessageDone {
				break
			}
			if err != nil {
				return err
			}
			if err := place.ClockSleep(ctx, stopPoll); err != nil {
				return err
			}
		}
	}
	return nil
}
