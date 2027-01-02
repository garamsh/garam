package v1alpha1

import (
	"fmt"
	"maps"
	"net"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Redacted is what a read answers in place of an Env value, which it never returns (LIFE-2).
const Redacted = "<set>"

// CheckPath returns ErrInvalid for a guest path a file call refuses: one that is not absolute and
// clean, is "/", or is under /proc, /sys or /dev (FILE-1).
func CheckPath(p string) error {
	if !path.IsAbs(p) || path.Clean(p) != p || p == "/" {
		return fmt.Errorf("%w: path %q is not absolute and clean, or is /", ErrInvalid, p)
	}
	for _, d := range []string{"/proc", "/sys", "/dev"} {
		if p == d || strings.HasPrefix(p, d+"/") {
			return fmt.Errorf("%w: path %q is under %s", ErrInvalid, p, d)
		}
	}

	return nil
}

// Name names a workspace or a snapshot: a DNS label, chosen by the caller (NAME-1).
type Name string

var labelPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// ParseName returns s as a Name, or ErrInvalid when it is not a DNS label of at most 63
// characters.
func ParseName(s string) (Name, error) {
	if !labelPattern.MatchString(s) {
		return "", fmt.Errorf("%w: name %q is not a DNS label", ErrInvalid, s)
	}

	return Name(s), nil
}

// Spec is what a caller asks a workspace to be.
type Spec struct {
	// Image is the workspace's image, repository@sha256:<64 hex digits>. Which image runs is the
	// execution place's configuration, never a declaration's. It is empty for an implementation
	// that reports Capabilities.HostTools, whose workspaces run the host's own tools (HOST-1).
	Image     string
	Resources Resources
	// Env is the environment of the image's entrypoint and of every Exec. It holds no secret, and a
	// read answers each value as Redacted (LIFE-2).
	Env map[string]string
	// Ports are the workspace's ports Dial may reach.
	Ports []uint16
	// Egress are the only destinations the workspace may send to. Empty, it sends nothing out.
	Egress []EgressRule
	// FromSnapshot, when set, makes the data volume from that snapshot (SNAP-2).
	FromSnapshot Name
	// Labels are the caller's marks on the workspace, such as who owns it, answered by every read as
	// written. They hold no secret, and an implementation without Capabilities.Labels refuses any
	// (LABEL-1).
	Labels map[string]string
	// SocketDirs are directories of the caller's host the workspace sees, read-only, each at its
	// Path, so that it connects to the Unix sockets the caller listens on in them. An implementation
	// without Capabilities.Sockets refuses any (SOCK-1). Added in release 0.9.0.
	SocketDirs []SocketDir
	// GatewayHosts are the host:port destinations the workspace's egress gateway forwards its
	// requests to, such as "api.anthropic.com:443" (GATE-1). Added in release 0.11.0. An
	// implementation without Capabilities.GatewayHosts refuses any.
	GatewayHosts []string
	// SecretBindings are the stand-in values the workspace sends, each with the name of the caller's
	// secret the egress gateway puts in its place (GATE-2), so the value never enters the workspace.
	// Added in release 0.12.0. An implementation without Capabilities.SecretBindings refuses any.
	SecretBindings []SecretBinding
	// HomeOf, when set, names the caller's workspace whose data volume this one has at DataPath, live,
	// in place of one of its own (SHARE-1). Added in release 0.19.0. An implementation without
	// Capabilities.SharedHome refuses any.
	HomeOf Name
}

// SecretBinding binds a stand-in value the workspace sends to one of the caller's secrets by name: the
// egress gateway replaces each exact occurrence of Placeholder in a request with the secret's value,
// for the hosts the secret is allowed for alone (GATE-2).
type SecretBinding struct {
	// Placeholder is 1 to MaxPlaceholder visible ASCII characters, and neither is nor holds another
	// binding's.
	Placeholder string
	// Secret is the name of the caller's secret, a DNS label.
	Secret string
}

// The bounds of a spec's secret bindings (GATE-2).
const (
	// MaxSecretBindings is the most bindings a spec holds.
	MaxSecretBindings = 64
	// MaxPlaceholder is the longest a placeholder may be.
	MaxPlaceholder = 256
)

// SocketDir is a directory of the caller's host that holds the Unix sockets the caller serves one
// workspace, and where the workspace sees it (SOCK-1).
type SocketDir struct {
	// Host is the directory's absolute, clean path on the caller's host.
	Host string
	// Path is where the workspace sees it: a path CheckPath takes, neither DataPath, under it nor
	// above it.
	Path string
}

// Resources are what one workspace gets, each more than zero.
type Resources struct {
	// CPU is whole CPUs. A caller rounds the quantity asked up to it.
	CPU uint32
	// MemoryBytes is the workspace's memory.
	MemoryBytes uint64
	// DiskBytes is the size of the data volume at DataPath.
	DiskBytes uint64
}

// Protocol is the transport protocol of an egress rule.
type Protocol string

// The protocols an egress rule takes.
const (
	ProtocolTCP Protocol = "tcp"
	ProtocolUDP Protocol = "udp"
)

// EgressRule lets the workspace send to Prefix over Protocol, on Ports, every port when empty.
type EgressRule struct {
	Prefix   netip.Prefix
	Protocol Protocol
	Ports    []PortRange
}

// PortRange is First to Last, inclusive.
type PortRange struct {
	First uint16
	Last  uint16
}

var (
	labelPrefixPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)
	labelNamePattern   = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?$`)
)

// checkLabel refuses a key or a value that is not a Kubernetes label's: a key is a name of at most
// 63 characters behind an optional DNS subdomain prefix of at most 253 and a "/", and a value is
// such a name or empty (LABEL-1).
func checkLabel(key, value string) error {
	name := key
	if prefix, rest, found := strings.Cut(key, "/"); found {
		if len(prefix) > 253 || !labelPrefixPattern.MatchString(prefix) {
			return fmt.Errorf("%w: label key %q has a prefix that is not a DNS subdomain", ErrInvalid, key)
		}
		name = rest
	}
	if !labelNamePattern.MatchString(name) {
		return fmt.Errorf("%w: label key %q is not a label name", ErrInvalid, key)
	}
	if value != "" && !labelNamePattern.MatchString(value) {
		return fmt.Errorf("%w: label %q has a value that is not a label value", ErrInvalid, key)
	}

	return nil
}

var imagePattern = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)

// Check returns ErrInvalid naming the first part of spec this version refuses (SPEC-1).
func (s Spec) Check() error {
	if !imagePattern.MatchString(s.Image) {
		return fmt.Errorf("%w: image %q is not repository@sha256:<digest>", ErrInvalid, s.Image)
	}
	return s.checkRest()
}

// CheckHost is Check for an implementation that reports Capabilities.HostTools: a spec names no
// image, and one that names any is ErrUnsupported. Every other rule is Check's (HOST-1, SPEC-1).
func (s Spec) CheckHost() error {
	if err := s.checkRest(); err != nil {
		return err
	}
	if s.Image != "" {
		return fmt.Errorf("%w: image %q: the workspace runs the host's own tools", ErrUnsupported, s.Image)
	}
	return nil
}

// checkRest is every rule of Check but the image's.
func (s Spec) checkRest() error {
	switch {
	case s.Resources.CPU == 0 || s.Resources.MemoryBytes == 0 || s.Resources.DiskBytes == 0:
		return fmt.Errorf("%w: cpu, memory and disk are each more than zero", ErrInvalid)
	case slices.Contains(s.Ports, 0):
		return fmt.Errorf("%w: port 0", ErrInvalid)
	case len(slices.Compact(slices.Sorted(slices.Values(s.Ports)))) != len(s.Ports):
		return fmt.Errorf("%w: a port is repeated", ErrInvalid)
	case s.FromSnapshot != "" && !labelPattern.MatchString(string(s.FromSnapshot)):
		return fmt.Errorf("%w: snapshot name %q is not a DNS label", ErrInvalid, s.FromSnapshot)
	case s.HomeOf != "" && !labelPattern.MatchString(string(s.HomeOf)):
		return fmt.Errorf("%w: home workspace name %q is not a DNS label", ErrInvalid, s.HomeOf)
	case s.HomeOf != "" && s.FromSnapshot != "":
		return fmt.Errorf("%w: a workspace that shares a data volume is made from no snapshot", ErrInvalid)
	}
	for name := range s.Env {
		if name == "" || strings.Contains(name, "=") {
			return fmt.Errorf("%w: env name %q is empty or holds \"=\"", ErrInvalid, name)
		}
	}
	for _, r := range s.Egress {
		if err := r.check(); err != nil {
			return err
		}
	}
	for key, value := range s.Labels {
		if err := checkLabel(key, value); err != nil {
			return err
		}
	}

	if err := checkGatewayHosts(s.GatewayHosts); err != nil {
		return err
	}
	if err := checkSecretBindings(s.SecretBindings); err != nil {
		return err
	}

	return checkSocketDirs(s.SocketDirs)
}

// checkGatewayHosts refuses a gateway destination that is not a lower-case DNS name and a port from 1
// to 65535, or that is repeated (GATE-1).
func checkGatewayHosts(hosts []string) error {
	for i, h := range hosts {
		host, port, err := net.SplitHostPort(h)
		n, perr := strconv.Atoi(port)
		if err != nil || perr != nil || n < 1 || n > 65535 || len(host) > 253 || !gatewayHostPattern.MatchString(host) {
			return fmt.Errorf("%w: gateway host %q is not a DNS name and a port", ErrInvalid, h)
		}
		if slices.Contains(hosts[:i], h) {
			return fmt.Errorf("%w: gateway host %q is repeated", ErrInvalid, h)
		}
	}

	return nil
}

// checkSecretBindings refuses more than MaxSecretBindings bindings, a placeholder that is empty, longer
// than MaxPlaceholder or holds a character other than visible ASCII, one that is or holds another's,
// and a secret's name that is not a DNS label (GATE-2): the gateway replaces each exact occurrence of
// a placeholder, so one inside another would be replaced by the wrong value.
func checkSecretBindings(bindings []SecretBinding) error {
	if len(bindings) > MaxSecretBindings {
		return fmt.Errorf("%w: more than %d secret bindings", ErrInvalid, MaxSecretBindings)
	}
	for i, b := range bindings {
		if b.Placeholder == "" || len(b.Placeholder) > MaxPlaceholder ||
			strings.ContainsFunc(b.Placeholder, func(c rune) bool { return c <= ' ' || c > '~' }) {
			return fmt.Errorf("%w: secret binding %d's placeholder is not 1 to %d visible ASCII characters", ErrInvalid, i, MaxPlaceholder)
		}
		if !labelPattern.MatchString(b.Secret) {
			return fmt.Errorf("%w: secret binding %d names %q, which is not a DNS label", ErrInvalid, i, b.Secret)
		}
		for _, other := range bindings[:i] {
			if strings.Contains(other.Placeholder, b.Placeholder) || strings.Contains(b.Placeholder, other.Placeholder) {
				return fmt.Errorf("%w: secret binding %d's placeholder is or holds another's, or another holds it", ErrInvalid, i)
			}
		}
	}

	return nil
}

var gatewayHostPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)+$`)

