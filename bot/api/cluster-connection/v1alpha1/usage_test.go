package v1alpha1_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

func usageEvent(id string) connection.UsageEvent {
	return connection.UsageEvent{ID: id, Source: "/sluice/node-a", Type: connection.UsageTypeLLMUsage,
		Time: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
		Data: connection.UsageData{DeclarationID: "bot-a", Route: "anthropic", Model: "claude-sonnet", Requests: 2}}
}

func TestCheckUsage_KeepsTheKnownTypesAndIgnoresAnother(t *testing.T) {
	limit := usageEvent("e-2")
	limit.Type, limit.Data.Limit = connection.UsageTypeLLMLimit, connection.LimitTokensPerDay
	other := usageEvent("e-3")
	other.Type, other.Data = "sh.garam.sluice.dns.refused", connection.UsageData{}

	kept, err := connection.CheckUsage([]connection.UsageEvent{usageEvent("e-1"), limit, other})

	require.NoError(t, err)
	require.Len(t, kept, 2, "REP-14: a type the server does not know is ignored")
	assert.Equal(t, "e-2", kept[1].ID)
}

func TestCheckUsage_RefusesAnItemThatDoesNotCheckAndMoreThanTheBound(t *testing.T) {
	for name, change := range map[string]func(*connection.UsageEvent){
		"no id":           func(e *connection.UsageEvent) { e.ID = "" },
		"no source":       func(e *connection.UsageEvent) { e.Source = "" },
		"no time":         func(e *connection.UsageEvent) { e.Time = time.Time{} },
		"no bot":          func(e *connection.UsageEvent) { e.Data.DeclarationID = "" },
		"no route":        func(e *connection.UsageEvent) { e.Data.Route = "" },
		"no model":        func(e *connection.UsageEvent) { e.Data.Model = "" },
		"a count below 0": func(e *connection.UsageEvent) { e.Data.OutputTokens = -1 },
		"an unknown limit": func(e *connection.UsageEvent) {
			e.Type, e.Data.Limit = connection.UsageTypeLLMLimit, "requestsPerHour"
		},
	} {
		e := usageEvent("e-1")
		change(&e)
		_, err := connection.CheckUsage([]connection.UsageEvent{e})
		assert.ErrorIs(t, err, connection.ErrUsage, name)
	}
	over := make([]connection.UsageEvent, connection.MaxUsagePerReport+1)
	for i := range over {
		over[i] = usageEvent("e")
	}
	_, err := connection.CheckUsage(over)
	assert.ErrorIs(t, err, connection.ErrUsage, "more than 1000 items")
}
