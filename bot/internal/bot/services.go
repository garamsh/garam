package bot

import (
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// Services answers the services the Bot's declaration names in permissions.services, which a session
// presents to the harness (interface 2's SVC-1). A service is reached through the egress gateway's
// connection of its name, so the runtime holds, exchanges and writes no token for it.
func (w *Workspace) Services() []v1alpha1.ServicePermission {
	return w.cfg.Services
}
