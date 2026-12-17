package defaultcluster

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/lib/errorx"
)

var (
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
	// Put creates or replaces the object.
	Put(ctx context.Context, namespace, kind, name string, object []byte) error
	// Delete deletes the object; one already gone is deleted.
	Delete(ctx context.Context, namespace, kind, name string) error
	// List answers every object of the declared kinds in the
	// namespace; a namespace that does not exist holds none.
	List(ctx context.Context, namespace string) ([]Stored, error)
	// DefinitionReleases answers, by declared kind, the release of
	// interface 1 the kind's CustomResourceDefinition carries (interface
	// 1 VER-1), empty where it carries none. A kind whose definition the
	// connector may not read, or the cluster does not hold, is left out.
	DefinitionReleases(ctx context.Context) (map[string]string, error)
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
