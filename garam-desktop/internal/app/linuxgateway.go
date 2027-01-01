package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// heldGateway is the gateway of garam's Linux where one was set up on
// this PC, and no gateway until then: a Mac without one keeps its secrets
// as it did.
type heldGateway struct {
	gateway secret.Gateway
	setUp   func() bool
}

var _ secret.Gateway = heldGateway{}

func (h heldGateway) Ready(ctx context.Context) (bool, error) {
	if !h.setUp() {
		return false, nil
	}
	return h.gateway.Ready(ctx)
}

func (h heldGateway) Set(ctx context.Context, copies []secret.Copy, errands map[string][]string) (secret.LeftOut, error) {
	if !h.setUp() {
		return nil, nil
	}
	return h.gateway.Set(ctx, copies, errands)
}

func (h heldGateway) Leave(ctx context.Context, names []string, spent map[string]time.Time) error {
	if !h.setUp() {
		return nil
	}
	return h.gateway.Leave(ctx, names, spent)
}

func (h heldGateway) Pause(ctx context.Context, spent map[string]time.Time) error {
	if !h.setUp() {
		return nil
	}
	return h.gateway.Pause(ctx, spent)
}

func (h heldGateway) Drop(ctx context.Context, id, bot string) (bool, error) {
	if !h.setUp() {
		return false, nil
	}
	return h.gateway.Drop(ctx, id, bot)
}

func (h heldGateway) UnlistModelKeys(ctx context.Context) error {
	if !h.setUp() {
		return nil
	}
	return h.gateway.UnlistModelKeys(ctx)
}

func (h heldGateway) HoldNoModelKeys(ctx context.Context) error {
	if !h.setUp() {
		return nil
	}
	return h.gateway.HoldNoModelKeys(ctx)
}

// takeBackWithin is how long the bots go on to end what they do in a
// Linux that did not take back what was revoked, before it is ended.
const takeBackWithin = time.Minute

// takeBackEvery is how often it is asked again meanwhile.
const takeBackEvery = 2 * time.Second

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

	// within and every are those above where they are not set.
	within, every time.Duration

	mu      sync.Mutex
	running bool
	done    sync.WaitGroup
}

// NewTakingBack returns one that gives up with ctx, which ends with the
// app: the app's end ends the Linux too.
func NewTakingBack(ctx context.Context, take, end func(context.Context) error, log *slog.Logger) *TakingBack {
	return &TakingBack{ctx: ctx, take: take, end: end, log: log}
}

// Failed says that the Linux may hold what was revoked. It returns at
// once.
func (t *TakingBack) Failed() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running {
		return
	}
	t.running = true
	t.done.Go(t.run)
}

// Wait returns once nothing is being taken back.
func (t *TakingBack) Wait() { t.done.Wait() }

func (t *TakingBack) run() {
	defer func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.running = false
	}()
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
			if err := t.end(t.ctx); err != nil {
				t.log.Error("garam's Linux may hold what was revoked, and did not end", "error", err)
			}
			return
		case <-time.After(every):
		}
	}
}
