package workspaceaccess

import (
	"errors"
	"fmt"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// Bot names a Bot by its namespace and name, which are also its ServiceAccount's.
type Bot struct {
	Namespace string
	Name      string
}

func (b Bot) String() string { return b.Namespace + "/" + b.Name }

// Declared is a Bot as its namespace declares it now.
type Declared struct {
	UID string
	// NotFromGaram is whether the cluster is connected to garam and the Bot does not carry the whole
	// marker of an object this record's garam declared: it is served no workspace, and what it has is
	// left as it is (garam ADR 0442 decision 14).
	NotFromGaram bool
	Harness      string
	// Model is the model the Bot declares in its harness's words, and empty where it declares none (MODEL-1).
	Model string
	// EngineWord is whether the word that its engine may change, or what that waits for, stands on it (bot ADR
	// 0153 decisions 14 and 20).
	EngineWord bool
	// First is the first of Attachments as the Bot declares them, the one its process works in, and empty where it
	// declares none.
	First string
	// Role is the Bot's role, in a few words (interface 1 DEF-1).
	Role string
	// Accounts are the place's accounts its harness may use, in order (interface 1 ACCT-1): at a
	// cluster, the names of its model routes.
	Accounts []string
	// PaidKeys allows its harness an account that is a paid API key (interface 1 ACCT-2), as a model
	// route's key is.
	PaidKeys bool
	// Attachments are its workspaces, by the attachment's name.
	Attachments map[string]Attachment
	// Tools are the names of the tools it may call.
	Tools []string
	// Services are the services its workspace reaches with their own clients (interface 1 SVC-1).
	Services []DeclaredService
	// Hosts are the hosts it names in permissions.egress, and HostsAlone is whether it reaches them
	// alone, and not the internet besides: a Bot whose permissions.internet is Listed, and every
	// confined one (interface 1 INET-1).
	Hosts      []string
	HostsAlone bool
	// WorkspaceStart is when someone answerable for it last asked that a workspace its place stopped
	// on its own run again, and zero where nobody did (interface 1 START-1).
	WorkspaceStart time.Time
	// Paused is whether someone answerable for it had it stop, and nobody has had it start since
	// (interface 1 PAUSE-1).
	Paused bool
	// Plugins are its plugins, and WorkspaceRestart when someone answerable for it last asked that its
	// workspaces restart, zero where nobody did (interface 1 PLUG-1, PLUG-3).
	Plugins          []botv1.Plugin
	WorkspaceRestart time.Time
}

// Attachment is one workspace a Bot attaches.
type Attachment struct {
	// Resources are what the Bot asks for its workspace, each 0 where it asks none: the place's default
	// then holds (interface 1 RES-1).
	Resources workspace.Resources
	// Unsupported is why this release cannot serve the attachment, and empty where it can (WS-1).
	Unsupported string
}

// Pod is a Pod as the API server holds it now.
type Pod struct {
	UID            string
	ServiceAccount string
	// BotUID is the UID of the Bot whose StatefulSet controls the Pod, and empty where no Bot's does.
	BotUID string
	// Engine is the engine the Pod's process runs on, and empty where its manager wrote none (bot ADR 0153).
	Engine string
	// Container is the containerID of the Pod's runtime container while that container runs, and
	// empty otherwise: a Pod whose runtime container does not run is no running instance (CRED-2).
	Container string
	// Started is when that container started, and Restarts how often the Pod's has restarted.
	Started  time.Time
	Restarts int32
}

// run is the Pod's runtime container as a pin names it.
func (p Pod) run() keypins.Container {
	return keypins.Container{ID: p.Container, Started: p.Started.UTC(), Restarts: p.Restarts}
}

// The refusals a call answers, each mapped to interface 7's status and code in one place (handler.go).
var (
	errCredential        = errors.New("the place credential is not accepted")
	errProof             = errors.New("the DPoP proof is not accepted")
	errKey               = errors.New("another key is pinned to the instance")
	errUnknownBot        = errors.New("the credential names no Bot this release serves")
	errUnknownHost       = errors.New("the credential names no host of a Bot")
	errNotFound          = errors.New("not found")
	errInvalid           = errors.New("invalid")
	errTooLarge          = errors.New("the content is above 64 KiB")
	errNotRunning        = errors.New("the workspace is not running")
	errDeleting          = errors.New("the workspace's earlier incarnation is being deleted")
	errUnsupported       = errors.New("unsupported")
	errWaitingForGateway = errors.New("the place has no issuer of session tokens")
	errServerDials       = errors.New("the server's dials are at their cap")
	errMachineLimit      = errors.New("the cluster is at the workspaces it allows")
)

// limitedError is a limit reached, with how long to wait (LIMIT-1 to LIMIT-3).
type limitedError struct {
	what string
	wait time.Duration
}

func (e limitedError) Error() string { return e.what + " is reached" }

// fileError is a write that failed at a path, the files before it written (FILE-1).
type fileError struct {
	path string
	err  error
}

func (e fileError) Error() string { return fmt.Sprintf("the write failed at %s: %v", e.path, e.err) }
func (e fileError) Unwrap() error { return e.err }

// codes are the refusals' interface 7 statuses and codes, in the one place a domain error is
// translated.
var codes = []struct {
	err    error
	status int
	code   access.Code
}{
	{errCredential, 401, access.CodeInvalidCredential},
	{errProof, 401, access.CodeInvalidDPoPProof},
	{errKey, 401, access.CodeInvalidKey},
	{errUnknownBot, 403, access.CodeUnknownBot},
	{errNotFound, 404, access.CodeNotFound},
	{errInvalid, 400, access.CodeInvalid},
	{errTooLarge, 413, access.CodeInvalid},
	{errNotRunning, 409, access.CodeNotRunning},
	{errDeleting, 409, access.CodeDeleting},
	{ErrRunOver, 409, access.CodeRunOver},
	{errUnsupported, 422, access.CodeUnsupported},
	{errMachineLimit, 429, access.CodeMachineLimit},
	{errWaitingForGateway, 503, access.CodeWaitingForGateway},
	{errServerDials, 503, access.CodeTemporarilyUnavailable},
}
