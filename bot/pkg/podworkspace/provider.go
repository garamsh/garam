package podworkspace

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

// Config is what the place decides about its cluster.
type Config struct {
	// Rest reaches the cluster. The provider holds namespaced rights only, in Namespace (see
	// docs/architecture/interfaces.md §Current decisions for its Role).
	Rest *rest.Config
	// Namespace is the one namespace the provider's workspaces live in: the caller's own, so a
	// workspace of another caller is another namespace's.
	Namespace string
	// HelperImage is the workspace file helper's image, repository@sha256:<digest>
	// (build/workspacefile.Dockerfile). A workspace's image needs no shell and no cat.
	HelperImage string
	// Egress is whether the cluster's network plugin enforces NetworkPolicy. The Kubernetes API
	// cannot say, so the place does, and Capabilities.Egress reports it (NET-1).
	Egress bool
	// KeepDisks has the provider grow no data volume and read no storage class, for a place that gave it no
	// right to read them.
	KeepDisks bool
	// SnapshotClass is the VolumeSnapshotClass a snapshot names. Empty, the cluster's default for
	// the volume's driver applies.
	SnapshotClass string
	// AdmitTimeout bounds how long Create waits for the kubelet to start the workspace's
	// container, which is when a root image is refused. Zero is 30 seconds.
	AdmitTimeout time.Duration
}

var helperImagePattern = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)

// Provider implements v1alpha1.Provider over the Kubernetes API.
type Provider struct {
	cfg       Config
	kube      kubernetes.Interface
	dynamic   dynamic.Interface
	discovery discovery.DiscoveryInterface
	guest     podguest.Guest
	// pollEvery is how often Create looks at the Pod it made; zero is 250 milliseconds.
	pollEvery time.Duration
	// classes is what the provider last read of the cluster's storage classes.
	classes classCache
}

// classCache holds, for a short while, whether each storage class allows volume expansion and which
// class is the cluster's default, so that Capabilities, which every Create calls, reads the cluster
// at most once in classCacheFor.
type classCache struct {
	mu sync.Mutex
	// read is when each entry was read, keyed by class name; the default class is keyed "".
	read map[string]classEntry
	// now is the clock; nil is time.Now.
	now func() time.Time
}

type classEntry struct {
	// name is the class's name, for the default class's entry, and expands whether it allows expansion.
	name    string
	expands bool
	at      time.Time
}

// classCacheFor is how long a storage class's read stands: a class is rarely changed, and a Create
// that grows a claim reads its own class through the same cache.
const classCacheFor = 30 * time.Second

// defaultClassAnnotations mark the cluster's default storage class, the current key and the beta one
// a cluster may still carry.
var defaultClassAnnotations = []string{"storageclass.kubernetes.io/is-default-class", "storageclass.beta.kubernetes.io/is-default-class"}

var _ v1alpha1.Provider = (*Provider)(nil)

// New returns a Provider for the cluster cfg.Rest reaches.
func New(cfg Config) (*Provider, error) {
	if cfg.Rest == nil || cfg.Namespace == "" {
		return nil, errors.New("podworkspace: a rest config and a namespace are required")
	}
	if !helperImagePattern.MatchString(cfg.HelperImage) {
		return nil, fmt.Errorf("podworkspace: helper image %q is not repository@sha256:<digest>", cfg.HelperImage)
	}
	kube, err := kubernetes.NewForConfig(cfg.Rest)
	if err != nil {
		return nil, fmt.Errorf("podworkspace: kubernetes client: %w", err)
	}
	dyn, err := dynamic.NewForConfig(cfg.Rest)
	if err != nil {
		return nil, fmt.Errorf("podworkspace: dynamic client: %w", err)
	}

	return &Provider{cfg: cfg, kube: kube, dynamic: dyn, discovery: kube.Discovery(), guest: &podguest.Cluster{Rest: cfg.Rest, Kube: kube, Namespace: cfg.Namespace, Container: containerName}}, nil
}

