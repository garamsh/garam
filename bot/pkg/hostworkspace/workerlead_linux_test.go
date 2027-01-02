package hostworkspace

import (
	"path/filepath"
	"testing"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"

	"github.com/stretchr/testify/assert"
)

// A worker's workspace shows nothing of its lead's: neither what the lead
// remembers nor what is in the lead's home (ADR-0505).
func TestSandbox_AWorkerSeesNothingOfItsLead(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.StateDir = filepath.Join(outsideTmp(t), "state")
	p := newTestProvider(t, cfg)
	running(t, p, "lead", v1alpha1.Spec{})
	running(t, p, "worker", v1alpha1.Spec{})
	lead := p.layout("lead", false)
	writeFiles(t, lead.data, map[string]string{"memory/MEMORY.md": "- likes tea", "notes": "the lead's own"})
	writeFiles(t, lead.home, map[string]string{"notes": "the lead's own"})
	writeFiles(t, p.layout("worker", false).data, map[string]string{"notes": "the worker's own"})

	for _, path := range []string{
		filepath.Join(lead.data, "memory", "MEMORY.md"),
		filepath.Join(lead.data, "notes"),
		filepath.Join(lead.home, "notes"),
		filepath.Join(v1alpha1.DataPath, "memory", "MEMORY.md"),
	} {
		code, out := run(t, p, "worker", "cat", path)
		assert.NotZero(t, code, "the worker read %s: %s", path, out)
	}
	// The controls: each reads its own, and the lead what the worker was
	// refused.
	_, out := run(t, p, "worker", "cat", filepath.Join(v1alpha1.DataPath, "notes"))
	assert.Equal(t, "the worker's own", out)
	_, out = run(t, p, "lead", "cat", filepath.Join(v1alpha1.DataPath, "memory", "MEMORY.md"))
	assert.Equal(t, "- likes tea", out)
}
