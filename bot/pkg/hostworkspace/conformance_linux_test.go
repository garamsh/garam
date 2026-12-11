package hostworkspace

import (
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/conformance"
)

var resources = v1alpha1.Resources{CPU: 1, MemoryBytes: 64 << 20, DiskBytes: 64 << 20}

// TestConformance runs interface 3's suite against the host sandbox, with the public network on, so
// that the suite's NET-1 case runs.
func TestConformance(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.PublicNetwork = true
	conformance.Run(t, conformance.Subject{
		Provider:  newTestProvider(t, cfg),
		Resources: resources,
		Timeout:   time.Minute,
	})
}
