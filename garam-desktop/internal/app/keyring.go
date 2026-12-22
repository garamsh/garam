package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
)

// keyringAsker is embedded by a service whose steps of the person's own
// need the keyring open.
type keyringAsker struct {
	ask func(context.Context) error
}

func (k *keyringAsker) setAsk(ask func(context.Context) error) { k.ask = ask }

// askKeyring has the person unlock a locked keyring, and answers why it
// stays locked.
func (k *keyringAsker) askKeyring(ctx context.Context) error {
	if k.ask == nil {
		return nil
	}
	return k.ask(ctx)
}

// WithKeyringAsk has s ask the person to unlock the keyring, with ask,
// before a step of theirs that needs it. It is a function rather than a
// method so the page's bindings do not carry it.
func WithKeyringAsk[S interface {
	setAsk(func(context.Context) error)
}](s S, ask func(context.Context) error) S {
	s.setAsk(ask)
	return s
}

// Waiter is work a locked keyring holds back.
type Waiter struct {
	// Waits reports whether the work is held back now. It reads no
	// keyring.
	Waits func() bool
	// Resume does the work, without asking the person.
	Resume func(context.Context) error
}

// CoworkWaiter opens s where a locked keyring holds it shut.
func CoworkWaiter(s *CoworkPageService) Waiter {
	return Waiter{
		Waits:  func() bool { return errors.Is(s.own.Locked(), page.ErrLocked) },
		Resume: s.open,
	}
}

// GatewayWaiter brings the egress gateway in step where a locked
// keyring held that back.
func GatewayWaiter(secrets secret.Service) Waiter {
	return Waiter{Waits: secrets.GatewayWaits, Resume: secrets.SyncGateway}
}

// WhenUnlocked resumes each waiter once the keyring is unlocked, in the
// app's prompt or outside it. While one waits it reads locked every
// interval, which shows no prompt. It returns when ctx ends, or where
// there is no Secret Service to wait on.
func WhenUnlocked(ctx context.Context, locked func() (bool, error),
	sleep func(context.Context, time.Duration) error, interval time.Duration, waiters ...Waiter) {
	// tried is one try per unlocking, so a waiter that an open keyring
	// does not satisfy is not tried again and again.
	tried := make([]bool, len(waiters))
	for sleep(ctx, interval) == nil {
		var waiting []int
		for i, w := range waiters {
			if w.Waits() {
				waiting = append(waiting, i)
			} else {
				tried[i] = false
			}
		}
		if len(waiting) == 0 {
			continue
		}
		shut, err := locked()
		if errors.Is(err, secretservice.ErrNoKeyring) {
			return
		}
		if err != nil || shut {
			clear(tried)
			continue
		}
		for _, i := range waiting {
			if tried[i] {
				continue
			}
			tried[i] = true
			if err := waiters[i].Resume(ctx); err != nil {
				slog.WarnContext(ctx, "the unlocked keyring did not resume what waited for it", "error", err)
			}
		}
	}
}
