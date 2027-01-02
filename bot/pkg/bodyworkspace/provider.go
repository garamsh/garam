package bodyworkspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

// Workspaces is the provider of the bodies' computers, pkg/sandboxworkspace's at a cluster.
type Workspaces interface {
	v1alpha1.Provider
	v1alpha1.BoundedReader
	// Ended is whether the workspace is stopped and its Pod is known to be gone.
	Ended(ctx context.Context, name v1alpha1.Name) (bool, error)
}

// Route is what a place holds for one model route.
type Route struct {
	// Secret is the name of the Secret in the bodies' namespace whose item KeyItem is the model's key. A
	// changed key is a Secret of another name.
	Secret string
	// EgressPolicy is the name of the place's own policy that opens Host and nothing else.
	EgressPolicy string
	// Host is the <host>:<port> of the model's API.
	Host string
	// BasePath is the path on Host below which the API is, such as /api, empty at the host's root. The
	// brain adds the API's own path, such as /v1/messages, behind it. It is written into the body's Pod.
	BasePath string
}

var (
	// hostPattern is a lowercase DNS name and a port.
	hostPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?(\.[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?)*:[1-9][0-9]{0,4}$`)
	// basePathPattern is segments of the characters a URL's path holds as they are, less "@" and "%", so
	// a path names no other host, query or fragment, and less "$", "(" and ")", which Kubernetes would read
	// as a variable on the connector's command line.
	basePathPattern = regexp.MustCompile(`^(/[A-Za-z0-9._~!&'*+,;=:-]+)*$`)
	dotSegment      = regexp.MustCompile(`/\.\.?(/|$)`)
)

const maxBasePath = 1024

// baseURL is the address of the route's API, as the brain takes it.
func (r Route) baseURL() (string, error) {
	if !hostPattern.MatchString(r.Host) {
		return "", fmt.Errorf("the host %q is not <host>:<port>", r.Host)
	}
	if len(r.BasePath) > maxBasePath || !basePathPattern.MatchString(r.BasePath) || dotSegment.MatchString(r.BasePath) {
		return "", fmt.Errorf("the basePath is not a path that starts with /, does not end with one, and has no "+
			`"." or ".." segment, query, fragment, "@" or "%%", within %d characters`, maxBasePath)
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		return "", fmt.Errorf("the host %q: %w", r.Host, err)
	}
	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		return "", fmt.Errorf("the port of the host %q is not from 1 to 65535", r.Host)
	}
	address := "https://" + r.Host
	if port == "443" {
		address = "https://" + host
	}
	address += r.BasePath
	// Read back, it names the route's host alone, where the model's key is to go.
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() != host || cmp.Or(parsed.Port(), "443") != port || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.EscapedPath() != r.BasePath {
		return "", fmt.Errorf("the host %q and the basePath do not make an address of that host", r.Host)
	}

	return address, nil
}

// objectName is a DNS label, so a route's policy never has the name of a body's, which holds a dot.
var objectName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

func (r Route) check(name string) error {
	if !objectName.MatchString(r.Secret) || !objectName.MatchString(r.EgressPolicy) {
		return fmt.Errorf("bodyworkspace: the model route %q names the Secret %q and the EgressPolicy %q, and each is a DNS label",
			name, r.Secret, r.EgressPolicy)
	}

	return nil
}

// Config is what the place decides about its bodies.
type Config struct {
	// Rest reaches the cluster's API server as the connector's ServiceAccount.
	Rest *rest.Config
	// Computers holds each body's computer, which is the workspace.
	Computers Workspaces
	// Bodies says what a workspace's body is.
	Bodies Bodies
	// Namespace is the bodies' own, and ComputerNamespace the Sandboxes'.
	Namespace, ComputerNamespace string
	// AdamImage holds Adam's programs, and AdapterImage the adapter at /body-adapter and the file helper at
	// podguest.HelperPath, each repository@sha256:<digest>.
	AdamImage, AdapterImage string
	// Routes are the place's model routes, by name.
	Routes map[string]Route
	// Policy is the name of the admission policy, and PolicyHash the hash RenderPolicy gives its text.
	Policy, PolicyHash string
	// NodeSelector keeps the bodies to the nodes that have the gateway's driver; empty is every node.
	NodeSelector map[string]string
	// Tolerations are the taints a body's Pod is admitted to.
	Tolerations []corev1.Toleration
	// StorageClass is that of a body's volume, empty for the cluster's default, and VolumeBytes its size,
	// 1 GiB where zero.
	StorageClass string
	VolumeBytes  int64
	// SettleTimeout bounds how long a body made anew waits for its old Pod to end; zero is two minutes.
	SettleTimeout time.Duration
	// Log takes what no call answers. Nil, nothing is logged.
	Log *slog.Logger
}

// Provider implements v1alpha1.Provider over another provider, with a body beside each workspace.
type Provider struct {
	cfg     Config
	kube    kubernetes.Interface
	dynamic dynamic.Interface
	// adapter reaches into the adapter's container.
	adapter podguest.Guest
	// pollEvery is how often a Pod that ends is looked at.
	pollEvery time.Duration

	mu sync.Mutex
	// held says why a workspace's body is not made, where the policy was not found.
	held map[v1alpha1.Name]string
	// remaking are the workspaces whose body Renew set out to make anew and has not yet.
	remaking map[v1alpha1.Name]bool
	// busy are the workspaces a call changes now, each until its channel is closed.
	busy map[v1alpha1.Name]chan struct{}
}

var (
	_ v1alpha1.Provider      = (*Provider)(nil)
	_ v1alpha1.BoundedReader = (*Provider)(nil)
)

var (
	digestPattern = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)
	hashPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// New returns a Provider for the cluster cfg.Rest reaches.
func New(cfg Config) (*Provider, error) {
	if cfg.Rest == nil {
		return nil, errors.New("bodyworkspace: a rest config is required")
	}
	kube, err := kubernetes.NewForConfig(cfg.Rest)
	if err != nil {
		return nil, fmt.Errorf("bodyworkspace: kubernetes client: %w", err)
	}
	dyn, err := dynamic.NewForConfig(cfg.Rest)
	if err != nil {
		return nil, fmt.Errorf("bodyworkspace: dynamic client: %w", err)
	}

	return newProvider(cfg, kube, dyn, &adapterGuest{rest: cfg.Rest, kube: kube, namespace: cfg.Namespace})
}

func newProvider(cfg Config, kube kubernetes.Interface, dyn dynamic.Interface, adapter podguest.Guest) (*Provider, error) {
	switch {
	case cfg.Computers == nil || cfg.Bodies == nil:
		return nil, errors.New("bodyworkspace: the computers' provider and the bodies are required")
	case cfg.Namespace == "" || cfg.ComputerNamespace == "" || cfg.Namespace == cfg.ComputerNamespace:
		return nil, fmt.Errorf("bodyworkspace: the bodies' namespace %q and the computers' %q are two", cfg.Namespace, cfg.ComputerNamespace)
	case !digestPattern.MatchString(cfg.AdamImage) || !digestPattern.MatchString(cfg.AdapterImage):
		return nil, fmt.Errorf("bodyworkspace: an image of %q and %q is not repository@sha256:<digest>", cfg.AdamImage, cfg.AdapterImage)
	case cfg.Policy == "" || !hashPattern.MatchString(cfg.PolicyHash):
		return nil, fmt.Errorf("bodyworkspace: the admission policy's name %q and hash %q are required", cfg.Policy, cfg.PolicyHash)
	}
	for name, route := range cfg.Routes {
		if err := route.check(name); err != nil {
			return nil, err
		}
		// The policy's text holds no address, so the address is checked where bodies are made.
		if _, err := route.baseURL(); err != nil {
			return nil, fmt.Errorf("bodyworkspace: the model route %q: %w", name, err)
		}
	}
	if cfg.VolumeBytes <= 0 {
		cfg.VolumeBytes = 1 << 30
	}
	if cfg.SettleTimeout <= 0 {
		cfg.SettleTimeout = 2 * time.Minute
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	return &Provider{
		cfg: cfg, kube: kube, dynamic: dyn, adapter: adapter,
		pollEvery: 250 * time.Millisecond, held: map[v1alpha1.Name]string{},
		busy: map[v1alpha1.Name]chan struct{}{}, remaking: map[v1alpha1.Name]bool{},
	}, nil
}

// Capabilities are the computers', without the bindings of secrets: the model is the brain's to call, and
// a computer has no route to it.
func (p *Provider) Capabilities(ctx context.Context) (v1alpha1.Capabilities, error) {
	caps, err := p.cfg.Computers.Capabilities(ctx)
	caps.SecretBindings = false

	return caps, err
}

// Snapshot takes the computer's data volume (SNAP-1).
func (p *Provider) Snapshot(ctx context.Context, name, of v1alpha1.Name) (v1alpha1.Snapshot, bool, error) {
	return p.cfg.Computers.Snapshot(ctx, name, of)
}

// GetSnapshot returns a snapshot of a computer.
func (p *Provider) GetSnapshot(ctx context.Context, name v1alpha1.Name) (v1alpha1.Snapshot, error) {
	return p.cfg.Computers.GetSnapshot(ctx, name)
}

// DeleteSnapshot deletes a snapshot of a computer.
func (p *Provider) DeleteSnapshot(ctx context.Context, name v1alpha1.Name) error {
	return p.cfg.Computers.DeleteSnapshot(ctx, name)
}
