package conformance_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
)

// image is the digest reference the suite passes the reference implementation, which runs none.
const image = "registry.example/conformance@sha256:0000000000000000000000000000000000000000000000000000000000000000"

var resources = v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30}

// TestReference runs the suite against the reference implementation offering every capability, and
// again offering none, so the cases a capability gates run on each side. Offering every capability,
// it runs the host's tools and is given no image.
func TestReference(t *testing.T) {
	for _, tc := range []struct {
		name  string
		caps  v1alpha1.Capabilities
		image string
	}{
		{"every capability", v1alpha1.Capabilities{Snapshot: true, Egress: true, Stdin: true, Labels: true, PublicNetwork: true, HostTools: true, Sockets: true, BoundedRead: true, GatewayHosts: true, SecretBindings: true, GrowDisk: true, SharedHome: true}, ""},
		{"no capability", v1alpha1.Capabilities{}, image},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &lateEcho{Provider: workspacefake.New(tc.caps)}
			conformance.Run(t, conformance.Subject{Provider: provider, Image: tc.image, Resources: resources, BoundSecret: "conformance"})
		})
	}
}

// lateEcho is a provider whose workspaces run a moment before their entrypoints listen: the first
// dial of each one's echo port is refused.
type lateEcho struct {
	*workspacefake.Provider
	dialled sync.Map
}

func (p *lateEcho) Dial(ctx context.Context, name v1alpha1.Name, port uint16) (net.Conn, error) {
	conn, err := p.Provider.Dial(ctx, name, port)
	if err != nil || port != conformance.EchoPort {
		return conn, err
	}
	if _, again := p.dialled.LoadOrStore(name, true); !again {
		_ = conn.Close()
		return nil, errors.New("connection refused")
	}

	return conn, nil
}

// TestReferenceCaller runs the caller suite against the reference caller.
func TestReferenceCaller(t *testing.T) {
	conformance.RunCaller(t, conformance.ReferenceCaller{})
}
