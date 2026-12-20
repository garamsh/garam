package sandboxworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// The annotations by which a Sandbox carries its plugins (garamsh/sandbox-capabilities, bot
// ADR 0098). The caller writes the list and the restart's word; the sandbox implementation writes the rest.
const (
	// annotationPlugins is the whole list of plugins the Sandbox wants now, which replaces its
	// template's.
	annotationPlugins = "sandbox.garam.sh/plugins"
	// annotationPluginsStatus is each plugin's state, as the node agent last wrote it.
	annotationPluginsStatus = "sandbox.garam.sh/plugins-status"
	// annotationRestartRequested is the caller's word to restart the workspace, a new value each time.
	annotationRestartRequested = "sandbox.garam.sh/restart-requested"
	// annotationRestartObserved is the value of annotationRestartRequested the node agent last acted on.
	annotationRestartObserved = "sandbox.garam.sh/restart-observed"
)

// Plugin is one entry of a Sandbox's plugin list: a built plugin's Feature id, its digest-pinned OCI
// reference, its option values, and whether it is on.
type Plugin struct {
	Name    string            `json:"name"`
	Ref     string            `json:"ref"`
	Options map[string]string `json:"options,omitempty"`
	Enabled bool              `json:"enabled"`
}

// PluginState is one plugin's state in a Sandbox, as the sandbox implementation writes it: State is one of
// Pulling, Applied, Disabled, RestartRequired and Failed, or a later release's.
type PluginState struct {
	Name    string    `json:"name"`
	Digest  string    `json:"digest,omitempty"`
	State   string    `json:"state"`
	Reason  string    `json:"reason,omitempty"`
	Message string    `json:"message,omitempty"`
	Since   time.Time `json:"since,omitzero"`
}

// Plugins is what a Sandbox says of its plugins: the list it wants, each plugin's state, and the
// restart's word as asked and as acted on.
type Plugins struct {
	Wanted []Plugin
	// Known is whether the Sandbox holds a list of its own; without one it wants its template's.
	Known  bool
	States []PluginState
	// RestartRequested and RestartObserved are the two annotations' values, empty where absent.
	RestartRequested string
	RestartObserved  string
}

// errPluginList is a plugin list annotation this release cannot read.
var errPluginList = errors.New("the plugin list is not readable")

// SetPlugins writes plugins as the whole list the workspace wants, an empty list included, which
// turns off every plugin its template gives. A list held that cannot be read is written over, since
// the caller's list is the whole of what the Sandbox wants. A list equal to the one held is not written again, so the
// Sandbox does not change for nothing (bot ADR 0098, PLUG-1).
func (p *Provider) SetPlugins(ctx context.Context, name v1alpha1.Name, plugins []Plugin) error {
	held, err := p.Plugins(ctx, name)
	if err != nil && !errors.Is(err, errPluginList) {
		return err
	}
	if plugins == nil {
		plugins = []Plugin{}
	}
	if err == nil && held.Known && samePlugins(held.Wanted, plugins) {
		return nil
	}
	raw, err := json.Marshal(plugins)
	if err != nil {
		return fmt.Errorf("encode the plugin list: %w", err)
	}

	return p.mergePatch(ctx, name, map[string]any{
		"metadata": map[string]any{"annotations": map[string]any{annotationPlugins: string(raw)}},
	})
}

// Plugins reads what the workspace's Sandbox says of its plugins. A state annotation the node agent
// wrote in a form this release cannot read is answered as no state, never as an error, since it is
// the node agent's to correct.
func (p *Provider) Plugins(ctx context.Context, name v1alpha1.Name) (Plugins, error) {
	sandbox, _, err := p.record(ctx, name)
	if err != nil {
		return Plugins{}, err
	}
	annotations := sandbox.GetAnnotations()
	read := Plugins{
		RestartRequested: annotations[annotationRestartRequested],
		RestartObserved:  annotations[annotationRestartObserved],
	}
	if raw, ok := annotations[annotationPlugins]; ok {
		if err := json.Unmarshal([]byte(raw), &read.Wanted); err != nil {
			return Plugins{}, fmt.Errorf("sandbox %s: decode its plugin list: %w: %w", name, errPluginList, err)
		}
		read.Known = true
	}
	if raw, ok := annotations[annotationPluginsStatus]; ok {
		var states []PluginState
		if json.Unmarshal([]byte(raw), &states) == nil {
			read.States = states
		}
	}

	return read, nil
}

// RequestRestart writes value as the workspace's restart word, where the Sandbox does not already
// hold it: the node agent restarts the workspace once for each value, keeping its root disk
// (garamsh/sandbox-capabilities). It is called only on the word of someone answerable for the workspace (PLUG-3).
func (p *Provider) RequestRestart(ctx context.Context, name v1alpha1.Name, value string) error {
	if value == "" {
		return fmt.Errorf("%w: a restart's word is not empty", v1alpha1.ErrInvalid)
	}
	held, err := p.Plugins(ctx, name)
	if err != nil {
		return err
	}
	if held.RestartRequested == value {
		return nil
	}

	return p.mergePatch(ctx, name, map[string]any{
		"metadata": map[string]any{"annotations": map[string]any{annotationRestartRequested: value}},
	})
}

// AdoptRestart writes value as both the restart's word and the word acted on, where the Sandbox holds
// neither: a workspace just made takes the Bot's standing word as already served, so it is not
// restarted once for a request made before it existed.
func (p *Provider) AdoptRestart(ctx context.Context, name v1alpha1.Name, value string) error {
	if value == "" {
		return fmt.Errorf("%w: a restart's word is not empty", v1alpha1.ErrInvalid)
	}
	held, err := p.Plugins(ctx, name)
	if err != nil && !errors.Is(err, errPluginList) {
		return err
	}
	if held.RestartRequested != "" || held.RestartObserved != "" {
		return nil
	}

	return p.mergePatch(ctx, name, map[string]any{
		"metadata": map[string]any{"annotations": map[string]any{
			annotationRestartRequested: value, annotationRestartObserved: value,
		}},
	})
}

func samePlugins(a, b []Plugin) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Ref != b[i].Ref || a[i].Enabled != b[i].Enabled ||
			!maps.Equal(a[i].Options, b[i].Options) {
			return false
		}
	}

	return true
}
