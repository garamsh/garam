//go:build conformance

package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// usageItem is one egress gateway event of the Bot declared as id, used through route for model
// (REP-14).
func usageItem(eventID, id string, requests int) map[string]any {
	return map[string]any{
		"id": eventID, "source": "/sluice/node-a", "type": "sh.garam.sluice.llm.usage",
		"time": time.Now().UTC().Truncate(time.Minute).Format(time.RFC3339),
		"data": map[string]any{"declarationId": id, "route": "anthropic", "model": "claude-sonnet",
			"requests": requests, "inputTokens": 10 * requests, "outputTokens": 5 * requests, "refused": 0},
	}
}

func limitItem(eventID, id string) map[string]any {
	item := usageItem(eventID, id, 0)
	item["type"] = "sh.garam.sluice.llm.limit"
	item["data"] = map[string]any{"declarationId": id, "route": "anthropic", "model": "claude-sonnet",
		"limit": "requestsPerMinute", "retryAfter": time.Now().UTC().Add(time.Minute).Format(time.RFC3339)}
	return item
}

func withUsage(items ...map[string]any) map[string]any {
	r := emptyReport()
	r["usage"] = items
	return r
}

// usageTotals is the fixture's usage of cluster: what the kept events sum to, by Bot, route and model.
func usageTotals(t *testing.T, cluster string) []map[string]any {
	t.Helper()
	got := target.Fix(t, "usage", cluster)
	lines, _ := got["usage"].([]any)
	out := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		total, _ := line.(map[string]any)
		out = append(out, total)
	}
	return out
}

// keepsUsageEventOnce requires an event kept to count once by its source and id, sent again in the same
// report or another (REP-14).
func keepsUsageEventOnce(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))

	first := target.Post(t, reportsPath, bearer, withUsage(usageItem("e-1", id, 3), usageItem("e-1", id, 3)))
	again := target.Post(t, reportsPath, bearer, withUsage(usageItem("e-1", id, 3), usageItem("e-2", id, 2),
		limitItem("e-3", id)))

	require.Equal(t, http.StatusNoContent, first.Status, string(first.Body))
	require.Equal(t, http.StatusNoContent, again.Status, string(again.Body))
	totals := usageTotals(t, record.Cluster)
	require.Len(t, totals, 1)
	assert.Equal(t, id, totals[0]["declarationId"])
	assert.EqualValues(t, 5, totals[0]["requests"], "REP-14: e-1 counts once, e-2 beside it")
	assert.EqualValues(t, 50, totals[0]["inputTokens"])
	assert.EqualValues(t, 1, totals[0]["limits"])
}

// refusesMalformedUsage requires a report whose usage does not check to be refused (REP-14).
func refusesMalformedUsage(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	noBot := usageItem("e-1", id, 1)
	noBot["data"].(map[string]any)["declarationId"] = ""
	below := usageItem("e-2", id, 1)
	below["data"].(map[string]any)["requests"] = -1
	noID := usageItem("", id, 1)
	unknownLimit := limitItem("e-3", id)
	unknownLimit["data"].(map[string]any)["limit"] = "requestsPerHour"
	over := make([]map[string]any, 1001)
	for i := range over {
		over[i] = usageItem("e", id, 1)
	}
	for name, items := range map[string][]map[string]any{
		"an item with no Bot":      {noBot},
		"a count below 0":          {below},
		"an item with no id":       {noID},
		"a limit it does not name": {unknownLimit},
		"more than 1000 items":     over,
	} {
		t.Run(name, func(t *testing.T) {
			got := target.Post(t, reportsPath, bearer, withUsage(items...))

			assert.Equal(t, http.StatusBadRequest, got.Status, string(got.Body))
			assert.Equal(t, "invalid_request", got.ErrorCode(t))
		})
	}
	assert.Empty(t, usageTotals(t, record.Cluster), "no refused report's usage is kept")
}

// ignoresUsageOfForeignDeclaration requires an event naming a declaration not placed on the reporting
// record, or of a type the server does not know, to be ignored and the report accepted (REP-14, REP-8).
func ignoresUsageOfForeignDeclaration(t *testing.T) {
	record, bearer := target.Connect(t)
	other, _ := target.Connect(t)
	foreign := target.MustDeclare(t, other.Cluster, "", bot("theirs"))
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	unknown := usageItem("e-3", id, 7)
	unknown["type"] = "sh.garam.sluice.dns.refused"

	got := target.Post(t, reportsPath, bearer, withUsage(usageItem("e-1", foreign, 4), usageItem("e-2", id, 1), unknown))

	require.Equal(t, http.StatusNoContent, got.Status, string(got.Body))
	totals := usageTotals(t, record.Cluster)
	require.Len(t, totals, 1, "REP-8: the foreign declaration's event is ignored")
	assert.Equal(t, id, totals[0]["declarationId"])
	assert.EqualValues(t, 1, totals[0]["requests"], "an event of a type the server does not know is ignored")
	assert.Empty(t, usageTotals(t, other.Cluster), "nothing is kept for the record that did not report it")
}
