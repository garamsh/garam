//go:build conformance

package server

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func adamEngine() map[string]any {
	return map[string]any{"name": "adam", "skills": false, "routes": []any{
		map[string]any{"name": "anthropic", "models": []any{"claude-sonnet"}}}}
}

func withEngines(engines ...map[string]any) map[string]any {
	r := emptyReport()
	items := make([]any, 0, len(engines))
	for _, engine := range engines {
		items = append(items, engine)
	}
	r["engines"] = items
	return r
}

func keepsEngines(t *testing.T) {
	record, bearer := target.Connect(t)
	sent := []any{map[string]any{"name": "claude-code", "skills": true}, adamEngine()}

	got := target.Post(t, reportsPath, bearer,
		withEngines(map[string]any{"name": "claude-code", "skills": true}, adamEngine()))

	require.Equal(t, http.StatusNoContent, got.Status, string(got.Body))
	assert.Equal(t, sent, latest(t, record.Cluster)["engines"], "REP-18: the engines are kept as sent")

	got = target.Post(t, reportsPath, bearer, emptyReport())

	require.Equal(t, http.StatusNoContent, got.Status, string(got.Body))
	assert.NotContains(t, latest(t, record.Cluster), "engines",
		"REP-1: a later report that cannot tell leaves the engines not known")
}

func refusesMalformedEngines(t *testing.T) {
	record, bearer := target.Connect(t)
	with := func(change func(map[string]any)) map[string]any {
		e := adamEngine()
		change(e)
		return e
	}
	for name, report := range map[string]map[string]any{
		"a name in upper case": withEngines(with(func(e map[string]any) { e["name"] = "Adam" })),
		"a name twice":         withEngines(adamEngine(), adamEngine()),
		"a route no DNS label": withEngines(with(func(e map[string]any) {
			e["routes"] = []any{map[string]any{"name": "a.b", "models": []any{}}}
		})),
		"an empty model": withEngines(with(func(e map[string]any) {
			e["routes"] = []any{map[string]any{"name": "anthropic", "models": []any{""}}}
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
		target.Post(t, reportsPath, bearer, withEngines(adamEngine())).Status,
		"control: one engine on one route")
}
