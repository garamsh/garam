package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Bot is one bot: who it is, the agent harness it works with, the workspaces it attaches and what
// it is permitted to do.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories=garam
// +kubebuilder:printcolumn:name="Harness",type=string,JSONPath=`.spec.agent.harness`
// +kubebuilder:printcolumn:name="Placement",type=string,JSONPath=`.spec.placement`
// +kubebuilder:printcolumn:name="Running",type=string,JSONPath=`.status.conditions[?(@.type=="Running")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
// +kubebuilder:metadata:annotations="bot.garam.sh/spec-release.v1alpha1=0.21.0"
type Bot struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec BotSpec `json:"spec"`
	// +optional
	Status BotStatus `json:"status,omitzero"`
}

// BotSpec is the declared state of a Bot.
//
// +kubebuilder:validation:XValidation:rule="!has(self.agent.confined) || !self.agent.confined || !has(self.screenTargets) || self.screenTargets.size() == 0",message="a confined bot works at no screen"
// +kubebuilder:validation:XValidation:rule="!has(self.agent.confined) || !self.agent.confined || !has(self.permissions) || !has(self.permissions.internet) || self.permissions.internet != 'Open'",message="a confined bot reaches the hosts it names alone"
// +kubebuilder:validation:XValidation:rule="(has(self.agent.confined) && self.agent.confined) == (has(oldSelf.agent.confined) && oldSelf.agent.confined)",message="whether a bot is confined does not change: make another bot"
// +kubebuilder:validation:XValidation:rule="has(self.worksFor) == has(oldSelf.worksFor) && (!has(self.worksFor) || self.worksFor == oldSelf.worksFor)",message="which bot a bot works for does not change: make another bot"
type BotSpec struct {
	Persona Persona `json:"persona"`
	Agent   Agent   `json:"agent"`

	// Workspaces are the workspaces the bot works in, each under a name unique within the bot.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=16
	Workspaces []WorkspaceAttachment `json:"workspaces,omitempty"`

	// +optional
	Permissions Permissions `json:"permissions,omitzero"`

	// Placement is whether the bot shares a pod with other bots of its namespace or has one of its
	// own.
	// +optional
	// +kubebuilder:default=Shared
	Placement Placement `json:"placement,omitempty"`

	// WorkspaceStart is when someone answerable for the bot last asked that a workspace its place
	// stopped on its own run again. The place starts such a workspace only where this is after the
	// stop, so a stop that came after the word stays (START-1). Added in release 0.13.0.
	// +optional
	WorkspaceStart *metav1.Time `json:"workspaceStart,omitempty"`

	// WorkspaceStop is when someone answerable for the bot last asked that it stop. Where it is not
	// before WorkspaceStart the bot is paused: nothing runs it, and its workspaces are stopped with
	// their data kept, until a later WorkspaceStart (PAUSE-1, bot ADR 0154). Added in release 0.20.0.
	// +optional
	WorkspaceStop *metav1.Time `json:"workspaceStop,omitempty"`

	// Plugins are the extension layers the bot's workspaces carry over their image, each a built
	// devcontainer Feature named once (PLUG-1, bot ADR 0098). Added in release 0.15.0.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=16
	Plugins []Plugin `json:"plugins,omitempty"`

	// WorkspaceRestart is when someone answerable for the bot last asked that its workspaces restart,
	// so a plugin that waits for a restart is applied (PLUG-3). The place restarts a workspace once
	// for each value and never on its own. Added in release 0.15.0.
	// +optional
	WorkspaceRestart *metav1.Time `json:"workspaceRestart,omitempty"`

	// ScreenTargets are the screens the bot works through the daemon's screen tools, each named once
	// by its kind and placement (SCREEN-1, bot ADR 0106). Added in release 0.16.0.
	// +optional
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:XValidation:rule="self.all(a, self.filter(b, b.kind == a.kind && (has(a.placement) ? a.placement : '') == (has(b.placement) ? b.placement : '')).size() == 1)",message="a kind and placement is named once"
	ScreenTargets []ScreenTarget `json:"screenTargets,omitempty"`

	// WorksFor is the bot of its place that the bot works for: it is run, held and deleted with that
	// bot, and does one piece of its work in a workspace of its own. It never changes (WORK-1, bot ADR
	// 0158). Added in release 0.21.0.
	// +optional
	WorksFor *WorksFor `json:"worksFor,omitempty"`
}

