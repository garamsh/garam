//go:build conformance

package server

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func modelRoute(name string) map[string]any {
	return map[string]any{"name": name, "hosts": []any{"api.anthropic.com"},
		"llm":   map[string]any{"provider": "anthropic", "allowedModels": []any{"claude-sonnet"}},
		"ready": map[string]any{"status": "False", "reason": "KeyMissing", "message": "the Secret anthropic holds no key api-key"}}
}

func withRoutes(routes ...map[string]any) map[string]any {
	r := emptyReport()
	items := make([]any, 0, len(routes))
	for _, route := range routes {
		items = append(items, route)
	}
	r["routes"] = items
	return r
}

func keepsRoutes(t *testing.T) {
	record, bearer := target.Connect(t)

	got := target.Post(t, reportsPath, bearer, withRoutes(modelRoute("anthropic")))

	require.Equal(t, http.StatusNoContent, got.Status, string(got.Body))
	kept := latest(t, record.Cluster)
	assert.Equal(t, []any{modelRoute("anthropic")}, kept["routes"], "REP-15: the routes are kept as sent")

	got = target.Post(t, reportsPath, bearer, withRoutes())

	require.Equal(t, http.StatusNoContent, got.Status, string(got.Body))
	assert.Equal(t, []any{}, latest(t, record.Cluster)["routes"],
		"REP-1: a later report's routes are the whole view, so a route it does not name is gone")
}

func refusesMalformedRoutes(t *testing.T) {
	record, bearer := target.Connect(t)
	with := func(change func(map[string]any)) map[string]any {
		r := modelRoute("anthropic")
		change(r)
		return r
	}
	for name, report := range map[string]map[string]any{
		"a name that is no DNS label": withRoutes(modelRoute("Anthropic.Prod")),
		"a name twice":                withRoutes(modelRoute("anthropic"), modelRoute("anthropic")),
		"no ready":                    withRoutes(with(func(r map[string]any) { delete(r, "ready") })),
		"an unknown status": withRoutes(with(func(r map[string]any) {
			r["ready"] = map[string]any{"status": "Ready"}
		})),
	} {
		t.Run(name, func(t *testing.T) {
			got := target.Post(t, reportsPath, bearer, report)

			assert.Equal(t, http.StatusBadRequest, got.Status, string(got.Body))
			assert.Equal(t, "invalid_request", got.ErrorCode(t))
		})
	}
	assert.Nil(t, latest(t, record.Cluster), "no refused report is kept")
	assert.Equal(t, http.StatusNoContent,
		target.Post(t, reportsPath, bearer, withRoutes(modelRoute("anthropic"), modelRoute("openai"))).Status,
		"control: two routes, each named once by a DNS label")
}
