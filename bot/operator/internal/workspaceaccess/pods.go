package workspaceaccess

import "context"

// Pods reads the Pods and marker Secrets of the watched namespaces from the API server, as they are now
// and not as a cache last saw them.
type Pods interface {
	// Pod answers the Pod namespace/name, and false where the namespace holds none.
	Pod(ctx context.Context, namespace, name string) (Pod, bool, error)
	// Marker answers the marker Secret namespace/name of a Bot's Machine as placebinding reads it, as a
	// Pod of the Bot's ServiceAccount whose runtime container is the marker itself, and false where the
	// namespace holds none or it stands for no live Bot (operator ADR 0110).
	Marker(ctx context.Context, namespace, name string) (Pod, bool, error)
}
