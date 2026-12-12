package containerworkspace

import (
	"context"
	"fmt"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// labelLogin is the label a container made before bot ADR 0077 carries where it mounts the place's
// login folder or a token folder of its own. The provider no longer makes it: a container workspace
// gets no Claude login from the daemon, so a container that carries it is stale.
const labelLogin = labelPrefix + "login"

// staleLogin reports whether a container mounts a login or token folder the daemon gave it before a
// container workspace was given none.
func staleLogin(labels map[string]string) bool { return labels[labelLogin] != "" }

// refuseLogin refuses a workspace that mounts a login folder, and stops it: an engine takes no mount
// from a container, so the workspace is deleted to be made again.
func (p *Provider) refuseLogin(ctx context.Context, name v1alpha1.Name, c container.InspectResponse) error {
	if !staleLogin(c.Config.Labels) {
		return nil
	}
	if err := p.stopContainer(ctx, c.ID); err != nil {
		return err
	}

	return fmt.Errorf("%w: %s was made with a login folder the daemon no longer gives: delete it", v1alpha1.ErrConflict, name)
}

// CutOffLogins stops the place's running workspaces that mount a login or token folder the daemon
// gave them before bot ADR 0077, so that the credential leaves them while they still run.
func (p *Provider) CutOffLogins(ctx context.Context) error {
	listed, err := p.engine.ContainerList(ctx, client.ContainerListOptions{Filters: make(client.Filters).Add("label", labelPlace+"="+p.cfg.Place)})
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	for _, item := range listed.Items {
		if !staleLogin(item.Labels) {
			continue
		}
		if err := p.stopContainer(ctx, item.ID); err != nil {
			return err
		}
	}

	return nil
}
