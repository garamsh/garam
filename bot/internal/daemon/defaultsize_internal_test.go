package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// The standard class's CPU and memory are the package's, which no owner
// chose; a number a Bot states is one, whatever it is.
func TestChosenResources_LeavesOutWhatNobodyChose(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	chosen := ChosenResources(svc)
	spec := workspace.Spec{
		Resources: workspace.Resources{CPU: 2, MemoryBytes: 4 << 30, DiskBytes: 20 << 30},
		Labels:    map[string]string{labelBot: "new", labelAttachment: "home"},
	}

	for template, want := range map[string][2]uint64{
		`{"lifetime":"Bot"}`:                                        {0, 0},
		`{"lifetime":"Bot","resources":{"cpu":"2"}}`:                {2, 0},
		`{"lifetime":"Bot","resources":{"memory":"4Gi"}}`:           {0, 4 << 30},
		`{"lifetime":"Bot","resources":{"memory":"4Gi","cpu":"2"}}`: {2, 4 << 30},
	} {
		putHome(t, svc, "new", template, "")

		got := chosen(spec)

		assert.Equal(t, want, [2]uint64{uint64(got.CPU), got.MemoryBytes}, template)
		assert.Equal(t, spec.Resources.DiskBytes, got.DiskBytes, template)
	}

	spec.Labels = nil
	assert.Equal(t, spec.Resources, chosen(spec), "a spec that names no Bot")
}
