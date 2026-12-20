package declaration_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

const sandboxClass = "sandbox-class"

// capabilitiesOf is a report's capabilities, and whether it carries the member at all.
func capabilitiesOf(r map[string]any) ([]any, bool) {
	capabilities, ok := r["capabilities"].([]any)
	return capabilities, ok
}

func TestRun_ReportsTheCapabilitiesTheRuntimeClassAnnouncesAndNoneWhereItCannotBeRead(t *testing.T) {
	h := newHarness(t)
	h.declare(poolA, pool(watched, "a", 1))
	h.objects.setCapabilities(sandboxClass, []string{"node-api/v1", "grow-disk/v1", "grow-disk/v2"}, nil)
	cfg, _ := pacedReports(h.config())
	cfg.RuntimeClass = sandboxClass

	h.run(cfg)

	report := h.lastReport(func(r map[string]any) bool {
		capabilities, ok := capabilitiesOf(r)
		return ok && len(capabilities) == 3
	})
	capabilities, _ := capabilitiesOf(report)
	assert.Equal(t, []any{"node-api/v1", "grow-disk/v1", "grow-disk/v2"}, capabilities, "REP-16: the entries as announced")

	h.objects.setCapabilities(sandboxClass, []string{}, nil)
	h.lastReport(func(r map[string]any) bool {
		capabilities, ok := capabilitiesOf(r)
		return ok && len(capabilities) == 0
	})

	h.objects.setCapabilities(sandboxClass, nil, errors.New("the RuntimeClass is not found"))
	h.lastReport(func(r map[string]any) bool {
		_, ok := capabilitiesOf(r)
		return !ok && carries("a")(r)
	})
}

func TestRun_ReportsNoCapabilitiesWithoutARuntimeClass(t *testing.T) {
	h := newHarness(t)
	h.declare(poolA, pool(watched, "a", 1))
	h.objects.setCapabilities(sandboxClass, []string{"node-api/v1"}, nil)
	cfg, _ := pacedReports(h.config())

	h.run(cfg)

	h.lastReport(func(r map[string]any) bool {
		_, ok := capabilitiesOf(r)
		return !ok && carries("a")(r)
	})
}
