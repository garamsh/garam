package bottool

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// Secrets is the owner's secrets, the stand-ins the PC's egress gateway
// puts their values in for, and the requests a bot sends with one, which
// the hub sends itself with the value the keyring holds. secret.Service
// is it.
type Secrets interface {
	List(ctx context.Context) ([]secret.Secret, error)
	Bindings(ctx context.Context) (map[string][]secret.Binding, error)
	Send(ctx context.Context, bot string, r secret.Request) (secret.Response, error)
}