// WorksFor names the bot that a bot works for, and as what.
type WorksFor struct {
	// Bot is that bot's name.
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	Bot string `json:"bot"`

	As WorksAs `json:"as"`
}

// WorksAs is what a bot works for another as.
//
// +kubebuilder:validation:Enum=Chat;Worker
type WorksAs string

const (
	// WorksAsChat is another conversation of the bot worked for, which shares that bot's home.
	WorksAsChat WorksAs = "Chat"
	// WorksAsWorker is a piece of work that the bot worked for handed over, with a home of its own.
	WorksAsWorker WorksAs = "Worker"
)

// Persona is who the bot is: its whole definition, which the place writes into its home at every
// task's start (ADR 0074).
//
// +kubebuilder:validation:XValidation:rule="!has(self.config) || self.config.map(f, size(bytes(f.content))).sum() <= 196608",message="the config's files hold at most 192 KiB of UTF-8 together"
type Persona struct {
	// Role is the bot's role in its organization, in a few words.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	Role string `json:"role"`

	// Instructions are the bot's standing instructions, as text.
	// +optional
	// +kubebuilder:validation:MaxLength=65536
	Instructions string `json:"instructions,omitempty"`

	// Soul is the bot's identity and way of working, as text, written as SOUL.md in its home: at most
	// 64 KiB of UTF-8, with no control character but tab, line feed and carriage return (DEF-1).
	// Added in release 0.9.0.
	// +optional
	// +kubebuilder:validation:MaxLength=65536
	// +kubebuilder:validation:Pattern=`^[^\x00-\x08\x0B\x0C\x0E-\x1F\x7F]*$`
	// +kubebuilder:validation:XValidation:rule="size(bytes(self)) <= 65536",message="the soul holds at most 64 KiB of UTF-8"
	Soul string `json:"soul,omitempty"`

	// Config is files of the declared harness's own configuration, each by its path relative to the
	// harness's configuration folder, in that harness's format (DEF-2). Added in release 0.9.0.
	// +optional
	// +listType=map
	// +listMapKey=path
	// +kubebuilder:validation:MaxItems=64
	Config []ConfigFile `json:"config,omitempty"`
}

// ConfigFile is one file of a Persona's Config.
type ConfigFile struct {
	// Path is relative to the harness's configuration folder; no component of it starts with a dot.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*$`
	Path string `json:"path"`

	// Content is the file's text: at most 64 KiB of UTF-8, with no control character but tab, line
	// feed and carriage return.
	// +kubebuilder:validation:MaxLength=65536
	// +kubebuilder:validation:Pattern=`^[^\x00-\x08\x0B\x0C\x0E-\x1F\x7F]*$`
	// +kubebuilder:validation:XValidation:rule="size(bytes(self)) <= 65536",message="a config file holds at most 64 KiB of UTF-8"
	Content string `json:"content"`
}

// Agent is the harness the bot works with.
type Agent struct {
	// Harness names an implementation of garam-bot's agent interface, such as claude-code or codex.
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Harness string `json:"harness"`

	// Model names the model the harness runs, in the harness's own words, such as a Claude model's
	// name. Empty means the harness's own default. A harness that cannot choose a model refuses a
	// non-empty value rather than ignoring it (MODEL-1). Added in release 0.7.0.
	// +optional
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._:/\[\]-]*$`
	Model string `json:"model,omitempty"`

	// WorkerModel names the model the harness runs for a task, in the harness's own words. Empty
	// means the task runs on Model. A harness that cannot choose a model refuses a non-empty value
	// rather than ignoring it (WMODEL-1). Added in release 0.8.0.
	// +optional
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._:/\[\]-]*$`
	WorkerModel string `json:"workerModel,omitempty"`

	// Accounts lists, in order, the ids of the AI accounts of the place the harness may use. Empty
	// means every account of the place, in the place's order. The daemon uses the account the place
	// has in use where the list is empty or names it, and else the first of the list (ACCT-1). Added in
	// release 0.8.0.
	// +optional
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:items:MaxLength=63
	// +kubebuilder:validation:items:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Accounts []string `json:"accounts,omitempty"`

	// Auth says how the harness reaches its model: subscription, a login of an account the person
	// signed in, or apiKey, a key the place holds. Absent, a PC decides from its own login for the
	// harness, and an organization's cluster uses an API key (AUTH-1). Added in release 0.10.0.
	// +optional
	Auth AgentAuth `json:"auth,omitempty"`

	// PaidKeys allows the harness to use an account that is a paid API key, where its list names
	// one or the place's order reaches one. Absent or false, a key is never used (ACCT-2). Added in
	// release 0.8.0.
	// +optional
	PaidKeys bool `json:"paidKeys,omitempty"`

	// Confined has the harness work with its tool servers and its skills alone: no built-in tool that
	// runs a program, touches a file or reaches the web, no hook or command of a skill, and no memory.
	// The bot's tasks are the turns of one conversation (CONF-1, bot ADR 0115). Added in release 0.17.0.
	// +optional
	Confined bool `json:"confined,omitempty"`
}

