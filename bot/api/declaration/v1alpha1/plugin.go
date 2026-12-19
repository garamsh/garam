package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Plugin is one extension layer a bot's workspaces carry: a devcontainer Feature built into a plugin
// artifact, named by its digest, and whether it is on (PLUG-1, bot ADR 0098).
type Plugin struct {
	// Name is the Feature's id, as the plugin's config blob names it. It is unique within the bot.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9_.]*[a-z0-9])?$`
	Name string `json:"name"`

	// Ref is the built plugin's OCI reference, pinned by its manifest's digest:
	// <registry>/<repository>@sha256:<64 hex digits>. A tag is resolved to it when the bot is saved.
	// +kubebuilder:validation:MaxLength=512
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?(/[a-z0-9]+([._-][a-z0-9]+)*)+@sha256:[0-9a-f]{64}$`
	Ref string `json:"ref"`

	// Version is the tag that was chosen, which Ref's digest was resolved from. It is shown and kept;
	// the place reads Ref alone.
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`
	Version string `json:"version"`

	// Options are the Feature's option values, by the option's name.
	// +optional
	// +kubebuilder:validation:MaxProperties=32
	Options map[string]string `json:"options,omitempty"`

	// Enabled is whether the plugin is on. Turning it off, or leaving the plugin out, takes it off the
	// workspaces.
	Enabled bool `json:"enabled"`
}

// PluginState is what a place answers of one plugin in one workspace (PLUG-2).
type PluginState string

// The states of a plugin, as mvmd's node agent answers them (mvmd ADR 0122 item 10). A release may add
// one, and a reader that does not know it shows it as it is.
const (
	// PluginPulling is a plugin whose layers are being pulled.
	PluginPulling PluginState = "Pulling"
	// PluginApplied is a plugin merged into the workspace.
	PluginApplied PluginState = "Applied"
	// PluginDisabled is a plugin that is off.
	PluginDisabled PluginState = "Disabled"
	// PluginRestartRequired is a plugin that waits for a restart of its workspace (PLUG-3).
	PluginRestartRequired PluginState = "RestartRequired"
	// PluginFailed is a plugin the place could not apply, such as one whose signature is not trusted.
	PluginFailed PluginState = "Failed"
)

// PluginStatus is one plugin's state in one of the bot's workspaces.
type PluginStatus struct {
	// Attachment is the workspace's attachment name in spec.workspaces.
	Attachment string `json:"attachment"`
	// Name is the plugin's name in spec.plugins.
	Name string `json:"name"`
	// Digest is the digest of the plugin the workspace holds.
	// +optional
	Digest string      `json:"digest,omitempty"`
	State  PluginState `json:"state"`
	// Reason is a CamelCase word that says why the plugin is in its state, and Message the place's
	// display text.
	// +optional
	Reason string `json:"reason,omitempty"`
	// +optional
	Message string `json:"message,omitempty"`
	// Since is when the plugin entered its state.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`
}
