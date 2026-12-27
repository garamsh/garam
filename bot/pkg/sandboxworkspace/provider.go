package sandboxworkspace

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

// Name is the provider's name, by which a place's configuration chooses it (bot ADR 0095).
const Name = "agent-sandbox"

// sandboxes is the resource a workspace is.
var sandboxes = schema.GroupVersionResource{Group: "agents.x-k8s.io", Version: "v1beta1", Resource: "sandboxes"}

// DataVolume says who keeps a workspace's data across a stop and a start.
type DataVolume string

const (
	// DataVolumeClaim has the Sandbox carry a volume claim template, the data volume, at DataPath.
	DataVolumeClaim DataVolume = "claim"
	// DataVolumeNone has the Sandbox carry no claim: the cluster's runtime keeps the workspace's
	// root disk, so a claim a node cannot provision never holds the Pod back.
	DataVolumeNone DataVolume = "none"
)

// Config is what the place decides about its cluster.
type Config struct {
	// Rest reaches the cluster's API server as the provider's ServiceAccount, which holds rights in
	// Namespace alone.
	Rest *rest.Config
	// Namespace is the one namespace the provider's workspaces live in: the caller's own, so a
	// workspace of another caller is another namespace's.
	Namespace string
	// HelperImage is the workspace file helper's image, repository@sha256:<digest>
	// (build/workspacefile.Dockerfile). A workspace's image needs no shell and no cat.
	HelperImage string
	// RuntimeClass is the RuntimeClass every workspace's Pod names. The place's operator names it: garam
	// chooses no RuntimeClass, so New refuses an empty one.
	RuntimeClass string
	// Nodes, when set, restricts every workspace's Pod to the nodes of these hostnames, beside what
	// the RuntimeClass selects; empty is any node the RuntimeClass allows.
	Nodes []string
	// DataVolume is DataVolumeClaim or DataVolumeNone; empty is DataVolumeClaim.
	DataVolume DataVolume
	// StorageClass is the StorageClass of a data volume's claim; empty is the cluster's default. Set
	// only where DataVolume is DataVolumeClaim. A Sandbox keeps the class it was created with, since
	// its claim template is immutable.
	StorageClass string
	// StopGrace is the termination grace of a workspace's Pod, which agent-sandbox's suspend ends with;
	// zero is 30 seconds. A Stop's own grace is not carried (bot ADR 0095 item 4).
	StopGrace time.Duration
	// SettleTimeout bounds how long a Create that replaces a workload waits for the Sandbox's Pod to
	// end; zero is two minutes.
	SettleTimeout time.Duration
	// Log takes what a read leaves out. Nil, nothing is logged.
	Log *slog.Logger
}

var helperImagePattern = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)

// Provider implements v1alpha1.Provider over the agent-sandbox API.
type Provider struct {
	cfg     Config
	dynamic dynamic.Interface
	guest   podguest.Guest
	// kube reads a pending workspace's Pod, for why it waits. Nil, it is not read.
	kube kubernetes.Interface
	// pollEvery is how often a replace looks at the Sandbox it suspended; zero is 250 milliseconds.
	pollEvery time.Duration
}

var (
	_ v1alpha1.Provider      = (*Provider)(nil)
	_ v1alpha1.BoundedReader = (*Provider)(nil)
)

// New returns a Provider for the cluster cfg.Rest reaches.
func New(cfg Config) (*Provider, error) {
	if cfg.Rest == nil || cfg.Namespace == "" {
		return nil, errors.New("sandboxworkspace: a rest config and a namespace are required")
	}
	if cfg.RuntimeClass == "" {
		return nil, errors.New("sandboxworkspace: a RuntimeClass is required")
	}
	if !helperImagePattern.MatchString(cfg.HelperImage) {
		return nil, fmt.Errorf("sandboxworkspace: helper image %q is not repository@sha256:<digest>", cfg.HelperImage)
	}
	switch cfg.DataVolume {
	case "", DataVolumeClaim, DataVolumeNone:
	default:
		return nil, fmt.Errorf("sandboxworkspace: data volume %q is neither %q nor %q", cfg.DataVolume, DataVolumeClaim, DataVolumeNone)
	}
	if cfg.DataVolume == DataVolumeNone && cfg.StorageClass != "" {
		return nil, fmt.Errorf("sandboxworkspace: StorageClass %q is set, but data volume %q creates no claim for it to hold: "+
			"unset the StorageClass or set data volume %q", cfg.StorageClass, DataVolumeNone, DataVolumeClaim)
	}
	kube, err := kubernetes.NewForConfig(cfg.Rest)
	if err != nil {
		return nil, fmt.Errorf("sandboxworkspace: kubernetes client: %w", err)
	}
	dyn, err := dynamic.NewForConfig(cfg.Rest)
	if err != nil {
		return nil, fmt.Errorf("sandboxworkspace: dynamic client: %w", err)
	}
	guest := &podguest.Cluster{Rest: cfg.Rest, Kube: kube, Namespace: cfg.Namespace, Container: containerName}

	p := newProvider(cfg, dyn, guest)
	p.kube = kube

	return p, nil
}

func newProvider(cfg Config, dyn dynamic.Interface, guest podguest.Guest) *Provider {
	if cfg.DataVolume == "" {
		cfg.DataVolume = DataVolumeClaim
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.StopGrace <= 0 {
		cfg.StopGrace = 30 * time.Second
	}
	if cfg.SettleTimeout <= 0 {
		cfg.SettleTimeout = 2 * time.Minute
	}

	return &Provider{cfg: cfg, dynamic: dyn, guest: guest}
}

// Capabilities reports what a Sandbox gives through the standard API alone (bot ADR 0095 item 3):
// stdin and the file helper's bounded read through the Pod's exec, and labels on the Sandbox; and the
// bindings of the cluster's routes and the gateway hosts, which its EgressPolicy names (operator ADR 0120,
// ADR 0123). Egress rules are not given, snapshots wait for the schema of mvmd's SandboxSnapshot, and a data
// volume is not grown, since a Sandbox's claim template is immutable.
func (p *Provider) Capabilities(context.Context) (v1alpha1.Capabilities, error) {
	return v1alpha1.Capabilities{Stdin: true, Labels: true, BoundedRead: true, SecretBindings: true, GatewayHosts: true}, nil
}

// Snapshot is refused: this provider offers no snapshot (SNAP-3).
func (p *Provider) Snapshot(context.Context, v1alpha1.Name, v1alpha1.Name) (v1alpha1.Snapshot, bool, error) {
	return v1alpha1.Snapshot{}, false, errNoSnapshot
}

// GetSnapshot answers ErrNotFound: the provider takes no snapshot, so the caller has none (LIFE-5).
func (p *Provider) GetSnapshot(_ context.Context, name v1alpha1.Name) (v1alpha1.Snapshot, error) {
	return v1alpha1.Snapshot{}, fmt.Errorf("%w: snapshot %s", v1alpha1.ErrNotFound, name)
}

// DeleteSnapshot has nothing to delete, and is idempotent as every delete is.
func (p *Provider) DeleteSnapshot(context.Context, v1alpha1.Name) error {
	return nil
}

var errNoSnapshot = fmt.Errorf("%w: snapshots wait for the schema of mvmd's SandboxSnapshot", v1alpha1.ErrUnsupported)