// WorkspaceAttachment attaches one workspace to the bot, either an existing Workspace by reference
// or a new one made from a template.
//
// +kubebuilder:validation:XValidation:rule="has(self.ref) != has(self.template)",message="exactly one of ref and template is set"
type WorkspaceAttachment struct {
	// Name is the attachment's name within the bot.
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Name string `json:"name"`

	// +optional
	Ref *WorkspaceRef `json:"ref,omitempty"`

	// +optional
	Template *WorkspaceTemplate `json:"template,omitempty"`
}

// WorkspaceRef attaches an existing Workspace in the bot's namespace.
type WorkspaceRef struct {
	// Name is the Workspace's name.
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	Name string `json:"name"`

	// +optional
	// +kubebuilder:default=Exclusive
	Access Access `json:"access,omitempty"`
}

// WorkspaceTemplate makes a workspace for the bot alone.
type WorkspaceTemplate struct {
	// Resources are what the workspace asks for, each value left out being the place's default
	// (RES-1). Added in release 0.18.0.
	// +optional
	Resources ResourceRequests `json:"resources,omitzero"`

	Lifetime Lifetime `json:"lifetime"`
}

// Internet is how far a bot reaches beside the hosts it names (INET-1).
// +kubebuilder:validation:Enum=Open;Listed
type Internet string

const (
	// InternetOpen is every public address the place opens, beside permissions.egress.
	InternetOpen Internet = "Open"
	// InternetListed is the hosts of permissions.egress alone.
	InternetListed Internet = "Listed"
)

// AgentAuth is how a bot's harness reaches its model (AUTH-1).
// +kubebuilder:validation:Enum=subscription;apiKey
type AgentAuth string

const (
	// AuthSubscription is a login of an account the person signed in.
	AuthSubscription AgentAuth = "subscription"
	// AuthAPIKey is a key the place holds.
	AuthAPIKey AgentAuth = "apiKey"
)

// Access is how a bot holds a Workspace it attaches by reference.
// +kubebuilder:validation:Enum=Exclusive;SharedRead
type Access string

const (
	// AccessExclusive is the one bot that reads and writes the Workspace.
	AccessExclusive Access = "Exclusive"
	// AccessSharedRead is one of any number of bots that only read the Workspace.
	AccessSharedRead Access = "SharedRead"
)

// Lifetime is how long a workspace made from a template lives.
// +kubebuilder:validation:Enum=Session;Bot
type Lifetime string

const (
	// LifetimeSession makes a new workspace for each session and deletes it when the session ends.
	LifetimeSession Lifetime = "Session"
	// LifetimeBot keeps one workspace for as long as the Bot exists.
	LifetimeBot Lifetime = "Bot"
)

// Placement is where the bot's process runs.
// +kubebuilder:validation:Enum=Shared;Dedicated
type Placement string

const (
	// PlacementShared runs the bot in a pod with other bots of its namespace.
	PlacementShared Placement = "Shared"
	// PlacementDedicated runs the bot in a pod of its own.
	PlacementDedicated Placement = "Dedicated"
)

// Permissions are what the bot may do, enforced where the bot acts.
//
// +kubebuilder:validation:XValidation:rule="!has(self.tools) || self.tools.all(t, !has(t.secretRef) || (has(self.secrets) && t.secretRef in self.secrets))",message="a tool's secretRef is one of permissions.secrets"
type Permissions struct {
	// Tools are the tools the bot may call, each named once.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=64
	Tools []ToolPermission `json:"tools,omitempty"`

	// Secrets names the Secret keys the bot may use, in the bot's namespace.
	// +optional
	// +listType=set
	// +kubebuilder:validation:MaxItems=64
	Secrets []SecretKeyRef `json:"secrets,omitempty"`

	// Egress are the hosts the bot may reach, each named once. A confined bot, and one whose Internet is
	// Listed, reaches no other, and so none where Egress names none (CONF-1, INET-1).
	// +optional
	// +listType=map
	// +listMapKey=host
	// +kubebuilder:validation:MaxItems=64
	Egress []EgressPermission `json:"egress,omitempty"`

	// Internet is Open, for a bot that reaches any public address beside Egress, or Listed, for one
	// that reaches Egress alone, none where Egress is empty. Absent, the place decides (INET-1).
	// Added in release 0.18.0.
	// +optional
	Internet Internet `json:"internet,omitempty"`

	// Services are the services the bot's workspace reaches with their own clients, each named once
	// (SVC-1). Added in release 0.6.0.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=8
	Services []ServicePermission `json:"services,omitempty"`
}

