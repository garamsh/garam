package bottoken

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/lib/errorx"
)

// Binding is a controller binding (interface 12 BIND-1). This connector
// sets BotTokenURL and Trust, and carries the rest over as it read it.
type Binding struct {
	BotTokenURL string
	// Trust is the PEM roots BotTokenURL chains to.
	Trust            string
	MessageSourceURL string
	MessageJWKS      json.RawMessage
	ToolBrokerURL    string
	// Revision is the one read, empty for a binding not held yet.
	Revision string
	// FromFile is a binding of the daemon's configuration (BIND-3).
	FromFile bool
}

var (
	// ErrBindingChanged is a write refused because the binding is no
	// longer the one read.
	ErrBindingChanged = errorx.New(errorx.KindFailedPrecondition,
		"bottoken: the binding changed since it was read")
	// ErrBindingReadOnly is a write to a binding of the daemon's
	// configuration.
	ErrBindingReadOnly = errorx.New(errorx.KindFailedPrecondition,
		"bottoken: the binding is the daemon's configuration's")
)

// Bindings is the daemon's controller bindings (interface 12 BIND-1,
// BIND-2).
type Bindings interface {
	// Binding answers the binding of that name, and false where none.
	Binding(ctx context.Context, name string) (Binding, bool, error)
	// PutBinding creates the binding where its Revision is empty, and
	// otherwise replaces that revision of it.
	PutBinding(ctx context.Context, name string, binding Binding) error
	// DeleteBinding removes the binding of that name (BIND-4). A
	// binding the daemon does not hold is already gone.
	DeleteBinding(ctx context.Context, name string) error
}
