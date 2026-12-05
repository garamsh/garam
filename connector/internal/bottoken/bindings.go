package bottoken

import "context"

// Binding is a controller binding as far as this connector writes it.
type Binding struct {
	BotTokenURL string
	// Trust is the PEM roots BotTokenURL chains to.
	Trust string
}

// Bindings is the daemon's controller bindings (interface 12 BIND-1,
// BIND-2).
type Bindings interface {
	// Binding answers the binding of that name, and false where none.
	Binding(ctx context.Context, name string) (Binding, bool, error)
	PutBinding(ctx context.Context, name string, binding Binding) error
}
