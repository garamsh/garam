package bottool

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// Secrets is the owner's secrets and the requests a bot sends with one,
// which the hub sends itself with the value the keyring holds.
// secret.Service is it.
type Secrets interface {
	List(ctx context.Context) ([]secret.Secret, error)
	Send(ctx context.Context, bot string, r secret.Request) (secret.Response, error)
}
