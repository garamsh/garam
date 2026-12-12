package secret

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Requests runs the hub's permission check of a bot's use of a secret,
// asking the owner for the grant it lacks, and closes the requests for
// a secret that is gone, so none is granted to another of its
// identifier; message.Service is one.
type Requests interface {
	UseSecret(ctx context.Context, bot, secret string) error
	// ReachSite says whether bot may reach host, which only an
	// organization the bot is registered with can refuse.
	ReachSite(ctx context.Context, bot, host string) error
	DeclineAll(ctx context.Context, action permission.Action, resource string) error
}
