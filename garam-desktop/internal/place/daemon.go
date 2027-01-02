package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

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
	// Unisolated are the Bots whose isolation the person turned off, in
	// order (OBJ-12). The place's DeveloperMode is true while it holds
	// one (PLACE-2), so what asks of one bot asks Unsandboxed.
	Unisolated []string `json:"unisolated,omitempty"`
	// BotsMemory is the limit of all Bots' memory together, nil where
	// the daemon holds them to none or serves no such release (PLACE-4).
	BotsMemory *v1alpha1.BotsMemory `json:"botsMemory,omitempty"`
	// KeepsSandboxed says the daemon runs a Bot that requires a sandbox
	// in no workspace without one (OBJ-10).
	KeepsSandboxed bool `json:"-"`
	// Behind are the Bots whose workspaces another version than the
	// daemon's still runs, in order: each moves once its task has ended
	// (WS-3).
	Behind []string `json:"behind,omitempty"`
	// Run is the running host child, another at each start of the daemon,
	// empty while none runs. The daemon has run as it does now since
	// Since at the latest: DeveloperMode is fixed for its run (PLACE-2).
	Run   string    `json:"-"`
	Since time.Time `json:"-"`
}

// Unsandboxed says whether bot runs with no sandbox, where
// DeveloperModeKnown: its own isolation is off, or the daemon is in the
// developer mode that runs them all so. The daemon turns no one bot's
// isolation off in that mode, so a Bot named says it is not on.
func (d DaemonStatus) Unsandboxed(bot string) bool {
	if len(d.Unisolated) > 0 {
		return slices.Contains(d.Unisolated, bot)
	}
	return d.DeveloperMode
}

// unisolatedSince is the release whose Bots say whether their isolation
// is off (OBJ-12).
const unisolatedSince = "0.57.0"

// workspaceVersionSince is the release whose workspaces say which
// version runs them (WS-3).
const workspaceVersionSince = "0.43.0"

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
	err := c.read(ctx, v1alpha1.Prefix+"/place", &held)
	if err != nil {
		return DaemonStatus{}, err
	}
	providers := held.Providers
	if providers == nil {
		providers = []v1alpha1.Provider{}
	}
	status := DaemonStatus{Version: versions.Daemon.Version, Kind: held.Kind, Providers: providers, Behind: []string{},
		BotsMemory: held.BotsMemory,
		Run:        held.Host.Instance, Since: held.Host.Since}
	for _, v := range versions.Versions {
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, developerModeSince) {
			status.DeveloperModeKnown, status.DeveloperMode = true, held.DeveloperMode
		}
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, sandboxRequiredSince) {
			status.KeepsSandboxed = true
		}
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, unisolatedSince) && held.DeveloperMode {
			if status.Unisolated, err = c.unisolated(ctx); err != nil {
				return DaemonStatus{}, err
			}
			// The place was read first: the last such Bot may have been
			// isolated since, and no name would read as every Bot.
			if len(status.Unisolated) == 0 {
				var now v1alpha1.Place
				if err := c.read(ctx, v1alpha1.Prefix+"/place", &now); err != nil {
					return DaemonStatus{}, err
				}
				status.DeveloperMode = now.DeveloperMode
			}
		}
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, workspaceVersionSince) {
			if status.Behind, err = c.behind(ctx, status.Version); err != nil {
				return DaemonStatus{}, err
			}
		}
	}
	return status, nil
}

// botsMemorySince is the release whose place takes a limit of all
// Bots' memory (PLACE-4).
const botsMemorySince = "0.56.0"

// SetBotsMemory sets the limit of all Bots' memory together to limit
// bytes, 0 being the PC's own number again (PLACE-4).
func (c *Client) SetBotsMemory(ctx context.Context, limit uint64) error {
	if err := c.requires(ctx, botsMemorySince); err != nil {
		return err
	}
	body, err := json.Marshal(v1alpha1.BotsMemoryWrite{LimitBytes: &limit})
	if err != nil {
		return fmt.Errorf("write the limit: %w", err)
	}
	path := v1alpha1.Prefix + "/place/memory"
	a, err := sendBody(ctx, http.MethodPut, path, nil, nil, body)
	if err != nil {
		return err
	}
	if a.status != http.StatusOK {
		return a.failure(http.MethodPut, path)
	}
	return nil
}

// KeptWithoutEffect are the names of the Bots whose choice to turn
// isolation off is kept though it takes no effect now (OBJ-12), in order:
// a change of the Bot would bring it back. A daemon that does not say the
// choice is kept answers none.
func (c *Client) KeptWithoutEffect(ctx context.Context) ([]string, error) {
	return c.botsThat(ctx, func(e v1alpha1.Entry) bool { return e.IsolationOff && !e.Unisolatable })
}

// unisolated are the names of the Bots whose isolation is off.
func (c *Client) unisolated(ctx context.Context) ([]string, error) {
	return c.botsThat(ctx, func(e v1alpha1.Entry) bool { return e.Unisolated })
}

// botsThat are the names of the owner's Bots whose entry is so, in order.
func (c *Client) botsThat(ctx context.Context, so func(v1alpha1.Entry) bool) ([]string, error) {
	objects, err := c.list(ctx, v1alpha1.KindBot)
	if err != nil {
		return nil, err
	}
	var bots []string
	for key, e := range objects {
		if _, side := sideOf(e); !side && so(e) {
			bots = append(bots, strings.TrimPrefix(key, v1alpha1.KindBot+"/"))
		}
	}
	slices.Sort(bots)
	return bots, nil
}

// behind are the owner's Bots that a version other than version still
// runs, or a side Bot of theirs.
func (c *Client) behind(ctx context.Context, version string) ([]string, error) {
	var held struct {
		Items []v1alpha1.Workspace `json:"items"`
	}
	if err := c.read(ctx, v1alpha1.Prefix+"/workspaces", &held); err != nil {
		return nil, err
	}
	objects, err := c.list(ctx, v1alpha1.KindBot)
	if err != nil {
		return nil, err
	}
	bots := []string{}
	for _, w := range held.Items {
		if w.Version == "" || w.Version == version || w.For.Kind != v1alpha1.KindBot {
			continue
		}
		name := w.For.Name
		if side, ok := sideOf(objects[v1alpha1.KindBot+"/"+name]); ok {
			name = side.Of
		}
		bots = append(bots, name)
	}
	slices.Sort(bots)
	return slices.Compact(bots), nil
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