// checkSocketDirs refuses a socket directory whose host path is not absolute and clean or is "/",
// whose path CheckPath refuses or meets DataPath, or whose path is another's, under it or above it
// (SOCK-1).
func checkSocketDirs(dirs []SocketDir) error {
	for i, d := range dirs {
		if !path.IsAbs(d.Host) || path.Clean(d.Host) != d.Host || d.Host == "/" {
			return fmt.Errorf("%w: socket directory %q is not absolute and clean, or is /", ErrInvalid, d.Host)
		}
		if err := CheckPath(d.Path); err != nil {
			return err
		}
		if nested(d.Path, DataPath) {
			return fmt.Errorf("%w: socket directory path %q meets the data volume's %s", ErrInvalid, d.Path, DataPath)
		}
		for _, other := range dirs[:i] {
			if nested(d.Path, other.Path) {
				return fmt.Errorf("%w: socket directory paths %q and %q meet", ErrInvalid, other.Path, d.Path)
			}
		}
	}

	return nil
}

// nested reports whether a and b, absolute and clean, are one path or one is under the other.
func nested(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (r EgressRule) check() error {
	if !r.Prefix.IsValid() || r.Prefix.Masked() != r.Prefix {
		return fmt.Errorf("%w: egress prefix %s is not a prefix in canonical form", ErrInvalid, r.Prefix)
	}
	if r.Protocol != ProtocolTCP && r.Protocol != ProtocolUDP {
		return fmt.Errorf("%w: egress protocol %q", ErrInvalid, r.Protocol)
	}
	for _, p := range r.Ports {
		if p.First == 0 || p.First > p.Last {
			return fmt.Errorf("%w: egress ports %d-%d", ErrInvalid, p.First, p.Last)
		}
	}

	return nil
}

// SameSpec reports whether a and b ask for the same workspace, the comparison Create's
// idempotency makes (LIFE-1). Where it does not and SameData does, a Create replaces the workload
// (LIFE-7). The order of Ports, of Egress, of SocketDirs, of GatewayHosts and of SecretBindings counts, as written. Every field it
// compares reaches the backend unchanged, so a backend that compares what it was given, as naru's
// Machine API does, makes the same comparison.
func SameSpec(a, b Spec) bool {
	return a.Image == b.Image &&
		a.Resources == b.Resources &&
		maps.Equal(a.Env, b.Env) &&
		slices.Equal(a.Ports, b.Ports) &&
		slices.EqualFunc(a.Egress, b.Egress, func(x, y EgressRule) bool {
			return x.Prefix == y.Prefix && x.Protocol == y.Protocol && slices.Equal(x.Ports, y.Ports)
		}) &&
		a.FromSnapshot == b.FromSnapshot &&
		maps.Equal(a.Labels, b.Labels) &&
		slices.Equal(a.SocketDirs, b.SocketDirs) &&
		slices.Equal(a.GatewayHosts, b.GatewayHosts) &&
		slices.Equal(a.SecretBindings, b.SecretBindings) &&
		a.HomeOf == b.HomeOf
}

// SameData reports whether a and b ask for the same data volume: its size and the snapshot it was
// made from, and whose it is. A workspace that holds a spec SameData takes as b's, and SameSpec does not, has its
// workload replaced by a Create of b, keeping its data volume (LIFE-7). One whose data volume b asks
// grown, as GrowsData says, is grown by an implementation that reports Capabilities.GrowDisk
// (LIFE-8); any other is ErrConflict.
func SameData(a, b Spec) bool {
	return a.Resources.DiskBytes == b.Resources.DiskBytes && a.FromSnapshot == b.FromSnapshot && a.HomeOf == b.HomeOf
}

// GrowsData reports whether b asks the data volume a holds, larger: the same snapshot and a disk of
// more bytes. An implementation that reports Capabilities.GrowDisk grows such a volume in place on a
// Create of b, and replaces the workload as LIFE-7 does for the rest of b (LIFE-8).
func GrowsData(a, b Spec) bool {
	return a.FromSnapshot == b.FromSnapshot && a.HomeOf == b.HomeOf && b.Resources.DiskBytes > a.Resources.DiskBytes
}

// DataDifference names what of the data volume b asks for differs from a's, for a refusal's words,
// or "" where SameData takes them as one. A larger disk is named as one the implementation does not
// grow in place, since one that does answers no refusal for it (LIFE-8), and a smaller one as a
// shrink, which no implementation makes.
func DataDifference(a, b Spec) string {
	switch {
	case a.HomeOf != b.HomeOf:
		return fmt.Sprintf("its data volume is that of workspace %q and the spec names %q", a.HomeOf, b.HomeOf)
	case a.FromSnapshot != b.FromSnapshot:
		return fmt.Sprintf("its data volume was made from snapshot %q and the spec names %q", a.FromSnapshot, b.FromSnapshot)
	case b.Resources.DiskBytes > a.Resources.DiskBytes:
		return fmt.Sprintf("its data volume is %d bytes and the spec asks %d, which this place does not grow in place", a.Resources.DiskBytes, b.Resources.DiskBytes)
	case b.Resources.DiskBytes < a.Resources.DiskBytes:
		return fmt.Sprintf("its data volume is %d bytes and the spec asks %d, and a data volume never shrinks", a.Resources.DiskBytes, b.Resources.DiskBytes)
	}

	return ""
}

// Phase is where a workspace is in its life. A caller reads a phase it does not know as
// PhaseUnknown (VER-2).
type Phase string

// The phases.
const (
	// PhasePending: recorded, and not yet running: being placed, started, restored or moved.
	PhasePending  Phase = "pending"
	PhaseRunning  Phase = "running"
	PhaseStopping Phase = "stopping"
	PhaseStopped  Phase = "stopped"
	// PhaseFailed: it cannot run as specified, and Status.Reason says why.
	PhaseFailed Phase = "failed"
	// PhaseUnknown: the implementation cannot tell, and Status.Reason says why.
	PhaseUnknown Phase = "unknown"
)

// Workspace is a workspace as a Provider answers it.
type Workspace struct {
	Name   Name
	Spec   Spec
	Status Status
}

// Status is what the implementation last learned of the workspace.
type Status struct {
	Phase Phase
	// Reason says why a pending, failed or unknown workspace is so. On a stopped workspace it is set
	// only where the place stopped it on its own, and names why: StopEgressLimit is the one this
	// release names, and a caller reads another as a stop of another kind (LIFE-6). On a pending one
	// PendingNoRoom is the one this release names (LIFE-9).
	Reason string
	// StoppedAt is when the place stopped a workspace it stopped on its own, by the place's clock,
	// and zero on any other: a caller tells a start asked for after the stop from one asked for before
	// it by this time (LIFE-6). Added in release 0.16.0.
	StoppedAt time.Time
}

// StopEgressLimit is the Reason of a workspace its place stopped for its egress: more tries at a mail
// port, or more new connections, than the place allows in its window (LIFE-6).
const StopEgressLimit = "egress-limit"

// PendingNoRoom is the Reason of a pending workspace its place finds nowhere to run: it waits until
// the place has room for it (LIFE-9). Added in release 0.18.0.
const PendingNoRoom = "no-room"

// StoppedByPlace reports whether the workspace is stopped and its place, not its caller, stopped it.
// A caller does not start such a workspace on its own (LIFE-6).
func (s Status) StoppedByPlace() bool {
	return s.Phase == PhaseStopped && s.Reason != ""
}

// ExecRequest is one command: Command[0] is run with the rest as its arguments, not through a
// shell.
type ExecRequest struct {
	Command []string
	Stdin   []byte
	// Timeout, when more than zero, bounds the command's run.
	Timeout time.Duration
}

// ExecResult is what a command returned, whole. A command that ran and exited non-zero is a result,
// not an error.
type ExecResult struct {
	ExitCode int32
	Stdout   []byte
	Stderr   []byte
}

// SnapshotPhase is where a snapshot is in being taken. A caller reads a phase it does not know as
// SnapshotUnknown.
type SnapshotPhase string

// The snapshot phases.
const (
	SnapshotPending SnapshotPhase = "pending"
	SnapshotReady   SnapshotPhase = "ready"
	SnapshotFailed  SnapshotPhase = "failed"
	SnapshotUnknown SnapshotPhase = "unknown"
)

// Snapshot is the data volume of one workspace, taken at one time. It outlives the workspace until
// it is deleted.
type Snapshot struct {
	Name Name
	// Workspace is the name of the workspace it was taken of.
	Workspace Name
	// DiskBytes is the size of the data volume it holds, which a restore's spec must equal (SNAP-2).
	DiskBytes uint64
	Phase     SnapshotPhase
	Reason    string
}
