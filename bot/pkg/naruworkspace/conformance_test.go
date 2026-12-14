package naruworkspace_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/conformance"
)

// image is the digest reference the suite passes; machineapifake runs no image.
const image = "registry.example.test/conformance@sha256:0000000000000000000000000000000000000000000000000000000000000000"

// TestConformance_Machineapifake runs interface 3's suite against the provider on naru's
// machineapifake, registered with a one-time token, its Dial through a stand-in for mvm-proxy, its
// caller holding one secret for the suite's bindings.
func TestConformance_Machineapifake(t *testing.T) {
	f := newFleet(t)
	cfg := f.config(&memoryStore{}, nil)
	cfg.BoundedRead = true // machineapifake holds no link, so the place's statement holds on it
	p := run(t, cfg)
	_, _, err := f.server.Client(callerName).PutSecret(t.Context(), "conformance",
		machineapi.SecretRequest{Value: "conformance value", Hosts: []string{"example.test"}})
	require.NoError(t, err)
	conformance.Run(t, conformance.Subject{
		Provider:  p,
		Image:     image,
		Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30},
		Timeout:   30 * time.Second,
		// The caller's secret the suite's bindings name (GATE-2).
		BoundSecret: "conformance",
		NoReplace:   noReplace,
	})
}

// noReplace is why a Machine's workload is not replaced (LIFE-7): naru's Machine API compares the
// spec it was given and changes no Machine.
const noReplace = "naru's Machine API changes no Machine"
