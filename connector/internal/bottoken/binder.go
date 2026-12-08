package bottoken

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/garamsh/garam/lib/errorx"
)

// writeAttempts bounds how often a binding that keeps changing under
// the write is read again.
const writeAttempts = 3

// Binder keeps the daemon's `garam` binding naming one server.
type Binder struct {
	bindings Bindings
	url      string
	trust    string
	log      *slog.Logger
	// reported logs a binding this connector cannot write once.
	reported sync.Once
}

// NewBinder answers a Binder that keeps the binding naming the server
// at url, whose certificate chains to trust.
func NewBinder(bindings Bindings, url, trust string,
	log *slog.Logger) *Binder {
	return &Binder{bindings: bindings, url: url, trust: trust, log: log}
}

// Ensure writes the binding where the daemon does not hold it as
// wanted. A binding of the daemon's configuration is left as it is and
// reported: the daemon holds it, so declarations can still be applied.
func (b *Binder) Ensure(ctx context.Context) error {
	var err error
	for range writeAttempts {
		held, ok, readErr := b.bindings.Binding(ctx, BindingName)
		if readErr != nil {
			return errorx.Wrap(readErr, "read the garam binding")
		}
		if ok && held.BotTokenURL == b.url && held.Trust == b.trust {
			return nil
		}
		if held.FromFile {
			b.readOnly()
			return nil
		}
		held.BotTokenURL, held.Trust = b.url, b.trust
		err = b.bindings.PutBinding(ctx, BindingName, held)
		switch {
		case errors.Is(err, ErrBindingChanged):
			continue
		case errors.Is(err, ErrBindingReadOnly):
			b.readOnly()
			return nil
		case err != nil:
			return errorx.Wrap(err, "write the garam binding")
		}
		return nil
	}
	return errorx.Wrap(err, "write the garam binding")
}

func (b *Binder) readOnly() {
	b.reported.Do(func() {
		b.log.Error("the daemon's configuration defines the garam binding, "+
			"so no bot gets a token from this connector; remove it from "+
			"the daemon's configuration", "binding", BindingName)
	})
}

// Delete removes the daemon's `garam` binding, so a place the connector
// is no longer registered at stops answering the desktop app as
// connected. BIND-4 refuses it while an object still names the binding,
// so the connector's objects go first.
func (b *Binder) Delete(ctx context.Context) error {
	if err := b.bindings.DeleteBinding(ctx, BindingName); err != nil {
		return errorx.Wrap(err, "delete the garam binding")
	}
	return nil
}
