package v1alpha1

// ScreenTarget is one screen a bot works through the daemon's `screen` tools: a browser, a phone or a
// desktop, with the hosts its traffic may reach (SCREEN-1, bot ADR 0106). The hosts are the target's
// own and are not permissions.egress, so a host a target reaches is not one the bot's engine reaches.
//
// +kubebuilder:validation:XValidation:rule="self.kind == 'desktop' ? has(self.placement) : !has(self.placement)",message="a desktop target names its placement, and no other target does"
type ScreenTarget struct {
	// Kind is what the target is.
	// +kubebuilder:validation:Enum=browser;android;ios;desktop
	Kind string `json:"kind"`

	// Placement is where a desktop target is: a virtual desktop of its own, or the PC's own session
	// (this desktop).
	// +optional
	// +kubebuilder:validation:Enum=virtual;thisDesktop
	Placement string `json:"placement,omitempty"`

	// Hosts are the hosts the target's traffic may reach, in the grammar of permissions.egress, each
	// named once. A target with none reaches no host.
	// +optional
	// +listType=map
	// +listMapKey=host
	// +kubebuilder:validation:MaxItems=64
	Hosts []EgressPermission `json:"hosts,omitempty"`

	// Enabled is whether the target is on.
	Enabled bool `json:"enabled"`
}

// The kinds of a screen target.
const (
	// ScreenBrowser is a browser, headless.
	ScreenBrowser = "browser"
	// ScreenAndroid is an Android phone.
	ScreenAndroid = "android"
	// ScreenIOS is an iOS phone.
	ScreenIOS = "ios"
	// ScreenDesktop is a desktop.
	ScreenDesktop = "desktop"
)

// The placements of a desktop target.
const (
	// ScreenVirtual is a virtual desktop of its own.
	ScreenVirtual = "virtual"
	// ScreenThisDesktop is the PC's own session.
	ScreenThisDesktop = "thisDesktop"
)
