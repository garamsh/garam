package defaultcluster

import (
	"context"
	"encoding/json"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrQuota is a write the namespace's ResourceQuota refuses.
	ErrQuota = errorx.New(errorx.KindResourceExhausted,
		"defaultcluster: the namespace's quota refuses the object")
	// ErrNamespaceHeld is a namespace another organization holds, or
	// one claimed for another release of the connector chart.
	ErrNamespaceHeld = errorx.New(errorx.KindAlreadyExists,
		"defaultcluster: another organization or release holds the namespace")
)

// Cluster is the Kubernetes API the applier writes through. Every call
// names the one namespace it acts in.
type Cluster interface {
	// EnsureNamespace makes the namespace for org, or answers the one
	// already made; where another organization holds it the error
	// wraps ErrNamespaceHeld.
	EnsureNamespace(ctx context.Context, namespace, org string) error
	// EnsureClaim claims the namespace for the release holder, whose
	// manager hosts the namespace's bots only while the claim names it
	// (garam-bot operator CLAIM-2), or answers the claim already made;
	// where it names another release the error wraps ErrNamespaceHeld.
	EnsureClaim(ctx context.Context, namespace, holder string) error
	// EnsureQuota makes the namespace's ResourceQuota hold hard, and
	// no more.
	EnsureQuota(ctx context.Context, namespace string,
		hard map[string]resource.Quantity) error
	// Put creates or replaces the object; a write the quota refuses
	// wraps ErrQuota.
	Put(ctx context.Context, namespace, kind, name string, object []byte) error
	// Delete deletes the object; one already gone is deleted.
	Delete(ctx context.Context, namespace, kind, name string) error
	// List answers every object of the declared kinds in the
	// namespace; a namespace that does not exist holds none.
	List(ctx context.Context, namespace string) ([]Stored, error)
}

// Stored is one object of a declared kind as the cluster holds it.
type Stored struct {
	APIVersion, Kind, Name, UID string
	Generation                  int64
	// Cluster and DeclarationID are the marker of a garam-owned
	// object, empty for another.
	Cluster, DeclarationID string
	Spec, Status           json.RawMessage
}
