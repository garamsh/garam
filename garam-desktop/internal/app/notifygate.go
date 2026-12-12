package app

import (
	"context"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// gateEvery is how long after one read of the person's notification
// settings they are read again, so a change made on another computer is
// honoured here within it.
const gateEvery = time.Minute

// NotifyGate holds which notifications the person wants raised, as the
// account keeps them. Until the account has answered, every kind is
// raised: a person who chose nothing wants them all.
type NotifyGate struct {
	read func(context.Context) (account.Notifications, error)
	save func(context.Context, account.NotificationKind, bool) (account.Notifications, error)

	mu      sync.Mutex
	current account.Notifications
}

// NewNotifyGate returns a gate that reads the settings by read and
// keeps them by save.
func NewNotifyGate(
	read func(context.Context) (account.Notifications, error),
	save func(context.Context, account.NotificationKind, bool) (account.Notifications, error),
) *NotifyGate {
	return &NotifyGate{
		read: read, save: save,
		current: raiseAll,
	}
}

// raiseAll is what a person who has not been heard from wants: every
// kind.
var raiseAll = account.Notifications{Chats: true, HandOffs: true, Faults: true}

// Reset forgets the person's settings, as when they sign out, so the
// next person on this computer does not get them.
func (g *NotifyGate) Reset() {
	g.mu.Lock()
	g.current = raiseAll
	g.mu.Unlock()
}

// Allows reports whether n is one the person wants raised: a hand-off
// when it carries an item, a chat when it carries a chat, else a fault.
func (g *NotifyGate) Allows(n Notification) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case n.Item != "":
		return g.current.HandOffs
	case n.Chat != "":
		return g.current.Chats
	}
	return g.current.Faults
}

// Refresh reads the settings from the account. A person who is not
// signed in has none, so the gate forgets the last one's; any other
// failed read leaves what the gate held.
func (g *NotifyGate) Refresh(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	n, err := g.read(ctx)
	if err != nil {
		if errorx.IsKind(err, errorx.KindUnauthenticated) {
			g.Reset()
		}
		return err
	}
	g.mu.Lock()
	g.current = n
	g.mu.Unlock()
	return nil
}

// Run reads the settings again until ctx ends, and reports each failed
// read to failed, a person who is not signed in excepted: they have no
// settings to read.
func (g *NotifyGate) Run(ctx context.Context, sleep place.Sleep, failed func(error)) {
	for sleep(ctx, gateEvery) == nil {
		if err := g.Refresh(ctx); err != nil && ctx.Err() == nil && !errorx.IsKind(err, errorx.KindUnauthenticated) {
			failed(err)
		}
	}
}

// Set turns one kind on or off with the account, honours what it kept
// from now on, and answers it.
func (g *NotifyGate) Set(ctx context.Context, kind account.NotificationKind, on bool) (account.Notifications, error) {
	kept, err := g.save(ctx, kind, on)
	if err != nil {
		return account.Notifications{}, err
	}
	g.mu.Lock()
	g.current = kept
	g.mu.Unlock()
	return kept, nil
}

// Get reads the settings from the account and honours them.
func (g *NotifyGate) Get(ctx context.Context) (account.Notifications, error) {
	if err := g.Refresh(ctx); err != nil {
		return account.Notifications{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.current, nil
}
