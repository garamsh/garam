package declaration_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/reference"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/usage"
)

func usageOf(id, declarationID string, requests int64) connection.UsageEvent {
	return connection.UsageEvent{ID: id, Source: "/sluice/node-a", Type: connection.UsageTypeLLMUsage,
		Time: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
		Data: connection.UsageData{DeclarationID: declarationID, Route: "anthropic", Model: "claude-sonnet",
			Requests: requests, InputTokens: 10 * requests}}
}

func carriesUsage(id string) func(map[string]any) bool {
	return func(report map[string]any) bool {
		items, _ := report["usage"].([]any)
		for _, item := range items {
			if event, _ := item.(map[string]any); event["id"] == id {
				return true
			}
		}
		return false
	}
}

// requestsKept is what the reference server's kept events of the record sum the requests of mira to.
func (h *harness) requestsKept() float64 {
	h.t.Helper()
	got := h.fix("usage", reference.FixtureRequest{Cluster: reference.GRN(h.record)})
	lines, _ := got["usage"].([]any)
	var sum float64
	for _, line := range lines {
		total, _ := line.(map[string]any)
		requests, _ := total["requests"].(float64)
		sum += requests
	}
	return sum
}

func TestRun_ReportsUsageUntilAReportCarryingItIsAcceptedAndNotAfter(t *testing.T) {
	h := newHarness(t)
	h.declare(botMira, bot(watched, "mira"))
	buffer := usage.NewBuffer()
	cfg := h.config()
	cfg.Usage = buffer
	service := h.run(cfg)
	h.settled(service, func(s declaration.Status) bool { return len(s.Objects) > 0 })

	buffer.Hold([]connection.UsageEvent{usageOf("e-1", botMira, 3)})
	h.lastReport(carriesUsage("e-1"))
	require.Eventually(t, func() bool {
		pending, _, _ := buffer.Pending(10)
		return len(pending) == 0
	}, eventually, tick, "an accepted report's events are forgotten")
	assert.EqualValues(t, 3, h.requestsKept())

	h.setIntercept(func(w http.ResponseWriter, r *http.Request, _ http.Handler) bool {
		if r.URL.Path != reportPath {
			return false
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	})
	buffer.Hold([]connection.UsageEvent{usageOf("e-2", botMira, 2)})
	h.lastReport(carriesUsage("e-2"))
	pending, _, _ := buffer.Pending(10)
	require.Len(t, pending, 1, "an event a report garam did not accept carried is held")
	h.setIntercept(nil)

	require.Eventually(t, func() bool {
		pending, _, _ := buffer.Pending(10)
		return len(pending) == 0
	}, eventually, tick, "it is sent again and taken")
	assert.EqualValues(t, 5, h.requestsKept())
	for _, sent := range h.reportsSent() {
		if carriesUsage("e-2")(sent) {
			assert.False(t, carriesUsage("e-1")(sent), "e-1, accepted, is never sent again")
		}
	}
}
