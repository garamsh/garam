package declaration_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// enginesOf is a report's engines, and whether it carries the member at all.
func enginesOf(r map[string]any) ([]any, bool) {
	engines, ok := r["engines"].([]any)
	return engines, ok
}

func TestRun_ReportsThePlacesEnginesAndNoneWhereItCannotTell(t *testing.T) {
	h := newHarness(t)
	h.declare(spaceA, space(watched, "a", 1))
	var mu sync.Mutex
	engines, failure := []connection.Engine{{Name: claudeCode, Skills: true}}, error(nil)
	set := func(next []connection.Engine, err error) {
		mu.Lock()
		engines, failure = next, err
		mu.Unlock()
		// A change of the cluster's objects has the next pass ask again.
		h.objects.setCapabilities(nil, nil)
	}
	cfg, _ := pacedReports(h.config())
	cfg.Engines = func(context.Context) ([]connection.Engine, error) {
		mu.Lock()
		defer mu.Unlock()
		return engines, failure
	}

	h.run(cfg)

	report := h.lastReport(func(r map[string]any) bool {
		listed, ok := enginesOf(r)
		return ok && len(listed) == 1
	})
	listed, _ := enginesOf(report)
	assert.Equal(t, []any{map[string]any{"name": claudeCode, "skills": true}}, listed, "REP-18")

	set([]connection.Engine{}, nil)
	h.lastReport(func(r map[string]any) bool {
		listed, ok := enginesOf(r)
		return ok && len(listed) == 0
	})

	set([]connection.Engine{{Name: claudeCode}}, errors.New("the API server did not answer"))
	h.lastReport(func(r map[string]any) bool {
		_, ok := enginesOf(r)
		return !ok && carries("a")(r)
	})
}

func TestRun_ReportsNoEnginesWhereTheConnectorHasNoWayToTell(t *testing.T) {
	h := newHarness(t)
	h.declare(spaceA, space(watched, "a", 1))
	cfg, _ := pacedReports(h.config())

	h.run(cfg)

	h.lastReport(func(r map[string]any) bool {
		_, ok := enginesOf(r)
		return !ok && carries("a")(r)
	})
}
