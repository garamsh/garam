package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// followingGateway is a gateway that also follows what is confirmed and
// bound apart from the secrets. egress.Gateway is it.
type followingGateway interface {
	secret.Gateway
	Again(ctx context.Context) error
	SetApps(ctx context.Context, apps []egress.App) error
	TakeBack(ctx context.Context) error
}

var _ followingGateway = (*egress.Gateway)(nil)

// heldGateway is the gateway of garam's Linux while this PC has one that
// may hold anything, and no gateway otherwise: a Mac without one keeps
// its secrets as it did, and nothing there has one set up.
type heldGateway struct {
	gateway followingGateway
	holds   func() bool
}

var _ followingGateway = heldGateway{}

// Again is egress.Gateway.Again.
func (h heldGateway) Again(ctx context.Context) error {
	if !h.holds() {
		return nil
	}
	return h.gateway.Again(ctx)
}

// SetApps is egress.Gateway.SetApps. The binder gives them again at each
// of its rounds, so none is kept meanwhile.
func (h heldGateway) SetApps(ctx context.Context, apps []egress.App) error {
	if !h.holds() {
		return nil
	}
	return h.gateway.SetApps(ctx, apps)
}

// TakeBack is egress.Gateway.TakeBack. There is nothing to take back from
// a Linux that is not there.
func (h heldGateway) TakeBack(ctx context.Context) error {
	if !h.holds() {
		return nil
	}
	return h.gateway.TakeBack(ctx)
}

func (h heldGateway) Ready(ctx context.Context) (bool, error) {
	if !h.holds() {
		return false, nil
	}
	return h.gateway.Ready(ctx)
}

func (h heldGateway) Set(ctx context.Context, copies []secret.Copy, errands map[string][]string) (secret.LeftOut, error) {
	if !h.holds() {
		return nil, nil
	}
	return h.gateway.Set(ctx, copies, errands)
}

func (h heldGateway) SetUnlisted(ctx context.Context, copies []secret.Copy, sides map[string][]string) (secret.LeftOut, error) {
	if !h.holds() {
		return nil, nil
	}
	return h.gateway.SetUnlisted(ctx, copies, sides)
}

func (h heldGateway) Leave(ctx context.Context, names []string, spent map[string]time.Time) error {
	if !h.holds() {
		return nil
	}
	return h.gateway.Leave(ctx, names, spent)
}

func (h heldGateway) Pause(ctx context.Context, spent map[string]time.Time) error {
	if !h.holds() {
		return nil
	}
	return h.gateway.Pause(ctx, spent)
}

func (h heldGateway) Drop(ctx context.Context, id, bot string) (bool, error) {
	if !h.holds() {
		return false, nil
	}
	return h.gateway.Drop(ctx, id, bot)
}

func (h heldGateway) UnlistModelKeys(ctx context.Context) error {
	if !h.holds() {
		return nil
	}
	return h.gateway.UnlistModelKeys(ctx)
}

func (h heldGateway) HoldNoModelKeys(ctx context.Context) error {
	if !h.holds() {
		return nil
	}
	return h.gateway.HoldNoModelKeys(ctx)
}

// takeBackWithin is how long the bots go on to end what they do in a
// Linux that did not take back what was revoked, before it is ended.
const takeBackWithin = time.Minute

// takeBackEvery is how often it is asked again meanwhile.
const takeBackEvery = 2 * time.Second

// endAgain is how long the next try to end a Linux that did not end
// waits.
const endAgain = 30 * time.Second

// TakingBack ends garam's Linux where what was revoked cannot be taken
// back from it, which always takes it back: its table and its keys are
// gone with it.
type TakingBack struct {
	ctx context.Context
	// take is the gateway's TakeBack.
	take func(ctx context.Context) error
	// end ends the Linux.
	end func(ctx context.Context) error
	log *slog.Logger
	// stuck is told, where there is one, whether the Linux that may hold
	// what was revoked did not end.
	stuck func(stuck bool)

	// within, every and again are those above where they are not set.
	within, every, again time.Duration

	mu sync.Mutex
	// failed is a word of Failed that no round has begun on.
	failed, running bool
	done            sync.WaitGroup
}

// NewTakingBack returns one that gives up with ctx, which ends with the
// app: the app's end ends the Linux too.
func NewTakingBack(ctx context.Context, take, end func(context.Context) error, stuck func(bool), log *slog.Logger) *TakingBack {
	return &TakingBack{ctx: ctx, take: take, end: end, stuck: stuck, log: log}
}

// Failed says that the Linux may hold what was revoked. It returns at
// once. One that is said while it is taken back has it taken back once
// more.
func (t *TakingBack) Failed() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.failed = true
	if t.running {
		return
	}
	t.running = true
	t.done.Go(t.run)
}

// Wait returns once nothing is being taken back.
func (t *TakingBack) Wait() { t.done.Wait() }

func (t *TakingBack) run() {
	for t.next() {
		t.once()
	}
}

// next says whether there is a word to begin on.
func (t *TakingBack) next() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.running = t.failed && t.ctx.Err() == nil
	t.failed = false
	return t.running
}

// once takes back what was revoked, or ends the Linux.
func (t *TakingBack) once() {
	within, every := t.within, t.every
	if within == 0 {
		within = takeBackWithin
	}
	if every == 0 {
		every = takeBackEvery
	}
	until, cancel := context.WithTimeout(t.ctx, within)
	defer cancel()
	for {
		err := t.take(until)
		if err == nil || t.ctx.Err() != nil {
			return
		}
		select {
		case <-until.Done():
			if t.ctx.Err() != nil {
				return
			}
			t.log.Warn("garam's Linux did not take back what was revoked, and is ended", "error", err)
			t.ends()
			return
		case <-time.After(every):
		}
	}
}

// ends ends the Linux, and tries again until it did.
func (t *TakingBack) ends() {
	again := t.again
	if again == 0 {
		again = endAgain
	}
	for {
		err := t.end(t.ctx)
		if t.stuck != nil && t.ctx.Err() == nil {
			t.stuck(err != nil)
		}
		if err == nil || t.ctx.Err() != nil {
			return
		}
		t.log.Error("garam's Linux may hold what was revoked, and did not end", "error", err)
		select {
		case <-t.ctx.Done():
			return
		case <-time.After(again):
		}
	}
}
