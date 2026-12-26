package declaration_test

import (
	"errors"
	"fmt"
	"testing"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
)

const (
	anthropic = "anthropic"
	sonnet    = "claude-sonnet"
)

var anthropicRoute = connection.Route{Name: anthropic, Hosts: []string{"api.anthropic.com"},
	LLM:   &connection.RouteLLM{Provider: anthropic, AllowedModels: []string{sonnet}},
	Ready: connection.RouteReady{Status: connection.RouteReadyTrue, Reason: "Accepted"}}

// routesOf is a report's routes, and whether it carries the member at all.
func routesOf(r map[string]any) ([]any, bool) {
	routes, ok := r["routes"].([]any)
	return routes, ok
}

func TestRun_ReportsTheClustersRoutesAndNoneWhereTheyCannotBeListed(t *testing.T) {
	h := newHarness(t)
	h.declare(spaceA, space(watched, "a", 1))
	h.objects.setRoutes([]connection.Route{anthropicRoute}, nil)
	cfg, _ := pacedReports(h.config())

	h.run(cfg)

	report := h.lastReport(func(r map[string]any) bool {
		routes, ok := routesOf(r)
		return ok && len(routes) == 1
	})
	routes, _ := routesOf(report)
	assert.Equal(t, map[string]any{memberName: anthropic, "hosts": []any{"api.anthropic.com"},
		"llm":   map[string]any{"provider": anthropic, "allowedModels": []any{sonnet}},
		"ready": map[string]any{"status": "True", "reason": "Accepted"}}, routes[0], "REP-15: the route as read")

	h.objects.setRoutes([]connection.Route{}, nil)
	h.lastReport(func(r map[string]any) bool {
		routes, ok := routesOf(r)
		return ok && len(routes) == 0
	})

	h.objects.setRoutes(nil, fmt.Errorf("%w: forbidden", modelprovider.ErrUnreadable))
	h.lastReport(func(r map[string]any) bool {
		_, ok := routesOf(r)
		return !ok && carries("a")(r)
	})

	h.objects.setRoutes([]connection.Route{anthropicRoute}, nil)
	h.lastReport(func(r map[string]any) bool {
		routes, ok := routesOf(r)
		return ok && len(routes) == 1
	})
	h.objects.setRoutes(nil, errors.New("the API server timed out"))
	h.lastReport(func(r map[string]any) bool {
		_, ok := routesOf(r)
		return !ok && carries("a")(r)
	})
}
