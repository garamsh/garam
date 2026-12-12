package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// DaemonStatus is what the PC's daemon says of itself: its own release,
// the kind of place it keeps and how its workspace providers stand.
type DaemonStatus struct {
	// Version is the daemon's own build.
	Version string `json:"version"`
	// Kind is the place's kind, as the daemon names it.
	Kind string `json:"kind"`
	// Providers are the workspace providers the daemon links.
	Providers []v1alpha1.Provider `json:"providers"`
}

// Daemon reads the daemon's discovery and its place, and answers the
// daemon's own words. A daemon that serves no release this client
// speaks is ErrUnsupported, as with every other call.
func (c *Client) Daemon(ctx context.Context) (DaemonStatus, error) {
	if err := c.Check(ctx); err != nil {
		return DaemonStatus{}, err
	}
	var versions v1alpha1.Versions
	if err := c.read(ctx, v1alpha1.VersionsPath, &versions); err != nil {
		return DaemonStatus{}, err
	}
	var held v1alpha1.Place
	if err := c.read(ctx, v1alpha1.Prefix+"/place", &held); err != nil {
		return DaemonStatus{}, err
	}
	providers := held.Providers
	if providers == nil {
		providers = []v1alpha1.Provider{}
	}
	return DaemonStatus{Version: versions.Daemon.Version, Kind: held.Kind, Providers: providers}, nil
}

// read GETs path and decodes the answer into into.
func (c *Client) read(ctx context.Context, path string, into any) error {
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if a.status != http.StatusOK {
		return a.failure(http.MethodGet, path)
	}
	if err := json.Unmarshal(a.body, into); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}
