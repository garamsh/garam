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
	// DeveloperModeKnown says the daemon serves a release that answers
	// DeveloperMode; an earlier one is not read as having it off.
	DeveloperModeKnown bool `json:"developerModeKnown"`
	// DeveloperMode is whether the host sandbox's workspaces run with
	// no sandbox (PLACE-2), where DeveloperModeKnown.
	DeveloperMode bool `json:"developerMode"`
	// KeepsSandboxed says the daemon runs a Bot that requires a sandbox
	// in no workspace without one (OBJ-10).
	KeepsSandboxed bool `json:"-"`
}

// developerModeSince is the release whose place answer holds
// developerMode (PLACE-2).
const developerModeSince = "0.14.0"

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
	status := DaemonStatus{Version: versions.Daemon.Version, Kind: held.Kind, Providers: providers}
	for _, v := range versions.Versions {
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, developerModeSince) {
			status.DeveloperModeKnown, status.DeveloperMode = true, held.DeveloperMode
		}
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, sandboxRequiredSince) {
			status.KeepsSandboxed = true
		}
	}
	return status, nil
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
