package v1alpha1

import (
	"context"
	"net"
	"time"
)

// SpecRelease is the release of v1alpha1's specification this package states.
const SpecRelease = "0.19.0"

// DataPath is where a workspace's data volume is mounted: what survives a stop, a start and a
// restore is under it (DATA-1, SNAP-2).
const DataPath = "/workspace"

// Provider is an implementation of the workspace provider interface. Every method is safe for
// concurrent use, and every name it takes is the caller's own: a name another caller of the same
// implementation holds is answered as ErrNotFound.
type Provider interface {
	// Capabilities reports what this implementation offers (NET-1, SNAP-3).
	Capabilities(ctx context.Context) (Capabilities, error)

	// Create makes the workspace name from spec, running. It is idempotent by name: created is
	// false when name already holds the same spec (LIFE-1). Where name holds a spec that differs
	// from spec only in what SameData does not compare, its workload is replaced by one of spec and
	// its data volume kept, created false; an implementation whose backend cannot answers
	// ErrConflict, as it does for a spec with another data volume (LIFE-7). An implementation that
	// reports Capabilities.GrowDisk grows the data volume in place, keeping what it holds, for a spec
	// GrowsData takes as the held one's grown, created false; a smaller disk is ErrConflict (LIFE-8).
	Create(ctx context.Context, name Name, spec Spec) (ws Workspace, created bool, err error)
	// Get returns the workspace name.
	Get(ctx context.Context, name Name) (Workspace, error)
	// List returns every workspace of the caller, ordered by name.
	List(ctx context.Context) ([]Workspace, error)
	// Start sets the workspace's desired state to running. It is idempotent (LIFE-3).
	Start(ctx context.Context, name Name) (Workspace, error)
	// Stop sets the workspace's desired state to stopped, giving it grace to stop before it is
	// ended. It is idempotent (LIFE-3).
	Stop(ctx context.Context, name Name, grace time.Duration) (Workspace, error)
	// Delete deletes the workspace and its data volume, not its snapshots. It is idempotent
	// (LIFE-4).
	Delete(ctx context.Context, name Name) error

	// Exec runs one command in the running workspace and returns its result whole (EXEC-1).
	Exec(ctx context.Context, name Name, req ExecRequest) (ExecResult, error)
	// ReadFile returns the content of the file at path in the running workspace (FILE-1).
	ReadFile(ctx context.Context, name Name, path string) ([]byte, error)
	// WriteFile replaces the file at path in the running workspace with content, whole (FILE-1).
	WriteFile(ctx context.Context, name Name, path string, content []byte) error
	// Dial opens a connection to port in the running workspace, one of its spec's Ports (DIAL-1).
	Dial(ctx context.Context, name Name, port uint16) (net.Conn, error)

	// Snapshot takes the data volume of the workspace of into the snapshot name. It is idempotent
	// by name (SNAP-1).
	Snapshot(ctx context.Context, name Name, of Name) (snap Snapshot, created bool, err error)
	// GetSnapshot returns the snapshot name.
	GetSnapshot(ctx context.Context, name Name) (Snapshot, error)
	// DeleteSnapshot deletes the snapshot name. It is idempotent.
	DeleteSnapshot(ctx context.Context, name Name) error
}

// Capabilities are what an implementation offers beyond the operations every one serves.
type Capabilities struct {
	// Snapshot is whether Snapshot and a restore through Spec.FromSnapshot are served (SNAP-3).
	Snapshot bool
	// Egress is whether a spec's Egress rules are enforced. Without it, only a spec with no rule is
	// taken, and its workspace sends nothing out unless PublicNetwork (NET-1).
	Egress bool
	// Stdin is whether an Exec's Stdin reaches the command. Without it, only an Exec with no Stdin
	// is taken (EXEC-2).
	Stdin bool
	// Labels is whether a spec's Labels are kept and answered by reads. Without it, only a spec with
	// no label is taken (LABEL-1).
	Labels bool
	// PublicNetwork is whether a workspace whose spec has no Egress rule reaches public addresses,
	// which only the place's operator turns on. Such a workspace reaches no private, link-local or
	// host address (NET-1).
	PublicNetwork bool
	// HostTools is whether a workspace runs the host's own tools in place of an image (release
	// 0.8.0). Such an implementation takes a spec with no Image, as Spec.CheckHost checks it, and
	// refuses one that names an image with ErrUnsupported. Without it, a spec names its image, as
	// Spec.Check checks it (HOST-1).
	HostTools bool
	// Sockets is whether a spec's SocketDirs are served (release 0.9.0): each directory of the
	// caller's host is seen read-only at its path in the workspace, so a process there connects to
	// the Unix sockets the caller listens on in it. Without it, only a spec with none is taken
	// (SOCK-1).
	Sockets bool
	// BoundedRead is whether the implementation also serves BoundedReader (release 0.10.0): a read
	// that follows no symbolic link and fails past a bound the caller gives (READ-1).
	BoundedRead bool
	// GatewayHosts is whether a spec's GatewayHosts are served (release 0.11.0): the workspace's
	// requests to each host:port go through the implementation's egress gateway, which forwards them
	// without holding or substituting any secret of the caller's (GATE-1). Without it, only a spec
	// with none is taken.
	GatewayHosts bool
	// SecretBindings is whether a spec's SecretBindings are served (release 0.12.0): the egress
	// gateway puts the value of each named secret of the caller's in place of its placeholder, for the
	// hosts the secret is allowed for (GATE-2). Without it, only a spec with none is taken.
	SecretBindings bool
	// GrowDisk is whether a Create under a spec whose disk is larger than the held one's, and whose data
	// volume is otherwise the same, grows the data volume in place and keeps what it holds (release
	// 0.15.0, LIFE-8). Without it, such a Create is ErrConflict as any other data difference is. A
	// smaller disk is ErrConflict either way.
	GrowDisk bool
	// SharedHome is whether a spec's HomeOf is served (release 0.19.0): the workspace has the data
	// volume of another of the caller's, live (SHARE-1). Without it, only a spec with none is taken.
	SharedHome bool
}

// BoundedReader is the read a caller makes of a file it does not trust the workspace to have
// left alone: code in the workspace can plant a link where the caller reads, and can make a file
// as large as its volume. An implementation that reports Capabilities.BoundedRead (release 0.10.0)
// serves it, and a caller asserts for it after reading the capability (READ-1).
type BoundedReader interface {
	// ReadFileBounded returns the file at path, at most limit bytes of it, and follows no symbolic
	// link at any component of the path, the last included (READ-1). limit is above zero, or the
	// call is ErrInvalid. A file longer than limit is ErrFileTooLarge, and nothing of it is returned.
	ReadFileBounded(ctx context.Context, name Name, path string, limit int64) ([]byte, error)
}