// ServicePermission is one service the bot's workspace reaches directly, under the bot's own
// identity, with a short-lived token of the service's audience the place obtains (SVC-2).
type ServicePermission struct {
	// Name is the service, which says how the workspace presents it.
	// +kubebuilder:validation:Enum=codehub
	Name string `json:"name"`

	// Server is the service's deployment: an https URL in the form of a tool's server.
	// +kubebuilder:validation:MaxLength=2048
	// +kubebuilder:validation:XValidation:rule="!self.matches('^https://(([^/:]*[.])?localhost|[^/:]*[.](svc|cluster[.]local|internal))([:/].*)?$')",message="the URL names a host of the place's own network: localhost, *.svc, *.cluster.local or *.internal"
	// +kubebuilder:validation:Pattern=`^https://([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)*[a-z]([-a-z0-9]*[a-z0-9])?(:([1-9][0-9]{0,3}|[1-5][0-9]{4}|6[0-4][0-9]{3}|65[0-4][0-9]{2}|655[0-2][0-9]|6553[0-5]))?(/[-._~%!$&'()*+,;=:@a-zA-Z0-9/]*)?$`
	Server string `json:"server"`

	// Audience is the audience the deployment accepts, which the place's exchange asks for.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[\x21-\x7e]+$`
	Audience string `json:"audience"`

	// Scope are the scope tokens the place's exchange asks for, each once and as RFC 6749 spells
	// one (SVC-1). Added in release 0.18.0.
	// +required
	// +listType=set
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=32
	// +kubebuilder:validation:items:MaxLength=128
	// +kubebuilder:validation:items:Pattern=`^[\x21\x23-\x5b\x5d-\x7e]+$`
	Scope []string `json:"scope,omitempty"`
}

// ServiceCodehub is codehub, a code repository the workspace reaches with its CLI ch.
const ServiceCodehub = "codehub"

// ToolPermission is one tool the bot may call: an MCP server, and the credential the place adds to
// each call to it (TOOL-1). A tool with no credential is the controller mode.
//
// +kubebuilder:validation:XValidation:rule="!(has(self.secretRef) && has(self.federated))",message="a tool takes at most one of secretRef and federated"
// +kubebuilder:validation:XValidation:rule="!(has(self.secretRef) || has(self.federated)) || has(self.server)",message="a tool with a credential names its server"
type ToolPermission struct {
	// Name is the tool's name.
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Name string `json:"name"`

	// Server is the tool's MCP server, over MCP's Streamable HTTP transport: an https URL whose host is
	// a DNS name as an egress host is, never an IP literal nor a host of the place's own network
	// (localhost, *.svc, *.cluster.local, *.internal), with a port of 1 to 65535 where it names one, and
	// no credentials, query or fragment.
	// +optional
	// +kubebuilder:validation:MaxLength=2048
	// +kubebuilder:validation:XValidation:rule="!self.matches('^https://(([^/:]*[.])?localhost|[^/:]*[.](svc|cluster[.]local|internal))([:/].*)?$')",message="the URL names a host of the place's own network: localhost, *.svc, *.cluster.local or *.internal"
	// +kubebuilder:validation:Pattern=`^https://([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)*[a-z]([-a-z0-9]*[a-z0-9])?(:([1-9][0-9]{0,3}|[1-5][0-9]{4}|6[0-4][0-9]{3}|65[0-4][0-9]{2}|655[0-2][0-9]|6553[0-5]))?(/[-._~%!$&'()*+,;=:@a-zA-Z0-9/]*)?$`
	Server string `json:"server,omitempty"`

	// SecretRef is the Secret key whose value is the bearer token the place sends the server. It is
	// one of permissions.secrets.
	// +optional
	SecretRef SecretKeyRef `json:"secretRef,omitempty"`

	// Federated is the exchange at the tool's issuer that gives the token the place sends the server.
	// +optional
	Federated *FederatedCredential `json:"federated,omitempty"`
}

