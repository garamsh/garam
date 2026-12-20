package livechannel

import (
	"context"
	"fmt"
	"net/url"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// AnnotationNodeEndpoint is the Sandbox annotation the sandbox implementation writes its node API's base
// URL in (garamsh/sandbox-capabilities).
const AnnotationNodeEndpoint = "sandbox.garam.sh/node-endpoint"

// AppliedBot is a Bot this record applied from a declaration it still holds.
type AppliedBot struct {
	Namespace string
	Name      string
	UID       string
}

// SandboxTargets resolves a workspace to the Sandbox the agent-sandbox place made for it (CH-7).
type SandboxTargets struct {
	// Bot answers, by declaration identifier, the Bot this record applied from a declaration it holds,
	// as interface 6 answers it, and false for any other.
	Bot func(declarationID string) (AppliedBot, bool)
	// Release is this connector's, whose workspaces alone are served.
	Release workspaceaccess.Release
	// Namespace is the agent-sandbox place's namespace.
	Namespace string
	// Sandbox reads a Sandbox of Namespace live, answering a NotFound error where none is there.
	Sandbox func(ctx context.Context, name string) (*unstructured.Unstructured, error)
}

// Target answers the Sandbox of w's Bot's attachment this release made: the Bot must be one the record
// applied from a declaration it holds, and the Sandbox at the name the release gives that workspace
// must carry the labels that name the Bot, its UID and the attachment. Its node API is the base URL its
// node endpoint annotation names, https with nothing but a host.
func (t SandboxTargets) Target(ctx context.Context, w v1alpha2.Workspace) (Target, error) {
	bot, ok := t.Bot(w.Bot)
	if !ok {
		return Target{}, ErrUnknownWorkspace
	}
	name, labels := workspaceaccess.WorkspaceOf(t.Release,
		workspaceaccess.Bot{Namespace: bot.Namespace, Name: bot.Name}, bot.UID, w.Attachment)
	sandbox, err := t.Sandbox(ctx, name)
	if apierrors.IsNotFound(err) {
		return Target{}, ErrUnknownWorkspace
	}
	if err != nil {
		return Target{}, fmt.Errorf("read the Sandbox: %w", err)
	}
	carried := sandbox.GetLabels()
	for key, value := range labels {
		if carried[key] != value {
			return Target{}, ErrUnknownWorkspace
		}
	}
	endpoint, err := nodeEndpoint(sandbox.GetAnnotations()[AnnotationNodeEndpoint])
	if err != nil {
		return Target{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return Target{Endpoint: endpoint, Namespace: t.Namespace, Name: name, UID: string(sandbox.GetUID())}, nil
}

// nodeEndpoint parses a node endpoint annotation: an https URL with a host and nothing else.
func nodeEndpoint(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, fmt.Errorf("the Sandbox names no node endpoint yet")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("the Sandbox's node endpoint is not an https URL of a host")
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host}, nil
}