// Capabilities reports egress as the place configured it, snapshots as the cluster serves them: the
// VolumeSnapshot API is installed (SNAP-3), and a disk's growth as the cluster's default storage class
// allows it (LIFE-8), none where the place keeps its disks.
func (p *Provider) Capabilities(ctx context.Context) (v1alpha1.Capabilities, error) {
	snapshot, err := p.snapshotsServed()
	if err != nil {
		return v1alpha1.Capabilities{}, err
	}

	var class classEntry
	if !p.cfg.KeepDisks {
		if class, err = p.defaultClass(ctx); err != nil {
			return v1alpha1.Capabilities{}, err
		}
	}

	return v1alpha1.Capabilities{Snapshot: snapshot, Egress: p.cfg.Egress, Stdin: true, Labels: true, BoundedRead: true, GrowDisk: class.expands}, nil
}

// defaultClass reads the cluster's default storage class, the one a claim the provider makes gets, and
// whether it allows volume expansion (LIFE-8). A cluster with no default class, or a place that did not
// give the provider the right to read storage classes, has an entry that grows nothing.
func (p *Provider) defaultClass(ctx context.Context) (classEntry, error) {
	return p.classes.get(ctx, "", func(ctx context.Context) (classEntry, error) {
		list, err := p.kube.StorageV1().StorageClasses().List(ctx, metav1.ListOptions{})
		if err != nil {
			return classEntry{}, err
		}
		var chosen *storagev1.StorageClass
		for i := range list.Items {
			class := &list.Items[i]
			if !isDefaultClass(class) {
				continue
			}
			// Where more than one class is marked default, Kubernetes gives a new claim the newest.
			if chosen == nil || chosen.CreationTimestamp.Before(&class.CreationTimestamp) {
				chosen = class
			}
		}
		if chosen == nil {
			return classEntry{}, nil
		}
		return classEntry{name: chosen.Name, expands: allowsExpansion(chosen)}, nil
	})
}

// claimExpands reports whether the storage class of claim allows volume expansion, with the class's
// name for a refusal's words. A claim that names no class has the default one, and one whose class is
// "" binds a volume made by hand, which no class grows.
func (p *Provider) claimExpands(ctx context.Context, claim *corev1.PersistentVolumeClaim) (string, bool, error) {
	if claim.Spec.StorageClassName == nil {
		class, err := p.defaultClass(ctx)
		return class.name, class.expands, err
	}
	name := *claim.Spec.StorageClassName
	if name == "" {
		return "", false, nil
	}
	class, err := p.classes.get(ctx, name, func(ctx context.Context) (classEntry, error) {
		class, err := p.kube.StorageV1().StorageClasses().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return classEntry{}, err
		}
		return classEntry{name: name, expands: allowsExpansion(class)}, nil
	})

	return name, class.expands, err
}

func isDefaultClass(class *storagev1.StorageClass) bool {
	for _, key := range defaultClassAnnotations {
		if class.Annotations[key] == "true" {
			return true
		}
	}
	return false
}

func allowsExpansion(class *storagev1.StorageClass) bool {
	return class.AllowVolumeExpansion != nil && *class.AllowVolumeExpansion
}

// get answers the entry of key, reading it with read where it is missing or older than
// classCacheFor. A read the cluster forbids, or of a class that is not there, is an entry that grows
// nothing, kept as any other is, so a place that gave no right is asked again only after the cache's
// while.
func (c *classCache) get(ctx context.Context, key string, read func(context.Context) (classEntry, error)) (classEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	held, ok := c.read[key]
	if ok && now().Sub(held.at) < classCacheFor {
		return held, nil
	}
	entry, err := read(ctx)
	switch {
	case apierrors.IsForbidden(err):
		slog.WarnContext(ctx, "the Pod provider may not read storage classes, so no workspace's data volume grows in place", "class", key, "error", err)
		entry = classEntry{}
	case apierrors.IsNotFound(err):
		entry = classEntry{name: key}
	case err != nil:
		return classEntry{}, fmt.Errorf("read storage class %q: %w", key, err)
	}
	entry.at = now()
	if c.read == nil {
		c.read = map[string]classEntry{}
	}
	c.read[key] = entry

	return entry, nil
}

func (p *Provider) snapshotsServed() (bool, error) {
	list, err := p.discovery.ServerResourcesForGroupVersion(snapshotGroupVersion)
	if err != nil {
		if meta.IsNoMatchError(err) || isNotFound(err) {
			return false, nil
		}

		return false, fmt.Errorf("discover %s: %w", snapshotGroupVersion, err)
	}
	for _, r := range list.APIResources {
		if r.Name == "volumesnapshots" {
			return true, nil
		}
	}

	return false, nil
}