// FederatedCredential is an RFC 8693 token exchange at a tool's own issuer: the place presents a
// token of the bot's own identity, issued for Audience, and sends the server the token it is given.
type FederatedCredential struct {
	// TokenURL is the issuer's token endpoint: an https URL in the form of Server.
	// +kubebuilder:validation:MaxLength=2048
	// +kubebuilder:validation:XValidation:rule="!self.matches('^https://(([^/:]*[.])?localhost|[^/:]*[.](svc|cluster[.]local|internal))([:/].*)?$')",message="the URL names a host of the place's own network: localhost, *.svc, *.cluster.local or *.internal"
	// +kubebuilder:validation:Pattern=`^https://([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)*[a-z]([-a-z0-9]*[a-z0-9])?(:([1-9][0-9]{0,3}|[1-5][0-9]{4}|6[0-4][0-9]{3}|65[0-4][0-9]{2}|655[0-2][0-9]|6553[0-5]))?(/[-._~%!$&'()*+,;=:@a-zA-Z0-9/]*)?$`
	TokenURL string `json:"tokenURL"`

	// Audience is the audience the bot's token is issued for, and the one the exchange names.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[\x21-\x7e]+$`
	Audience string `json:"audience"`

	// Scope is the scope the exchange asks for, space-separated scope tokens as RFC 6749 spells them.
	// +optional
	// +kubebuilder:validation:MaxLength=1024
	// +kubebuilder:validation:Pattern=`^[\x21\x23-\x5b\x5d-\x7e]+( [\x21\x23-\x5b\x5d-\x7e]+)*$`
	Scope string `json:"scope,omitempty"`
}

// EgressPermission is one host the bot may reach.
type EgressPermission struct {
	// Host is a DNS name whose last label begins with a letter, so it is never an IP address.
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)*[a-z]([-a-z0-9]*[a-z0-9])?$`
	Host string `json:"host"`
}

// ConditionRunning is the Bot condition that is True while the bot's process runs.
const ConditionRunning = "Running"

// ConditionAvailable is the Bot condition that is True while the bot can take a message (STA-2).
const ConditionAvailable = "Available"

// ReasonAvailable is the reason of a True Available condition.
const ReasonAvailable = "Available"

// ReasonPaused is the reason of a False Available condition of a paused Bot, and of its False Running
// condition once no process of it is left (PAUSE-1, STA-2). Added in release 0.20.0.
const ReasonPaused = "Paused"

// ReasonNotFromGaram is the reason of a False Available condition of a Bot garam did not declare, at a
// place that runs garam's Bots alone (STA-2). Added in release 0.18.0.
const ReasonNotFromGaram = "NotFromGaram"

// ConditionServicesAvailable is the Bot condition that says whether the place reaches each service the Bot
// declares (STA-3). It is absent on a Bot that declares none.
const ConditionServicesAvailable = "ServicesAvailable"

// The reasons of the ServicesAvailable condition.
const (
	// ReasonServicesReached is the reason of a True condition: every declared service has its route.
	ReasonServicesReached = "Reached"
	// ReasonNoRoute is the reason of a False condition: the place holds no route for a service, and the
	// condition's message names the services.
	ReasonNoRoute = "NoRoute"
	// ReasonRoutesUnreadable is the reason of a False condition: the place binds a route it must list,
	// and may not list it. A connector that names a service's connection itself lists none.
	ReasonRoutesUnreadable = "RoutesUnreadable"
)

// BotStatus is the observed state of a Bot, written by what runs it.
type BotStatus struct {
	// ObservedGeneration is the generation of the spec the status describes.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// Plugins are the state of each plugin in each of the bot's workspaces, as the place last read it
	// (PLUG-2). Added in release 0.15.0.
	// +optional
	// +kubebuilder:validation:MaxItems=256
	Plugins []PluginStatus `json:"plugins,omitempty"`

	// WorkspaceRestartObserved is the latest spec.workspaceRestart every workspace of the bot has
	// restarted for (PLUG-3). Added in release 0.15.0.
	// +optional
	WorkspaceRestartObserved *metav1.Time `json:"workspaceRestartObserved,omitempty"`
}

// BotList is a list of Bots.
//
// +kubebuilder:object:root=true
type BotList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Bot `json:"items"`
}
