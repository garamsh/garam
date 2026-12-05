package bottoken

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

// Binder keeps the daemon's `garam` binding naming one server.
type Binder struct {
	bindings Bindings
	want     Binding
}

// NewBinder answers a Binder that keeps want.
func NewBinder(bindings Bindings, want Binding) *Binder {
	return &Binder{bindings: bindings, want: want}
}

// Ensure writes the binding where the daemon does not hold it as
// wanted.
func (b *Binder) Ensure(ctx context.Context) error {
	held, ok, err := b.bindings.Binding(ctx, BindingName)
	if err != nil {
		return errorx.Wrap(err, "read the garam binding")
	}
	if ok && held == b.want {
		return nil
	}
	if err := b.bindings.PutBinding(ctx, BindingName, b.want); err != nil {
		return errorx.Wrap(err, "write the garam binding")
	}
	return nil
}
