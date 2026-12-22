package bottoken

import (
	"context"
	"time"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// Applied is a Bot the connector applied from a declaration it holds: the declaration's identifier, and
// the UID of the object the connector made for it.
type Applied struct {
	DeclarationID string
	UID           string
	// GRN is the Bot's GRN where garam named it (DECL-19), and empty where its declaration identifier makes it.
	GRN string
}

// Bots answers the Bots the connector applied, from what it holds of its own writes. No object's marker
// is read for it, as any writer of the namespace may set one.
type Bots interface {
	// Applied answers the Bot the connector applied at bot, and false where it applied none there or no
	// longer holds the declaration.
	Applied(bot Bot) (Applied, bool)
}

// Pod is the Pod a credential is bound to as the API server holds it.
type Pod struct {
	UID string
	// ServiceAccount is the ServiceAccount the Pod runs under.
	ServiceAccount string
	// BotUID is the UID of the Bot whose StatefulSet controls the Pod, and empty where no Bot's does.
	BotUID string
	// Container is the containerID of the Pod's runtime container while that container runs, and empty
	// otherwise, as while it restarts. A container that restarts is a new instance, whose process pins a
	// key of its own, but only one that is known and started after the pinned one says so (CRED-3).
	Container string
	// Started is when that container started, and Restarts how often the Pod's has restarted.
	Started  time.Time
	Restarts int32
	// Deleting is a Pod the API server is deleting, whose credential is refused.
	Deleting bool
}

// run is the Pod's runtime container as a pin names it.
func (p Pod) run() keypins.Container {
	return keypins.Container{ID: p.Container, Started: p.Started.UTC(), Restarts: p.Restarts}
}

// Pods reads the Pods of the watched namespaces.
type Pods interface {
	// Pod answers the Pod namespace/name, and false where the namespace holds none.
	Pod(ctx context.Context, namespace, name string) (Pod, bool, error)
}
