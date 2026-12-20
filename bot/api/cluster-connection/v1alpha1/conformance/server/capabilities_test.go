//go:build conformance

package server

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withCapabilities(entries ...string) map[string]any {
	r := emptyReport()
	items := make([]any, 0, len(entries))
	for _, entry := range entries {
		items = append(items, entry)
	}
	r["capabilities"] = items
	return r
}

func keepsCapabilities(t *testing.T) {
	record, bearer := target.Connect(t)

	got := target.Post(t, reportsPath, bearer, withCapabilities("node-api/v1", "grow-disk/v1", "grow-disk/v2", "a-future-one/v7"))

	require.Equal(t, http.StatusNoContent, got.Status, string(got.Body))
	assert.Equal(t, []any{"node-api/v1", "grow-disk/v1", "grow-disk/v2", "a-future-one/v7"}, latest(t, record.Cluster)["capabilities"],
		"REP-16: the capabilities are kept as announced, a name or version the server does not know among them")

	got = target.Post(t, reportsPath, bearer, withCapabilities())

	require.Equal(t, http.StatusNoContent, got.Status, string(got.Body))
	assert.Equal(t, []any{}, latest(t, record.Cluster)["capabilities"],
		"REP-1: a later report's capabilities are the whole view, so one it does not name is gone")
}

func refusesMalformedCapabilities(t *testing.T) {
	record, bearer := target.Connect(t)
	for name, report := range map[string]map[string]any{
		"no version":               withCapabilities("node-api"),
		"a version of zero":        withCapabilities("node-api/v0"),
		"a name in upper case":     withCapabilities("Node-Api/v1"),
		"a name with a trailing -": withCapabilities("node-/v1"),
		"an entry twice":           withCapabilities("node-api/v1", "node-api/v1"),
	} {
		t.Run(name, func(t *testing.T) {
			got := target.Post(t, reportsPath, bearer, report)

			assert.Equal(t, http.StatusBadRequest, got.Status, string(got.Body))
			assert.Equal(t, "invalid_request", got.ErrorCode(t))
		})
	}
	assert.Nil(t, latest(t, record.Cluster), "no refused report is kept")
	assert.Equal(t, http.StatusNoContent,
		target.Post(t, reportsPath, bearer, withCapabilities("node-api/v1", "grow-disk/v1", "grow-disk/v2")).Status,
		"control: a name announced in two versions, each entry once")
}
